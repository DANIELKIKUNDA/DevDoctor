package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func GitFingerprint(ctx context.Context, root string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	head, err := gitOut(cctx, root, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	status, err := gitOut(cctx, root, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	diff, err := gitOut(cctx, root, "diff", "HEAD", "--")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintln(h, head)
	fmt.Fprintln(h, status)
	fmt.Fprintln(h, diff)
	for _, line := range strings.Split(status, "\n") {
		if strings.HasPrefix(line, "?? ") {
			rel := strings.TrimSpace(strings.TrimPrefix(line, "?? "))
			p := filepath.Join(root, filepath.FromSlash(rel))
			if b, e := os.ReadFile(p); e == nil {
				fmt.Fprintln(h, rel)
				h.Write(b)
			}
		}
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
func gitOut(ctx context.Context, root string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	b, e := cmd.CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(b)))
	}
	return strings.TrimSpace(string(b)), nil
}
