package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/preflight"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
)

func TestGenerateAndSaveReportsRedactsAndMeasures(t *testing.T) {
	stateDir := t.TempDir()
	runID := "DD-RUN-20260809T000000.000Z-ABCDEFGH"
	now := time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC)
	state := scheduler.RunState{RunID: runID, StartedAt: now, FinishedAt: now.Add(time.Second), Checks: map[string]domain.CheckResult{
		"test": {CheckID: "test", Status: domain.CheckFail, Attempts: 1, ExitCode: 1, Duration: time.Second, StdoutBytes: 10000, StderrBytes: 2000},
	}}
	if err := (scheduler.FileSink{StateDir: stateDir}).SaveRun(state); err != nil {
		t.Fatal(err)
	}
	if err := preflight.Save(stateDir, runID, preflight.Snapshot{OS: "linux", Arch: "amd64", Ready: true, Fingerprint: "env"}); err != nil {
		t.Fatal(err)
	}
	if err := (diagnostics.Store{StateDir: stateDir}).Save(runID, []diagnostics.Diagnostic{{IssueID: "DD-TEST-ABCDEF1234", Severity: diagnostics.SeverityError, Provider: "test", Code: "X", Message: "token=secret123"}}); err != nil {
		t.Fatal(err)
	}
	if err := (evidence.Store{StateDir: stateDir}).SaveRun(runID, []evidence.Record{{EvidenceID: "DD-EVI-1", RunID: runID, Subject: "check:test", Result: evidence.Failed}}); err != nil {
		t.Fatal(err)
	}

	bundle, err := Generate(stateDir, runID, security.New("secret123"))
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Agent.Status != "failed" || bundle.Agent.Summary.Fail != 1 {
		t.Fatalf("%+v", bundle.Agent)
	}
	b, _ := json.Marshal(bundle.Agent)
	if strings.Contains(string(b), "secret123") || strings.Contains(string(bundle.Human), "secret123") {
		t.Fatal("secret leaked into report")
	}
	if bundle.Agent.Context.RawOutputBytes != 12000 || bundle.Agent.Context.AgentReportBytes <= 0 {
		t.Fatalf("%+v", bundle.Agent.Context)
	}
	if err := Save(stateDir, bundle); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report-agent.json", "report-human.md"} {
		p := filepath.Join(stateDir, "runs", runID, name)
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s too permissive: %o", name, info.Mode().Perm())
		}
	}
}

func TestLatestRunIDUsesStartedAt(t *testing.T) {
	stateDir := t.TempDir()
	sink := scheduler.FileSink{StateDir: stateDir}
	for i, id := range []string{"old", "new"} {
		if err := sink.SaveRun(scheduler.RunState{RunID: id, StartedAt: time.Unix(int64(i), 0), Checks: map[string]domain.CheckResult{"x": {CheckID: "x", Status: domain.CheckPass}}}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LatestRunID(stateDir)
	if err != nil || got != "new" {
		t.Fatalf("%s %v", got, err)
	}
}

func TestContextReductionIsMaterialForLargeRawOutput(t *testing.T) {
	stateDir := t.TempDir()
	runID := "DD-RUN-20260809T010000.000Z-CONTEXT1"
	now := time.Date(2026, 8, 9, 1, 0, 0, 0, time.UTC)
	state := scheduler.RunState{RunID: runID, StartedAt: now, FinishedAt: now.Add(time.Second), Checks: map[string]domain.CheckResult{
		"large": {CheckID: "large", Status: domain.CheckPass, Attempts: 1, ExitCode: 0, Duration: time.Second, StdoutBytes: 1_000_000, StderrBytes: 250_000},
	}}
	if err := (scheduler.FileSink{StateDir: stateDir}).SaveRun(state); err != nil {
		t.Fatal(err)
	}
	if err := preflight.Save(stateDir, runID, preflight.Snapshot{OS: "linux", Arch: "amd64", Ready: true, Fingerprint: "env"}); err != nil {
		t.Fatal(err)
	}
	if err := (diagnostics.Store{StateDir: stateDir}).Save(runID, nil); err != nil {
		t.Fatal(err)
	}
	if err := (evidence.Store{StateDir: stateDir}).SaveRun(runID, []evidence.Record{{EvidenceID: "DD-EVI-CONTEXT", RunID: runID, Subject: "check:large", Result: evidence.Proven}}); err != nil {
		t.Fatal(err)
	}
	bundle, err := Generate(stateDir, runID, security.New())
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Agent.Context.ReductionPercent < 99 {
		t.Fatalf("expected >99%% reduction for 1.25MB raw output, got %.2f%% (agent=%d raw=%d)", bundle.Agent.Context.ReductionPercent, bundle.Agent.Context.AgentReportBytes, bundle.Agent.Context.RawOutputBytes)
	}
}

func TestRunStatusPriorityIsDeterministic(t *testing.T) {
	mixed := map[string]domain.CheckResult{"root": {Status: domain.CheckFail}, "dependent": {Status: domain.CheckBlocked}}
	for i := 0; i < 100; i++ {
		if got := runStatus(mixed); got != "failed" {
			t.Fatalf("functional root failure must dominate dependent blocked state, got %q", got)
		}
	}
	if got := runStatus(map[string]domain.CheckResult{"timeout": {Status: domain.CheckTimeout}, "fail": {Status: domain.CheckFail}}); got != "timeout" {
		t.Fatalf("got %q", got)
	}
	if got := runStatus(map[string]domain.CheckResult{"error": {Status: domain.CheckError}, "timeout": {Status: domain.CheckTimeout}}); got != "error" {
		t.Fatalf("got %q", got)
	}
	if got := runStatus(map[string]domain.CheckResult{"cancel": {Status: domain.CheckCancelled}, "error": {Status: domain.CheckError}}); got != "cancelled" {
		t.Fatalf("got %q", got)
	}
}
