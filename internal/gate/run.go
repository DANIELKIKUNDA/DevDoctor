package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/adapters"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/persistence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/runner"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/supplychain"
)

type Signal struct {
	Code     string `json:"code"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Severity string `json:"severity,omitempty"`
}
type Stage struct {
	ID           string   `json:"id"`
	Category     string   `json:"category"`
	Status       string   `json:"status"`
	Detail       string   `json:"detail,omitempty"`
	ExitCode     *int     `json:"exit_code,omitempty"`
	FindingCount int      `json:"finding_count,omitempty"`
	Findings     []Signal `json:"findings,omitempty"`
}
type Report struct {
	Status          string                    `json:"status"`
	ManifestVersion int                       `json:"manifest_version"`
	ManifestSHA256  string                    `json:"manifest_sha256"`
	BaseCommit      string                    `json:"base_commit"`
	WorktreeSHA256  string                    `json:"worktree_sha256,omitempty"`
	Architecture    *architecture.RepairBrief `json:"architecture,omitempty"`
	Persistence     *persistence.Report       `json:"persistence,omitempty"`
	Stages          []Stage                   `json:"stages"`
}

func (r *Report) add(id, category, status, detail string) {
	r.Stages = append(r.Stages, Stage{ID: id, Category: category, Status: status, Detail: detail})
}
func (r *Report) good() bool {
	for _, s := range r.Stages {
		if s.Status != "PASS" && s.Status != "NOT_APPLICABLE" {
			return false
		}
	}
	return true
}
func (r *Report) finish() {
	r.Status = "pass"
	for _, s := range r.Stages {
		if s.Status == "FAIL" {
			r.Status = "failed"
			return
		}
		if s.Status != "PASS" && s.Status != "NOT_APPLICABLE" {
			r.Status = "blocked"
		}
	}
}

// Run evaluates one trusted manifest against a stable disposable checkout.
// Required stages are not reused from caches. On failure the rest are
// explicitly blocked rather than executed against an unsafe checkout.
func Run(ctx context.Context, plan Plan) (rep Report) {
	m := plan.Manifest
	rep = Report{Status: "blocked", ManifestVersion: m.Version, ManifestSHA256: plan.ManifestSHA256, BaseCommit: m.BaseCommit, Stages: []Stage{}}
	defer rep.finish()
	snapshot, err := fingerprintWorktree(ctx, plan.Root)
	if err != nil {
		rep.add("workspace", "integrity", "BLOCKED", "cannot fingerprint Git checkout")
	}
	rep.WorktreeSHA256 = snapshot.digest
	knownDependencies := false
	knownMigrations := false
	verifyStable := func() bool {
		for _, input := range plan.Inputs {
			if _, err := pinnedFile(input.Path, input.SHA256, 1<<20); err != nil {
				rep.add("workspace", "integrity", "FAIL", "trusted gate input changed during validation")
				return false
			}
		}

		after, e := fingerprintWorktree(ctx, plan.Root)
		if e != nil || after.digest != snapshot.digest {
			rep.add("workspace", "integrity", "FAIL", "tracked or nonignored workspace changed during validation")
			return false
		}
		return true
	}
	if rep.good() {
		verifyStable()
	}
	if rep.good() {
		d, e := architecture.PinnedDelta(ctx, plan.Root, m.BaseCommit, plan.Policy, m.ArchitectureSHA256)
		if e != nil {
			rep.add("architecture", "architecture", "BLOCKED", "pinned architecture analysis could not be completed")
		} else {
			b := architecture.Brief(d)
			rep.Architecture = &b
			status := "PASS"
			if b.NewCount > 0 {
				status = "FAIL"
			}
			rep.Stages = append(rep.Stages, Stage{ID: "architecture", Category: "architecture", Status: status, FindingCount: b.NewCount, Detail: coverageDetail(b)})
		}
	} else {
		rep.add("architecture", "architecture", "BLOCKED", "workspace unavailable")
	}
	// Always inventory names after a successful Git snapshot, even if another
	// static check failed; do not read raw credential contents into a report.
	if snapshot.digest != "" {
		s := Stage{ID: "supply-chain", Category: "security", Status: "PASS"}
		inv, e := supplychain.Analyze(ctx, plan.Root)
		knownDependencies = len(inv.Components) > 0 || len(inv.Lockfiles) > 0
		if e != nil {
			s.Status = "BLOCKED"
			s.Detail = "dependency inventory could not be completed"
		}
		for _, p := range snapshot.paths {
			name := strings.ToLower(filepath.Base(p))
			if strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt") || name == "pyproject.toml" || name == "pom.xml" || name == "build.gradle" || name == "build.gradle.kts" || name == "cargo.toml" || name == "composer.json" || name == "gemfile" || name == "pipfile" {
				knownDependencies = true
			}
			for _, part := range strings.Split(strings.ToLower(filepath.ToSlash(p)), "/") {
				if part == "migrations" || part == "alembic" {
					knownMigrations = true
				}
			}
			if supplychain.SensitivePath(p) {
				s.FindingCount++
				if len(s.Findings) < 30 {
					s.Findings = append(s.Findings, Signal{Code: "SUPPLY_SENSITIVE_PATH", File: safeText(p), Severity: "critical"})
				}
			}
		}
		// Ignored .env files at the checkout root are not valid test inputs.
		for _, p := range []string{".env", "backend/.env"} {
			if _, e := os.Lstat(filepath.Join(plan.Root, p)); e == nil && !contains(snapshot.paths, p) {
				s.FindingCount++
				s.Findings = append(s.Findings, Signal{Code: "SUPPLY_LOCAL_ENV", File: p, Severity: "critical"})
			}
		}
		if s.FindingCount > 0 {
			s.Status = "FAIL"
			s.Detail = "credential-like files present; use a disposable checkout without secrets"
		}
		if s.Status == "PASS" {
			s.Detail = fmt.Sprintf("partial declaration inventory: %d components, %d lockfiles; not a vulnerability scan", len(inv.Components), len(inv.Lockfiles))
		}
		rep.Stages = append(rep.Stages, s)
	} else {
		rep.add("supply-chain", "security", "BLOCKED", "workspace unavailable")
	}
	// Command artifacts are private and temporary; only diagnostic identifiers
	// and file/line locations survive; never echo raw tool output.
	temp, e := os.MkdirTemp("", "devdoctor-gate-")
	if e != nil {
		rep.add("workspace", "integrity", "BLOCKED", "cannot create isolated artifact directory")
	} else {
		defer func() {
			if e := os.RemoveAll(temp); e != nil {
				rep.add("workspace", "integrity", "BLOCKED", "temporary evidence cleanup failed")
			}
		}()
	}
	if rep.good() {
		verifyStable()
	}
	categories := []string{"security", "quality"}
	if m.Version == 2 {
		categories = []string{"security", "dependencies", "quality", "migrations", "business"}
	}
	for _, category := range categories {
		if reason, absent := m.NotApplicable[category]; absent {
			if category == "dependencies" && knownDependencies {
				rep.add(category, category, "FAIL", "dependency declarations found; scanner required")
			} else if category == "migrations" && knownMigrations {
				rep.add(category, category, "FAIL", "migration paths found; acceptance check required")
			} else {
				rep.add(category, category, "NOT_APPLICABLE", safeText(reason))
			}
			continue
		}
		for _, check := range m.Checks {
			if check.Category != category {
				continue
			}
			if !rep.good() {
				rep.add(check.ID, category, "BLOCKED", "earlier required stage not passed")
				continue
			}
			rep.Stages = append(rep.Stages, runCheck(ctx, plan.Root, temp, check))
			verifyStable()
		}
	}
	if m.Persistence == nil && m.SQLitePersistence == nil {
		rep.add("persistence", "persistence", "NOT_APPLICABLE", safeText(m.PersistenceNotApplicable))
	} else if !rep.good() {
		rep.add("persistence", "persistence", "BLOCKED", "earlier required stage not passed")
	} else {
		var p persistence.Report
		detail := "disposable PostgreSQL contract"
		if m.SQLitePersistence != nil {
			p = persistence.VerifySQLite(ctx, plan.Root, *m.SQLitePersistence)
			detail = "disposable SQLite contract"
		} else {
			p = persistence.Verify(ctx, plan.Root, *m.Persistence)
		}
		rep.Persistence = &p
		status := "BLOCKED"
		if p.Status == "pass" {
			status = "PASS"
		} else if p.Status == "failed" {
			status = "FAIL"
		}
		rep.add("persistence", "persistence", status, detail)
		verifyStable()
	}
	if rep.good() && verifyStable() {
		// A trusted command may produce ignored build outputs. The snapshot
		// excludes these, so re-check classified architecture source before
		// granting a final pass.
		d, err := architecture.PinnedDelta(ctx, plan.Root, m.BaseCommit, plan.Policy, m.ArchitectureSHA256)
		if err != nil {
			rep.add("architecture-final", "architecture", "BLOCKED", "final architecture analysis could not be completed")
		} else {
			b := architecture.Brief(d)
			rep.Architecture = &b
			status := "PASS"
			if b.NewCount > 0 {
				status = "FAIL"
			}
			rep.Stages = append(rep.Stages, Stage{ID: "architecture-final", Category: "architecture", Status: status, FindingCount: b.NewCount, Detail: coverageDetail(b)})
			verifyStable()
		}
	} else {
		rep.add("architecture-final", "architecture", "BLOCKED", "earlier required stage not passed")
	}
	return rep
}
func coverageDetail(b architecture.RepairBrief) string {
	if b.Inventory.ScopeStatus == "partial" {
		return "partial architecture coverage; result is limited to approved scope"
	}
	return "architecture coverage of recognized sources in approved scope"
}
func contains(a []string, x string) bool {
	for _, v := range a {
		if v == x {
			return true
		}
	}
	return false
}

func safeText(s string) string {
	s = security.New().RedactString(s)
	if len(s) > 300 {
		s = s[:300]
	}
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}
func safeFile(root, file string) string {
	if filepath.IsAbs(file) {
		rel, err := filepath.Rel(root, file)
		if err != nil || outside(root, file) {
			return ""
		}
		file = rel
	}
	if strings.HasPrefix(filepath.ToSlash(file), "../") {
		return ""
	}
	return safeText(filepath.ToSlash(file))
}
func checkEnv(temp string) []string {
	env := []string{"HOME=" + temp, "USERPROFILE=" + temp, "TMP=" + temp, "TEMP=" + temp, "TMPDIR=" + temp, "NODE_ENV=test", "APP_ENV=test"}
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(k) {
		case "PATH", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH", "GOCACHE", "GOPATH":
			env = append(env, entry)
		}
	}
	return env
}
func runCheck(ctx context.Context, root, temp string, c Check) Stage {
	s := Stage{ID: c.ID, Category: c.Category, Status: "BLOCKED"}
	exe, err := exec.LookPath(c.Argv[0])
	if err != nil {
		s.Detail = "configured executable unavailable"
		return s
	}
	exe, err = realAbs(exe)
	if err != nil || !outside(root, exe) {
		s.Detail = "executable must be trusted and outside checkout"
		return s
	}
	dir := filepath.Join(temp, c.ID)
	home := filepath.Join(dir, "home")
	if err = os.MkdirAll(home, 0700); err != nil {
		s.Detail = "cannot prepare private check directory"
		return s
	}
	r := runner.New().Execute(ctx, runner.Spec{CheckID: c.ID, Executable: exe, Args: c.Argv[1:], WorkingDir: root, Environment: checkEnv(home), ArtifactDir: dir, Hard: time.Duration(c.TimeoutSeconds) * time.Second})
	s.ExitCode = &r.ExitCode
	if r.Status == domain.CheckFail {
		s.Status = "FAIL"
		s.Detail = "check returned nonzero"
	}
	if r.Status == domain.CheckPass {
		s.Status = "PASS"
	} else if r.Status != domain.CheckFail {
		s.Detail = "check did not complete successfully: " + string(r.Status)
	}
	if r.StdoutPath == "" || r.StderrPath == "" {
		if s.Status == "PASS" && (c.Category == "security" || c.Category == "dependencies") && c.Adapter != "generic" {
			s.Status = "BLOCKED"
			s.Detail = "required scanner JSON missing, invalid or incomplete"
		}
		return s
	}
	reg := adapters.NewRegistry()
	a, ok := reg.Get(c.Adapter)
	if !ok {
		s.Status = "BLOCKED"
		s.Detail = "unknown adapter"
		return s
	}
	ds, e := a.Parse(r)
	if e != nil && s.Status == "PASS" {
		s.Status = "BLOCKED"
		s.Detail = "diagnostic parsing failed"
	}
	for _, d := range ds {
		if d.Severity == diagnostics.SeverityError || d.Severity == diagnostics.SeverityCritical || s.Category == "security" || s.Category == "dependencies" {
			s.FindingCount++
			if len(s.Findings) < 30 {
				s.Findings = append(s.Findings, Signal{Code: safeText(d.Code), File: safeFile(root, d.File), Line: d.Line, Severity: string(d.Severity)})
			}
		}
	}
	if (c.Category == "security" || c.Category == "dependencies") && c.Adapter != "generic" && r.Status == domain.CheckPass {
		n, e := securityCount(c.Adapter, r.StdoutPath)
		if e == nil && c.Category == "dependencies" {
			e = requirePackageEvidence(r.StdoutPath)
		}
		if e != nil {
			s.Status = "BLOCKED"
			s.Detail = "required scanner JSON missing, invalid or incomplete"
		}
		if n > s.FindingCount {
			s.FindingCount = n
		}
	}
	if s.FindingCount > 0 {
		s.Status = "FAIL"
		s.Detail = "blocking tool findings"
	}
	return s
}

// Known security providers must produce complete JSON even on exit zero.
// This prevents a scanner configured to exit zero after findings from passing.
func securityCount(adapter, path string) (int, error) {
	f, e := os.Open(path)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if e != nil || len(b) > 8<<20 {
		return 0, fmt.Errorf("scanner output too large")
	}
	arr := func(raw json.RawMessage) ([]json.RawMessage, error) {
		var a []json.RawMessage
		if !strings.HasPrefix(strings.TrimSpace(string(raw)), "[") || json.Unmarshal(raw, &a) != nil {
			return nil, fmt.Errorf("expected array")
		}
		return a, nil
	}
	var data map[string]json.RawMessage
	switch adapter {
	case "gitleaks":
		a, e := arr(b)
		return len(a), e
	case "semgrep":
		if json.Unmarshal(b, &data) != nil {
			return 0, fmt.Errorf("invalid semgrep JSON")
		}
		a, e := arr(data["results"])
		if e != nil {
			return 0, e
		}
		errs, e := arr(data["errors"])
		if e != nil || len(errs) > 0 {
			return 0, fmt.Errorf("incomplete semgrep scan")
		}
		return len(a), nil
	case "trivy":
		if json.Unmarshal(b, &data) != nil {
			return 0, fmt.Errorf("invalid trivy JSON")
		}
		results, e := arr(data["Results"])
		if e != nil {
			return 0, e
		}
		n := 0
		for _, r := range results {
			var obj map[string]json.RawMessage
			if json.Unmarshal(r, &obj) != nil {
				return 0, fmt.Errorf("invalid trivy result")
			}
			for _, key := range []string{"Vulnerabilities", "Misconfigurations", "Secrets", "Licenses"} {
				raw, ok := obj[key]
				if !ok || string(raw) == "null" {
					continue
				}
				a, e := arr(raw)
				if e != nil {
					return 0, e
				}
				n += len(a)
			}
		}
		return n, nil
	}
	return 0, fmt.Errorf("unsupported security provider")
}

// A clean dependency scan must show actual package evidence, not an empty
// Results array (for example a scanner with the wrong target or empty scope).
func requirePackageEvidence(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if e != nil || len(b) > 8<<20 {
		return fmt.Errorf("dependency evidence unavailable")
	}
	var report struct {
		SchemaVersion int
		Results       []struct {
			Target, Class, Type string
			Packages            []struct{ Name, Version string }
		}
	}
	if json.Unmarshal(b, &report) != nil || report.SchemaVersion != 2 {
		return fmt.Errorf("invalid dependency report")
	}
	n := 0
	for _, result := range report.Results {
		if result.Class != "lang-pkgs" && result.Class != "os-pkgs" {
			continue
		}
		if result.Target == "" || result.Type == "" {
			return fmt.Errorf("incomplete dependency target")
		}
		for _, pkg := range result.Packages {
			if pkg.Name == "" || pkg.Version == "" {
				return fmt.Errorf("incomplete package evidence")
			}
			n++
		}
	}
	if n == 0 {
		return fmt.Errorf("no package evidence from dependency scanner")
	}
	return nil
}
