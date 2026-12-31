package guard

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

var everything = Options{Assistants: true, Commits: true, GitHub: true}

func setup(t *testing.T, s Store, root string, o Options) []Step {
	t.Helper()
	steps, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, o)
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

func uninstall(t *testing.T, s Store, root string, want ...string) {
	t.Helper()
	kept, err := s.Uninstall(context.Background(), root)
	slices.Sort(kept)
	slices.Sort(want)
	if err != nil || !slices.Equal(kept, want) {
		t.Fatal("kept:", kept, "want:", want, err)
	}
}

// snapshot reads every file, Git's own data aside.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(name string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, name)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			out[rel+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(name)
		out[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, before, after map[string]string) {
	t.Helper()
	for name, text := range before {
		if got, ok := after[name]; !ok || got != text {
			t.Errorf("%s changed: %q -> %q (%v)", name, text, got, ok)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("left behind: %s", name)
		}
	}
}

// Every file that DevDoctor may touch exists before, with unusual contents.
func TestUninstallRestoresEveryOriginalByte(t *testing.T) {
	for _, options := range []Options{{}, everything} {
		s, root := project(t)
		git(t, root, "init", "-q")
		for name, text := range map[string]string{
			"AGENTS.md":                         "# Mine   \r\n\r\nno final newline",
			"CLAUDE.md":                         "\n\n  text\n\n\n",
			".github/copilot-instructions.md":   "",
			".devdoctor/.gitignore":             "private/\n",
			localHooks:                          "{ \"big\": 12345678901234567890, \"html\": \"<b>&\", \"hooks\": { \"Stop\": [] } }",
			".claude/skills/devdoctor/SKILL.md": "personal skill\n",
			".claude/skills/devdoctor/references/mine.md": "mine\n",
			".github/workflows/devdoctor.yml":             "name: mine\n",
			".github/workflows/other.yml":                 "name: other\n",
		} {
			write(t, root, name, text)
		}
		if err := os.MkdirAll(filepath.Join(root, ".agents", "skills"), 0755); err != nil {
			t.Fatal(err)
		}
		exclude := read(t, root, gitExclude)
		before := snapshot(t, root)
		setup(t, s, root, options)
		if text := read(t, root, ".claude/skills/devdoctor/SKILL.md"); text != "personal skill\n" {
			t.Fatal("personal skill replaced")
		}
		if _, err := os.Stat(filepath.Join(root, ".claude/skills/devdoctor/references/results.md")); err == nil {
			t.Fatal("files mixed with a personal skill")
		}
		if text := read(t, root, ".github/workflows/devdoctor.yml"); text != "name: mine\n" {
			t.Fatal("personal workflow replaced")
		}
		if text := read(t, root, ".devdoctor/.gitignore"); !strings.HasPrefix(text, "private/\n") || !strings.Contains(text, "run.sh") {
			t.Fatal(text)
		}
		if options.Assistants && !strings.Contains(read(t, root, localHooks), "12345678901234567890") {
			t.Fatal("number changed")
		}
		uninstall(t, s, root)
		same(t, before, snapshot(t, root))
		if read(t, root, gitExclude) != exclude {
			t.Fatal("exclude file")
		}
	}
}

func TestUninstallLeavesNothingInACleanProject(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	before := snapshot(t, root)
	setup(t, s, root, everything)
	uninstall(t, s, root)
	same(t, before, snapshot(t, root))
	if _, err := os.Stat(filepath.Join(root, ".git/hooks/pre-commit")); err == nil {
		t.Fatal("hook left behind")
	}
}

