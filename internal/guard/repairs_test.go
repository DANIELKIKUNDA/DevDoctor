package guard

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPersonalExclusionsSurvive(t *testing.T) {
	for _, disable := range []bool{true, false} {
		s, root := project(t)
		git(t, root, "init", "-q")
		const original = "# my list\r\n*.tmp\r\n"
		const added = "# mine after activation\n.cursor/hooks.json\n"
		write(t, root, gitExclude, original)
		install(t, s, root, Options{Agents: []string{"codex"}})
		if got := read(t, root, gitExclude); got != original+codexHooks+"\n" {
			t.Fatal(got)
		}
		write(t, root, gitExclude, read(t, root, gitExclude)+added)
		if disable {
			if err := s.Unprotect(context.Background(), root, "codex"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Uninstall(context.Background(), root); err != nil {
			t.Fatal(err)
		}
		if got := read(t, root, gitExclude); got != original+added {
			t.Fatalf("personal exclusions altered: %q", got)
		}
	}
}

func TestMissingGitExclude(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	path := filepath.Join(root, gitExclude)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	install(t, s, root, Options{Agents: []string{"codex", "cursor"}})
	for _, name := range []string{codexHooks, cursorHooks} {
		git(t, root, "check-ignore", name)
	}
	if _, err := s.Uninstall(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created exclusion file not removed", err)
	}
}

func TestQuickGitMatchesDetails(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	install(t, s, root, Options{Commits: true})
	e, err := s.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		_, quick := s.Quick(e)
		state := states(t, s, root)["git"].State
		if quick != want || quick != (state == "active" || state == "verified") {
			t.Fatalf("quick=%t detail=%s want=%t", quick, state, want)
		}
	}
	check(true)
	const hook = ".git/hooks/pre-commit"
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, hook), 0644); err != nil {
			t.Fatal(err)
		}
		check(false)
		if err := os.Chmod(filepath.Join(root, hook), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, root, hook, "#!/bin/sh\n"+hookMarker+"\nexit 0\n")
	check(false)
}

func TestNewProjectCannotAcceptConcurrentViolation(t *testing.T) {
	s, root := project(t)
	write(t, root, "domain/fee.go", bad)
	install(t, s, root, Options{NewProject: true})
	r := run(t, s, root, Red)
	if r.Known != 0 || len(r.Issues) != 1 {
		t.Fatal(r)
	}
}
