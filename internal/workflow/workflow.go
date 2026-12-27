// Package workflow implements a bounded, advisory correction cycle. It does
// not edit code, invoke an agent, execute arbitrary commands or certify release.
package workflow

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	SchemaVersion         = 1
	DefaultMaxCorrections = 2
	MaxCorrections        = 10
	MaxFindings           = 100
	MaxElapsedMS          = 24 * 60 * 60 * 1000
)

type Pins struct {
	Kind           string `json:"kind"`
	ApprovalPath   string `json:"approval_path"`
	ApprovalSHA256 string `json:"approval_sha256"`
	PolicyPath     string `json:"policy_path"`
	PolicySHA256   string `json:"policy_sha256"`
	BaseCommit     string `json:"base_commit"`
}

type Finding struct {
	CheckID string `json:"check_id,omitempty"`
	Code    string `json:"code"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
}

// CheckResult is the compact observation from a fresh, independently executed
// static review. A caller must not treat arbitrary agent-supplied JSON as
// verification. For a blocked/incomplete observation, digest may be absent.
type CheckResult struct {
	SessionID       string    `json:"session_id,omitempty"`
	ExpectedChecks  *int      `json:"expected_checks,omitempty"`
	Kind            string    `json:"kind"`
	Status          string    `json:"status"`
	WorktreeSHA256  string    `json:"worktree_sha256,omitempty"`
	ApprovalSHA256  string    `json:"approval_sha256"`
	PolicySHA256    string    `json:"policy_sha256"`
	BaseCommit      string    `json:"base_commit"`
	CoverageStatus  string    `json:"coverage_status,omitempty"`
	Findings        []Finding `json:"findings"`
	FindingsOmitted int       `json:"findings_omitted,omitempty"`
	ElapsedMS       int64     `json:"elapsed_ms"`
}

type Session struct {
	SchemaVersion  int           `json:"schema_version"`
	ID             string        `json:"session_id"`
	Project        string        `json:"project"`
	Pins           Pins          `json:"pins"`
	MaxCorrections int           `json:"max_corrections"`
	Checks         int           `json:"checks"`
	Rechecks       int           `json:"rechecks"`
	Corrections    int           `json:"corrections"`
	ElapsedMS      int64         `json:"elapsed_ms"`
	State          string        `json:"state"`
	Reason         string        `json:"reason,omitempty"`
	History        []CheckResult `json:"history"`
}

type Decision struct {
	Kind              string    `json:"kind"`
	SchemaVersion     int       `json:"schema_version"`
	SessionID         string    `json:"session_id"`
	Action            string    `json:"action"`
	Reason            string    `json:"reason"`
	Instruction       string    `json:"instruction"`
	State             string    `json:"state"`
	Checks            int       `json:"checks"`
	Rechecks          int       `json:"rechecks"`
	Corrections       int       `json:"corrections"`
	MaxCorrections    int       `json:"max_corrections"`
	ElapsedMS         int64     `json:"elapsed_ms"`
	TotalFindings     int       `json:"total_findings"`
	Findings          []Finding `json:"findings"`
	FindingsOmitted   int       `json:"findings_omitted,omitempty"`
	CoverageStatus    string    `json:"coverage_status,omitempty"`
	AdvisoryOnly      bool      `json:"advisory_only"`
	DeliveryCertified bool      `json:"delivery_certified"`
}

var shaPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var commitPattern = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var checkIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,79}$`)

func (s Session) Terminal() bool { return s.State == "stopped" || s.State == "review_ready" }

