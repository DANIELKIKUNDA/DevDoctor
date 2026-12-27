package runner

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
)

type ProcessExecutor struct{}

func New() *ProcessExecutor { return &ProcessExecutor{} }

type streamEvent struct {
	Sequence  uint64    `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream"`
	Bytes     int       `json:"bytes"`
}

type eventWriter struct {
	stream        string
	dst           io.Writer
	events        io.Writer
	eventMu       *sync.Mutex
	sequence      *atomic.Uint64
	bytes         *atomic.Int64
	lastActivity  *atomic.Int64
	firstActivity *atomic.Bool
	origin        time.Time
	errorMu       *sync.Mutex
	streamError   *error
}

func (w *eventWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n, err := w.dst.Write(p)
	if n > 0 {
		w.firstActivity.Store(true)
		w.lastActivity.Store(time.Since(w.origin).Nanoseconds())
		w.bytes.Add(int64(n))
		w.eventMu.Lock()
		event := streamEvent{
			Sequence:  w.sequence.Add(1),
			Timestamp: time.Now().UTC(),
			Stream:    w.stream,
			Bytes:     n,
		}
		eventErr := json.NewEncoder(w.events).Encode(event)
		w.eventMu.Unlock()
		if eventErr != nil && err == nil {
			err = eventErr
		}
	}
	if err != nil {
		w.errorMu.Lock()
		if *w.streamError == nil {
			*w.streamError = err
		}
		w.errorMu.Unlock()
	}
	return n, err
}

