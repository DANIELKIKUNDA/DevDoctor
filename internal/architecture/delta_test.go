package architecture

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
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
func TestPinnedDeltaUsesRawSourceDespiteExportAttributes(t *testing.T) {
	root, _, digest := deltaFixture(t)
	writeFixture(t, root, map[string]string{
		".gitattributes":      "src/application/use_case.py export-ignore\nsrc/domain/model.py export-subst\n",
		"src/domain/model.py": "# $Format:%H$\nquery='SELECT id FROM students'\n",
	})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "ignore")
	base := gitTest(t, root, "rev-parse", "HEAD")
	// Direct Git blobs bypass export-ignore/export-subst instead of
	// failing on a transformed archive. Both source findings still exist
	// in the verified baseline, and a subsequent SQL change is detected.
	d, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest)
	if err != nil || len(d.Existing) != 3 || len(d.New) != 0 || d.Baseline.CheckedFiles != 3 {
		t.Fatalf("raw source not preserved: %+v %v", d, err)
	}
	writeFixture(t, root, map[string]string{"src/application/use_case.py": "from infrastructure import db\nquery='DELETE FROM students'\n"})
	d, err = PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest)
	if err != nil || len(d.New) != 1 || len(d.Resolved) != 1 {
		t.Fatalf("attribute suppressed a source change: %+v %v", d, err)
	}
}
func TestGoModuleFullArchiveStillRejectsOmittedSource(t *testing.T) {
	root, _, digest := deltaFixture(t)
	writeFixture(t, root, map[string]string{"go.mod": "module example.invalid/fixture\ngo 1.23\n", ".gitattributes": "src/application/use_case.py export-ignore\n"})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "go")
	base := gitTest(t, root, "rev-parse", "HEAD")
	if _, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest); err == nil || !strings.Contains(err.Error(), "archive omitted") {
		t.Fatalf("expected omitted Go project source rejection: %v", err)
	}
}
func TestVerifiedBaselineProjectionKeepsDataImportPaths(t *testing.T) {
	root, _, _ := deltaFixture(t)
	writeFixture(t, root, map[string]string{"src/infrastructure/data.json": "{\"data\":true}", "media/model.bin": strings.Repeat("asset", 1000)})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "data")
	base := gitTest(t, root, "rev-parse", "HEAD")
	dst := t.TempDir()
	verified, err := materializeVerifiedBaseline(context.Background(), root, base, dst)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"src/infrastructure/data.json", "media/model.bin"} {
		info, e := os.Stat(filepath.Join(dst, filepath.FromSlash(name)))
		if e != nil || !info.Mode().IsRegular() || info.Size() != 0 {
			t.Fatalf("non-source %s not projected as regular placeholder: %v %v", name, info, e)
		}
	}
	if target := jsContextTarget(dst, "src/infrastructure/data.json"); target != "src/infrastructure/data.json" {
		t.Fatalf("explicit data import path changed: %s", target)
	}
	source := "src/domain/model.py"
	raw, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(source)))
	sum := sha256.Sum256(raw)
	if err != nil || !bytes.Equal(verified[source], sum[:]) || string(raw) != "name='domain'\n" {
		t.Fatalf("source bytes not preserved: %q %v", raw, err)
	}
}
func TestBaselineProjectionRejectsInvalidTreeEntries(t *testing.T) {
	id := strings.Repeat("1", 40)
	makeEntry := func(mode, kind, size, path string) string {
		return fmt.Sprintf("%s %s %s %s\t%s\x00", mode, kind, id, size, path)
	}
	for _, raw := range []string{
		makeEntry("100644", "blob", "1", "../outside.py"),
		makeEntry("120000", "blob", "1", "link"),
		makeEntry("160000", "commit", "-", "submodule"),
		makeEntry("100644", "blob", "1", "data.py") + makeEntry("100644", "blob", "1", "DATA.py"),
		makeEntry("100644", "blob", "1", "CON.py"),
		makeEntry("100644", "blob", "1", "dir/child.py"),
		makeEntry("100644", "blob", "536870913", "large.bin"),
		makeEntry("100644", "blob", "1", "source.py") + "bad",
	} {
		if _, err := parseTreeEntries([]byte(raw)); err == nil {
			t.Errorf("invalid tree accepted: %q", raw)
		}
	}
}
func TestReadVerifiedBlobRejectsCorruption(t *testing.T) {
	contents := "hello"
	raw := fmt.Sprintf("blob %d\x00%s", len(contents), contents)
	id := fmt.Sprintf("%x", sha1.Sum([]byte(raw)))
	entry := baselineTreeEntry{name: "source.py", oid: id, size: int64(len(contents))}
	header := id + " blob 5\n"
	var dst bytes.Buffer
	sum, err := readVerifiedBlob(bufio.NewReader(strings.NewReader(header+contents+"\n")), &dst, entry)
	expected := sha256.Sum256([]byte(contents))
	if err != nil || dst.String() != contents || !bytes.Equal(sum, expected[:]) {
		t.Fatalf("valid object rejected: %v", err)
	}
	for _, stream := range []string{header + "HELLO\n", header + "hell\n", header + contents + "x", id + " tree 5\n" + contents + "\n", id + " blob 4\n" + contents + "\n", strings.Repeat("2", 40) + " blob 5\n" + contents + "\n"} {
		if _, err := readVerifiedBlob(bufio.NewReader(strings.NewReader(stream)), &bytes.Buffer{}, entry); err == nil {
			t.Errorf("invalid object accepted: %q", stream)
		}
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

// Opt-in benchmark on an isolated repository snapshot, comparing only the
// verified baseline materialization stage. Does not change the repository.
func BenchmarkBaselineProjection(b *testing.B) {
	root := os.Getenv("DEVDOCTOR_BENCH_BASELINE_ROOT")
	if root == "" {
		b.Skip("set DEVDOCTOR_BENCH_BASELINE_ROOT to an isolated snapshot")
	}
	base, err := gitOutput(context.Background(), root, "rev-parse", "HEAD")
	if err != nil {
		b.Fatal(err)
	}
	base = strings.TrimSpace(base)
	for _, item := range []struct {
		name string
		run  func(string) error
	}{
		{"archive_then_verify", func(dst string) error {
			if err := materializeTree(context.Background(), root, base, dst); err != nil {
				return err
			}
			return verifyTree(context.Background(), root, base, dst)
		}},
		{"projected_verified_blobs", func(dst string) error {
			verified, err := materializeVerifiedBaseline(context.Background(), root, base, dst)
			if err == nil && verified == nil {
				return fmt.Errorf("snapshot has a root Go module; projection not used")
			}
			return err
		}},
	} {
		b.Run(item.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				dst, err := os.MkdirTemp("", "dd-bench-baseline-")
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				err = item.run(dst)
				b.StopTimer()
				cleanup := os.RemoveAll(dst)
				if err != nil {
					b.Fatal(err)
				}
				if cleanup != nil {
					b.Fatal(cleanup)
				}
			}
		})
	}
}

func TestVerifiedBaselineSupportsSHA256GitBlobs(t *testing.T) {
	contents := "name='domain'\n"
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("blob %d\x00%s", len(contents), contents))))
	entry := baselineTreeEntry{name: "source.py", oid: id, size: int64(len(contents))}
	stream := fmt.Sprintf("%s blob %d\n%s\n", id, len(contents), contents)
	var dst bytes.Buffer
	digest, err := readVerifiedBlob(bufio.NewReader(strings.NewReader(stream)), &dst, entry)
	want := sha256.Sum256([]byte(contents))
	if err != nil || !bytes.Equal(digest, want[:]) || dst.String() != contents {
		t.Fatalf("SHA-256 source object verification failed: %v", err)
	}
}
