package discovery

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type Technology struct {
	Name       string   `json:"name"`
	Evidence   []string `json:"evidence"`
	Confidence string   `json:"confidence"`
}

type SuggestedCheck struct {
	ID         string   `json:"id"`
	Adapter    string   `json:"adapter"`
	Executable string   `json:"executable"`
	Args       []string `json:"args"`
	WorkingDir string   `json:"working_dir,omitempty"`
	Reason     string   `json:"reason"`
	Priority   int      `json:"priority"`
}

type Report struct {
	Root          string           `json:"root"`
	Technologies  []Technology     `json:"technologies"`
	Suggested     []SuggestedCheck `json:"suggested_checks"`
	PackageRoots  []string         `json:"package_roots"`
	DockerFiles   []string         `json:"docker_files"`
	CIWorkflows   []string         `json:"ci_workflows"`
	MigrationDirs []string         `json:"migration_dirs"`
	Warnings      []string         `json:"warnings,omitempty"`
}

type fileIndex struct {
	files map[string]struct{}
}

func Scan(root string) (Report, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	idx := fileIndex{files: map[string]struct{}{}}
	var packageRoots, dockerFiles, workflows, migrationDirs []string
	migrationSet := map[string]bool{}
	entries, manifests := 0, 0
	walkErr := filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsPermission(walkErr) {
				return nil
			}
			return walkErr
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		entries++
		if entries > 100000 {
			return fmt.Errorf("discovery metadata limit exceeded")
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			base := strings.ToLower(d.Name())
			if base == ".git" || base == ".devdoctor-state" || base == "node_modules" || base == "vendor" || base == "dist" || base == "build" || base == "coverage" || base == ".next" || base == ".cache" || base == ".venv" || base == "venv" || base == "__pycache__" || base == ".pytest_cache" {
				return filepath.SkipDir
			}
			// Discovery deliberately stays bounded in very deep generated trees.
			if strings.Count(rel, "/") > 8 {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		idx.files[rel] = struct{}{}
		low := strings.ToLower(rel)
		name := strings.ToLower(filepath.Base(rel))
		dir := filepath.ToSlash(filepath.Dir(rel))
		if name == "package.json" || name == "go.mod" || name == "pyproject.toml" || name == "requirements.txt" || name == "requirements.lock" || name == "pytest.ini" || name == "cargo.toml" {
			manifests++
			if manifests > 128 {
				return fmt.Errorf("discovery manifest limit exceeded")
			}
			packageRoots = append(packageRoots, normalizeDir(dir))
		}
		if name == "dockerfile" || strings.HasPrefix(name, "dockerfile.") || strings.Contains(name, "compose") && (strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")) {
			dockerFiles = append(dockerFiles, rel)
		}
		if strings.HasPrefix(low, ".github/workflows/") && (strings.HasSuffix(low, ".yml") || strings.HasSuffix(low, ".yaml")) {
			workflows = append(workflows, rel)
		}
		if strings.HasSuffix(low, ".sql") && (strings.Contains(low, "migration") || strings.Contains(low, "migrations")) {
			md := normalizeDir(dir)
			if !migrationSet[md] {
				migrationSet[md] = true
				migrationDirs = append(migrationDirs, md)
			}
		}
		return nil
	})
	if walkErr != nil {
		return Report{}, walkErr
	}
	packageRoots = uniqueRoots(packageRoots)
	dockerFiles = uniqueSorted(dockerFiles)
	workflows = uniqueSorted(workflows)
	migrationDirs = uniqueSorted(migrationDirs)

	for i, root := range packageRoots {
		if root == "" {
			packageRoots[i] = "."
		}
	}
	r := Report{Root: abs, PackageRoots: packageRoots, DockerFiles: dockerFiles, CIWorkflows: workflows, MigrationDirs: migrationDirs}
	addTech := func(name string, evidence ...string) {
		evidence = uniqueSorted(evidence)
		if len(evidence) == 0 {
			return
		}
		r.Technologies = append(r.Technologies, Technology{Name: name, Evidence: evidence, Confidence: "high"})
	}

	if idx.has("go.mod") {
		addTech("go", "go.mod")
		r.Suggested = append(r.Suggested,
			SuggestedCheck{ID: "go-test", Adapter: "generic", Executable: "go", Args: []string{"test", "./..."}, Reason: "go.mod detected", Priority: 30},
			SuggestedCheck{ID: "go-vet", Adapter: "generic", Executable: "go", Args: []string{"vet", "./..."}, Reason: "go.mod detected", Priority: 20},
		)
	}

	nodeRoots := rootsContaining(idx.files, "package.json")
	if len(nodeRoots) > 0 {
		addTech("node", pathsAtRoots(nodeRoots, "package.json")...)
		for _, pr := range nodeRoots {
			pkgPath := filepath.Join(abs, filepath.FromSlash(joinRel(pr, "package.json")))
			scripts := packageScripts(pkgPath)
			manager := packageManager(abs, pr, idx)
			if _, ok := scripts["test"]; ok {
				r.Suggested = append(r.Suggested, scriptCheck(pr, manager, "test", "test", "test script detected", 25))
			}
			if _, ok := scripts["typecheck"]; ok {
				r.Suggested = append(r.Suggested, scriptCheck(pr, manager, "typecheck", "typescript", "typecheck script detected", 30))
			} else if idx.has(joinRel(pr, "tsconfig.json")) {
				// Never use npm exec to resolve/install a missing compiler.
				// npm/pnpm use the existing project-local TypeScript dependency.
				executable, args := "node", []string{"node_modules/typescript/bin/tsc", "--noEmit"}
				if manager == "yarn" {
					executable, args = "yarn", []string{"exec", "tsc", "--noEmit"}
				}
				r.Suggested = append(r.Suggested, SuggestedCheck{ID: scopedID(pr, "typescript"), Adapter: "typescript", Executable: executable, Args: args, WorkingDir: normalizeDir(pr), Reason: "tsconfig.json detected; requires the installed project TypeScript compiler", Priority: 30})
			}
			if _, ok := scripts["lint"]; ok {
				r.Suggested = append(r.Suggested, scriptCheck(pr, manager, "lint", "eslint", "lint script detected", 20))
			}
		}
	}

	pythonFiles := findNames(idx.files, "pyproject.toml", "requirements.txt", "requirements.lock", "pytest.ini")
	addTech("python", pythonFiles...)
	var pytestEvidence []string
	pythonRoots := map[string]bool{}
	for _, evidence := range pythonFiles {
		pythonRoots[normalizeDir(filepath.ToSlash(filepath.Dir(evidence)))] = true
	}
	roots := make([]string, 0, len(pythonRoots))
	for root := range pythonRoots {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	for _, root := range roots {
		ini := joinRel(root, "pytest.ini")
		project := joinRel(root, "pyproject.toml")
		evidence := ""
		if idx.has(ini) {
			evidence = ini
		} else if idx.has(project) && hasPytestSection(filepath.Join(abs, filepath.FromSlash(project))) {
			evidence = project
		}
		if evidence != "" {
			pytestEvidence = append(pytestEvidence, evidence)
			executable := "python3"
			if runtime.GOOS == "windows" {
				executable = "python"
			}
			r.Suggested = append(r.Suggested, SuggestedCheck{ID: scopedID(root, "pytest"), Adapter: "generic", Executable: executable, Args: []string{"-m", "pytest"}, WorkingDir: root, Reason: "pytest configuration detected; review test environment before execution", Priority: 25})
		}
	}
	addTech("pytest", pytestEvidence...)
	if len(pytestEvidence) > 0 {
		r.Warnings = append(r.Warnings, "Python test suggestions require reviewed dependencies and an isolated test environment; discovery does not execute tests or install packages.")
	}

	tsconfigs := findSuffix(idx.files, "tsconfig.json")
	if len(tsconfigs) > 0 {
		addTech("typescript", tsconfigs...)
	}
	if ev := findNames(idx.files, "vite.config.js", "vite.config.ts", "vite.config.mjs", "vite.config.cjs"); len(ev) > 0 {
		addTech("vite", ev...)
	}
	if ev := findNames(idx.files, "playwright.config.ts", "playwright.config.js", "playwright.config.mjs"); len(ev) > 0 {
		addTech("playwright", ev...)
	}
	if ev := findNames(idx.files, "vitest.config.ts", "vitest.config.js", "jest.config.js", "jest.config.ts"); len(ev) > 0 {
		addTech("javascript-tests", ev...)
	}
	if len(dockerFiles) > 0 {
		addTech("docker", dockerFiles...)
	}
	if len(workflows) > 0 {
		addTech("github-actions", workflows...)
	}
	if len(migrationDirs) > 0 {
		ev := make([]string, 0, len(migrationDirs))
		for _, d := range migrationDirs {
			ev = append(ev, d)
		}
		addTech("postgresql-migrations", ev...)
	}
	if ev := findNames(idx.files, ".semgrep.yml", ".semgrep.yaml", "semgrep.yml", "semgrep.yaml"); len(ev) > 0 {
		addTech("semgrep", ev...)
	}
	if ev := findNames(idx.files, ".gitleaks.toml", "gitleaks.toml"); len(ev) > 0 {
		addTech("gitleaks", ev...)
	}

	sort.Slice(r.Technologies, func(i, j int) bool { return r.Technologies[i].Name < r.Technologies[j].Name })
	r.Suggested = dedupeChecks(r.Suggested)
	sort.Slice(r.Suggested, func(i, j int) bool {
		if r.Suggested[i].Priority != r.Suggested[j].Priority {
			return r.Suggested[i].Priority > r.Suggested[j].Priority
		}
		return r.Suggested[i].ID < r.Suggested[j].ID
	})
	if len(r.Suggested) == 0 {
		r.Warnings = append(r.Warnings, "no deterministic check could be suggested; configure generic commands explicitly")
	}
	return r, nil
}

func RenderConfig(r Report, projectID, projectName string) string {
	return RenderConfigParallel(r, projectID, projectName, 2)
}

// RenderConfigParallel allows a caller to select a validated worker limit.
func RenderConfigParallel(r Report, projectID, projectName string, parallel int) string {
	if strings.TrimSpace(projectID) == "" {
		projectID = sanitizeID(filepath.Base(r.Root))
		if projectID == "" {
			projectID = "project"
		}
	}
	if strings.TrimSpace(projectName) == "" {
		projectName = filepath.Base(r.Root)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "version: 1\nproject:\n  id: %s\n  name: %s\ndefault_profile: local\nexecution:\n  max_parallel: %d\n  state_dir: .devdoctor-state\nlogging:\n  level: info\n  format: text\nprofiles:\n  local:\n    description: Local development workstation\n    enabled: true\n  ci:\n    description: Continuous integration\n    enabled: true\nchecks:\n", yamlScalar(projectID), yamlScalar(projectName), parallel)
	for _, c := range r.Suggested {
		fmt.Fprintf(&b, "  %s:\n    adapter: %s\n    priority: %d\n    command:\n      executable: %s\n", c.ID, c.Adapter, c.Priority, yamlScalar(c.Executable))
		if len(c.Args) > 0 {
			fmt.Fprintf(&b, "      args: [%s]\n", quoteList(c.Args))
		}
		if c.WorkingDir != "" && c.WorkingDir != "." {
			fmt.Fprintf(&b, "      working_dir: %s\n", yamlScalar(c.WorkingDir))
		}
		fmt.Fprintf(&b, "    depends_on: []\n    timeout:\n      hard: 10m\n    retry:\n      max_attempts: 1\n")
	}
	b.WriteString("preflight:\n  disk_min_mb: 100\n  tools:\n")
	tools := map[string]bool{"git": true}
	for _, c := range r.Suggested {
		if strings.TrimSpace(c.Executable) != "" {
			tools[c.Executable] = true
		}
	}
	toolIDs := make([]string, 0, len(tools))
	for tool := range tools {
		toolIDs = append(toolIDs, tool)
	}
	sort.Strings(toolIDs)
	for _, tool := range toolIDs {
		args, contains := versionProbe(tool)
		fmt.Fprintf(&b, "    %s:\n      executable: %s\n", sanitizeID(tool), yamlScalar(tool))
		if len(args) > 0 {
			fmt.Fprintf(&b, "      version_args: [%s]\n", quoteList(args))
		}
		if contains != "" {
			fmt.Fprintf(&b, "      version_contains: %s\n", yamlScalar(contains))
		}
		b.WriteString("      required: true\n")
	}
	b.WriteString("  variables: {}\n  services: {}\n  paths:\n    repository:\n      path: .\n      required: true\n      writable: true\npolicies:\n  architecture: \"\"\n  certification: \"\"\n")
	return b.String()
}

func versionProbe(executable string) ([]string, string) {
	switch strings.ToLower(strings.TrimSpace(executable)) {
	case "git":
		return []string{"--version"}, "git version"
	case "go":
		return []string{"version"}, "go version"
	case "node", "npm", "pnpm", "yarn", "npx":
		return []string{"--version"}, ""
	default:
		return []string{"--version"}, ""
	}
}

func (i fileIndex) has(rel string) bool { _, ok := i.files[filepath.ToSlash(rel)]; return ok }
func normalizeDir(d string) string {
	d = filepath.ToSlash(d)
	if d == "." || d == "" {
		return ""
	}
	return strings.Trim(d, "/")
}
func joinRel(root, name string) string {
	if root == "" {
		return name
	}
	return filepath.ToSlash(filepath.Join(root, name))
}
func rootsContaining(files map[string]struct{}, name string) []string {
	var out []string
	for p := range files {
		if strings.EqualFold(filepath.Base(p), name) {
			out = append(out, normalizeDir(filepath.ToSlash(filepath.Dir(p))))
		}
	}
	return uniqueRoots(out)
}
func pathsAtRoots(roots []string, name string) []string {
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		out = append(out, joinRel(r, name))
	}
	return out
}
func findSuffix(files map[string]struct{}, suffix string) []string {
	var out []string
	for p := range files {
		if strings.HasSuffix(strings.ToLower(p), strings.ToLower(suffix)) {
			out = append(out, p)
		}
	}
	return uniqueSorted(out)
}
func findNames(files map[string]struct{}, names ...string) []string {
	set := map[string]bool{}
	for _, n := range names {
		set[strings.ToLower(n)] = true
	}
	var out []string
	for p := range files {
		if set[strings.ToLower(filepath.Base(p))] {
			out = append(out, p)
		}
	}
	return uniqueSorted(out)
}
func uniqueRoots(in []string) []string {
	out := uniqueSorted(in)
	for _, v := range in {
		if v == "" {
			return append([]string{""}, out...)
		}
	}
	return out
}
func uniqueSorted(in []string) []string {
	set := map[string]bool{}
	for _, v := range in {
		if v != "" && !set[v] {
			set[v] = true
		}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Recognize explicit pytest configuration without importing project code or
// interpreting arbitrary TOML values. Limit discovery reads to 1 MiB.
func hasPytestSection(path string) bool {
	data, err := readManifest(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(strings.SplitN(line, "#", 2)[0]) == "[tool.pytest.ini_options]" {
			return true
		}
	}
	return false
}

// Only small regular manifests are read. No source, script or dependency is executed.
func readManifest(path string) ([]byte, error) {
	const max = 1 << 20
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > max {
		return nil, fmt.Errorf("manifest unavailable or exceeds limit")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err = f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("manifest is not regular")
	}
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || len(data) > max {
		return nil, fmt.Errorf("manifest read limit exceeded")
	}
	return data, nil
}
func packageScripts(path string) map[string]string {
	b, err := readManifest(path)
	if err != nil {
		return nil
	}
	var p struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(b, &p) != nil {
		return nil
	}
	return p.Scripts
}
func packageManager(root, pr string, idx fileIndex) string {
	if idx.has(joinRel(pr, "pnpm-lock.yaml")) {
		return "pnpm"
	}
	if idx.has(joinRel(pr, "yarn.lock")) {
		return "yarn"
	}
	return "npm"
}
func scriptCheck(pr, manager, script, adapter, reason string, priority int) SuggestedCheck {
	return SuggestedCheck{ID: scopedID(pr, script), Adapter: adapter, Executable: manager, Args: []string{"run", script}, WorkingDir: normalizeDir(pr), Reason: reason, Priority: priority}
}
func scopedID(root, id string) string {
	if root == "" {
		return id
	}
	prefix := sanitizeID(root)
	if prefix == "" {
		prefix = "scope"
	}
	return prefix + "-" + id
}
func sanitizeID(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	var b strings.Builder
	lastDash := false
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
func dedupeChecks(in []SuggestedCheck) []SuggestedCheck {
	out := make([]SuggestedCheck, 0, len(in))
	seen := map[string]bool{}
	for _, c := range in {
		id := c.ID
		n := 2
		for seen[id] {
			id = fmt.Sprintf("%s-%d", c.ID, n)
			n++
		}
		c.ID = id
		seen[id] = true
		out = append(out, c)
	}
	return out
}
func quoteList(values []string) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(out, ", ")
}
func yamlScalar(v string) string {
	if v == "" {
		return `""`
	}
	safe := true
	for _, r := range v {
		if !(r == '-' || r == '_' || r == '.' || r == '/' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			safe = false
			break
		}
	}
	if safe {
		first := rune(v[0])
		lower := strings.ToLower(v)
		ambiguous := !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || first == '_') ||
			lower == "true" || lower == "false" || lower == "null" || lower == "yes" || lower == "no" || lower == "on" || lower == "off"
		if !ambiguous {
			return v
		}
	}
	return fmt.Sprintf("%q", v)
}
