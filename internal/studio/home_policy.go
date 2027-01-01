package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
)

// Choice is one prefilled answer of the short assistant.
type Choice struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Detail  string    `json:"detail"`
	Titles  [2]string `json:"titles"` // French, English: the page changes language alone
	Details [2]string `json:"details"`
	Layers  []Layer   `json:"layers,omitempty"`
}

// Layer shows what the engine will really enforce.
type Layer struct {
	Name   string   `json:"name"`
	Folder string   `json:"folder,omitempty"`
	Deny   []string `json:"deny"`
}

func choice(en bool, id string, titles, details [2]string) Choice {
	return Choice{ID: id, Title: localized(en, titles[0], titles[1]), Detail: localized(en, details[0], details[1]), Titles: titles, Details: details}
}

type missingTool struct {
	Language string    `json:"language"`
	Fix      [2]string `json:"fix"`
}

type Detection struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	New       bool     `json:"new"`
	Files     int      `json:"files"`
	Languages []string `json:"languages"`
	Models    []Choice `json:"models"`
	Git       bool     `json:"git"`
	GitHub    bool     `json:"github"`
	// Uncertain asks for an explicit decision: no layer was recognized.
	Uncertain bool          `json:"uncertain"`
	Missing   []missingTool `json:"missing"`
	Unknown   []string      `json:"unknown"` // languages that DevDoctor does not check
	create    bool          // the folder does not exist yet
	proposal  *Proposal
	coverage  map[string]bool
}

var presetNames = map[string][2]string{
	"ddd-clean":  {"Architecture en couches (DDD / Clean)", "Layered architecture (DDD / Clean)"},
	"mvc":        {"MVC", "MVC"},
	"mvvm":       {"MVVM", "MVVM"},
	"composants": {"Composants (pages, composants, services)", "Components (pages, components, services)"},
	"mixed":      {"Serveur et interface dans le même projet", "Server and interface in the same project"},
}

// Detect reads names and manifests only. It never runs the project.
func Detect(ctx context.Context, path string, en bool) (Detection, error) {
	root, err := guard.Canonical(path)
	if err != nil {
		return Detection{}, err
	}
	languages := guard.Languages(ctx, root)
	guard.Providers(ctx, root, languages)
	s, err := Scan(root)
	if err != nil {
		return Detection{}, err
	}
	d := Detection{Name: filepath.Base(root), Path: root, Files: s.Coverage.SourceFiles, Languages: []string{}, Missing: []missingTool{}, Unknown: []string{}, coverage: map[string]bool{}}
	for name, l := range s.Coverage.Languages {
		d.coverage[name] = l.Discovered > l.Unsupported
		if name != "HTML" && name != "CSS" && name != "SQL" && name != "Shell" && name != "Batch" && name != "PowerShell" {
			d.Languages = append(d.Languages, name)
			if l.Unsupported > 0 {
				if fix := [2]string{guard.ToolHint(name, false), guard.ToolHint(name, true)}; fix[0] != "" {
					d.Missing = append(d.Missing, missingTool{name, fix})
				} else {
					d.Unknown = append(d.Unknown, name)
				}
			}
		}
	}
	sort.Strings(d.Unknown)
	sort.Slice(d.Missing, func(i, j int) bool { return d.Missing[i].Language < d.Missing[j].Language })
	if s.scripts() && !architecture.StudioTypeScriptReady(root) {
		d.Missing = append(d.Missing, missingTool{"JavaScript / TypeScript", [2]string{
			"Installez Node.js 22 ou plus récent, puis relancez DevDoctor. Sans lui, les boucles ne sont pas contrôlées.",
			"Install Node.js 22 or later, then restart DevDoctor. Without it, loops are not checked."}})
	}
	sort.Slice(d.Languages, func(i, j int) bool {
		a, b := s.Coverage.Languages[d.Languages[i]].Discovered, s.Coverage.Languages[d.Languages[j]].Discovered
		return a > b || a == b && d.Languages[i] < d.Languages[j]
	})
	if data, err := os.ReadFile(filepath.Join(root, ".git", "config")); err == nil {
		d.Git, d.GitHub = true, strings.Contains(string(data), "github.com")
	}
	empty, err := emptyProject(root)
	if err != nil {
		return Detection{}, err
	}
	if d.New = empty; d.New {
		d.Models = newModels(en)
		return d, nil
	}
	if p := s.recommended(); p != nil {
		d.proposal = p
		name := presetNames[p.Preset]
		folders := []string{}
		var layers []Layer
		for id, paths := range p.Groups {
			folders = append(folders, paths...)
			layers = append(layers, Layer{Name: id, Folder: strings.Join(paths, ", "), Deny: []string{}})
		}
		if preview, err := s.Propose(*p); err == nil {
			if policy, err := config.ParseArchitecturePolicy([]byte(preview.YAML)); err == nil {
				for i, l := range layers {
					layers[i].Deny = append(layers[i].Deny, policy.Rules[l.Name].Deny...)
				}
			}
		}
		sort.Slice(layers, func(i, j int) bool {
			if len(layers[i].Deny) != len(layers[j].Deny) {
				return len(layers[i].Deny) > len(layers[j].Deny)
			}
			return layers[i].Name < layers[j].Name
		})
		sort.Strings(folders)
		more := ""
		if len(folders) > 4 {
			more = fmt.Sprintf(" + %d", len(folders)-4)
			folders = folders[:4]
		}
		list := strings.Join(folders, ", ") + more
		found := choice(en, "detected", name, [2]string{"Détectée dans : " + list, "Found in: " + list})
		found.Layers = layers
		d.Models = append(d.Models, found)
	}
	d.Uncertain = d.proposal == nil
	d.Models = append(d.Models, choice(en, "basic", [2]string{"Protection de base", "Basic protection"},
		[2]string{"Sans couches : repère les dépendances en boucle et les imports introuvables.", "No layers: finds dependency loops and missing imports."}))
	return d, nil
}

