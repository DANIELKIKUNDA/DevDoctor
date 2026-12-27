package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func quickFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root, path, _ := fixture(t)
	os.Remove(filepath.Join(root, "src/domain/model.ts"))
	os.Remove(filepath.Join(root, "src/infra/db.ts"))
	write(t, filepath.Join(root, "go.mod"), "module example.test/fixture\n\ngo 1.23\n")
	write(t, filepath.Join(root, "src/domain/model.go"), "package domain\nconst Name = \"ok\"\n")
	write(t, filepath.Join(root, "src/infra/db.go"), "package infra\n")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "Go fixture")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var m Manifest
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	m.BaseCommit = git(t, root, "rev-parse", "HEAD")
	// Trusted test executable, no repository commands. Verify cwd and absent ignored data.
	m.Checks = []Check{{ID: "security-scan", Category: "security", Adapter: "generic", Argv: []string{exe, "-test.run=^TestQuickCommandHelper$", "--", "quick-proof"}, TimeoutSeconds: 10}, {ID: "domain-check", Category: "quality", Adapter: "generic", Argv: []string{exe, "-test.run=^TestQuickCommandHelper$", "--", "quick-proof"}, TimeoutSeconds: 10, QuickPaths: []string{"src/domain/**"}}, {ID: "infra-check", Category: "quality", Adapter: "generic", Argv: []string{exe, "-test.run=^TestQuickCommandHelper$", "--", "quick-fail"}, TimeoutSeconds: 10, QuickPaths: []string{"src/infra/**"}}}
	data, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	write(t, path, string(data))
	return root, path, digest(data)
}
func TestQuickCommandHelper(t *testing.T) {
	if contains(os.Args, "quick-fail") {
		os.Exit(7)
	}
	if !contains(os.Args, "quick-proof") {
		return
	}
	if _, e := os.Stat("src/domain/model.go"); e != nil {
		t.Fatalf("copy missing: %v", e)
	}
	if _, e := os.Stat(".git"); !os.IsNotExist(e) {
		t.Fatal("git metadata present")
	}
	if _, e := os.Stat("private-token.txt"); !os.IsNotExist(e) {
		t.Fatal("ignored data copied")
	}
	if os.Getenv("DEVDOCTOR_QUICK_SECRET") != "" {
		t.Fatal("credential environment inherited")
	}
	fmt.Print("ok")
}
func quickStage(r QuickReport, id string) Stage {
	for _, s := range r.Stages {
		if s.ID == id {
			return s
		}
	}
	return Stage{}
}
func TestQuickRunsApprovedScopeOnCopy(t *testing.T) {
	root, path, pin := quickFixture(t)
	write(t, filepath.Join(root, ".gitignore"), "private-token.txt\n")
	git(t, root, "add", ".gitignore")
	git(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "ignore") // update pinned baseline to include ignore config
	b, _ := os.ReadFile(path)
	var m Manifest
	json.Unmarshal(b, &m)
	m.BaseCommit = git(t, root, "rev-parse", "HEAD")
	b, _ = json.Marshal(m)
	write(t, path, string(b))
	pin = digest(b)
	write(t, filepath.Join(root, "private-token.txt"), "fictitious")
	write(t, filepath.Join(root, "src/domain/model.go"), "package domain\nconst Name = \"changed\"\n")
	t.Setenv("DEVDOCTOR_QUICK_SECRET", "fictitious")
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	before, e := fingerprintWorktree(context.Background(), root)
	if e != nil {
		t.Fatal(e)
	}
	r := RunQuick(context.Background(), p)
	after, e := fingerprintWorktree(context.Background(), root)
	if e != nil || after.digest != before.digest {
		t.Fatal("original changed")
	}
	if r.Status != "pass" || r.DeliveryCertified || r.FullRequired || r.SelectedCount != 2 || r.SkippedCount != 1 || r.ChangedCount != 1 || quickStage(r, "domain-check").Status != "PASS" || quickStage(r, "infra-check").Status != "SKIPPED" || quickStage(r, "security-scan").ExitCode == nil {
		t.Fatalf("%+v", r)
	}
}
func TestQuickUnknownRunsAllAndFailure(t *testing.T) {
	root, path, pin := quickFixture(t)
	write(t, filepath.Join(root, "unknown.txt"), "x")
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	r := RunQuick(context.Background(), p)
	if r.Status != "failed" || !r.FullRequired || r.SelectedCount != 3 || quickStage(r, "infra-check").Status != "FAIL" || quickStage(r, "infra-check").ExitCode == nil {
		t.Fatalf("%+v", r)
	}
}
func TestQuickArchitectureBlocksApprovedCommands(t *testing.T) {
	root, path, pin := quickFixture(t)
	write(t, filepath.Join(root, "src/domain/model.go"), "package domain\nimport _ \"example.test/fixture/src/infra\"\n")
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	r := RunQuick(context.Background(), p)
	if r.Status != "failed" || r.Architecture == nil || r.Architecture.NewCount != 1 || quickStage(r, "security-scan").Status != "BLOCKED" {
		t.Fatalf("%+v", r)
	}
}
func TestQuickPinsReloadAndCredentialBlock(t *testing.T) {
	root, path, pin := quickFixture(t)
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(root, ".env"), "fictitious")
	r := RunQuick(context.Background(), p)
	if r.Status != "failed" || quickStage(r, "supply-chain").Status != "FAIL" {
		t.Fatalf("%+v", r)
	}
	os.Remove(filepath.Join(root, ".env"))
	write(t, filepath.Join(filepath.Dir(path), "scanner.conf"), "modified")
	r = RunQuick(context.Background(), p)
	if r.Status != "blocked" || quickStage(r, "workspace").Status != "BLOCKED" {
		t.Fatalf("%+v", r)
	}
}
func TestQuickGitInventoryStagedUntrackedRename(t *testing.T) {
	root, _, _ := quickFixture(t)
	base := git(t, root, "rev-parse", "HEAD")
	write(t, filepath.Join(root, "src/domain/model.go"), "temporary\n")
	git(t, root, "add", "src/domain/model.go")
	write(t, filepath.Join(root, "src/domain/model.go"), "package domain\nconst Name = \"ok\"\n")
	git(t, root, "mv", "src/infra/db.go", "src/infra/new name.go")
	write(t, filepath.Join(root, "src/domain/untracked.go"), "x")
	files, broad, e := quickChanges(context.Background(), root, base)
	if e != nil || !broad || strings.Join(files, ",") != "src/domain/model.go,src/domain/untracked.go,src/infra/db.go,src/infra/new name.go" {
		t.Fatalf("%v %v %v", files, broad, e)
	}
}
func TestQuickApprovedPathValidation(t *testing.T) {
	for _, p := range []string{"../src/**", "/src/**", "src/*/a.ts", "src/../foo", ".git/**", "src/**/file.ts", "src//**", "C:/foo", "src\\foo"} {
		if quickPatternValid(p) {
			t.Errorf("unsafe accepted: %s", p)
		}
	}
	for _, p := range []string{"src/**", "src/a.ts", "src/with space.ts"} {
		if !quickPatternValid(p) {
			t.Errorf("valid rejected: %s", p)
		}
	}
}

