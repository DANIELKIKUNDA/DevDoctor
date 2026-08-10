package releasecheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/certify"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/flaky"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/performance"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/supplychain"
)

type Status string

const (
	Pass          Status = "PASS"
	Fail          Status = "FAIL"
	Pending       Status = "PENDING"
	NotApplicable Status = "NOT_APPLICABLE"
)

type Gate struct {
	ID       string `json:"id"`
	Status   Status `json:"status"`
	Blocking bool   `json:"blocking"`
	Message  string `json:"message"`
	Evidence string `json:"evidence,omitempty"`
}
type Report struct {
	Verdict         string    `json:"verdict"`
	LocalReady      bool      `json:"local_ready"`
	ExternalPending bool      `json:"external_pending"`
	Gates           []Gate    `json:"gates"`
	GeneratedAt     time.Time `json:"generated_at"`
}
type Options struct {
	Root                 string
	StateDir             string
	Current              evidence.Fingerprints
	CertificationPolicy  config.CertificationPolicy
	RequireSBOM          bool
	PerformanceThreshold float64
	FlakyWindowRuns      int
}

func Analyze(ctx context.Context, o Options) (Report, error) {
	r := Report{Verdict: "NOT_READY", GeneratedAt: time.Now().UTC()}
	add := func(id string, status Status, blocking bool, msg, e string) {
		r.Gates = append(r.Gates, Gate{ID: id, Status: status, Blocking: blocking, Message: msg, Evidence: e})
	}
	clean, head, branch, err := gitState(ctx, o.Root, o.StateDir)
	if err != nil {
		return r, err
	}
	if clean {
		add("git-clean", Pass, true, "Git worktree is clean", head)
	} else {
		add("git-clean", Fail, true, "Git worktree has tracked or untracked changes", head)
	}
	if branch == "HEAD" || branch == "" {
		add("git-branch", Fail, true, "detached HEAD is not release-safe", branch)
	} else {
		add("git-branch", Pass, true, "release candidate is on a named branch", branch)
	}
	latestRun, runErr := latestRun(o.StateDir)
	if runErr != nil {
		add("latest-run", Fail, true, "no readable run state is available", "")
	} else {
		bad := false
		for _, x := range latestRun.Checks {
			if x.Status != "PASS" && x.Status != "SKIPPED_BY_POLICY" {
				bad = true
				break
			}
		}
		if bad {
			add("latest-run", Fail, true, "latest run contains a non-successful check", latestRun.RunID)
		} else {
			add("latest-run", Pass, true, "latest run completed without failed/blocked/timed-out checks", latestRun.RunID)
		}
	}
	latestEvidence, evErr := (evidence.Store{StateDir: o.StateDir}).LatestBySubject()
	if evErr != nil {
		add("evidence-ledger", Fail, true, "evidence ledger is missing or corrupt", "")
	} else {
		add("evidence-ledger", Pass, true, fmt.Sprintf("%d latest evidence subjects are readable", len(latestEvidence)), "")
	}
	if len(o.CertificationPolicy.Claims) == 0 {
		add("certification", Fail, true, "certification policy has no claims", "")
	} else if evErr != nil {
		add("certification", Fail, true, "cannot evaluate certification without evidence", "")
	} else {
		cur := certify.Evaluate(o.CertificationPolicy, latestEvidence, o.Current)
		if cur.Verdict == "CERTIFIED" {
			add("certification", Pass, true, "certification is fresh for current Git/config/environment/provider fingerprints", cur.CertificationID)
		} else {
			add("certification", Fail, true, "current evidence does not satisfy blocking certification claims", cur.CertificationID)
		}
	}
	flakyWindow := o.FlakyWindowRuns
	if flakyWindow <= 0 {
		flakyWindow = 20
	}
	fr, fe := flaky.AnalyzeRecent(o.StateDir, flakyWindow)
	if fe != nil {
		add("flaky-tests", Fail, true, "flaky history cannot be read", "")
	} else if len(fr.FlakyChecks) > 0 {
		add("flaky-tests", Fail, true, "flaky checks remain: "+strings.Join(fr.FlakyChecks, ", "), "")
	} else {
		add("flaky-tests", Pass, true, "no flaky check detected in recent release window", fmt.Sprintf("runs=%d/window=%d", fr.Runs, flakyWindow))
	}
	pr, pe := (performance.Store{StateDir: o.StateDir}).Load()
	if pe != nil {
		add("performance-history", Fail, true, "performance history is corrupt", "")
	} else if len(pr) < 2 {
		add("performance-history", Pending, false, "insufficient performance baseline; release may proceed if no performance claim is required", fmt.Sprintf("samples=%d", len(pr)))
	} else {
		cmp := performance.Compare(pr, o.PerformanceThreshold)
		if len(cmp.Regressions) > 0 {
			add("performance-regression", Fail, true, "performance regressions exceed threshold: "+strings.Join(cmp.Regressions, ", "), "")
		} else {
			add("performance-regression", Pass, true, "no recorded performance regression exceeds threshold", fmt.Sprintf("metrics=%d", len(cmp.Comparisons)))
		}
	}
	sr, se := supplychain.Analyze(ctx, o.Root)
	if se != nil {
		add("supply-chain", Fail, true, "supply-chain analysis failed", "")
	} else {
		critical := 0
		for _, f := range sr.Findings {
			if f.Severity == "critical" || f.Severity == "error" {
				critical++
			}
		}
		if critical > 0 {
			add("supply-chain", Fail, true, fmt.Sprintf("%d critical/error supply-chain findings", critical), sr.Fingerprint)
		} else {
			add("supply-chain", Pass, true, "no critical/error native supply-chain finding", sr.Fingerprint)
		}
	}
	sbomPath := filepath.Join(o.StateDir, "release", "sbom.cdx.json")
	if _, e := os.Stat(sbomPath); e == nil {
		add("sbom", Pass, o.RequireSBOM, "SBOM artifact exists", sbomPath)
	} else if o.RequireSBOM {
		add("sbom", Fail, true, "required SBOM artifact is missing", sbomPath)
	} else {
		add("sbom", Pending, false, "SBOM has not been generated yet", sbomPath)
	}
	add("windows-native", Pending, false, "Windows native process-tree/atomic-file behavior requires a Windows execution gate", "")
	add("github-actions-matrix", Pending, false, "full GitHub Actions matrix must be observed on the real repository", "")
	add("external-providers", Pending, false, "Docker/PostgreSQL/Redis/security/performance providers require controlled real-tool acceptance runs", "")
	sort.SliceStable(r.Gates, func(i, j int) bool { return r.Gates[i].ID < r.Gates[j].ID })
	local := true
	pending := false
	for _, g := range r.Gates {
		if g.Blocking && g.Status != Pass {
			local = false
		}
		if g.Status == Pending && (g.ID == "windows-native" || g.ID == "github-actions-matrix" || g.ID == "external-providers") {
			pending = true
		}
	}
	r.LocalReady = local
	r.ExternalPending = pending
	if local {
		r.Verdict = "LOCAL_RELEASE_CANDIDATE"
		if !pending {
			r.Verdict = "RELEASE_READY"
		}
	}
	return r, nil
}
func gitState(ctx context.Context, root, stateDir string) (bool, string, string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(cctx, "git", args...)
		cmd.Dir = root
		b, e := cmd.CombinedOutput()
		if e != nil {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(b)))
		}
		return strings.TrimSpace(string(b)), nil
	}
	head, e := run("rev-parse", "HEAD")
	if e != nil {
		return false, "", "", e
	}
	branch, e := run("rev-parse", "--abbrev-ref", "HEAD")
	if e != nil {
		return false, "", "", e
	}
	statusArgs := []string{"status", "--porcelain=v1", "--untracked-files=all", "--", "."}
	if rel, relErr := filepath.Rel(root, stateDir); relErr == nil {
		rel = filepath.ToSlash(rel)
		if rel != "." && rel != "" && rel != ".." && !strings.HasPrefix(rel, "../") {
			statusArgs = append(statusArgs, ":(exclude)"+strings.TrimSuffix(rel, "/")+"/**", ":(exclude)"+strings.TrimSuffix(rel, "/"))
		}
	}
	status, e := run(statusArgs...)
	if e != nil {
		return false, "", "", e
	}
	return status == "", head, branch, nil
}
func latestRun(stateDir string) (scheduler.RunState, error) {
	dir := filepath.Join(stateDir, "runs")
	es, err := os.ReadDir(dir)
	if err != nil {
		return scheduler.RunState{}, err
	}
	sink := scheduler.FileSink{StateDir: stateDir}
	var best scheduler.RunState
	found := false
	for _, e := range es {
		if !e.IsDir() {
			continue
		}
		st, er := sink.LoadRun(e.Name())
		if er != nil {
			continue
		}
		if !found || st.StartedAt.After(best.StartedAt) {
			best = st
			found = true
		}
	}
	if !found {
		return scheduler.RunState{}, errors.New("no run")
	}
	return best, nil
}
