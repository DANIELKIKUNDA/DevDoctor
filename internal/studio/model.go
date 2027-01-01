// Package studio prepares architecture policy proposals from directory metadata and limited manifest inspection.
// It does not execute project code, approve a baseline, or write project files.
package studio

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

var layers = []string{"domain", "application", "infrastructure", "interfaces"}

type Directory struct {
	Path      string `json:"path"`
	Sources   int    `json:"sources"`
	Python    int    `json:"python"`
	Suggested string `json:"suggested,omitempty"`
}
type Snapshot struct {
	overview
	RememberLanguage    bool             `json:"remember_language,omitempty"`
	Project             string           `json:"project"`
	Directories         []Directory      `json:"directories"`
	PythonFiles         []string         `json:"python_files"`
	PythonRoots         []string         `json:"python_roots"`
	Sources             int              `json:"sources"`
	ExcludedDirectories int              `json:"excluded_directories"`
	Quality             QualityInventory `json:"quality"`
	files               []string
	root                string
}
type overview struct {
	ConfigCount      int                          `json:"config_count,omitempty"`
	InheritedCount   int                          `json:"inherited_count,omitempty"`
	SuggestedModules string                       `json:"suggested_modules,omitempty"`
	DiscoveryPartial bool                         `json:"discovery_partial,omitempty"`
	Coverage         architecture.SourceInventory `json:"coverage"`
	Profiles         []profileRoot                `json:"profiles"`
	SuggestedPreset  string                       `json:"suggested_preset,omitempty"`
	Ambiguous        bool                         `json:"ambiguous"`
	OtherFiles       int                          `json:"other_files"`
	ASTReady         bool                         `json:"ast_ready"`
}

type Proposal struct {
	Modules             string              `json:"modules,omitempty"`
	Links               string              `json:"links,omitempty"`
	Preset              string              `json:"preset"`
	Groups              map[string][]string `json:"groups"`
	PythonRoots         []string            `json:"python_roots"`
	ReadOnly            []string            `json:"read_only"`
	StrictPaths         bool                `json:"strict_paths,omitempty"`
	Cycles              bool                `json:"cycles,omitempty"` // refuse loops, without the rule on detours
	TypeScriptAST       bool                `json:"typescript_ast"`
	DynamicModules      bool                `json:"dynamic_modules"`
	StrictPythonScope   bool                `json:"strict_python_scope"`
	ExcludedDirectories []string            `json:"excluded_directories"`
}
type Preview struct {
	YAML              string   `json:"yaml"`
	SHA256            string   `json:"sha256"`
	Classified        int      `json:"classified"`
	Unclassified      int      `json:"unclassified"`
	UnclassifiedPaths []string `json:"unclassified_paths"`
	ExcludedPaths     []string `json:"excluded_paths"`
	Excluded          int      `json:"excluded"`
	Warnings          []string `json:"warnings"`
}

// Only the bounded metadata actually returned by the graphical wizard is
// limited. Arbitrarily many binary assets/non-source entries must not
// prevent a small source inventory from being displayed.
type metadataLimitError struct {
	Kind            string
	Limit, Observed int
}

func (e *metadataLimitError) Error() string {
	return fmt.Sprintf("Limite de l’inventaire graphique : %d %s ; au moins %d rencontrés. Le contrôle d’architecture approuvé et la proposition issue de ses règles restent utilisables ; pour un nouvel inventaire manuel, choisissez un dépôt de taille adaptée.", e.Limit, e.Kind, e.Observed)
}

