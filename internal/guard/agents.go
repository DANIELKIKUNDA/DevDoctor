package guard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Agents that can run a command when they finish their work. The four of them
// document it; docs/COMPATIBILITE-ASSISTANTS.md gives the sources and limits.
var Agents = []string{"claude", "codex", "cursor", "copilot"}

const (
	codexHooks   = ".codex/hooks.json"
	cursorHooks  = ".cursor/hooks.json"
	copilotHooks = ".github/hooks/devdoctor.json"
	hookSeconds  = 120
)

// hookSpec is one entry in the JSON hook file of an assistant.
type hookSpec struct {
	file    string
	event   string
	nested  bool // groups of handlers (Claude Code, Codex) or a plain list
	version bool // the file needs "version": 1
	entry   map[string]any
	ours    func(any) bool
}

func (h hookSpec) decode(data []byte) (settings, hooks map[string]any, list []any, err error) {
	bad := errors.New(h.file + " : unreadable settings left unchanged / réglages illisibles laissés intacts")
	settings = map[string]any{}
	if len(bytes.TrimSpace(data)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber() // a large number must come back unchanged
		if dec.Decode(&settings) != nil || dec.Decode(new(any)) != io.EOF || settings == nil {
			return nil, nil, nil, bad
		}
	}
	hooks, ok := settings["hooks"].(map[string]any)
	if !ok && settings["hooks"] != nil {
		return nil, nil, nil, bad
	}
	list, ok = hooks[h.event].([]any)
	if !ok && hooks[h.event] != nil {
		return nil, nil, nil, bad
	}
	return settings, hooks, list, nil
}

func encodeJSON(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(v)
	return out.Bytes(), err
}

// without removes our handlers only, whatever group they were moved to.
func (h hookSpec) without(list []any) (kept []any, found bool) {
	kept = []any{}
	for _, item := range list {
		if !h.nested {
			if h.ours(item) {
				found = true
			} else {
				kept = append(kept, item)
			}
			continue
		}
		group, _ := item.(map[string]any)
		handlers, ok := group["hooks"].([]any)
		if !ok {
			kept = append(kept, item)
			continue
		}
		others := []any{}
		for _, handler := range handlers {
			if !h.ours(handler) {
				others = append(others, handler)
			}
		}
		if len(others) == len(handlers) {
			kept = append(kept, item)
			continue
		}
		found = true
		if len(others) > 0 || len(group) > 1 {
			group["hooks"] = others
			kept = append(kept, group)
		}
	}
	return kept, found
}

func (h hookSpec) part() part {
	return part{
		strip: func(data []byte) ([]byte, error) {
			settings, hooks, list, err := h.decode(data)
			if err != nil {
				return nil, err
			}
			kept, found := h.without(list)
			if !found {
				return data, nil
			}
			if hooks[h.event] = kept; len(kept) == 0 {
				delete(hooks, h.event)
			}
			if len(hooks) == 0 {
				delete(settings, "hooks")
			}
			return encodeJSON(settings)
		},
		add: func(base []byte) ([]byte, error) {
			settings, hooks, list, err := h.decode(base)
			if err != nil {
				return nil, err
			}
			if hooks == nil {
				hooks = map[string]any{}
			}
			if h.nested {
				hooks[h.event] = append(list, map[string]any{"hooks": []any{h.entry}})
			} else {
				hooks[h.event] = append(list, h.entry)
			}
			settings["hooks"] = hooks
			if h.version && settings["version"] == nil {
				settings["version"] = 1
			}
			return encodeJSON(settings)
		},
		blank: func(data []byte) bool {
			var left map[string]any
			if len(bytes.TrimSpace(data)) == 0 {
				return true
			}
			if json.Unmarshal(data, &left) != nil {
				return false
			}
			if h.version {
				delete(left, "version")
			}
			return len(left) == 0
		},
	}
}

func (in *installer) claudeHook(exe string) hookSpec {
	return hookSpec{file: localHooks, event: "Stop", nested: true,
		entry: map[string]any{"type": "command", "command": exe, "args": []any{"--project", in.root, "guard", "agent-hook"}, "timeout": hookSeconds},
		ours:  func(item any) bool { return in.ourHandler(item, exe) }}
}

func (in *installer) agentPart(exe string) part { return in.claudeHook(exe).part() }

var codexCommand = regexp.MustCompile(`\Ash '[^\n]*/\.devdoctor/run\.sh' agent-hook codex\z`)

