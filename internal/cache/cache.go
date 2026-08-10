package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
)

const SchemaVersion = 1

type Record struct {
	SchemaVersion int                `json:"schema_version"`
	Key           string             `json:"key"`
	CheckID       string             `json:"check_id"`
	InputDigest   string             `json:"input_digest"`
	Provider      string             `json:"provider_fingerprint"`
	Result        domain.CheckResult `json:"result"`
	CreatedAt     time.Time          `json:"created_at"`
	LastUsedAt    time.Time          `json:"last_used_at"`
}

type Stats struct {
	Entries int       `json:"entries"`
	Bytes   int64     `json:"bytes"`
	Oldest  time.Time `json:"oldest,omitempty"`
	Newest  time.Time `json:"newest,omitempty"`
}
type Store struct{ StateDir string }

func (s Store) Lookup(checkID, key string) (Record, bool, error) {
	if !safeID(checkID) || !safeKey(key) {
		return Record{}, false, errors.New("unsafe cache identifier")
	}
	path := s.path(checkID, key)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	var r Record
	if err := json.Unmarshal(b, &r); err != nil {
		return Record{}, false, err
	}
	if r.SchemaVersion != SchemaVersion || r.Key != key || r.CheckID != checkID {
		return Record{}, false, errors.New("cache record identity mismatch")
	}
	if r.Result.Status != domain.CheckPass {
		return Record{}, false, nil
	}
	r.LastUsedAt = time.Now().UTC()
	if err := s.write(path, r); err != nil {
		return Record{}, false, err
	}
	return r, true, nil
}
func (s Store) Put(checkID, key, input, provider string, result domain.CheckResult) error {
	if result.Status != domain.CheckPass {
		return nil
	}
	if !safeID(checkID) || !safeKey(key) {
		return errors.New("unsafe cache identifier")
	}
	now := time.Now().UTC()
	// Cache records preserve only the semantic successful result. Artifact paths and
	// byte counts belong to the originating run and must never masquerade as artifacts
	// of a future run.
	result.Cached = false
	result.CacheKey = key
	result.StdoutPath, result.StderrPath, result.EventsPath = "", "", ""
	result.StdoutBytes, result.StderrBytes = 0, 0
	result.StartedAt, result.FinishedAt = time.Time{}, time.Time{}
	result.Duration = 0
	r := Record{SchemaVersion: SchemaVersion, Key: key, CheckID: checkID, InputDigest: input, Provider: provider, Result: result, CreatedAt: now, LastUsedAt: now}
	return s.write(s.path(checkID, key), r)
}
func (s Store) Stats() (Stats, error) {
	var st Stats
	root := filepath.Join(s.StateDir, "cache", "checks")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		st.Entries++
		st.Bytes += info.Size()
		mt := info.ModTime().UTC()
		if st.Oldest.IsZero() || mt.Before(st.Oldest) {
			st.Oldest = mt
		}
		if st.Newest.IsZero() || mt.After(st.Newest) {
			st.Newest = mt
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	return st, err
}
func (s Store) Prune(maxAge time.Duration) (int, error) {
	root := filepath.Join(s.StateDir, "cache", "checks")
	cut := time.Now().Add(-maxAge)
	removed := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if maxAge <= 0 || info.ModTime().Before(cut) {
			if e = os.Remove(path); e != nil {
				return e
			}
			removed++
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return removed, nil
	}
	return removed, err
}
func (s Store) path(id, key string) string {
	return filepath.Join(s.StateDir, "cache", "checks", id, key+".json")
}
func (s Store) write(path string, r Record) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return atomicfile.Write(path, b, 0o600)
}

func Key(root, stateDir, checkID string, c config.CheckConfig, provider string) (key, input string, err error) {
	input, err = InputDigest(root, stateDir, c)
	if err != nil {
		return "", "", err
	}
	payload := struct {
		CheckID  string               `json:"check_id"`
		Adapter  string               `json:"adapter"`
		Command  config.CommandConfig `json:"command"`
		Timeout  config.TimeoutConfig `json:"timeout"`
		Provider string               `json:"provider"`
		Input    string               `json:"input"`
	}{checkID, c.Adapter, c.Command, c.Timeout, provider, input}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), input, nil
}