func newModels(en bool) []Choice {
	models := []Choice{
		choice(en, "clean", [2]string{"Clean Architecture", "Clean Architecture"}, [2]string{"Le métier reste séparé de la technique. Pour un logiciel de gestion ou une API.", "Business rules stay apart from technical code. For business software or an API."}),
		choice(en, "mvc", [2]string{"MVC", "MVC"}, [2]string{"Vues, contrôleurs, modèles. Simple et connu.", "Views, controllers, models. Simple and well known."}),
		choice(en, "mvvm", [2]string{"MVVM", "MVVM"}, [2]string{"Pour une application mobile ou de bureau.", "For a mobile or desktop application."}),
		choice(en, "components", [2]string{"Composants", "Components"}, [2]string{"Pour un site ou une interface web.", "For a website or a web interface."}),
	}
	for i := range models {
		roles, blocked := planLayout(models[i].ID)
		for j, role := range roles {
			models[i].Layers = append(models[i].Layers, Layer{Name: role, Deny: blocked[j]})
		}
	}
	return models
}

// recommended classifies the folders whose role is unambiguous.
func (s Snapshot) recommended() *Proposal {
	if s.SuggestedPreset == "" || s.Ambiguous {
		return nil
	}
	p := Proposal{Preset: s.SuggestedPreset, Groups: map[string][]string{}, PythonRoots: s.PythonRoots, ReadOnly: []string{},
		TypeScriptAST: s.ASTReady && s.scripts(), DynamicModules: true}
	var selected []string
	for _, d := range s.Directories {
		nested := false
		for _, other := range selected {
			nested = nested || under(d.Path, other)
		}
		if d.Suggested != "" && !nested {
			p.Groups[d.Suggested] = append(p.Groups[d.Suggested], d.Path)
			selected = append(selected, d.Path)
		}
	}
	for _, dynamic := range []bool{true, false} {
		p.DynamicModules = dynamic
		if _, err := s.Propose(p); err == nil {
			return &p
		}
	}
	return nil
}