func (p *ProcessExecutor) Execute(parent context.Context, spec Spec) domain.CheckResult {
	startedMono := time.Now()
	started := startedMono.UTC()
	result := domain.CheckResult{CheckID: spec.CheckID, Status: domain.CheckError, ExitCode: -1, StartedAt: started, CommandDigest: commandDigest(spec)}
	finish := func() domain.CheckResult {
		result.FinishedAt = time.Now().UTC()
		result.Duration = time.Since(startedMono)
		return result
	}
	if strings.TrimSpace(spec.CheckID) == "" || strings.TrimSpace(spec.Executable) == "" {
		result.ErrorCode = "RUNNER_INVALID_SPEC"
		result.ErrorMessage = "check id and executable are required"
		return finish()
	}
	if err := os.MkdirAll(spec.ArtifactDir, 0o700); err != nil {
		result.ErrorCode = "RUNNER_ARTIFACT_DIR"
		result.ErrorMessage = err.Error()
		return finish()
	}
	stdoutPath := filepath.Join(spec.ArtifactDir, "stdout.log")
	stderrPath := filepath.Join(spec.ArtifactDir, "stderr.log")
	eventsPath := filepath.Join(spec.ArtifactDir, "events.ndjson")
	stdoutFile, err := privatefile.Open(stdoutPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	if err != nil {
		result.ErrorCode = "RUNNER_STDOUT_OPEN"
		result.ErrorMessage = err.Error()
		return finish()
	}
	defer stdoutFile.Close()
	stderrFile, err := privatefile.Open(stderrPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	if err != nil {
		result.ErrorCode = "RUNNER_STDERR_OPEN"
		result.ErrorMessage = err.Error()
		return finish()
	}
	defer stderrFile.Close()
	eventsFile, err := privatefile.Open(eventsPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	if err != nil {
		result.ErrorCode = "RUNNER_EVENTS_OPEN"
		result.ErrorMessage = err.Error()
		return finish()
	}
	defer eventsFile.Close()
	result.StdoutPath, result.StderrPath, result.EventsPath = stdoutPath, stderrPath, eventsPath

	cmd := exec.Command(spec.Executable, spec.Args...)
	cmd.Dir = spec.WorkingDir
	if spec.Environment != nil {
		cmd.Env = spec.Environment
	}
	configureProcessTree(cmd)

	var lastActivity atomic.Int64
	var firstActivity atomic.Bool
	lastActivity.Store(0)
	var stdoutBytes, stderrBytes atomic.Int64
	var sequence atomic.Uint64
	var eventMu sync.Mutex
	var streamErrorMu sync.Mutex
	var streamError error
	cmd.Stdout = &eventWriter{
		stream:        "stdout",
		dst:           stdoutFile,
		events:        eventsFile,
		eventMu:       &eventMu,
		sequence:      &sequence,
		bytes:         &stdoutBytes,
		lastActivity:  &lastActivity,
		firstActivity: &firstActivity,
		origin:        startedMono,
		errorMu:       &streamErrorMu,
		streamError:   &streamError,
	}
	cmd.Stderr = &eventWriter{
		stream:        "stderr",
		dst:           stderrFile,
		events:        eventsFile,
		eventMu:       &eventMu,
		sequence:      &sequence,
		bytes:         &stderrBytes,
		lastActivity:  &lastActivity,
		firstActivity: &firstActivity,
		origin:        startedMono,
		errorMu:       &streamErrorMu,
		streamError:   &streamError,
	}
	if err := cmd.Start(); err != nil {
		result.ErrorCode = "RUNNER_START"
		result.ErrorMessage = err.Error()
		return finish()
	}

	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	var timeout domain.TimeoutKind
	var waitErr error
	waited := false
	for !waited {
		select {
		case waitErr = <-waitDone:
			waited = true
		case <-parent.Done():
			var stopped bool
			waitErr, stopped = stopProcessAndWait(cmd, waitDone, 2*time.Second)
			if !stopped {
				result.Status = domain.CheckError
				result.ErrorCode = "RUNNER_KILL_TIMEOUT"
				result.ErrorMessage = "process tree did not terminate after cancellation"
			} else {
				result.Status = domain.CheckCancelled
				result.ErrorCode = "RUNNER_CANCELLED"
				result.ErrorMessage = parent.Err().Error()
			}
			waited = true
		case <-ticker.C:
			elapsed := time.Since(startedMono)
			if spec.Hard > 0 && elapsed >= spec.Hard {
				timeout = domain.TimeoutHard
			}
			if timeout == domain.TimeoutNone && spec.Startup > 0 && !firstActivity.Load() && elapsed >= spec.Startup {
				timeout = domain.TimeoutStartup
			}
			if timeout == domain.TimeoutNone && spec.Idle > 0 && firstActivity.Load() && elapsed-time.Duration(lastActivity.Load()) >= spec.Idle {
				timeout = domain.TimeoutIdle
			}
			if timeout != domain.TimeoutNone {
				var stopped bool
				waitErr, stopped = stopProcessAndWait(cmd, waitDone, 1200*time.Millisecond)
				if !stopped {
					result.Status = domain.CheckError
					result.ErrorCode = "RUNNER_KILL_TIMEOUT"
					result.ErrorMessage = "process tree did not terminate after timeout"
				} else {
					result.Status = domain.CheckTimeout
					result.TimeoutKind = timeout
					result.ErrorCode = "RUNNER_TIMEOUT_" + string(timeout)
					result.ErrorMessage = "process exceeded " + strings.ToLower(string(timeout)) + " timeout"
				}
				waited = true
			}
		}
	}
	result.StdoutBytes, result.StderrBytes = stdoutBytes.Load(), stderrBytes.Load()
	streamErrorMu.Lock()
	capturedStreamError := streamError
	streamErrorMu.Unlock()
	if capturedStreamError != nil {
		result.Status = domain.CheckError
		result.ErrorCode = "RUNNER_STREAM"
		result.ErrorMessage = capturedStreamError.Error()
		return finish()
	}
	for _, artifact := range []*os.File{stdoutFile, stderrFile, eventsFile} {
		if syncErr := artifact.Sync(); syncErr != nil {
			result.Status = domain.CheckError
			result.ErrorCode = "RUNNER_ARTIFACT_SYNC"
			result.ErrorMessage = syncErr.Error()
			return finish()
		}
	}
	if result.Status == domain.CheckCancelled || result.Status == domain.CheckTimeout {
		return finish()
	}
	if waitErr == nil {
		result.Status = domain.CheckPass
		result.ExitCode = 0
		return finish()
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		result.Status = domain.CheckFail
		result.ExitCode = exitErr.ExitCode()
		result.ErrorCode = "PROCESS_EXIT_NONZERO"
		result.ErrorMessage = "process exited with code " + strconv.Itoa(result.ExitCode)
		return finish()
	}
	result.Status = domain.CheckError
	result.ErrorCode = "RUNNER_WAIT"
	result.ErrorMessage = waitErr.Error()
	return finish()
}

func stopProcessAndWait(cmd *exec.Cmd, waitDone <-chan error, grace time.Duration) (error, bool) {
	_ = terminateProcessTree(cmd)
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-waitDone:
		return err, true
	case <-timer.C:
	}
	_ = killProcessTree(cmd)
	killTimer := time.NewTimer(2 * time.Second)
	defer killTimer.Stop()
	select {
	case err := <-waitDone:
		return err, true
	case <-killTimer.C:
		return nil, false
	}
}

func commandDigest(spec Spec) string {
	h := sha256.New()
	w := bufio.NewWriter(h)
	fmt.Fprintln(w, spec.Executable)
	for _, arg := range spec.Args {
		fmt.Fprintln(w, arg)
	}
	fmt.Fprintln(w, spec.WorkingDir)
	_ = w.Flush()
	return hex.EncodeToString(h.Sum(nil))
}
