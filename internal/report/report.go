package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/certify"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/preflight"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
)

const SchemaVersion = 1

type Check struct {
	ID           string             `json:"id"`
	Status       domain.CheckStatus `json:"status"`
	Attempts     int                `json:"attempts"`
	DurationMS   int64              `json:"duration_ms"`
	ExitCode     int                `json:"exit_code"`
	TimeoutKind  domain.TimeoutKind `json:"timeout_kind,omitempty"`
	Flaky        bool               `json:"flaky,omitempty"`
	Cached       bool               `json:"cached,omitempty"`
	CacheKey     string             `json:"cache_key,omitempty"`
	BlockedBy    []string           `json:"blocked_by,omitempty"`
	Observations map[string]string  `json:"observations,omitempty"`
}

type Issue struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Provider string `json:"provider"`
	Code     string `json:"code"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Message  string `json:"message"`
	Evidence string `json:"evidence,omitempty"`
}

type Evidence struct {
	ID      string          `json:"id"`
	Subject string          `json:"subject"`
	Result  evidence.Status `json:"result"`
}

type Claim struct {
	ID        string          `json:"id"`
	Blocking  bool            `json:"blocking"`
	Status    evidence.Status `json:"status"`
	Satisfied bool            `json:"satisfied"`
}

type Certification struct {
	ID          string  `json:"id"`
	Verdict     string  `json:"verdict"`
	Fingerprint string  `json:"fingerprint"`
	Claims      []Claim `json:"claims"`
}

type Summary struct {
	Pass      int `json:"pass"`
	Fail      int `json:"fail"`
	Timeout   int `json:"timeout"`
	Error     int `json:"error"`
	Cancelled int `json:"cancelled"`
	Blocked   int `json:"blocked"`
	Skipped   int `json:"skipped"`
	Issues    int `json:"issues"`
	Evidence  int `json:"evidence"`
}

type ContextReduction struct {
	RawOutputBytes   int64   `json:"raw_output_bytes"`
	AgentReportBytes int64   `json:"agent_report_bytes"`
	ReductionPercent float64 `json:"reduction_percent"`
}

type Artifacts struct {
	RunState    string `json:"run_state"`
	Preflight   string `json:"preflight"`
	Diagnostics string `json:"diagnostics"`
	Evidence    string `json:"evidence"`
	AgentReport string `json:"agent_report"`
	HumanReport string `json:"human_report"`
}

type AgentReport struct {
	SchemaVersion int              `json:"schema_version"`
	RunID         string           `json:"run_id"`
	Status        string           `json:"status"`
	StartedAt     time.Time        `json:"started_at"`
	FinishedAt    time.Time        `json:"finished_at"`
	Environment   Environment      `json:"environment"`
	Summary       Summary          `json:"summary"`
	Checks        []Check          `json:"checks"`
	Issues        []Issue          `json:"issues"`
	Evidence      []Evidence       `json:"evidence"`
	Certification *Certification   `json:"certification,omitempty"`
	Context       ContextReduction `json:"context_reduction"`
	Artifacts     Artifacts        `json:"artifacts"`
}

type Environment struct {
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	Ready       bool   `json:"ready"`
	Fingerprint string `json:"fingerprint"`
}

type Bundle struct {
	Agent AgentReport
	Human []byte
}

func Generate(stateDir, runID string, redactor security.Redactor) (Bundle, error) {
	if strings.TrimSpace(runID) == "" {
		var err error
		runID, err = LatestRunID(stateDir)
		if err != nil {
			return Bundle{}, err
		}
	}
	state, err := (scheduler.FileSink{StateDir: stateDir}).LoadRun(runID)
	if err != nil {
		return Bundle{}, err
	}
	pf, err := preflight.Load(stateDir, runID)
	if err != nil {
		return Bundle{}, err
	}
	issues, err := (diagnostics.Store{StateDir: stateDir}).LoadRun(runID)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Bundle{}, err
	}
	records, err := (evidence.Store{StateDir: stateDir}).LoadRun(runID)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Bundle{}, err
	}

	report := AgentReport{
		SchemaVersion: SchemaVersion,
		Checks:        make([]Check, 0, len(state.Checks)),
		Issues:        make([]Issue, 0, len(issues)),
		Evidence:      make([]Evidence, 0, len(records)),
		RunID:         state.RunID,
		Status:        runStatus(state.Checks),
		StartedAt:     state.StartedAt,
		FinishedAt:    state.FinishedAt,
		Environment:   Environment{OS: pf.OS, Arch: pf.Arch, Ready: pf.Ready, Fingerprint: pf.Fingerprint},
		Artifacts: Artifacts{
			RunState:    artifactPath(stateDir, runID, "run.json"),
			Preflight:   artifactPath(stateDir, runID, "preflight.json"),
			Diagnostics: artifactPath(stateDir, runID, "diagnostics.json"),
			Evidence:    artifactPath(stateDir, runID, "evidence.json"),
			AgentReport: artifactPath(stateDir, runID, "report-agent.json"),
			HumanReport: artifactPath(stateDir, runID, "report-human.md"),
		},
	}

	ids := make([]string, 0, len(state.Checks))
	for id := range state.Checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		res := state.Checks[id]
		report.Checks = append(report.Checks, Check{
			ID: id, Status: res.Status, Attempts: res.Attempts, DurationMS: res.Duration.Milliseconds(),
			ExitCode: res.ExitCode, TimeoutKind: res.TimeoutKind, Flaky: res.Flaky, Cached: res.Cached, CacheKey: res.CacheKey, BlockedBy: append([]string(nil), res.BlockedBy...), Observations: cloneStringMap(res.Observations),
		})
		report.Context.RawOutputBytes += res.StdoutBytes + res.StderrBytes
		count(&report.Summary, res.Status)
	}
	for _, d := range issues {
		report.Issues = append(report.Issues, Issue{
			ID: d.IssueID, Severity: string(d.Severity), Provider: d.Provider, Code: d.Code,
			File: d.File, Line: d.Line, Column: d.Column, Message: redactor.RedactString(d.Message), Evidence: d.EvidenceRef,
		})
	}
	report.Summary.Issues = len(report.Issues)
	for _, ev := range records {
		report.Evidence = append(report.Evidence, Evidence{ID: ev.EvidenceID, Subject: ev.Subject, Result: ev.Result})
	}
	report.Summary.Evidence = len(report.Evidence)

	if cert, certErr := (certify.Store{StateDir: stateDir}).Latest(); certErr == nil {
		if certificationMatches(cert, records) {
			compact := &Certification{ID: cert.CertificationID, Verdict: cert.Verdict, Fingerprint: cert.Fingerprint, Claims: make([]Claim, 0, len(cert.Claims))}
			for _, c := range cert.Claims {
				compact.Claims = append(compact.Claims, Claim{ID: c.ClaimID, Blocking: c.Blocking, Status: c.Status, Satisfied: c.Satisfied})
			}
			report.Certification = compact
		}
	} else if !errors.Is(certErr, os.ErrNotExist) {
		return Bundle{}, certErr
	}

	stabilizeMetrics(&report, redactor)
	human := renderHuman(report, redactor)
	return Bundle{Agent: report, Human: human}, nil
}

func Save(stateDir string, bundle Bundle) error {
	dir := filepath.Join(stateDir, "runs", bundle.Agent.RunID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	agent, err := json.MarshalIndent(bundle.Agent, "", "  ")
	if err != nil {
		return err
	}
	agent = append(agent, '\n')
	if err := writeAtomic(filepath.Join(dir, "report-agent.json"), agent); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "report-human.md"), bundle.Human)
}

func AgentJSON(bundle Bundle) ([]byte, error) {
	b, err := json.MarshalIndent(bundle.Agent, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func LatestRunID(stateDir string) (string, error) {
	dir := filepath.Join(stateDir, "runs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var latest scheduler.RunState
	found := false
	sink := scheduler.FileSink{StateDir: stateDir}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		state, err := sink.LoadRun(entry.Name())
		if err != nil {
			continue
		}
		if !found || state.StartedAt.After(latest.StartedAt) {
			latest = state
			found = true
		}
	}
	if !found {
		return "", errors.New("no completed or persisted run found")
	}
	return latest.RunID, nil
}

func stabilizeMetrics(r *AgentReport, redactor security.Redactor) {
	for i := 0; i < 6; i++ {
		b, _ := json.MarshalIndent(r, "", "  ")
		b = append(b, '\n')
		n := int64(len(redactor.RedactBytes(b)))
		if r.Context.AgentReportBytes == n {
			break
		}
		r.Context.AgentReportBytes = n
		if r.Context.RawOutputBytes > 0 {
			ratio := 100 * (1 - float64(n)/float64(r.Context.RawOutputBytes))
			r.Context.ReductionPercent = math.Round(ratio*100) / 100
		}
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func runStatus(results map[string]domain.CheckResult) string {
	hasBlocked, hasFail, hasTimeout, hasError, hasCancelled := false, false, false, false, false
	for _, r := range results {
		switch r.Status {
		case domain.CheckBlocked:
			hasBlocked = true
		case domain.CheckFail:
			hasFail = true
		case domain.CheckTimeout:
			hasTimeout = true
		case domain.CheckError:
			hasError = true
		case domain.CheckCancelled:
			hasCancelled = true
		}
	}
	switch {
	case hasCancelled:
		return "cancelled"
	case hasError:
		return "error"
	case hasTimeout:
		return "timeout"
	case hasFail:
		return "failed"
	case hasBlocked:
		return "blocked"
	default:
		return "pass"
	}
}

func count(s *Summary, status domain.CheckStatus) {
	switch status {
	case domain.CheckPass:
		s.Pass++
	case domain.CheckFail:
		s.Fail++
	case domain.CheckTimeout:
		s.Timeout++
	case domain.CheckError:
		s.Error++
	case domain.CheckCancelled:
		s.Cancelled++
	case domain.CheckBlocked:
		s.Blocked++
	case domain.CheckSkipped:
		s.Skipped++
	}
}

func certificationMatches(c certify.Result, records []evidence.Record) bool {
	if len(records) == 0 {
		return false
	}
	first := records[0]
	if c.GitState != first.GitState || c.ConfigFingerprint != first.ConfigFingerprint || c.EnvironmentFingerprint != first.EnvironmentFingerprint {
		return false
	}
	available := make(map[string]struct{}, len(records))
	for _, record := range records {
		available[record.EvidenceID] = struct{}{}
	}
	for _, claim := range c.Claims {
		for _, evidenceID := range claim.EvidenceIDs {
			if _, ok := available[evidenceID]; !ok {
				return false
			}
		}
	}
	return true
}

func artifactPath(stateDir, runID, name string) string {
	return filepath.ToSlash(filepath.Join("runs", runID, name))
}

func writeAtomic(path string, data []byte) error {
	return atomicfile.Write(path, data, 0o600)
}

func renderHuman(r AgentReport, redactor security.Redactor) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# DevDoctor report — %s\n\n", r.RunID)
	fmt.Fprintf(&b, "## 1. Context\n\n- Status: **%s**\n- Started: `%s`\n- Finished: `%s`\n\n", strings.ToUpper(r.Status), r.StartedAt.Format(time.RFC3339), r.FinishedAt.Format(time.RFC3339))
	fmt.Fprintf(&b, "## 2. Environment\n\n- OS: `%s/%s`\n- Preflight ready: `%t`\n- Environment fingerprint: `%s`\n\n", r.Environment.OS, r.Environment.Arch, r.Environment.Ready, r.Environment.Fingerprint)
	b.WriteString("## 3. Checks\n\n| Check | Status | Attempts | Duration |\n|---|---:|---:|---:|\n")
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "| `%s` | %s | %d | %d ms |\n", c.ID, c.Status, c.Attempts, c.DurationMS)
	}
	for _, c := range r.Checks {
		if len(c.Observations) == 0 {
			continue
		}
		keys := make([]string, 0, len(c.Observations))
		for key := range c.Observations {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fmt.Fprintf(&b, "\nStructured observations for `%s`:\n", c.ID)
		for _, key := range keys {
			fmt.Fprintf(&b, "- `%s`: %s\n", key, redactor.RedactString(c.Observations[key]))
		}
	}
	b.WriteString("\n## 4. Diagnostics\n\n")
	if len(r.Issues) == 0 {
		b.WriteString("No actionable diagnostics.\n")
	}
	for _, i := range r.Issues {
		fmt.Fprintf(&b, "- **%s** `%s` `%s` %s:%d — %s\n", i.Severity, i.ID, i.Code, i.File, i.Line, redactor.RedactString(i.Message))
	}
	b.WriteString("\n## 5. Change analysis\n\nNot collected automatically by `run`; use `devdoctor check --base <ref>` when change analysis is required.\n")
	b.WriteString("\n## 6. Architecture / policies\n\nArchitecture policies are evaluated by `devdoctor check` and remain independently auditable.\n")
	b.WriteString("\n## 7. Database\n\nDatabase structure is only inspected when explicitly configured with `devdoctor inspect database`; no business rows are required.\n")
	b.WriteString("\n## 8. Evidence\n\n")
	for _, e := range r.Evidence {
		fmt.Fprintf(&b, "- `%s` — %s — `%s`\n", e.Subject, e.Result, e.ID)
	}
	b.WriteString("\n## 9. Certification\n\n")
	if r.Certification == nil {
		b.WriteString("No fresh certification matching this run is attached.\n")
	} else {
		fmt.Fprintf(&b, "Verdict: **%s** (`%s`)\n\n", r.Certification.Verdict, r.Certification.ID)
		for _, c := range r.Certification.Claims {
			fmt.Fprintf(&b, "- `%s`: %s (blocking=%t, satisfied=%t)\n", c.ID, c.Status, c.Blocking, c.Satisfied)
		}
	}
	b.WriteString("\n## 10. Artifacts / logs\n\n")
	fmt.Fprintf(&b, "- run state: `%s`\n- diagnostics: `%s`\n- evidence: `%s`\n- agent report: `%s`\n", r.Artifacts.RunState, r.Artifacts.Diagnostics, r.Artifacts.Evidence, r.Artifacts.AgentReport)
	b.WriteString("\n## 11. Verdict\n\n")
	fmt.Fprintf(&b, "Run status: **%s**. Raw tool output: %d bytes. Agent report: %d bytes. Context reduction: %.2f%%.\n", strings.ToUpper(r.Status), r.Context.RawOutputBytes, r.Context.AgentReportBytes, r.Context.ReductionPercent)
	return []byte(redactor.RedactString(b.String()))
}
