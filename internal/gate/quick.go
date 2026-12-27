package gate

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/persistence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/supplychain"
)

// QuickReport is development-only evidence. A pass never certifies delivery.
type QuickReport struct {
	Status              string                    `json:"status"`
	BaseCommit          string                    `json:"base_commit"`
	ManifestSHA256      string                    `json:"manifest_sha256"`
	WorktreeSHA256      string                    `json:"worktree_sha256,omitempty"`
	Architecture        *architecture.RepairBrief `json:"architecture,omitempty"`
	Stages              []Stage                   `json:"stages"`
	ChangedCount        int                       `json:"changed_count"`
	ChangedFiles        []string                  `json:"changed_files"`
	ChangedFilesOmitted int                       `json:"changed_files_omitted,omitempty"`
	SelectedCount       int                       `json:"selected_count"`
	SkippedCount        int                       `json:"skipped_count"`
	DurationMS          int64                     `json:"duration_ms"`
	FullRequired        bool                      `json:"full_required"`
	SelectionReason     string                    `json:"selection_reason"`
	DeliveryCertified   bool                      `json:"delivery_certified"`
	Isolation           string                    `json:"isolation"`
}

func (r *QuickReport) add(id, category, status, detail string) {
	r.Stages = append(r.Stages, Stage{ID: id, Category: category, Status: status, Detail: detail})
}
func (r *QuickReport) good() bool {
	for _, s := range r.Stages {
		if s.Status != "PASS" && s.Status != "NOT_APPLICABLE" && s.Status != "SKIPPED" {
			return false
		}
	}
	return true
}
func (r *QuickReport) finish() {
	r.Status = "pass"
	for _, s := range r.Stages {
		if s.Status == "FAIL" {
			r.Status = "failed"
			return
		}
		if s.Status != "PASS" && s.Status != "NOT_APPLICABLE" && s.Status != "SKIPPED" {
			r.Status = "blocked"
		}
	}
}

