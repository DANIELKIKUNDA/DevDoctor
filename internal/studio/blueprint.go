package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

//go:embed blueprint.html blueprint.css blueprint.js
var planAssets embed.FS
var chooseBlueprintFolder func(bool) (string, error)

type planInput struct {
	Profile string
	Mode    string
	Lang    string
	Pin     string
}

type projectPlan struct {
	Version int
	Choices planInput
	Policy  string
	Brief   string
	Roles   []string
}

type planReply struct {
	State    string
	Pin      string
	Plan     *projectPlan
	Report   *architecture.Report
	Evidence *architecture.AnalyzerEvidence
}

var instructionFiles = []string{"AGENTS.md", "CLAUDE.md", ".github/copilot-instructions.md"}

// planLayout lists the layers of a model and what each one must not use.
func planLayout(profile string) (roles []string, blocked [][]string) {
	switch profile {
	case "clean-python", "clean-web", "clean":
		return []string{"domain", "application", "infrastructure", "api"},
			[][]string{{"application", "infrastructure", "api"}, {"infrastructure", "api"}, {"api"}, {"infrastructure"}}
	case "mvvm":
		return []string{"views", "viewmodels", "models", "services"},
			[][]string{{"services"}, {"views"}, {"views", "viewmodels", "services"}, {"views", "viewmodels"}}
	case "mvc-python", "mvc":
		return []string{"views", "controllers", "models", "repositories"},
			[][]string{{"repositories"}, {"views"}, {"views", "controllers", "repositories"}, {"views", "controllers"}}
	case "components":
		return []string{"pages", "components", "hooks", "services"},
			[][]string{{"services"}, {"pages", "services"}, {"pages", "components"}, {"pages", "components", "hooks"}}
	}
	return nil, nil
}

func makePlan(in planInput) (*projectPlan, error) {
	in.Pin = ""
	en := in.Lang == "en"
	if (!en && in.Lang != "fr") || (in.Mode != "direct" && in.Mode != "paths") {
		return nil, errors.New("invalid plan options")
	}
	p := &projectPlan{Version: 1, Choices: in}
	var blocked [][]string
	if p.Roles, blocked = planLayout(in.Profile); p.Roles == nil {
		return nil, errors.New("invalid profile")
	}
	py := strings.HasSuffix(in.Profile, "-python")
	p.Policy = "version: 1\nrequire_coverage: true\nrecursive_patterns: true\ncoverage_scope: [\"**/*\"]\ndynamic_imports: true\ndeny_unverifiable_dynamic_imports: true\n"
	stack := "JavaScript / TypeScript"
	if py {
		p.Policy += "python_roots: [\"src\"]\n"
		stack = "Python"
	} else {
		p.Policy += "typescript_ast: true\n"
	}
	p.Policy += "groups:\n"
	for _, role := range p.Roles {
		p.Policy += fmt.Sprintf("  %s:\n    paths: [\"src/%s/**\"]\n", role, role)
	}
	p.Policy += "rules:\n"
	kind := "deny"
	if in.Mode == "paths" {
		kind = "deny_reachable"
	}
	for i, role := range p.Roles {
		names, _ := json.Marshal(blocked[i])
		p.Policy += fmt.Sprintf("  %s:\n    deny_cycles: true\n    deny: %s\n", role, names)
		if kind == "deny_reachable" {
			p.Policy += fmt.Sprintf("    deny_reachable: %s\n", names)
		}
		if py && role != "infrastructure" && role != "repositories" {
			p.Policy += "    deny_python_sql: true\n"
		}
		if !py && i < 2 && role != "viewmodels" {
			p.Policy += "    deny_typescript_http: true\n    deny_imports: [\"axios\"]\n"
		}
	}
	if _, err := config.ParseArchitecturePolicy([]byte(p.Policy)); err != nil {
		return nil, err
	}
	p.Brief = "# DevDoctor · " + in.Profile + " · " + stack + "\n\n" + localized(en,
		"Avant de coder, indique où vivra chaque responsabilité, les dépendances interdites et le test métier attendu. Demande une décision humaine en cas de conflit. Travaille uniquement dans Project. Ne change ni les consignes, ni les règles, ni les attentes pour faire passer un contrôle.\n\nPlace les sources dans les quatre dossiers indiqués. Évite les cycles et les imports calculés. deny interdit les imports directs. deny_reachable interdit aussi les chemins indirects résolus. Respecte les interdictions SQL ou HTTP indiquées. Ne remplis pas les rôles absents avec des fichiers factices.\n\nAprès chaque lot, indique les fichiers modifiés, les tests réellement exécutés et les incertitudes. Demande au responsable de lancer Contrôler dans DevDoctor avant de poursuivre. Corrige chaque écart puis fais rejouer les contrôles. Une couverture partielle suspend la livraison. Une analyse statique ne prouve pas le résultat métier.",
		"Before coding, state the responsibilities, forbidden dependencies and expected business test. Ask the owner about conflicts. Work only in Project. Never edit instructions, rules or expectations to pass a check.\n\nPlace sources in the four listed folders. Avoid cycles and computed imports. deny forbids direct imports. deny_reachable also forbids resolved indirect paths. Respect the listed SQL or HTTP restrictions. Never add dummy files to fill missing roles.\n\nAfter each change, report changed files, tests actually run and uncertainties. Ask the owner to run Check in DevDoctor before proceeding. Fix each finding and request another check. Partial coverage holds delivery. Static analysis cannot prove business outcomes.") + "\n\n~~~yaml\n" + p.Policy + "~~~\n"
	return p, nil
}

