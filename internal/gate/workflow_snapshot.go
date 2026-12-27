package gate

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// WorktreeFingerprint fingerprints the Git index, HEAD and all tracked or
// nonignored regular workspace files. No content or credentials leave it.
func WorktreeFingerprint(ctx context.Context, root string) (string, error) {
	s, e := fingerprintWorktree(ctx, root)
	return s.digest, e
}

// ChangedPaths inventories both working-tree and staged changes, including
// deletions, both sides of renames, and untracked nonignored files. Do not
// interpret Git's display-quoted paths or invoke external diff drivers.
func ChangedPaths(ctx context.Context, root, base string) ([]string, error) {
	if err := RejectGitFilters(ctx, root); err != nil {
		return nil, err
	}
	if !commitRE.MatchString(base) {
		return nil, fmt.Errorf("full approved Git commit required")
	}
	calls := [][]string{
		{"diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", "--no-renames", base, "--"},
		{"diff", "--cached", "--no-ext-diff", "--no-textconv", "--name-only", "-z", "--no-renames", base, "--"},
		{"diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", "--no-renames", "--"},
		{"ls-files", "--others", "--exclude-standard", "-z"},
	}
	paths := map[string]bool{}
	for _, args := range calls {
		b, e := gitRead(ctx, root, args...)
		if e != nil {
			return nil, e
		}
		for _, p := range strings.Split(string(b), "\x00") {
			if p == "" {
				continue
			}
			if filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.Contains(p, "\\") || p == ".." || strings.HasPrefix(p, "../") {
				return nil, fmt.Errorf("unsupported Git path")
			}
			paths[p] = true
		}
	}
	out := make([]string, 0, len(paths))
	for p := range paths {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// RejectGitFilters prevents worktree diffs from invoking local arbitrary
// clean/process commands, even through an included Git configuration file.
func RejectGitFilters(ctx context.Context, root string) error {
	b, e := gitRead(ctx, root, "config", "--includes", "--name-only", "--null", "--list")
	if e != nil {
		return e
	}
	for _, n := range strings.Split(string(b), "\x00") {
		n = strings.ToLower(n)
		if strings.HasPrefix(n, "filter.") && (strings.HasSuffix(n, ".clean") || strings.HasSuffix(n, ".process")) {
			return fmt.Errorf("repository Git clean/process filter requires independent review")
		}
	}
	return nil
}
