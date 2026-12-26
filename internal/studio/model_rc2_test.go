package studio

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestDynamicModulePresetNewLayerAndReadModel(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("src/modules/first/domain/model.py", "class Entity: pass\n")
	write("src/modules/first/application/use_case.py", "def run(): pass\n")
	write("src/modules/first/ports/repo.py", "class Repo: pass\n")
	write("src/modules/first/infrastructure/read_model.py", "query='SELECT id FROM students'\n")
	write("src/modules/first/api/routes.py", "def route(): pass\n")
	write("notes.py", "no_scope = True\n")
	snap, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	p := Proposal{Preset: "cqrs", DynamicModules: true, StrictPythonScope: true, PythonRoots: []string{"src"}, Groups: map[string][]string{"domain": {"src/modules/first/domain"}, "application": {"src/modules/first/application", "src/modules/first/ports"}, "infrastructure": {"src/modules/first/infrastructure"}, "interfaces": {"src/modules/first/api"}}, ReadOnly: []string{"src/modules/first/infrastructure/read_model.py"}}
	v, e := snap.Propose(p)
	if e != nil {
		t.Fatal(e)
	}
	if v.Unclassified != 1 || len(v.UnclassifiedPaths) != 1 || v.UnclassifiedPaths[0] != "notes.py" || !strings.Contains(v.YAML, "src/modules/*/application/**") || !strings.Contains(v.YAML, "recursive_patterns: true") || !strings.Contains(v.YAML, "coverage_scope:") {
		t.Fatalf("%+v", v)
	}
	pol, e := config.ParseArchitecturePolicy([]byte(v.YAML))
	if e != nil {
		t.Fatal(e)
	}
	r, e := architecture.Check(context.Background(), root, pol)
	if e != nil || r.Violations != 0 {
		t.Fatalf("%+v %v", r, e)
	}
	write("src/modules/second/ports/port.py", "import sqlalchemy\n")
	write("src/modules/second/api/routes.py", "query='select id from students'\n")
	write("src/modules/second/application/export.py", "import reportlab\n")
	write("src/modules/second/infrastructure/nested/read_model.py", "query='DELETE FROM students'\n")
	r, e = architecture.Check(context.Background(), root, pol)
	if e != nil || r.Violations != 4 {
		t.Fatalf("%+v %v", r, e)
	}
	// A newly generated preview must not silently cover a currently unchecked module.
	snap, e = Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = snap.Propose(p); e == nil || !strings.Contains(e.Error(), "motif automatique") {
		t.Fatalf("unchecked module accepted %v", e)
	}
}

func TestStrictScopeExplicitExclusions(t *testing.T) {
	root, s, p := fixture(t)
	p.StrictPythonScope = true
	p.DynamicModules = true
	p.PythonRoots = []string{"src"}
	testFile := filepath.Join(root, "src", "testdata", "fixture.py")
	if e := os.MkdirAll(filepath.Dir(testFile), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(testFile, []byte("raise RuntimeError('fixture not executed')\n"), 0600); e != nil {
		t.Fatal(e)
	}
	var e error
	s, e = Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Propose(p); e == nil {
		t.Fatal("unclassified strict path approved")
	}
	p.ExcludedDirectories = []string{"src/testdata"}
	v, e := s.Propose(p)
	if e != nil {
		t.Fatal(e)
	}
	if v.Excluded != 1 || len(v.ExcludedPaths) != 1 || v.ExcludedPaths[0] != "src/testdata/fixture.py" || !strings.Contains(v.YAML, "coverage_exclude:") {
		t.Fatalf("%+v", v)
	}
	pol, e := config.ParseArchitecturePolicy([]byte(v.YAML))
	if e != nil {
		t.Fatal(e)
	}
	r, e := architecture.Check(context.Background(), root, pol)
	if e != nil || r.Violations != 0 || r.Inventory.ExcludedFiles < 1 {
		t.Fatalf("%+v %v", r, e)
	}
	p.ExcludedDirectories = []string{"src/domain"}
	if _, e = s.Propose(p); e == nil {
		t.Fatal("classified layer exclusion accepted")
	}
}
