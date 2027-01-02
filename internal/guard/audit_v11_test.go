package guard

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

const pythonPolicy = "version: 1\nrequire_coverage: true\nrecursive_patterns: true\npython_roots: [\".\"]\ngroups:\n  project:\n    paths: [\"**\"]\nrules:\n  project:\n    deny_cycles: true\n"

func pythonProject(t *testing.T, files map[string]string) (Store, string) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		if _, err := exec.LookPath("python"); err != nil {
			t.Skip("Python required")
		}
	}
	s, _ := project(t)
	root, err := Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		write(t, root, name, text)
	}
	return s, root
}

func activate(t *testing.T, s Store, root, policy string) {
	t.Helper()
	if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: policy}, Options{}); err != nil {
		t.Fatal(err)
	}
}

// Audit 2027-01-01: one old file stopped the activation of a whole project, and
// a file broken later hid the faults of the others.
func TestActivationWithAnUnreadableFile(t *testing.T) {
	s, root := pythonProject(t, map[string]string{"old.py": "print 'two'\n", "a.py": "x = 1\n", "b.py": "from a import x\n"})
	activate(t, s, root, pythonPolicy)
	if r := run(t, s, root, Orange); r.Unreadable != 1 || len(r.Issues) != 1 || r.Issues[0].Code != "SOURCES_UNREADABLE" {
		t.Fatal("an unchecked file must be said, never shown as green", r)
	}
	write(t, root, "a.py", "from b import x\n")
	write(t, root, "c.py", "def (:\n")
	r := run(t, s, root, Red)
	seen := map[string]bool{}
	for _, i := range r.Issues {
		seen[i.Code+" "+i.File] = true
	}
	for _, want := range []string{"ARCH_FILE_CYCLE a.py", "ARCH_FILE_CYCLE b.py", "ARCH_SOURCE_UNREADABLE c.py"} {
		if !seen[want] {
			t.Fatal("hidden:", want, seen)
		}
	}
}

// A single wrong import among many correct files must be named, alone.
func TestLargeLoopNamesItsCause(t *testing.T) {
	files := map[string]string{"m0.py": "x = 1\n"}
	for i := 1; i < 12; i++ {
		files[fmt.Sprintf("m%d.py", i)] = fmt.Sprintf("from m%d import x\n", i-1)
	}
	s, root := pythonProject(t, files)
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "clean")
	activate(t, s, root, pythonPolicy)
	run(t, s, root, Green)
	write(t, root, "m0.py", "from m11 import x\n")
	r := run(t, s, root, Red)
	if len(r.Issues) != 1 || r.Issues[0].File != "m0.py" || !strings.Contains(r.Issues[0].Title, "12") {
		t.Fatal(r.Issues)
	}
}

func cycle(from, to string) architecture.Finding {
	return architecture.Finding{Code: "ARCH_FILE_CYCLE", Severity: "error", File: from, Target: to, Import: to, Line: 1}
}

func named(list []architecture.Finding) string {
	var out []string
	for _, f := range list {
		out = append(out, f.Code[5:9]+" "+f.File+">"+f.Target)
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

func TestClosingNeverHidesALoop(t *testing.T) {
	ring := func(prefix string, n int) []architecture.Finding {
		var out []architecture.Finding
		for i := range n {
			out = append(out, cycle(fmt.Sprint(prefix, i), fmt.Sprint(prefix, (i+1)%n)))
		}
		return out
	}
	ctx := context.WithValue(context.Background(), changedKey{}, changed(func(context.Context) map[string]bool { return map[string]bool{"a3": true} }))
	small := ring("a", 3)
	if got, _ := closing(ctx, "", small, small); len(got) != 3 {
		t.Fatal("a small loop is shown whole", named(got))
	}
	big := ring("a", 9)
	if got, loops := closing(ctx, "", big, slices.Clone(big)); named(got) != "FILE a3>a4" || loops[place(got[0])].files != 9 {
		t.Fatal(named(got))
	}
	// Two separate loops: the second one, with no changed file, stays visible.
	both := append(ring("a", 9), ring("b", 9)...)
	got, _ := closing(ctx, "", both, slices.Clone(both))
	if text := named(got); !strings.Contains(text, "a3>a4") || !strings.Contains(text, ">b") {
		t.Fatal("a loop disappeared:", text)
	}
	// A forbidden link that alone closes a loop is one mistake, shown once...
	forbidden := architecture.Finding{Code: "ARCH_DEPENDENCY_FORBIDDEN", Severity: "error", File: "a0", Target: "a1", Import: "a1"}
	got, _ = closing(ctx, "", small, append(slices.Clone(small), forbidden))
	if named(got) != "DEPE a0>a1" {
		t.Fatal(named(got))
	}
	// ...but a loop that remains without it is still shown.
	more := append(slices.Clone(small), cycle("a1", "a2"), cycle("a2", "a1"))
	got, _ = closing(ctx, "", more, append(slices.Clone(more), forbidden))
	if !strings.Contains(named(got), "FILE a1>a2") || !strings.Contains(named(got), "FILE a2>a1") {
		t.Fatal(named(got))
	}
}
