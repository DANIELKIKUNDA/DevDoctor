// Package tenantaudit is a warning-only static review of possible tenant-scope
// omissions. It does not connect to any database or establish an RLS guarantee.
package tenantaudit

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

type Table struct {
	Name         string   `json:"name"`
	TenantColumn string   `json:"tenant_column"`
	Models       []string `json:"models,omitempty"`
}
type Policy struct {
	Roots  []string `json:"roots"`
	Tables []Table  `json:"tables"`
}

type Finding struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	File        string `json:"file"`
	Line        int    `json:"line,omitempty"`
	Table       string `json:"table,omitempty"`
	Operation   string `json:"operation,omitempty"`
	Message     string `json:"message"`
	Occurrences int    `json:"occurrences,omitempty"`
	SampleLines []int  `json:"sample_lines,omitempty"`
}
type Report struct {
	CheckedFiles            int       `json:"checked_files"`
	CheckedSQL              int       `json:"checked_sql"`
	CheckedORM              int       `json:"checked_orm"`
	TenantSQL               int       `json:"tenant_sql"`
	TenantORM               int       `json:"tenant_orm"`
	DynamicExpressions      int       `json:"dynamic_expressions"`
	UnsupportedCount        int       `json:"unsupported_count"`
	UnsupportedPaths        []string  `json:"unsupported_paths"`
	UnsupportedPathsOmitted int       `json:"unsupported_paths_omitted"`
	ParseErrorCount         int       `json:"parse_error_count"`
	ExcludedPaths           []string  `json:"excluded_paths"`
	ExcludedPathsOmitted    int       `json:"excluded_paths_omitted"`
	LimitsReached           bool      `json:"limits_reached"`
	ExcludedDirectories     int       `json:"excluded_directories"`
	Findings                []Finding `json:"findings"`
	FindingCount            int       `json:"finding_count"`
	FindingsOmitted         int       `json:"findings_omitted"`
	ScanComplete            bool      `json:"scan_complete"`
	PythonProvider          string    `json:"python_provider"`
	RLSVerified             bool      `json:"rls_verified"`
	Coverage                []string  `json:"coverage"`
	DynamicFiles            int       `json:"dynamic_files"`
	DynamicSummariesOmitted int       `json:"dynamic_summaries_omitted"`
	dynamicByFile           map[string]*dynamicSummary
}

var namePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

func validName(value string) bool { return namePattern.MatchString(value) }
func validQualified(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if !validName(part) {
			return false
		}
	}
	return true
}
func validRoot(root string) bool {
	return root == "." || (root != "" && len(root) <= 512 && !path.IsAbs(root) && path.Clean(root) == root &&
		!strings.HasPrefix(root, "../") && root != ".." && !strings.ContainsAny(root, "\\:\x00\r\n") && !strings.Contains(root, "/../"))
}
func (p Policy) validate() (Policy, error) {
	if len(p.Roots) == 0 || len(p.Roots) > 32 {
		return Policy{}, fmt.Errorf("Indiquez 1 à 32 racines explicites relatives au projet.")
	}
	if len(p.Tables) == 0 || len(p.Tables) > 200 {
		return Policy{}, fmt.Errorf("Indiquez 1 à 200 tables explicitement rattachées à un compte ou une école.")
	}
	out := Policy{Roots: append([]string(nil), p.Roots...), Tables: append([]Table(nil), p.Tables...)}
	sort.Strings(out.Roots)
	for i, root := range out.Roots {
		if !validRoot(root) {
			return Policy{}, fmt.Errorf("Racine d’audit invalide.")
		}
		for j := 0; j < i; j++ {
			if out.Roots[j] == "." || strings.EqualFold(root, out.Roots[j]) || strings.HasPrefix(strings.ToLower(root), strings.ToLower(out.Roots[j])+"/") {
				return Policy{}, fmt.Errorf("Les racines d’audit se chevauchent.")
			}
		}
	}
	models := map[string]bool{}
	for i := range out.Tables {
		t := &out.Tables[i]
		if !validQualified(t.Name) || !validName(t.TenantColumn) || len(t.Models) > 50 {
			return Policy{}, fmt.Errorf("Inventaire de tables, colonnes ou modèles invalide.")
		}
		t.Name = strings.ToLower(t.Name)
		t.TenantColumn = strings.ToLower(t.TenantColumn)
		t.Models = append([]string(nil), t.Models...)
		for _, model := range t.Models {
			if !validQualified(model) || models[model] {
				return Policy{}, fmt.Errorf("Correspondance des modèles invalide ou ambiguë.")
			}
			models[model] = true
		}
		for j := 0; j < i; j++ {
			other := out.Tables[j].Name
			if other == t.Name || strings.HasSuffix(other, "."+t.Name) || strings.HasSuffix(t.Name, "."+other) {
				return Policy{}, fmt.Errorf("Inventaire des tables en double ou ambigu.")
			}
		}
	}
	return out, nil
}
func (p Policy) lookup(name string) *Table {
	name = strings.ToLower(name)
	for i := range p.Tables {
		t := &p.Tables[i]
		if name == t.Name || (!strings.Contains(t.Name, ".") && strings.HasSuffix(name, "."+t.Name)) {
			return t
		}
	}
	return nil
}

