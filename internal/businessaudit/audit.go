// Package businessaudit provides nonblocking, heuristic review suggestions.
// It never imports or evaluates candidate project code.
package businessaudit

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

//go:embed python_ast.py
var pythonHelper string

//go:embed typescript_ast.cjs
var typescriptHelper string

type Policy struct {
	Roots         []string `json:"roots,omitempty"`
	IncludeLayers []string `json:"include_layers,omitempty"`
	ExcludePaths  []string `json:"exclude_paths,omitempty"`
	MaxFindings   int      `json:"max_findings,omitempty"`
}
type Finding struct {
	Code     string `json:"code"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Layer    string `json:"layer"`
	Message  string `json:"message"`
	Evidence string `json:"evidence"`
	Severity string `json:"severity"`
}
type Unavailable struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}
type Report struct {
	Status           string        `json:"status"`
	Findings         []Finding     `json:"findings"`
	FilesScanned     int           `json:"files_scanned"`
	FilesSkipped     int           `json:"files_skipped"`
	FilesEligible    int           `json:"files_eligible"`
	FilesUnavailable int           `json:"files_unavailable"`
	Unavailable      []Unavailable `json:"unavailable"`
	Truncated        bool          `json:"truncated"`
	TotalFindings    int           `json:"total_findings"`
	Scope            Policy        `json:"scope"`
	Limitations      []string      `json:"limitations"`

	FilesAST     int `json:"files_ast"`
	FilesLexical int `json:"files_lexical"`
}
type signal struct {
	Code string `json:"code"`
	Line int    `json:"line"`
}
type pythonItem struct {
	Signals []signal `json:"signals"`
	Error   string   `json:"error"`
	Total   int      `json:"total"`
}

var labels = map[string][2]string{
	"BUSINESS_MONEY_CALCULATION": {"Calcul financier possible hors domaine ; vérifier qui possède cette règle.", "Opération arithmétique avec un identifiant financier."},
	"BUSINESS_FIXED_THRESHOLD":   {"Seuil métier possible hors domaine ; vérifier si la règle appartient au domaine.", "Comparaison entre un indicateur métier et un nombre constant."},
	"BUSINESS_COMPLEX_CONDITION": {"Décision métier composée possible hors domaine ; examiner sa responsabilité.", "Condition composée avec plusieurs critères métier."},
}
var ignored = map[string]bool{".git": true, "node_modules": true, ".venv": true, "venv": true, "vendor": true, "dist": true, "build": true, "__pycache__": true, ".cache": true, "tests": true, "test": true, "fixtures": true, "ui": true, "views": true, "components": true, "validation": true, "validators": true, "composition": true, "bootstrap": true, "wiring": true, "generated": true, "migrations": true}

const maxFile = 512 << 10
const maxBatch = 24 << 20
const maxFiles = 10000

func cleanRelative(p string) (string, error) {
	p = filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
	if p == "." {
		return p, nil
	}
	if p == "" || p == ".." || strings.HasPrefix(p, "../") || filepath.IsAbs(p) || strings.Contains(p, ":") || strings.Contains(p, "\\") {
		return "", errors.New("scope must be project-relative")
	}
	return p, nil
}
func inside(path, root string) bool {
	return root == "." || path == root || strings.HasPrefix(path, root+"/")
}
func Scan(project string, policies ...Policy) (Report, error) {
	return ScanContext(context.Background(), project, policies...)
}

func ScanContext(ctx context.Context, project string, policies ...Policy) (Report, error) {
	p := Policy{}
	if len(policies) > 1 {
		return Report{}, errors.New("only one audit policy accepted")
	}
	if len(policies) == 1 {
		p = policies[0]
	}
	if len(p.Roots) == 0 {
		p.Roots = []string{"."}
	}
	if len(p.IncludeLayers) == 0 {
		p.IncludeLayers = []string{"application", "api", "interfaces", "interface"}
	}
	if p.MaxFindings == 0 {
		p.MaxFindings = 200
	}
	if p.MaxFindings < 1 || p.MaxFindings > 2000 {
		return Report{}, errors.New("max_findings must be between 1 and 2000")
	}
	p.Roots = append([]string(nil), p.Roots...)
	p.ExcludePaths = append([]string(nil), p.ExcludePaths...)
	p.IncludeLayers = append([]string(nil), p.IncludeLayers...)
	for _, list := range [][]string{p.Roots, p.ExcludePaths} {
		for i, v := range list {
			if v == "" {
				return Report{}, errors.New("empty scope")
			}
			c, e := cleanRelative(v)
			if e != nil {
				return Report{}, e
			}
			list[i] = c
		}
	}
	layers := map[string]bool{}
	for _, l := range p.IncludeLayers {
		if l == "" || strings.ContainsAny(l, "/\\:") || l == "." || l == ".." {
			return Report{}, errors.New("layer must be a directory name")
		}
		layers[strings.ToLower(l)] = true
	}
	r := Report{Status: "complete", Findings: []Finding{}, Unavailable: []Unavailable{}, Scope: p, Limitations: []string{"Conseils non bloquants, pas une certification DDD ni une preuve d’erreur métier.", "Python et TypeScript/JavaScript : AST sans résolution de types. Repli lexical limité explicitement indiqué. Autres langages non analysés.", "Les noms métier sont des indices ; règles métier sans ces noms et calculs indirects peuvent être manqués.", "Les tests, dossiers UI, validation, composition et techniques sont exclus par défaut; aucun contenu brut de source n’est reproduit."}}
	project, e := filepath.Abs(project)
	if e != nil {
		return r, e
	}
	project, e = filepath.EvalSymlinks(project)
	if e != nil {
		return r, e
	}
	unavailable := func(path, reason string) {
		r.FilesUnavailable++
		r.Status = "partial"
		if len(r.Unavailable) < 200 {
			r.Unavailable = append(r.Unavailable, Unavailable{path, reason})
		} else {
			r.Truncated = true
		}
	}
	layerFor := func(rel string) string {
		for _, s := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
			s = strings.ToLower(s)
			if layers[s] {
				return s
			}
		}
		return ""
	}
	// Canonical root validation: never follow symlinks out of selected project.
	for _, root := range p.Roots {
		q := filepath.Join(project, filepath.FromSlash(root))
		real, e := filepath.EvalSymlinks(q)
		if e != nil {
			return r, e
		}
		if real != q {
			return r, errors.New("scope root cannot traverse links")
		}
		i, e := os.Stat(q)
		if e != nil || !i.IsDir() {
			return r, errors.New("scope root must be a directory")
		}
	}
	python := map[string][]byte{}
	javascript := map[string][]byte{}
	var bytesUsed int64
	add := func(rel string, ss []signal) {
		for _, s := range ss {
			l, ok := labels[s.Code]
			if !ok || s.Line < 1 {
				continue
			}
			r.TotalFindings++
			if len(r.Findings) < p.MaxFindings {
				r.Findings = append(r.Findings, Finding{Code: s.Code, File: rel, Line: s.Line, Layer: layerFor(filepath.FromSlash(rel)), Message: l[0], Evidence: l[1], Severity: "warning"})
			} else {
				r.Truncated = true
			}
		}
	}
	err := filepath.WalkDir(project, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, e := filepath.Rel(project, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if err != nil {
			unavailable(rel, "lecture impossible")
			return nil
		}
		if rel == "." {
			return nil
		}
		for _, x := range p.ExcludePaths {
			if inside(rel, x) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				r.FilesSkipped++
				return nil
			}
		}
		scoped := false
		for _, x := range p.Roots {
			if inside(rel, x) || inside(x, rel) {
				scoped = true
				break
			}
		}
		if !scoped {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			r.FilesSkipped++
			return nil
		}
		if d.IsDir() {
			if ignored[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if layerFor(filepath.FromSlash(rel)) == "" {
			return nil
		}
		base := strings.ToLower(d.Name())
		if strings.HasPrefix(base, "test_") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || strings.HasSuffix(base, "_test.py") || strings.HasPrefix(base, "validate_") || strings.HasPrefix(base, "validator") || strings.HasPrefix(base, "composition") || strings.HasPrefix(base, "bootstrap") || strings.HasPrefix(base, "wiring") || strings.HasPrefix(base, "dto") {
			r.FilesSkipped++
			return nil
		}
		ext := strings.ToLower(filepath.Ext(base))
		switch ext {
		case ".py", ".ts", ".js", ".mts", ".cts", ".mjs", ".cjs", ".tsx", ".jsx":
		case ".go", ".java", ".cs", ".php", ".rb", ".rs", ".kt", ".swift", ".pyi", ".pyw":
			r.FilesEligible++
			unavailable(rel, "langage non pris en charge")
			return nil
		default:
			return nil
		}
		r.FilesEligible++
		if r.FilesEligible > maxFiles {
			unavailable(rel, "limite de 10 000 fichiers atteinte")
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() || info.Size() > maxFile || bytesUsed+info.Size() > maxBatch {
			unavailable(rel, "fichier inaccessible, non régulier ou limite de taille atteinte")
			return nil
		}
		// Revalidate every path before opening; no link traversal.
		actual, e := filepath.EvalSymlinks(path)
		if e != nil || actual != path {
			unavailable(rel, "lien ou chemin modifié")
			return nil
		}
		f, e := os.Open(path)
		if e != nil {
			unavailable(rel, "lecture impossible")
			return nil
		}
		fi, e := f.Stat()
		if e != nil || !os.SameFile(info, fi) {
			f.Close()
			unavailable(rel, "fichier modifié")
			return nil
		}
		b, e := io.ReadAll(io.LimitReader(f, maxFile+1))
		f.Close()
		if e != nil || len(b) > maxFile || int64(len(b)) != info.Size() {
			unavailable(rel, "lecture incomplète")
			return nil
		}
		bytesUsed += int64(len(b))
		if ext == ".py" {
			python[rel] = b
		} else {
			javascript[rel] = b
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	if len(python) > 0 {
		ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		results, e := parsePython(ctx, project, python)
		paths := make([]string, 0, len(python))
		for path := range python {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			item, ok := results[path]
			if e != nil || !ok || item.Error != "" {
				unavailable(path, "analyse AST Python indisponible ou syntaxe non prise en charge")
				continue
			}
			r.FilesScanned++
			r.FilesAST++
			add(path, item.Signals)
			if item.Total > len(item.Signals) {
				r.TotalFindings += item.Total - len(item.Signals)
				r.Truncated = true
			}
		}
	}
	if len(javascript) > 0 {
		sub, cancel := context.WithTimeout(ctx, 45*time.Second)
		results, err := parseTypeScript(sub, project, javascript)
		cancel()
		paths := make([]string, 0, len(javascript))
		for path := range javascript {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			if err != nil {
				ext := strings.ToLower(filepath.Ext(path))
				if ext == ".tsx" || ext == ".jsx" {
					unavailable(path, "analyse AST TypeScript indisponible ; JSX non pris en charge par le repli lexical")
					continue
				}
				signals, ok := lexical(string(javascript[path]))
				if !ok {
					unavailable(path, "analyse AST TypeScript indisponible ; syntaxe lexicale non prise en charge")
					continue
				}
				r.Status = "partial"
				r.FilesScanned++
				r.FilesLexical++
				add(path, signals)
				continue
			}
			item, ok := results[path]
			if !ok || item.Error != "" {
				unavailable(path, "analyse AST TypeScript indisponible ou syntaxe invalide")
				continue
			}
			r.FilesScanned++
			r.FilesAST++
			add(path, item.Signals)
			if item.Total > len(item.Signals) {
				r.TotalFindings += item.Total - len(item.Signals)
				r.Truncated = true
			}
		}
	}

	sort.Slice(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Code < b.Code
	})
	if r.FilesScanned == 0 {
		r.Status = "unavailable"
	}
	return r, nil
}
func parsePython(ctx context.Context, project string, sources map[string][]byte) (map[string]pythonItem, error) {
	var interpreter string
	for _, name := range []string{"python3", "python"} {
		p, e := exec.LookPath(name)
		if e != nil || !filepath.IsAbs(p) {
			continue
		}
		p, e = filepath.EvalSymlinks(p)
		if e != nil {
			continue
		}
		rel, e := filepath.Rel(project, p)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		interpreter = p
		break
	}
	if interpreter == "" {
		return nil, errors.New("trusted Python unavailable")
	}
	payload, e := json.Marshal(sources)
	if e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, interpreter, "-I", "-S", "-c", pythonHelper)
	cmd.Dir = filepath.Dir(interpreter)
	cmd.Stdin = bytes.NewReader(payload)
	b, e := cmd.Output()
	if e != nil {
		return nil, e
	}
	var out map[string]pythonItem
	if e = json.Unmarshal(b, &out); e != nil {
		return nil, fmt.Errorf("invalid AST response: %w", e)
	}
	return out, nil
}
