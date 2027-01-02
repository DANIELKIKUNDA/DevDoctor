package guard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const (
	Green  = "green"  // nothing new to fix within the checked scope
	Orange = "orange" // a person must look, delivery is not blocked
	Red    = "red"    // a rule is broken
)

type Issue struct {
	Level  string `json:"level"`
	Code   string `json:"code"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Import string `json:"import,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Rule   string `json:"rule,omitempty"` // field of the policy
	Title  string `json:"title"`
	Why    string `json:"why,omitempty"`
	Fix    string `json:"fix"`
}

type Result struct {
	Project    string   `json:"project,omitempty"`
	State      string   `json:"state"`
	Summary    string   `json:"summary"`
	Issues     []Issue  `json:"issues"`
	Omitted    int      `json:"omitted,omitempty"`
	Files      int      `json:"files"`
	Outside    int      `json:"outside"`
	Libraries  int      `json:"libraries"`
	Generated  int      `json:"generated,omitempty"` // absent outputs of a declared generator
	Known      int      `json:"known"`
	Unreadable int      `json:"unreadable,omitempty"` // broken before the activation
	Unchecked  []string `json:"unchecked,omitempty"`
	Level      string   `json:"level"`
	Model      string   `json:"model"`
	Unverified bool     `json:"unverified,omitempty"` // settings not approved on this computer
	Millis     int64    `json:"duration_ms"`

	// Issues can be written again in the other language without a new check.
	build []func(en bool) Issue
}

// add keeps the way to write an issue, then writes it.
func (r *Result) add(en bool, build func(en bool) Issue) {
	r.build = append(r.build, build)
	r.Issues = append(r.Issues, build(en))
}

// In gives the same result in French or in English.
func (r Result) In(en bool) Result {
	issues := make([]Issue, len(r.build))
	for i, build := range r.build {
		issues[i] = build(en)
	}
	r.Issues = issues
	r.Summary = summarize(r, en)
	return r
}

const maxIssues = 50

func key(f architecture.Finding) Accepted {
	return Accepted{Code: f.Code, File: f.File, Import: f.Import, To: f.To}
}

// relevant drops observations that need no decision from the owner.
func relevant(f architecture.Finding) bool {
	switch f.Code {
	case "ARCH_EMPTY_COVERAGE", "ARCH_COVERAGE_SCOPE_EMPTY", "ARCH_WAIVED":
		return false // a layer without code yet
	}
	return f.Severity != "info"
}

func level(f architecture.Finding) string {
	if f.Code == "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE" && f.Severity == "error" {
		return Red
	}
	if f.Severity == "warning" || strings.HasSuffix(f.Code, "_INCOMPLETE") || strings.HasPrefix(f.Code, "ARCH_COVERAGE_") ||
		strings.Contains(f.Code, "UNVERIF") || strings.Contains(f.Code, "UNRESOLVED") || strings.Contains(f.Code, "AMBIGUOUS") ||
		f.Code == "ARCH_PYTHON_SYNTAX" || f.Code == "ARCH_SOURCE_UNREADABLE" || f.Code == "ARCH_NONREGULAR_SOURCE" {
		return Orange
	}
	return Red
}

func analyze(ctx context.Context, root string, policy string) (architecture.Report, architecture.AnalyzerEvidence, error) {
	p, err := config.ParseArchitecturePolicy([]byte(policy))
	if err != nil {
		return architecture.Report{}, architecture.AnalyzerEvidence{}, ErrInvalid
	}
	// Older policies did not offer this switch. Show the gap without
	// changing signed-off settings or silently introducing a new commit block.
	legacy := !p.RelativeImportsConfigured
	if legacy {
		p.CheckRelativeImports = true
	}
	p.ProjectLayout, p.KeepUnreadable = true, true
	report, evidence, err := architecture.TrialWithEvidence(ctx, root, p)
	if legacy {
		for i, f := range report.Findings {
			if f.Code == "ARCH_LOCAL_MISSING" {
				report.Findings[i].Severity = "warning"
			}
		}
	}
	return report, evidence, err
}

