package guard

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/publisher"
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
	Assistants bool `json:"assistants"` // instructions and skill
	// Assistants checked at the end of their work. Without a list, Claude Code
	// only, as in the first version.
	Agents  []string `json:"agents"`
	Commits bool     `json:"commits"` // check before each Git commit
	GitHub  bool     `json:"github"`  // check on GitHub

	// Owner is set by the page only, after an explicit decision: rules that
	// existed before may then be replaced.
	Owner      bool `json:"-"`
	NewProject bool `json:"-"` // set only after the page rechecks the selected folder
}

func (o Options) agents() []string {
	if o.Agents == nil && o.Assistants {
		return []string{"claude"}
	}
	return o.Agents
}

// Step is shown to the owner: what was added, and what was left alone.
type Step struct {
	Name string `json:"name"`
	Done bool   `json:"done"`
	Note string `json:"note,omitempty"`
}

// ErrRulesExist stops every automatic installation over existing rules.
var ErrRulesExist = errors.New("this project already has DevDoctor rules: only the owner can change them, in the DevDoctor window / ce projet a déjà des règles DevDoctor : seul le responsable peut les changer, dans la fenêtre DevDoctor")

// Existing tells whether the project has rules on the disk, or had some in Git.
// The settings folder of the user is not enough: another one can be chosen.
func Existing(ctx context.Context, root string) (now, before bool) {
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(ConfigFile))); err == nil {
		return true, true
	}
	return false, everCommitted(ctx, root)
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
	now, before := Existing(ctx, root)
	if now || before && !o.Owner {
		return nil, ErrRulesExist
	}
	if !o.Owner {
		// Nested rules would replace the ones of the enclosing project.
		if parent, _, err := s.Find(root); err == nil || parent != "" {
			return nil, ErrRulesExist
		}
	}
	c.Version = 1
	// A concurrent write during setup must never become an accepted finding.
	if o.NewProject {
		c.Accepted = []Accepted{}
	} else if err := Baseline(ctx, root, &c); err != nil {
		return nil, err
	}
	if err := s.publish(root, c); err != nil {
		return nil, err
	}
	return s.integrate(ctx, root, o), nil
}

// Adopt approves the rules shared by the project as they are. Nothing new is
// tolerated and the rules file is not rewritten.
func (s Store) Adopt(ctx context.Context, root string, o Options) ([]Step, error) {
	root, err := Canonical(root)
	if err != nil {
		return nil, err
	}
	if _, err := s.Load(root); !errors.Is(err, ErrNotConfigured) {
		return nil, errors.New("project already configured / projet déjà configuré")
	}
	c, err := readShared(root)
	if err != nil {
		return nil, err
	}
	if last, found, err := committed(ctx, root, "HEAD"); found && (err != nil || last.digest() != c.digest()) {
		return nil, errors.New("the rules differ from the last commit: restore " + ConfigFile + " with Git first / les règles diffèrent du dernier commit : rétablissez d’abord " + ConfigFile + " avec Git")
	}
	if err := s.save(root, Entry{Config: c, Listed: true}); err != nil {
		return nil, err
	}
	return s.integrate(ctx, root, o), nil
}

func (s Store) publish(root string, c Config) error {
	if _, err := Decode(c.encode()); err != nil {
		return err
	}
	in := &installer{store: s, root: root}
	first := true
	if e, err := s.Load(root); err == nil {
		in.entry, first = e, false
	}
	if !first {
		if err := in.keepEdited(); err != nil {
			return err
		}
	}
	in.entry.Config = c
	in.entry.Listed = in.entry.Listed || first
	w := Written{Path: ConfigFile, Created: true}
	if old := in.entry.written(ConfigFile); old != nil {
		w = *old
	} else if !first && in.entry.Listed {
		w.Created = false // adopted from the project
		w.Original, _, _ = in.read(ConfigFile)
	}
	err := in.put(w, c.encode(), 0644)
	if err != nil && first {
		_ = s.Remove(root)
	}
	return err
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
	in, err := s.installer(root)
	if err != nil {
		return err
	}
	if err := in.keepEdited(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(root, ".devdoctor"), 0755); err != nil {
		return err
	}
	return in.write(ConfigFile, in.entry.Config.encode(), 0644)
}

