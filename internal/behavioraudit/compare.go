package behavioraudit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type Observation struct {
	ExitCode         int    `json:"exit_code"`
	OutputSHA256     string `json:"output_sha256,omitempty"`
	ComparisonSHA256 string `json:"comparison_sha256,omitempty"`
	DurationMS       int64  `json:"duration_ms"`
}
type ScenarioReport struct {
	ID              string       `json:"id"`
	Status          string       `json:"status"`
	Reason          string       `json:"reason,omitempty"`
	Baseline        *Observation `json:"baseline,omitempty"`
	Candidate       *Observation `json:"candidate,omitempty"`
	DifferingFields []string     `json:"differing_fields,omitempty"`
}
type Report struct {
	Status              string           `json:"status"`
	ContractSHA256      string           `json:"contract_sha256,omitempty"`
	BaseCommit          string           `json:"base_commit,omitempty"`
	CandidateHEAD       string           `json:"candidate_head,omitempty"`
	BaselineSHA256      string           `json:"baseline_sha256,omitempty"`
	CandidateSHA256     string           `json:"candidate_sha256,omitempty"`
	BaselineFiles       int              `json:"baseline_files"`
	CandidateFiles      int              `json:"candidate_files"`
	CandidateDeleted    int              `json:"candidate_deleted"`
	NonignoredUntracked int              `json:"nonignored_untracked,omitempty"`
	SameSnapshot        bool             `json:"same_snapshot"`
	UntrackedExcluded   bool             `json:"untracked_excluded"`
	Isolation           string           `json:"isolation"`
	ImageID             string           `json:"image_id,omitempty"`
	Scenarios           []ScenarioReport `json:"scenarios"`
	Reason              string           `json:"reason,omitempty"`
}

type rawObservation struct {
	exit     int
	output   []byte
	duration time.Duration
}
type scenarioRunner interface {
	observe(context.Context, string, string, Scenario) (rawObservation, error)
}
type runnerFactory func(context.Context, string, string, string) (scenarioRunner, error)