// Baseline records what already exists, so that only new problems block.
func Baseline(ctx context.Context, root string, c *Config) error {
	r, _, err := analyze(ctx, root, c.Policy)
	if err != nil {
		return err
	}
	counts := map[Accepted]int{}
	for _, f := range r.Findings {
		if relevant(f) {
			counts[key(f)]++
		}
	}
	c.Accepted = []Accepted{}
	for k, n := range counts {
		k.Count = n
		c.Accepted = append(c.Accepted, k)
	}
	sort.Slice(c.Accepted, func(i, j int) bool {
		a, b := c.Accepted[i], c.Accepted[j]
		return strings.Join([]string{a.File, a.Code, a.Import, a.To}, "\x00") < strings.Join([]string{b.File, b.Code, b.Import, b.To}, "\x00")
	})
	return nil
}

func Check(ctx context.Context, root string, c Config) Result {
	start := time.Now()
	en := c.Lang == "en"
	out := Result{State: Green, Issues: []Issue{}, Level: c.Level, Model: c.Model}
	defer func() { out.Millis = time.Since(start).Milliseconds() }()
	r, ev, err := analyze(ctx, root, c.Policy)
	if err != nil {
		out.State = Orange
		out.add(en, func(en bool) Issue { return failure(err, en) })
		out.Summary = summarize(out, en)
		out.Millis = time.Since(start).Milliseconds()
		return out
	}
	known := map[Accepted]int{}
	for _, a := range c.Accepted {
		n := a.Count
		a.Count = 0
		known[a] += n
	}
	var found []architecture.Finding
	for _, f := range r.Findings {
		if !relevant(f) {
			continue
		}
		if k := key(f); known[k] > 0 {
			known[k]--
			out.Known++
			if f.Code == "ARCH_SOURCE_UNREADABLE" {
				out.Unreadable++
			}
			continue
		}
		found = append(found, f)
	}
	// A direct forbidden import also breaks the rule on detours. It is one
	// mistake with one fix, and calling it a detour would be wrong.
	direct := map[string]bool{}
	where := func(f architecture.Finding) string {
		return fmt.Sprint(f.File, "\x00", f.Line, "\x00", f.Import, "\x00", f.From, "\x00", f.To)
	}
	for _, f := range found {
		if f.Code == "ARCH_DEPENDENCY_FORBIDDEN" {
			direct[where(f)] = true
		}
	}
	found = slices.DeleteFunc(found, func(f architecture.Finding) bool {
		return f.Code == "ARCH_REACHABLE_FORBIDDEN" && direct[where(f)]
	})
	found, loops := closing(ctx, root, r.Findings, found)
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if level(a) != level(b) {
			return level(a) == Red
		}
		return a.File < b.File || a.File == b.File && a.Line < b.Line
	})
	if len(found) > 0 {
		out.State = level(found[0])
	}
	if len(found) > maxIssues {
		out.Omitted = len(found) - maxIssues
		found = found[:maxIssues]
	}
	for _, f := range found {
		out.add(en, func(en bool) Issue {
			i := issue(f, en)
			if l, ok := loops[place(f)]; ok {
				l.explain(&i, en)
			}
			return i
		})
	}
	out.Generated = ev.Generated
	out.Files, out.Outside, out.Libraries = r.CheckedFiles, r.Inventory.UnclassifiedFiles, ev.External
	for name, l := range r.Inventory.Languages {
		if l.Unsupported > 0 && programming[name] {
			out.Unchecked = append(out.Unchecked, name)
		}
	}
	sort.Strings(out.Unchecked)
	for _, name := range out.Unchecked {
		if toolHint(name, en) != "" && len(out.Issues) < maxIssues {
			out.add(en, func(en bool) Issue {
				return Issue{Level: Orange, Code: "TOOL_MISSING", Title: name + text(en, " n’est pas encore contrôlé sur cet ordinateur.", " is not checked on this computer yet."),
					Why: text(en, "Il manque un outil gratuit pour lire ces fichiers. Une faute pourrait s’y trouver sans être vue.", "A free tool is missing to read these files. A mistake could be there without being seen."), Fix: toolHint(name, en)}
			})
		}
	}
	if out.Unreadable > 0 && out.State == Green {
		n := out.Unreadable
		out.State = Orange
		out.add(en, func(en bool) Issue {
			return Issue{Level: Orange, Code: "SOURCES_UNREADABLE",
				Title: fmt.Sprintf(text(en, "%d fichier(s) déjà illisible(s) à l’activation ne sont pas contrôlés.", "%d file(s) already unreadable at activation are not checked."), n),
				Why:   text(en, "Ils contiennent une erreur d’écriture, ou sont des modèles de code. Tous les autres fichiers sont contrôlés.", "They contain a syntax error, or are code templates. All the other files are checked."),
				Fix:   text(en, "Corrigez-les quand c’est possible : ils seront alors contrôlés aussi.", "Fix them when possible: they will then be checked too.")}
		})
	}
	// A named model is a Studio selection. A custom policy with no model
	// can intentionally target only one subtree of a larger repository.
	if c.Model != "" && out.Outside > 0 && out.State == Green {
		out.State = Orange
		out.add(en, func(en bool) Issue {
			return Issue{Level: Orange, Code: "ARCH_PARTIAL_SCOPE",
				Title: fmt.Sprintf(text(en, "%d fichier(s) hors des couches.", "%d file(s) outside the layers."), out.Outside),
				Why:   text(en, "Les règles des couches ne couvrent pas ces fichiers.", "Layer rules do not cover these files."),
				Fix:   text(en, "Vérifiez les dossiers sélectionnés dans le Studio complet.", "Review the selected folders in the full Studio.")}
		})
	}
	if out.State == Green && len(out.Unchecked) > 0 {
		out.State = Orange
	}
	out.Summary = summarize(out, en)
	out.Millis = time.Since(start).Milliseconds()
	return out
}

