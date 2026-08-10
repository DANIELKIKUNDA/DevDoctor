package watch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Snapshot struct {
	Fingerprint string            `json:"fingerprint"`
	Files       int               `json:"files"`
	Paths       map[string]string `json:"-"`
}
type Event struct {
	Changed  []string  `json:"changed"`
	Snapshot Snapshot  `json:"snapshot"`
	At       time.Time `json:"at"`
}

func Take(root, stateDir string) (Snapshot, error) {
	stateAbs, _ := filepath.Abs(stateDir)
	m := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		abs, _ := filepath.Abs(path)
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if sameOrWithin(abs, stateAbs) || n == ".git" || n == "node_modules" || n == "vendor" || n == "dist" || n == "build" || n == "coverage" || n == ".cache" {
				if path == root {
					return nil
				}
				return filepath.SkipDir
			}
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		sum := sha256.Sum256(b)
		m[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return Snapshot{}, err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte{0})
		h.Write([]byte(m[k]))
		h.Write([]byte{0})
	}
	return Snapshot{Fingerprint: hex.EncodeToString(h.Sum(nil)), Files: len(m), Paths: m}, nil
}
func Diff(a, b Snapshot) []string {
	m := map[string]bool{}
	for p, h := range a.Paths {
		if b.Paths[p] != h {
			m[p] = true
		}
	}
	for p, h := range b.Paths {
		if a.Paths[p] != h {
			m[p] = true
		}
	}
	out := make([]string, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
func Run(ctx context.Context, root, stateDir string, interval, debounce time.Duration, fn func(Event) error) error {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	if debounce <= 0 {
		debounce = 750 * time.Millisecond
	}
	prev, err := Take(root, stateDir)
	if err != nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var pending []string
	var lastChange time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			cur, e := Take(root, stateDir)
			if e != nil {
				return e
			}
			changed := Diff(prev, cur)
			if len(changed) > 0 {
				pending = merge(pending, changed)
				lastChange = time.Now()
				prev = cur
				continue
			}
			if len(pending) > 0 && time.Since(lastChange) >= debounce {
				event := Event{Changed: append([]string(nil), pending...), Snapshot: cur, At: time.Now().UTC()}
				pending = nil
				if e := fn(event); e != nil {
					return e
				}
			}
		}
	}
}
func sameOrWithin(path, root string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && (rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."))
}
func merge(a, b []string) []string {
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, x := range b {
		m[x] = true
	}
	out := make([]string, 0, len(m))
	for x := range m {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}
