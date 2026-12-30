package guard

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

//go:embed skill
var skill embed.FS

const (
	blockStart = "<!-- devdoctor:start -->"
	blockEnd   = "<!-- devdoctor:end -->"
	hookMarker = "# DevDoctor automatic check"
	workflow   = ".github/workflows/devdoctor.yml"
	localHooks = ".claude/settings.local.json"
)

var guides = []string{"AGENTS.md", "CLAUDE.md", ".github/copilot-instructions.md"}
var skillFolders = []string{".claude/skills/devdoctor", ".agents/skills/devdoctor"}

type Options struct {
	Assistants bool `json:"assistants"` // instructions, skill and end-of-turn check
	Commits    bool `json:"commits"`    // check before each Git commit
	GitHub     bool `json:"github"`     // check on GitHub
}

// Step is shown to the owner: what was added, and what was left alone.
type Step struct {
	Name string `json:"name"`
	Done bool   `json:"done"`
	Note string `json:"note,omitempty"`
}

// Setup writes only new files, or a marked block inside existing instructions.
func (s Store) Setup(ctx context.Context, root string, c Config, o Options) ([]Step, error) {
	root, err := Canonical(root)
	if err != nil {
		return nil, err
	}
	if _, err := s.Load(root); !errors.Is(err, ErrNotConfigured) {
		return nil, errors.New("project already configured / projet déjà configuré")
	}
	c.Version = 1
	if err := Baseline(ctx, root, &c); err != nil {
		return nil, err
	}
	if err := s.publish(root, c); err != nil {
		return nil, err
	}
	return s.integrate(ctx, root, c, o), nil
}

func (s Store) publish(root string, c Config) error {
	if _, err := Decode(c.encode()); err != nil {
		return err
	}
	if err := writeInside(root, ConfigFile, c.encode(), 0644); err != nil {
		return err
	}
	return s.save(root, c)
}

// Rebaseline is reserved to the page, after an explicit decision of the owner.
func (s Store) Rebaseline(ctx context.Context, root string) error {
	e, err := s.Load(root)
	if err != nil {
		return err
	}
	if err := Baseline(ctx, root, &e.Config); err != nil {
		return err
	}
	return s.publish(root, e.Config)
}

// Restore puts the approved rules back without accepting any new problem.
func (s Store) Restore(root string) error {
	e, err := s.Load(root)
	if err != nil {
		return err
	}
	return writeInside(root, ConfigFile, e.Config.encode(), 0644)
}

// inside refuses links, so that a project cannot redirect a write elsewhere.
func inside(root, rel string) (string, error) {
	current := root
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if last := i == len(parts)-1; info.Mode()&os.ModeSymlink != 0 || last && !info.Mode().IsRegular() || !last && !info.IsDir() {
			return "", errors.New("linked or special path / chemin lié ou spécial : " + rel)
		}
	}
	return current, nil
}