// Markup, styles and scripts are not an architecture gap worth an alert.
var programming = map[string]bool{"Java": true, "Kotlin": true, "Scala": true, "C#": true, "F#": true, "Visual Basic": true,
	"Rust": true, "PHP": true, "Ruby": true, "C": true, "C++": true, "Objective-C": true, "Swift": true, "Dart": true,
	"Vue": true, "Svelte": true, "Elixir": true, "Erlang": true}

// Run is the single entry point for the page and the assistants.
func (s Store) Run(ctx context.Context, start string) (string, Result, error) {
	root, entry, err := s.Find(start)
	if errors.Is(err, ErrNotConfigured) && root != "" {
		// A teammate's clone: the shared rules apply, but nobody approved them
		// here. The last commit is the reference, never an edited file.
		shared, sharedErr := readShared(root)
		rules, inHead, headErr := committed(ctx, root, "HEAD")
		if !inHead || headErr != nil {
			if rules, inHead = shared, false; sharedErr != nil {
				return root, Result{}, sharedErr
			}
		}
		r := Check(ctx, root, rules)
		r.Project = filepath.Base(root)
		if inHead && (sharedErr != nil || shared.digest() != rules.digest()) {
			r.changedRules(rules.Lang == "en")
		}
		r.unapproved(rules.Lang == "en")
		return root, r, nil
	}
	if err != nil {
		return "", Result{}, err
	}
	r := Check(ctx, root, entry.Config)
	r.Project = filepath.Base(root)
	if shared, e := readShared(root); e != nil || shared.digest() != entry.Config.digest() {
		r.changedRules(entry.Config.Lang == "en")
	}
	return root, r, nil
}

// review adds a point that needs a person, without hiding a red result.
func (r *Result) review(en bool, build func(en bool) Issue) {
	r.add(en, build)
	if r.State == Green {
		r.State = Orange
	}
	r.Summary = summarize(*r, en)
}

