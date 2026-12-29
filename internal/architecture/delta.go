package architecture

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// DeltaReport lists every existing, removed and newly introduced violation.
// Only exact dependency/SQL findings can be inherited; structural findings fail closed.
type DeltaReport struct {
	Base         string               `json:"base_commit"`
	Head         string               `json:"head_commit"`
	PolicySHA256 string               `json:"policy_sha256"`
	CurrentTree  string               `json:"current_tree"`
	Baseline     Report               `json:"baseline"`
	Current      Report               `json:"current"`
	Existing     []Finding            `json:"existing"`
	New          []Finding            `json:"new"`
	Resolved     []Finding            `json:"resolved"`
	Advisories   []ComparisonAdvisory `json:"advisories,omitempty"`
	Coverage     *CoverageDiagnostics `json:"coverage_diagnostics,omitempty"`
}

// ComparisonAdvisory is informational only. It cannot replace a scan.
type ComparisonAdvisory struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

var fullHash = regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")
var sha256Hash = regexp.MustCompile("^[0-9a-f]{64}$")

type identity struct{ code, file, from, to, spec, message, fingerprint string }

func findingIdentity(f Finding) (identity, bool) {
	switch f.Code {
	case "ARCH_REACHABLE_FORBIDDEN", "ARCH_FILE_CYCLE", "ARCH_DEPENDENCY_FORBIDDEN", "ARCH_IMPORT_FORBIDDEN", "ARCH_CONTEXT_EDGE_FORBIDDEN", "ARCH_CONTEXT_PRIVATE_IMPORT":
		if f.Import == "" {
			return identity{}, false
		}
	case "ARCH_TS_UNVERIFIED", "ARCH_TS_CQRS_WRITE", "ARCH_TS_CLOCK", "ARCH_TS_RANDOM", "ARCH_TS_ENV", "ARCH_SQL_FORBIDDEN", "ARCH_CQRS_WRITE_FORBIDDEN", "ARCH_CQRS_ORM_WRITE_FORBIDDEN", "ARCH_HTTP_FORBIDDEN", "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE":
		if !sha256Hash.MatchString(f.Fingerprint) {
			return identity{}, false
		}
	default:
		return identity{}, false
	}
	return identity{f.Code, f.File, f.From, f.To, f.Import, f.Message, f.Fingerprint}, true
}