func writeInside(root, rel string, data []byte, mode os.FileMode) error {
	name, err := inside(root, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	return replaceFile(name, data, mode)
}

func readInside(root, rel string) ([]byte, error) {
	name, err := inside(root, rel)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(name); err == nil && info.Size() > 2<<20 {
		return nil, errors.New("file too large / fichier trop volumineux : " + rel)
	}
	return os.ReadFile(name)
}

func (s Store) integrate(ctx context.Context, root string, c Config, o Options) []Step {
	en := c.Lang == "en"
	var steps []Step
	add := func(name string, err error, note string) {
		if err != nil {
			steps = append(steps, Step{name, false, err.Error()})
			return
		}
		steps = append(steps, Step{name, true, note})
	}
	add(text(en, "Règles enregistrées", "Rules saved"), writeRunners(root), "")
	if o.Assistants {
		var err error
		for _, name := range guides {
			err = errors.Join(err, writeBlock(root, name, c.Lang))
		}
		add(text(en, "Consignes pour Codex, Claude Code, Cursor et Copilot", "Instructions for Codex, Claude Code, Cursor and Copilot"), err, "")
		add(text(en, "Compétence DevDoctor pour les assistants", "DevDoctor skill for the assistants"), writeSkill(root), "")
		add(text(en, "Contrôle automatique à la fin de chaque travail de Claude Code", "Automatic check at the end of each Claude Code turn"), writeAgentHook(root), "")
	}
	if o.Commits {
		note, err := writeGitHook(ctx, root, en)
		add(text(en, "Contrôle avant chaque commit Git", "Check before each Git commit"), err, note)
	}
	if o.GitHub {
		note, err := writeWorkflow(root, en)
		add(text(en, "Contrôle sur GitHub", "Check on GitHub"), err, note)
	}
	return steps
}

// writeRunners gives assistants one short command. The files hold a path of this
// computer, so Git ignores them.
func writeRunners(root string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	unix := "#!/bin/sh\nexec " + shellQuote(filepath.ToSlash(exe)) + " --project \"$(dirname \"$0\")/..\" guard \"$@\"\n"
	windows := "@echo off\r\n\"" + strings.ReplaceAll(exe, "%", "%%") + "\" --project \"%~dp0..\" guard %*\r\n"
	return errors.Join(
		writeInside(root, ".devdoctor/run.sh", []byte(unix), 0755),
		writeInside(root, ".devdoctor/run.cmd", []byte(windows), 0644),
		writeInside(root, ".devdoctor/.gitignore", []byte("run.sh\nrun.cmd\n"), 0644))
}

func shellQuote(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }

func block(lang string) string {
	return blockStart + "\n" + text(lang == "en", `## DevDoctor

Ce projet est protégé par DevDoctor. Fais-le toi-même, sans attendre qu'on te le demande :

1. Avant de coder, lis les règles dans `+"`.devdoctor/guard.json`"+` (champ `+"`policy`"+`).
2. Après chaque lot de modifications, et toujours avant de dire « terminé », lance `+"`.devdoctor\\run.cmd`"+` sous Windows ou `+"`sh .devdoctor/run.sh`"+` ailleurs. Si ces fichiers manquent, lance `+"`devdoctor guard`"+`.
3. Rouge (code 10) : corrige le code, puis relance. Orange (code 14) : signale le point au responsable. Vert (code 0) : continue.
4. Ne modifie jamais les règles, `+"`.devdoctor/guard.json`"+` ou les contrôles pour obtenir un résultat vert, et n'utilise pas `+"`git commit --no-verify`"+`.
5. Lance aussi les tests du projet : DevDoctor vérifie l'architecture, pas le résultat métier.
`, `## DevDoctor

DevDoctor protects this project. Do this on your own, without being asked:

1. Before coding, read the rules in `+"`.devdoctor/guard.json`"+` (the `+"`policy`"+` field).
2. After each batch of changes, and always before saying “done”, run `+"`.devdoctor\\run.cmd`"+` on Windows or `+"`sh .devdoctor/run.sh`"+` elsewhere. If these files are missing, run `+"`devdoctor guard`"+`.
3. Red (exit 10): fix the code and run it again. Orange (exit 14): report the point to the owner. Green (exit 0): continue.
4. Never change the rules, `+"`.devdoctor/guard.json`"+` or the checks to get a green result, and do not use `+"`git commit --no-verify`"+`.
5. Also run the project tests: DevDoctor checks the architecture, not the business result.
`) + blockEnd + "\n"
}

var blockPattern = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(blockStart) + `.*?` + regexp.QuoteMeta(blockEnd) + `\r?\n?`)

func writeBlock(root, name, lang string) error {
	data, err := readInside(root, name)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	content := string(blockPattern.ReplaceAll(data, nil))
	if strings.Contains(content, blockStart) {
		return errors.New("incomplete DevDoctor block / bloc DevDoctor incomplet : " + name)
	}
	if content = strings.TrimRight(content, " \r\n\t"); content != "" {
		content += "\n\n"
	}
	return writeInside(root, name, []byte(content+block(lang)), 0644)
}

func writeSkill(root string) error {
	var result error
	for _, name := range []string{"SKILL.md", "references/results.md", "references/install.md"} {
		data, err := skill.ReadFile("skill/" + name)
		if err != nil {
			return err
		}
		for _, folder := range skillFolders {
			result = errors.Join(result, writeInside(root, folder+"/"+name, data, 0644))
		}
	}
	return result
}

// writeAgentHook keeps every other setting. The local file is personal: it holds
// a path of this computer.
func writeAgentHook(root string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	settings, hooks, stop, err := agentHooks(root)
	if err != nil {
		return err
	}
	hooks["Stop"] = append(stop, map[string]any{"hooks": []any{map[string]any{
		"type": "command", "command": exe, "args": []any{"--project", root, "guard", "agent-hook"}, "timeout": 120}}})
	settings["hooks"] = hooks
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err = writeInside(root, localHooks, append(data, '\n'), 0644); err == nil {
		excludeLocally(root)
	}
	return err
}

