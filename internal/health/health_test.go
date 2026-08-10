package health

import (
	"encoding/json"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func wr(t *testing.T, s, id string, at time.Time, status domain.CheckStatus) {
	t.Helper()
	d := filepath.Join(s, "runs", id)
	os.MkdirAll(d, 0o755)
	b, _ := json.Marshal(scheduler.RunState{RunID: id, StartedAt: at, FinishedAt: at.Add(time.Second), Checks: map[string]domain.CheckResult{"x": {CheckID: "x", Status: status, Duration: time.Second}}})
	os.WriteFile(filepath.Join(d, "run.json"), b, 0o644)
}
func TestAnalyzeHealth(t *testing.T) {
	s := t.TempDir()
	now := time.Now()
	wr(t, s, "1", now.Add(-time.Hour), domain.CheckPass)
	wr(t, s, "2", now, domain.CheckFail)
	r, e := Analyze(s)
	if e != nil {
		t.Fatal(e)
	}
	if r.Runs != 2 || r.SuccessfulRuns != 1 || r.RunPassRate != .5 || len(r.Checks) != 1 || r.Checks[0].PassRate != .5 || r.LatestRun != "2" {
		t.Fatalf("%+v", r)
	}
}
func TestMissingState(t *testing.T) {
	r, e := Analyze(t.TempDir())
	if e != nil || r.Runs != 0 {
		t.Fatalf("%+v %v", r, e)
	}
}
