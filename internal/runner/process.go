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
)

type ProcessExecutor struct{}

func New() *ProcessExecutor { return &ProcessExecutor{} }

type streamEvent struct {
	Sequence  uint64    `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream"`
	Bytes     int       `json:"bytes"`
}

func (p *ProcessExecutor) Execute(parent context.Context, spec Spec) domain.CheckResult {
	started := time.Now().UTC()
	result := domain.CheckResult{CheckID: spec.CheckID, Status: domain.CheckError, ExitCode: -1, StartedAt: started, CommandDigest: commandDigest(spec)}
	finish := func() domain.CheckResult {
		result.FinishedAt = time.Now().UTC()
		result.Duration = result.FinishedAt.Sub(result.StartedAt)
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
	stdoutFile, err := os.OpenFile(stdoutPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		result.ErrorCode = "RUNNER_STDOUT_OPEN"
		result.ErrorMessage = err.Error()
		return finish()
	}
	defer stdoutFile.Close()
	stderrFile, err := os.OpenFile(stderrPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		result.ErrorCode = "RUNNER_STDERR_OPEN"
		result.ErrorMessage = err.Error()
		return finish()
	}
	defer stderrFile.Close()
	eventsFile, err := os.OpenFile(eventsPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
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
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		result.ErrorCode = "RUNNER_STDOUT_PIPE"
		result.ErrorMessage = err.Error()
		return finish()
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		result.ErrorCode = "RUNNER_STDERR_PIPE"
		result.ErrorMessage = err.Error()
		return finish()
	}
	if err := cmd.Start(); err != nil {
		result.ErrorCode = "RUNNER_START"
		result.ErrorMessage = err.Error()
		return finish()
	}

	var lastActivity atomic.Int64
	var firstActivity atomic.Bool
	now := time.Now().UnixNano()
	lastActivity.Store(now)
	var stdoutBytes, stderrBytes atomic.Int64
	var sequence atomic.Uint64
	var eventMu sync.Mutex
	stream := func(name string, src io.Reader, dst io.Writer, bytes *atomic.Int64, done chan<- error) {
		buf := make([]byte, 32*1024)
		for {
			n, readErr := src.Read(buf)
			if n > 0 {
				firstActivity.Store(true)
				lastActivity.Store(time.Now().UnixNano())
				bytes.Add(int64(n))
				if _, err := dst.Write(buf[:n]); err != nil {
					done <- err
					return
				}
				e := streamEvent{Sequence: sequence.Add(1), Timestamp: time.Now().UTC(), Stream: name, Bytes: n}
				eventMu.Lock()
				encErr := json.NewEncoder(eventsFile).Encode(e)
				eventMu.Unlock()
				if encErr != nil {
					done <- encErr
					return
				}
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) || errors.Is(readErr, os.ErrClosed) || strings.Contains(strings.ToLower(readErr.Error()), "file already closed") {
					done <- nil
				} else {
					done <- readErr
				}
				return
			}
		}
	}
	streamDone := make(chan error, 2)
	go stream("stdout", stdout, stdoutFile, &stdoutBytes, streamDone)
	go stream("stderr", stderr, stderrFile, &stderrBytes, streamDone)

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
			_ = terminateProcessTree(cmd)
			select {
			case waitErr = <-waitDone:
			case <-time.After(2 * time.Second):
				_ = killProcessTree(cmd)
				waitErr = <-waitDone
			}
			result.Status = domain.CheckCancelled
			result.ErrorCode = "RUNNER_CANCELLED"
			result.ErrorMessage = parent.Err().Error()
			waited = true
		case <-ticker.C:
			elapsed := time.Since(started)
			if spec.Hard > 0 && elapsed >= spec.Hard {
				timeout = domain.TimeoutHard
			}
			if timeout == domain.TimeoutNone && spec.Startup > 0 && !firstActivity.Load() && elapsed >= spec.Startup {
				timeout = domain.TimeoutStartup
			}
			if timeout == domain.TimeoutNone && spec.Idle > 0 && firstActivity.Load() && time.Since(time.Unix(0, lastActivity.Load())) >= spec.Idle {
				timeout = domain.TimeoutIdle
			}
			if timeout != domain.TimeoutNone {
				_ = terminateProcessTree(cmd)
				select {
				case waitErr = <-waitDone:
				case <-time.After(1200 * time.Millisecond):
					_ = killProcessTree(cmd)
					waitErr = <-waitDone
				}
				result.Status = domain.CheckTimeout
				result.TimeoutKind = timeout
				result.ErrorCode = "RUNNER_TIMEOUT_" + string(timeout)
				result.ErrorMessage = "process exceeded " + strings.ToLower(string(timeout)) + " timeout"
				waited = true
			}
		}
	}
	for i := 0; i < 2; i++ {
		if streamErr := <-streamDone; streamErr != nil && result.ErrorCode == "" {
			result.Status = domain.CheckError
			result.ErrorCode = "RUNNER_STREAM"
			result.ErrorMessage = streamErr.Error()
		}
	}
	result.StdoutBytes, result.StderrBytes = stdoutBytes.Load(), stderrBytes.Load()
	if result.Status == domain.CheckCancelled || result.Status == domain.CheckTimeout || result.ErrorCode == "RUNNER_STREAM" {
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
