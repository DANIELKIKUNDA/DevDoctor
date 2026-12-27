package scheduler

import (
	"context"
	"path/filepath"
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

type failingSink struct {
	mu     sync.Mutex
	calls  int
	failAt int
}

func (s *failingSink) SaveRun(RunState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.calls == s.failAt {
		return context.DeadlineExceeded
	}
	return nil
}

func TestPersistenceFailureIsNotSilentlyIgnored(t *testing.T) {
	f := &fakeExec{statuses: map[string][]domain.CheckStatus{}}
	sink := &failingSink{failAt: 2} // initial state persists; RUNNING state fails before launch
	state, err := (Scheduler{Executor: f, MaxParallel: 1, Sink: sink}).Run(context.Background(), "r", t.TempDir(), t.TempDir(), map[string]config.CheckConfig{"a": check()})
	if err == nil {
		t.Fatal("state persistence failure must abort the run")
	}
	if state.Checks["a"].Status != domain.CheckRunning {
		t.Fatalf("expected in-memory RUNNING state at persistence failure, got %+v", state.Checks["a"])
	}
	f.mu.Lock()
	calls := f.calls["a"]
	f.mu.Unlock()
	if calls != 0 {
		t.Fatalf("check must not launch when RUNNING state cannot be persisted; calls=%d", calls)
	}
}

type cancelAwareExec struct {
	started chan string
}

func (e *cancelAwareExec) Execute(ctx context.Context, s runner.Spec) domain.CheckResult {
	e.started <- s.CheckID
	<-ctx.Done()
	return domain.CheckResult{CheckID: s.CheckID, Status: domain.CheckCancelled, ErrorCode: "CANCELLED", ErrorMessage: ctx.Err().Error()}
}

func TestPersistenceFailureCancelsAlreadyRunningChecks(t *testing.T) {
	exec := &cancelAwareExec{started: make(chan string, 2)}
	sink := &failingSink{failAt: 3} // initial + first RUNNING persist, then second RUNNING persist fails
	done := make(chan error, 1)
	go func() {
		_, err := (Scheduler{Executor: exec, MaxParallel: 2, Sink: sink}).Run(context.Background(), "r", t.TempDir(), t.TempDir(), map[string]config.CheckConfig{"a": check(), "b": check()})
		done <- err
	}()

	select {
	case id := <-exec.started:
		if id != "a" { // sorted IDs make a deterministic first launch
			t.Fatalf("unexpected first check %q", id)
		}
	case <-time.After(time.Second):
		t.Fatal("first check did not start")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected persistence failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not cancel/drain running check after persistence failure")
	}
}

func TestSkippedPrerequisiteBlocksDependentCheck(t *testing.T) {
	disabled := false
	prereq := check()
	prereq.Enabled = &disabled
	f := &fakeExec{statuses: map[string][]domain.CheckStatus{}}
	state, err := (Scheduler{Executor: f, MaxParallel: 2}).Run(context.Background(), "r", t.TempDir(), t.TempDir(), map[string]config.CheckConfig{
		"prepare":   prereq,
		"dependent": check("prepare"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if state.Checks["prepare"].Status != domain.CheckSkipped || state.Checks["dependent"].Status != domain.CheckBlocked {
		t.Fatalf("skipped prerequisite must not be treated as successful: %+v", state.Checks)
	}
}

type gateExec struct {
	started chan string
	release map[string]chan struct{}
}

func newGateExec(ids ...string) *gateExec {
	release := make(map[string]chan struct{}, len(ids))
	for _, id := range ids {
		release[id] = make(chan struct{})
	}
	return &gateExec{started: make(chan string, len(ids)), release: release}
}

func (e *gateExec) Execute(ctx context.Context, s runner.Spec) domain.CheckResult {
	e.started <- s.CheckID
	select {
	case <-e.release[s.CheckID]:
		return domain.CheckResult{CheckID: s.CheckID, Status: domain.CheckPass, ExitCode: 0}
	case <-ctx.Done():
		return domain.CheckResult{CheckID: s.CheckID, Status: domain.CheckCancelled, ErrorMessage: ctx.Err().Error()}
	}
}

func TestResourceClassLimitConstrainsOnlyThatClass(t *testing.T) {
	exec := newGateExec("cpu-a", "cpu-b", "io-a")
	cpuA, cpuB, ioCheck := check(), check(), check()
	cpuA.ResourceClass, cpuB.ResourceClass, ioCheck.ResourceClass = "cpu", "cpu", "io"
	done := make(chan error, 1)
	root, artifacts := t.TempDir(), t.TempDir()
	go func() {
		_, err := (Scheduler{Executor: exec, MaxParallel: 3, ResourceLimits: map[string]int{"cpu": 1}}).Run(context.Background(), "r", root, artifacts, map[string]config.CheckConfig{
			"cpu-a": cpuA,
			"cpu-b": cpuB,
			"io-a":  ioCheck,
		})
		done <- err
	}()

	first := <-exec.started
	second := <-exec.started
	started := map[string]bool{first: true, second: true}
	if started["cpu-a"] && started["cpu-b"] {
		t.Fatalf("two cpu checks started concurrently despite cpu=1: %v", started)
	}
	if !started["io-a"] {
		t.Fatalf("unlimited io class should run alongside one cpu check: %v", started)
	}
	select {
	case third := <-exec.started:
		t.Fatalf("second cpu check started before first released: %s", third)
	case <-time.After(40 * time.Millisecond):
	}
	activeCPU := "cpu-a"
	if started["cpu-b"] {
		activeCPU = "cpu-b"
	}
	close(exec.release[activeCPU])
	third := <-exec.started
	if third != "cpu-a" && third != "cpu-b" || third == activeCPU {
		t.Fatalf("unexpected third check %q after releasing %q", third, activeCPU)
	}
	close(exec.release["io-a"])
	close(exec.release[third])
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPrioritySelectsHigherPriorityFirst(t *testing.T) {
	exec := newGateExec("a-low", "z-high")
	low, high := check(), check()
	low.Priority = -10
	high.Priority = 50
	done := make(chan error, 1)
	root, artifacts := t.TempDir(), t.TempDir()
	go func() {
		_, err := (Scheduler{Executor: exec, MaxParallel: 1}).Run(context.Background(), "r", root, artifacts, map[string]config.CheckConfig{"a-low": low, "z-high": high})
		done <- err
	}()
	if first := <-exec.started; first != "z-high" {
		t.Fatalf("higher priority check should launch first, got %q", first)
	}
	close(exec.release["z-high"])
	if second := <-exec.started; second != "a-low" {
		t.Fatalf("lower priority check should launch second, got %q", second)
	}
	close(exec.release["a-low"])
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRunPreparedReusesCachedPass(t *testing.T) {
	dir := t.TempDir()
	exec := &fakeExec{statuses: map[string][]domain.CheckStatus{"b": {domain.CheckPass}}}
	s := Scheduler{Executor: exec, MaxParallel: 1}
	checks := map[string]config.CheckConfig{
		"a": {Command: config.CommandConfig{Executable: "noop"}},
		"b": {Command: config.CommandConfig{Executable: "noop"}, DependsOn: []string{"a"}},
	}
	state := RunState{RunID: "run-prepared", Checks: map[string]domain.CheckResult{"a": {CheckID: "a", Status: domain.CheckPass, Cached: true, CacheKey: "abc"}}}
	got, err := s.RunPrepared(context.Background(), dir, filepath.Join(dir, "artifacts"), checks, state)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Checks["a"].Cached || got.Checks["a"].Status != domain.CheckPass {
		t.Fatalf("a=%+v", got.Checks["a"])
	}
	if got.Checks["b"].Status != domain.CheckPass {
		t.Fatalf("b=%+v", got.Checks["b"])
	}
	exec.mu.Lock()
	callsA, callsB := exec.calls["a"], exec.calls["b"]
	exec.mu.Unlock()
	if callsA != 0 || callsB != 1 {
		t.Fatalf("calls a=%d b=%d", callsA, callsB)
	}
}

func TestRunPreparedRejectsMissingRunID(t *testing.T) {
	s := Scheduler{Executor: &fakeExec{statuses: map[string][]domain.CheckStatus{}}, MaxParallel: 1}
	_, err := s.RunPrepared(context.Background(), t.TempDir(), t.TempDir(), map[string]config.CheckConfig{}, RunState{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestResumeNeverReusesFreshCheckOrItsDependents(t *testing.T) {
	fresh := check()
	fresh.AlwaysRun = true
	checks := map[string]config.CheckConfig{"persistence": fresh, "dependent": check("persistence"), "independent": check()}
	f := &fakeExec{statuses: map[string][]domain.CheckStatus{"persistence": {domain.CheckPass, domain.CheckFail}}}
	s := Scheduler{Executor: f, MaxParallel: 2}
	root, artifacts := t.TempDir(), t.TempDir()
	first, e := s.Run(context.Background(), "fresh", root, artifacts, checks)
	if e != nil || first.Checks["dependent"].Status != domain.CheckPass {
		t.Fatalf("%+v %v", first, e)
	}
	resumed, e := s.Resume(context.Background(), root, artifacts, checks, first)
	if e != nil || resumed.Checks["persistence"].Status != domain.CheckFail || resumed.Checks["dependent"].Status != domain.CheckBlocked {
		t.Fatalf("%+v %v", resumed, e)
	}
	if f.calls["persistence"] != 2 || f.calls["dependent"] != 1 || f.calls["independent"] != 1 {
		t.Fatalf("unexpected executions %v", f.calls)
	}
}