// excludeLocally keeps the personal settings out of commits without editing the
// project's own .gitignore.
func excludeLocally(root string) {
	const name = ".git/info/exclude"
	data, err := readInside(root, name)
	if err != nil || bytes.Contains(data, []byte(localHooks)) {
		return
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	_ = writeInside(root, name, append(data, localHooks+"\n"...), 0644)
}

// agentHooks returns the settings without a previous DevDoctor hook.
func agentHooks(root string) (map[string]any, map[string]any, []any, error) {
	settings := map[string]any{}
	data, err := readInside(root, localHooks)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, nil, err
	}
	bad := errors.New(localHooks + " : unreadable settings left unchanged / réglages illisibles laissés intacts")
	if err == nil && len(bytes.TrimSpace(data)) > 0 && json.Unmarshal(data, &settings) != nil {
		return nil, nil, nil, bad
	}
	hooks, ok := settings["hooks"].(map[string]any)
	if !ok {
		if settings["hooks"] != nil {
			return nil, nil, nil, bad
		}
		hooks = map[string]any{}
	}
	list, ok := hooks["Stop"].([]any)
	if !ok && hooks["Stop"] != nil {
		return nil, nil, nil, bad
	}
	kept := []any{}
	for _, item := range list {
		raw, _ := json.Marshal(item)
		if !bytes.Contains(raw, []byte(`"agent-hook"`)) {
			kept = append(kept, item)
		}
	}
	return settings, hooks, kept, nil
}

