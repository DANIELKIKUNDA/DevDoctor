// Package audit aggregates independent, non-certifying static audits for the CLI and Studio.
// It never executes candidate scripts. Behavior replay has a separate explicit trust boundary.
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/businessaudit"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/routeaudit"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/tenantaudit"
)

const MaxPolicyBytes = 256 << 10

// ReadPolicy refuses special files and oversized inputs. These advisory policies
// never select an executable; behavior manifests use a separate pinned loader.
func ReadPolicy(path string) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxPolicyBytes {
		return nil, errors.New("fichier JSON ordinaire requis (256 Kio maximum)")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("configuration illisible")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) || !opened.Mode().IsRegular() {
		return nil, errors.New("configuration remplacée")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxPolicyBytes+1))
	if err != nil || len(data) > MaxPolicyBytes {
		return nil, errors.New("configuration illisible ou trop grande")
	}
	return data, nil
}

// Reject duplicate keys (including case variants, which Go's struct decoder
// treats as equivalent) before decoding a policy. This keeps what is displayed
// in the configuration from being silently overwritten by another field.
func uniqueJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var scan func(int) error
	scan = func(depth int) error {
		if depth > 32 {
			return errors.New("configuration JSON trop imbriquée")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				key, ok := k.(string)
				if !ok {
					return errors.New("clé JSON invalide")
				}
				key = strings.ToLower(key)
				if seen[key] {
					return errors.New("clé JSON dupliquée")
				}
				seen[key] = true
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for d.More() {
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
		default:
			return errors.New("structure JSON invalide")
		}
		end, e := d.Token()
		if e != nil {
			return e
		}
		if (delim == '{' && end != json.Delim('}')) || (delim == '[' && end != json.Delim(']')) {
			return errors.New("structure JSON invalide")
		}
		return nil
	}
	if e := scan(0); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("contenu après la configuration JSON")
	}
	return nil
}

func decode(data []byte, out any) error {
	if len(data) == 0 || len(data) > MaxPolicyBytes || len(bytes.TrimSpace(data)) == 0 || bytes.TrimSpace(data)[0] != '{' {
		return errors.New("configuration JSON objet requise")
	}
	if e := uniqueJSON(data); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return fmt.Errorf("configuration JSON invalide : %w", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("contenu après la configuration JSON")
	}
	return nil
}

// Run is intentionally advisory even when no observations are detected. A static
// audit cannot prove reachability, RLS, correctness, or correct aggregate boundaries.
func Run(ctx context.Context, project, kind string, data []byte) (any, error) {
	root, err := filepath.Abs(project)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, errors.New("projet indisponible")
	}
	if filepath.Dir(root) == root {
		return nil, errors.New("sélectionnez un dépôt, pas la racine du disque")
	}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return nil, errors.New("dossier de projet requis")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	switch kind {
	case "routes":
		var p routeaudit.Policy
		if err := decode(data, &p); err != nil {
			return nil, err
		}
		return routeaudit.Scan(ctx, root, p)
	case "tenants":
		var p tenantaudit.Policy
		if err := decode(data, &p); err != nil {
			return nil, err
		}
		return tenantaudit.Scan(ctx, root, p)
	case "business":
		var p businessaudit.Policy
		if err := decode(data, &p); err != nil {
			return nil, err
		}
		return businessaudit.ScanContext(ctx, root, p)
	default:
		return nil, errors.New("audit inconnu")
	}
}

