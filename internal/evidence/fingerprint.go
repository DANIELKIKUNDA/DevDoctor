package evidence

import (
	"bytes"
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

func GitFingerprint(ctx context.Context, root string, excludedPaths ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	head, err := gitOut(cctx, root, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	pathspec := []string{"--", "."}
	for _, candidate := range excludedPaths {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		abs := candidate
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, candidate)
		}
		rel, relErr := filepath.Rel(root, abs)
		if relErr != nil || rel == "." || rel == "" || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		rel = filepath.ToSlash(rel)
		pathspec = append(pathspec, ":(exclude)"+rel, ":(exclude)"+rel+"/**")
	}
	statusArgs := append([]string{"status", "--porcelain=v1", "-z", "--untracked-files=all"}, pathspec...)
	status, err := gitOutBytes(cctx, root, statusArgs...)
	if err != nil {
		return "", err
	}
	diffArgs := append([]string{"diff", "HEAD"}, pathspec...)
	diff, err := gitOutBytes(cctx, root, diffArgs...)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintln(h, head)
	h.Write(status)
	h.Write([]byte{0})
	h.Write(diff)
	h.Write([]byte{0})
	for _, record := range bytes.Split(status, []byte{0}) {
		if len(record) < 4 || string(record[:3]) != "?? " {
			continue
		}
		rel := string(record[3:])
		p := filepath.Join(root, filepath.FromSlash(rel))
		info, statErr := os.Lstat(p)
		if statErr != nil {
			continue
		}
		fmt.Fprintln(h, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			target, linkErr := os.Readlink(p)
			if linkErr == nil {
				fmt.Fprintln(h, "symlink", target)
			}
			h.Write([]byte{0})
			continue
		}
		if !info.Mode().IsRegular() {
			fmt.Fprintln(h, "mode", info.Mode().String())
			h.Write([]byte{0})
			continue
		}
		f, openErr := os.Open(p)
		if openErr != nil {
			continue
		}
		_, copyErr := io.Copy(h, f)
		closeErr := f.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func ConfigFingerprint(root string, extraPaths ...string) (string, error) {
	paths := []string{filepath.Join(root, ".devdoctor", "devdoctor.yaml")}
	paths = append(paths, extraPaths...)
	uniq := map[string]bool{}
	var normalized []string
	for _, candidate := range paths {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		p := filepath.Clean(candidate)
		if !uniq[p] {
			uniq[p] = true
			normalized = append(normalized, p)
		}
	}
	sort.Strings(normalized)
	h := sha256.New()
	for _, p := range normalized {
		b, e := os.ReadFile(p)
		if e != nil {
			if os.IsNotExist(e) {
				continue
			}
			return "", e
		}
		rel, _ := filepath.Rel(root, p)
		fmt.Fprintln(h, filepath.ToSlash(rel))
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func ProviderFingerprint(provider, commandDigest string) string {
	h := sha256.Sum256([]byte(provider + "\x00" + commandDigest))
	return hex.EncodeToString(h[:])
}
func gitOutBytes(ctx context.Context, root string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	b, e := cmd.CombinedOutput()
	if e != nil {
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(b)))
	}
	return b, nil
}

func gitOut(ctx context.Context, root string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	b, e := cmd.CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(b)))
	}
	return strings.TrimSpace(string(b)), nil
}
