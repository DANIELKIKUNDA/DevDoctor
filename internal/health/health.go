package health

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/flaky"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
)

type CheckHealth struct {
	CheckID           string             `json:"check_id"`
	Runs              int                `json:"runs"`
	PassRate          float64            `json:"pass_rate"`
	AverageDurationMS float64            `json:"average_duration_ms"`
	LastStatus        domain.CheckStatus `json:"last_status"`
}
type Report struct {
	Runs           int           `json:"runs"`
	SuccessfulRuns int           `json:"successful_runs"`
	RunPassRate    float64       `json:"run_pass_rate"`
	Checks         []CheckHealth `json:"checks"`
	FlakyChecks    []string      `json:"flaky_checks"`
	LatestRun      string        `json:"latest_run,omitempty"`
	GeneratedAt    time.Time     `json:"generated_at"`
	Warnings       []string      `json:"warnings,omitempty"`
}

func Analyze(stateDir string) (Report, error) {
	r := Report{GeneratedAt: time.Now().UTC()}
	root := filepath.Join(stateDir, "runs")
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	type agg struct {
		runs, passes int
		dur          time.Duration
		last         domain.CheckStatus
		latest       time.Time
	}
	m := map[string]*agg{}
	var latestAt time.Time
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, er := os.ReadFile(filepath.Join(root, e.Name(), "run.json"))
		if er != nil {
			r.Warnings = append(r.Warnings, "unreadable run "+e.Name())
			continue
		}
		var st scheduler.RunState
		if er = json.Unmarshal(b, &st); er != nil {
			r.Warnings = append(r.Warnings, "corrupt run "+e.Name())
			continue
		}
		r.Runs++
		runOK := true
		for id, res := range st.Checks {
			a := m[id]
			if a == nil {
				a = &agg{}
				m[id] = a
			}
			a.runs++
			if res.Status == domain.CheckPass {
				a.passes++
			} else if res.Status != domain.CheckSkipped {
				runOK = false
			}
			a.dur += res.Duration
			stamp := st.FinishedAt
			if stamp.IsZero() {
				stamp = st.StartedAt
			}
			if stamp.After(a.latest) {
				a.latest = stamp
				a.last = res.Status
			}
		}
		if runOK {
			r.SuccessfulRuns++
		}
		stamp := st.FinishedAt
		if stamp.IsZero() {
			stamp = st.StartedAt
		}
		if stamp.After(latestAt) {
			latestAt = stamp
			r.LatestRun = e.Name()
		}
	}
	if r.Runs > 0 {
		r.RunPassRate = float64(r.SuccessfulRuns) / float64(r.Runs)
	}
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		a := m[id]
		ch := CheckHealth{CheckID: id, Runs: a.runs, LastStatus: a.last}
		if a.runs > 0 {
			ch.PassRate = float64(a.passes) / float64(a.runs)
			ch.AverageDurationMS = float64(a.dur.Microseconds()) / 1000 / float64(a.runs)
		}
		r.Checks = append(r.Checks, ch)
	}
	fr, er := flaky.Analyze(stateDir)
	if er == nil {
		r.FlakyChecks = fr.FlakyChecks
	}
	sort.Strings(r.Warnings)
	return r, nil
}
