package architecture

import (
	"archive/tar"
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
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// DeltaReport lists every existing, removed and newly introduced violation.
// Only exact dependency/SQL findings can be inherited; structural findings fail closed.
type DeltaReport struct {
	Base         string    `json:"base_commit"`
	Head         string    `json:"head_commit"`
	PolicySHA256 string    `json:"policy_sha256"`
	CurrentTree  string    `json:"current_tree"`
	Baseline     Report    `json:"baseline"`
	Current      Report    `json:"current"`
	Existing     []Finding `json:"existing"`
	New          []Finding `json:"new"`
	Resolved     []Finding `json:"resolved"`
}

var fullHash = regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")
var sha256Hash = regexp.MustCompile("^[0-9a-f]{64}$")

type identity struct{ code, file, from, to, spec, message, fingerprint string }

func findingIdentity(f Finding) (identity, bool) {
	switch f.Code {
	case "ARCH_DEPENDENCY_FORBIDDEN", "ARCH_IMPORT_FORBIDDEN", "ARCH_CONTEXT_EDGE_FORBIDDEN", "ARCH_CONTEXT_PRIVATE_IMPORT":
		if f.Import == "" {
			return identity{}, false
		}
	case "ARCH_SQL_FORBIDDEN", "ARCH_CQRS_WRITE_FORBIDDEN", "ARCH_CQRS_ORM_WRITE_FORBIDDEN", "ARCH_HTTP_FORBIDDEN":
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
	head, err := validateReference(ctx, root, base)
	if err != nil {
		return d, err
	}
	tmp, err := os.MkdirTemp("", "devdoctor-architecture-base-")
	if err != nil {
		return d, deltaStage("baseline_archive", "ARCH_TEMP_UNAVAILABLE", "Cannot create temporary baseline directory.", err)
	}
	defer os.RemoveAll(tmp)
	if err = materializeTree(ctx, root, base, tmp); err != nil {
		return d, deltaStage("baseline_archive", "ARCH_BASE_ARCHIVE_FAILED", "Could not materialize the Git baseline; inspect archive support, disk space and path limits.", err)
	}
	if err = verifyTree(ctx, root, base, tmp); err != nil {
		return d, deltaStage("baseline_integrity", "ARCH_BASE_INTEGRITY_FAILED", "The baseline archive could not be verified against Git source objects.", err)
	}
	// The baseline is scanned with the exact same policy as the checkout.
	prior, err := Check(ctx, tmp, policy)
	if err != nil {
		return d, deltaStage("baseline_analysis", "ARCH_BASE_ANALYSIS_FAILED", "Baseline source analysis could not complete; check the language providers and configured roots.", fmt.Errorf("base analysis: %w", err))
	}
	// Unverifiable baseline coverage or structural errors must not be accepted as debt.
	for _, f := range prior.Findings {
		if f.Severity == "error" {
			if _, ok := findingIdentity(f); !ok {
				return d, deltaStage("baseline_analysis", "ARCH_BASE_STRUCTURE", "The baseline contains non-inheritable structural findings.", baselineFinding(f))
			}
		}
	}
	if err = verifyWorktree(root); err != nil {
		return d, deltaStage("worktree", "ARCH_WORKTREE_FAILED", "The current worktree contains an unsupported or unreadable entry.", err)
	}
	now, err := Check(ctx, root, policy)
	if err != nil {
		return d, deltaStage("current_analysis", "ARCH_CURRENT_ANALYSIS_FAILED", "Current source analysis failed; check the language providers and configured roots.", fmt.Errorf("current analysis: %w", err))
	}
	endHead, err := gitOutput(ctx, root, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(endHead) != head {
		return d, deltaStage("git", "ARCH_HEAD_CHANGED", "HEAD changed during scan or became unavailable.", nil)
	}
	d = Compare(prior, now)
	d.CurrentTree = "working-tree"
	d.Base, d.Head, d.PolicySHA256 = base, head, digest
	return d, nil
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
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	// Do not let replace refs or repository-selection environment redirect the base.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	return cmd
}

func gitOutput(ctx context.Context, root string, args ...string) (string, error) {
	b, err := gitCommand(ctx, root, args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return string(b), nil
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
		if !supportedSourceExtension(strings.ToLower(filepath.Ext(name))) && filepath.Base(name) != "go.mod" {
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
