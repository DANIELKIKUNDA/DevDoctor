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