func (r *Result) unapproved(en bool) {
	r.Unverified = true
	r.review(en, func(en bool) Issue {
		return Issue{Level: Orange, Code: "RULES_UNVERIFIED", File: ConfigFile,
			Title: text(en, "Ces règles viennent du projet. Personne ne les a approuvées sur cet ordinateur.", "These rules come from the project. Nobody approved them on this computer."),
			Why:   text(en, "Un résultat vert n’a de sens que si le responsable a accepté les règles.", "A green result only means something once the owner has accepted the rules."),
			Fix:   text(en, "Le responsable ouvre DevDoctor, choisit ce dossier et accepte les règles.", "The owner opens DevDoctor, chooses this folder and accepts the rules.")}
	})
}

func (r *Result) changedRules(en bool) {
	build := func(en bool) Issue {
		return Issue{Level: Red, Code: "RULES_CHANGED", File: ConfigFile,
			Title: text(en, "Les règles du projet ont été modifiées ou supprimées.", "The project rules were changed or removed."),
			Why:   text(en, "Changer les règles ferait disparaître les fautes sans les corriger. C’est une décision du responsable.", "Changing the rules would hide mistakes without fixing them. This is a decision of the owner."),
			Fix:   text(en, "Rétablissez "+ConfigFile+" depuis Git. Seul le responsable peut changer les règles, dans DevDoctor.", "Restore "+ConfigFile+" from Git. Only the owner can change the rules, in DevDoctor.")}
	}
	r.build = append([]func(bool) Issue{build}, r.build...)
	r.Issues = append([]Issue{build(en)}, r.Issues...)
	r.State = Red
	r.Summary = summarize(*r, en)
}

// RunCI takes the rules from the target branch: a pull request cannot relax them.
func RunCI(ctx context.Context, start, ref string) (Result, error) {
	root, err := Canonical(start)
	if err != nil {
		return Result{}, err
	}
	current, err := readShared(root)
	if err != nil {
		return Result{}, err
	}
	if ref == "" {
		return Check(ctx, root, current), nil
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, ": \t\n") {
		return Result{}, errors.New("invalid Git reference / référence Git invalide")
	}
	verify := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if verify.Run() != nil {
		return Result{}, errors.New("target branch not found / branche cible introuvable")
	}
	trusted, found, err := committed(ctx, root, ref)
	if err != nil {
		return Result{}, err
	}
	if !found {
		// First pull request that adds the guard: nothing approved it yet.
		r := Check(ctx, root, current)
		r.unapproved(current.Lang == "en")
		return r, nil
	}
	r := Check(withChanged(ctx, root, ref), root, trusted)
	if trusted.digest() != current.digest() {
		r.changedRules(trusted.Lang == "en")
	}
	return r, nil
}

// Providers finds the optional analyzers next to the program or on the computer.
// Variables already set by the owner always win.
func Providers(ctx context.Context, root string, languages map[string]bool) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if real, e := filepath.EvalSymlinks(exe); e == nil {
		exe = real
	}
	bundled := filepath.Join(filepath.Dir(exe), "providers")
	file := func(name string) string {
		path := filepath.Join(bundled, name)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return ""
		}
		return path
	}
	set := func(name, value string) {
		if value != "" && os.Getenv(name) == "" {
			_ = os.Setenv(name, value)
		}
	}
	set("DEVDOCTOR_TYPESCRIPT_MODULE", file("typescript.js"))
	if _, err := exec.LookPath("node"); err == nil && os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") != "" {
		if module := filepath.Join(filepath.Dir(os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")), "components.cjs"); isFile(module) {
			set("DEVDOCTOR_COMPONENTS", "1")
		}
	}
	if languages["Java"] && os.Getenv("DEVDOCTOR_JAVA21") == "" {
		set("DEVDOCTOR_JAVA21", findJava(ctx, root))
	}
	if (languages["PHP"] || languages["C#"] || languages["Dart"]) && (os.Getenv("DEVDOCTOR_NS_PYTHON") == "" || os.Getenv("DEVDOCTOR_DART_PYTHON") == "") {
		if python, deps := findParsers(ctx, root, filepath.Join(bundled, "python")); python != "" {
			for _, prefix := range []string{"DEVDOCTOR_NS", "DEVDOCTOR_DART"} {
				set(prefix+"_PYTHON", python)
				set(prefix+"_DEPS", deps)
			}
		}
	}
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}