func InputDigest(root, stateDir string, c config.CheckConfig) (string, error) {
	base := root
	if wd := strings.TrimSpace(c.Command.WorkingDir); wd != "" {
		base = filepath.Join(root, filepath.FromSlash(wd))
	}
	rootAbs, _ := filepath.Abs(root)
	stateAbs, _ := filepath.Abs(stateDir)
	var paths []string
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		abs, _ := filepath.Abs(path)
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if sameOrWithin(abs, stateAbs) || name == ".git" || name == "node_modules" || name == "vendor" || name == "dist" || name == "build" || name == "coverage" || name == ".cache" {
				if path == base {
					return nil
				}
				return filepath.SkipDir
			}
			return nil
		}
		if sameOrWithin(abs, stateAbs) {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, e := filepath.Rel(rootAbs, path)
		if e != nil {
			return e
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return "", err
	}
	// Root-level manifests and DevDoctor policy/config affect scoped commands too.
	for _, rel := range []string{"go.mod", "go.sum", "package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", ".devdoctor/devdoctor.yaml", ".devdoctor/architecture.yaml", ".devdoctor/certification.yaml"} {
		p := filepath.Join(rootAbs, filepath.FromSlash(rel))
		if info, e := os.Stat(p); e == nil && info.Mode().IsRegular() {
			paths = append(paths, rel)
		}
	}
	paths = unique(paths)
	h := sha256.New()
	for _, rel := range paths {
		p := filepath.Join(rootAbs, filepath.FromSlash(rel))
		b, e := os.ReadFile(p)
		if e != nil {
			return "", e
		}
		h.Write([]byte(rel))
		h.Write([]byte{0})
		sum := sha256.Sum256(b)
		h.Write(sum[:])
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func sameOrWithin(path, root string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && (rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."))
}
func unique(in []string) []string {
	set := map[string]bool{}
	for _, v := range in {
		set[filepath.ToSlash(v)] = true
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
func safeID(v string) bool {
	if v == "" || strings.Contains(v, "..") || strings.ContainsAny(v, "/\\\x00") {
		return false
	}
	return true
}
func safeKey(v string) bool {
	if len(v) != 64 {
		return false
	}
	for _, r := range v {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

// LookupLatestCompatible returns the newest successful cache record for the
// same check definition/provider fingerprint. It is intentionally separate
// from exact-key lookup: callers may use it only after an independent,
// conservative impact analysis proves that the current Git changes do not
// affect this check. Unknown/generic checks must never reach this path.
func (s Store) LookupLatestCompatible(checkID, provider string) (Record, bool, error) {
	if !safeID(checkID) || strings.TrimSpace(provider) == "" {
		return Record{}, false, errors.New("unsafe cache compatibility lookup")
	}
	root := filepath.Join(s.StateDir, "cache", "checks", checkID)
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	var best Record
	found := false
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		key := strings.TrimSuffix(entry.Name(), ".json")
		if !safeKey(key) {
			continue
		}
		b, readErr := os.ReadFile(filepath.Join(root, entry.Name()))
		if readErr != nil {
			return Record{}, false, readErr
		}
		var rec Record
		if jsonErr := json.Unmarshal(b, &rec); jsonErr != nil {
			return Record{}, false, jsonErr
		}
		if rec.SchemaVersion != SchemaVersion || rec.Key != key || rec.CheckID != checkID {
			return Record{}, false, errors.New("cache record identity mismatch")
		}
		if rec.Provider != provider || rec.Result.Status != domain.CheckPass {
			continue
		}
		stamp := rec.LastUsedAt
		if stamp.IsZero() {
			stamp = rec.CreatedAt
		}
		bestStamp := best.LastUsedAt
		if bestStamp.IsZero() {
			bestStamp = best.CreatedAt
		}
		if !found || stamp.After(bestStamp) || stamp.Equal(bestStamp) && rec.Key < best.Key {
			best = rec
			found = true
		}
	}
	if !found {
		return Record{}, false, nil
	}
	best.LastUsedAt = time.Now().UTC()
	if err := s.write(s.path(checkID, best.Key), best); err != nil {
		return Record{}, false, err
	}
	return best, true, nil
}