func (p *projectPlan) digest() string {
	data, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// Create only in an explicitly chosen empty directory. Never remove a tree
// on failure, as another process may have written to it in the meantime.
func installPlan(root projectRoot, p *projectPlan) error {
	entries, err := os.ReadDir(root.root)
	if err != nil || len(entries) != 0 || !root.valid() {
		return errors.New("empty folder required / dossier vide requis")
	}
	dir := filepath.Join(root.root, "Project")
	control := filepath.Join(root.root, "Control")
	for _, path := range []string{control, dir, filepath.Join(dir, "src"), filepath.Join(dir, ".github")} {
		if err := os.Mkdir(path, 0700); err != nil {
			return err
		}
	}
	for _, role := range p.Roles {
		if err := os.Mkdir(filepath.Join(dir, "src", role), 0700); err != nil {
			return err
		}
	}
	for _, name := range instructionFiles {
		if err := writeNew(filepath.Join(dir, name), []byte(p.Brief)); err != nil {
			return err
		}
	}
	if err := writeNew(filepath.Join(control, "architecture.yaml"), []byte(p.Policy)); err != nil {
		return err
	}
	data, _ := json.Marshal(p)
	return writeNew(filepath.Join(control, "plan.json"), data)
}

func exactFile(path string, want []byte) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
		return false
	}
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}

func readPlan(root projectRoot, pin string) (*projectPlan, error) {
	bad := errors.New("contract or instructions changed / contrat ou consignes modifiés")
	if !root.valid() || len(pin) != 64 {
		return nil, bad
	}
	for _, name := range []string{"Control", "Project", "Project/.github", "Project/src"} {
		d, err := os.Lstat(filepath.Join(root.root, name))
		if err != nil || !d.IsDir() || d.Mode()&os.ModeSymlink != 0 {
			return nil, bad
		}
	}
	file := filepath.Join(root.root, "Control", "plan.json")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 32768 {
		return nil, bad
	}
	data, err := os.ReadFile(file)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != pin {
		return nil, bad
	}
	var saved projectPlan
	if json.Unmarshal(data, &saved) != nil {
		return nil, bad
	}
	p, err := makePlan(saved.Choices)
	if err != nil || p.digest() != pin || !exactFile(filepath.Join(root.root, "Control", "architecture.yaml"), []byte(p.Policy)) {
		return nil, bad
	}
	for _, name := range instructionFiles {
		if !exactFile(filepath.Join(root.root, "Project", name), []byte(p.Brief)) {
			return nil, bad
		}
	}
	return p, nil
}

func verifyPlan(ctx context.Context, root projectRoot, pin string) (planReply, error) {
	p, err := readPlan(root, pin)
	if err != nil {
		return planReply{}, err
	}
	policy, err := config.ParseArchitecturePolicy([]byte(p.Policy))
	if err != nil {
		return planReply{}, err
	}
	dir := filepath.Join(root.root, "Project")
	ctx, cancel := context.WithTimeout(ctx, 85*time.Second)
	defer cancel()
	if err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("linked path / chemin lié")
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", ".devdoctor-state", "__pycache__", ".venv":
				return filepath.SkipDir
			}
		} else if !d.Type().IsRegular() {
			return errors.New("irregular file / fichier spécial")
		}
		return ctx.Err()
	}); err != nil {
		return planReply{}, err
	}
	r, evidence, err := architecture.TrialWithEvidence(ctx, dir, policy)
	if err != nil {
		return planReply{}, err
	}
	if _, err = readPlan(root, pin); err != nil {
		return planReply{}, err
	}
	state := "clear"
	// Unlinked imports may be external, missing or ambiguous.
	if evidence.Dynamic > 0 || evidence.Unlinked > 0 {
		state = "partial"
	}
	if r.Inventory.ScopeStatus != "complete" || r.CheckedFiles == 0 || r.Inventory.ExcludedFiles != 0 {
		state = "partial"
	}
	for _, file := range r.Inventory.CheckedPaths {
		ext := strings.ToLower(filepath.Ext(file))
		py := strings.HasSuffix(p.Choices.Profile, "-python")
		if (py && ext != ".py") || (!py && !strings.Contains("|.js|.ts|.jsx|.tsx|.mjs|.cjs|.mts|.cts|", "|"+ext+"|")) {
			state = "partial"
		}
	}
	for _, f := range r.Findings {
		if f.Code != "ARCH_EMPTY_COVERAGE" && f.Code != "ARCH_COVERAGE_SCOPE_EMPTY" {
			state = "blocked"
		} else if state == "clear" {
			state = "partial"
		}
	}
	if state == "clear" && r.Violations != 0 {
		state = "blocked"
	}
	return planReply{state, pin, p, &r, &evidence}, nil
}