// Codex starts the command in the folder of the session: the path is absolute.
// On Windows a relative path avoids quoting rules that differ between shells.
func (in *installer) codexHook() hookSpec {
	return hookSpec{file: codexHooks, event: "Stop", nested: true,
		entry: map[string]any{"type": "command", "command": "sh " + shellQuote(filepath.ToSlash(in.root)+"/.devdoctor/run.sh") + " agent-hook codex",
			"commandWindows": `.devdoctor\run.cmd agent-hook codex`, "timeout": hookSeconds, "statusMessage": "DevDoctor"},
		ours: func(item any) bool {
			handler, _ := item.(map[string]any)
			command, _ := handler["command"].(string)
			return handler["type"] == "command" && codexCommand.MatchString(command)
		}}
}

const (
	cursorUnix    = "sh .devdoctor/run.sh agent-hook cursor"
	cursorWindows = `.\.devdoctor\run.cmd agent-hook cursor`
)

// Cursor starts the command at the project root, in the shell of the system.
func (in *installer) cursorHook() hookSpec {
	command := cursorUnix
	if runtime.GOOS == "windows" {
		command = cursorWindows
	}
	return hookSpec{file: cursorHooks, event: "stop", version: true,
		entry: map[string]any{"command": command, "timeout": hookSeconds, "loop_limit": 1},
		ours: func(item any) bool {
			handler, _ := item.(map[string]any)
			return handler["command"] == cursorUnix || handler["command"] == cursorWindows
		}}
}

// The Copilot file may be shared with a team: without DevDoctor it does nothing.
const copilotFile = `{
  "version": 1,
  "hooks": {
    "agentStop": [
      {
        "type": "command",
        "bash": "if [ -f .devdoctor/run.sh ]; then sh .devdoctor/run.sh agent-hook copilot; fi",
        "powershell": "if (Test-Path .devdoctor/run.cmd) { .\\.devdoctor\\run.cmd agent-hook copilot }",
        "cwd": ".",
        "timeoutSec": 120
      }
    ]
  }
}
`

func ownCopilot(data []byte) bool {
	return string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))) == copilotFile
}

func (in *installer) writeAgent(agent, exe string) error {
	var err error
	switch agent {
	case "claude":
		return in.writeAgentHook(exe)
	case "codex":
		err = in.share(codexHooks, in.codexHook().part(), 0600)
	case "cursor":
		err = in.share(cursorHooks, in.cursorHook().part(), 0644)
	case "copilot":
		return in.own(copilotHooks, []byte(copilotFile), 0644, ownCopilot)
	default:
		return errors.New("unknown assistant / assistant inconnu")
	}
	if err == nil {
		err = in.exclude()
	}
	return err
}