func Compare(base, current Report) DeltaReport {
	d := DeltaReport{Baseline: base, Current: current, Existing: []Finding{}, New: []Finding{}, Resolved: []Finding{}}
	old := map[identity][]Finding{}
	for _, f := range base.Findings {
		if f.Severity != "error" {
			continue
		}
		if key, ok := findingIdentity(f); ok {
			old[key] = append(old[key], f)
		}
	}
	for _, f := range current.Findings {
		if f.Severity != "error" {
			continue
		}
		if key, ok := findingIdentity(f); ok && len(old[key]) > 0 {
			d.Existing = append(d.Existing, f)
			old[key] = old[key][1:]
		} else {
			d.New = append(d.New, f)
		}
	}
	for _, fs := range old {
		d.Resolved = append(d.Resolved, fs...)
	}
	sort.Slice(d.Resolved, func(i, j int) bool {
		a, b := d.Resolved[i], d.Resolved[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Import+a.Fingerprint < b.Import+b.Fingerprint
	})
	return d
}

// PinnedDelta uses an immutable Git commit and independently pinned policy bytes.
// No in-repository baseline counters or exemptions can be regenerated to hide debt.
func PinnedDelta(ctx context.Context, root, base string, policyData []byte, expected string) (DeltaReport, error) {
	var d DeltaReport
	if !fullHash.MatchString(base) {
		return d, deltaStage("input", "ARCH_BASE_INVALID", "Provide a full lowercase Git commit hash.", nil)
	}
	sum := sha256.Sum256(policyData)
	digest := hex.EncodeToString(sum[:])
	if !sha256Hash.MatchString(expected) || expected != digest {
		return d, deltaStage("input", "ARCH_POLICY_DIGEST_MISMATCH", "The policy SHA-256 does not match the approved digest.", nil)
	}
	policy, err := config.ParseArchitecturePolicy(policyData)
	if err != nil {
		return d, deltaStage("policy", "ARCH_POLICY_INVALID", "The approved architecture policy is invalid.", err)
	}
	if !policy.RequireCoverage {
		return d, deltaStage("policy", "ARCH_POLICY_COVERAGE_REQUIRED", "Delta requires require_coverage: true.", nil)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return d, deltaStage("project", "ARCH_PROJECT_PATH", "Project path is invalid.", err)
	}
	root, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return d, deltaStage("project", "ARCH_PROJECT_UNAVAILABLE", "Project path is unavailable.", err)
	}
	// Reject a candidate-controlled provider before scanning the temporary
	// baseline tree, whose path alone cannot reveal candidate ownership.
	if policy.TypeScriptAST {
		if _, err := trustedTypeScriptProvider(root); err != nil {
			return d, deltaStage("provider", "ARCH_TYPESCRIPT_PROVIDER", "Configure a trusted TypeScript provider outside the project.", err)
		}
	}
	finishReference := stopTiming(ctx, "git_reference")
	head, err := validateReference(ctx, root, base)
	finishReference()
	if err != nil {
		return d, err
	}
	// AST reuse is scoped to this single comparison. The approved baseline
	// is verified first; current bytes are always read and independently
	// resolved against the current tree.
	ctx = newScanReuse(ctx)
	finishPreparation := stopTiming(ctx, "baseline_preparation")
	entries, err := readTreeEntries(ctx, root, base)
	if err != nil {
		finishPreparation()
		return d, deltaStage("baseline_integrity", "ARCH_BASE_INTEGRITY_FAILED", "The approved Git baseline could not be materialized and verified against its source objects.", err)
	}
	var tmp string
	var verified map[string][]byte
	baseline := scanTree{root: root}
	defer func() {
		finishCleanup := stopTiming(ctx, "cleanup")
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
		finishCleanup()
	}()
	prepareDisk := func() error {
		var e error
		tmp, e = os.MkdirTemp("", "devdoctor-architecture-base-")
		if e != nil {
			return deltaStage("baseline_archive", "ARCH_TEMP_UNAVAILABLE", "Cannot create temporary baseline directory.", e)
		}
		verified, e = materializeVerifiedEntries(ctx, root, base, tmp, entries)
		if e != nil {
			return deltaStage("baseline_integrity", "ARCH_BASE_INTEGRITY_FAILED", "The approved Git baseline could not be materialized and verified against its source objects.", e)
		}
		baseline = scanTree{root: tmp}
		return nil
	}
	if ctx.Value(fullArchitectureScanKey{}) == nil && virtualEligible(entries) {
		projected, e := loadVirtualBaseline(ctx, root, entries)
		if e != nil {
			finishPreparation()
			return d, deltaStage("baseline_integrity", "ARCH_BASE_INTEGRITY_FAILED", "The approved Git baseline could not be materialized and verified against its source objects.", e)
		}
		baseline.projected = projected
		verified = projected.digests
		countTiming(ctx, "baseline_virtual_projection")
	} else if e := prepareDisk(); e != nil {
		finishPreparation()
		return d, e
	}
	finishPreparation()
	// The baseline is scanned with the exact same policy as the checkout.
	prior, err := checkTree(timingScope(ctx, "baseline"), baseline, policy)
	if baseline.projected != nil && baseline.projected.needsDisk {
		// An ambiguous lookup requires the filesystem's actual matching
		// semantics. Discard the virtual report and use the original path.
		countTiming(ctx, "baseline_virtual_fallback")
		finishFallback := stopTiming(ctx, "baseline_preparation")
		e := prepareDisk()
		finishFallback()
		if e != nil {
			return d, e
		}
		prior, err = checkTree(timingScope(ctx, "baseline"), baseline, policy)
	}
	if err != nil {
		d.Coverage = aggregateCoverage(policy, prior, Report{}, false, false)
		failure := deltaStage("baseline_analysis", "ARCH_BASE_ANALYSIS_FAILED", "Baseline source analysis could not complete; check the language providers and configured roots.", fmt.Errorf("base analysis: %w", err))
		return d, attachCoverageDiagnostic(failure, d.Coverage)
	}
	// Unverifiable baseline coverage or structural errors must not be
	// accepted as debt. Preserve the first legacy error as the primary
	// diagnostic. Only the explicit strict coverage scope benefits from a
	// second scan here, so old policies retain their short-circuit behavior.
	var baselineFailure error
	for _, f := range prior.Findings {
		if f.Severity == "error" {
			if _, ok := findingIdentity(f); !ok {
				baselineFailure = deltaStage("baseline_analysis", "ARCH_BASE_STRUCTURE", "The baseline contains non-inheritable structural findings.", baselineFinding(f))
				break
			}
		}
	}
	if baselineFailure != nil {
		d.Coverage = aggregateCoverage(policy, prior, Report{}, true, false)
		if d.Coverage == nil {
			return d, baselineFailure
		}
	}
	finishWorktree := stopTiming(ctx, "worktree_validation")
	err = verifyWorktree(root)
	finishWorktree()
	if err != nil {
		if baselineFailure != nil {
			return d, attachCoverageDiagnostic(baselineFailure, d.Coverage)
		}
		return d, deltaStage("worktree", "ARCH_WORKTREE_FAILED", "The current worktree contains an unsupported or unreadable entry.", err)
	}
	now, err := Check(timingScope(ctx, "current"), root, policy)
	if err != nil {
		d.Coverage = aggregateCoverage(policy, prior, now, true, false)
		if baselineFailure != nil {
			return d, attachCoverageDiagnostic(baselineFailure, d.Coverage)
		}
		failure := deltaStage("current_analysis", "ARCH_CURRENT_ANALYSIS_FAILED", "Current source analysis failed; check the language providers and configured roots.", fmt.Errorf("current analysis: %w", err))
		return d, attachCoverageDiagnostic(failure, d.Coverage)
	}
	finishEndGit := stopTiming(ctx, "git_end_head")
	endHead, err := gitOutput(ctx, root, "rev-parse", "HEAD")
	finishEndGit()
	if err != nil || strings.TrimSpace(endHead) != head {
		// Do not mix paths from a changing worktree into the aggregate.
		if baselineFailure != nil {
			return d, attachCoverageDiagnostic(baselineFailure, d.Coverage)
		}
		return d, deltaStage("git", "ARCH_HEAD_CHANGED", "HEAD changed during scan or became unavailable.", nil)
	}
	if baselineFailure != nil {
		d.Coverage = aggregateCoverage(policy, prior, now, true, true)
		return d, attachCoverageDiagnostic(baselineFailure, d.Coverage)
	}
	finishCompare := stopTiming(ctx, "comparison")
	defer finishCompare()
	d = Compare(prior, now)
	d.Coverage = aggregateCoverage(policy, prior, now, true, true)
	d.CurrentTree = "working-tree"
	d.Base, d.Head, d.PolicySHA256 = base, head, digest
	for _, gap := range config.PolicyProtectionGaps(policy, now.Inventory.UnclassifiedPaths) {
		d.Advisories = append(d.Advisories, ComparisonAdvisory{Code: gap.Code, Message: gap.Message})
	}
	// Do not infer a clean worktree from base==HEAD or Git status alone:
	// ignored/assume-unchanged source files can still be analyzed.
	if base == head && len(d.New) == 0 && len(d.Resolved) == 0 &&
		sameInventorySources(ctx, baseline, root, prior.Inventory, now.Inventory, verified) {
		d.Advisories = append(d.Advisories, ComparisonAdvisory{Code: "ARCH_SAME_SOURCE", Message: "The reference and HEAD are the same commit and the recognized source files match; no changed source was verified. Choose a different approved reference to evaluate earlier changes."})
	}
	if advisory := localMainAdvisory(ctx, root, head); advisory != nil {
		d.Advisories = append(d.Advisories, *advisory)
	}
	return d, nil
}

