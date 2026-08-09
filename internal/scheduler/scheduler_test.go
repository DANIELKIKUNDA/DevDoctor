package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/runner"
)

type fakeExec struct {
	mu                sync.Mutex
	calls             map[string]int
	statuses          map[string][]domain.CheckStatus
	active, maxActive int
}

func (f *fakeExec) Execute(ctx context.Context, s runner.Spec) domain.CheckResult {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[s.CheckID]++
	n := f.calls[s.CheckID] - 1
	f.active++
	if f.active > f.maxActive {
		f.maxActive = f.active
	}
	f.mu.Unlock()
	time.Sleep(15 * time.Millisecond)
	f.mu.Lock()
	f.active--
	statuses := f.statuses[s.CheckID]
	st := domain.CheckPass
	if len(statuses) > 0 {
		if n >= len(statuses) {
			n = len(statuses) - 1
		}
		st = statuses[n]
	}
	f.mu.Unlock()
	return domain.CheckResult{CheckID: s.CheckID, Status: st, ExitCode: map[bool]int{true: 0, false: 1}[st == domain.CheckPass]}
}
func check(deps ...string) config.CheckConfig {
	return config.CheckConfig{Adapter: "generic", Command: config.CommandConfig{Executable: "x"}, DependsOn: deps, Retry: config.RetryConfig{MaxAttempts: 1}}
}
func TestDAGDependencyAndBlocked(t *testing.T) {
	f := &fakeExec{statuses: map[string][]domain.CheckStatus{"a": {domain.CheckFail}}}
	s := Scheduler{Executor: f, MaxParallel: 2}
	state, err := s.Run(context.Background(), "r", t.TempDir(), t.TempDir(), map[string]config.CheckConfig{"a": check(), "b": check("a")})
	if err != nil {
		t.Fatal(err)
	}
	if state.Checks["a"].Status != domain.CheckFail || state.Checks["b"].Status != domain.CheckBlocked {
		t.Fatalf("%+v", state.Checks)
	}
}
func TestRetryAndFlaky(t *testing.T) {
	c := check()
	c.Retry.MaxAttempts = 2
	f := &fakeExec{statuses: map[string][]domain.CheckStatus{"a": {domain.CheckFail, domain.CheckPass}}}
	state, err := (Scheduler{Executor: f, MaxParallel: 1}).Run(context.Background(), "r", t.TempDir(), t.TempDir(), map[string]config.CheckConfig{"a": c})
	if err != nil {
		t.Fatal(err)
	}
	r := state.Checks["a"]
	if r.Status != domain.CheckPass || r.Attempts != 2 || !r.Flaky {
		t.Fatalf("%+v", r)
	}
}
func TestParallelismBound(t *testing.T) {
	f := &fakeExec{statuses: map[string][]domain.CheckStatus{}}
	checks := map[string]config.CheckConfig{"a": check(), "b": check(), "c": check(), "d": check()}
	_, err := (Scheduler{Executor: f, MaxParallel: 2}).Run(context.Background(), "r", t.TempDir(), t.TempDir(), checks)
	if err != nil {
		t.Fatal(err)
	}
	if f.maxActive > 2 {
		t.Fatalf("max active %d", f.maxActive)
	}
}
func TestCycleRejected(t *testing.T) {
	_, err := (Scheduler{Executor: &fakeExec{}, MaxParallel: 1}).Run(context.Background(), "r", t.TempDir(), t.TempDir(), map[string]config.CheckConfig{"a": check("b"), "b": check("a")})
	if err == nil {
		t.Fatal("expected cycle error")
	}
}
