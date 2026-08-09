package runner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func shellSpec(t *testing.T, script string) Spec {
	t.Helper()
	dir := t.TempDir()
	s := Spec{CheckID: "test", ArtifactDir: dir, Hard: 5 * time.Second}
	if runtime.GOOS == "windows" {
		s.Executable = "cmd"
		s.Args = []string{"/C", script}
	} else {
		s.Executable = "sh"
		s.Args = []string{"-c", script}
	}
	return s
}
func TestProcessSuccessAndSeparatedStreams(t *testing.T) {
	s := shellSpec(t, "echo alpha; echo beta 1>&2")
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckPass {
		t.Fatalf("%+v", r)
	}
	out, _ := os.ReadFile(r.StdoutPath)
	errb, _ := os.ReadFile(r.StderrPath)
	if !strings.Contains(string(out), "alpha") || !strings.Contains(string(errb), "beta") {
		t.Fatalf("out=%q err=%q", out, errb)
	}
	if r.StdoutBytes == 0 || r.StderrBytes == 0 {
		t.Fatal("byte metrics missing")
	}
}
func TestProcessNonZeroIsFunctionalFail(t *testing.T) {
	s := shellSpec(t, "exit 7")
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckFail || r.ExitCode != 7 {
		t.Fatalf("%+v", r)
	}
}
func TestProcessHardTimeout(t *testing.T) {
	s := shellSpec(t, "sleep 2")
	if runtime.GOOS == "windows" {
		s.Args = []string{"/C", "ping 127.0.0.1 -n 4 >NUL"}
	}
	s.Hard = 150 * time.Millisecond
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckTimeout || r.TimeoutKind != domain.TimeoutHard {
		t.Fatalf("%+v", r)
	}
}
func TestProcessStartupTimeout(t *testing.T) {
	s := shellSpec(t, "sleep 2")
	if runtime.GOOS == "windows" {
		s.Args = []string{"/C", "ping 127.0.0.1 -n 4 >NUL"}
	}
	s.Hard = 3 * time.Second
	s.Startup = 120 * time.Millisecond
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckTimeout || r.TimeoutKind != domain.TimeoutStartup {
		t.Fatalf("%+v", r)
	}
}
func TestProcessIdleTimeoutAfterOutput(t *testing.T) {
	script := "echo ready; sleep 2"
	if runtime.GOOS == "windows" {
		script = "echo ready & ping 127.0.0.1 -n 4 >NUL"
	}
	s := shellSpec(t, script)
	s.Hard = 3 * time.Second
	s.Idle = 120 * time.Millisecond
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckTimeout || r.TimeoutKind != domain.TimeoutIdle {
		t.Fatalf("%+v", r)
	}
}
func TestCancellation(t *testing.T) {
	s := shellSpec(t, "sleep 2")
	if runtime.GOOS == "windows" {
		s.Args = []string{"/C", "ping 127.0.0.1 -n 4 >NUL"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	r := New().Execute(ctx, s)
	if r.Status != domain.CheckCancelled {
		t.Fatalf("%+v", r)
	}
}
func TestEventJournalExists(t *testing.T) {
	s := shellSpec(t, "echo one; echo two 1>&2")
	r := New().Execute(context.Background(), s)
	b, err := os.ReadFile(r.EventsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"stream":"stdout"`) || !strings.Contains(string(b), `"stream":"stderr"`) {
		t.Fatalf("%s", b)
	}
	if filepath.Base(r.EventsPath) != "events.ndjson" {
		t.Fatal(r.EventsPath)
	}
}
