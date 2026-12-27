package scheduler

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/runner"
)

type StateSink interface{ SaveRun(RunState) error }

type RunState struct {
	RunID      string                        `json:"run_id"`
	StartedAt  time.Time                     `json:"started_at"`
	FinishedAt time.Time                     `json:"finished_at,omitempty"`
	Checks     map[string]domain.CheckResult `json:"checks"`
}

type Scheduler struct {
	Executor       runner.Executor
	MaxParallel    int
	ResourceLimits map[string]int
	Sink           StateSink
}

func (s Scheduler) Run(ctx context.Context, runID, root, artifactRoot string, checks map[string]config.CheckConfig) (RunState, error) {
	state := RunState{RunID: runID, StartedAt: time.Now().UTC(), Checks: make(map[string]domain.CheckResult, len(checks))}
	for id, c := range checks {
		if c.Enabled != nil && !*c.Enabled {
			state.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckSkipped, Attempts: 0}
		} else {
			state.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
		}
	}
	return s.runState(ctx, root, artifactRoot, checks, state)
}

func (s Scheduler) Resume(ctx context.Context, root, artifactRoot string, checks map[string]config.CheckConfig, state RunState) (RunState, error) {
	fresh := config.FreshChecks(checks)
	for id, c := range checks {
		r, ok := state.Checks[id]
		if !ok {
			state.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
			continue
		}
		if c.Enabled != nil && !*c.Enabled {
			r.Status = domain.CheckSkipped
			state.Checks[id] = r
			continue
		}
		if fresh[id] || (r.Status != domain.CheckPass && r.Status != domain.CheckSkipped) {
			state.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
		}
	}
	for id := range state.Checks {
		if _, ok := checks[id]; !ok {
			delete(state.Checks, id)
		}
	}
	state.FinishedAt = time.Time{}
	return s.runState(ctx, root, artifactRoot, checks, state)
}

// RunPrepared executes a caller-supplied initial state. Terminal PASS results may be
// pre-populated by deterministic cache lookup; all other enabled checks must be pending.
// The method is intentionally explicit so normal Run behavior remains unchanged.
func (s Scheduler) RunPrepared(ctx context.Context, root, artifactRoot string, checks map[string]config.CheckConfig, state RunState) (RunState, error) {
	if strings.TrimSpace(state.RunID) == "" {
		return RunState{}, fmt.Errorf("prepared run id is required")
	}
	if state.StartedAt.IsZero() {
		state.StartedAt = time.Now().UTC()
	}
	if state.Checks == nil {
		state.Checks = make(map[string]domain.CheckResult, len(checks))
	}
	fresh := config.FreshChecks(checks)
	for id, c := range checks {
		r, ok := state.Checks[id]
		if !ok || fresh[id] {
			r = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
		}
		if c.Enabled != nil && !*c.Enabled {
			r.Status = domain.CheckSkipped
			r.Cached = false
		}
		if r.CheckID == "" {
			r.CheckID = id
		}
		if r.Status == "" {
			r.Status = domain.CheckPending
		}
		if r.Status.Terminal() && r.Status != domain.CheckPass && r.Status != domain.CheckSkipped {
			r = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
		}
		state.Checks[id] = r
	}
	for id := range state.Checks {
		if _, ok := checks[id]; !ok {
			delete(state.Checks, id)
		}
	}
	return s.runState(ctx, root, artifactRoot, checks, state)
}

func (s Scheduler) runState(ctx context.Context, root, artifactRoot string, checks map[string]config.CheckConfig, state RunState) (RunState, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if s.Executor == nil {
		return RunState{}, fmt.Errorf("executor is required")
	}
	if s.MaxParallel < 1 {
		s.MaxParallel = 1
	}
	if err := validateDAG(checks); err != nil {
		return RunState{}, err
	}
	if err := s.save(state); err != nil {
		return state, fmt.Errorf("persist initial run state: %w", err)
	}
	type doneItem struct {
		id     string
		result domain.CheckResult
	}
	done := make(chan doneItem, len(checks))
	running := map[string]struct{}{}

	for {
		if runCtx.Err() != nil {
			for id, r := range state.Checks {
				if !r.Status.Terminal() && r.Status != domain.CheckRunning {
					r.Status = domain.CheckCancelled
					r.ErrorCode = "SCHEDULER_CANCELLED"
					r.ErrorMessage = ctx.Err().Error()
					state.Checks[id] = r
				}
			}
		}
		progress := false
		ids := prioritizedIDs(checks)
		for _, id := range ids {
			r := state.Checks[id]
			if r.Status != domain.CheckPending {
				continue
			}
			blocked := failedDependencies(checks[id], state.Checks)
			if len(blocked) > 0 {
				r.Status = domain.CheckBlocked
				r.BlockedBy = blocked
				r.ErrorCode = "DEPENDENCY_FAILED"
				r.ErrorMessage = "blocked by failed dependency"
				state.Checks[id] = r
				progress = true
				if err := s.save(state); err != nil {
					cancel()
					for len(running) > 0 {
						item := <-done
						delete(running, item.id)
						state.Checks[item.id] = item.result
					}
					return state, fmt.Errorf("persist blocked run state: %w", err)
				}
				continue
			}
			if !dependenciesDone(checks[id], state.Checks) {
				continue
			}
			if !s.resourceAvailable(id, checks, running) {
				continue
			}
			if len(running) >= s.MaxParallel {
				break
			}
			r.Status = domain.CheckRunning
			r.StartedAt = time.Now().UTC()
			state.Checks[id] = r
			progress = true
			if err := s.save(state); err != nil {
				cancel()
				for len(running) > 0 {
					item := <-done
					delete(running, item.id)
					state.Checks[item.id] = item.result
				}
				return state, fmt.Errorf("persist running state: %w", err)
			}
			running[id] = struct{}{}
			c := checks[id]
			go func(id string, c config.CheckConfig) {
				res := s.executeWithRetry(runCtx, id, root, artifactRoot, c)
				done <- doneItem{id: id, result: res}
			}(id, c)
		}
		if allTerminal(state.Checks) {
			break
		}
		if len(running) == 0 && !progress {
			return state, fmt.Errorf("scheduler deadlock")
		}
		if len(running) > 0 {
			select {
			case item := <-done:
				delete(running, item.id)
				state.Checks[item.id] = item.result
				if err := s.save(state); err != nil {
					cancel()
					for len(running) > 0 {
						next := <-done
						delete(running, next.id)
						state.Checks[next.id] = next.result
					}
					return state, fmt.Errorf("persist completed check state: %w", err)
				}
			case <-runCtx.Done():
			}
		}
	}
	state.FinishedAt = time.Now().UTC()
	if err := s.save(state); err != nil {
		return state, fmt.Errorf("persist final run state: %w", err)
	}
	return state, nil
}