// sameInventorySources compares raw recognized source bytes, including
// ignored and unclassified sources; a partial verification cannot trigger
// the advisory. Technical pruned directories are not compared.
func sameInventorySources(ctx context.Context, base scanTree, current string, a, b SourceInventory, verified map[string][]byte) bool {
	collect := func(i SourceInventory) []string {
		var all []string
		for _, paths := range [][]string{i.CheckedPaths, i.UnclassifiedPaths, i.UnsupportedPaths, i.ExcludedPaths, i.RejectedPaths} {
			all = append(all, paths...)
		}
		sort.Strings(all)
		return all
	}
	x, y := collect(a), collect(b)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	for _, meta := range []string{"go.mod", "go.sum"} {
		x = append(x, meta)
	}
	digest := func(root, rel string) ([]byte, bool) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && (rel == "go.mod" || rel == "go.sum") {
			return nil, true
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, false
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, false
		}
		defer f.Close()
		actual, err := f.Stat()
		if err != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() {
			return nil, false
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		return h.Sum(nil), err == nil
	}
	for _, rel := range x {
		if ctx.Err() != nil {
			return false
		}
		var l []byte
		var ok bool
		if verified != nil {
			l, ok = verified[rel]
			if !ok && (rel == "go.mod" || rel == "go.sum") {
				_, e := base.stat(rel, true)
				ok = os.IsNotExist(e)
			}
		} else {
			l, ok = digest(base.root, rel)
		}
		r, ok2 := digest(current, rel)
		if !ok || !ok2 || !bytes.Equal(l, r) {
			return false
		}
	}
	return true
}