// Files that hold a path or a command of this computer stay out of commits when
// DevDoctor created them. The project's own .gitignore is not edited.
func (in *installer) exclude() error {
	info, err := os.Lstat(filepath.Join(in.root, ".git"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("cannot safely update .git/info/exclude / impossible de modifier .git/info/exclude en sécurité")
	}
	return in.share(gitExclude, in.excludePart(), 0644)
}

const gitExclude = ".git/info/exclude"

func (in *installer) excludePart() part {
	var names []string
	for _, name := range []string{localHooks, codexHooks, cursorHooks} {
		if w := in.entry.written(name); w != nil && (w.Created || name == localHooks) {
			names = append(names, name)
		}
	}
	return part{
		strip: func(data []byte) ([]byte, error) {
			w := in.entry.written(gitExclude)
			if w == nil {
				return data, nil // nothing proves that a line is ours
			}
			// Only remove the exact suffix recorded at install time. If
			// someone rewrote the block, preserve it rather than guessing.
			if len(w.Added) == 0 {
				return data, nil
			}
			prefix := append(bytes.Clone(w.Original), w.Added...)
			if !bytes.HasPrefix(data, prefix) {
				return data, nil
			}
			rest := data[len(prefix):]
			base := bytes.Clone(w.Original)
			if len(rest) > 0 && len(base) > 0 && base[len(base)-1] != '\n' {
				base = append(base, '\n')
			}
			return append(base, rest...), nil
		},
		add: func(base []byte) ([]byte, error) {
			next := append([]byte(nil), base...)
			present := map[string]bool{}
			for _, line := range strings.Split(string(base), "\n") {
				present[strings.TrimSpace(line)] = true
			}
			for _, name := range names {
				if present[name] {
					continue
				}
				if len(next) > 0 && next[len(next)-1] != '\n' {
					next = append(next, '\n')
				}
				next = append(next, name+"\n"...)
			}
			return next, nil
		},
		blank: func(data []byte) bool { return len(data) == 0 },
	}
}

// partFor gives the way to undo a file shared with the owner.
func (in *installer) partFor(name, exe string) *part {
	var p part
	switch {
	case name == localHooks:
		p = in.agentPart(exe)
	case name == codexHooks:
		p = in.codexHook().part()
	case name == cursorHooks:
		p = in.cursorHook().part()
	case name == gitExclude:
		p = in.excludePart()
	case name == ".devdoctor/.gitignore":
		p = ignorePart
	case filepath.IsAbs(name):
		p = hookPart(exe, in.entry.Config.Lang == "en")
	case slices.Contains(guides, name):
		p = guidePart(in.entry.Config.Lang)
	default:
		return nil
	}
	return &p
}

// Detected lists the assistants that left a trace on this computer. It reads
// names only, never their settings.
func Detected() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return []string{}
	}
	any := func(patterns ...string) bool {
		for _, pattern := range patterns {
			if found, _ := filepath.Glob(filepath.Join(home, filepath.FromSlash(pattern))); len(found) > 0 {
				return true
			}
		}
		return false
	}
	command := func(names ...string) bool {
		for _, name := range names {
			if _, err := exec.LookPath(name); err == nil {
				return true
			}
		}
		return false
	}
	out := []string{}
	for _, agent := range Agents {
		if map[string]func() bool{
			"claude":  func() bool { return any(".claude") || command("claude") },
			"codex":   func() bool { return any(".codex") || command("codex") },
			"cursor":  func() bool { return any(".cursor") || command("cursor", "cursor-agent") },
			"copilot": func() bool { return any(".copilot", ".vscode/extensions/github.copilot*") || command("copilot") },
		}[agent]() {
			out = append(out, agent)
		}
	}
	return out
}

// Activity is what really happened, not what is configured: the last verdict and
// the last time each protection ran. It holds counts and dates, no source.
type Activity struct {
	Seen    map[string]time.Time `json:"seen,omitempty"`
	Last    *Last                `json:"last,omitempty"`
	Blocked string               `json:"blocked,omitempty"`
	At      time.Time            `json:"at,omitzero"`
}

type Last struct {
	State   string    `json:"state"`
	Time    time.Time `json:"time"`
	Files   int       `json:"files"`
	Outside int       `json:"outside"`
	Problem int       `json:"problems"`
	Known   int       `json:"known"`
	Millis  int64     `json:"duration_ms"`
	By      string    `json:"by"` // page, command, git, or an assistant
}

func (s Store) activityFile(root string) string {
	return strings.TrimSuffix(s.file(root), ".json") + ".activity"
}

func (s Store) Activity(root string) Activity {
	a := Activity{}
	if data, err := os.ReadFile(s.activityFile(root)); err != nil || len(data) > 1<<20 || json.Unmarshal(data, &a) != nil {
		a = Activity{}
	}
	if a.Seen == nil {
		a.Seen = map[string]time.Time{}
	}
	return a
}

// note updates the activity of a project approved on this computer. It is only
// informative, so a failure never disturbs a check.
func (s Store) note(root string, change func(*Activity)) {
	if _, err := s.Load(root); err != nil {
		return
	}
	a := s.Activity(root)
	change(&a)
	if data, err := json.Marshal(a); err == nil {
		_ = replaceFile(s.activityFile(root), data, 0600)
	}
}

// Record keeps the verdict and the origin of a check.
func (s Store) Record(root, by string, r Result) {
	now := time.Now().UTC().Truncate(time.Second)
	s.note(root, func(a *Activity) {
		if by != "page" && by != "command" {
			a.Seen[by] = now
		}
		a.Last = &Last{r.State, now, r.Files, r.Outside, len(r.Issues) + r.Omitted, r.Known, r.Millis, by}
	})
}

// Turn is what an assistant sends when it finishes its work.
type Turn map[string]any