func TestQuickRejectsGitProcessFilter(t *testing.T) {
	root, path, pin := quickFixture(t)
	marker := filepath.Join(t.TempDir(), "filter-executed")
	git(t, root, "config", "filter.evil.clean", fmt.Sprintf("echo bad > %q; cat", filepath.ToSlash(marker)))
	write(t, filepath.Join(root, ".gitattributes"), "*.go filter=evil\n")
	write(t, filepath.Join(root, "src/domain/model.go"), "package domain\nconst Name = \"changed\"\n")
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	r := RunQuick(context.Background(), p)
	if r.Status != "blocked" || quickStage(r, "workspace").Status != "BLOCKED" {
		t.Fatalf("%+v", r)
	}
	if _, e = os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("candidate filter executed")
	}
}

func TestQuickSelectionFallbacks(t *testing.T) {
	m := Manifest{Checks: []Check{{ID: "security", Category: "security", QuickPaths: []string{"else/**"}}, {ID: "domain", Category: "quality", QuickPaths: []string{"src/domain/**"}}, {ID: "infra", Category: "quality", QuickPaths: []string{"src/infra/**"}}, {ID: "unmapped", Category: "quality"}}}
	for _, tc := range []struct {
		files      []string
		structural bool
		count      int
		full       bool
	}{{[]string{"src/domain/model.go"}, false, 3, false}, {[]string{"src/domain/model.go", "src/infra/db.go"}, false, 4, false}, {[]string{"src/domain/config.js"}, false, 4, true}, {[]string{"src/domain/requirements.txt"}, false, 4, true}, {[]string{"src/unmapped/file.go"}, false, 4, true}, {[]string{"src/domain/model.go"}, true, 4, true}, {nil, false, 4, true}} {
		s, f, _ := selectQuick(m, tc.files, tc.structural)
		if len(s) != tc.count || f != tc.full || !s["security"] || !s["unmapped"] {
			t.Fatalf("%+v: %v %v", tc, s, f)
		}
	}
}
func TestQuickUnapprovedMutationIgnored(t *testing.T) {
	root, path, pin := quickFixture(t)
	write(t, filepath.Join(root, "src/domain/model.go"), "package domain\nconst Name=\"changed\"\n")
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	p.Manifest.Checks[0].Argv = []string{"missing-unapproved-executable"}
	r := RunQuick(context.Background(), p)
	if r.Status != "pass" || quickStage(r, "security-scan").Status != "PASS" {
		t.Fatalf("%+v", r)
	}
}
func TestQuickSourceMutationFailsAndOriginalUntouched(t *testing.T) {
	root, path, _ := quickFixture(t)
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var m Manifest
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	m.Checks[1].Argv = []string{exe, "-test.run=^TestQuickWriteHelper$", "--", "quick-write"}
	b, e = json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	write(t, path, string(b))
	src := filepath.Join(root, "src/domain/model.go")
	write(t, src, "package domain\nconst Name=\"changed\"\n")
	before, e := os.ReadFile(src)
	if e != nil {
		t.Fatal(e)
	}
	p, e := Load(root, path, digest(b))
	if e != nil {
		t.Fatal(e)
	}
	r := RunQuick(context.Background(), p)
	after, e := os.ReadFile(src)
	if e != nil || string(before) != string(after) {
		t.Fatal("original modified")
	}
	if r.Status != "failed" || quickStage(r, "workspace").Status != "FAIL" || quickStage(r, "domain-check").Status != "PASS" {
		t.Fatalf("%+v", r)
	}
}
func TestQuickWriteHelper(t *testing.T) {
	if !contains(os.Args, "quick-write") {
		return
	}
	if e := os.WriteFile("src/domain/model.go", []byte("package domain\n"), 0600); e != nil {
		t.Fatal(e)
	}
}