// Only local references are consulted; no fetch, checkout or merge.
func localMainAdvisory(ctx context.Context, root, head string) *ComparisonAdvisory {
	for _, ref := range []string{"refs/remotes/origin/main", "refs/heads/main"} {
		out, err := gitOutput(ctx, root, "rev-parse", "--verify", ref)
		if err != nil {
			continue
		}
		main := strings.TrimSpace(out)
		if !fullHash.MatchString(main) || main == head {
			continue
		}
		// A main that is already contained in HEAD is not a warning.
		err = gitCommand(ctx, root, "merge-base", "--is-ancestor", main, head).Run()
		if err == nil {
			continue
		}
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 1 {
			continue // Unknown ancestry (missing objects, cancelled, etc.).
		}
		if gitCommand(ctx, root, "merge-base", "--is-ancestor", head, main).Run() == nil {
			return &ComparisonAdvisory{Code: "ARCH_LOCAL_MAIN_BEHIND", Message: "HEAD is behind the locally known main reference. No remote fetch or branch change was performed."}
		}
		return &ComparisonAdvisory{Code: "ARCH_LOCAL_MAIN_DIVERGENCE", Message: "The locally known main reference is not contained in HEAD. No remote fetch or branch change was performed."}
	}
	return nil
}

// ValidateReference confirms an explicitly supplied commit is an ancestor
// in this exact Git worktree. It never chooses a baseline or runs project code.
func ValidateReference(ctx context.Context, root, base string) error {
	_, err := validateReference(ctx, root, base)
	return err
}

