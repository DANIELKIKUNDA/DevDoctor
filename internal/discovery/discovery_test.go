package discovery

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanGoProject(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/x\ngo 1.23\n")
	write(t, root, "main.go", "package main\n")
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Technologies) != 1 || r.Technologies[0].Name != "go" {
		t.Fatalf("tech=%+v", r.Technologies)
	}
	if len(r.Suggested) != 2 {
		t.Fatalf("checks=%+v", r.Suggested)
	}
	cfg := RenderConfig(r, "x", "X Project")
	if !strings.Contains(cfg, "go-test:") || !strings.Contains(cfg, "name: \"X Project\"") {
		t.Fatalf("config=%s", cfg)
	}
}

func TestScanNodeMonorepoAndIgnoresGenerated(t *testing.T) {
	root := t.TempDir()
	write(t, root, "frontend/package.json", `{"scripts":{"test":"vitest","typecheck":"tsc --noEmit","lint":"eslint ."}}`)
	write(t, root, "frontend/package-lock.json", `{}`)
	write(t, root, "frontend/tsconfig.json", `{}`)
	write(t, root, "backend/package.json", `{"scripts":{"test":"node --test"}}`)
	write(t, root, "backend/pnpm-lock.yaml", ``)
	write(t, root, "node_modules/evil/package.json", `{"scripts":{"test":"boom"}}`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.PackageRoots) != 2 {
		t.Fatalf("roots=%v", r.PackageRoots)
	}
	ids := map[string]bool{}
	for _, c := range r.Suggested {
		ids[c.ID] = true
	}
	for _, id := range []string{"frontend-test", "frontend-typecheck", "frontend-lint", "backend-test"} {
		if !ids[id] {
			t.Errorf("missing %s: %+v", id, r.Suggested)
		}
	}
}

func TestScanInfrastructureSignals(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Dockerfile", "FROM scratch\n")
	write(t, root, "compose.yaml", "services: {}\n")
	write(t, root, ".github/workflows/ci.yml", "name: ci\n")
	write(t, root, "db/migrations/001.sql", "select 1;\n")
	write(t, root, ".semgrep.yml", "rules: []\n")
	write(t, root, ".gitleaks.toml", "[allowlist]\n")
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, x := range r.Technologies {
		names[x.Name] = true
	}
	for _, n := range []string{"docker", "github-actions", "postgresql-migrations", "semgrep", "gitleaks"} {
		if !names[n] {
			t.Errorf("missing %s", n)
		}
	}
	if len(r.MigrationDirs) != 1 || r.MigrationDirs[0] != "db/migrations" {
		t.Fatalf("migrations=%v", r.MigrationDirs)
	}
}

func TestScanUnknownIsConservative(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "hello")
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Suggested) != 0 || len(r.Warnings) != 1 {
		t.Fatalf("%+v", r)
	}
}
func TestSanitizeID(t *testing.T) {
	cases := map[string]string{"My App": "my-app", "a/b_c": "a-b-c", "---A---": "a", "": ""}
	for in, want := range cases {
		if got := sanitizeID(in); got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
}

func TestRenderConfigUsesSafeFallbackForSymbolOnlyRoot(t *testing.T) {
	r := Report{Root: filepath.Join(t.TempDir(), "---"), Suggested: []SuggestedCheck{{ID: "x", Adapter: "generic", Executable: "go", Args: []string{"version"}}}}
	cfg := RenderConfig(r, "", "")
	if !strings.Contains(cfg, "  id: project") {
		t.Fatalf("unsafe/empty project id:\n%s", cfg)
	}
}

func TestScopedIDNeverStartsWithDashForSymbolRoot(t *testing.T) {
	if got := scopedID("!!!", "test"); got != "scope-test" {
		t.Fatalf("got %q", got)
	}
}

func FuzzSanitizeIDIsPathSafe(f *testing.F) {
	for _, s := range []string{"hello", "../../x", "CON", "école", "!!!", "a b c"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		id := sanitizeID(s)
		if strings.ContainsAny(id, "/\\") || strings.Contains(id, "..") {
			t.Fatalf("unsafe id %q from %q", id, s)
		}
	})
}

func TestScanDoesNotFollowPackageSymlinkOutsideProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require Windows developer mode/admin")
	}
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "package.json")
	os.WriteFile(outside, []byte(`{"scripts":{"test":"echo leaked"}}`), 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "package.json")); err != nil {
		t.Skip(err)
	}
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Suggested) != 0 || len(r.Technologies) != 0 {
		t.Fatalf("external symlink must not be discovered: %+v", r)
	}
}

func TestScanPythonBackendWithoutExecutingProject(t *testing.T) {
	root := t.TempDir()
	write(t, root, "backend/pyproject.toml", "[project]\nname = 'example'\n[tool.pytest.ini_options]\ntestpaths = ['tests']\n")
	write(t, root, "backend/requirements.lock", "pytest==8.0.0\n")
	write(t, root, "backend/tests/test_example.py", "raise RuntimeError('must not execute during discovery')\n")
	write(t, root, ".venv/evil/pytest.ini", "[pytest]\n")
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, x := range r.Technologies {
		names[x.Name] = true
	}
	if !names["python"] || !names["pytest"] || len(r.PackageRoots) != 1 || len(r.Suggested) != 1 {
		t.Fatalf("wrong discovery: %+v", r)
	}
	c := r.Suggested[0]
	if c.ID != "backend-pytest" || c.WorkingDir != "backend" || strings.Join(c.Args, " ") != "-m pytest" {
		t.Fatalf("wrong pytest command: %+v", c)
	}
}

func TestRootManifestsAndOversizedInputs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"scripts":{"test":"echo secret-not-exported"}}`)
	write(t, root, "pyproject.toml", "[tool.pytest.ini_options]\n")
	write(t, root, "oversized/package.json", strings.Repeat("x", (1<<20)+1))
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, c := range r.Suggested {
		ids[c.ID] = true
	}
	if !ids["test"] || !ids["pytest"] || len(ids) != 2 || len(r.PackageRoots) != 2 || r.PackageRoots[0] != "." {
		t.Fatalf("root discovery or limits: %+v", r)
	}
	cfg := RenderConfig(r, "", "")
	if strings.Contains(cfg, "secret-not-exported") {
		t.Fatal("manifest script body exposed")
	}
}

func TestDiscoveryManifestLimit(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 129; i++ {
		write(t, root, filepath.Join(fmt.Sprint(i), "package.json"), "{}")
	}
	if _, err := Scan(root); err == nil {
		t.Fatal("manifest limit not enforced")
	}
}

func TestTypeScriptFallbackDoesNotInstallCompiler(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"devDependencies":{"typescript":"5.8.3"}}`)
	write(t, root, "tsconfig.json", `{}`)
	r, e := Scan(root)
	if e != nil || len(r.Suggested) != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	c := r.Suggested[0]
	if c.Executable != "node" || strings.Join(c.Args, " ") != "node_modules/typescript/bin/tsc --noEmit" {
		t.Fatalf("unexpected command %+v", c)
	}
}