func (s Scheduler) executeWithRetry(ctx context.Context, id, root, artifactRoot string, c config.CheckConfig) domain.CheckResult {
	attempts := c.Retry.MaxAttempts
	if attempts <= 0 {
		attempts = 1
	}
	backoff, _ := time.ParseDuration(c.Retry.Backoff)
	var previous domain.CheckStatus
	var res domain.CheckResult
	for attempt := 1; attempt <= attempts; attempt++ {
		spec := runner.Spec{CheckID: id, Executable: c.Command.Executable, Args: append([]string(nil), c.Command.Args...), WorkingDir: root, Environment: nil, ArtifactDir: filepath.Join(artifactRoot, "checks", id, fmt.Sprintf("attempt-%02d", attempt))}
		if wd := c.Command.WorkingDir; wd != "" {
			spec.WorkingDir = filepath.Join(root, filepath.FromSlash(wd))
		}
		spec.Startup, _ = time.ParseDuration(c.Timeout.Startup)
		spec.Idle, _ = time.ParseDuration(c.Timeout.Idle)
		spec.Hard, _ = time.ParseDuration(c.Timeout.Hard)
		res = s.Executor.Execute(ctx, spec)
		res.Attempts = attempt
		if previous != "" && previous != res.Status && res.Status == domain.CheckPass {
			res.Flaky = true
		}
		if res.Status == domain.CheckPass || res.Status == domain.CheckCancelled {
			return res
		}
		previous = res.Status
		if attempt < attempts && backoff > 0 {
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				res.Status = domain.CheckCancelled
				return res
			}
		}
	}
	return res
}

func (s Scheduler) save(state RunState) error {
	if s.Sink == nil {
		return nil
	}
	return s.Sink.SaveRun(state)
}

func validateDAG(checks map[string]config.CheckConfig) error {
	vis := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if vis[id] == 1 {
			return fmt.Errorf("check dependency cycle involving %s", id)
		}
		if vis[id] == 2 {
			return nil
		}
		vis[id] = 1
		for _, d := range checks[id].DependsOn {
			if _, ok := checks[d]; !ok {
				return fmt.Errorf("check %s depends on unknown %s", id, d)
			}
			if err := visit(d); err != nil {
				return err
			}
		}
		vis[id] = 2
		return nil
	}
	for id := range checks {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
func prioritizedIDs(checks map[string]config.CheckConfig) []string {
	ids := make([]string, 0, len(checks))
	for id := range checks {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := checks[ids[i]].Priority, checks[ids[j]].Priority
		if left != right {
			return left > right
		}
		return ids[i] < ids[j]
	})
	return ids
}

func (s Scheduler) resourceAvailable(id string, checks map[string]config.CheckConfig, running map[string]struct{}) bool {
	class := checks[id].ResourceClass
	if class == "" || len(s.ResourceLimits) == 0 {
		return true
	}
	limit, limited := s.ResourceLimits[class]
	if !limited {
		return true
	}
	used := 0
	for runningID := range running {
		if checks[runningID].ResourceClass == class {
			used++
		}
	}
	return used < limit
}

func dependenciesDone(c config.CheckConfig, results map[string]domain.CheckResult) bool {
	for _, d := range c.DependsOn {
		if !results[d].Status.Terminal() {
			return false
		}
	}
	return true
}
func failedDependencies(c config.CheckConfig, results map[string]domain.CheckResult) []string {
	var out []string
	for _, d := range c.DependsOn {
		r := results[d]
		if r.Status.Terminal() && !r.Status.Succeeded() {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}
func allTerminal(results map[string]domain.CheckResult) bool {
	for _, r := range results {
		if !r.Status.Terminal() {
			return false
		}
	}
	return true
}