func validateReference(ctx context.Context, root, base string) (string, error) {
	if !fullHash.MatchString(base) {
		return "", deltaStage("input", "ARCH_BASE_INVALID", "Provide a full lowercase Git commit hash.", nil)
	}
	top, err := gitOutput(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", deltaStage("git", "ARCH_GIT_ROOT_UNAVAILABLE", "Git could not resolve the worktree root.", err)
	}
	top, err = filepath.EvalSymlinks(strings.TrimSpace(top))
	if err != nil {
		return "", deltaStage("git", "ARCH_GIT_ROOT_UNAVAILABLE", "Git worktree root is unavailable.", err)
	}
	rootInfo, rootErr := os.Stat(root)
	topInfo, topErr := os.Stat(top)
	if rootErr != nil || topErr != nil || !os.SameFile(rootInfo, topInfo) {
		return "", deltaStage("git", "ARCH_PROJECT_NOT_GIT_ROOT", "The project must be the Git worktree root.", nil)
	}
	head, err := gitOutput(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return "", deltaStage("git", "ARCH_HEAD_UNAVAILABLE", "Git HEAD is unavailable.", err)
	}
	head = strings.TrimSpace(head)
	kind, err := gitOutput(ctx, root, "cat-file", "-t", base)
	if err != nil || strings.TrimSpace(kind) != "commit" {
		return "", deltaStage("git", "ARCH_BASE_UNAVAILABLE", "The approved base commit is unavailable in this repository.", nil)
	}
	if _, err = gitOutput(ctx, root, "merge-base", "--is-ancestor", base, head); err != nil {
		return "", deltaStage("git", "ARCH_BASE_NOT_ANCESTOR", "The approved base must be an ancestor of HEAD; fetch history if shallow.", nil)
	}
	return head, nil
}

func gitCommand(ctx context.Context, root string, args ...string) *exec.Cmd {
	countTiming(ctx, "git_commands_prepared")
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "protocol.allow=never"}, args...)...)
	cmd.Dir = root
	// Do not let replace refs or repository-selection environment redirect the base.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=")
	return cmd
}

