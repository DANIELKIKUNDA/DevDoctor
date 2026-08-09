package change

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("git %v: %s", args, b)
	}
}
func TestAnalyzeDetectsSensitiveAndWeakening(t *testing.T) {
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("git absent")
	}
	d := t.TempDir()
	gitRun(t, d, "init", "-q")
	gitRun(t, d, "config", "user.email", "x@y.z")
	gitRun(t, d, "config", "user.name", "x")
	if e := os.MkdirAll(filepath.Join(d, "tests"), 0o755); e != nil {
		t.Fatal(e)
	}
	_ = os.WriteFile(filepath.Join(d, "tests", "a.spec.ts"), []byte("it('x',()=>{})\n"), 0o600)
	_ = os.WriteFile(filepath.Join(d, "package.json"), []byte("{}\n"), 0o600)
	gitRun(t, d, "add", ".")
	gitRun(t, d, "commit", "-qm", "base")
	baseOut, _ := exec.Command("git", "-C", d, "rev-parse", "HEAD").Output()
	base := strings.TrimSpace(string(baseOut))
	_ = os.WriteFile(filepath.Join(d, "tests", "a.spec.ts"), []byte("it.skip('x',()=>{})\n"), 0o600)
	_ = os.WriteFile(filepath.Join(d, "package.json"), []byte("{\"dependencies\":{}}\n"), 0o600)
	r, e := Analyze(context.Background(), d, base, []string{"tests/**"})
	if e != nil {
		t.Fatal(e)
	}
	if r.ChangedCount != 2 {
		t.Fatalf("%+v", r)
	}
	foundWeak, foundDep, foundScope := false, false, false
	for _, f := range r.Findings {
		if strings.Contains(f.Code, "DISABLED") {
			foundWeak = true
		}
		if f.Code == "GIT_SENSITIVE_DEPENDENCY" {
			foundDep = true
		}
		if f.Code == "GIT_OUT_OF_SCOPE" {
			foundScope = true
		}
	}
	if !foundWeak || !foundDep || !foundScope {
		t.Fatalf("weak=%v dep=%v scope=%v findings=%+v os=%s", foundWeak, foundDep, foundScope, r.Findings, runtime.GOOS)
	}
}

func TestAnalyzeIncludesUntrackedFilesAndWeakening(t *testing.T) {
	d := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = d
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.name", "DevDoctor Test")
	runGit("config", "user.email", "devdoctor@example.invalid")
	if err := os.WriteFile(filepath.Join(d, "README.md"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-q", "-m", "baseline")
	if err := os.MkdirAll(filepath.Join(d, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "tests", "new.spec.ts"), []byte("it.skip('disabled', () => {});\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r, err := Analyze(context.Background(), d, "HEAD", nil)
	if err != nil {
		t.Fatal(err)
	}
	foundFile, foundWeakening := false, false
	for _, c := range r.Changes {
		if c.Path == "tests/new.spec.ts" && c.Status == "A" {
			foundFile = true
		}
	}
	for _, f := range r.Findings {
		if f.Path == "tests/new.spec.ts" && f.Code == "GIT_TEST_OR_RULE_DISABLED" {
			foundWeakening = true
		}
	}
	if !foundFile || !foundWeakening {
		t.Fatalf("untracked change not fully analyzed: changes=%+v findings=%+v", r.Changes, r.Findings)
	}
}

func TestAnalyzeDoesNotTreatFixtureStringInsideGoTestAsDisabledTest(t *testing.T) {
	d := t.TempDir()
	gitRun(t, d, "init", "-q")
	gitRun(t, d, "config", "user.email", "x@y.z")
	gitRun(t, d, "config", "user.name", "x")
	if err := os.WriteFile(filepath.Join(d, "change_test.go"), []byte("package x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, d, "add", ".")
	gitRun(t, d, "commit", "-qm", "base")
	content := `package x

func TestFixture(t *testing.T) {
    fixture := "it.skip('disabled', () => {})"
    _ = fixture
}
`
	if err := os.WriteFile(filepath.Join(d, "change_test.go"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(context.Background(), d, "HEAD", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Findings {
		if f.Code == "GIT_TEST_OR_RULE_DISABLED" {
			t.Fatalf("fixture string produced a false positive: %+v", f)
		}
	}
}
