package releasecheck

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func repo(t *testing.T) string {
	t.Helper()
	r := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = r
	cmd.Run()
	os.WriteFile(filepath.Join(r, "go.mod"), []byte("module x\ngo 1.23\n"), 0o644)
	cmd = exec.Command("git", "add", ".")
	cmd.Dir = r
	cmd.Run()
	cmd = exec.Command("git", "-c", "user.email=a@b.c", "-c", "user.name=A", "commit", "-m", "init")
	cmd.Dir = r
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	return r
}
func TestAnalyzeNeedsEvidenceAndCertification(t *testing.T) {
	root := repo(t)
	state := filepath.Join(root, "state")
	run := "DD-RUN-20260810T000000.000Z-ABCDEFGHIJKL"
	(scheduler.FileSink{StateDir: state}).SaveRun(scheduler.RunState{RunID: run, StartedAt: time.Now(), Checks: map[string]domain.CheckResult{"x": {Status: domain.CheckPass}}})
	r, e := Analyze(context.Background(), Options{Root: root, StateDir: state, CertificationPolicy: config.CertificationPolicy{Claims: map[string]config.ClaimPolicy{"x": {Blocking: true, Requires: []string{"check:x"}, AllowStates: []string{"PROVEN"}}}}})
	if e != nil {
		t.Fatal(e)
	}
	if r.LocalReady {
		t.Fatalf("%+v", r)
	}
}
func TestGitDirtyFails(t *testing.T) {
	root := repo(t)
	state := filepath.Join(root, "state")
	os.WriteFile(filepath.Join(root, "x"), []byte("dirty"), 0o644)
	r, e := Analyze(context.Background(), Options{Root: root, StateDir: state})
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, g := range r.Gates {
		if g.ID == "git-clean" && g.Status == Fail {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", r.Gates)
	}
}
func TestFreshCertificationCanPassGate(t *testing.T) {
	root := repo(t)
	state := filepath.Join(root, ".state")
	run := "DD-RUN-20260810T000000.000Z-ABCDEFGHIJKL"
	(scheduler.FileSink{StateDir: state}).SaveRun(scheduler.RunState{RunID: run, StartedAt: time.Now(), Checks: map[string]domain.CheckResult{"x": {Status: domain.CheckPass}}})
	fp := evidence.Fingerprints{Git: "g", Config: "c", Environment: "e", Providers: map[string]string{"check:x": "p"}}
	ev := evidence.Record{EvidenceID: "DD-EV-X", RunID: run, Provider: "generic", Subject: "check:x", Result: evidence.Proven, GitState: "g", ConfigFingerprint: "c", EnvironmentFingerprint: "e", ProviderFingerprint: "p", Timestamp: time.Now()}
	if err := (evidence.Store{StateDir: state}).SaveRun(run, []evidence.Record{ev}); err != nil {
		t.Fatal(err)
	}
	policy := config.CertificationPolicy{Claims: map[string]config.ClaimPolicy{"x": {Blocking: true, Requires: []string{"check:x"}, AllowStates: []string{"PROVEN"}}}}
	r, e := Analyze(context.Background(), Options{Root: root, StateDir: state, Current: fp, CertificationPolicy: policy})
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, g := range r.Gates {
		if g.ID == "certification" && g.Status == Pass {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", r.Gates)
	}
}

func TestGitStateIgnoresConfiguredStateDir(t *testing.T) {
	root := repo(t)
	state := filepath.Join(root, ".devdoctor-state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "runtime.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	clean, _, _, err := gitState(context.Background(), root, state)
	if err != nil {
		t.Fatal(err)
	}
	if !clean {
		t.Fatal("configured runtime state must not make the audited project dirty")
	}
}

func TestReleaseFlakyGateUsesRecentWindow(t *testing.T) {
	root := repo(t)
	state := filepath.Join(root, ".state")
	base := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	writeRun := func(id string, at time.Time, status domain.CheckStatus) {
		t.Helper()
		if err := (scheduler.FileSink{StateDir: state}).SaveRun(scheduler.RunState{RunID: id, StartedAt: at, Checks: map[string]domain.CheckResult{"x": {Status: status}}}); err != nil {
			t.Fatal(err)
		}
	}
	writeRun("DD-RUN-20260810T000000.000Z-AAAAAAAAAAAA", base, domain.CheckFail)
	writeRun("DD-RUN-20260810T000100.000Z-BBBBBBBBBBBB", base.Add(time.Minute), domain.CheckPass)
	for i := 0; i < 3; i++ {
		writeRun("DD-RUN-20260810T00020"+string(rune('0'+i))+".000Z-CCCCCCCCCCCC", base.Add(time.Duration(i+2)*time.Minute), domain.CheckPass)
	}
	r, err := Analyze(context.Background(), Options{Root: root, StateDir: state, FlakyWindowRuns: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range r.Gates {
		if g.ID == "flaky-tests" {
			if g.Status != Pass {
				t.Fatalf("healed historical flake should not poison bounded release window: %+v", g)
			}
			return
		}
	}
	t.Fatal("flaky-tests gate missing")
}
