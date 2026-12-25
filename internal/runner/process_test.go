package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
	script := "echo alpha; echo beta 1>&2"
	if runtime.GOOS == "windows" {
		script = "echo alpha & echo beta 1>&2"
	}
	s := shellSpec(t, script)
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
	script := "echo one; echo two 1>&2"
	if runtime.GOOS == "windows" {
		script = "echo one & echo two 1>&2"
	}
	s := shellSpec(t, script)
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
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var previous uint64
	for _, line := range lines {
		var event struct {
			Sequence uint64 `json:"sequence"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		if event.Sequence <= previous {
			t.Fatalf("event sequence not monotonic: %d after %d", event.Sequence, previous)
		}
		previous = event.Sequence
	}
}

func TestLargeStdoutAndStderrAreStreamed(t *testing.T) {
	const size = 2 * 1024 * 1024
	s := shellSpec(t, "")
	s.Executable = os.Args[0]
	s.Args = []string{"-test.run=TestRunnerHelperProcess", "--"}
	s.Environment = append(os.Environ(), "DEVDOCTOR_RUNNER_HELPER=large", fmt.Sprintf("DEVDOCTOR_RUNNER_BYTES=%d", size))
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckPass {
		t.Fatalf("%+v", r)
	}
	if r.StdoutBytes != size || r.StderrBytes != size {
		t.Fatalf("unexpected byte metrics stdout=%d stderr=%d", r.StdoutBytes, r.StderrBytes)
	}
	for _, path := range []string{r.StdoutPath, r.StderrPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != size {
			t.Fatalf("%s size=%d", path, info.Size())
		}
	}
}

func TestTimeoutKillsProcessTree(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "child-survived.txt")
	s := shellSpec(t, "")
	s.Executable = os.Args[0]
	s.Args = []string{"-test.run=TestRunnerHelperProcess", "--"}
	s.Environment = append(os.Environ(), "DEVDOCTOR_RUNNER_HELPER=parent", "DEVDOCTOR_RUNNER_MARKER="+marker)
	s.Hard = 180 * time.Millisecond
	r := New().Execute(context.Background(), s)
	if r.Status != domain.CheckTimeout {
		t.Fatalf("%+v", r)
	}
	time.Sleep(850 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("child process survived parent timeout and wrote marker")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestRunnerHelperProcess(t *testing.T) {
	mode := os.Getenv("DEVDOCTOR_RUNNER_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "large":
		n, _ := strconv.Atoi(os.Getenv("DEVDOCTOR_RUNNER_BYTES"))
		chunk := bytes.Repeat([]byte("x"), 32*1024)
		remaining := n
		for remaining > 0 {
			part := chunk
			if remaining < len(part) {
				part = part[:remaining]
			}
			_, _ = os.Stdout.Write(part)
			_, _ = os.Stderr.Write(part)
			remaining -= len(part)
		}
		os.Exit(0)
	case "parent":
		cmd := exec.Command(os.Args[0], "-test.run=TestRunnerHelperProcess", "--")
		cmd.Env = append(os.Environ(), "DEVDOCTOR_RUNNER_HELPER=child")
		if err := cmd.Start(); err != nil {
			os.Exit(91)
		}
		time.Sleep(5 * time.Second)
		os.Exit(0)
	case "child":
		time.Sleep(600 * time.Millisecond)
		_ = os.WriteFile(os.Getenv("DEVDOCTOR_RUNNER_MARKER"), []byte("survived"), 0o600)
		os.Exit(0)
	default:
		os.Exit(92)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk write failed") }

func TestEventWriterCapturesStreamFailure(t *testing.T) {
	var seq atomic.Uint64
	var byteCount atomic.Int64
	var last atomic.Int64
	var first atomic.Bool
	var eventMu sync.Mutex
	var errMu sync.Mutex
	var captured error
	var events bytes.Buffer
	w := &eventWriter{
		stream: "stdout", dst: failingWriter{}, events: &events, eventMu: &eventMu,
		sequence: &seq, bytes: &byteCount, lastActivity: &last, firstActivity: &first,
		origin: time.Now(), errorMu: &errMu, streamError: &captured,
	}
	if _, err := w.Write([]byte("x")); err == nil {
		t.Fatal("expected writer error")
	}
	errMu.Lock()
	defer errMu.Unlock()
	if captured == nil || !strings.Contains(captured.Error(), "disk write failed") {
		t.Fatalf("stream failure was not captured: %v", captured)
	}
}