func TestLaterPersonalChangesSurvive(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	write(t, root, "AGENTS.md", "# Mine\n")
	setup(t, s, root, everything)
	edit := func(name string, change func(string) string) {
		t.Helper()
		write(t, root, name, change(read(t, root, name)))
	}
	edit("AGENTS.md", func(v string) string {
		return "top\n" + strings.Replace(v, "\n5. ", "\ninside the block\n5. ", 1) + "bottom\n"
	})
	edit("CLAUDE.md", func(v string) string { return v + "\nadded\n" })
	edit(".devdoctor/.gitignore", func(v string) string { return v + "mine\n" })
	edit(".agents/skills/devdoctor/SKILL.md", func(v string) string { return v + "\nmy note\n" })
	edit(".devdoctor/run.sh", func(v string) string { return v + "# mine\n" })
	edit(".git/hooks/pre-commit", func(v string) string { return v + "echo mine\n" })
	edit(".github/workflows/devdoctor.yml", func(v string) string { return v + "# mine\n" })
	edit(localHooks, func(v string) string { return strings.Replace(v, "{", "{\n  \"model\": \"x\",", 1) })
	edited := map[string]string{}
	for _, name := range []string{".agents/skills/devdoctor/SKILL.md", ".devdoctor/run.sh", ".github/workflows/devdoctor.yml"} {
		edited[name] = read(t, root, name)
	}
	// Moving the program again must not erase the changes either.
	in, err := s.installer(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := in.writeRunners("/new/devdoctor"); !errors.Is(err, errForeign) {
		t.Fatal(err)
	}
	hook, err := gitHookPath(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	uninstall(t, s, root, "AGENTS.md", "CLAUDE.md", ".agents/skills/devdoctor/SKILL.md", ".devdoctor/run.sh", ".github/workflows/devdoctor.yml", localHooks, hook)
	for name, text := range edited {
		if read(t, root, name) != text {
			t.Error("changed:", name)
		}
	}
	for name, want := range map[string]string{
		"AGENTS.md":             "top\n# Mine\ninside the block\nbottom\n",
		".git/hooks/pre-commit": "#!/bin/sh\necho mine\n",
	} {
		if got := read(t, root, name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if text := read(t, root, "CLAUDE.md"); strings.TrimSpace(text) != "added" {
		t.Errorf("%q", text)
	}
	if text := read(t, root, ".devdoctor/.gitignore"); text != "mine\n" {
		t.Errorf("%q", text)
	}
	var settings map[string]any
	if json.Unmarshal([]byte(read(t, root, localHooks)), &settings) != nil || len(settings) != 1 || settings["model"] != "x" {
		t.Error(settings)
	}
}

func TestOtherProgramsKeepTheirHooks(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	handler := func(command string, args ...any) map[string]any {
		return map[string]any{"type": "command", "command": command, "args": args}
	}
	foreign := []any{
		map[string]any{"matcher": "x", "hooks": []any{handler("other-tool", "agent-hook"), handler("echo", "mine")}},
		map[string]any{"hooks": []any{handler("other-tool", "--project", root, "guard", "agent-hook")}},
		map[string]any{"hooks": []any{handler("devdoctor", "--project", filepath.Join(root, "other"), "guard", "agent-hook")}},
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": `sh -c "devdoctor guard agent-hook"`}}},
		"unknown shape",
	}
	stops := func() []any {
		var v struct{ Hooks struct{ Stop []any } }
		if err := json.Unmarshal([]byte(read(t, root, localHooks)), &v); err != nil {
			t.Fatal(err)
		}
		return v.Hooks.Stop
	}
	text := func(v any) string { data, _ := json.Marshal(v); return string(data) }
	data, _ := json.Marshal(map[string]any{"hooks": map[string]any{"Stop": foreign, "PreToolUse": foreign}})
	write(t, root, localHooks, string(data))
	setup(t, s, root, everything)
	if got := stops(); len(got) != len(foreign)+1 || text(got[:len(foreign)]) != text(foreign) {
		t.Fatal(text(got))
	}
	// The owner merges our command into the group of another program.
	ours := handler(exe, "--project", root, "guard", "agent-hook")
	data, _ = json.Marshal(map[string]any{"hooks": map[string]any{"Stop": []any{map[string]any{"matcher": "x", "hooks": []any{handler("before"), ours, handler("after")}}}, "PreToolUse": foreign}})
	write(t, root, localHooks, string(data))
	uninstall(t, s, root, localHooks)
	if got, want := text(stops()), text([]any{map[string]any{"matcher": "x", "hooks": []any{handler("before"), handler("after")}}}); got != want {
		t.Fatal(got)
	}
	if !strings.Contains(read(t, root, localHooks), "PreToolUse") {
		t.Fatal("other event removed")
	}
}

// Commit 3841960 had no list of files: only an exact content is a proof.
func TestOlderInstallationIsRecognized(t *testing.T) {
	for _, personal := range []bool{false, true} {
		s, root := project(t)
		git(t, root, "init", "-q")
		before := snapshot(t, root)
		setup(t, s, root, everything)
		exe, _ := os.Executable()
		write(t, root, ".git/hooks/pre-commit", "#!/bin/sh\n"+hookMarker+"\ntool="+shellQuote(filepath.ToSlash(exe))+
			"\nif [ ! -f \"$tool\" ]; then\n  echo \"DevDoctor: programme déplacé, contrôle ignoré. Ouvrez DevDoctor pour le réactiver.\" >&2\n  exit 0\nfi\nexec \"$tool\" --project \"$(git rev-parse --show-toplevel)\" guard git-hook\n")
		e, err := s.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.save(root, Entry{Config: e.Config}); err != nil { // as the older version saved it
			t.Fatal(err)
		}
		if personal {
			write(t, root, ".claude/skills/devdoctor/SKILL.md", "personal\n")
			write(t, root, ".devdoctor/.gitignore", "private/\n")
		}
		uninstall(t, s, root)
		after := snapshot(t, root)
		if personal {
			if after[".claude/skills/devdoctor/SKILL.md"] != "personal\n" || after[".devdoctor/.gitignore"] != "private/\n" {
				t.Fatal("personal files removed", after)
			}
			continue
		}
		same(t, before, after)
	}
}

func TestSharedHooksFolderIsLeftAlone(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	common := t.TempDir()
	git(t, root, "config", "core.hooksPath", filepath.ToSlash(common))
	steps := setup(t, s, root, Options{Commits: true})
	if last := steps[len(steps)-1]; last.Done {
		t.Fatal(steps)
	}
	if files, _ := os.ReadDir(common); len(files) != 0 {
		t.Fatal("a hook was written for every project")
	}
}

func TestRulesAreNeverReplacedAutomatically(t *testing.T) {
	policy := Config{Lang: "en", Policy: goPolicy}
	ctx := context.Background()
	s, root := project(t)
	git(t, root, "init", "-q")
	setup(t, s, root, Options{})
	approved := read(t, root, ConfigFile)
	other := Store{filepath.Join(t.TempDir(), "Projects")}
	refuse := func(why, root string, o Options) {
		t.Helper()
		if _, err := other.Setup(ctx, root, policy, o); !errors.Is(err, ErrRulesExist) {
			t.Fatal(why, err)
		}
		if other.List() != nil && len(other.List()) > 0 {
			t.Fatal(why, "settings saved")
		}
	}
	refuse("rules on the disk", root, Options{})
	refuse("rules on the disk, even for the page", root, Options{Owner: true})
	refuse("folder inside a protected project", filepath.Join(root, "domain"), Options{})
	if read(t, root, ConfigFile) != approved {
		t.Fatal("rules replaced")
	}
	remove := func() {
		t.Helper()
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(ConfigFile))); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "add", ".")
	remove()
	refuse("rules only in the index", root, Options{})
	git(t, root, "commit", "-qm", "rules")
	refuse("rules only in the last commit", root, Options{})
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "rules deleted")
	refuse("rules in the history", root, Options{})
	// The owner decides in the page.
	if _, err := other.Setup(ctx, root, policy, Options{Owner: true}); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptKeepsTheSharedRules(t *testing.T) {
	ctx := context.Background()
	s, root := project(t)
	git(t, root, "init", "-q")
	setup(t, s, root, Options{})
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	approved := read(t, root, ConfigFile)
	other := Store{filepath.Join(t.TempDir(), "Projects")}
	write(t, root, "domain/fee.go", bad)
	// Edited rules are judged against the last commit, then cannot be approved.
	write(t, root, ConfigFile, strings.Replace(approved, `deny: [\"infra\"]`, `deny: []`, 1))
	if r := run(t, other, root, Red); r.Issues[0].Code != "RULES_CHANGED" || !r.Unverified {
		t.Fatal(r.Issues)
	}
	if _, err := other.Adopt(ctx, root, Options{}); err == nil {
		t.Fatal("changed rules approved")
	}
	write(t, root, ConfigFile, approved)
	if _, err := other.Adopt(ctx, root, Options{}); err != nil {
		t.Fatal(err)
	}
	if r := run(t, other, root, Red); r.Unverified || len(r.Issues) != 1 || read(t, root, ConfigFile) != approved {
		t.Fatal("the current mistake must stay red", r.Issues)
	}
	uninstall(t, other, root)
	if read(t, root, ConfigFile) != approved {
		t.Fatal("the rules of the team were removed")
	}
}

func TestFirstPullRequestIsReviewed(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "before")
	setup(t, s, root, Options{})
	r, err := RunCI(context.Background(), root, "HEAD")
	if err != nil || r.State != Orange || r.Issues[0].Code != "RULES_UNVERIFIED" {
		t.Fatal(err, r)
	}
}

func staged(t *testing.T, s Store, root, state string) Result {
	t.Helper()
	before, status := snapshot(t, root), git(t, root, "status", "--porcelain")
	r, err := s.RunStaged(context.Background(), root)
	if err != nil || r.State != state {
		t.Fatalf("want %s, got %s %v %+v", state, r.State, err, r.Issues)
	}
	same(t, before, snapshot(t, root))
	if git(t, root, "status", "--porcelain") != status {
		t.Fatal("index changed")
	}
	return r
}

func TestStagedContentDecides(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	setup(t, s, root, Options{})
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	good := read(t, root, "domain/fee.go")

	write(t, root, "domain/fee.go", bad)
	staged(t, s, root, Green) // not prepared
	git(t, root, "add", ".")
	write(t, root, "domain/fee.go", good)
	if r := staged(t, s, root, Red); r.Issues[0].File != "domain/fee.go" || r.Issues[0].Line != 3 {
		t.Fatal(r.Issues)
	}
	// Deleted on the disk, still in the commit.
	if err := os.Remove(filepath.Join(root, "domain", "fee.go")); err != nil {
		t.Fatal(err)
	}
	staged(t, s, root, Red)
	git(t, root, "add", "-A")
	staged(t, s, root, Green)
	git(t, root, "reset", "-q", "--hard")

	// Moving a file to another layer changes the verdict.
	write(t, root, "infra/tool.go", strings.Replace(strings.Replace(bad, "package domain", "package infra", 1), "Fee", "Tool", 1))
	write(t, root, "application/use.go", strings.Replace(strings.Replace(bad, "package domain", "package application", 1), "Fee", "Use", 1))
	if err := os.Remove(filepath.Join(root, "infra", "tool.go")); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", ".")
	staged(t, s, root, Green)
	git(t, root, "commit", "-qm", "outside")
	git(t, root, "mv", "application/use.go", "domain/use.go")
	write(t, root, "domain/use.go", "package domain\n")
	if r := staged(t, s, root, Red); r.Issues[0].File != "domain/use.go" {
		t.Fatal(r.Issues)
	}
	git(t, root, "reset", "-q", "--hard")

	// Announced with "add -N": not part of the commit.
	write(t, root, "domain/new.go", strings.Replace(bad, "Fee", "New", 1))
	git(t, root, "add", "-N", "domain/new.go")
	staged(t, s, root, Green)
	git(t, root, "reset", "-q", "--hard")

	// Hidden from "git status" does not mean hidden from the check.
	git(t, root, "update-index", "--assume-unchanged", "infra/db.go")
	staged(t, s, root, Green)
}

func TestStagedRulesDecide(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	setup(t, s, root, Options{})
	approved := read(t, root, ConfigFile)
	relaxed := strings.Replace(approved, `deny: [\"infra\"]`, `deny: []`, 1)
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	stranger := Store{filepath.Join(t.TempDir(), "Projects")}

	write(t, root, ConfigFile, relaxed)
	write(t, root, "domain/fee.go", bad)
	git(t, root, "add", ".")
	write(t, root, ConfigFile, approved)
	for _, store := range []Store{s, stranger} {
		r := staged(t, store, root, Red)
		if r.Issues[0].Code != "RULES_CHANGED" || r.Issues[1].Code != "ARCH_DEPENDENCY_FORBIDDEN" {
			t.Fatal(r.Issues)
		}
	}
	git(t, root, "rm", "-q", "-f", "--cached", ConfigFile)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(ConfigFile))); err != nil {
		t.Fatal(err)
	}
	for _, store := range []Store{s, stranger} {
		staged(t, store, root, Red)
	}
	git(t, root, "reset", "-q", "--hard")
	if r := staged(t, stranger, root, Orange); r.Issues[0].Code != "RULES_UNVERIFIED" {
		t.Fatal(r.Issues)
	}
}

