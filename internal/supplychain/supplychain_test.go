package supplychain

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func put(t *testing.T, root, rel, s string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
func initgit(t *testing.T, root string) {
	t.Helper()
	cmd := exec.Command("git", "init")
	cmd.Dir = root
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
}
func TestAnalyzeGoAndNPM(t *testing.T) {
	root := t.TempDir()
	initgit(t, root)
	put(t, root, "go.mod", "module x\nrequire (\n example.com/a v1.2.3\n)\n")
	put(t, root, "go.sum", "x")
	put(t, root, "frontend/package.json", `{"dependencies":{"vue":"^3.4.0"},"devDependencies":{"vite":"5.0.0"}}`)
	put(t, root, "frontend/package-lock.json", `{}`)
	r, err := Analyze(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Components) != 3 {
		t.Fatalf("%+v", r.Components)
	}
	if len(r.Lockfiles) != 2 {
		t.Fatalf("%v", r.Lockfiles)
	}
	if r.Fingerprint == "" {
		t.Fatal("no fingerprint")
	}
	sb := SBOM(r, "x")
	b, _ := json.Marshal(sb)
	if !json.Valid(b) || sb.BomFormat != "CycloneDX" || len(sb.Components) != 3 {
		t.Fatalf("%s", b)
	}
}
func TestTrackedSensitiveFileCritical(t *testing.T) {
	root := t.TempDir()
	initgit(t, root)
	put(t, root, ".env", "SECRET=x")
	cmd := exec.Command("git", "add", ".env")
	cmd.Dir = root
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	r, err := Analyze(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.SensitiveTracked) != 1 || len(r.Findings) == 0 || r.Findings[0].Severity != "critical" {
		t.Fatalf("%+v", r)
	}
}
func TestNoLockfileWarning(t *testing.T) {
	root := t.TempDir()
	initgit(t, root)
	put(t, root, "package.json", `{"dependencies":{"a":"1.0.0"}}`)
	r, err := Analyze(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range r.Findings {
		if f.Code == "SUPPLY_NO_LOCKFILE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", r.Findings)
	}
}
func TestParseInvalidPackageFails(t *testing.T) {
	root := t.TempDir()
	initgit(t, root)
	put(t, root, "package.json", "{")
	if _, err := Analyze(context.Background(), root); err == nil {
		t.Fatal("expected error")
	}
}

func TestEnvTemplatesAreNotTreatedAsSecrets(t *testing.T) {
	for _, path := range []string{".env.example", ".env.production.example", ".env.sample", ".env.template", ".env.dist"} {
		if isSensitiveTrackedPath(path) {
			t.Fatalf("template %s must not be critical", path)
		}
	}
	for _, path := range []string{".env", ".env.local", ".env.production", "server.key", "id_rsa"} {
		if !isSensitiveTrackedPath(path) {
			t.Fatalf("sensitive path %s must be flagged", path)
		}
	}
}

func TestAnalyzeDoesNotFollowDependencySymlinkOutsideProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require Windows developer mode/admin")
	}
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "package.json")
	os.WriteFile(outside, []byte(`{"dependencies":{"private-outside":"1.0.0"}}`), 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "package.json")); err != nil {
		t.Skip(err)
	}
	r, err := Analyze(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range r.Components {
		if c.Name == "private-outside" {
			t.Fatal("followed external symlink")
		}
	}
}
