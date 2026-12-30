package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
)

// Choice is one prefilled answer of the short assistant.
type Choice struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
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
	d := Detection{Name: filepath.Base(root), Path: root, Files: s.Coverage.SourceFiles, Languages: []string{}, coverage: map[string]bool{}}
	for name, l := range s.Coverage.Languages {
		d.coverage[name] = l.Discovered > l.Unsupported
		if name != "HTML" && name != "CSS" && name != "SQL" && name != "Shell" && name != "Batch" && name != "PowerShell" {
			d.Languages = append(d.Languages, name)
		}
	}
	sort.Slice(d.Languages, func(i, j int) bool {
		a, b := s.Coverage.Languages[d.Languages[i]].Discovered, s.Coverage.Languages[d.Languages[j]].Discovered
		return a > b || a == b && d.Languages[i] < d.Languages[j]
	})
	if data, err := os.ReadFile(filepath.Join(root, ".git", "config")); err == nil {
		d.Git, d.GitHub = true, strings.Contains(string(data), "github.com")
	}
	if d.New = len(d.Languages) == 0; d.New {
		d.Models = newModels(en)
		return d, nil
	}
	if p := s.recommended(); p != nil {
		d.proposal = p
		name := presetNames[p.Preset]
		folders := []string{}
		for _, paths := range p.Groups {
			folders = append(folders, paths...)
		}
		sort.Strings(folders)
		more := ""
		if len(folders) > 4 {
			more = fmt.Sprintf(" + %d", len(folders)-4)
			folders = folders[:4]
		}
		d.Models = append(d.Models, Choice{"detected", localized(en, name[0], name[1]), localized(en, "Détectée dans : ", "Found in: ") + strings.Join(folders, ", ") + more})
	}
	d.Models = append(d.Models, Choice{"basic", localized(en, "Protection de base", "Basic protection"),
		localized(en, "Sans couches : repère les dépendances en boucle et les imports introuvables.", "No layers: finds dependency loops and missing imports.")})
	return d, nil
}

func newModels(en bool) []Choice {
	return []Choice{
		{"clean", localized(en, "Clean Architecture", "Clean Architecture"), localized(en, "Le métier reste séparé de la technique. Conseillé pour un logiciel de gestion.", "Business rules stay apart from technical code. Recommended for business software.")},
		{"mvc", "MVC", localized(en, "Vues, contrôleurs, modèles. Simple et connu.", "Views, controllers, models. Simple and well known.")},
		{"mvvm", "MVVM", localized(en, "Pour une application mobile ou de bureau.", "For a mobile or desktop application.")},
		{"components", localized(en, "Composants", "Components"), localized(en, "Pour un site ou une interface web.", "For a website or a web interface.")},
	}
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
		policy, dirs, err := newPolicy(r.Model, r.Language, strict)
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
		p.StrictPaths = strict && (p.TypeScriptAST || !s.scripts())
		preview, err := s.Propose(p)
		if err != nil {
			return c, nil, err
		}
		c.Policy, c.Model = preview.YAML, p.Preset
	case r.Model == "basic":
		c.Policy = d.basicPolicy(strict)
	default:
		return c, nil, fmt.Errorf("invalid model / modèle invalide")
	}
	if _, err := config.ParseArchitecturePolicy([]byte(c.Policy)); err != nil {
		return c, nil, err
	}
	return c, folders, nil
}

func (d Detection) basicPolicy(strict bool) string {
	var b strings.Builder
	b.WriteString("version: 1\nrequire_coverage: true\nrecursive_patterns: true\ndynamic_imports: true\n")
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

func newPolicy(model, language string, strict bool) (string, []string, error) {
	roles, blocked := planLayout(model)
	base, known := languageBases[language]
	if roles == nil || !known || model == "components" && language != "web" || strings.Contains(model, "-") {
		return "", nil, fmt.Errorf("invalid model or language / modèle ou langage invalide")
	}
	var b strings.Builder
	b.WriteString("version: 1\nrequire_coverage: true\nrecursive_patterns: true\ndynamic_imports: true\n")
	if strict {
		fmt.Fprintf(&b, "deny_unverifiable_dynamic_imports: true\ncoverage_scope: [\"%s/**\"]\n", base)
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
		fmt.Fprintf(&b, "  %s:\n    deny_cycles: true\n    deny: %s\n", role, names)
		if strict {
			fmt.Fprintf(&b, "    deny_reachable: %s\n", names)
		}
		if language == "python" && role != "infrastructure" && role != "repositories" {
			b.WriteString("    deny_python_sql: true\n")
		}
		if language == "web" && i < 2 && role != "viewmodels" {
			b.WriteString("    deny_typescript_http: true\n    deny_imports: [\"axios\"]\n")
		}
	}
	return b.String(), folders, nil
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