func (s Snapshot) scripts() bool {
	for _, name := range []string{"TypeScript", "JavaScript", "Vue", "Svelte"} {
		if l := s.Coverage.Languages[name]; l.Discovered > l.Unsupported {
			return true
		}
	}
	return false
}

type SetupRequest struct {
	Model    string `json:"model"`
	Level    string `json:"level"`
	Language string `json:"language"` // new projects only
	// Rules overrides the level for a new project. Boundaries always apply.
	Rules map[string]bool `json:"rules,omitempty"`
}

// ruleNames are the optional controls of the existing engine.
var ruleNames = []string{"cycles", "sql", "http", "reachable", "dynamic", "coverage"}

func (r SetupRequest) rules() (map[string]bool, error) {
	strict := r.Level == "strict"
	out := map[string]bool{"cycles": true, "sql": true, "http": true, "reachable": strict, "dynamic": strict, "coverage": strict}
	for name, on := range r.Rules {
		if !slices.Contains(ruleNames, name) {
			return nil, fmt.Errorf("unknown rule / règle inconnue : %s", name)
		}
		out[name] = on
	}
	return out, nil
}

// Settings turns the three answers into the engine's own policy.
func (d Detection) Settings(r SetupRequest, en bool) (guard.Config, []string, error) {
	c := guard.Config{Version: 1, Lang: localized(en, "fr", "en"), Model: r.Model, Level: r.Level}
	if r.Level != "standard" && r.Level != "strict" {
		return c, nil, fmt.Errorf("invalid level / niveau invalide")
	}
	strict := r.Level == "strict"
	var folders []string
	switch {
	case d.New:
		rules, err := r.rules()
		if err != nil {
			return c, nil, err
		}
		policy, dirs, err := newPolicy(r.Model, r.Language, rules)
		if err != nil {
			return c, nil, err
		}
		c.Policy, folders = policy, dirs
	case r.Model == "detected" && d.proposal != nil:
		s, err := Scan(d.Path)
		if err != nil {
			return c, nil, err
		}
		p := *d.proposal
		// Indirect paths need the complete script analyzer.
		p.Cycles = p.TypeScriptAST || !s.scripts()
		p.StrictPaths = strict && p.Cycles
		preview, err := s.Propose(p)
		if err != nil {
			return c, nil, err
		}
		c.Policy, c.Model = preview.YAML+"\ncheck_relative_imports: true\n", p.Preset
	case r.Model == "basic":
		c.Policy = d.basicPolicy(strict)
	default:
		return c, nil, fmt.Errorf("invalid model / modèle invalide")
	}
	if strict && (d.New && slices.Contains([]string{"java", "csharp", "php"}, r.Language) || !d.New && (d.coverage["Java"] || d.coverage["C#"] || d.coverage["PHP"])) {
		// These languages see their neighbours without any import.
		c.Policy = strings.ReplaceAll(c.Policy, "    deny_cycles: true\n", "    deny_cycles: true\n    deny_package_cycles: true\n")
	}
	if _, err := config.ParseArchitecturePolicy([]byte(c.Policy)); err != nil {
		return c, nil, err
	}
	return c, folders, nil
}

func (d Detection) basicPolicy(strict bool) string {
	var b strings.Builder
	b.WriteString("version: 1\nrequire_coverage: true\nrecursive_patterns: true\ndynamic_imports: true\ncheck_relative_imports: true\n")
	if strict {
		b.WriteString("deny_unverifiable_dynamic_imports: true\n")
	}
	if d.coverage["Python"] {
		b.WriteString("python_roots: [\".\"")
		if info, err := os.Stat(filepath.Join(d.Path, "src")); err == nil && info.IsDir() {
			b.WriteString(", \"src\"")
		}
		b.WriteString("]\n")
	}
	if (d.coverage["TypeScript"] || d.coverage["JavaScript"] || d.coverage["Vue"] || d.coverage["Svelte"]) && architecture.StudioTypeScriptReady(d.Path) {
		b.WriteString("typescript_ast: true\n")
	}
	b.WriteString("groups:\n  project:\n    paths: [\"**\"]\nrules:\n  project:\n")
	if d.coverage["TypeScript"] || d.coverage["JavaScript"] {
		if !architecture.StudioTypeScriptReady(d.Path) {
			b.WriteString("    deny: []\n") // loops need the complete script analyzer
			return b.String()
		}
	}
	b.WriteString("    deny_cycles: true\n")
	return b.String()
}

