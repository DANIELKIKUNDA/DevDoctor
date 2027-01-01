package studio

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Audit 2027-01-01: the page promises "no loop" at both levels, also for an
// existing project whose layers were recognised.
func TestDetectedLayersRefuseLoopsAtEveryLevel(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"domain", "application", "infrastructure"} {
		if err := os.MkdirAll(filepath.Join(root, "src", name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "src", name, "a.py"), []byte("x = 1\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Detect(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	for level, detours := range map[string]bool{"standard": false, "strict": true} {
		c, _, err := d.Settings(SetupRequest{Model: "detected", Level: level}, false)
		if err != nil {
			t.Fatal(level, err)
		}
		if n := strings.Count(c.Policy, "deny_cycles: true"); n != 3 || strings.Contains(c.Policy, "deny_reachable") != detours {
			t.Fatalf("%s: %d layers refuse loops\n%s", level, n, c.Policy)
		}
	}
}

func TestProjectsAreReadAFewAtOnce(t *testing.T) {
	var now, most, done atomic.Int32
	fewAtOnce(30, func(int) {
		n := now.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(5 * time.Millisecond)
		now.Add(-1)
		done.Add(1)
	})
	if done.Load() != 30 || most.Load() < 2 || most.Load() > 6 {
		t.Fatal(done.Load(), most.Load())
	}
}
