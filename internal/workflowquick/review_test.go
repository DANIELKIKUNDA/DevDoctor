package workflowquick

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPartialCoverageOnlyBlocksChangedSources(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %s %v", args, b, e)
		}
		return string(b)
	}
	write := func(name, data string) {
		t.Helper()
		p := filepath.Join(root, name)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	git("init", "-q")
	git("config", "user.name", "test")
	git("config", "user.email", "test@example.invalid")
	// The test fixture uses exact LF bytes. Global Git configuration is
	// intentionally excluded from DevDoctor Git subprocesses.
	git("config", "core.autocrlf", "false")
	write("src/domain/x.py", "def foo(): return 1\n")
	write("src/domain/y.py", "def bar(): return 2\n")
	write("src/x.css", "body {}\n")
	write("tests/t.py", "# test\n")
	git("add", ".")
	git("commit", "-qm", "base")
	base := git("rev-parse", "HEAD")[:40]
	policy := []byte("version: 1\nrequire_coverage: true\npython_roots: [src]\ngroups:\n  domain:\n    paths: [src/domain/**]\nrules:\n  domain:\n    deny_imports: [sqlalchemy]\n")
	digest := fmt.Sprintf("%x", sha256.Sum256(policy))
	check := func(want int) {
		t.Helper()
		r, e := Review(context.Background(), root, base, policy, digest)
		if e != nil || r.ExitCode() != want {
			t.Errorf("want %d; got %+v %v", want, r, e)
		}
		if r.Architecture != nil && r.Architecture.Inventory.ScopeStatus != "partial" {
			t.Errorf("partial inventory hidden")
		}
	}
	check(0)
	write("src/domain/x.py", "import sqlalchemy\n")
	check(10)
	write("src/domain/x.py", "def foo(): return 3\n")
	check(0)
	write("src/x.css", "body { color:red }\n")
	check(14)
	git("checkout", "--", "src/x.css")
	check(0)
	// The staged change and an opposite unstaged change cancel out in
	// git diff BASE but must still be inventoried independently.
	write("src/x.css", "body { color:blue }\n")
	git("add", "src/x.css")
	write("src/x.css", "body {}\n")
	check(14)
	git("reset", "--hard", "HEAD")
	check(0)
	write("tests/t.py", "# updated\n")
	check(14)
	git("checkout", "--", "tests/t.py")
	check(0)
	write("src/new.css", "body {}\n")
	check(14)
	if e := os.Remove(filepath.Join(root, "src/new.css")); e != nil {
		t.Fatal(e)
	}
	check(0)
	git("mv", "tests/t.py", "tests/t2.py")
	check(14)
	git("reset", "--hard", "HEAD")
	check(0)
	git("rm", "tests/t.py")
	check(14)
	git("rm", "src/x.css")
	r, e := Review(context.Background(), root, base, policy, digest)
	if e != nil || r.ExitCode() != 14 || r.Reason != "baseline_partial_coverage_changed" || r.Architecture == nil || r.Architecture.Inventory.ScopeStatus != "complete" {
		t.Fatalf("deleted last uncovered source: %+v %v", r, e)
	}
	git("reset", "--hard", "HEAD")
	// Explicitly strict scope remains blocking, even for unchanged gaps.
	strict := append(append([]byte{}, policy...), []byte("coverage_scope: [src/**]\n")...)
	strictDigest := fmt.Sprintf("%x", sha256.Sum256(strict))
	r, e = Review(context.Background(), root, base, strict, strictDigest)
	if e != nil || r.ExitCode() == 0 {
		t.Fatalf("strict coverage relaxed: %+v %v", r, e)
	}
}