func planHandler(root projectRoot, host, prefix string, confirm func(context.Context, string) (bool, error)) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setStudioHeaders(w)
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if r.Method == "GET" {
			switch path {
			case "":
				path = "blueprint.html"
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			case "blueprint.js":
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			case "blueprint.css":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
			default:
				http.NotFound(w, r)
				return
			}
			b, _ := planAssets.ReadFile(path)
			_, _ = w.Write(b)
			return
		}
		if !validStudioPost(r, host) || (path != "preview" && path != "create" && path != "check") {
			http.Error(w, "Forbidden", 403)
			return
		}
		var in planInput
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid request", 400)
			return
		}
		if path != "preview" {
			if !mu.TryLock() {
				http.Error(w, "Busy / Occupé", 409)
				return
			}
			defer mu.Unlock()
		}
		var out planReply
		var err error
		if path == "check" {
			out, err = verifyPlan(r.Context(), root, in.Pin)
		} else {
			p, e := makePlan(in)
			if e != nil {
				http.Error(w, "Invalid options", 400)
				return
			}
			out = planReply{"preview", p.digest(), p, nil, nil}
			if confirm == nil {
				out.State = "terminal"
			}
			if path == "create" {
				if confirm == nil || in.Pin != p.digest() {
					http.Error(w, "Preview required", 409)
					return
				}
				msg := localized(in.Lang == "en", "Créer Project et Control dans ce dossier vide ?", "Create Project and Control in this empty folder?")
				ok, e := confirm(r.Context(), fmt.Sprintf("%s\n%s\n%s · %s · %s\nSHA-256\n%s", msg, displayPlain(root.root, 1024), in.Profile, in.Mode, in.Lang, in.Pin))
				if e != nil || !ok || r.Context().Err() != nil {
					http.Error(w, "Annulé / Cancelled", 409)
					return
				}
				err = installPlan(root, p)
				out.State = "created"
			}
		}
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
}

// Blueprint takes a workspace, never a candidate-supplied command or path.
func Blueprint(ctx context.Context, path string, explicit bool, args []string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(stderr, err)
		return 2
	}
	usage := errors.New("--project WORKSPACE blueprint [preview PROFILE direct|paths | create PROFILE direct|paths PIN | check PIN]")
	var confirm func(context.Context, string) (bool, error)
	var open func(string) error
	if !explicit {
		if len(args) != 0 || chooseBlueprintFolder == nil {
			return fail(usage)
		}
		selected, err := chooseBlueprintFolder(english(ctx))
		if err != nil {
			return fail(err)
		}
		if selected == "" {
			return 0
		}
		path, confirm, open = selected, desktopConfirm, desktopOpenBrowser
	}
	c, err := newCatalog([]string{path})
	if err != nil {
		return fail(err)
	}
	root := c.roots[0]
	if len(args) == 0 {
		err = serveStudioAuto(context.WithValue(ctx, planSessionKey{}, true), func(host, prefix string) http.Handler {
			return planHandler(root, host, prefix, confirm)
		}, stdout, open)
		if err != nil {
			return fail(err)
		}
		return 0
	}
	var out planReply
	if len(args) == 2 && args[0] == "check" {
		out, err = verifyPlan(ctx, root, args[1])
		if err != nil {
			return fail(err)
		}
	} else if (len(args) == 3 && args[0] == "preview") || (len(args) == 4 && args[0] == "create") {
		p, e := makePlan(planInput{Profile: args[1], Mode: args[2], Lang: localized(english(ctx), "fr", "en")})
		if e != nil {
			return fail(e)
		}
		out = planReply{"preview", p.digest(), p, nil, nil}
		if args[0] == "create" {
			if args[3] != p.digest() {
				return fail(errors.New("preview mismatch / aperçu différent"))
			}
			if e := installPlan(root, p); e != nil {
				return fail(e)
			}
			out.State = "created"
		}
	} else {
		return fail(usage)
	}
	if err := json.NewEncoder(stdout).Encode(out); err != nil {
		return fail(err)
	}
	switch out.State {
	case "blocked":
		return 10
	case "partial":
		return 14
	default:
		return 0
	}
}

type planSessionKey struct{}