func Scan(root string) (Snapshot, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Snapshot{}, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Project: filepath.Base(abs), Directories: []Directory{}, PythonFiles: []string{}, PythonRoots: []string{}, root: abs}
	dirs := map[string]*Directory{}
	var workspace workspaceScan
	hints := map[string]string{}
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if p == abs {
			if !d.IsDir() {
				return fmt.Errorf("project must be a directory")
			}
			return nil
		}
		rel, e := filepath.Rel(abs, p)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if skipDir(d.Name()) || !safe(rel) {
				s.ExcludedDirectories++
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !safe(rel) {
			return nil
		}
		workspace.read(rel, p)
		if d.Name() == "package.json" && len(hints) < 64 {
			hints[filepath.ToSlash(filepath.Dir(rel))] = componentHint(p)
		}
		if !source(rel) {
			s.OtherFiles++
			return nil
		}
		if s.Coverage.SourceFiles >= 20000 {
			return &metadataLimitError{Kind: "sources reconnues", Limit: 20000, Observed: s.Coverage.SourceFiles + 1}
		}
		if !s.Coverage.CountStudioSource(rel) {
			return nil
		}
		s.files = append(s.files, rel)
		py := strings.HasSuffix(strings.ToLower(rel), ".py")
		if py {
			s.PythonFiles = append(s.PythonFiles, rel)
		}
		for dir := filepath.ToSlash(filepath.Dir(rel)); dir != "."; dir = filepath.ToSlash(filepath.Dir(dir)) {
			if dirs[dir] == nil {
				if len(dirs) >= 3000 {
					return &metadataLimitError{Kind: "dossiers contenant des sources", Limit: 3000, Observed: len(dirs) + 1}
				}
				dirs[dir] = &Directory{Path: dir, Suggested: suggestion(filepath.Base(dir))}
			}
			dirs[dir].Sources++
			if py {
				dirs[dir].Python++
			}
		}
		return nil
	})
	if err != nil {
		return Snapshot{}, err
	}
	s.Sources = len(s.files)
	for _, d := range dirs {
		s.Directories = append(s.Directories, *d)
		if d.Python > 0 && filepath.Base(d.Path) == "src" {
			s.PythonRoots = append(s.PythonRoots, d.Path)
		}
	}
	sort.Slice(s.Directories, func(i, j int) bool { return s.Directories[i].Path < s.Directories[j].Path })
	sort.Strings(s.PythonRoots)
	if len(s.PythonFiles) > 0 && len(s.PythonRoots) == 0 {
		s.PythonRoots = []string{"."}
	}
	s.suggestProfiles(hints)
	workspace.suggest(&s)
	s.Coverage.ScopeStatus = "inventory"
	s.Coverage.ExcludedDirCount = s.ExcludedDirectories
	s.Quality = discoverQuality(abs)
	s.ASTReady = architecture.StudioTypeScriptReady(abs)
	return s, nil
}

