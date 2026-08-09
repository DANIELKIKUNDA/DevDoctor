package inspect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryFactsAreObserved(t *testing.T) {
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, "go.mod"), []byte("module example.com/x\n"), 0o600)
	_ = os.MkdirAll(filepath.Join(d, "internal", "core"), 0o755)
	_ = os.WriteFile(filepath.Join(d, "internal", "core", "a.go"), []byte("package core\n"), 0o600)
	_ = os.WriteFile(filepath.Join(d, "internal", "core", "a_test.go"), []byte("package core\n"), 0o600)
	_ = os.MkdirAll(filepath.Join(d, ".github", "workflows"), 0o755)
	_ = os.WriteFile(filepath.Join(d, ".github", "workflows", "ci.yml"), []byte("name: ci\n"), 0o600)
	r, e := Repository(d)
	if e != nil {
		t.Fatal(e)
	}
	if r.FileCount != 4 || r.TestFileCount < 1 {
		t.Fatalf("%+v", r)
	}
	if r.Facts["go_module"] != "example.com/x" {
		t.Fatalf("%+v", r.Facts)
	}
	found := false
	for _, tch := range r.Technologies {
		if tch.Name == "GitHub Actions" && tch.Observed {
			found = true
		}
	}
	if !found {
		t.Fatal("CI technology missing")
	}
}