// Host tells which assistant really calls. Cursor and Copilot also read the
// settings file of Claude Code, so the name in the command is not enough.
func (t Turn) Host(named string, getenv func(string) string) string {
	if named != "claude" {
		return named
	}
	if _, ok := t["loop_count"]; ok || getenv("CURSOR_VERSION") != "" || t["cursor_version"] != nil {
		return "cursor"
	}
	if t["stopReason"] != nil || t["stop_reason"] != nil && t["timestamp"] != nil {
		return "copilot"
	}
	return "claude"
}

// Again is true when the assistant is already correcting: one automatic round,
// never an endless loop.
func (t Turn) Again() bool {
	if t["stop_hook_active"] == true {
		return true
	}
	if n, ok := t["loop_count"].(float64); ok && n > 0 {
		return true
	}
	status, _ := t["status"].(string)
	return status == "aborted" || status == "error"
}

// Counted is true when the assistant says by itself if it is correcting.
func (t Turn) Counted() bool {
	_, active := t["stop_hook_active"].(bool)
	_, loops := t["loop_count"].(float64)
	return active || loops
}

// FirstReport is false when the same problems were sent back a moment ago. It
// protects from a loop when the assistant does not count its own rounds.
func (s Store) FirstReport(root string, r Result) bool {
	sum := sha256.New()
	for _, i := range r.Issues {
		fmt.Fprintln(sum, i.Code, i.File, i.Line, i.Import)
	}
	key, now := fmt.Sprintf("%x", sum.Sum(nil)), time.Now().UTC()
	if a := s.Activity(root); a.Blocked == key && now.Sub(a.At) < 10*time.Minute {
		return false
	}
	s.note(root, func(a *Activity) { a.Blocked, a.At = key, now })
	return true
}

// Installed tells whether the end-of-work check of an assistant is in place.
func (s Store) Installed(root, agent string) bool {
	in, err := s.installer(root)
	if err != nil {
		return false
	}
	state, _ := in.agentState(agent)
	return state != "available" && state != "error"
}

// Protection is one line of the "My protections" panel. Every state comes from
// the files and from what really ran.
type Protection struct {
	ID     string     `json:"id"`
	State  string     `json:"state"` // available, installed, active, verified, todo, unsupported, error
	Reason string     `json:"reason,omitempty"`
	File   string     `json:"file,omitempty"`
	Seen   *time.Time `json:"seen,omitempty"`
	Repo   string     `json:"repo,omitempty"`
}

func (in *installer) agentState(agent string) (state, reason string) {
	exe := in.entry.Program
	if agent == "copilot" {
		data, exists, err := in.read(copilotHooks)
		switch {
		case err != nil:
			return "error", "unreadable"
		case !exists:
			return "available", ""
		case !ownCopilot(data):
			return "todo", "edited"
		}
	} else {
		h := map[string]hookSpec{"claude": in.claudeHook(exe), "codex": in.codexHook(), "cursor": in.cursorHook()}[agent]
		data, exists, err := in.read(h.file)
		if err != nil {
			return "error", "unreadable"
		}
		if !exists {
			return "available", ""
		}
		settings, _, list, err := h.decode(data)
		if err != nil {
			return "error", "unreadable"
		}
		if _, found := h.without(list); !found {
			return "available", ""
		}
		if agent == "claude" && settings["disableAllHooks"] == true {
			return "todo", "disabled"
		}
	}
	if !isFile(exe) || agent != "claude" && !in.hasRunner() {
		return "error", "moved"
	}
	return "installed", ""
}

func (in *installer) hasRunner() bool {
	name := "run.sh"
	if runtime.GOOS == "windows" {
		name = "run.cmd"
	}
	return isFile(filepath.Join(in.root, ".devdoctor", name))
}

var remoteRepo = regexp.MustCompile(`github\.com[:/]([\w.-]+)/([\w.-]+?)(?:\.git)?/?$`)

// Repo reads the GitHub name of the project from its own Git settings.
func Repo(ctx context.Context, root string) string {
	url, err := gitOutput(ctx, root, "remote", "get-url", "origin")
	if m := remoteRepo.FindStringSubmatch(url); err == nil && m != nil {
		return m[1] + "/" + m[2]
	}
	return ""
}