// NUL-delimited Git output safely handles spaces. Independent index and
// worktree diffs deliberately include files whose staged and unstaged changes
// cancel one another. Rename detection is off, so old+new paths are retained.
func quickChanges(ctx context.Context, root, base string) ([]string, bool, error) {
	if err := RejectGitFilters(ctx, root); err != nil {
		return nil, true, err
	}
	seen := map[string]bool{}
	broad := false
	for _, args := range [][]string{{"diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-status", "-z", base, "--"}, {"diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-status", "-z", base, "--"}, {"diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-status", "-z", "--"}} {
		b, e := gitRead(ctx, root, args...)
		if e != nil {
			return nil, true, e
		}
		a := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
		if len(b) == 0 {
			continue
		}
		if len(a)%2 != 0 {
			return nil, true, fmt.Errorf("invalid git change inventory")
		}
		for i := 0; i < len(a); i += 2 {
			if !quickSafePath(a[i+1]) {
				return nil, true, fmt.Errorf("unsafe change path")
			}
			seen[a[i+1]] = true
			if a[i] != "M" && a[i] != "A" {
				broad = true
			}
		}
	}
	b, e := gitRead(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if e != nil {
		return nil, true, e
	}
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			if !quickSafePath(p) {
				return nil, true, fmt.Errorf("unsafe untracked path")
			}
			seen[p] = true
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, broad, nil
}
func quickSafePath(p string) bool {
	if p == "" || filepath.IsAbs(p) || strings.ContainsAny(p, "\\:\x00\r\n\t") || filepath.ToSlash(filepath.Clean(p)) != p {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if s == "." || s == ".." || s == "" || strings.EqualFold(s, ".git") {
			return false
		}
	}
	return true
}
func quickSensitivePath(p string) bool {
	if supplychain.SensitivePath(p) {
		return true
	}
	n := strings.ToLower(filepath.Base(p))
	switch n {
	case ".git-credentials", ".netrc", ".npmrc", ".pypirc", "credentials.json", "service-account.json", "kubeconfig", "credentials", ".pgpass", ".my.cnf", ".dockercfg":
		return true
	}
	switch filepath.Ext(n) {
	case ".p12", ".pfx", ".sqlite", ".sqlite3", ".db", ".dump", ".bak":
		return true
	}
	return false
}
func quickPatternValid(p string) bool {
	p = strings.TrimSuffix(p, "/**")
	return quickSafePath(p) && !strings.ContainsAny(p, "*?[]")
}
func quickMatch(pattern, p string) bool {
	if strings.HasSuffix(pattern, "/**") {
		return strings.HasPrefix(p, strings.TrimSuffix(pattern, "**"))
	}
	return p == pattern
}
func quickOrdinarySource(p string) bool {
	l := strings.ToLower(p)
	name := filepath.Base(l)
	if strings.HasPrefix(name, ".") || strings.Contains(name, "config") || strings.Contains(name, "lock") || strings.Contains(name, "docker") || strings.Contains(name, "setup") || strings.Contains(name, "requirements") || strings.Contains(name, "manifest") || strings.Contains(name, "makefile") || strings.Contains(name, "migration") || strings.Contains(name, "conftest") || quickSensitivePath(p) {
		return false
	}
	for _, part := range strings.Split(l, "/") {
		switch part {
		case ".github", ".devdoctor", "migrations", "alembic", "scripts", "deploy", "ci", "config", "configs", "build", "tools", "tooling":
			return false
		}
	}
	switch filepath.Ext(l) {
	case ".py", ".ts", ".tsx", ".js", ".jsx", ".go", ".java", ".cs", ".rs", ".kt", ".swift", ".rb", ".php":
		return true
	}
	return false
}
func selectQuick(m Manifest, files []string, broad bool) (map[string]bool, bool, string) {
	all := broad || len(files) == 0
	why := "owner-approved path scope"
	if all {
		why = "empty or structural change; all approved checks selected"
	}
	for _, p := range files {
		mapped := false
		for _, c := range m.Checks {
			for _, pat := range c.QuickPaths {
				if quickMatch(pat, p) {
					mapped = true
				}
			}
		}
		if !mapped || !quickOrdinarySource(p) {
			all = true
			why = "unmapped, configuration, dependency or unknown change; all approved checks selected"
		}
	}
	selected := map[string]bool{}
	for _, c := range m.Checks {
		if all || c.Category == "security" || len(c.QuickPaths) == 0 {
			selected[c.ID] = true
			continue
		}
		for _, p := range files {
			for _, pat := range c.QuickPaths {
				if quickMatch(pat, p) {
					selected[c.ID] = true
				}
			}
		}
	}
	return selected, all, why
}

// Copy only fingerprinted worktree paths. Never copy .git, ignored stores,
// credentials by name, symlinks, external links or candidate environments.
// It is an isolated source copy, not an OS security sandbox.
func quickCopy(ctx context.Context, root, dst string, snap snapshot) (map[string][32]byte, error) {
	// Resolve only the root aliases; every descendant still undergoes strict
	// link rejection. This handles macOS /var and other legitimate root aliases.
	var err error
	root, err = realAbs(root)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve source root")
	}
	dst, err = realAbs(dst)
	if err != nil || !outside(root, dst) {
		return nil, fmt.Errorf("unsafe copy root")
	}
	hashes := map[string][32]byte{}
	fold := map[string]bool{}
	var total int64
	for _, p := range snap.paths {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		if !quickSafePath(p) || fold[strings.ToLower(p)] || quickSensitivePath(p) {
			return nil, fmt.Errorf("unsafe, ambiguous or credential-like source")
		}
		fold[strings.ToLower(p)] = true
		src := filepath.Join(root, filepath.FromSlash(p))
		info, e := os.Lstat(src)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("nonregular source")
		}
		actual, e := filepath.EvalSymlinks(src)
		if e != nil || !unlinkedQuickSource(root, src, actual) {
			return nil, fmt.Errorf("linked source")
		}
		total += info.Size()
		if total > 512<<20 {
			return nil, fmt.Errorf("source copy exceeds limit")
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return nil, e
		}
		in, e := os.Open(src)
		if e != nil {
			return nil, e
		}
		out, e := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()&0700|0600)
		if e != nil {
			in.Close()
			return nil, e
		}
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, info.Size()+1))
		ce := out.Close()
		ie := in.Close()
		if e != nil || ce != nil || ie != nil || n != info.Size() {
			return nil, fmt.Errorf("unstable source copy")
		}
		var sum [32]byte
		copy(sum[:], h.Sum(nil))
		hashes[p] = sum
	}
	return hashes, nil
}
func quickCopyStable(root string, hashes map[string][32]byte) bool {
	root, err := realAbs(root)
	if err != nil {
		return false
	}
	var total int64
	for p, want := range hashes {
		path := filepath.Join(root, filepath.FromSlash(p))
		s, e := os.Lstat(path)
		if e != nil || !s.Mode().IsRegular() || s.Size() > 512<<20 {
			return false
		}
		total += s.Size()
		if total > 512<<20 {
			return false
		}
		actual, e := filepath.EvalSymlinks(path)
		if e != nil || !unlinkedQuickSource(root, path, actual) {
			return false
		}
		f, e := os.Open(path)
		if e != nil {
			return false
		}
		h := sha256.New()
		n, e := io.Copy(h, io.LimitReader(f, s.Size()+1))
		f.Close()
		var got [32]byte
		copy(got[:], h.Sum(nil))
		if e != nil || n != s.Size() || got != want {
			return false
		}
	}
	return true
}