func TestStagedLinksAndSubmodules(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	setup(t, s, root, Options{})
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	head := strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
	git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+head+",libs/other")
	if r, err := s.RunStaged(context.Background(), root); err != nil || r.State != Orange || r.Issues[0].Code != "SUBMODULE_UNCHECKED" || r.Issues[0].File != "libs/other" {
		t.Fatal(err, r)
	}
	git(t, root, "reset", "-q", "--hard")
	if runtime.GOOS == "windows" {
		return
	}
	outside := filepath.Join(t.TempDir(), "secret.go")
	write(t, filepath.Dir(outside), "secret.go", bad)
	if err := os.Symlink(outside, filepath.Join(root, "domain", "link.go")); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", ".")
	if r, err := s.RunStaged(context.Background(), root); err != nil || r.State != Orange || r.Issues[0].Code != "ARCH_NONREGULAR_SOURCE" {
		t.Fatal(err, r)
	}
}

func TestEditedRulesAreKept(t *testing.T) {
	edited := func(text string) string {
		return strings.Replace(text, "\"version\": 1,", "\"version\": 1,\n  \"note\": \"mine\",", 1)
	}
	for _, older := range []bool{false, true} {
		s, root := project(t)
		git(t, root, "init", "-q")
		setup(t, s, root, Options{})
		approved := read(t, root, ConfigFile)
		relaxed := edited(strings.Replace(approved, `deny: [\"infra\"]`, `deny: []`, 1))
		if older {
			e, err := s.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.save(root, Entry{Config: e.Config}); err != nil {
				t.Fatal(err)
			}
		}
		write(t, root, ConfigFile, relaxed)
		if r := run(t, s, root, Red); r.Issues[0].Code != "RULES_CHANGED" {
			t.Fatal(r.Issues)
		}
		// Restoring the approved rules keeps a copy, once.
		for range 2 {
			if err := s.Restore(root); err != nil {
				t.Fatal(err)
			}
			run(t, s, root, Green)
			if read(t, root, ConfigFile) != approved || read(t, root, ".devdoctor/guard.edited-1.json") != relaxed {
				t.Fatal("copy lost")
			}
			write(t, root, ConfigFile, relaxed)
		}
		if _, err := os.Stat(filepath.Join(root, ".devdoctor/guard.edited-2.json")); err == nil {
			t.Fatal("same copy twice")
		}
		// Accepting the current problems replaces the file as well.
		if err := s.Rebaseline(context.Background(), root); err != nil {
			t.Fatal(err)
		}
		run(t, s, root, Green)
		write(t, root, ConfigFile, relaxed)
		uninstall(t, s, root, ConfigFile)
		if read(t, root, ConfigFile) != relaxed || read(t, root, ".devdoctor/guard.edited-1.json") != relaxed {
			t.Fatal("edited rules lost")
		}
		// Kept does not mean approved.
		if r := run(t, s, root, Orange); r.Issues[0].Code != "RULES_UNVERIFIED" {
			t.Fatal(r.Issues)
		}
		if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{}); !errors.Is(err, ErrRulesExist) {
			t.Fatal(err)
		}
	}
	// Git may rewrite the line endings: that is not an edition.
	s, root := project(t)
	setup(t, s, root, Options{})
	write(t, root, ConfigFile, strings.ReplaceAll(read(t, root, ConfigFile), "\n", "\r\n"))
	uninstall(t, s, root)
	if _, err := os.Stat(filepath.Join(root, ".devdoctor")); err == nil {
		t.Fatal("rules left behind")
	}
}

// Java is the analyzer that must be looked for. The working folder has no Java
// file left, only the commit has.
func TestStagedContentSelectsTheAnalyzers(t *testing.T) {
	t.Setenv("DEVDOCTOR_JAVA21", "")
	if findJava(context.Background(), t.TempDir()) == "" {
		t.Skip("JDK 21 not installed")
	}
	s, root := project(t)
	git(t, root, "init", "-q")
	if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{}); err != nil {
		t.Fatal(err)
	}
	write(t, root, "domain/Fee.java", "package app.domain; import app.infra.Db; class Fee { Db db; }\n")
	write(t, root, "infra/Db.java", "package app.infra; public class Db {}\n")
	git(t, root, "add", ".")
	for _, name := range []string{"domain/Fee.java", "infra/Db.java"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	if r := staged(t, s, root, Red); len(r.Issues) != 1 || r.Issues[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" || r.Issues[0].File != "domain/Fee.java" {
		t.Fatal(r.Issues)
	}
}