// Run validates exact owner-approved inputs before constructing a local
// Docker runner. No fallback executes a harness directly on the host.
func Run(ctx context.Context, root, manifestPath, manifestSHA256 string) (Report, error) {
	return run(ctx, root, manifestPath, manifestSHA256, newDockerRunner)
}
func run(ctx context.Context, root, manifestPath, manifestSHA256 string, factory runnerFactory) (rep Report, err error) {
	rep = Report{Status: "error", UntrackedExcluded: true, Isolation: "not verified; no host execution fallback", Scenarios: []ScenarioReport{}}
	fail := func(reason string, e error) (Report, error) { rep.Status = "error"; rep.Reason = reason; return rep, e }
	root, err = resolve(root)
	if err != nil {
		return fail("project unavailable", fmt.Errorf("project unavailable"))
	}
	approved, err := loadContract(root, manifestPath, manifestSHA256)
	if err != nil {
		return fail("approved contract invalid", err)
	}
	c := approved.contract
	rep.ContractSHA256 = approved.digest
	rep.BaseCommit = c.BaseCommit
	rep.ImageID = c.ImageID
	head, index, err := validateRepository(ctx, root, c.BaseCommit)
	if err != nil {
		return fail("Git reference unavailable", err)
	}
	rep.CandidateHEAD = head
	rep.NonignoredUntracked, err = nonignoredUntracked(ctx, root)
	if err != nil {
		return fail("untracked path inventory unavailable", err)
	}
	if rep.NonignoredUntracked != 0 {
		return fail("nonignored untracked files must be staged or removed before behavior comparison", fmt.Errorf("nonignored untracked files present; stage reviewed sources first"))
	}
	tempRoot, err := resolve(os.TempDir())
	if err != nil || !outside(root, tempRoot) {
		return fail("private temporary location unavailable", fmt.Errorf("temporary directory must remain outside project"))
	}
	temp, err := os.MkdirTemp(tempRoot, "devdoctor-behavior-")
	if err != nil {
		return fail("private temporary location unavailable", fmt.Errorf("cannot create private temporary directory"))
	}
	defer func() {
		if e := removePrivateTree(temp); e != nil {
			rep.Status = "error"
			rep.Reason = "temporary snapshot cleanup failed"
			err = fmt.Errorf("temporary snapshot cleanup failed")
		}
	}()
	harness := filepath.Join(temp, "harness")
	if e := os.WriteFile(harness, approved.harness, 0555); e != nil {
		return fail("harness copy failed", fmt.Errorf("cannot create pinned harness copy"))
	}
	runner, err := factory(ctx, root, temp, c.ImageID)
	if err != nil {
		return fail("isolated runtime unavailable", err)
	}
	rep.Isolation = "fresh local Linux Docker containers; network none; read-only snapshots and pinned harness; non-root; bounded temporary storage"
	baselineDir := filepath.Join(temp, "baseline")
	candidateDir := filepath.Join(temp, "candidate")
	for _, dir := range []string{baselineDir, candidateDir} {
		if e := os.Mkdir(dir, 0755); e != nil {
			return fail("snapshot preparation failed", fmt.Errorf("cannot create snapshot directory"))
		}
	}
	baseline, err := snapshotBase(ctx, root, c.BaseCommit, baselineDir)
	if err != nil {
		return fail("pinned baseline snapshot failed", err)
	}
	candidate, err := snapshotCandidate(ctx, root, index, candidateDir)
	if err != nil {
		return fail("tracked candidate snapshot failed", err)
	}
	rep.BaselineSHA256, rep.CandidateSHA256 = baseline.digest, candidate.digest
	rep.SameSnapshot = baseline.digest == candidate.digest
	rep.BaselineFiles, rep.CandidateFiles = baseline.files, candidate.files
	rep.CandidateDeleted = candidate.deleted
	if err = verifyReferenceUnchanged(ctx, root, head, index); err != nil {
		return fail("candidate changed during capture", err)
	}
	rep.Status = "pass"
	for _, scenario := range c.Scenarios {
		row := ScenarioReport{ID: scenario.ID, Status: "error"}
		if ctx.Err() != nil {
			row.Reason = "scenario not run after cancellation"
			rep.Scenarios = append(rep.Scenarios, row)
			rep.Status = "error"
			continue
		}
		a, aerr := runner.observe(ctx, baselineDir, harness, scenario)
		row.Baseline = observation(a)
		if aerr != nil {
			row.Reason = executionReason("baseline", aerr)
			rep.Scenarios = append(rep.Scenarios, row)
			rep.Status = "error"
			continue
		}
		b, berr := runner.observe(ctx, candidateDir, harness, scenario)
		row.Candidate = observation(b)
		if berr != nil {
			row.Reason = executionReason("candidate", berr)
			rep.Scenarios = append(rep.Scenarios, row)
			rep.Status = "error"
			continue
		}
		compareScenario(scenario, a, b, &row)
		rep.Scenarios = append(rep.Scenarios, row)
		if row.Status == "error" {
			rep.Status = "error"
		} else if row.Status == "failed" && rep.Status == "pass" {
			rep.Status = "failed"
		}
	}
	if ctx.Err() != nil {
		return fail("comparison cancelled", fmt.Errorf("behavior comparison cancelled"))
	}
	// The comparison is for the captured tracked worktree. If it changed
	// while tests ran, do not present a stale successful result as current.
	if err = verifyReferenceUnchanged(ctx, root, head, index); err != nil {
		return fail("candidate changed during test", err)
	}
	final, err := snapshotCandidate(ctx, root, index, "")
	if err != nil || final.digest != candidate.digest {
		return fail("candidate changed during test", fmt.Errorf("tracked candidate changed during comparison"))
	}
	if err = verifyReferenceUnchanged(ctx, root, head, index); err != nil {
		return fail("candidate changed during test", err)
	}
	if rep.Status == "error" {
		return fail("one or more scenarios could not be compared", fmt.Errorf("behavior comparison incomplete"))
	}
	if rep.Status == "failed" {
		rep.Reason = "observed behavior differs from approved baseline or expected exit"
	} else if rep.SameSnapshot {
		rep.Reason = "snapshots identical; no changed code was certified"
	}
	return rep, nil
}
func observation(r rawObservation) *Observation {
	out := &Observation{ExitCode: r.exit, DurationMS: r.duration.Milliseconds()}
	if len(r.output) > 0 {
		out.OutputSHA256 = digest(r.output)
	}
	return out
}
func projection(s Scenario, raw []byte) ([]byte, map[string][]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 || len(raw) > maxOutputBytes || !utf8.Valid(raw) {
		return nil, nil, fmt.Errorf("missing, oversized or non-UTF8 observation")
	}
	if s.Compare == "exact" {
		return raw, nil, nil
	}
	value, err := parseJSON(raw)
	if err != nil {
		return nil, nil, err
	}
	if len(s.Fields) == 0 {
		data, e := canonicalJSON(value)
		return data, nil, e
	}
	selected := map[string]any{}
	fieldBytes := map[string][]byte{}
	for _, p := range s.Fields {
		field, e := pointer(value, p)
		if e != nil {
			return nil, nil, e
		}
		selected[p] = field
		fieldBytes[p], e = canonicalJSON(field)
		if e != nil {
			return nil, nil, e
		}
	}
	data, err := canonicalJSON(selected)
	return data, fieldBytes, err
}
func compareScenario(s Scenario, a, b rawObservation, row *ScenarioReport) {
	// Execution was real, but both sides must satisfy the independently
	// specified exit contract. Two equal failures never pass implicitly.
	if a.exit != *s.ExpectedExit || b.exit != *s.ExpectedExit {
		row.Status = "failed"
		row.Reason = "unexpected observed exit code"
		return
	}
	av, af, e := projection(s, a.output)
	if e != nil {
		row.Status = "error"
		row.Reason = "baseline observation malformed or required field missing"
		return
	}
	bv, bf, e := projection(s, b.output)
	if e != nil {
		row.Status = "error"
		row.Reason = "candidate observation malformed or required field missing"
		return
	}
	row.Baseline.ComparisonSHA256 = digest(av)
	row.Candidate.ComparisonSHA256 = digest(bv)
	if len(s.ExpectedOutput) != 0 {
		expected, fields, err := projection(s, s.ExpectedOutput)
		if err != nil {
			row.Status = "error"
			row.Reason = "invalid expected output"
			return
		}
		if !bytes.Equal(av, expected) || !bytes.Equal(bv, expected) {
			row.Status = "failed"
			row.Reason = "approved expectation not met"
			for _, p := range s.Fields {
				if !bytes.Equal(af[p], fields[p]) || !bytes.Equal(bf[p], fields[p]) {
					row.DifferingFields = append(row.DifferingFields, p)
				}
			}
			return
		}
	}
	if bytes.Equal(av, bv) {
		row.Status = "pass"
		return
	}
	row.Status = "failed"
	row.Reason = "observed output differs"
	for _, p := range s.Fields {
		if !bytes.Equal(af[p], bf[p]) {
			row.DifferingFields = append(row.DifferingFields, p)
		}
	}
}

func executionReason(side string, err error) string {
	message := err.Error()
	switch {
	case strings.Contains(message, "timed out") || strings.Contains(message, "cancelled"):
		return side + " execution timed out or was cancelled"
	case strings.Contains(message, "output exceeded"):
		return side + " output exceeded limit"
	case strings.Contains(message, "cleanup failed"):
		return side + " isolation cleanup failed"
	case strings.Contains(message, "isolation") || strings.Contains(message, "host mount"):
		return side + " isolation verification failed"
	default:
		return side + " execution unavailable or incomplete"
	}
}