// macOS exposes /var as a symlink to /private/var. Simulate the same root
// alias on Linux without treating an escaping child symlink as trustworthy.
func TestQuickFingerprintRootAliasAndEscapingChild(t *testing.T) {
	root, _, _ := quickFixture(t)
	parent := t.TempDir()
	alias := filepath.Join(parent, "alias")
	if e := os.Symlink(root, alias); e != nil {
		t.Skipf("symlink fixture unavailable: %v", e)
	}
	ctx := context.Background()
	original, e := fingerprintWorktree(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	aliased, e := fingerprintWorktree(ctx, alias)
	if e != nil || original.digest != aliased.digest {
		t.Fatalf("alias fingerprint mismatch: %v", e)
	}
	destination := t.TempDir()
	destinationAlias := filepath.Join(parent, "destination-alias")
	if e = os.Symlink(destination, destinationAlias); e != nil {
		t.Fatal(e)
	}
	hashes, e := quickCopy(ctx, alias, destinationAlias, aliased)
	if e != nil || !quickCopyStable(destinationAlias, hashes) {
		t.Fatalf("copy root alias: %v", e)
	}
	// Replace an already tracked directory with a link to an external fixture.
	// Lstat on its child is regular, so containment, not regularity, must reject.
	external := t.TempDir()
	write(t, filepath.Join(external, "model.go"), "package domain\n")
	if e = os.RemoveAll(filepath.Join(root, "src/domain")); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(external, filepath.Join(root, "src/domain")); e != nil {
		t.Fatal(e)
	}
	if _, e = fingerprintWorktree(ctx, alias); e == nil {
		t.Fatal("escaping child accepted in aliased root")
	}
	if _, e = quickCopy(ctx, alias, t.TempDir(), aliased); e == nil {
		t.Fatal("copy accepted escaping child")
	}
}

// A native global autocrlf preference may normalize CRLF while adding files.
// Sanitized Git deliberately omits other global config (including executable
// filters), so it may conservatively report additional CRLF changes. An
// explicitly reviewed repository-local line-ending preference is respected.
func TestQuickCRLFConservativeGlobalConfigAndExplicitLocalPreference(t *testing.T) {
	root := t.TempDir()
	global := filepath.Join(t.TempDir(), "gitconfig")
	write(t, global, "[core]\n\tautocrlf = true\n")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git(t, root, "init", "-q")
	write(t, filepath.Join(root, "a.py"), "x=1\r\n")
	write(t, filepath.Join(root, "b.py"), "y=2\r\n")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "base")
	base := git(t, root, "rev-parse", "HEAD")
	write(t, filepath.Join(root, "a.py"), "x=3\r\n")
	native := git(t, root, "diff", "--name-only", base, "--")
	if native != "a.py" {
		t.Fatalf("fixture did not reproduce native normalization: %q", native)
	}
	// Force a fresh comparison even if native Git has already refreshed its
	// index stat-cache entry for the unchanged b.py. No content changes.
	stamp := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(filepath.Join(root, "b.py"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	files, _, e := quickChanges(context.Background(), root, base)
	if e != nil || strings.Join(files, ",") != "a.py,b.py" {
		t.Fatalf("expected safe conservative inventory: %v %v", files, e)
	}
	git(t, root, "config", "core.autocrlf", "true")
	files, _, e = quickChanges(context.Background(), root, base)
	if e != nil || strings.Join(files, ",") != "a.py" {
		t.Fatalf("explicit local preference not respected: %v %v", files, e)
	}
}
