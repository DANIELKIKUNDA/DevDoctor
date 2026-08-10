package watch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTakeDiffIgnoresStateAndGenerated(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, ".devdoctor-state")
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("1"), 0o644)
	a, e := Take(root, state)
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("2"), 0o644)
	os.MkdirAll(state, 0o755)
	os.WriteFile(filepath.Join(state, "x"), []byte("z"), 0o644)
	os.MkdirAll(filepath.Join(root, "node_modules"), 0o755)
	os.WriteFile(filepath.Join(root, "node_modules", "x"), []byte("z"), 0o644)
	b, e := Take(root, state)
	if e != nil {
		t.Fatal(e)
	}
	d := Diff(a, b)
	if len(d) != 1 || d[0] != "a.txt" {
		t.Fatalf("%v", d)
	}
}
func TestRunDebouncesChange(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	os.WriteFile(filepath.Join(root, "a"), []byte("1"), 0o644)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	events := make(chan Event, 2)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, root, state, 20*time.Millisecond, 60*time.Millisecond, func(e Event) error { events <- e; return errors.New("stop") })
	}()
	time.Sleep(50 * time.Millisecond)
	os.WriteFile(filepath.Join(root, "a"), []byte("2"), 0o644)
	time.Sleep(20 * time.Millisecond)
	os.WriteFile(filepath.Join(root, "a"), []byte("3"), 0o644)
	select {
	case e := <-events:
		if len(e.Changed) != 1 || e.Changed[0] != "a" {
			t.Fatalf("%+v", e)
		}
	case <-ctx.Done():
		t.Fatal("no event")
	}
	if err := <-done; err == nil || err.Error() != "stop" {
		t.Fatalf("%v", err)
	}
}
func TestDiffAddedDeleted(t *testing.T) {
	a := Snapshot{Paths: map[string]string{"a": "1", "b": "2"}}
	b := Snapshot{Paths: map[string]string{"b": "2", "c": "3"}}
	d := Diff(a, b)
	if len(d) != 2 || d[0] != "a" || d[1] != "c" {
		t.Fatalf("%v", d)
	}
}