const maxFindings = 2000
const idRLSAdvisory = " Filtre par identifiant reconnu ; une politique RLS peut déjà protéger cette ligne. RLS non vérifiée : contrôler la politique active, les rôles, les paramètres et l’autorisation de cette opération."

func (r *Report) add(code, file string, line int, table, operation, message string) {
	r.FindingCount++
	if len(r.Findings) >= maxFindings {
		r.FindingsOmitted++
		return
	}
	r.Findings = append(r.Findings, Finding{Code: code, Severity: "warning", File: file, Line: line, Table: table, Operation: operation, Message: message})
}
func (r *Report) unsupported(file string) {
	r.UnsupportedCount++
	if len(r.UnsupportedPaths) < 200 {
		r.UnsupportedPaths = append(r.UnsupportedPaths, file)
	} else {
		r.UnsupportedPathsOmitted++
	}
}

type dynamicSummary struct {
	count int
	lines []int
}

func (r *Report) dynamic(file string, line int) {
	r.DynamicExpressions++
	if r.dynamicByFile == nil {
		r.dynamicByFile = map[string]*dynamicSummary{}
	}
	d := r.dynamicByFile[file]
	if d == nil {
		d = &dynamicSummary{}
		r.dynamicByFile[file] = d
	}
	d.count++
	if len(d.lines) < 8 {
		for _, v := range d.lines {
			if v == line {
				return
			}
		}
		d.lines = append(d.lines, line)
	}
}
func (r *Report) finishDynamic() {
	names := make([]string, 0, len(r.dynamicByFile))
	for file := range r.dynamicByFile {
		names = append(names, file)
	}
	sort.Strings(names)
	r.DynamicFiles = len(names)
	// Keep the unknown expressions separate from scoped-table findings.
	// At most 100 per-file summaries; exact occurrence count is preserved.
	for i, file := range names {
		d := r.dynamicByFile[file]
		if i >= 100 || len(r.Findings) >= maxFindings {
			r.DynamicSummariesOmitted++
			r.FindingCount++
			r.FindingsOmitted++
			continue
		}
		sort.Ints(d.lines)
		line := 0
		if len(d.lines) > 0 {
			line = d.lines[0]
		}
		r.add("TENANT_DYNAMIC_SQL", file, line, "", "dynamic", "Expressions SQL/ORM non résolues statiquement dans ce fichier ; vérifier les requêtes finales et les paramètres. Ce n’est pas une violation prouvée.")
		f := &r.Findings[len(r.Findings)-1]
		f.Occurrences = d.count
		f.SampleLines = d.lines
	}
	r.dynamicByFile = nil
}

func (r *Report) exclude(path string) {
	r.ExcludedDirectories++
	if len(r.ExcludedPaths) < 200 {
		r.ExcludedPaths = append(r.ExcludedPaths, path)
	} else {
		r.ExcludedPathsOmitted++
	}
}