func (s Store) Protections(ctx context.Context, root string) ([]Protection, error) {
	in, err := s.installer(root)
	if err != nil {
		return nil, err
	}
	seen := s.Activity(root).Seen
	stamp := func(p Protection) Protection {
		if at, ok := seen[p.ID]; ok {
			p.Seen = &at
			if p.State == "installed" || p.State == "active" || p.State == "todo" && p.Reason == "trust" {
				p.State, p.Reason = "verified", ""
			}
		}
		return p
	}
	out := []Protection{}

	guide := Protection{ID: "guides", File: strings.Join(guides, ", ")}
	present, intact := 0, 0
	for _, name := range guides {
		data, exists, err := in.read(name)
		if err != nil {
			guide.Reason = "unreadable"
			continue
		}
		if !exists || !bytes.Contains(data, []byte(blockStart)) {
			continue
		}
		present++
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		if strings.Contains(text, block("fr")) || strings.Contains(text, block("en")) {
			intact++
		}
	}
	switch {
	case guide.Reason != "":
		guide.State = "error"
	case present == 0:
		guide.State = "available"
	case intact < len(guides):
		guide.State, guide.Reason = "todo", "edited"
	default:
		guide.State = "installed"
	}
	out = append(out, guide)

	skills := Protection{ID: "skill", State: "available", File: strings.Join(skillFolders, ", ")}
	ours, foreign := 0, 0
	for _, folder := range skillFolders {
		if data, exists, err := in.read(folder + "/SKILL.md"); err == nil && exists {
			if ownSkill("SKILL.md")(data) {
				ours++
			} else {
				foreign++
			}
		}
	}
	if foreign > 0 {
		skills.State, skills.Reason = "todo", "foreign"
	} else if ours == len(skillFolders) {
		skills.State = "installed"
	}
	out = append(out, skills)

	for _, agent := range Agents {
		p := Protection{ID: agent, File: map[string]string{"claude": localHooks, "codex": codexHooks, "cursor": cursorHooks, "copilot": copilotHooks}[agent]}
		p.State, p.Reason = in.agentState(agent)
		if p.State == "installed" {
			switch agent {
			case "claude":
				p.State = "active"
			case "codex":
				p.State, p.Reason = "todo", "trust" // Codex skips a hook until its user approves it
			}
		}
		out = append(out, stamp(p))
	}

	git := in.gitProtection(ctx)
	out = append(out, stamp(git))

	hub := Protection{ID: "github", File: workflow, Repo: Repo(ctx, root)}
	data, exists, err := in.read(workflow)
	switch {
	case err != nil:
		hub.State, hub.Reason = "error", "unreadable"
	case hub.Repo == "":
		hub.State, hub.Reason = "unsupported", "noremote"
	case !exists:
		hub.State = "available"
	case olderWorkflow(data):
		hub.State, hub.Reason = "todo", "outdated"
	case !ourWorkflow(data):
		hub.State, hub.Reason = "todo", "foreign"
	default:
		hub.State, hub.Reason = "installed", "unchecked"
		if _, err := gitOutput(ctx, root, "cat-file", "-e", "HEAD:./"+workflow); err != nil {
			hub.State, hub.Reason = "todo", "push"
		}
	}
	return append(out, hub), nil
}

// Protect installs one protection of an approved project.
func (s Store) Protect(ctx context.Context, root, id string) (string, error) {
	in, err := s.installer(root)
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	en, note := in.entry.Config.Lang == "en", ""
	if err = in.writeRunners(exe); err != nil {
		return "", err
	}
	switch id {
	case "guides":
		for _, name := range guides {
			err = errors.Join(err, in.share(name, guidePart(in.entry.Config.Lang), 0644))
		}
	case "skill":
		err = in.writeSkill()
	case "git":
		note, err = in.writeGitHook(ctx, exe, en)
	case "github":
		note, err = in.writeWorkflow(en)
	default:
		err = in.writeAgent(id, exe)
	}
	if err != nil {
		return "", err
	}
	in.entry.Program = exe
	if err = s.save(root, in.entry); err != nil {
		return "", err
	}
	// What ran before says nothing about the new installation.
	s.note(root, func(a *Activity) { delete(a.Seen, id) })
	return note, nil
}

