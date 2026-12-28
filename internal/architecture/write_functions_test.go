package architecture

import (
	"context"
	"fmt"
	"testing"
)

func TestReadOnlySQLFunctionEffects(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{}
	paths := []string{}
	marked := map[string][]string{}
	cases := []struct {
		query string
		want  int
	}{
		{"SELECT pg_notify('canal', 'texte')", 1},
		{"SELECT pg_catalog.lo_unlink(27)", 1},
		{"SELECT pg_try_advisory_xact_lock(2)", 1},
		{"SELECT lo_put(1, 0, 'x')", 1},
		{"SELECT 'pg_notify(x)'", 0},
		{"SELECT now() /* lo_unlink(10) */", 0},
		{"SELECT count(*) FROM paiements", 0},
		{"SELECT pg_notification_queue_usage()", 0},
	}
	for i, c := range cases {
		name := fmt.Sprintf("src/queries/q%d.py", i)
		paths = append(paths, name)
		marked[name] = []string{"src/queries/*.py"}
		files[name] = fmt.Sprintf("q = %q\n", c.query)
	}
	writeFixture(t, root, files)
	got, err := scanPython(context.Background(), scanTree{root: root}, paths, marked, true)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		res, ok := got[paths[i]]
		if !ok || len(res.Writes) != c.want {
			t.Errorf("case %d: want %d findings, got %d", i, c.want, len(res.Writes))
		}
	}
}

func TestSmallMemoryBatches(t *testing.T) {
	sources := make(map[string][]byte)
	for i := 0; i < 1600; i++ {
		sources[fmt.Sprint(i)] = []byte("pass")
	}
	batches := pythonBatches(sources)
	if len(batches) < 1 || len(batches) > 2 {
		t.Fatalf("unexpected process count %d", len(batches))
	}
	seen := make(map[string]bool)
	for _, batch := range batches {
		for key := range batch {
			if seen[key] {
				t.Fatal("source repeated")
			}
			seen[key] = true
		}
	}
	if len(seen) != len(sources) {
		t.Fatal("source lost")
	}
}
