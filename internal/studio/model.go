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
type Proposal struct {
	Preset        string              `json:"preset"`
	Groups        map[string][]string `json:"groups"`
	PythonRoots   []string            `json:"python_roots"`
	ReadOnly      []string            `json:"read_only"`
	TypeScriptAST bool                `json:"typescript_ast"`
}
type Preview struct {
	YAML         string   `json:"yaml"`
	SHA256       string   `json:"sha256"`
	Classified   int      `json:"classified"`
	Unclassified int      `json:"unclassified"`
	Warnings     []string `json:"warnings"`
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
	entries := 0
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
		entries++
		if entries > 100000 {
			return fmt.Errorf("project metadata limit exceeded")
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
		if !d.Type().IsRegular() || !safe(rel) || strings.HasSuffix(rel, "_test.go") || !source(rel) {
			return nil
		}
		if len(s.files) >= 20000 {
			return fmt.Errorf("project source metadata limit exceeded")
		}
		s.files = append(s.files, rel)
		py := strings.HasSuffix(strings.ToLower(rel), ".py")
		if py {
			s.PythonFiles = append(s.PythonFiles, rel)
		}
		for dir := filepath.ToSlash(filepath.Dir(rel)); dir != "."; dir = filepath.ToSlash(filepath.Dir(dir)) {
			if dirs[dir] == nil {
				if len(dirs) >= 3000 {
					return fmt.Errorf("project directory metadata limit exceeded")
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
	s.Quality = discoverQuality(abs)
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
	switch strings.ToLower(filepath.Ext(p)) {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".py":
		return true
	}
	return false
}
func suggestion(base string) string {
	switch strings.ToLower(base) {
	case "domain", "domaine":
		return "domain"
	case "application", "usecases", "use-cases":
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

func (s Snapshot) Propose(p Proposal) (Preview, error) {
	if p.Preset != "ddd-clean" && p.Preset != "hexagonal" && p.Preset != "cqrs" {
		return Preview{}, fmt.Errorf("choisir un modèle proposé")
	}
	dirs := map[string]Directory{}
	for _, d := range s.Directories {
		dirs[d.Path] = d
	}
	selected := map[string]string{}
	for group, paths := range p.Groups {
		if !contains(layers, group) {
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
	for _, g := range layers[:3] {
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
	var classified, pyCount int
	for _, f := range s.files {
		for dir := range selected {
			if under(f, dir) {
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
	var b strings.Builder
	b.WriteString("version: 1\nrequire_coverage: true\n")
	if pyCount > 0 {
		fmt.Fprintf(&b, "python_roots: %s\n", yamlList(p.PythonRoots))
	}
	if p.TypeScriptAST {
		b.WriteString("typescript_ast: true\n")
	}
	if len(p.ReadOnly) > 0 {
		fmt.Fprintf(&b, "read_only_python_paths: %s\n", yamlList(p.ReadOnly))
	}
	b.WriteString("groups:\n")
	for _, g := range layers {
		if len(p.Groups[g]) == 0 {
			continue
		}
		paths := []string{}
		for _, d := range p.Groups[g] {
			paths = append(paths, d+"/**")
		}
		fmt.Fprintf(&b, "  %s:\n    paths: %s\n", g, yamlList(paths))
	}
	b.WriteString("rules:\n")
	for _, g := range []string{"domain", "application"} {
		deny := []string{"infrastructure"}
		if g == "domain" {
			deny = append(deny, "application")
		}
		if len(p.Groups["interfaces"]) > 0 {
			deny = append(deny, "interfaces")
		}
		fmt.Fprintf(&b, "  %s:\n    deny: %s\n", g, yamlList(deny))
		imports := []string{}
		if pyCount > 0 {
			imports = append(imports, "sqlalchemy", "psycopg", "psycopg2", "fastapi", "requests", "httpx", "aiohttp", "urllib.request", "urllib3", "http.client")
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
	yaml := b.String()
	if len(yaml) > 1<<20 {
		return Preview{}, fmt.Errorf("politique trop volumineuse")
	}
	if _, e := config.ParseArchitecturePolicy([]byte(yaml)); e != nil {
		return Preview{}, fmt.Errorf("la validation de la politique a échoué")
	}
	hash := sha256.Sum256([]byte(yaml))
	result := Preview{YAML: yaml, SHA256: hex.EncodeToString(hash[:]), Classified: classified, Unclassified: s.Sources - classified, Warnings: []string{
		"Proposition non approuvée : aucun contrôle de livraison ni référence Git n'a été activé.",
		"Les règles dépendent du périmètre sélectionné. Les contextes métier, alias TypeScript et règles métier nécessitent une revue spécifique.",
	}}
	if result.Unclassified > 0 {
		result.Warnings = append(result.Warnings, "Des sources inventoriées ne sont pas classées. Examiner leur rôle avant approbation.")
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