func newSession(project, id string, p Pins, max int) (Session, error) {
	if max == 0 {
		max = DefaultMaxCorrections
	}
	p = normalizePins(p)
	if max < 1 || max > MaxCorrections {
		return Session{}, fmt.Errorf("limite de corrections entre 1 et %d requise", MaxCorrections)
	}
	if !idPattern.MatchString(id) || !filepath.IsAbs(project) || !validPins(p) {
		return Session{}, errors.New("session ou références invalides")
	}
	return Session{SchemaVersion: SchemaVersion, ID: id, Project: project, Pins: p, MaxCorrections: max, State: "awaiting_check", History: []CheckResult{}}, nil
}
func normalizePins(p Pins) Pins {
	if p.Kind == "" {
		p.Kind = "architecture"
	}
	return p
}
func validPins(p Pins) bool {
	if p.Kind != "architecture" && p.Kind != "gate" {
		return false
	}
	return filepath.IsAbs(p.ApprovalPath) && filepath.IsAbs(p.PolicyPath) && shaPattern.MatchString(p.ApprovalSHA256) && shaPattern.MatchString(p.PolicySHA256) && commitPattern.MatchString(p.BaseCommit)
}
func validRelativeFile(s string) bool {
	return s != "" && utf8.ValidString(s) && len(s) <= 512 && !filepath.IsAbs(s) && path.Clean(s) == s && s != "." && s != ".." && !strings.HasPrefix(s, "../") && !strings.ContainsAny(s, "\\:\x00") && strings.IndexFunc(s, unicode.IsControl) < 0
}
func validateResult(s Session, r CheckResult) (CheckResult, error) {
	if (r.SessionID == "") != (r.ExpectedChecks == nil) || (r.ExpectedChecks != nil && (r.SessionID != s.ID || *r.ExpectedChecks != s.Checks)) {
		return r, errors.New("observation périmée ou associée à une autre session")
	}
	if r.ExpectedChecks != nil {
		n := *r.ExpectedChecks
		r.ExpectedChecks = &n
	}
	if r.Kind == "" {
		r.Kind = "architecture"
	}
	if r.Kind != s.Pins.Kind {
		return r, errors.New("type de contrôle différent de la session")
	}
	if r.ApprovalSHA256 != s.Pins.ApprovalSHA256 || r.PolicySHA256 != s.Pins.PolicySHA256 || r.BaseCommit != s.Pins.BaseCommit {
		return r, errors.New("références du contrôle différentes de la session")
	}
	switch r.Status {
	case "pass", "failed", "blocked", "incomplete":
	default:
		return r, errors.New("statut de contrôle inconnu")
	}
	if r.WorktreeSHA256 != "" && !shaPattern.MatchString(r.WorktreeSHA256) {
		return r, errors.New("empreinte de sources invalide")
	}
	if (r.Status == "pass" || r.Status == "failed") && r.WorktreeSHA256 == "" {
		return r, errors.New("empreinte de sources requise")
	}
	if r.ElapsedMS < 0 || r.ElapsedMS > MaxElapsedMS || r.FindingsOmitted < 0 || r.FindingsOmitted > 1000000 || len(r.Findings) > MaxFindings {
		return r, errors.New("observation hors limites")
	}
	switch r.CoverageStatus {
	case "", "complete", "partial":
	default:
		return r, errors.New("état de couverture inconnu")
	}
	if r.Status == "pass" && (len(r.Findings) > 0 || r.FindingsOmitted > 0) {
		return r, errors.New("contrôle réussi incohérent avec des violations")
	}
	if r.Status == "failed" && len(r.Findings) == 0 && r.FindingsOmitted == 0 {
		return r, errors.New("contrôle en échec sans violation")
	}
	// Deep copy so sorting cannot modify a caller's input or earlier state.
	findings := append([]Finding{}, r.Findings...)
	for _, f := range findings {
		if (f.CheckID != "" && !checkIDPattern.MatchString(f.CheckID)) || !codePattern.MatchString(f.Code) || f.Line < 0 || f.Line > 10000000 || (f.File == "" && f.Line != 0) || (f.File != "" && !validRelativeFile(f.File)) {
			return r, errors.New("signalement de contrôle invalide")
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.CheckID != b.CheckID {
			return a.CheckID < b.CheckID
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	r.Findings = findings
	return r, nil
}

// Evaluate is deterministic and pure: no I/O, code modification, LLM calls or
// command execution. A "correct" action authorizes one correction REQUEST,
// not an actual edit. Terminal sessions cannot be advanced.
func Evaluate(s Session, result CheckResult) (Session, Decision, error) {
	if err := validateSession(s); err != nil {
		return s, Decision{}, err
	}
	return transition(s, result)
}
func transition(s Session, result CheckResult) (Session, Decision, error) {
	if s.Terminal() {
		return s, Decision{}, errors.New("session déjà terminée ; aucun nouveau contrôle")
	}
	r, e := validateResult(s, result)
	if e != nil {
		return s, Decision{}, e
	}
	history := append([]CheckResult{}, s.History...)
	for i := range history {
		history[i].Findings = append([]Finding{}, history[i].Findings...)
		if history[i].ExpectedChecks != nil {
			n := *history[i].ExpectedChecks
			history[i].ExpectedChecks = &n
		}
	}
	next := s
	next.History = append(history, r)
	next.Checks++
	if next.Checks > 1 {
		next.Rechecks++
	}
	next.ElapsedMS += r.ElapsedMS
	action, reason := "stop", "blocked"
	switch {
	case r.Status == "blocked":
		reason = "blocked"
	case r.Status == "incomplete" || r.FindingsOmitted > 0:
		reason = "incomplete"
	case previouslyChecked(s.History, r.WorktreeSHA256):
		reason = "repeated_worktree"
	case r.Status == "pass":
		action, reason = "review_ready", "static_review_ready"
		if r.CoverageStatus == "partial" {
			reason = "static_review_ready_partial"
		}
	default:
		if len(s.History) > 0 {
			prev := s.History[len(s.History)-1]
			switch {
			case hasNewBucket(prev.Findings, r.Findings):
				reason = "regression"
			case len(r.Findings) >= len(prev.Findings):
				reason = "no_progress"
			case next.Corrections >= next.MaxCorrections:
				reason = "correction_budget"
			default:
				action, reason = "correct", "progress"
			}
		} else {
			action, reason = "correct", "initial_findings"
		}
	}
	if action == "correct" {
		if next.Corrections >= next.MaxCorrections {
			action, reason = "stop", "correction_budget"
		} else {
			next.Corrections++
		}
	}
	next.Reason = reason
	switch action {
	case "correct":
		next.State = "awaiting_correction"
	case "review_ready":
		next.State = "review_ready"
	default:
		next.State = "stopped"
	}
	d := Decision{SchemaVersion: SchemaVersion, Kind: next.Pins.Kind, SessionID: next.ID, Action: action, Reason: reason, Instruction: instruction(reason, next.Pins.Kind), State: next.State, Checks: next.Checks, Rechecks: next.Rechecks, Corrections: next.Corrections, MaxCorrections: next.MaxCorrections, ElapsedMS: next.ElapsedMS, TotalFindings: len(r.Findings) + r.FindingsOmitted, Findings: append([]Finding{}, r.Findings...), FindingsOmitted: r.FindingsOmitted, CoverageStatus: r.CoverageStatus, AdvisoryOnly: true, DeliveryCertified: false}
	return next, d, nil
}
func previouslyChecked(history []CheckResult, digest string) bool {
	if digest == "" {
		return false
	}
	for _, r := range history {
		if r.WorktreeSHA256 == digest {
			return true
		}
	}
	return false
}
func hasNewBucket(prior, now []Finding) bool {
	// Ignore line shifts or formatting as evidence of correction. A count
	// reduction is useful only if no code/file bucket has grown.
	m := map[[3]string]int{}
	for _, f := range prior {
		m[[3]string{f.CheckID, f.Code, f.File}]++
	}
	for _, f := range now {
		k := [3]string{f.CheckID, f.Code, f.File}
		m[k]--
		if m[k] < 0 {
			return true
		}
	}
	return false
}
func instruction(reason, kind string) string {
	if kind == "gate" && (reason == "static_review_ready" || reason == "static_review_ready_partial") {
		return "Contrôles rapides sélectionnés réussis. Relire les changements et lancer la porte de livraison complète ; aucune livraison n’est certifiée."
	}
	switch reason {
	case "initial_findings", "progress":
		return "Corriger uniquement les signalements ciblés, préserver le comportement et les références approuvées, puis relancer une fois le contrôle."
	case "blocked":
		return "Arrêter la boucle. Le contrôle n'a pas pu être établi ; vérifier le blocage avant toute correction."
	case "incomplete":
		return "Arrêter la boucle. Les résultats sont incomplets ; examiner la couverture et obtenir une preuve complète."
	case "repeated_worktree":
		return "Arrêter la boucle. Les sources correspondent à un état déjà contrôlé ; aucun nouveau progrès ne peut être établi."
	case "regression":
		return "Arrêter la boucle. De nouveaux signalements ou un déplacement des violations sont apparus ; revue humaine nécessaire."
	case "no_progress":
		return "Arrêter la boucle. Aucun recul du nombre de signalements n'est établi ; revue humaine nécessaire."
	case "correction_budget":
		return "Arrêter la boucle. La limite de corrections demandées est atteinte ; examiner les signalements restants."
	case "static_review_ready_partial":
		return "Contrôle statique sans nouvelle violation dans un périmètre partiel. Faire relire la couverture et lancer les vérifications indépendantes de livraison ; ce résultat ne les remplace pas."
	case "static_review_ready":
		return "Contrôle statique sans nouvelle violation. Relire les changements et lancer les vérifications indépendantes de livraison ; aucune livraison n'est certifiée."
	default:
		return "Arrêter et examiner le résultat."
	}
}

func validateSession(s Session) error {
	if s.SchemaVersion != SchemaVersion || s.History == nil || len(s.History) > MaxCorrections+1 {
		return errors.New("version ou historique de session invalide")
	}
	replay, e := newSession(s.Project, s.ID, s.Pins, s.MaxCorrections)
	if e != nil || s.MaxCorrections == 0 {
		return errors.New("session invalide")
	}
	for _, r := range s.History {
		replay, _, e = transition(replay, r)
		if e != nil {
			return errors.New("historique de session incohérent")
		}
	}
	if !reflect.DeepEqual(s, replay) {
		return errors.New("état de session incohérent avec son historique")
	}
	return nil
}