func skipDir(name string) bool {
	switch strings.ToLower(name) {
	case "node_modules", "vendor", "build", "dist", "coverage", "venv", "__pycache__", "target":
		return true
	}
	return strings.HasPrefix(name, ".")
}
func safe(p string) bool {
	if p == "" || p == "." || len(p) > 512 || strings.ContainsAny(p, "\\*?[]:") || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
func source(p string) bool {
	return architecture.SourceLanguage(p) != ""
}
func suggestion(base string) string {
	switch strings.ToLower(base) {
	case "domain", "domaine":
		return "domain"
	case "application", "usecases", "use-cases", "ports":
		return "application"
	case "infrastructure", "infra", "adapters", "persistence":
		return "infrastructure"
	case "interfaces", "interface", "presentation", "controllers", "api":
		return "interfaces"
	}
	return ""
}
func under(p, d string) bool { return d == "." || strings.HasPrefix(p, d+"/") }
func contains(a []string, v string) bool {
	for _, s := range a {
		if s == v {
			return true
		}
	}
	return false
}

// Only generalize a recognized layer directly inside a known module container.
// An explicit manual reclassification always stays exact. Today's selected
// paths must still match exactly the same files after generalization.
func moduleLayerPattern(dir, group string) string {
	parts := strings.Split(dir, "/")
	if len(parts) < 3 || suggestion(parts[len(parts)-1]) != group {
		return dir + "/**"
	}
	switch strings.ToLower(parts[len(parts)-3]) {
	case "modules", "contexts", "bounded_contexts", "features":
		parts[len(parts)-2] = "*"
		return strings.Join(parts, "/") + "/**"
	}
	return dir + "/**"
}

func (s Snapshot) Propose(p Proposal) (Preview, error) {
	required, err := requiredRoles(p)
	if err != nil {
		return Preview{}, err
	}
	dirs := map[string]Directory{}
	for _, d := range s.Directories {
		dirs[d.Path] = d
	}
	selected := map[string]string{}
	for group, paths := range p.Groups {
		if !contains(allowedRoles(p.Preset), group) {
			return Preview{}, fmt.Errorf("couche inconnue")
		}
		for _, dir := range paths {
			if _, ok := dirs[dir]; !ok {
				return Preview{}, fmt.Errorf("dossier absent de l'inventaire")
			}
			if _, ok := selected[dir]; ok {
				return Preview{}, fmt.Errorf("dossier affecté deux fois")
			}
			for existing := range selected {
				if under(dir, existing) || under(existing, dir) {
					return Preview{}, fmt.Errorf("dossiers imbriqués : choisir des périmètres sans chevauchement")
				}
			}
			selected[dir] = group
		}
	}
	for _, g := range required {
		if len(p.Groups[g]) == 0 {
			return Preview{}, fmt.Errorf("sélectionner au moins un dossier pour %s", g)
		}
	}
	if p.Preset != "cqrs" && len(p.ReadOnly) > 0 {
		return Preview{}, fmt.Errorf("les fichiers de lecture exigent le modèle CQRS")
	}
	if p.Preset == "cqrs" && len(p.ReadOnly) == 0 {
		return Preview{}, fmt.Errorf("sélectionner au moins un fichier Python de lecture CQRS (ou choisir un autre modèle)")
	}
	roots := map[string]bool{}
	for _, root := range p.PythonRoots {
		if root != "." && dirs[root].Python == 0 {
			return Preview{}, fmt.Errorf("racine Python non détectée")
		}
		if roots[root] {
			return Preview{}, fmt.Errorf("racine Python dupliquée")
		}
		roots[root] = true
	}
	patterns := map[string][]string{}
	for dir, group := range selected {
		pattern := dir + "/**"
		if p.DynamicModules {
			pattern = moduleLayerPattern(dir, group)
		}
		if !contains(patterns[group], pattern) {
			patterns[group] = append(patterns[group], pattern)
		}
	}
	compiled := map[string][]func(string) bool{}
	for group, ps := range patterns {
		for _, pat := range ps {
			if p.DynamicModules {
				compiled[group] = append(compiled[group], config.CompileArchitecturePattern(pat))
			} else {
				compiled[group] = append(compiled[group], config.CompileLegacyArchitecturePattern(pat))
			}
		}
	}
	// A broad pattern must not silently add today's unchecked directories or
	// introduce another layer match. Fall back to exact groups only by user choice.
	for _, f := range s.files {
		expected := ""
		for dir, g := range selected {
			if under(f, dir) {
				expected = g
				break
			}
		}
		matched := ""
		for g, ps := range compiled {
			for _, match := range ps {
				if match(f) {
					if matched != "" && matched != g {
						return Preview{}, fmt.Errorf("motifs de couches ambigus pour %s ; désactivez les motifs automatiques ou corrigez le classement", f)
					}
					matched = g
					break
				}
			}
		}
		if matched != expected {
			return Preview{}, fmt.Errorf("un motif automatique inclurait %s, non sélectionné dans cette couche ; vérifiez le dossier ou désactivez les motifs", f)
		}
	}
	var classified, pyCount int
	unclassified := []string{}
	for _, f := range s.files {
		foundGroup := false
		for dir := range selected {
			if under(f, dir) {
				foundGroup = true
				classified++
				if strings.HasSuffix(strings.ToLower(f), ".py") {
					pyCount++
					found := false
					for root := range roots {
						if under(f, root) {
							found = true
						}
					}
					if !found {
						return Preview{}, fmt.Errorf("sélectionner une racine Python couvrant chaque source Python classée")
					}
				}
				break
			}
		}
		if !foundGroup {
			unclassified = append(unclassified, f)
		}
	}
	if len(p.ExcludedDirectories) > 0 && !p.StrictPythonScope {
		return Preview{}, fmt.Errorf("les exclusions explicites exigent le périmètre strict Python")
	}
	excludePatterns := []string{}
	excludedPaths := []string{}
	for _, dir := range p.ExcludedDirectories {
		if dirs[dir].Python == 0 {
			return Preview{}, fmt.Errorf("exclusion hors inventaire Python")
		}
		covered := false
		for root := range roots {
			if under(dir, root) || dir == root {
				covered = true
			}
		}
		if !covered {
			return Preview{}, fmt.Errorf("exclusion hors racines Python")
		}
		for other := range selected {
			if dir == other || under(dir, other) || under(other, dir) {
				return Preview{}, fmt.Errorf("une exclusion chevauche une couche classée")
			}
		}
		for _, other := range p.ExcludedDirectories {
			if dir != other && (under(dir, other) || under(other, dir)) {
				return Preview{}, fmt.Errorf("exclusions imbriquées")
			}
		}
		pattern := dir + "/**/*.py"
		if contains(excludePatterns, pattern) {
			return Preview{}, fmt.Errorf("exclusion dupliquée")
		}
		excludePatterns = append(excludePatterns, pattern)
	}
	if p.StrictPythonScope {
		if len(p.PythonRoots) == 0 {
			return Preview{}, fmt.Errorf("le périmètre strict exige des racines Python")
		}
		remaining := []string{}
		for _, f := range unclassified {
			excluded := false
			for _, dir := range p.ExcludedDirectories {
				if under(f, dir) && strings.HasSuffix(f, ".py") {
					excluded = true
					break
				}
			}
			if excluded {
				excludedPaths = append(excludedPaths, f)
				continue
			}
			remaining = append(remaining, f)
			if !strings.HasSuffix(f, ".py") {
				continue
			}
			for _, root := range p.PythonRoots {
				if under(f, root) {
					return Preview{}, fmt.Errorf("périmètre strict : %s n’est pas classé ; corrigez le classement avant approbation", f)
				}
			}
		}
		unclassified = remaining
	}
	read := map[string]bool{}
	for _, f := range p.ReadOnly {
		if !contains(s.PythonFiles, f) || read[f] {
			return Preview{}, fmt.Errorf("fichier Python de lecture invalide ou dupliqué")
		}
		found := false
		for dir := range selected {
			if under(f, dir) {
				found = true
			}
		}
		if !found {
			return Preview{}, fmt.Errorf("fichier de lecture hors des couches sélectionnées")
		}
		read[f] = true
	}
	readPatterns := []string{}
	for f := range read {
		pattern := f
		base := filepath.Base(f)
		if p.DynamicModules && (base == "read_model.py" || strings.HasSuffix(base, "_read_model.py")) {
			for dir, group := range selected {
				if under(f, dir) {
					candidate := moduleLayerPattern(dir, group)
					if candidate != dir+"/**" {
						if base == "read_model.py" {
							pattern = candidate + "/read_model.py"
						} else {
							pattern = candidate + "/*_read_model.py"
						}
					}
				}
			}
		}
		if !contains(readPatterns, pattern) {
			readPatterns = append(readPatterns, pattern)
		}
	}
	for _, pattern := range readPatterns {
		match := config.CompileArchitecturePattern(pattern)
		for _, f := range s.PythonFiles {
			if match(f) && !read[f] {
				return Preview{}, fmt.Errorf("le motif de lecture inclurait %s : confirmez ce fichier ou désactivez les motifs automatiques", f)
			}
		}
	}
	if p.StrictPaths && !p.TypeScriptAST && s.Coverage.Languages["TypeScript"].Discovered+s.Coverage.Languages["JavaScript"].Discovered > 0 {
		return Preview{}, fmt.Errorf("activez l’analyse approfondie JS/TS pour vérifier les chemins / enable deep JS/TS analysis to check paths")
	}
	var b strings.Builder
	b.WriteString("version: 1\nrequire_coverage: true\ndynamic_imports: true\n")
	if p.DynamicModules {
		b.WriteString("recursive_patterns: true\n")
	}
	if p.TypeScriptAST && (clientPresets[p.Preset] != nil || p.Preset == "mixed") {
		b.WriteString("deny_unverifiable_dynamic_imports: true\n")
	}
	if p.StrictPythonScope {
		scope := []string{}
		for _, root := range p.PythonRoots {
			if root == "." {
				scope = append(scope, "**/*.py")
			} else {
				scope = append(scope, root+"/**/*.py")
			}
		}
		fmt.Fprintf(&b, "coverage_scope: %s\n", yamlList(scope))
		if len(excludePatterns) > 0 {
			fmt.Fprintf(&b, "coverage_exclude: %s\n", yamlList(excludePatterns))
		}
	}
	if pyCount > 0 {
		fmt.Fprintf(&b, "python_roots: %s\n", yamlList(p.PythonRoots))
	}
	if p.TypeScriptAST {
		b.WriteString("typescript_ast: true\n")
	}
	if err := modulePolicy(&b, s, p); err != nil {
		return Preview{}, err
	}
	if len(p.ReadOnly) > 0 {
		fmt.Fprintf(&b, "read_only_python_paths: %s\n", yamlList(readPatterns))
	}
	b.WriteString("groups:\n")
	for _, g := range allowedRoles(p.Preset) {
		if len(p.Groups[g]) == 0 {
			continue
		}
		fmt.Fprintf(&b, "  %s:\n    paths: %s\n", g, yamlList(patterns[g]))
	}
	loops := p.StrictPaths || p.Cycles
	b.WriteString("rules:\n")
	for _, g := range []string{"domain", "application"} {
		if len(p.Groups[g]) == 0 {
			continue
		}
		deny := []string{"infrastructure"}
		if g == "domain" {
			deny = append(deny, "application")
		}
		if len(p.Groups["interfaces"]) > 0 {
			deny = append(deny, "interfaces")
		}
		fmt.Fprintf(&b, "  %s:\n    deny: %s\n", g, yamlList(deny))
		if p.StrictPaths {
			fmt.Fprintf(&b, "    deny_reachable: %s\n", yamlList(deny))
		}
		if loops {
			b.WriteString("    deny_cycles: true\n")
		}
		imports := []string{}
		if pyCount > 0 {
			imports = append(imports, "sqlalchemy", "psycopg", "psycopg2", "fastapi", "requests", "httpx", "aiohttp", "urllib.request", "urllib3", "http.client")
			if p.Preset != "ddd-clean" {
				imports = append(imports, "reportlab", "weasyprint", "fpdf", "openpyxl", "xlsxwriter", "pypdf")
			}
			b.WriteString("    deny_python_sql: true\n")
		}
		if p.TypeScriptAST {
			imports = append(imports, "axios", "node-fetch", "undici", "ky", "got", "node:http", "node:https")
			if pyCount == 0 {
				imports = append(imports, "http", "https")
			}
			b.WriteString("    deny_typescript_http: true\n")
		}
		if len(imports) > 0 {
			fmt.Fprintf(&b, "    deny_imports: %s\n", yamlList(imports))
		}
	}
	if p.Preset != "ddd-clean" && p.Preset != "mixed" && len(p.Groups["interfaces"]) > 0 && pyCount > 0 {
		b.WriteString("  interfaces:\n    deny_python_sql: true\n")
		fmt.Fprintf(&b, "    deny_imports: %s\n", yamlList([]string{"sqlalchemy", "psycopg", "psycopg2"}))
		if loops {
			b.WriteString("    deny_cycles: true\n")
		}
	} else if loops && len(p.Groups["interfaces"]) > 0 {
		b.WriteString("  interfaces:\n    deny_cycles: true\n")
	}
	if loops && len(p.Groups["infrastructure"]) > 0 {
		b.WriteString("  infrastructure:\n    deny_cycles: true\n")
	}
	writeClientRules(&b, p, pyCount > 0)
	yaml := b.String()
	if len(yaml) > 1<<20 {
		return Preview{}, fmt.Errorf("politique trop volumineuse")
	}
	if _, e := config.ParseArchitecturePolicy([]byte(yaml)); e != nil {
		return Preview{}, fmt.Errorf("la validation de la politique a échoué")
	}
	hash := sha256.Sum256([]byte(yaml))
	result := Preview{YAML: yaml, SHA256: hex.EncodeToString(hash[:]), Classified: classified, Unclassified: len(unclassified), UnclassifiedPaths: unclassified, Excluded: len(excludedPaths), ExcludedPaths: excludedPaths, Warnings: []string{
		"Proposition non approuvée : aucun contrôle de livraison ni référence Git n'a été activé.",
		"Les règles dépendent du périmètre sélectionné. Les contextes métier, alias TypeScript et règles métier nécessitent une revue spécifique.",
	}}
	if s.Coverage.UnsupportedFiles > 0 {
		result.Warnings = append(result.Warnings, "Des formats sans analyseur restent hors du classement.")
	}
	if !p.TypeScriptAST && s.Coverage.Languages["TypeScript"].Discovered+s.Coverage.Languages["JavaScript"].Discovered > 0 {
		result.Warnings = append(result.Warnings, "Analyse JS/TS limitée. Les contrôles HTTP et de cycles nécessitent le mode approfondi.")
	}
	if result.Excluded > 0 {
		result.Warnings = append(result.Warnings, "Des fichiers Python sont explicitement exclus du périmètre strict. Vérifiez ces exclusions avant approbation.")
	}
	if result.Unclassified > 0 {
		result.Warnings = append(result.Warnings, "Des sources inventoriées ne sont pas classées. Examiner leur rôle avant approbation.")
	}
	if p.DynamicModules {
		result.Warnings = append(result.Warnings, "Les motifs de modules couvrent les nouveaux dossiers de couches portant les mêmes noms ; les dossiers inédits restent à examiner.")
	}
	if !p.StrictPythonScope {
		result.Warnings = append(result.Warnings, "Les sources non classées restent hors du contrôle des couches ; ne pas interpréter ce résultat comme une certification complète.")
	}
	if p.TypeScriptAST {
		result.Warnings = append(result.Warnings, "L'analyse AST TypeScript requiert Node.js et TypeScript de confiance.")
	}
	return result, nil
}
func yamlList(values []string) string {
	v := append([]string(nil), values...)
	sort.Strings(v)
	for i := range v {
		v[i] = strconv.Quote(v[i])
	}
	return "[" + strings.Join(v, ", ") + "]"
}
