package policypack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestListStable(t *testing.T) {
	p := List()
	if len(p) < 4 {
		t.Fatalf("%d", len(p))
	}
	for i := 1; i < len(p); i++ {
		if p[i-1].ID >= p[i].ID {
			t.Fatal("not sorted")
		}
	}
}
func TestGetCaseInsensitive(t *testing.T) {
	p, ok := Get("GO-STRICT")
	if !ok || p.ID != "go-strict" {
		t.Fatalf("%+v %v", p, ok)
	}
}
func TestInstallNoOverwrite(t *testing.T) {
	root := t.TempDir()
	paths, err := Install(root, "go-strict", false)
	if err != nil || len(paths) != 3 {
		t.Fatalf("%v %v", paths, err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Install(root, "go-strict", false); err == nil {
		t.Fatal("expected refusal")
	}
}
func TestUnknownPack(t *testing.T) {
	if _, err := Install(t.TempDir(), "nope", false); err == nil {
		t.Fatal("expected error")
	}
}
func TestInstallPathBounded(t *testing.T) {
	root := t.TempDir()
	paths, err := Install(root, "vue-frontend", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		rel, _ := filepath.Rel(root, p)
		if rel == ".." || len(rel) >= 3 && rel[:3] == "../" {
			t.Fatal(p)
		}
	}
}

func TestInstallWritesVersionedManifest(t *testing.T) {
	root := t.TempDir()
	paths, err := Install(root, "go-strict", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 3 {
		t.Fatalf("%v", paths)
	}
	b, err := os.ReadFile(filepath.Join(root, ".devdoctor", "policies", "go-strict", "pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.SchemaVersion != 1 || m.PackID != "go-strict" || m.PackVersion != "1.0.0" || len(m.Files) != 2 {
		t.Fatalf("%+v", m)
	}
}
