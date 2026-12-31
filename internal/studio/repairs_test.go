package studio

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
)

func TestHomeExistingEmptyFolderChanged(t *testing.T) {
	h, server, url := homeFixture(t)
	root := t.TempDir()
	h.pick = func(bool) (string, error) { return root, nil }
	var q struct {
		ID      int
		Project Detection
	}
	for _, op := range []string{"place", "new"} {
		if code := homeCall(t, server, url, op, homeRequest{ID: q.ID, Inside: true}, &q); code != 200 {
			t.Fatal(op, code)
		}
	}
	if !q.Project.New {
		t.Fatal("expected new project")
	}
	if err := os.WriteFile(filepath.Join(root, "main.py"), []byte("print(1)"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := homeCall(t, server, url, "setup", homeRequest{ID: q.ID, Confirm: true, Setup: SetupRequest{Model: "clean", Level: "standard", Language: "python"}}, nil); code != 409 {
		t.Fatal(code)
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 1 || files[0].Name() != "main.py" {
		t.Fatal(files, err)
	}
}

func TestHomeScriptsAreExistingProjects(t *testing.T) {
	for name, src := range map[string]string{"task.sh": "echo ok", "db.sql": "SELECT 1;", "index.html": "<html></html>", "main.py": "print(1)"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		if d, err := Detect(context.Background(), root, true); err != nil || d.New {
			t.Fatalf("%s: new=%t err=%v", name, d.New, err)
		}
	}
}

func TestHomeComputedImportVerdict(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if _, err := exec.LookPath("python"); err != nil {
			t.Skip("requires Python")
		}
	}
	for enabled, want := range map[bool]string{true: guard.Red, false: guard.Orange} {
		c, _, err := (Detection{New: true}).Settings(SetupRequest{Model: "clean", Language: "python", Level: "strict", Rules: map[string]bool{"dynamic": enabled}}, true)
		if err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		dir := filepath.Join(root, "src", "domain")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "use.py"), []byte("import importlib\ndef load(name):\n    return importlib.import_module(name)\n"), 0600); err != nil {
			t.Fatal(err)
		}
		r := guard.Check(context.Background(), root, c)
		if r.State != want || len(r.Issues) != 1 || r.Issues[0].Code != "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE" {
			t.Fatalf("enabled=%t: %+v", enabled, r)
		}
	}
}

func TestHomeTypedPathsBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real browser acceptance")
	}
	h, _, url := homeFixture(t)
	h.pick = nil
	out, err := exec.Command("node", "../../scripts/test-typed-paths.cjs", url, t.TempDir()).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
