package tenantaudit

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed python_ast.py
var pythonAnalyzer string

type pythonSQL struct {
	Line    int    `json:"line"`
	Text    string `json:"text"`
	Dynamic bool   `json:"dynamic"`
}
type pythonORMRef struct {
	Name   string `json:"name"`
	Scoped bool   `json:"scoped"`
}
type pythonORM struct {
	Line             int            `json:"line"`
	Operation        string         `json:"operation"`
	Refs             []pythonORMRef `json:"refs"`
	Uncertain        bool           `json:"uncertain"`
	TenantAssignment bool           `json:"tenant_assignment"`
}
type pythonReport struct {
	SQL     []pythonSQL `json:"sql"`
	ORM     []pythonORM `json:"orm"`
	Unknown []int       `json:"unknown"`
	Error   string      `json:"error"`
}

const maxFiles = 10000
const maxFileBytes = 2 << 20
const maxTotalBytes = 64 << 20

func pathInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
func safeRelative(name string) bool {
	return utf8.ValidString(name) && len(name) <= 512 && validRoot(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}
func readRegular(path string, info os.FileInfo) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) || actual.Size() > maxFileBytes {
		return nil, fmt.Errorf("Source modifiée ou limite dépassée.")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil || len(data) > maxFileBytes {
		return nil, fmt.Errorf("Source illisible ou limite dépassée.")
	}
	return data, nil
}

// Scan inspects explicit local roots and an externally trusted table inventory.
// Findings are warning-only hypotheses; successful execution is not proof of
// isolation, authorization, RLS, actual bound values, or executed SQL.
func Scan(ctx context.Context, project string, policy Policy) (Report, error) {
	r := Report{ScanComplete: true, PythonProvider: "not_needed", RLSVerified: false, Findings: []Finding{}, UnsupportedPaths: []string{}, ExcludedPaths: []string{}, Coverage: []string{
		"Analyse statique AST Python et texte SQL uniquement ; racines et tables explicitement configurées.",
		"Les filtres reconnus sont des indices syntaxiques, pas une preuve de provenance des paramètres, d’autorisation ni d’isolation à l’exécution.",
		"SQL calculé, ORM complexe/non reconnu et langages non pris en charge nécessitent une revue indépendante.",
		"Aucune connexion à la base, aucune vérification RLS, aucune exécution du code du projet ; tous les signalements sont des avertissements.",
	}}
	p, err := policy.validate()
	if err != nil {
		return r, err
	}
	root, err := filepath.Abs(project)
	if err != nil {
		return r, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return r, err
	}
	py := map[string][]byte{}
	total := 0
	files := 0
	entries := 0
	limitHit := false
	for _, scope := range p.Roots {
		dir := filepath.Join(root, filepath.FromSlash(scope))
		resolved, e := filepath.EvalSymlinks(dir)
		if e != nil || resolved != dir || !pathInside(root, resolved) {
			return r, fmt.Errorf("Racine d’audit indisponible, liée ou hors projet.")
		}
		st, e := os.Stat(dir)
		if e != nil || !st.IsDir() {
			return r, fmt.Errorf("La racine d’audit doit être un dossier.")
		}
		e = filepath.WalkDir(dir, func(filename string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			rel, e := filepath.Rel(root, filename)
			if e != nil {
				return e
			}
			rel = filepath.ToSlash(rel)
			entries++
			if entries > 100000 {
				r.ScanComplete = false
				r.LimitsReached = true
				limitHit = true
				return filepath.SkipAll
			}
			if d.Type()&os.ModeSymlink != 0 {
				if safeRelative(rel) {
					r.unsupported(rel)
				} else {
					r.unsupported("<chemin masqué>")
				}
				r.ScanComplete = false
				return nil
			}
			if d.IsDir() {
				if filename != dir {
					switch d.Name() {
					case ".git", "node_modules", ".venv", "__pycache__", ".devdoctor-state", "dist", "build", "migrations", "alembic":
						if safeRelative(rel) {
							r.exclude(rel)
						} else {
							r.exclude("<chemin masqué>")
						}
						return filepath.SkipDir
					}
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(filename))
			switch ext {
			case ".py", ".sql":
			case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".java", ".cs", ".php", ".rb", ".go", ".rs", ".kt", ".pyw", ".pyi", ".vue", ".svelte":
				if safeRelative(rel) {
					r.unsupported(rel)
				} else {
					r.unsupported("<chemin masqué>")
				}
				return nil
			default:
				return nil
			}
			files++
			if files > maxFiles {
				r.ScanComplete = false
				r.LimitsReached = true
				limitHit = true
				return filepath.SkipAll
			}
			if !safeRelative(rel) {
				r.unsupported("<chemin masqué>")
				r.ScanComplete = false
				return nil
			}
			info, e := d.Info()
			if e != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes || info.Size() < 0 {
				r.unsupported(rel)
				r.ScanComplete = false
				return nil
			}
			if int(info.Size()) > maxTotalBytes-total {
				r.unsupported(rel)
				r.ScanComplete = false
				r.LimitsReached = true
				limitHit = true
				return filepath.SkipAll
			}
			data, e := readRegular(filename, info)
			if e != nil {
				r.unsupported(rel)
				r.ScanComplete = false
				return nil
			}
			if len(data) > maxTotalBytes-total {
				r.unsupported(rel)
				r.ScanComplete = false
				r.LimitsReached = true
				limitHit = true
				return filepath.SkipAll
			}
			total += len(data)
			if ext == ".py" {
				py[rel] = data
			} else {
				r.CheckedFiles++
				auditSQL(&r, p, rel, 1, string(data), false)
			}
			return nil
		})
		if e != nil {
			return r, e
		}
		if limitHit || files > maxFiles || total >= maxTotalBytes {
			break
		}
	}
	if len(py) > 0 {
		results, e := scanPython(ctx, root, py, p.Tables)
		if e != nil {
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
			r.ScanComplete = false
			r.PythonProvider = "failed"
			if errors.Is(e, errPythonUnavailable) {
				r.PythonProvider = "unavailable"
				r.Coverage = append(r.Coverage, "Python 3 de confiance indisponible : sources Python non analysées.")
			}
			if r.PythonProvider == "failed" {
				r.Coverage = append(r.Coverage, "Analyse Python isolée interrompue ou non aboutie : sources Python non analysées.")
			}
			names := make([]string, 0, len(py))
			for rel := range py {
				names = append(names, rel)
			}
			sort.Strings(names)
			for _, rel := range names {
				r.unsupported(rel)
			}
		} else {
			r.PythonProvider = "available"

			names := make([]string, 0, len(py))
			for rel := range py {
				names = append(names, rel)
			}
			sort.Strings(names)
			for _, rel := range names {
				a, ok := results[rel]
				if !ok || a.Error != "" {
					r.ParseErrorCount++
					r.ScanComplete = false
					r.add("TENANT_PARSE_UNSUPPORTED", rel, 1, "", "python", "AST Python non analysable ; périmètre d’école/compte non vérifié.")
					continue
				}
				r.CheckedFiles++
				for _, q := range a.SQL {
					auditSQL(&r, p, rel, q.Line, q.Text, q.Dynamic)
				}
				for _, q := range a.ORM {
					r.CheckedORM++
					r.TenantORM++
					for _, ref := range q.Refs {
						table := p.lookup(ref.Name)
						if table == nil {
							continue
						}
						if q.TenantAssignment {
							r.add("TENANT_WRITE_TENANT_COLUMN", rel, q.Line, table.Name, q.Operation, "Mise à jour ORM de la colonne d’école/compte ; vérifier que le rattachement ne change pas involontairement.")
						}
						if ref.Scoped && !q.Uncertain {
							continue
						}
						if q.Uncertain {
							r.add("TENANT_SCOPE_UNVERIFIABLE", rel, q.Line, table.Name, q.Operation, "Périmètre ORM calculé ou construit progressivement : revue nécessaire.")
							continue
						}
						code := "TENANT_PREDICATE_MISSING"
						msg := "Aucune égalité directe d’école/compte reconnue dans cette requête ORM configurée."
						switch q.Operation {
						case "update", "delete", "insert":
							code = "TENANT_WRITE_SCOPE_MISSING"
							msg = "Écriture ORM sans filtre ni valeur explicite d’école/compte reconnue."
						}
						r.add(code, rel, q.Line, table.Name, q.Operation, msg)
					}
				}
				for _, line := range a.Unknown {
					r.dynamic(rel, line)
				}
			}
		}
	}
	r.finishDynamic()
	if r.CheckedFiles == 0 {
		r.ScanComplete = false
		r.Coverage = append(r.Coverage, "Aucune source SQL/Python reconnue n’a été analysée dans le périmètre choisi.")
	}
	if r.UnsupportedCount > 0 || r.ParseErrorCount > 0 || r.DynamicExpressions > 0 {
		r.ScanComplete = false
	}
	sort.Strings(r.UnsupportedPaths)
	sort.Strings(r.ExcludedPaths)
	sort.SliceStable(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Table < b.Table
	})
	return r, nil
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, fmt.Errorf("Limite de sortie de l’analyseur dépassée.")
	}
	return b.Buffer.Write(p)
}