// Unprotect takes one end-of-work or commit check away and gives the previous
// content back.
func (s Store) Unprotect(ctx context.Context, root, id string) error {
	in, err := s.installer(root)
	if err != nil {
		return err
	}
	exe, _ := os.Executable()
	name := map[string]string{"claude": localHooks, "codex": codexHooks, "cursor": cursorHooks, "copilot": copilotHooks, "github": workflow}[id]
	if id == "git" {
		if name, err = gitHookPath(ctx, root); err != nil {
			return err
		}
	}
	if name == "" {
		return errors.New("unknown protection / protection inconnue")
	}
	w := in.entry.written(name)
	if w == nil {
		return errors.New("not installed by DevDoctor: nothing was changed / non installé par DevDoctor : rien n’a été changé")
	}
	kept, err := in.undo(*w, in.partFor(name, exe))
	if err != nil {
		return err
	}
	if kept && in.partFor(name, exe) == nil {
		return errors.New("changed since the installation, left unchanged / modifié depuis l’installation, laissé intact : " + name)
	}
	in.entry.Files = slices.DeleteFunc(in.entry.Files, func(f Written) bool { return f.Path == name })
	if id != "git" && id != "github" && id != "copilot" {
		if err := in.exclude(); err != nil {
			return err
		}
	}
	in.emptyFolders()
	s.note(root, func(a *Activity) { delete(a.Seen, id) })
	return s.save(root, in.entry)
}

// Change announces what an activation will do to one path.
type Change struct {
	Path   string `json:"path"`
	Action string `json:"action"` // create, complete or keep
}

// Plan writes nothing.
func Plan(ctx context.Context, root string, o Options) []Change {
	out := []Change{}
	add := func(name string, shared bool, known func([]byte) bool) {
		action := "create"
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name))); err == nil {
			if action = "complete"; !shared && !known(data) {
				action = "keep"
			}
		}
		out = append(out, Change{name, action})
	}
	never := func([]byte) bool { return false }
	add(ConfigFile, false, never)
	add(".devdoctor/run.sh", false, runnerUnix.Match)
	add(".devdoctor/run.cmd", false, runnerWindows.Match)
	add(".devdoctor/.gitignore", true, nil)
	if o.Assistants {
		for _, name := range guides {
			add(name, true, nil)
		}
		for _, folder := range skillFolders {
			add(folder+"/SKILL.md", false, ownSkill("SKILL.md"))
		}
	}
	for _, agent := range o.agents() {
		switch agent {
		case "claude":
			add(localHooks, true, nil)
		case "codex":
			add(codexHooks, true, nil)
		case "cursor":
			add(cursorHooks, true, nil)
		case "copilot":
			add(copilotHooks, false, ownCopilot)
		}
	}
	if o.Commits {
		action := "create"
		if name, err := gitHookPath(ctx, root); err == nil {
			if data, err := os.ReadFile(name); err == nil {
				if action = "keep"; bytes.Contains(data, []byte(hookMarker)) {
					action = "complete"
				}
			}
		}
		out = append(out, Change{"Git: pre-commit", action})
	}
	if o.GitHub {
		add(workflow, false, anyWorkflow)
	}
	return out
}

// Use the same hook checks for the dashboard and the project list.
func (in *installer) gitProtection(ctx context.Context) Protection {
	root := in.root
	git := Protection{ID: "git"}
	if name, err := gitHookPath(ctx, root); err != nil {
		git.State, git.Reason = "unsupported", "nogit"
		if _, e := gitOutput(ctx, root, "rev-parse", "--show-toplevel"); e == nil {
			git.State, git.Reason = "todo", "elsewhere"
		}
	} else {
		git.File = "pre-commit"
		data, exists, err := in.read(name)
		exe := in.entry.Program
		switch {
		case err != nil:
			git.State, git.Reason = "error", "unreadable"
		case !exists:
			git.State = "available"
		case !bytes.Contains(data, []byte(hookMarker)):
			git.State, git.Reason = "todo", "foreign"
		case !isFile(exe):
			git.State, git.Reason = "error", "moved"
		case !bytes.Contains(data, []byte(gitHookBlock(exe, true))) && !bytes.Contains(data, []byte(gitHookBlock(exe, false))):
			git.State, git.Reason = "error", "edited"
		default:
			git.State = "active"
			if info, err := os.Stat(name); err != nil || runtime.GOOS != "windows" && info.Mode()&0100 == 0 {
				git.State, git.Reason = "error", "notexecutable"
			}
		}
	}
	return git
}

func (s Store) Quick(e Entry) (agents int, commits bool) {
	in := &installer{store: s, root: e.Path, entry: e}
	for _, agent := range Agents {
		if state, _ := in.agentState(agent); state == "installed" {
			agents++
		}
	}
	// Avoid running Git for projects without an installed commit hook.
	for _, w := range e.Files {
		if filepath.IsAbs(w.Path) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			commits = in.gitProtection(ctx).State == "active"
			cancel()
			break
		}
	}
	return agents, commits
}