var languageBases = map[string]string{"python": "src", "web": "src", "java": "src/main/java/app", "csharp": "src", "php": "src", "dart": "lib"}

func newPolicy(model, language string, on map[string]bool) (string, []string, error) {
	roles, blocked := planLayout(model)
	base, known := languageBases[language]
	if roles == nil || !known || model == "components" && language != "web" || strings.Contains(model, "-") {
		return "", nil, fmt.Errorf("invalid model or language / modèle ou langage invalide")
	}
	var b strings.Builder
	b.WriteString("version: 1\nrequire_coverage: true\nrecursive_patterns: true\ndynamic_imports: true\ncheck_relative_imports: true\n")
	if on["dynamic"] {
		b.WriteString("deny_unverifiable_dynamic_imports: true\n")
	}
	if on["coverage"] {
		fmt.Fprintf(&b, "coverage_scope: [\"%s/**\"]\n", base)
	}
	if language == "python" {
		b.WriteString("python_roots: [\"src\"]\n")
	}
	if language == "web" {
		b.WriteString("typescript_ast: true\n")
	}
	b.WriteString("groups:\n")
	var folders []string
	for _, role := range roles {
		folders = append(folders, base+"/"+role)
		fmt.Fprintf(&b, "  %s:\n    paths: [\"%s/%s/**\"]\n", role, base, role)
	}
	b.WriteString("rules:\n")
	for i, role := range roles {
		names, _ := json.Marshal(blocked[i])
		fmt.Fprintf(&b, "  %s:\n    deny_cycles: %v\n    deny: %s\n", role, on["cycles"], names)
		if on["reachable"] {
			fmt.Fprintf(&b, "    deny_reachable: %s\n", names)
		}
		if on["sql"] && language == "python" && role != "infrastructure" && role != "repositories" {
			b.WriteString("    deny_python_sql: true\n")
		}
		if on["http"] && language == "web" && i < 2 && role != "viewmodels" {
			b.WriteString("    deny_typescript_http: true\n    deny_imports: [\"axios\"]\n")
		}
	}
	return b.String(), folders, nil
}

// Only an empty directory (possibly initialized by Git) is a new project.
// An inventory without a supported language is not evidence of emptiness.
func emptyProject(root string) (bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false, err
	}
	return len(entries) == 0 || len(entries) == 1 && entries[0].Name() == ".git" && entries[0].IsDir(), nil
}

// prepareFolders creates the empty layers of a new project, and nothing else.
func prepareFolders(ctx context.Context, root string, folders []string, git bool) error {
	for _, dir := range folders {
		full := filepath.Join(root, filepath.FromSlash(dir))
		if real, err := filepath.EvalSymlinks(filepath.Dir(full)); err == nil && !under(filepath.ToSlash(real)+"/", filepath.ToSlash(root)) {
			return fmt.Errorf("linked folder / dossier lié : %s", dir)
		}
		if err := os.MkdirAll(full, 0755); err != nil {
			return err
		}
		if entries, err := os.ReadDir(full); err == nil && len(entries) == 0 {
			if err := os.WriteFile(filepath.Join(full, ".gitkeep"), nil, 0644); err != nil {
				return err
			}
		}
	}
	if git {
		if path, err := exec.LookPath("git"); err == nil && filepath.IsAbs(path) {
			return exec.CommandContext(ctx, path, "-C", root, "init", "-q").Run()
		}
	}
	return nil
}