var errPythonUnavailable = errors.New("L’audit exige un Python 3 de confiance hors du projet candidat.")

func scanPython(ctx context.Context, root string, sources map[string][]byte, tables []Table) (map[string]pythonReport, error) {
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python", "python3"}
	}
	var interpreter string
	for _, name := range names {
		p, e := exec.LookPath(name)
		if e != nil {
			continue
		}
		p, e = filepath.Abs(p)
		if e != nil {
			continue
		}
		p, e = filepath.EvalSymlinks(p)
		if e != nil || pathInside(root, p) {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 5*time.Second)
		cmd := exec.CommandContext(probe, p, "-I", "-S", "-c", "import ast,sys; print('devdoctor-python3' if sys.version_info.major==3 else 'unsupported')")
		cmd.Dir = filepath.Dir(p)
		out, e := cmd.Output()
		cancel()
		if e == nil && strings.TrimSpace(string(out)) == "devdoctor-python3" {
			interpreter = p
			break
		}
	}
	if interpreter == "" {
		return nil, errPythonUnavailable
	}
	payload, e := json.Marshal(struct {
		Sources map[string][]byte `json:"sources"`
		Tables  []Table           `json:"tables"`
	}{sources, tables})
	if e != nil {
		return nil, e
	}
	sub, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(sub, interpreter, "-I", "-S", "-c", pythonAnalyzer)
	cmd.Dir = filepath.Dir(interpreter)
	cmd.Stdin = bytes.NewReader(payload)
	out := boundedBuffer{limit: 128 << 20}
	cmd.Stdout = &out
	if e = cmd.Run(); e != nil {
		return nil, fmt.Errorf("L’analyse Python isolée n’a pas abouti.")
	}
	var results map[string]pythonReport
	if e = json.Unmarshal(out.Bytes(), &results); e != nil {
		return nil, fmt.Errorf("Réponse de l’analyse Python invalide.")
	}
	return results, nil
}
