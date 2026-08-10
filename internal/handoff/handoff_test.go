package handoff

import (
	"archive/zip"
	"context"
	"encoding/json"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitrepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = root
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	os.WriteFile(filepath.Join(root, "README.md"), []byte("x"), 0o644)
	cmd = exec.Command("git", "add", ".")
	cmd.Dir = root
	cmd.Run()
	cmd = exec.Command("git", "-c", "user.email=a@b.c", "-c", "user.name=A", "commit", "-m", "init")
	cmd.Dir = root
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	return root
}
func TestGeneratePackRedactsAndZips(t *testing.T) {
	root := gitrepo(t)
	state := filepath.Join(root, ".devdoctor-state")
	run := "DD-RUN-20260810T000000.000Z-ABCDEFGHIJKL"
	art := filepath.Join(state, "runs", run, "checks", "x")
	os.MkdirAll(art, 0o755)
	stdout := filepath.Join(art, "stdout.log")
	os.WriteFile(stdout, []byte("token=SECRET\nlast\n"), 0o600)
	st := scheduler.RunState{RunID: run, StartedAt: time.Now(), FinishedAt: time.Now(), Checks: map[string]domain.CheckResult{"x": {CheckID: "x", Status: domain.CheckFail, StdoutPath: stdout, StdoutBytes: 18}}}
	if err := (scheduler.FileSink{StateDir: state}).SaveRun(st); err != nil {
		t.Fatal(err)
	}
	checks := map[string]config.CheckConfig{"x": {Command: config.CommandConfig{Executable: "go", Args: []string{"test", "./..."}}}}
	res, err := Generate(context.Background(), Options{Root: root, StateDir: state, RunID: run, Checks: checks, Redactor: security.New("SECRET")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(res.ZipPath); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(res.Directory, "logs", "x", "stdout.tail.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("secret leaked")
	}
	if len(res.Manifest.Files) == 0 {
		t.Fatal("empty manifest")
	}
	zr, err := zip.OpenReader(res.ZipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) == 0 {
		t.Fatal("empty zip")
	}
}
func TestHandoffSummaryJSONValid(t *testing.T) {
	root := gitrepo(t)
	state := filepath.Join(root, "s")
	run := "DD-RUN-20260810T000000.000Z-ABCDEFGHIJKL"
	st := scheduler.RunState{RunID: run, StartedAt: time.Now(), Checks: map[string]domain.CheckResult{"x": {CheckID: "x", Status: domain.CheckPass}}}
	(scheduler.FileSink{StateDir: state}).SaveRun(st)
	res, err := Generate(context.Background(), Options{Root: root, StateDir: state, RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(res.Directory, "summary.json"))
	if !json.Valid(b) {
		t.Fatalf("%s", b)
	}
}
func TestMissingRunFails(t *testing.T) {
	_, err := Generate(context.Background(), Options{Root: t.TempDir(), StateDir: t.TempDir(), RunID: "missing"})
	if err == nil {
		t.Fatal("expected")
	}
}

func TestGenerateRejectsArtifactPathOutsideRunDirectory(t *testing.T) {
	root := gitrepo(t)
	state := filepath.Join(root, ".state")
	runID := "DD-RUN-20260810T000000.000Z-ABCDEFGHIJKL"
	outside := filepath.Join(t.TempDir(), "secret.txt")
	os.WriteFile(outside, []byte("must-not-copy"), 0o600)
	st := scheduler.RunState{RunID: runID, StartedAt: time.Now(), Checks: map[string]domain.CheckResult{"bad": {CheckID: "bad", Status: domain.CheckFail, StdoutPath: outside}}}
	if err := (scheduler.FileSink{StateDir: state}).SaveRun(st); err != nil {
		t.Fatal(err)
	}
	_, err := Generate(context.Background(), Options{Root: root, StateDir: state, RunID: runID, Redactor: security.New()})
	if err == nil || !strings.Contains(err.Error(), "escapes run directory") {
		t.Fatalf("expected boundary error, got %v", err)
	}
}