func gitOutput(ctx context.Context, root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func gitHookPath(ctx context.Context, root string) (string, error) {
	missing := errors.New("no Git repository here / pas de dépôt Git ici")
	top, err := gitOutput(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", missing
	}
	if real, err := Canonical(filepath.FromSlash(top)); err != nil || !samePath(real, root) {
		return "", errors.New("the Git root is another folder / la racine Git est un autre dossier")
	}
	path, err := gitOutput(ctx, root, "rev-parse", "--git-path", "hooks/pre-commit")
	if err != nil {
		return "", missing
	}
	if path = filepath.FromSlash(path); !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return path, nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func writeGitHook(ctx context.Context, root string, en bool) (string, error) {
	path, err := gitHookPath(ctx, root)
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe = shellQuote(filepath.ToSlash(exe))
	if data, err := os.ReadFile(path); err == nil && !bytes.Contains(data, []byte(hookMarker)) {
		return "", errors.New(text(en, "un contrôle existe déjà dans ce projet et n’a pas été modifié. Ajoutez-y cette ligne : ", "a hook already exists and was left unchanged. Add this line to it: ") + "sh .devdoctor/run.sh git-hook || exit 1")
	}
	body := "#!/bin/sh\n" + hookMarker + "\ntool=" + exe + "\nif [ ! -f \"$tool\" ]; then\n  echo \"DevDoctor: " +
		text(en, "programme déplacé, contrôle ignoré. Ouvrez DevDoctor pour le réactiver.", "program moved, check skipped. Open DevDoctor to enable it again.") +
		"\" >&2\n  exit 0\nfi\nexec \"$tool\" --project \"$(git rev-parse --show-toplevel)\" guard git-hook\n"
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	return "", replaceFile(path, []byte(body), 0755)
}

var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func writeWorkflow(root string, en bool) (string, error) {
	if data, err := readInside(root, workflow); err == nil && !bytes.Contains(data, []byte(hookMarker)) {
		return "", errors.New(text(en, "un fichier du même nom existe déjà et n’a pas été modifié", "a file with the same name exists and was left unchanged"))
	}
	ref := version.Commit
	if !fullCommit.MatchString(ref) {
		ref = "main"
	}
	body := strings.ReplaceAll(workflowTemplate, "REF", ref)
	return text(en, "Pour rendre ce contrôle obligatoire, activez « Require status checks » dans les réglages GitHub de la branche principale.", "To make it mandatory, enable “Require status checks” in the GitHub settings of the main branch."),
		writeInside(root, workflow, []byte(body), 0644)
}

const workflowTemplate = hookMarker + `
# The rules come from the target branch: a pull request cannot relax them.
name: DevDoctor
on:
  pull_request:
  push:
    branches: [main, master]
permissions:
  contents: read
jobs:
  devdoctor:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@v4
        with:
          path: project
          fetch-depth: 0
          persist-credentials: false
      - uses: actions/checkout@v4
        with:
          repository: DANIELKIKUNDA/DevDoctor
          ref: REF
          path: tool
          persist-credentials: false
      - uses: actions/setup-go@v5
        with:
          go-version: '1.24'
          cache: false
      - uses: actions/setup-node@v4
        with:
          node-version: '24'
      - uses: actions/setup-python@v5
        with:
          python-version: '3.13'
      - uses: actions/setup-java@v4
        with:
          distribution: temurin
          java-version: '21'
      - name: Prepare DevDoctor
        working-directory: tool
        run: bash scripts/prepare-providers.sh "$RUNNER_TEMP/devdoctor"
      - name: Check the project
        env:
          TARGET: ${{ github.base_ref }}
        run: |
          code=0
          "$RUNNER_TEMP/devdoctor/devdoctor" --project project guard ci ${TARGET:+"origin/$TARGET"} || code=$?
          # 14 means "to review": visible in the log, but not blocking.
          if [ "$code" = 14 ]; then echo "::warning::DevDoctor: points to review"; exit 0; fi
          exit "$code"
`

// Refresh repairs the paths after the program has been moved or updated.
func (s Store) Refresh(ctx context.Context, e Entry) {
	exe, err := os.Executable()
	if err != nil || !isFile(filepath.Join(e.Path, ".devdoctor", "run.sh")) {
		return
	}
	data, err := readInside(e.Path, ".devdoctor/run.sh")
	if err != nil || bytes.Contains(data, []byte(shellQuote(filepath.ToSlash(exe)))) {
		return
	}
	_ = writeRunners(e.Path)
	if data, err := readInside(e.Path, localHooks); err == nil && bytes.Contains(data, []byte(`"agent-hook"`)) {
		_ = writeAgentHook(e.Path)
	}
	if path, err := gitHookPath(ctx, e.Path); err == nil {
		if data, err := os.ReadFile(path); err == nil && bytes.Contains(data, []byte(hookMarker)) {
			_, _ = writeGitHook(ctx, e.Path, e.Config.Lang == "en")
		}
	}
}

// Uninstall removes only what Setup added. The source code is never touched.
func (s Store) Uninstall(ctx context.Context, root string) error {
	var result error
	for _, name := range guides {
		data, err := readInside(root, name)
		if err != nil {
			continue
		}
		rest := blockPattern.ReplaceAll(data, nil)
		if len(rest) == len(data) {
			continue
		}
		if len(bytes.TrimSpace(rest)) == 0 {
			result = errors.Join(result, os.Remove(filepath.Join(root, filepath.FromSlash(name))))
		} else {
			result = errors.Join(result, writeInside(root, name, append(bytes.TrimRight(rest, " \r\n\t"), '\n'), 0644))
		}
	}
	if data, err := readInside(root, localHooks); err == nil && bytes.Contains(data, []byte(`"agent-hook"`)) {
		if settings, hooks, stop, err := agentHooks(root); err == nil {
			if hooks["Stop"] = stop; len(stop) == 0 {
				delete(hooks, "Stop")
			}
			if len(hooks) == 0 {
				delete(settings, "hooks")
			}
			if len(settings) == 0 {
				result = errors.Join(result, os.Remove(filepath.Join(root, filepath.FromSlash(localHooks))))
			} else {
				data, _ := json.MarshalIndent(settings, "", "  ")
				result = errors.Join(result, writeInside(root, localHooks, append(data, '\n'), 0644))
			}
		}
	}
	if path, err := gitHookPath(ctx, root); err == nil {
		if data, err := os.ReadFile(path); err == nil && bytes.Contains(data, []byte(hookMarker)) {
			result = errors.Join(result, os.Remove(path))
		}
	}
	if data, err := readInside(root, workflow); err == nil && bytes.Contains(data, []byte(hookMarker)) {
		result = errors.Join(result, os.Remove(filepath.Join(root, filepath.FromSlash(workflow))))
	}
	ours := []string{ConfigFile, ".devdoctor/run.sh", ".devdoctor/run.cmd", ".devdoctor/.gitignore"}
	for _, folder := range skillFolders {
		for _, name := range []string{"references/results.md", "references/install.md", "SKILL.md"} {
			ours = append(ours, folder+"/"+name)
		}
	}
	for _, name := range ours {
		path, err := inside(root, name)
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			result = errors.Join(result, err)
		}
		// Remove only folders that became empty.
		for dir := filepath.Dir(path); dir != root; dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
	}
	for _, name := range append([]string{localHooks, workflow}, guides...) {
		for dir := filepath.Dir(filepath.Join(root, filepath.FromSlash(name))); dir != root; dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
	}
	return errors.Join(result, s.Remove(root))
}
