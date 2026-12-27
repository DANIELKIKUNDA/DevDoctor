package behavioraudit

import (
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
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxSnapshotBytes int64 = 512 << 20
const maxGitManifest = 32 << 20
const maxSnapshotFiles = 50000

type treeEntry struct {
	path, mode, oid string
	size            int64
}
type snapshot struct {
	digest         string
	files, deleted int
}

func safeRelative(name string) bool {
	if name == "" || name == "." || !utf8.ValidString(name) || len(name) > 4096 || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:<>\"|?*~") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return false
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.EqualFold(segment, ".git") || strings.TrimRight(segment, " .") != segment {
			return false
		}
		for _, r := range segment {
			if r < 32 {
				return false
			}
		}
		stem := strings.ToUpper(strings.TrimRight(strings.SplitN(segment, ".", 2)[0], " "))
		switch stem {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9", "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³":
			return false
		}
	}
	return true
}
func safeEntries(entries []treeEntry) error {
	if len(entries) > maxSnapshotFiles {
		return fmt.Errorf("tracked snapshot file limit exceeded")
	}
	folded := map[string]string{}
	files := map[string]bool{}
	for _, entry := range entries {
		if !safeRelative(entry.path) || files[entry.path] {
			return fmt.Errorf("unsafe or duplicate tracked path")
		}
		files[entry.path] = true
		p := entry.path
		for p != "." {
			key := strings.ToUpper(p)
			if prior, ok := folded[key]; ok && prior != p {
				return fmt.Errorf("case-colliding tracked paths")
			}
			folded[key] = p
			p = path.Dir(p)
		}
	}
	for _, entry := range entries {
		for p := path.Dir(entry.path); p != "."; p = path.Dir(p) {
			if files[p] {
				return fmt.Errorf("tracked file/directory collision")
			}
		}
	}
	return nil
}
func gitCmd(ctx context.Context, root string, args ...string) (*exec.Cmd, error) {
	exe, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("trusted Git executable required")
	}
	exe, err = resolve(exe)
	if err != nil || !outside(root, exe) {
		return nil, fmt.Errorf("Git executable must be outside checkout")
	}
	argv := append([]string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.untrackedCache=false", "--no-pager"}, args...)
	cmd := exec.CommandContext(ctx, exe, argv...)
	cmd.Dir = root
	cmd.Env = systemEnv(exe)
	cmd.Env = append(cmd.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}
func gitRead(ctx context.Context, root string, args ...string) ([]byte, error) {
	sub, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd, err := gitCmd(sub, root, args...)
	if err != nil {
		return nil, err
	}
	out := &limitedOutput{limit: maxGitManifest}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	if err = cmd.Run(); err != nil || out.overflow {
		return nil, fmt.Errorf("Git read failed or exceeded limit")
	}
	return out.buf.Bytes(), nil
}
func validateRepository(ctx context.Context, root, base string) (string, []byte, error) {
	top, err := gitRead(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, err
	}
	realTop, err := resolve(strings.TrimSpace(string(top)))
	if err != nil {
		return "", nil, fmt.Errorf("Git root unavailable")
	}
	a, e1 := os.Stat(root)
	b, e2 := os.Stat(realTop)
	if e1 != nil || e2 != nil || !os.SameFile(a, b) {
		return "", nil, fmt.Errorf("project must be Git worktree root")
	}
	headRaw, err := gitRead(ctx, root, "rev-parse", "HEAD")
	head := strings.TrimSpace(string(headRaw))
	if err != nil || !commitRE.MatchString(head) {
		return "", nil, fmt.Errorf("Git HEAD unavailable")
	}
	kind, err := gitRead(ctx, root, "cat-file", "-t", base)
	if err != nil || strings.TrimSpace(string(kind)) != "commit" {
		return "", nil, fmt.Errorf("approved Git base is not a local commit")
	}
	if _, err = gitRead(ctx, root, "merge-base", "--is-ancestor", base, head); err != nil {
		return "", nil, fmt.Errorf("approved Git base must be a local ancestor of HEAD")
	}
	index, err := gitRead(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return "", nil, err
	}
	if _, err = parseIndex(index); err != nil {
		return "", nil, err
	}
	return head, index, nil
}
func nonignoredUntracked(ctx context.Context, root string) (int, error) {
	data, err := gitRead(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return 0, err
	}
	paths, err := records(data)
	if err != nil {
		return 0, fmt.Errorf("untracked path inventory unavailable")
	}
	return len(paths), nil
}
func verifyReferenceUnchanged(ctx context.Context, root, head string, index []byte) error {
	actual, err := gitRead(ctx, root, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(string(actual)) != head {
		return fmt.Errorf("candidate HEAD changed")
	}
	actual, err = gitRead(ctx, root, "ls-files", "--stage", "-z")
	if err != nil || !bytes.Equal(actual, index) {
		return fmt.Errorf("candidate index changed")
	}
	count, err := nonignoredUntracked(ctx, root)
	if err != nil || count != 0 {
		return fmt.Errorf("nonignored untracked files present or inventory unavailable")
	}
	return nil
}
func records(data []byte) ([][]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if data[len(data)-1] != 0 {
		return nil, fmt.Errorf("unterminated Git manifest")
	}
	parts := bytes.Split(data[:len(data)-1], []byte{0})
	if len(parts) > maxSnapshotFiles {
		return nil, fmt.Errorf("tracked snapshot file limit exceeded")
	}
	return parts, nil
}
func parseIndex(data []byte) ([]treeEntry, error) {
	parts, err := records(data)
	if err != nil {
		return nil, err
	}
	out := make([]treeEntry, 0, len(parts))
	for _, raw := range parts {
		meta, p, ok := strings.Cut(string(raw), "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 || f[2] != "0" || !commitRE.MatchString(f[1]) || (f[0] != "100644" && f[0] != "100755") {
			return nil, fmt.Errorf("unmerged, symlinked, submodule or unsupported tracked index entry")
		}
		out = append(out, treeEntry{path: p, mode: f[0], oid: f[1]})
	}
	if err = safeEntries(out); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, nil
}
func parseBase(data []byte, hashLen int) ([]treeEntry, error) {
	parts, err := records(data)
	if err != nil {
		return nil, err
	}
	out := make([]treeEntry, 0, len(parts))
	var total int64
	for _, raw := range parts {
		meta, p, ok := strings.Cut(string(raw), "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 4 || f[1] != "blob" || len(f[2]) != hashLen || !commitRE.MatchString(f[2]) || (f[0] != "100644" && f[0] != "100755") {
			return nil, fmt.Errorf("symlinked, submodule or unsupported baseline entry")
		}
		size, e := strconv.ParseInt(f[3], 10, 64)
		if e != nil || size < 0 || size > maxSnapshotBytes-total {
			return nil, fmt.Errorf("baseline snapshot size limit exceeded")
		}
		total += size
		out = append(out, treeEntry{path: p, mode: f[0], oid: f[2], size: size})
	}
	if err = safeEntries(out); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, nil
}
func snapshotWriter(dst string, e treeEntry) (io.WriteCloser, error) {
	if dst == "" {
		return discardCloser{}, nil
	}
	file := filepath.Join(dst, filepath.FromSlash(e.path))
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return nil, fmt.Errorf("cannot create snapshot parent")
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("cannot create snapshot file")
	}
	return &snapshotFile{f: f, mode: e.mode}, nil
}

type discardCloser struct{}

func (discardCloser) Write(p []byte) (int, error) { return len(p), nil }
func (discardCloser) Close() error                { return nil }

type snapshotFile struct {
	f    *os.File
	mode string
}

func (s *snapshotFile) Write(p []byte) (int, error) { return s.f.Write(p) }
func (s *snapshotFile) Close() error {
	if err := s.f.Close(); err != nil {
		return err
	}
	mode := os.FileMode(0444)
	if s.mode == "100755" {
		mode = 0555
	}
	return os.Chmod(s.f.Name(), mode)
}
func hashHeader(h hash.Hash, e treeEntry) {
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00", e.path, e.mode, e.size)
}
func snapshotBase(ctx context.Context, root, base, dst string) (snapshot, error) {
	var result snapshot
	raw, err := gitRead(ctx, root, "ls-tree", "-r", "-l", "-z", "--full-tree", base)
	if err != nil {
		return result, err
	}
	entries, err := parseBase(raw, len(base))
	if err != nil {
		return result, err
	}
	h := sha256.New()
	if len(entries) == 0 {
		result.digest = hex.EncodeToString(h.Sum(nil))
		return result, nil
	}
	sub, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd, err := gitCmd(sub, root, "cat-file", "--batch")
	if err != nil {
		return result, err
	}
	var ids strings.Builder
	for _, entry := range entries {
		ids.WriteString(entry.oid + "\n")
	}
	cmd.Stdin = strings.NewReader(ids.String())
	cmd.Stderr = io.Discard
	out, err := cmd.StdoutPipe()
	if err != nil {
		return result, fmt.Errorf("cannot inspect Git blobs")
	}
	if err = cmd.Start(); err != nil {
		return result, fmt.Errorf("cannot inspect Git blobs")
	}
	finished := false
	defer func() {
		if !finished {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	reader := bufio.NewReader(out)
	for _, entry := range entries {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		header, e := reader.ReadSlice('\n')
		fields := strings.Fields(string(header))
		if e != nil || len(fields) != 3 || fields[0] != entry.oid || fields[1] != "blob" || fields[2] != strconv.FormatInt(entry.size, 10) {
			return result, fmt.Errorf("invalid Git blob header")
		}
		var objectHash hash.Hash
		if len(entry.oid) == 40 {
			objectHash = sha1.New()
		} else {
			objectHash = sha256.New()
		}
		fmt.Fprintf(objectHash, "blob %d\x00", entry.size)
		hashHeader(h, entry)
		file, e := snapshotWriter(dst, entry)
		if e != nil {
			return result, e
		}
		_, e = io.CopyN(io.MultiWriter(h, objectHash, file), reader, entry.size)
		closeErr := file.Close()
		end, endErr := reader.ReadByte()
		if e != nil || closeErr != nil || endErr != nil || end != '\n' || hex.EncodeToString(objectHash.Sum(nil)) != entry.oid {
			return result, fmt.Errorf("verified Git source blob unavailable or mismatched")
		}
		result.files++
	}
	if _, err = reader.ReadByte(); err != io.EOF {
		return result, fmt.Errorf("unexpected trailing Git blob data")
	}
	err = cmd.Wait()
	finished = true
	if err != nil {
		return result, fmt.Errorf("Git blob verification failed")
	}
	result.digest = hex.EncodeToString(h.Sum(nil))
	return result, nil
}
func candidateInfo(root, rel string) (string, os.FileInfo, error) {
	parts := strings.Split(rel, "/")
	full := root
	for i, part := range parts {
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if err != nil {
			return full, nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", nil, fmt.Errorf("symlinked tracked path")
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return "", nil, fmt.Errorf("non-directory tracked parent")
			}
			// On Windows this also rejects junctions/reparse redirection.
			real, e := filepath.EvalSymlinks(full)
			if e != nil || outside(root, real) {
				return "", nil, fmt.Errorf("unsafe tracked parent")
			}
			if filepath.Clean(real) != filepath.Clean(full) && !strings.EqualFold(filepath.Clean(real), filepath.Clean(full)) {
				return "", nil, fmt.Errorf("linked tracked parent")
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("nonregular tracked file")
		}
		real, e := filepath.EvalSymlinks(full)
		if e != nil || outside(root, real) {
			return "", nil, fmt.Errorf("unsafe tracked source")
		}
		if filepath.Clean(real) != filepath.Clean(full) && !strings.EqualFold(filepath.Clean(real), filepath.Clean(full)) {
			return "", nil, fmt.Errorf("linked tracked source")
		}
		return full, info, nil
	}
	return "", nil, fmt.Errorf("empty tracked path")
}
func snapshotCandidate(ctx context.Context, root string, index []byte, dst string) (snapshot, error) {
	var result snapshot
	entries, err := parseIndex(index)
	if err != nil {
		return result, err
	}
	h := sha256.New()
	var total int64
	for _, entry := range entries {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		file, info, e := candidateInfo(root, entry.path)
		if os.IsNotExist(e) {
			result.deleted++
			continue
		}
		if e != nil {
			return result, fmt.Errorf("tracked candidate path unavailable or unsafe")
		}
		entry.size = info.Size()
		if entry.size < 0 || entry.size > maxSnapshotBytes-total {
			return result, fmt.Errorf("candidate snapshot size limit exceeded")
		}
		total += entry.size
		if runtime.GOOS != "windows" {
			entry.mode = "100644"
			if info.Mode().Perm()&0111 != 0 {
				entry.mode = "100755"
			}
		}
		f, e := os.Open(file)
		if e != nil {
			return result, fmt.Errorf("tracked source unavailable")
		}
		actual, e := f.Stat()
		if e != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() || actual.Size() != info.Size() {
			f.Close()
			return result, fmt.Errorf("tracked source changed during capture")
		}
		w, e := snapshotWriter(dst, entry)
		if e != nil {
			f.Close()
			return result, e
		}
		hashHeader(h, entry)
		n, e := io.Copy(io.MultiWriter(h, w), io.LimitReader(f, entry.size+1))
		final, statErr := f.Stat()
		closeErr := f.Close()
		writeErr := w.Close()
		if e != nil || statErr != nil || closeErr != nil || writeErr != nil || n != entry.size || final.Size() != entry.size || !final.ModTime().Equal(actual.ModTime()) {
			return result, fmt.Errorf("tracked source changed during capture")
		}
		result.files++
	}
	result.digest = hex.EncodeToString(h.Sum(nil))
	return result, nil
}