type Metric struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}
type Observation struct {
	Code   string `json:"code,omitempty"`
	Label  string `json:"label"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Detail string `json:"detail,omitempty"`
}
type Summary struct {
	Title        string        `json:"title"`
	Metrics      []Metric      `json:"metrics"`
	Observations []Observation `json:"observations"`
	Notes        []string      `json:"notes"`
	Omitted      int           `json:"omitted"`
}

func readable(x any) string {
	s, ok := x.(string)
	if !ok {
		return ""
	}
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
	rs := []rune(s)
	if len(rs) > 300 {
		s = string(rs[:300]) + "…"
	}
	return s
}
func field(m map[string]any, names ...string) string {
	for _, n := range names {
		if s := readable(m[n]); s != "" {
			return s
		}
	}
	return ""
}
func list(x any) []any { a, _ := x.([]any); return a }
func number(x any) int { n, _ := x.(float64); return int(n) }

// Summarize creates the same compact French view for human CLI and browser.
// The full agent report is kept separate; no arbitrary source snippets are displayed.
func Summarize(kind string, result any) (Summary, error) {
	b, err := json.Marshal(result)
	if err != nil {
		return Summary{}, err
	}
	var m map[string]any
	if err = json.Unmarshal(b, &m); err != nil {
		return Summary{}, err
	}
	s := Summary{Metrics: []Metric{}, Observations: []Observation{}, Notes: []string{"Aide à la revue uniquement. Aucun résultat de cet audit ne certifie le logiciel."}}
	add := func(label string, keys ...string) {
		for _, k := range keys {
			if val, ok := m[k]; ok {
				if a, ok := val.([]any); ok {
					s.Metrics = append(s.Metrics, Metric{label, len(a)})
					return
				}
				if n, ok := val.(float64); ok {
					s.Metrics = append(s.Metrics, Metric{label, int(n)})
					return
				}
			}
		}
	}
	observe := func(key, label string) {
		for _, item := range list(m[key]) {
			v, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if len(s.Observations) >= 50 {
				s.Omitted++
				continue
			}
			path := field(v, "file", "path", "source_file")
			line := number(v["line"])
			d := field(v, "message", "reason", "correction", "description")
			if kind == "routes" {
				method := field(v, "method")
				route := field(v, "route", "pattern", "path")
				if method != "" {
					d = strings.TrimSpace(method + " " + route + " " + d)
				}
			}
			s.Observations = append(s.Observations, Observation{Label: label, File: path, Line: line, Detail: d, Code: field(v, "code")})
		}
	}
	switch kind {
	case "routes":
		s.Title = "Routes et interface utilisateur"
		if c, ok := m["coverage"].(map[string]any); ok {
			for _, x := range []struct{ label, key string }{{"Sources serveur analysées", "backend_analyzed"}, {"Sources serveur reconnues", "backend_files"}, {"Sources interface analysées", "frontend_analyzed"}, {"Sources interface reconnues", "frontend_files"}, {"Sources hors périmètre", "unscoped_files"}} {
				s.Metrics = append(s.Metrics, Metric{x.label, number(c[x.key])})
			}
			if c["scope_status"] != "complete" && c["scope_status"] != "selected_sources_analyzed" {
				s.Notes = append(s.Notes, "COUVERTURE LIMITÉE : vérification incomplète du périmètre des routes.")
			}
		}
		add("Opérations importées", "spec_operations")
		add("Appels avec exigences HTTP", "input_checks")
		add("Exigences d’authentification examinées", "auth_checks")
		add("Codes HTTP examinés", "status_checks")
		add("Réponses examinées", "response_checks")
		add("Appels avec contrat", "contract_calls")
		add("Points API à vérifier", "api_issues")
		observe("api_issues", "API")
		add("Routes déclarées", "declared_count", "declared")
		add("Routes rapprochées", "matched_count", "matched")
		add("Routes sans appel local résolu (total)", "potentially_unused_count", "potentially_unused")
		add("Aucune trace d’adresse détectée", "no_frontend_trace_count", "no_frontend_trace")
		add("Adresse repérée, appel non résolu", "address_without_resolved_call_count", "address_without_resolved_call")
		add("Usages externes déclarés", "external_count", "external")
		add("Cas non résolus", "unresolved_count", "unresolved")
		add("Cas non pris en charge", "unsupported_count", "unsupported")
		if _, split := m["no_frontend_trace"]; split {
			observe("no_frontend_trace", "Aucune trace d’adresse détectée")
			for _, item := range list(m["address_without_resolved_call"]) {
				v, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if len(s.Observations) >= 50 {
					s.Omitted++
					continue
				}
				route, _ := v["route"].(map[string]any)
				path, line := field(route, "file"), number(route["line"])
				if refs := list(v["evidence"]); len(refs) > 0 {
					if ev, ok := refs[0].(map[string]any); ok {
						path, line = field(ev, "file"), number(ev["line"])
					}
				}
				s.Observations = append(s.Observations, Observation{Label: "Adresse repérée, appel non résolu", File: path, Line: line, Detail: strings.TrimSpace(field(route, "method") + " " + field(route, "path"))})
			}
		} else {
			observe("potentially_unused", "Usage à vérifier")
		}
		observe("unresolved", "Référence non résolue")
		observe("unsupported", "Analyse limitée")
		add("Appels sans route rapprochée", "unmatched_calls")
		if len(list(m["api_issues"])) == 0 {
			observe("unmatched_calls", "Appel à vérifier")
		}
		s.Notes = append(s.Notes, "Une adresse repérée ne prouve pas un appel réellement exécuté ; une adresse non repérée peut servir à un client externe, un webhook ou un autre service. Ne supprimez jamais automatiquement une route.")
	case "tenants":
		s.Title = "Séparation des données entre établissements"
		add("Fichiers contrôlés", "checked_files")
		add("Opérations SQL repérées", "checked_sql")
		add("SQL concernant les tables retenues", "tenant_sql")
		add("Opérations ORM repérées", "checked_orm")
		add("Signalements", "finding_count", "findings")
		add("Expressions dynamiques", "dynamic_expressions")
		add("Fichiers concernés par les expressions dynamiques", "dynamic_files")
		add("Non pris en charge", "unsupported_count")
		add("Erreurs d’analyse", "parse_error_count")
		observe("findings", "Isolation à vérifier")
		for _, v := range list(m["unsupported_paths"]) {
			if len(s.Observations) >= 50 {
				s.Omitted++
				continue
			}
			s.Observations = append(s.Observations, Observation{Label: "Source non prise en charge", File: readable(v)})
		}
		s.Notes = append(s.Notes, "Une condition de filtre détectée ne prouve ni les droits d'accès, ni l'isolation RLS. Tester les permissions et les accès entre tenants sur une base fictive.")
	case "business":
		s.Title = "Règles métier potentiellement mal placées"
		add("Fichiers analysés", "files_scanned", "checked_files")
		add("Analyse syntaxique AST", "files_ast")
		add("Analyse lexicale limitée", "files_lexical")
		add("Fichiers non analysés", "files_skipped", "unsupported_count")
		add("Signalements", "total_findings", "finding_count", "findings")
		add("Sources non analysables", "files_unavailable")
		observe("unavailable", "Source non analysable")
		if total := number(m["total_findings"]); total > len(list(m["findings"])) {
			s.Omitted += total - len(list(m["findings"]))
		}
		observe("findings", "À relire avec le responsable métier")
		s.Notes = append(s.Notes, "Les calculs et conditions peuvent être légitimes dans l'application ou l'interface. Aucun reclassement automatique.")
	default:
		return Summary{}, errors.New("audit inconnu")
	}
	for _, key := range []string{"findings_omitted", "unsupported_paths_omitted", "dynamic_summaries_omitted", "observations_omitted", "omitted"} {
		s.Omitted += number(m[key])
	}
	if m["status"] == "partial" || m["status"] == "unavailable" || m["scan_complete"] == false || m["truncated"] == true || number(m["parse_error_count"]) > 0 || number(m["unsupported_count"]) > 0 || len(list(m["unsupported"])) > 0 || len(list(m["unresolved"])) > 0 || m["unavailable"] == true || len(list(m["unavailable"])) > 0 {
		s.Notes = append(s.Notes, "COUVERTURE LIMITÉE : des cas n'ont pas pu être vérifiés. Consultez les détails.")
	}
	for _, v := range append(list(m["limitations"]), list(m["coverage"])...) {
		if x := readable(v); x != "" && len(s.Notes) < 12 {
			s.Notes = append(s.Notes, x)
		}
	}
	return s, nil
}
