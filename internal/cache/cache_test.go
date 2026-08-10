package cache

import (
	"errors"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writef(t *testing.T, root, rel, s string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
func TestKeyStableAndChangesOnRelevantFile(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, ".devdoctor-state")
	writef(t, root, "frontend/a.ts", "a")
	c := config.CheckConfig{Adapter: "typescript", Command: config.CommandConfig{Executable: "npm", Args: []string{"test"}, WorkingDir: "frontend"}}
	k1, _, e := Key(root, state, "x", c, "node20")
	if e != nil {
		t.Fatal(e)
	}
	k2, _, _ := Key(root, state, "x", c, "node20")
	if k1 != k2 {
		t.Fatal("unstable")
	}
	writef(t, root, "frontend/a.ts", "b")
	k3, _, _ := Key(root, state, "x", c, "node20")
	if k3 == k1 {
		t.Fatal("content change did not invalidate")
	}
}
func TestScopedKeyIgnoresUnrelatedGeneratedAndState(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, ".devdoctor-state")
	writef(t, root, "frontend/a.ts", "a")
	c := config.CheckConfig{Command: config.CommandConfig{WorkingDir: "frontend"}}
	k1, _, _ := Key(root, state, "x", c, "p")
	writef(t, root, "backend/a.go", "x")
	writef(t, root, ".devdoctor-state/runs/x/a", "state")
	writef(t, root, "frontend/node_modules/z/a.js", "generated")
	k2, _, _ := Key(root, state, "x", c, "p")
	if k1 != k2 {
		t.Fatalf("unrelated file invalidated %s %s", k1, k2)
	}
}
func TestRootManifestInvalidatesScopedKey(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	writef(t, root, "frontend/a.ts", "a")
	writef(t, root, "package-lock.json", "1")
	c := config.CheckConfig{Command: config.CommandConfig{WorkingDir: "frontend"}}
	k1, _, _ := Key(root, state, "x", c, "p")
	writef(t, root, "package-lock.json", "2")
	k2, _, _ := Key(root, state, "x", c, "p")
	if k1 == k2 {
		t.Fatal("manifest not included")
	}
}
func TestStoreRoundTripOnlyPass(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	key := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	res := domain.CheckResult{CheckID: "x", Status: domain.CheckPass}
	if err := s.Put("x", key, "in", "p", res); err != nil {
		t.Fatal(err)
	}
	r, ok, err := s.Lookup("x", key)
	if err != nil || !ok || r.Result.Status != domain.CheckPass {
		t.Fatalf("%+v %v %v", r, ok, err)
	}
	badKey := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := s.Put("x", badKey, "in", "p", domain.CheckResult{Status: domain.CheckFail}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Lookup("x", badKey); ok {
		t.Fatal("failed result cached")
	}
}
func TestStoreRejectsTraversal(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	key := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := s.Put("../x", key, "", "", domain.CheckResult{Status: domain.CheckPass}); err == nil {
		t.Fatal("expected error")
	}
}
func TestStatsAndPrune(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	for i, id := range []string{"a", "b"} {
		key := string(rune('a' + i))
		key = key + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		key = key[:64]
		if err := s.Put(id, key, "", "", domain.CheckResult{Status: domain.CheckPass}); err != nil {
			t.Fatal(err)
		}
	}
	st, err := s.Stats()
	if err != nil || st.Entries != 2 || st.Bytes == 0 {
		t.Fatalf("%+v %v", st, err)
	}
	n, err := s.Prune(0)
	if err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	st, _ = s.Stats()
	if st.Entries != 0 {
		t.Fatalf("%+v", st)
	}
}
func TestLookupCorruptRecordFailsClosed(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	key := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	p := s.path("x", key)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("{"), 0o600)
	if _, _, err := s.Lookup("x", key); err == nil {
		t.Fatal("corruption should error")
	}
}
func TestPruneByAge(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	key := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	s.Put("x", key, "", "", domain.CheckResult{Status: domain.CheckPass})
	p := s.path("x", key)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(p, old, old)
	n, err := s.Prune(24 * time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
}

func FuzzCacheIdentifiersNeverEscapeState(f *testing.F) {
	for _, seed := range []string{"ok", "../escape", "a/b", `a\\b`, "", "..", "é", "x\x00y"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, id string) {
		state := t.TempDir()
		store := Store{StateDir: state}
		key := strings.Repeat("a", 64)
		_, _, err := store.Lookup(id, key)
		if safeID(id) {
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("safe id lookup unexpectedly failed: %q: %v", id, err)
			}
			return
		}
		if err == nil {
			t.Fatalf("unsafe cache id accepted: %q", id)
		}
	})
}

func FuzzSafeKeyStrictHex(f *testing.F) {
	for _, seed := range []string{strings.Repeat("a", 64), strings.Repeat("A", 64), strings.Repeat("0", 63), "../x", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, key string) {
		ok := safeKey(key)
		if ok {
			if len(key) != 64 {
				t.Fatalf("accepted non-64 key %q", key)
			}
			for _, r := range key {
				if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
					t.Fatalf("accepted non-lower-hex key %q", key)
				}
			}
		}
	})
}

func TestLookupLatestCompatibleRequiresSameProvider(t *testing.T) {
	state := t.TempDir()
	s := Store{StateDir: state}
	pass := domain.CheckResult{CheckID: "x", Status: domain.CheckPass}
	k1 := strings.Repeat("a", 64)
	if err := s.Put("x", k1, "input-old", "provider-v1", pass); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LookupLatestCompatible("x", "provider-v2"); err != nil || ok {
		t.Fatalf("provider drift must prevent compatibility reuse: ok=%v err=%v", ok, err)
	}
	rec, ok, err := s.LookupLatestCompatible("x", "provider-v1")
	if err != nil || !ok || rec.Key != k1 {
		t.Fatalf("expected compatible hit: %+v ok=%v err=%v", rec, ok, err)
	}
}

func TestLookupLatestCompatibleFailsClosedOnCorruptRecord(t *testing.T) {
	state := t.TempDir()
	root := filepath.Join(state, "cache", "checks", "x")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, strings.Repeat("a", 64)+".json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (Store{StateDir: state}).LookupLatestCompatible("x", "provider"); err == nil {
		t.Fatal("corrupt compatible cache must fail closed")
	}
}
