package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func gitRead(ctx context.Context, root string, args ...string) ([]byte, error) {
	sub, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	provider, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("Git executable unavailable")
	}
	provider, err = realAbs(provider)
	if err != nil {
		return nil, fmt.Errorf("Git executable unavailable")
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("project unavailable")
	}
	for parent := filepath.Dir(provider); ; parent = filepath.Dir(parent) {
		info, e := os.Stat(parent)
		if e != nil || os.SameFile(info, rootInfo) {
			return nil, fmt.Errorf("trusted Git must be outside the project")
		}
		if filepath.Dir(parent) == parent {
			break
		}
	}
	cmd := exec.CommandContext(sub, provider, append([]string{"--no-pager", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "protocol.allow=never"}, args...)...)
	cmd.Dir = root
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="}
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(strings.ToUpper(k), "GIT_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s failed", args[0])
	}
	return b, nil
}

type snapshot struct {
	digest string
	paths  []string
}

func fingerprintWorktree(ctx context.Context, root string) (snapshot, error) {
	var result snapshot
	// Normalize the root once before testing containment. On macOS a normal
	// temporary directory under /var resolves beneath /private/var. An alias
	// for the root is allowed, but a child escaping that resolved root is not.
	root, err := realAbs(root)
	if err != nil {
		return result, fmt.Errorf("cannot resolve project root")
	}
	head, err := gitRead(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return result, err
	}
	index, err := gitRead(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return result, err
	}
	names, err := gitRead(ctx, root, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return result, err
	}
	unique := map[string]bool{}
	for _, p := range strings.Split(string(names), "\x00") {
		if p != "" {
			unique[p] = true
		}
	}
	for p := range unique {
		result.paths = append(result.paths, p)
	}
	sort.Strings(result.paths)
	h := sha256.New()
	h.Write(head)
	h.Write(index)
	var total int64
	// Resolve each parent directory once per independently captured snapshot.
	// Resolving every file walks the same ancestors repeatedly (expensive on Windows).
	parents := map[string]string{}
	for _, p := range result.paths {
		if filepath.IsAbs(p) || strings.HasPrefix(p, "../") || strings.Contains(p, "\\") || p == ".." {
			return result, fmt.Errorf("unsafe Git path")
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
		path := filepath.Join(root, filepath.FromSlash(p))
		fmt.Fprintf(h, "%s\x00", p)
		info, e := os.Lstat(path)
		if os.IsNotExist(e) {
			fmt.Fprint(h, "missing\x00")
			continue
		}
		if e != nil || !info.Mode().IsRegular() {
			return result, fmt.Errorf("nonregular worktree source")
		}
		parent := filepath.Dir(path)
		resolvedParent, cached := parents[parent]
		if !cached {
			resolvedParent, e = filepath.EvalSymlinks(parent)
			if e != nil || !resolvedInside(root, filepath.Join(resolvedParent, filepath.Base(path))) {
				return result, fmt.Errorf("unsafe worktree source")
			}
			parents[parent] = resolvedParent
		}
		resolved := filepath.Join(resolvedParent, filepath.Base(path))
		total += info.Size()
		if total > 512<<20 {
			return result, fmt.Errorf("worktree snapshot exceeds 512 MiB")
		}
		f, e := os.Open(resolved)
		if e != nil {
			return result, e
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() || opened.Size() != info.Size() {
			f.Close()
			return result, fmt.Errorf("unstable worktree file")
		}
		fmt.Fprintf(h, "%d:%d\x00", info.Size(), info.Mode().Perm())
		n, e := io.Copy(h, io.LimitReader(f, info.Size()+1))
		ce := f.Close()
		if e != nil || ce != nil || n != info.Size() {
			return result, fmt.Errorf("unstable worktree file")
		}
	}
	result.digest = hex.EncodeToString(h.Sum(nil))
	return result, nil
}

// resolvedInside uses a component-aware lexical fast path and, when native
// path spellings differ (e.g. Windows DOS aliases or volume casing), compares
// the physical identities of ancestor directories. Name-prefix matching
// cannot grant access to a sibling or a symlink target outside the root.
func resolvedInside(root, resolved string) bool {
	if !outside(root, resolved) {
		return true
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false
	}
	for p := filepath.Dir(resolved); ; p = filepath.Dir(p) {
		info, e := os.Stat(p)
		if e != nil {
			return false
		}
		if os.SameFile(rootInfo, info) {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}
