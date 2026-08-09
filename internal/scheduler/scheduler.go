package scheduler

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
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
	Executor    runner.Executor
	MaxParallel int
	Sink        StateSink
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
		if r.Status != domain.CheckPass && r.Status != domain.CheckSkipped {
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

func (s Scheduler) runState(ctx context.Context, root, artifactRoot string, checks map[string]config.CheckConfig, state RunState) (RunState, error) {
	if s.Executor == nil {
		return RunState{}, fmt.Errorf("executor is required")
	}
	if s.MaxParallel < 1 {
		s.MaxParallel = 1
	}
	if err := validateDAG(checks); err != nil {
		return RunState{}, err
	}
	_ = s.save(state)
	type doneItem struct {
		id     string
		result domain.CheckResult
	}
	done := make(chan doneItem, len(checks))
	running := map[string]struct{}{}
	var mu sync.Mutex

	for {
		if ctx.Err() != nil {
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
		ids := sortedIDs(checks)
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
				_ = s.save(state)
				continue
			}
			if !dependenciesDone(checks[id], state.Checks) {
				continue
			}
			if len(running) >= s.MaxParallel {
				break
			}
			r.Status = domain.CheckRunning
			r.StartedAt = time.Now().UTC()
			state.Checks[id] = r
			running[id] = struct{}{}
			progress = true
			_ = s.save(state)
			c := checks[id]
			go func(id string, c config.CheckConfig) {
				res := s.executeWithRetry(ctx, id, root, artifactRoot, c)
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
				mu.Lock()
				delete(running, item.id)
				state.Checks[item.id] = item.result
				mu.Unlock()
				_ = s.save(state)
			case <-ctx.Done():
			}
		}
	}
	state.FinishedAt = time.Now().UTC()
	_ = s.save(state)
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
func sortedIDs(checks map[string]config.CheckConfig) []string {
	ids := make([]string, 0, len(checks))
	for id := range checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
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
