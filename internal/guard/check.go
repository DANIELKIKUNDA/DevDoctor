package guard

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
	Title  string `json:"title"`
	Fix    string `json:"fix"`
}

type Result struct {
	State      string   `json:"state"`
	Summary    string   `json:"summary"`
	Issues     []Issue  `json:"issues"`
	Omitted    int      `json:"omitted,omitempty"`
	Files      int      `json:"files"`
	Outside    int      `json:"outside"`
	Libraries  int      `json:"libraries"`
	Known      int      `json:"known"`
	Unchecked  []string `json:"unchecked,omitempty"`
	Level      string   `json:"level"`
	Model      string   `json:"model"`
	Unverified bool     `json:"unverified,omitempty"` // settings not approved on this computer
	Millis     int64    `json:"duration_ms"`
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
	if f.Severity == "warning" || strings.HasSuffix(f.Code, "_INCOMPLETE") || strings.HasPrefix(f.Code, "ARCH_COVERAGE_") ||
		strings.Contains(f.Code, "UNVERIF") || strings.Contains(f.Code, "UNRESOLVED") || strings.Contains(f.Code, "AMBIGUOUS") ||
		f.Code == "ARCH_PYTHON_SYNTAX" || f.Code == "ARCH_NONREGULAR_SOURCE" {
		return Orange
	}
	return Red
}

func analyze(ctx context.Context, root string, policy string) (architecture.Report, architecture.AnalyzerEvidence, error) {
	p, err := config.ParseArchitecturePolicy([]byte(policy))
	if err != nil {
		return architecture.Report{}, architecture.AnalyzerEvidence{}, ErrInvalid
	}
	return architecture.TrialWithEvidence(ctx, root, p)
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
		out.Issues = append(out.Issues, failure(err, en))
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
	for _, f := range r.Findings {
		if !relevant(f) {
			continue
		}
		if k := key(f); known[k] > 0 {
			known[k]--
			out.Known++
			continue
		}
		title, fix := explain(f, en)
		out.Issues = append(out.Issues, Issue{level(f), f.Code, f.File, f.Line, f.Import, title, fix})
	}
	sort.SliceStable(out.Issues, func(i, j int) bool {
		a, b := out.Issues[i], out.Issues[j]
		if a.Level != b.Level {
			return a.Level == Red
		}
		return a.File < b.File || a.File == b.File && a.Line < b.Line
	})
	if len(out.Issues) > 0 {
		out.State = out.Issues[0].Level
	}
	if len(out.Issues) > maxIssues {
		out.Omitted = len(out.Issues) - maxIssues
		out.Issues = out.Issues[:maxIssues]
	}
	out.Files, out.Outside, out.Libraries = r.CheckedFiles, r.Inventory.UnclassifiedFiles, ev.External
	for name, l := range r.Inventory.Languages {
		if l.Unsupported > 0 && programming[name] {
			out.Unchecked = append(out.Unchecked, name)
		}
	}
	sort.Strings(out.Unchecked)
	for _, name := range out.Unchecked {
		if hint := toolHint(name, en); hint != "" && len(out.Issues) < maxIssues {
			out.Issues = append(out.Issues, Issue{Level: Orange, Code: "TOOL_MISSING", Title: name + text(en, " n’est pas encore contrôlé sur cet ordinateur.", " is not checked on this computer yet."), Fix: hint})
		}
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

// Run is the single entry point for the page, the assistants and Git.
func (s Store) Run(ctx context.Context, start string) (string, Result, error) {
	root, entry, err := s.Find(start)
	if errors.Is(err, ErrNotConfigured) && root != "" {
		// A teammate's clone: the shared rules apply, but nobody approved them here.
		c, e := readShared(root)
		if e != nil {
			return root, Result{}, e
		}
		r := Check(ctx, root, c)
		r.Unverified = true
		return root, r, nil
	}
	if err != nil {
		return "", Result{}, err
	}
	r := Check(ctx, root, entry.Config)
	if shared, e := readShared(root); e != nil || shared.digest() != entry.Config.digest() {
		r.changedRules(entry.Config.Lang == "en")
	}
	return root, r, nil
}

func (r *Result) changedRules(en bool) {
	issue := Issue{Level: Red, Code: "RULES_CHANGED", File: ConfigFile,
		Title: text(en, "Les règles du projet ont été modifiées ou supprimées.", "The project rules were changed or removed."),
		Fix:   text(en, "Rétablissez "+ConfigFile+" depuis Git. Seul le responsable peut changer les règles, dans DevDoctor.", "Restore "+ConfigFile+" from Git. Only the owner can change the rules, in DevDoctor.")}
	r.Issues = append([]Issue{issue}, r.Issues...)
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
	cmd := exec.CommandContext(ctx, "git", "-C", root, "show", ref+":"+ConfigFile)
	var data bytes.Buffer
	cmd.Stdout = &data
	if cmd.Run() != nil {
		return Check(ctx, root, current), nil // first pull request that adds the guard
	}
	trusted, err := Decode(data.Bytes())
	if err != nil {
		return Result{}, err
	}
	r := Check(ctx, root, trusted)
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