func gitOutput(ctx context.Context, root string, args ...string) (string, error) {
	b, err := gitCommand(ctx, root, args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return string(b), nil
}

// The source-only projection is used for non-Go-module projects. Python
// and TypeScript analyzers read only recognized source bytes, while their
// import resolvers inspect path existence. Non-source files are represented
// as regular empty placeholders, never read by those analyzers. Go module
// analysis uses go list and may consume additional files (including embeds),
// so retains the full archive path. Both paths keep all tree entries under
// size/path limits and reject unsafe/symlink/submodule entries.
func materializeVerifiedBaseline(ctx context.Context, root, base, dst string) (map[string][]byte, error) {
	entries, err := readTreeEntries(ctx, root, base)
	if err != nil {
		return nil, err
	}
	return materializeVerifiedEntries(ctx, root, base, dst, entries)
}

func materializeVerifiedEntries(ctx context.Context, root, base, dst string, entries []baselineTreeEntry) (map[string][]byte, error) {
	var err error
	for _, entry := range entries {
		if entry.name == "go.mod" {
			if err = materializeTree(ctx, root, base, dst); err != nil {
				return nil, err
			}
			return nil, verifyTree(ctx, root, base, dst)
		}
	}
	return materializeProjectedTree(ctx, root, dst, entries)
}

type baselineTreeEntry struct {
	name, oid string
	size      int64
	dir       bool
}

const maxTreeBytes int64 = 512 << 20
const maxTreeManifest = 32 << 20
const maxTreeEntries = 200000

func readTreeEntries(ctx context.Context, root, base string) ([]baselineTreeEntry, error) {
	// Explicit tree entries preserve empty namespace directories too.
	cmd := gitCommand(ctx, root, "ls-tree", "-r", "-t", "-l", "-z", "--full-tree", base)
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(pipe, maxTreeManifest+1))
	if readErr != nil || len(data) > maxTreeManifest {
		_ = pipe.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, diagnostic("ARCH_BASE_ARCHIVE_LIMIT", "The baseline tree manifest exceeds its limit.", "", fmt.Errorf("baseline manifest unreadable or too large"))
	}
	if err = cmd.Wait(); err != nil {
		return nil, err
	}
	entries, err := parseTreeEntries(data)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if len(entry.oid) != len(base) {
			return nil, fmt.Errorf("baseline tree object hash format mismatch")
		}
	}
	return entries, nil
}
func parseTreeEntries(data []byte) ([]baselineTreeEntry, error) {
	var result []baselineTreeEntry
	var total int64
	seen := map[string]bool{}
	dirs := map[string]bool{".": true}
	if len(data) > 0 && data[len(data)-1] != 0 {
		return nil, fmt.Errorf("unterminated baseline tree manifest")
	}
	records := bytes.Split(data, []byte{0})
	for i, raw := range records {
		if len(raw) == 0 {
			if i != len(records)-1 {
				return nil, fmt.Errorf("empty record in baseline tree manifest")
			}
			continue
		}
		if len(result) >= maxTreeEntries {
			return nil, diagnostic("ARCH_BASE_ARCHIVE_LIMIT", "The baseline tree exceeds the supported entry limit.", "", fmt.Errorf("baseline tree entry limit exceeded"))
		}
		meta, name, ok := strings.Cut(string(raw), "	")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 4 || len(name) > 4096 || !safeProjectedTreePath(name) || !fullHash.MatchString(fields[2]) {
			return nil, diagnostic("ARCH_BASE_PATH_UNSAFE", "The baseline tree contains an unsafe or unsupported path.", "", fmt.Errorf("invalid baseline tree entry"))
		}
		key := strings.ToUpper(name)
		if seen[key] {
			return nil, diagnostic("ARCH_BASE_PATH_COLLISION", "The baseline tree contains colliding paths.", name, fmt.Errorf("duplicate or case-colliding baseline path"))
		}
		seen[key] = true
		if !dirs[path.Dir(name)] {
			return nil, fmt.Errorf("missing explicit baseline parent directory")
		}
		entry := baselineTreeEntry{name: name, oid: fields[2]}
		switch fields[0] {
		case "040000":
			if fields[1] != "tree" || fields[3] != "-" {
				return nil, fmt.Errorf("invalid baseline directory metadata")
			}
			entry.dir = true
			dirs[name] = true
		case "160000":
			return nil, diagnostic("ARCH_BASE_SUBMODULE", "Submodules are not supported by architecture delta.", name, fmt.Errorf("submodule in baseline"))
		case "100644", "100755":
			size, e := strconv.ParseInt(fields[3], 10, 64)
			if e != nil || size < 0 || fields[1] != "blob" {
				return nil, fmt.Errorf("invalid baseline blob metadata")
			}
			entry.size = size
			if size > maxTreeBytes-total {
				return nil, diagnostic("ARCH_BASE_ARCHIVE_LIMIT", "The baseline tree exceeds the 512 MiB limit.", "", fmt.Errorf("baseline tree exceeds 512 MiB"))
			}
			total += size
		default:
			return nil, diagnostic("ARCH_BASE_ENTRY_UNSUPPORTED", "The baseline contains an unsupported entry such as a symbolic link.", name, fmt.Errorf("unsupported baseline entry"))
		}
		result = append(result, entry)
	}
	return result, nil
}
func safeProjectedTreePath(name string) bool {
	if !utf8.ValidString(name) || !safeTreePath(name) || strings.ContainsAny(name, "<>\"|?*") {
		return false
	}
	for _, segment := range strings.Split(name, "/") {
		if strings.TrimRight(segment, " .") != segment {
			return false
		}
		for _, r := range segment {
			if r < 32 {
				return false
			}
		}
		stem := strings.ToUpper(strings.TrimRight(strings.SplitN(segment, ".", 2)[0], " "))
		switch stem {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$", "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return false
		}
	}
	return true
}

