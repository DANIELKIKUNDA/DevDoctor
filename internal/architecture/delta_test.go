package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const deltaPolicy = `version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
  infrastructure:
    paths: ["src/infrastructure/**"]
rules:
  domain:
    deny: ["application", "infrastructure"]
    deny_python_sql: true
  application:
    deny: ["infrastructure"]
    deny_python_sql: true
`

func gitTest(t *testing.T, root string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = root
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func deltaFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/model.py":         "name='domain'\n",
		"src/application/use_case.py": "from infrastructure import db\nquery='SELECT id FROM students'\n",
		"src/infrastructure/db.py":    "name='postgres'\n",
	})
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	return root, gitTest(t, root, "rev-parse", "HEAD"), fmt.Sprintf("%x", sha256.Sum256([]byte(deltaPolicy)))
}
func TestPinnedDeltaOldNewResolved(t *testing.T) {
	root, base, digest := deltaFixture(t)
	run := func() DeltaReport {
		t.Helper()
		d, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := run()
	if len(d.Existing) != 2 || len(d.New) != 0 || d.Base != base || d.Head != base {
		t.Fatalf("%+v", d)
	}
	writeFixture(t, root, map[string]string{"src/application/use_case.py": "# comment moves lines\n\nfrom infrastructure import db\nquery='SELECT id FROM students'\n"})
	d = run()
	if len(d.Existing) != 2 || len(d.New) != 0 {
		t.Fatalf("line shift: %+v", d)
	}
	writeFixture(t, root, map[string]string{"src/application/use_case.py": "from infrastructure import db\nquery='DELETE FROM students'\n"})
	d = run()
	if len(d.New) != 1 || len(d.Resolved) != 1 || len(d.Existing) != 1 || d.New[0].Code != "ARCH_SQL_FORBIDDEN" {
		t.Fatalf("replaced SQL: %+v", d)
	}
	writeFixture(t, root, map[string]string{"src/application/use_case.py": "from infrastructure import db\nquery='SELECT id FROM students'; query2='SELECT id FROM students'\n", "src/domain/probe.py": "from infrastructure import db\n"})
	d = run()
	if len(d.New) != 2 || len(d.Existing) != 2 {
		t.Fatalf("extra occurrence/untracked source: %+v", d)
	}
	writeFixture(t, root, map[string]string{"src/application/use_case.py": "name='clean'\n", "src/domain/probe.py": "name='clean'\n"})
	d = run()
	if len(d.New) != 0 || len(d.Resolved) != 2 {
		t.Fatalf("fixed: %+v", d)
	}
}
func TestPinnedDeltaRejectsWeakenedPolicyAndMissingHistory(t *testing.T) {
	root, base, digest := deltaFixture(t)
	weak := strings.ReplaceAll(deltaPolicy, "deny_python_sql: true", "deny_python_sql: false")
	if _, err := PinnedDelta(context.Background(), root, base, []byte(weak), digest); err == nil {
		t.Fatal("tampered policy accepted")
	}
	if _, err := PinnedDelta(context.Background(), root, "HEAD", []byte(deltaPolicy), digest); err == nil {
		t.Fatal("mutable base accepted")
	}
	if _, err := PinnedDelta(context.Background(), root, strings.Repeat("0", 40), []byte(deltaPolicy), digest); err == nil {
		t.Fatal("missing base accepted")
	}
	writeFixture(t, root, map[string]string{"src/application/use_case.py": "def broken(:\n"})
	if _, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest); err == nil {
		t.Fatal("broken source passed")
	}
}
func TestPinnedDeltaRejectsCoverageLoss(t *testing.T) {
	root, base, digest := deltaFixture(t)
	if err := os.Remove(filepath.Join(root, "src/domain/model.py")); err != nil {
		t.Fatal(err)
	}
	d, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest)
	if err != nil || len(d.New) != 1 || d.New[0].Code != "ARCH_EMPTY_COVERAGE" {
		t.Fatalf("%+v %v", d, err)
	}
}
func TestPinnedDeltaRejectsExportIgnore(t *testing.T) {
	root, _, digest := deltaFixture(t)
	writeFixture(t, root, map[string]string{".gitattributes": "src/application/use_case.py export-ignore\n"})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "ignore")
	base := gitTest(t, root, "rev-parse", "HEAD")
	if _, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest); err == nil || !strings.Contains(err.Error(), "archive omitted") {
		t.Fatalf("expected omitted source rejection: %v", err)
	}
}

func TestPinnedDeltaRejectsSymlinkedCurrentDirectory(t *testing.T) {
	root, base, digest := deltaFixture(t)
	outside := t.TempDir()
	writeFixture(t, outside, map[string]string{"hidden.py": "import infrastructure\n"})
	if err := os.Symlink(outside, filepath.Join(root, "src/domain/hidden")); err != nil {
		t.Skipf("OS does not permit symlinks: %v", err)
	}
	if _, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink rejection: %v", err)
	}
}

func TestDeltaDiagnosticDoesNotExposeRawCause(t *testing.T) {
	err := deltaStage("baseline_analysis", "ARCH_BASE_ANALYSIS_FAILED", "Source analysis failed.", fmt.Errorf("raw password=DO_NOT_EXPOSE"))
	d := DeltaDiagnostic(err)
	if strings.Contains(fmt.Sprintf("%+v", d), "DO_NOT_EXPOSE") || d.Stage != "baseline_analysis" || d.Code != "ARCH_BASE_ANALYSIS_FAILED" {
		t.Fatalf("unsafe or missing diagnostic: %+v", d)
	}
	err = deltaStage("baseline_analysis", "fallback", "fallback reason", diagnostic("ARCH_PYTHON_SYNTAX", "Invalid syntax.", "src/bad.py", fmt.Errorf("private raw output")))
	d = DeltaDiagnostic(err)
	if d.Stage != "baseline_analysis" || d.Code != "ARCH_PYTHON_SYNTAX" || d.File != "src/bad.py" {
		t.Fatalf("lost diagnostic: %+v", d)
	}
}