// ours tells whether the rules file is still the approved one. Git may only
// have changed its line endings.
func (in *installer) ours(data []byte) bool {
	return bytes.Equal(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), in.entry.Config.encode())
}

// keepEdited copies edited rules aside before they are replaced. The copy is
// never read by DevDoctor: it approves nothing.
func (in *installer) keepEdited() error {
	data, exists, err := in.read(ConfigFile)
	if err != nil || !exists || in.ours(data) {
		return err
	}
	for i := 1; i < 100; i++ {
		name := fmt.Sprintf(".devdoctor/guard.edited-%d.json", i)
		copied, exists, err := in.read(name)
		if err != nil {
			return err
		}
		if exists && bytes.Equal(copied, data) {
			return nil
		}
		if !exists {
			return in.write(name, data, 0644)
		}
	}
	return errors.New("too many copies of edited rules / trop de copies de règles modifiées : .devdoctor")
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

func (s Store) integrate(ctx context.Context, root string, o Options) []Step {
	in, err := s.installer(root)
	if err != nil {
		return []Step{{Name: "DevDoctor", Note: err.Error()}}
	}
	en := in.entry.Config.Lang == "en"
	var steps []Step
	add := func(name string, err error, note string) {
		if err != nil {
			steps = append(steps, Step{name, false, err.Error()})
			return
		}
		steps = append(steps, Step{name, true, note})
	}
	exe, err := os.Executable()
	if err != nil {
		return []Step{{Name: "DevDoctor", Note: err.Error()}}
	}
	add(text(en, "Règles enregistrées", "Rules saved"), in.writeRunners(exe), "")
	if o.Assistants {
		var err error
		for _, name := range guides {
			err = errors.Join(err, in.share(name, guidePart(in.entry.Config.Lang), 0644))
		}
		add(text(en, "Consignes pour Codex, Claude Code, Cursor et Copilot", "Instructions for Codex, Claude Code, Cursor and Copilot"), err, "")
		add(text(en, "Compétence DevDoctor pour les assistants", "DevDoctor skill for the assistants"), in.writeSkill(), "")
	}
	for _, agent := range o.agents() {
		name := map[string]string{"claude": "Claude Code", "codex": "Codex", "cursor": "Cursor", "copilot": "GitHub Copilot"}[agent]
		note := ""
		if agent == "codex" {
			note = text(en, "Codex demande votre accord une fois : tapez /hooks dans Codex.", "Codex asks for your approval once: type /hooks in Codex.")
		}
		add(text(en, "Contrôle automatique à la fin de chaque travail de ", "Automatic check at the end of each turn of ")+name, in.writeAgent(agent, exe), note)
	}
	if o.Commits {
		note, err := in.writeGitHook(ctx, exe, en)
		add(text(en, "Contrôle avant chaque commit Git", "Check before each Git commit"), err, note)
	}
	if o.GitHub {
		note, err := in.writeWorkflow(en)
		add(text(en, "Contrôle sur GitHub", "Check on GitHub"), err, note)
	}
	in.entry.Program = exe
	if err := s.save(root, in.entry); err != nil {
		add("DevDoctor", err, "")
	}
	return steps
}

// writeRunners gives assistants one short command. The files hold a path of this
// computer, so Git ignores them.
func (in *installer) writeRunners(exe string) error {
	unix := "#!/bin/sh\nexec " + shellQuote(filepath.ToSlash(exe)) + " --project \"$(dirname \"$0\")/..\" guard \"$@\"\n"
	windows := windowsRunner(exe)
	return errors.Join(
		in.own(".devdoctor/run.sh", []byte(unix), 0755, runnerUnix.Match),
		in.own(".devdoctor/run.cmd", []byte(windows), 0644, runnerWindows.Match),
		in.share(".devdoctor/.gitignore", ignorePart, 0644))
}

// windowsRunner keeps a plain file for a plain path. cmd.exe reads the file in
// the old alphabet of the console, so a path such as C:\Users\Jérôme needs UTF-8
// for that one line; the console of the person is then put back as it was.
func windowsRunner(exe string) string {
	line := "\"" + strings.ReplaceAll(exe, "%", "%%") + "\" --project \"%~dp0..\" guard %*\r\n"
	if !strings.ContainsFunc(exe, func(r rune) bool { return r > 127 }) {
		return "@echo off\r\n" + line
	}
	return "@echo off\r\n" + utf8Before + line + utf8After
}

const (
	utf8Before = "setlocal\r\nfor /f \"tokens=2 delims=:.\" %%a in ('chcp') do set \"DD_CP=%%a\"\r\nchcp 65001 >nul\r\n"
	utf8After  = "set \"DD_CODE=%errorlevel%\"\r\nchcp %DD_CP% >nul\r\nexit /b %DD_CODE%\r\n"
)

// Exact shape of the runners, whatever the path of the program.
var (
	runnerUnix    = regexp.MustCompile(`\A#!/bin/sh\nexec '[^\n]*' --project "\$\(dirname "\$0"\)/\.\." guard "\$@"\n\z`)
	runnerWindows = regexp.MustCompile(`\A@echo off\r?\n(?:` + eol(utf8Before) + `"[^"\r\n]*" --project "%~dp0\.\." guard %\*\r?\n` + eol(utf8After) + `|"[^"\r\n]*" --project "%~dp0\.\." guard %\*\r?\n)\z`)
)

// eol accepts a file whose line ends were changed by Git.
func eol(text string) string {
	return strings.ReplaceAll(regexp.QuoteMeta(text), "\r\n", `\r?\n`)
}

const ignored = "run.sh\nrun.cmd\n"

var ignoreMarks = marks{"# devdoctor:start", "# devdoctor:end"}

var ignorePart = part{
	strip: func(data []byte) ([]byte, error) {
		if rest, ok := bytes.CutPrefix(data, []byte(ignored)); ok {
			return rest, nil // the whole file was ours, the rest was added later
		}
		return ignoreMarks.strip(data, lines(ignored))
	},
	add: func(base []byte) ([]byte, error) {
		if len(base) == 0 {
			return []byte(ignored), nil
		}
		return ignoreMarks.add(base, ignoreMarks.start+"\n"+ignored+ignoreMarks.end+"\n"), nil
	},
	blank: blankText,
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

func guidePart(lang string) part {
	m := marks{blockStart, blockEnd}
	return part{
		strip: func(data []byte) ([]byte, error) { return m.strip(data, lines(block("fr"), block("en"))) },
		add:   func(base []byte) ([]byte, error) { return m.add(base, block(lang)), nil },
		blank: blankText,
	}
}

var skillFiles = []string{"SKILL.md", "references/results.md", "references/install.md"}

// Digests of the skills published before (commits 3841960 and d317aea).
var olderSkill = map[string]bool{
	"4e7b164de0f1526e43671468403ebfc134c7aea154f0b97bb3a6652327db995f": true,
	"10f1e052f7641d8ca01bf352eaf2cc9f152fe060847f8e432474891f4d8d2e99": true,
	"4523293b4e2cdf27a61d2b996527bdd7964e219d05f65f3d679cc8277e7afb70": true,
	"8c3dc46b05fdb58b4b82ad4dbb07634717decaab58d2d6bb022aa51bbd0b5f13": true,
	"6104c4715fc057de6a5f5a5c47cfee633b1ebc88b6d1754ae435599f2870a20a": true,
}

func ownSkill(name string) func([]byte) bool {
	return func(data []byte) bool {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		current, err := skill.ReadFile("skill/" + name)
		return err == nil && bytes.Equal(data, current) || olderSkill[hash(data)]
	}
}

func (in *installer) writeSkill() error {
	var result error
	for _, folder := range skillFolders {
		// A personal skill of the same name wins as a whole: no mix of files.
		current, exists, err := in.read(folder + "/SKILL.md")
		w := in.entry.written(folder + "/SKILL.md")
		if err == nil && exists && !(w != nil && w.Hash == hash(current)) && !ownSkill("SKILL.md")(current) {
			err = errForeign
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("%w : %s/SKILL.md", err, folder))
			continue
		}
		for _, name := range skillFiles {
			data, err := skill.ReadFile("skill/" + name)
			if err != nil {
				return err
			}
			result = errors.Join(result, in.own(folder+"/"+name, data, 0644, ownSkill(name)))
		}
	}
	return result
}

// writeAgentHook keeps every other setting. The local file is personal: it holds
// a path of this computer.
func (in *installer) writeAgentHook(exe string) error {
	if err := in.share(localHooks, in.agentPart(exe), 0600); err != nil {
		return err
	}
	return in.exclude()
}

// ourHandler recognizes the exact command written by DevDoctor for this project.
// A word such as agent-hook in the command of another program is not enough.
func (in *installer) ourHandler(item any, exe string) bool {
	handler, ok := item.(map[string]any)
	if !ok || handler["type"] != "command" {
		return false
	}
	args, ok := handler["args"].([]any)
	if !ok || len(args) != 4 || args[0] != "--project" || args[2] != "guard" || args[3] != "agent-hook" {
		return false
	}
	project, _ := args[1].(string)
	command, _ := handler["command"].(string)
	if !samePath(filepath.Clean(project), in.root) || command == "" {
		return false
	}
	if command == exe || in.entry.Program != "" && command == in.entry.Program {
		return true
	}
	name := command[strings.LastIndexAny(command, `/\`)+1:]
	return strings.EqualFold(name, "devdoctor") || strings.EqualFold(name, "devdoctor.exe")
}

func gitOutput(ctx context.Context, root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func gitHookPath(ctx context.Context, root string) (string, error) {
	missing := errors.New("no Git repository here / pas de dépôt Git ici")
	// One call for the three answers: starting Git is slow on Windows, and the
	// first page asks this for every project.
	answer, err := gitOutput(ctx, root, "rev-parse", "--show-toplevel", "--git-path", "hooks/pre-commit", "--git-common-dir")
	lines := strings.Split(strings.ReplaceAll(answer, "\r\n", "\n"), "\n")
	if err != nil || len(lines) != 3 {
		return "", missing
	}
	top, path, common := lines[0], lines[1], lines[2]
	if real, err := Canonical(filepath.FromSlash(top)); err != nil || !samePath(real, root) {
		return "", errors.New("the Git root is another folder / la racine Git est un autre dossier")
	}
	absolute := func(name string) string {
		if name = filepath.FromSlash(name); !filepath.IsAbs(name) {
			name = filepath.Join(root, name)
		}
		return filepath.Clean(name)
	}
	// core.hooksPath may name one folder for every project of the user.
	if path = absolute(path); outside(root, path) && outside(absolute(common), path) {
		return "", errors.New("Git uses a hooks folder shared with other projects, left unchanged / Git utilise un dossier de contrôles commun à d’autres projets, laissé intact : " + filepath.Dir(path))
	}
	return path, nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

const hookEnd = "# DevDoctor end"

func gitHookBlock(exe string, en bool) string {
	return hookMarker + "\ntool=" + shellQuote(filepath.ToSlash(exe)) + "\nif [ -f \"$tool\" ]; then\n" +
		"  \"$tool\" --project \"$(git rev-parse --show-toplevel)\" guard git-hook || exit 1\nelse\n  echo \"DevDoctor: " +
		text(en, "programme déplacé, commit non contrôlé. Ouvrez DevDoctor pour le réactiver.", "program moved, commit not checked. Open DevDoctor to enable it again.") +
		"\" >&2\nfi\n" + hookEnd + "\n"
}

// The complete hook written by commit 3841960, which had no end mark.
var olderHook = regexp.MustCompile(`\A#!/bin/sh\n# DevDoctor automatic check\ntool='[^\n]*'\nif \[ ! -f "\$tool" \]; then\n  echo "DevDoctor: [^"\n]*" >&2\n  exit 0\nfi\nexec "\$tool" --project "\$\(git rev-parse --show-toplevel\)" guard git-hook\n\z`)

func hookPart(exe string, en bool) part {
	const shell = "#!/bin/sh\n"
	return part{
		strip: func(data []byte) ([]byte, error) {
			if olderHook.Match(data) {
				return nil, nil
			}
			// The path changes with the program: that line is ours too.
			known := lines(gitHookBlock(exe, true), gitHookBlock(exe, false))
			if i := bytes.Index(data, []byte(hookMarker)); i >= 0 {
				for _, line := range strings.Split(string(data[i:]), "\n") {
					if strings.HasPrefix(line, "tool='") {
						known[line] = true
						break
					}
				}
			}
			return marks{hookMarker, hookEnd}.strip(data, known)
		},
		add: func(base []byte) ([]byte, error) {
			rest := strings.TrimPrefix(string(base), shell)
			return []byte(shell + gitHookBlock(exe, en) + rest), nil
		},
		blank: func(data []byte) bool { return blankText(bytes.TrimPrefix(data, []byte(shell))) },
	}
}

func (in *installer) writeGitHook(ctx context.Context, exe string, en bool) (string, error) {
	name, err := gitHookPath(ctx, in.root)
	if err != nil {
		return "", err
	}
	current, exists, err := in.read(name)
	if err != nil {
		return "", err
	}
	if exists && !bytes.Contains(current, []byte(hookMarker)) {
		return "", errors.New(text(en, "un contrôle existe déjà dans ce projet et n’a pas été modifié. Ajoutez-y cette ligne : ", "a hook already exists and was left unchanged. Add this line to it: ") + "sh .devdoctor/run.sh git-hook || exit 1")
	}
	return "", in.share(name, hookPart(exe, en), 0755)
}

var workflowVersion = regexp.MustCompile(`/releases/download/v\d+\.\d+\.\d+"`)

var workflowRef = regexp.MustCompile(`(?m)^          ref: \S+$`)

// ourWorkflow accepts any version of the tool, but no other difference.
func ourWorkflow(data []byte) bool {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return string(workflowVersion.ReplaceAll(data, []byte(`/releases/download/vVERSION"`))) == workflowText()
}

// olderWorkflow built DevDoctor from its source, which is no longer public.
func olderWorkflow(data []byte) bool {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return string(workflowRef.ReplaceAll(data, []byte("          ref: REF"))) == olderWorkflowTemplate
}

func anyWorkflow(data []byte) bool { return ourWorkflow(data) || olderWorkflow(data) }

func (in *installer) writeWorkflow(en bool) (string, error) {
	body := strings.ReplaceAll(workflowText(), "VERSION", version.Version)
	return text(en, "Pour rendre ce contrôle obligatoire, activez « Require status checks » dans les réglages GitHub de la branche principale.", "To make it mandatory, enable “Require status checks” in the GitHub settings of the main branch."),
		in.own(workflow, []byte(body), 0644, anyWorkflow)
}

func workflowText() string {
	key := strings.ReplaceAll(strings.TrimSpace(publisher.PEM()), "\n", "\n          ")
	return strings.NewReplacer("DOWNLOADS", publisher.Downloads, "PUBLISHER", key).Replace(workflowTemplate)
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
      - name: Download DevDoctor and check who published it
        run: |
          cd "$RUNNER_TEMP"
          from="https://github.com/DOWNLOADS/releases/download/vVERSION"
          curl -fsSL --retry 3 -o kit.tar.gz "$from/DevDoctor-Linux.tar.gz"
          curl -fsSL --retry 3 -o kit.sig "$from/DevDoctor-Linux.tar.gz.sig"
          cat > publisher.pem <<'KEY'
          PUBLISHER
          KEY
          openssl pkeyutl -verify -pubin -inkey publisher.pem -rawin -in kit.tar.gz -sigfile kit.sig
          mkdir devdoctor && tar -xzf kit.tar.gz -C devdoctor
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

const olderWorkflowTemplate = hookMarker + `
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

// Refresh repairs the paths after the program has been moved or updated. It only
// renews what is already installed.
func (s Store) Refresh(ctx context.Context, e Entry) {
	exe, err := os.Executable()
	if err != nil || !isFile(filepath.Join(e.Path, ".devdoctor", "run.sh")) {
		return
	}
	in, err := s.installer(e.Path)
	if err != nil {
		return
	}
	data, _, err := in.read(".devdoctor/run.sh")
	if err != nil || bytes.Contains(data, []byte(shellQuote(filepath.ToSlash(exe)))) {
		return
	}
	_ = in.writeRunners(exe)
	if data, exists, err := in.read(localHooks); err == nil && exists {
		if rest, err := in.agentPart(exe).strip(data); err == nil && !bytes.Equal(rest, data) {
			_ = in.writeAgentHook(exe)
		}
	}
	// The other assistants call the runner: only a moved project changes them.
	if name, err := gitHookPath(ctx, e.Path); err == nil {
		if data, exists, err := in.read(name); err == nil && exists && bytes.Contains(data, []byte(hookMarker)) {
			_, _ = in.writeGitHook(ctx, exe, e.Config.Lang == "en")
		}
	}
	in.entry.Program = exe
	_ = s.save(e.Path, in.entry)
}

// inherited lists the files of an installation made before the list existed.
// Only an exact content proves the ownership of a whole file.
func (in *installer) inherited(ctx context.Context) []Written {
	var found []Written
	whole := func(name string, known func([]byte) bool) {
		if data, exists, err := in.read(name); err == nil && exists && known(data) {
			found = append(found, Written{Path: name, Created: true, Hash: hash(data)})
		}
	}
	whole(".devdoctor/run.sh", runnerUnix.Match)
	whole(".devdoctor/run.cmd", runnerWindows.Match)
	whole(".devdoctor/.gitignore", func(data []byte) bool { return string(data) == ignored })
	found = append(found, Written{Path: ConfigFile, Created: true, Hash: hash(in.entry.Config.encode())})
	whole(workflow, anyWorkflow)
	for _, folder := range skillFolders {
		for _, name := range skillFiles {
			whole(folder+"/"+name, ownSkill(name))
		}
	}
	for _, name := range append([]string{localHooks}, guides...) {
		found = append(found, Written{Path: name, Created: true})
	}
	if name, err := gitHookPath(ctx, in.root); err == nil {
		whole(name, olderHook.Match)
	}
	for _, folder := range []string{".devdoctor", ".github/workflows", skillFolders[0] + "/references", skillFolders[1] + "/references"} {
		for dir := folder; dir != "."; dir = path.Dir(dir) {
			in.entry.Dirs = append(in.entry.Dirs, filepath.Join(in.root, filepath.FromSlash(dir)))
		}
	}
	return found
}

// Uninstall removes what DevDoctor can prove it wrote, and gives the previous
// content back. It returns the files kept because they were changed since.
func (s Store) Uninstall(ctx context.Context, root string) ([]string, error) {
	in, err := s.installer(root)
	if err != nil {
		return nil, err
	}
	exe, _ := os.Executable()
	files := slices.Clone(in.entry.Files)
	if !in.entry.Listed {
		for _, w := range in.inherited(ctx) {
			if in.entry.written(w.Path) == nil {
				files = append(files, w)
			}
		}
	}
	kept := []string{}
	failed := []Written{}
	var result error
	for _, w := range files {
		p := in.partFor(w.Path, exe)
		if w.Path == ConfigFile && w.Created {
			// Edited rules belong to the owner, like any other edited file.
			if data, exists, err := in.read(ConfigFile); err == nil && exists && in.ours(data) {
				w.Hash = hash(data)
			}
		}
		left, err := in.undo(w, p)
		if err != nil {
			result = errors.Join(result, err)
			failed = append(failed, w)
			continue
		}
		if left && w.Hash != "" {
			kept = append(kept, w.Path)
		}
	}
	in.emptyFolders()
	if result != nil {
		// The originals of what could not be undone must not be lost.
		in.entry.Files = failed
		return kept, errors.Join(result, s.save(root, in.entry))
	}
	return kept, s.Remove(root)
}

// emptyFolders removes the empty folders that DevDoctor created, deepest first.
func (in *installer) emptyFolders() {
	dirs := slices.Clone(in.entry.Dirs)
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		if info, err := os.Lstat(dir); err == nil && info.IsDir() && !outside(in.root, dir) && !samePath(dir, in.root) && os.Remove(dir) == nil {
			in.entry.Dirs = slices.DeleteFunc(in.entry.Dirs, func(d string) bool { return d == dir })
		}
	}
}
