package flaky

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
)

type Check struct {
	CheckID            string             `json:"check_id"`
	Samples            int                `json:"samples"`
	Passes             int                `json:"passes"`
	Failures           int                `json:"failures"`
	Timeouts           int                `json:"timeouts"`
	Errors             int                `json:"errors"`
	Cancelled          int                `json:"cancelled"`
	RetryFlaky         int                `json:"retry_flaky"`
	OutcomeTransitions int                `json:"outcome_transitions"`
	Instability        float64            `json:"instability"`
	Classification     string             `json:"classification"`
	LastStatus         domain.CheckStatus `json:"last_status"`
}
type Report struct {
	Runs        int       `json:"runs"`
	WindowRuns  int       `json:"window_runs,omitempty"`
	Checks      []Check   `json:"checks"`
	FlakyChecks []string  `json:"flaky_checks"`
	CorruptRuns []string  `json:"corrupt_runs,omitempty"`
	GeneratedAt time.Time `json:"generated_at"`
}

func Analyze(stateDir string) (Report, error) {
	return AnalyzeRecent(stateDir, 0)
}

// AnalyzeRecent classifies instability over the newest maxRuns readable runs.
// maxRuns <= 0 preserves the full-history behavior. Release gates use a bounded
// recent window so a check that was fixed months ago does not poison releases
// forever, while retry-flakiness or outcome transitions inside the active window
// still block certification conservatively.
func AnalyzeRecent(stateDir string, maxRuns int) (Report, error) {
	r := Report{GeneratedAt: time.Now().UTC()}
	root := filepath.Join(stateDir, "runs")
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	type runRecord struct {
		id    string
		state scheduler.RunState
	}
	var records []runRecord
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, er := os.ReadFile(filepath.Join(root, e.Name(), "run.json"))
		if er != nil {
			r.CorruptRuns = append(r.CorruptRuns, e.Name())
			continue
		}
		var st scheduler.RunState
		if er = json.Unmarshal(b, &st); er != nil || st.Checks == nil || st.StartedAt.IsZero() {
			r.CorruptRuns = append(r.CorruptRuns, e.Name())
			continue
		}
		records = append(records, runRecord{id: e.Name(), state: st})
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].state.StartedAt.Equal(records[j].state.StartedAt) {
			return records[i].id < records[j].id
		}
		return records[i].state.StartedAt.Before(records[j].state.StartedAt)
	})
	if maxRuns > 0 && len(records) > maxRuns {
		records = records[len(records)-maxRuns:]
	}
	r.Runs = len(records)
	if maxRuns > 0 {
		r.WindowRuns = maxRuns
	}
	type hist struct {
		statuses []domain.CheckStatus
		flaky    int
	}
	by := map[string]*hist{}
	for _, rec := range records {
		ids := make([]string, 0, len(rec.state.Checks))
		for id := range rec.state.Checks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			res := rec.state.Checks[id]
			h := by[id]
			if h == nil {
				h = &hist{}
				by[id] = h
			}
			h.statuses = append(h.statuses, res.Status)
			if res.Flaky {
				h.flaky++
			}
		}
	}
	ids := make([]string, 0, len(by))
	for id := range by {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		h := by[id]
		c := Check{CheckID: id, Samples: len(h.statuses), RetryFlaky: h.flaky}
		var prev domain.CheckStatus
		for _, s := range h.statuses {
			switch s {
			case domain.CheckPass:
				c.Passes++
			case domain.CheckFail:
				c.Failures++
			case domain.CheckTimeout:
				c.Timeouts++
			case domain.CheckError:
				c.Errors++
			case domain.CheckCancelled:
				c.Cancelled++
			}
			if prev != "" && prev != s {
				c.OutcomeTransitions++
			}
			prev = s
			c.LastStatus = s
		}
		bad := c.Failures + c.Timeouts + c.Errors + c.Cancelled
		den := c.Samples
		if den > 0 {
			c.Instability = float64(bad+c.OutcomeTransitions+c.RetryFlaky) / float64(den*2)
			if c.Instability > 1 {
				c.Instability = 1
			}
		}
		switch {
		case c.Samples < 2:
			c.Classification = "insufficient-history"
		case c.RetryFlaky > 0 || c.OutcomeTransitions > 0 && c.Passes > 0 && bad > 0:
			c.Classification = "flaky"
		case bad > 0 && c.Passes == 0:
			c.Classification = "consistently-failing"
		default:
			c.Classification = "stable"
		}
		if c.Classification == "flaky" {
			r.FlakyChecks = append(r.FlakyChecks, id)
		}
		r.Checks = append(r.Checks, c)
	}
	sort.Strings(r.CorruptRuns)
	return r, nil
}
