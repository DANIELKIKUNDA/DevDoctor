package guard

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const goPolicy = "version: 1\nrequire_coverage: true\nrecursive_patterns: true\ngroups:\n  domain:\n    paths: [\"domain/**\"]\n  infra:\n    paths: [\"infra/**\"]\nrules:\n  domain:\n    deny: [\"infra\"]\n"

// Go needs no external tool, so these tests run everywhere.
func project(t *testing.T) (Store, string) {
	t.Helper()
	root, err := Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "go.mod", "module example.org/shop\n\ngo 1.23\n")
	write(t, root, "infra/db.go", "package infra\n\nvar DB = 1\n")
	write(t, root, "domain/fee.go", "package domain\n\nvar Fee = 60\n")
	return Store{filepath.Join(t.TempDir(), "Projects")}, root
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func run(t *testing.T, s Store, root, state string) Result {
	t.Helper()
	_, r, err := s.Run(context.Background(), root)
	if err != nil || r.State != state {
		t.Fatalf("want %s, got %s %v %+v", state, r.State, err, r.Issues)
	}
	return r
}

const bad = "package domain\n\nimport \"example.org/shop/infra\"\n\nvar Fee = infra.DB\n"

func TestOnlyNewProblemsBlock(t *testing.T) {
	s, root := project(t)
	write(t, root, "domain/old.go", strings.Replace(bad, "Fee", "Old", 1))
	if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{}); err != nil {
		t.Fatal(err)
	}
	if r := run(t, s, root, Green); r.Known != 1 {
		t.Fatal(r)
	}
	// Moving an accepted problem down the file does not make it new.
	write(t, root, "domain/old.go", "// note\n\n"+strings.Replace(bad, "Fee", "Old", 1))
	run(t, s, root, Green)
	write(t, root, "domain/fee.go", bad)
	r := run(t, s, filepath.Join(root, "domain"), Red)
	if len(r.Issues) != 1 || r.Issues[0].File != "domain/fee.go" || r.Issues[0].Line != 3 || !strings.Contains(r.Prompt(false), "domain/fee.go:3") {
		t.Fatal(r.Issues)
	}
	if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{}); err == nil {
		t.Fatal("a second setup would accept the new problem")
	}
	write(t, root, "domain/fee.go", "package domain\n\nvar Fee = 60\n")
	run(t, s, root, Green)
	write(t, root, "domain/fee.go", bad)
	if err := s.Rebaseline(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	run(t, s, root, Green)
}

func TestAssistantCannotRelaxTheRules(t *testing.T) {
	s, root := project(t)
	if _, err := s.Setup(context.Background(), root, Config{Lang: "en", Policy: goPolicy}, Options{}); err != nil {
		t.Fatal(err)
	}
	approved := read(t, root, ConfigFile)
	write(t, root, "domain/fee.go", bad)
	write(t, root, ConfigFile, strings.Replace(approved, `deny: [\"infra\"]`, `deny: []`, 1))
	if r := run(t, s, root, Red); r.Issues[0].Code != "RULES_CHANGED" || r.Issues[1].Code != "ARCH_DEPENDENCY_FORBIDDEN" {
		t.Fatal(r.Issues)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(ConfigFile))); err != nil {
		t.Fatal(err)
	}
	run(t, s, root, Red)
	if err := s.Restore(root); err != nil || read(t, root, ConfigFile) != approved {
		t.Fatal(err)
	}
	if r := run(t, s, root, Red); len(r.Issues) != 1 {
		t.Fatal(r.Issues)
	}
}

func TestPullRequestUsesTargetRules(t *testing.T) {
	s, root := project(t)
	if _, err := s.Setup(context.Background(), root, Config{Lang: "en", Policy: goPolicy}, Options{}); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	base := strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
	write(t, root, "domain/fee.go", bad)
	write(t, root, ConfigFile, strings.Replace(read(t, root, ConfigFile), `deny: [\"infra\"]`, `deny: []`, 1))
	r, err := RunCI(context.Background(), root, base)
	if err != nil || r.State != Red || len(r.Issues) != 2 {
		t.Fatal(err, r)
	}
	for _, ref := range []string{"absent", "--help", "a b", "HEAD:x"} {
		if _, err := RunCI(context.Background(), root, ref); err == nil {
			t.Fatal("accepted reference", ref)
		}
	}
}