func materializeProjectedTree(ctx context.Context, root, dst string, entries []baselineTreeEntry) (map[string][]byte, error) {
	var sources []baselineTreeEntry
	var batch strings.Builder
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target := filepath.Join(dst, filepath.FromSlash(entry.name))
		if entry.dir {
			// Exclusive directory creation also catches filesystem-specific
			// aliases that are not recognized by the portable path checks.
			if err := os.Mkdir(target, 0700); err != nil {
				return nil, err
			}
			countTiming(ctx, "baseline_directories_created")
			continue
		}
		if SourceLanguage(entry.name) != "" || filepath.Base(entry.name) == "go.mod" || filepath.Base(entry.name) == "go.sum" {
			sources = append(sources, entry)
			batch.WriteString(entry.oid + "\n")
			continue
		}
		// Preserve exact path existence for imports of non-source data,
		// without reading or copying media, docs, models or archives.
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		countTiming(ctx, "baseline_files_created")
		if err = f.Close(); err != nil {
			return nil, err
		}
	}

	verified := make(map[string][]byte, len(sources))
	if len(sources) == 0 {
		return verified, nil
	}
	cmd := gitCommand(ctx, root, "cat-file", "--batch")
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
	cmd.Stdin = strings.NewReader(batch.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	reader := bufio.NewReader(pipe)
	for _, entry := range sources {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		f, e := os.OpenFile(filepath.Join(dst, filepath.FromSlash(entry.name)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		countTiming(ctx, "baseline_files_created")
		countTiming(ctx, "baseline_source_files_created")
		digest, e := readVerifiedBlob(reader, f, entry)
		closeErr := f.Close()
		if e != nil {
			return nil, diagnostic("ARCH_BASE_SOURCE_REWRITTEN", "A source blob in the baseline could not be verified against its Git object ID.", entry.name, e)
		}
		if closeErr != nil {
			return nil, closeErr
		}
		verified[entry.name] = digest
	}
	if _, err = reader.ReadByte(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data following baseline source objects")
	}
	err = cmd.Wait()
	success = true
	if err != nil {
		return nil, err
	}
	return verified, nil
}

func readVerifiedBlob(reader *bufio.Reader, file io.Writer, entry baselineTreeEntry) ([]byte, error) {
	header, err := reader.ReadSlice('\n')
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(header))
	if len(fields) != 3 || fields[0] != entry.oid || fields[1] != "blob" {
		return nil, fmt.Errorf("unexpected baseline object header")
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || size < 0 || size != entry.size {
		return nil, fmt.Errorf("unexpected baseline object size")
	}
	var objectHash hash.Hash
	if len(entry.oid) == 40 {
		objectHash = sha1.New()
	} else if len(entry.oid) == 64 {
		objectHash = sha256.New()
	} else {
		return nil, fmt.Errorf("unknown baseline object digest")
	}
	fmt.Fprintf(objectHash, "blob %d\x00", size)
	rawHash := sha256.New()
	if _, err = io.CopyN(io.MultiWriter(file, objectHash, rawHash), reader, size); err != nil {
		return nil, err
	}
	if end, e := reader.ReadByte(); e != nil || end != '\n' {
		return nil, fmt.Errorf("invalid baseline object delimiter")
	}
	if hex.EncodeToString(objectHash.Sum(nil)) != entry.oid {
		return nil, fmt.Errorf("baseline source object hash mismatch")
	}
	return rawHash.Sum(nil), nil
}

// Stream a Git archive without checkout, hooks, or executing baseline source.
// Only regular files/directories are materialized; symlinks and submodules
// are rejected rather than silently producing an incomplete trusted scan.
func materializeTree(ctx context.Context, root, base, dst string) error {
	cmd := gitCommand(ctx, root, "archive", "--format=tar", base)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	success := false
	defer func() {
		if !success {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	tr := tar.NewReader(pipe)
	var total int64
	const max = 512 << 20
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := strings.TrimSuffix(h.Name, "/")
		if !safeTreePath(name) {
			return diagnostic("ARCH_BASE_PATH_UNSAFE", "The baseline archive contains an unsafe or unsupported path.", "", fmt.Errorf("unsafe base tree path"))
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.MkdirAll(target, 0700); e != nil {
				return e
			}
		case tar.TypeReg, tar.TypeRegA:
			total += h.Size
			if h.Size < 0 || total > max {
				return diagnostic("ARCH_BASE_ARCHIVE_LIMIT", "The baseline archive exceeds the 512 MiB limit.", "", fmt.Errorf("base archive exceeds 512 MiB"))
			}
			if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
				return e
			}
			f, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			countTiming(ctx, "baseline_files_created")
			_, copyErr := io.CopyN(f, tr, h.Size)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return diagnostic("ARCH_BASE_ENTRY_UNSUPPORTED", "The baseline contains an unsupported entry such as a symbolic link.", name, fmt.Errorf("unsupported base tree entry %s", name))
		}
	}
	// Drain tar padding and ensure Git did not fail.
	if _, err = io.Copy(io.Discard, pipe); err != nil {
		return err
	}
	err = cmd.Wait()
	success = true
	return err
}

// Verify that archive attributes did not omit or rewrite any source file,
// including source that is needed for resolving an import target.
func verifyTree(ctx context.Context, root, base, dst string) error {
	manifest, err := gitOutput(ctx, root, "ls-tree", "-r", "-z", "--full-tree", base)
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(manifest, "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || !safeTreePath(name) {
			return fmt.Errorf("invalid Git tree entry")
		}
		if fields[0] == "160000" {
			return diagnostic("ARCH_BASE_SUBMODULE", "Submodules are not supported by architecture delta.", name, fmt.Errorf("submodules are not supported by architecture delta: %s", name))
		}
		// Every source and Go module file may affect static resolution.
		if SourceLanguage(name) == "" && filepath.Base(name) != "go.mod" && filepath.Base(name) != "go.sum" {
			continue
		}
		if fields[0] != "100644" && fields[0] != "100755" {
			return fmt.Errorf("non-regular Git source: %s", name)
		}
		f, e := os.Open(filepath.Join(dst, filepath.FromSlash(name)))
		if e != nil {
			return diagnostic("ARCH_BASE_SOURCE_OMITTED", "A Git source file is absent from the baseline archive; check export attributes.", name, fmt.Errorf("base archive omitted %s", name))
		}
		info, e := f.Stat()
		if e != nil {
			f.Close()
			return e
		}
		var h hash.Hash
		if len(fields[2]) == 40 {
			h = sha1.New()
		} else if len(fields[2]) == 64 {
			h = sha256.New()
		} else {
			f.Close()
			return fmt.Errorf("unknown Git object digest")
		}
		fmt.Fprintf(h, "blob %d\x00", info.Size())
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil {
			return e
		}
		if hex.EncodeToString(h.Sum(nil)) != fields[2] {
			return diagnostic("ARCH_BASE_SOURCE_REWRITTEN", "A source file in the baseline archive differs from its Git blob.", name, fmt.Errorf("base archive rewrote %s", name))
		}
	}
	return nil
}

func safeTreePath(name string) bool {
	if name == "" || name == "." || path.Clean(name) != name || path.IsAbs(name) || strings.ContainsAny(name, "\\:\x00") {
		return false
	}
	for _, s := range strings.Split(name, "/") {
		if s == ".." || strings.EqualFold(s, ".git") {
			return false
		}
	}
	return true
}

func verifyWorktree(root string) error {
	return filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		switch d.Name() {
		case ".git", "node_modules", ".devdoctor-state", "__pycache__", ".venv":
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			rel, _ := filepath.Rel(root, p)
			return fmt.Errorf("symlink in current architecture worktree: %s", filepath.ToSlash(rel))
		}
		return nil
	})
}
