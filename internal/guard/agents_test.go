package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func states(t *testing.T, s Store, root string) map[string]Protection {
	t.Helper()
	list, err := s.Protections(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Protection{}
	for _, p := range list {
		out[p.ID] = p
	}
	return out
}

func install(t *testing.T, s Store, root string, o Options) {
	t.Helper()
	if _, err := s.Setup(context.Background(), root, Config{Lang: "fr", Model: "detected", Level: "standard", Policy: goPolicy}, o); err != nil {
		t.Fatal(err)
	}
}

// The owner's own hooks survive, byte for byte, an installation and a removal.
func TestAssistantHooksKeepPersonalSettings(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	mine := map[string]string{
		localHooks:  "{\n  \"permissions\": {\"allow\": [\"Bash(ls)\"]},\n  \"hooks\": {\"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"mine\"}]}]}\n}\n",
		codexHooks:  "{\"hooks\": {\"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"mine\"}]}]}, \"big\": 12345678901234567890}",
		cursorHooks: "{\"version\": 1, \"hooks\": {\"stop\": [{\"command\": \"mine\"}], \"afterFileEdit\": []}}",
		gitExclude:  "# personal\n*.tmp\n",
	}
	for name, text := range mine {
		write(t, root, name, text)
	}
	install(t, s, root, Options{Assistants: true, Agents: Agents})
	for _, name := range []string{localHooks, codexHooks, cursorHooks} {
		text := read(t, root, name)
		if !strings.Contains(text, `"mine"`) || !strings.Contains(text, "agent-hook") {
			t.Fatal(name, text)
		}
		var valid map[string]any
		if err := json.Unmarshal([]byte(text), &valid); err != nil {
			t.Fatal(name, err)
		}
	}
	if !strings.Contains(read(t, root, codexHooks), "12345678901234567890") {
		t.Fatal("a number was rounded")
	}
	if kept, err := s.Uninstall(context.Background(), root); err != nil || len(kept) != 0 {
		t.Fatal(kept, err)
	}
	for name, text := range mine {
		if got := read(t, root, name); got != text {
			t.Fatalf("%s changed:\n%s", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".github")); !os.IsNotExist(err) {
		t.Fatal("folder left behind")
	}
}

// A new project gets files that name this computer: Git must ignore them.
func TestLocalHookFilesStayOutOfCommits(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	install(t, s, root, Options{Assistants: true, Agents: Agents})
	status := git(t, root, "status", "--porcelain", "-uall")
	for _, name := range []string{localHooks, codexHooks, cursorHooks} {
		if strings.Contains(status, name) {
			t.Fatal("would be committed:", name)
		}
	}
	if !strings.Contains(status, copilotHooks) {
		t.Fatal("the shared Copilot file is ignored", status)
	}
}

func TestUnreadableHooksAreLeftAlone(t *testing.T) {
	s, root := project(t)
	write(t, root, cursorHooks, "{ not json")
	steps, err := s.Setup(context.Background(), root, Config{Lang: "fr", Policy: goPolicy}, Options{Assistants: true, Agents: []string{"cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	failed := false
	for _, step := range steps {
		failed = failed || !step.Done && strings.Contains(step.Note, cursorHooks)
	}
	if !failed || read(t, root, cursorHooks) != "{ not json" {
		t.Fatal("not reported or changed", steps)
	}
	if p := states(t, s, root)["cursor"]; p.State != "error" || p.Reason != "unreadable" {
		t.Fatal(p)
	}
}

// Each state must come from a real fact, never from the presence of a file only.
func TestProtectionStatesAreReal(t *testing.T) {
	ctx := context.Background()
	s, root := project(t)
	install(t, s, root, Options{Assistants: true, Agents: Agents})
	want := func(id, state, reason string) {
		t.Helper()
		if p := states(t, s, root)[id]; p.State != state || p.Reason != reason {
			t.Fatalf("%s: want %s %s, got %+v", id, state, reason, p)
		}
	}
	want("guides", "installed", "")
	want("skill", "installed", "")
	want("claude", "active", "")
	want("codex", "todo", "trust")
	want("cursor", "installed", "")
	want("copilot", "installed", "")
	want("git", "unsupported", "nogit")
	want("github", "unsupported", "noremote")

	// Only a check that really ran makes a protection "verified".
	_, r, err := s.Run(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	s.Record(root, "page", r)
	want("codex", "todo", "trust")
	s.Record(root, "codex", r)
	s.Record(root, "cursor", r)
	want("codex", "verified", "")
	want("cursor", "verified", "")
	want("copilot", "installed", "")

	// Installed again: the old proof no longer counts.
	if err := s.Unprotect(ctx, root, "codex"); err != nil {
		t.Fatal(err)
	}
	want("codex", "available", "")
	if _, err := s.Protect(ctx, root, "codex"); err != nil {
		t.Fatal(err)
	}
	want("codex", "todo", "trust")

	// Damage is seen, then repaired.
	write(t, root, "AGENTS.md", strings.Replace(read(t, root, "AGENTS.md"), "DevDoctor", "Dev", 1))
	want("guides", "todo", "edited")
	if _, err := s.Protect(ctx, root, "guides"); err != nil {
		t.Fatal(err)
	}
	want("guides", "installed", "")
	write(t, root, localHooks, `{"disableAllHooks": true,`+strings.TrimPrefix(strings.TrimSpace(read(t, root, localHooks)), "{"))
	want("claude", "todo", "disabled")

	git(t, root, "init", "-q")
	want("git", "available", "")
	if _, err := s.Protect(ctx, root, "git"); err != nil {
		t.Fatal(err)
	}
	want("git", "active", "")
	git(t, root, "remote", "add", "origin", "git@github.com:owner/shop.git")
	want("github", "available", "")
	if _, err := s.Protect(ctx, root, "github"); err != nil {
		t.Fatal(err)
	}
	want("github", "todo", "push")
	git(t, root, "add", workflow)
	git(t, root, "commit", "-qm", "x", "--no-verify")
	want("github", "installed", "unchecked")
	if err := s.Unprotect(ctx, root, "git"); err != nil {
		t.Fatal(err)
	}
	want("git", "available", "")
	if err := s.Unprotect(ctx, root, "git"); err == nil {
		t.Fatal("removed twice")
	}

	// DevDoctor was moved: nothing may still claim to be active.
	e, err := s.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	e.Program = filepath.Join(root, "gone")
	if err := s.save(root, e); err != nil {
		t.Fatal(err)
	}
	want("cursor", "error", "moved")
	if agents, commits := s.Quick(e); agents != 0 || commits {
		t.Fatal(agents, commits)
	}
}

func TestPlanWritesNothing(t *testing.T) {
	_, root := project(t)
	write(t, root, "AGENTS.md", "mine\n")
	write(t, root, copilotHooks, "{}")
	got := map[string]string{}
	for _, c := range Plan(context.Background(), root, Options{Assistants: true, Agents: []string{"copilot"}, Commits: true}) {
		got[c.Path] = c.Action
	}
	if got["AGENTS.md"] != "complete" || got["CLAUDE.md"] != "create" || got[copilotHooks] != "keep" || got[localHooks] != "" {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(root, ".devdoctor")); !os.IsNotExist(err) {
		t.Fatal("written")
	}
}

func TestOneRoundOnly(t *testing.T) {
	none := func(string) string { return "" }
	for _, c := range []struct {
		named, input, host string
		again              bool
	}{
		{"claude", `{"stop_hook_active": false}`, "claude", false},
		{"claude", `{"stop_hook_active": true}`, "claude", true},
		{"codex", `{"stop_hook_active": true}`, "codex", true},
		{"cursor", `{"status": "completed", "loop_count": 0}`, "cursor", false},
		{"cursor", `{"status": "completed", "loop_count": 1}`, "cursor", true},
		{"cursor", `{"status": "aborted", "loop_count": 0}`, "cursor", true},
		{"claude", `{"loop_count": 0}`, "cursor", false}, // Cursor reads the Claude Code file too
		{"claude", `{"stopReason": "end_turn"}`, "copilot", false},
	} {
		var turn Turn
		if err := json.Unmarshal([]byte(c.input), &turn); err != nil {
			t.Fatal(err)
		}
		if host := turn.Host(c.named, none); host != c.host || turn.Again() != c.again {
			t.Fatal(c, host, turn.Again())
		}
	}
	s, root := project(t)
	install(t, s, root, Options{})
	first := Result{Issues: []Issue{{Code: "A", File: "x"}}}
	if !s.FirstReport(root, first) || s.FirstReport(root, first) || !s.FirstReport(root, Result{Issues: []Issue{{Code: "B"}}}) {
		t.Fatal("the same problems must be sent back once")
	}
}

// The page changes language without running the check again.
func TestResultChangesLanguage(t *testing.T) {
	s, root := project(t)
	install(t, s, root, Options{})
	write(t, root, "domain/fee.go", bad)
	fr := run(t, s, root, Red).In(false)
	en := fr.In(true)
	if fr.State != en.State || len(fr.Issues) != len(en.Issues) || fr.Issues[0].Title == en.Issues[0].Title || en.In(false).Issues[0] != fr.Issues[0] {
		t.Fatal(fr.Issues, en.Issues)
	}
	i := en.Issues[0]
	if i.From != "domain" || i.To != "infra" || i.Why == "" || i.Fix == "" || i.Rule == "" {
		t.Fatalf("%+v", i)
	}
	for _, part := range []string{filepath.Base(root), "domain/fee.go:3", "domain", "infra", i.Why, i.Fix, "devdoctor"} {
		if !strings.Contains(en.Prompt(true), part) {
			t.Fatalf("missing %q in\n%s", part, en.Prompt(true))
		}
	}
}

func TestAskGitHubNeverGuesses(t *testing.T) {
	answers := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("only anonymous reading is allowed")
		}
		if r.URL.Path == "/repos/o/limited" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if text, ok := answers[r.URL.Path]; ok {
			_, _ = w.Write([]byte(text))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	old := githubAPI
	githubAPI = server.URL
	defer func() { githubAPI = old }()
	ctx := context.Background()
	if r := AskGitHub(ctx, "o/r"); r.Visible || r.Required != "unknown" || r.Run != "" {
		t.Fatal(r)
	}
	if r := AskGitHub(ctx, "o/limited"); !r.Offline {
		t.Fatal("too many questions is not a private repository", r)
	}
	answers["/repos/o/r"] = `{"default_branch":"main"}`
	if r := AskGitHub(ctx, "o/r"); !r.Visible || r.Required != "unknown" {
		t.Fatal(r)
	}
	answers["/repos/o/r/rules/branches/main"] = `[]`
	answers["/repos/o/r/branches/main"] = `{"protected":false,"protection":{"required_status_checks":{"contexts":[]}}}`
	answers["/repos/o/r/actions/workflows/devdoctor.yml/runs"] = `{"workflow_runs":[{"status":"completed","conclusion":"failure","updated_at":"2026-12-31T08:00:00Z","html_url":"https://github.com/o/r/actions/runs/1"}]}`
	if r := AskGitHub(ctx, "o/r"); r.Required != "no" || r.Run != "failure" {
		t.Fatal(r)
	}
	answers["/repos/o/r/rules/branches/main"] = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"devdoctor"}]}}]`
	if r := AskGitHub(ctx, "o/r"); r.Required != "yes" {
		t.Fatal(r)
	}
	server.Close()
	if r := AskGitHub(ctx, "o/r"); !r.Offline {
		t.Fatal(r)
	}
}

// One forbidden import is one problem, even when detours are forbidden too. A
// real detour is still reported.
func TestDirectImportIsNotCalledADetour(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if _, err := exec.LookPath("python"); err != nil {
			t.Skip("Python required")
		}
	}
	s, root := project(t)
	write(t, root, "src/infra/db.py", "rate = 60\n")
	write(t, root, "src/shared/bridge.py", "from infra.db import rate\n")
	write(t, root, "src/domain/fee.py", "fee = 60\n")
	policy := "version: 1\nrecursive_patterns: true\npython_roots: [\"src\"]\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\n  shared:\n    paths: [\"src/shared/**\"]\n  infra:\n    paths: [\"src/infra/**\"]\nrules:\n  domain:\n    deny: [\"infra\"]\n    deny_reachable: [\"infra\"]\n"
	if _, err := s.Setup(context.Background(), root, Config{Lang: "en", Policy: policy}, Options{}); err != nil {
		t.Fatal(err)
	}
	run(t, s, root, Green)
	write(t, root, "src/domain/fee.py", "from infra.db import rate\n")
	if r := run(t, s, root, Red); len(r.Issues) != 1 || r.Issues[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" {
		t.Fatalf("%+v", r.Issues)
	}
	write(t, root, "src/domain/fee.py", "from shared.bridge import rate\n")
	if r := run(t, s, root, Red); len(r.Issues) != 1 || r.Issues[0].Code != "ARCH_REACHABLE_FORBIDDEN" {
		t.Fatalf("%+v", r.Issues)
	}
}