func TestInstallKeepsExistingFilesAndUninstallRestoresThem(t *testing.T) {
	s, root := project(t)
	write(t, root, "AGENTS.md", "# My rules\n\nSpeak French.\n")
	write(t, root, localHooks, `{"model":"x","hooks":{"Stop":[{"hooks":[{"type":"command","command":"mine"}]}],"Other":[]}}`)
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "before")
	steps, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{Assistants: true, Commits: true, GitHub: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if !step.Done {
			t.Error(step)
		}
	}
	// A second run must not duplicate anything.
	s.integrate(context.Background(), root, Options{Assistants: true, Commits: true, GitHub: true})
	guide := read(t, root, "AGENTS.md")
	if !strings.HasPrefix(guide, "# My rules\n\nSpeak French.\n") || strings.Count(guide, blockStart) != 1 || !strings.Contains(guide, "sans attendre") {
		t.Fatal(guide)
	}
	var settings map[string]any
	if json.Unmarshal([]byte(read(t, root, localHooks)), &settings) != nil || settings["model"] != "x" || strings.Count(read(t, root, localHooks), "agent-hook") != 1 || !strings.Contains(read(t, root, localHooks), "mine") {
		t.Fatal(settings)
	}
	for _, folder := range skillFolders {
		if text := read(t, root, folder+"/SKILL.md"); !strings.HasPrefix(text, "---\nname: devdoctor\ndescription: ") {
			t.Fatal(text[:60])
		}
	}
	if !strings.Contains(read(t, root, workflow), "openssl pkeyutl -verify") {
		t.Fatal("workflow")
	}
	if kept, err := s.Uninstall(context.Background(), root); err != nil || len(kept) > 0 {
		t.Fatal(kept, err)
	}
	if status := git(t, root, "status", "--porcelain", "--untracked-files=all", "--", ".", ":!"+localHooks); status != "" {
		t.Fatal("files left behind:\n", status)
	}
	if text := read(t, root, localHooks); strings.Contains(text, "agent-hook") || !strings.Contains(text, "mine") {
		t.Fatal(text)
	}
	if _, err := s.Load(root); !errors.Is(err, ErrNotConfigured) {
		t.Fatal(err)
	}
}

func TestForeignHookAndLinksAreLeftAlone(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	write(t, root, ".git/hooks/pre-commit", "#!/bin/sh\necho mine\n")
	target := filepath.Join(t.TempDir(), "outside.md")
	write(t, filepath.Dir(target), "outside.md", "private")
	linked := os.Symlink(target, filepath.Join(root, "AGENTS.md")) == nil
	steps, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{Assistants: true, Commits: true})
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for _, step := range steps {
		if !step.Done {
			failed++
		}
	}
	if want := map[bool]int{true: 2, false: 1}[linked]; failed != want || read(t, root, ".git/hooks/pre-commit") != "#!/bin/sh\necho mine\n" || read(t, filepath.Dir(target), "outside.md") != "private" {
		t.Fatal(failed, steps)
	}
}

func TestSharedRulesAreMarkedUnverified(t *testing.T) {
	s, root := project(t)
	if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{}); err != nil {
		t.Fatal(err)
	}
	other := Store{filepath.Join(t.TempDir(), "Projects")}
	if r := run(t, other, root, Orange); !r.Unverified || len(r.Issues) != 1 || r.Issues[0].Code != "RULES_UNVERIFIED" {
		t.Fatal(r)
	}
	empty := t.TempDir()
	if _, _, err := other.Run(context.Background(), empty); !errors.Is(err, ErrNotConfigured) {
		t.Fatal(err)
	}
}