// RunQuick evaluates freshly approved checks in a credential-name-screened
// disposable source directory. Approved commands are still trusted code, not
// sandboxed processes. No Git history, ignored files or existing dependency
// directories are copied; missing tools/dependencies cause blocked/fail.
func RunQuick(ctx context.Context, plan Plan) (rep QuickReport) {
	start := time.Now()
	rep = QuickReport{Status: "blocked", BaseCommit: plan.Manifest.BaseCommit, ManifestSHA256: plan.ManifestSHA256, Stages: []Stage{}, ChangedFiles: []string{}, Isolation: "disposable source copy, no Git history or ignored files; approved commands are not an OS sandbox"}
	defer func() { rep.DurationMS = time.Since(start).Milliseconds(); rep.finish() }()
	// Reload authoritative pins, never trust mutable in-memory copies of argv.
	if len(plan.Inputs) < 2 {
		rep.add("workspace", "integrity", "BLOCKED", "trusted manifest unavailable")
		return
	}
	p, e := Load(plan.Root, plan.Inputs[0].Path, plan.ManifestSHA256)
	if e != nil {
		rep.add("workspace", "integrity", "BLOCKED", "trusted manifest or input pin invalid")
		return
	}
	plan = p
	m := p.Manifest
	rep.BaseCommit = m.BaseCommit
	if e = RejectGitFilters(ctx, p.Root); e != nil {
		rep.add("workspace", "integrity", "BLOCKED", "Git clean/process filters require independent review")
		return
	}
	snap, e := fingerprintWorktree(ctx, p.Root)
	if e != nil {
		rep.add("workspace", "integrity", "BLOCKED", "cannot fingerprint checkout")
		return
	}
	rep.WorktreeSHA256 = snap.digest
	stable := func() bool {
		for _, i := range p.Inputs {
			if _, e := pinnedFile(i.Path, i.SHA256, 1<<20); e != nil {
				rep.add("workspace", "integrity", "FAIL", "trusted input changed")
				return false
			}
		}
		s, e := fingerprintWorktree(ctx, p.Root)
		if e != nil || s.digest != snap.digest {
			rep.add("workspace", "integrity", "FAIL", "original checkout changed during validation")
			return false
		}
		return true
	}
	files, broad, e := quickChanges(ctx, p.Root, m.BaseCommit)
	if e != nil {
		rep.add("changes", "integrity", "BLOCKED", "change inventory unavailable")
		return
	}
	rep.ChangedCount = len(files)
	for i, f := range files {
		if i >= 100 {
			rep.ChangedFilesOmitted = len(files) - i
			break
		}
		rep.ChangedFiles = append(rep.ChangedFiles, safeText(f))
	}
	selected, all, why := selectQuick(m, files, broad)
	rep.FullRequired = all
	rep.SelectionReason = why
	rep.SelectedCount = len(selected)
	rep.SkippedCount = len(m.Checks) - len(selected)
	var delta architecture.DeltaReport
	if stable() {
		delta, e = architecture.PinnedDelta(ctx, p.Root, m.BaseCommit, p.Policy, m.ArchitectureSHA256)
		if e != nil {
			rep.add("architecture", "architecture", "BLOCKED", "pinned architecture analysis incomplete")
		} else {
			b := architecture.Brief(delta)
			rep.Architecture = &b
			s := "PASS"
			if b.Inventory.ScopeStatus != "complete" {
				s = "BLOCKED"
			}
			if b.NewCount > 0 {
				s = "FAIL"
			}
			rep.Stages = append(rep.Stages, Stage{ID: "architecture", Category: "architecture", Status: s, FindingCount: b.NewCount, Detail: coverageDetail(b)})
		}
	}
	supply := Stage{ID: "supply-chain", Category: "security", Status: "PASS"}
	inv, e := supplychain.Analyze(ctx, p.Root)
	if e != nil {
		supply.Status = "BLOCKED"
		supply.Detail = "dependency inventory unavailable"
	}
	knownDeps := len(inv.Components) > 0 || len(inv.Lockfiles) > 0
	knownMigrations := false
	for _, f := range snap.paths {
		if quickSensitivePath(f) {
			supply.FindingCount++
			if len(supply.Findings) < 30 {
				supply.Findings = append(supply.Findings, Signal{Code: "SUPPLY_SENSITIVE_PATH", File: safeText(f), Severity: "critical"})
			}
		}
		n := strings.ToLower(filepath.Base(f))
		if strings.HasPrefix(n, "requirements") && strings.HasSuffix(n, ".txt") || n == "pyproject.toml" || n == "pom.xml" || n == "build.gradle" || n == "build.gradle.kts" || n == "cargo.toml" || n == "composer.json" || n == "gemfile" || n == "pipfile" {
			knownDeps = true
		}
		for _, part := range strings.Split(strings.ToLower(f), "/") {
			if part == "migrations" || part == "alembic" {
				knownMigrations = true
			}
		}
	}
	for _, f := range []string{".env", "backend/.env"} {
		if _, e := os.Lstat(filepath.Join(p.Root, f)); e == nil && !contains(snap.paths, f) {
			supply.FindingCount++
			supply.Findings = append(supply.Findings, Signal{Code: "SUPPLY_LOCAL_ENV", File: f, Severity: "critical"})
		}
	}
	if supply.FindingCount > 0 {
		supply.Status = "FAIL"
		supply.Detail = "credential-like files present; disposable checkout without secrets required"
	}
	rep.Stages = append(rep.Stages, supply)
	temp, e := os.MkdirTemp("", "devdoctor-quick-")
	if e != nil {
		rep.add("workspace", "integrity", "BLOCKED", "cannot prepare disposable copy")
	} else {
		defer func() {
			if e := os.RemoveAll(temp); e != nil {
				rep.add("workspace", "integrity", "BLOCKED", "cleanup failed")
			}
		}()
		if canonical, e := realAbs(temp); e == nil && outside(p.Root, canonical) {
			temp = canonical
		} else {
			rep.add("workspace", "integrity", "BLOCKED", "cannot resolve temporary directory")
		}
	}
	var hashes map[string][32]byte
	root := filepath.Join(temp, "source")
	artifacts := filepath.Join(temp, "artifacts")
	if rep.good() && stable() {
		if e = os.Mkdir(root, 0700); e == nil {
			hashes, e = quickCopy(ctx, p.Root, root, snap)
		}
		if e != nil {
			rep.add("workspace", "integrity", "BLOCKED", "source copy could not be verified")
		} else if !quickCopyStable(p.Root, hashes) {
			rep.add("workspace", "integrity", "FAIL", "source copy differs from original")
		} else {
			stable()
		}
	}
	categories := []string{"security", "dependencies", "quality", "migrations", "business"}
	for _, cat := range categories {
		if reason, ok := m.NotApplicable[cat]; ok {
			if (cat == "dependencies" && knownDeps) || (cat == "migrations" && knownMigrations) {
				rep.add(cat, cat, "FAIL", "declarations found; required check missing")
			} else {
				rep.add(cat, cat, "NOT_APPLICABLE", safeText(reason))
			}
		}
		for _, c := range m.Checks {
			if c.Category != cat {
				continue
			}
			if !selected[c.ID] {
				rep.add(c.ID, cat, "SKIPPED", "approved quick_paths exclude changed paths; run full delivery gate")
				continue
			}
			if !rep.good() {
				rep.add(c.ID, cat, "BLOCKED", "earlier stage did not pass")
				continue
			}
			if !quickSafeArgv(p.Root, c.Argv) {
				rep.add(c.ID, cat, "BLOCKED", "command references original checkout")
				continue
			}
			rep.Stages = append(rep.Stages, runCheck(ctx, root, artifacts, c))
			if !quickCopyStable(root, hashes) {
				rep.add("workspace", "integrity", "FAIL", "copied source changed during check")
			}
			stable()
		}
	}
	if m.Persistence == nil && m.SQLitePersistence == nil {
		rep.add("persistence", "persistence", "NOT_APPLICABLE", safeText(m.PersistenceNotApplicable))
	} else if !all {
		rep.add("persistence", "persistence", "SKIPPED", "full delivery gate must verify persistence")
	} else if !rep.good() {
		rep.add("persistence", "persistence", "BLOCKED", "earlier stage did not pass")
	} else if !quickPersistenceSafe(p.Root, m) {
		rep.add("persistence", "persistence", "BLOCKED", "contract references original checkout")
	} else {
		var r persistence.Report
		if m.SQLitePersistence != nil {
			r = persistence.VerifySQLite(ctx, root, *m.SQLitePersistence)
		} else {
			r = persistence.Verify(ctx, root, *m.Persistence)
		}
		s := "BLOCKED"
		if r.Status == "pass" {
			s = "PASS"
		} else if r.Status == "failed" {
			s = "FAIL"
		}
		rep.add("persistence", "persistence", s, "disposable persistence contract")
		stable()
	}
	if rep.good() && stable() {
		policy, e := config.ParseArchitecturePolicy(p.Policy)
		if e != nil {
			rep.add("architecture-final", "architecture", "BLOCKED", "policy unavailable")
		} else {
			r, e := architecture.Check(ctx, root, policy)
			if e != nil {
				rep.add("architecture-final", "architecture", "BLOCKED", "final copy analysis incomplete")
			} else {
				d := architecture.Compare(delta.Baseline, r)
				s := "PASS"
				if r.Inventory.ScopeStatus != "complete" {
					s = "BLOCKED"
				}
				if len(d.New) > 0 {
					s = "FAIL"
				}
				rep.Stages = append(rep.Stages, Stage{ID: "architecture-final", Category: "architecture", Status: s, FindingCount: len(d.New), Detail: "fresh architecture analysis of disposable source copy"})
			}
		}
		if !quickCopyStable(root, hashes) {
			rep.add("workspace", "integrity", "FAIL", "copied source changed during validation")
		}
		stable()
	} else {
		rep.add("architecture-final", "architecture", "BLOCKED", "earlier stage did not pass")
	}
	return
}
func quickSafeArgv(root string, argv []string) bool {
	exe, e := exec.LookPath(argv[0])
	if e != nil {
		return true
	}
	exe, e = realAbs(exe)
	if e != nil || !outside(root, exe) {
		return false
	}
	r := strings.ToLower(filepath.ToSlash(root))
	for _, a := range argv {
		a = strings.ToLower(strings.ReplaceAll(a, "\\", "/"))
		if strings.Contains(a, r) || a == ".." || strings.HasPrefix(a, "../") || strings.Contains(a, "/../") || strings.HasSuffix(a, "/..") || strings.Contains(a, "=../") {
			return false
		}
	}
	return true
}

func quickPersistenceSafe(root string, m Manifest) bool {
	var commands [][]string
	if m.Persistence != nil {
		commands = [][]string{m.Persistence.Setup, m.Persistence.Write, m.Persistence.Read}
	}
	if m.SQLitePersistence != nil {
		commands = [][]string{m.SQLitePersistence.Setup, m.SQLitePersistence.Write, m.SQLitePersistence.Read}
	}
	for _, argv := range commands {
		if !quickSafeArgv(root, argv) {
			return false
		}
	}
	return true
}

// Preserve strict descendant-link rejection while tolerating native Windows
// path spellings. A nonidentical resolved path requires physical containment
// plus a component-by-component Lstat walk; identity is not enough alone.
func unlinkedQuickSource(root, path, resolved string) bool {
	if resolved == path {
		return true
	}
	if runtime.GOOS != "windows" || !resolvedInside(root, resolved) {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	current := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, e := os.Lstat(current)
		if e != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	a, e := os.Stat(path)
	if e != nil {
		return false
	}
	b, e := os.Stat(resolved)
	return e == nil && os.SameFile(a, b)
}
