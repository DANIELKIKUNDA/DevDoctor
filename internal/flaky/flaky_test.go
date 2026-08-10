package flaky

import (
	"encoding/json"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func save(t *testing.T, state, id string, checks map[string]domain.CheckResult) {
	t.Helper()
	saveAt(t, state, id, time.Now(), checks)
}

func saveAt(t *testing.T, state, id string, at time.Time, checks map[string]domain.CheckResult) {
	t.Helper()
	d := filepath.Join(state, "runs", id)
	os.MkdirAll(d, 0o755)
	b, _ := json.Marshal(scheduler.RunState{RunID: id, StartedAt: at, Checks: checks})
	os.WriteFile(filepath.Join(d, "run.json"), b, 0o644)
}
func TestAnalyzeFlakyTransitions(t *testing.T) {
	s := t.TempDir()
	save(t, s, "1", map[string]domain.CheckResult{"x": {Status: domain.CheckPass}})
	save(t, s, "2", map[string]domain.CheckResult{"x": {Status: domain.CheckFail}})
	save(t, s, "3", map[string]domain.CheckResult{"x": {Status: domain.CheckPass, Flaky: true}})
	r, e := Analyze(s)
	if e != nil {
		t.Fatal(e)
	}
	if r.Runs != 3 || len(r.FlakyChecks) != 1 || r.Checks[0].Classification != "flaky" {
		t.Fatalf("%+v", r)
	}
}
func TestStableAndConsistentFail(t *testing.T) {
	s := t.TempDir()
	for _, id := range []string{"1", "2"} {
		save(t, s, id, map[string]domain.CheckResult{"ok": {Status: domain.CheckPass}, "bad": {Status: domain.CheckFail}})
	}
	r, _ := Analyze(s)
	m := map[string]string{}
	for _, c := range r.Checks {
		m[c.CheckID] = c.Classification
	}
	if m["ok"] != "stable" || m["bad"] != "consistently-failing" {
		t.Fatalf("%v", m)
	}
}
func TestCorruptRunReported(t *testing.T) {
	s := t.TempDir()
	d := filepath.Join(s, "runs", "bad")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "run.json"), []byte("{"), 0o644)
	r, e := Analyze(s)
	if e != nil || len(r.CorruptRuns) != 1 {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestMissingStateIsEmpty(t *testing.T) {
	r, e := Analyze(t.TempDir())
	if e != nil || r.Runs != 0 {
		t.Fatalf("%+v %v", r, e)
	}
}

func TestAnalyzeRecentHealedFlakeDoesNotPoisonForever(t *testing.T) {
	s := t.TempDir()
	base := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	saveAt(t, s, "old-pass", base, map[string]domain.CheckResult{"x": {Status: domain.CheckPass}})
	saveAt(t, s, "old-fail", base.Add(time.Minute), map[string]domain.CheckResult{"x": {Status: domain.CheckFail}})
	for i := 0; i < 5; i++ {
		saveAt(t, s, string(rune('a'+i)), base.Add(time.Duration(i+2)*time.Minute), map[string]domain.CheckResult{"x": {Status: domain.CheckPass}})
	}
	all, err := Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.FlakyChecks) != 1 {
		t.Fatalf("full history should still expose historical instability: %+v", all)
	}
	recent, err := AnalyzeRecent(s, 5)
	if err != nil {
		t.Fatal(err)
	}
	if recent.Runs != 5 || recent.WindowRuns != 5 || len(recent.FlakyChecks) != 0 || recent.Checks[0].Classification != "stable" {
		t.Fatalf("recent window should recognize healed stability: %+v", recent)
	}
}

func TestAnalyzeRecentUsesStartedAtNotDirectoryName(t *testing.T) {
	s := t.TempDir()
	base := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	// Lexicographically later directory is actually the old failure.
	saveAt(t, s, "z-old", base, map[string]domain.CheckResult{"x": {Status: domain.CheckFail}})
	saveAt(t, s, "a-new-1", base.Add(time.Minute), map[string]domain.CheckResult{"x": {Status: domain.CheckPass}})
	saveAt(t, s, "b-new-2", base.Add(2*time.Minute), map[string]domain.CheckResult{"x": {Status: domain.CheckPass}})
	recent, err := AnalyzeRecent(s, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent.FlakyChecks) != 0 || recent.Checks[0].Passes != 2 {
		t.Fatalf("wrong chronological window: %+v", recent)
	}
}
