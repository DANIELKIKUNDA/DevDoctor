package change

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type FileChange struct {
	Status    string   `json:"status"`
	Path      string   `json:"path"`
	OldPath   string   `json:"old_path,omitempty"`
	Sensitive []string `json:"sensitive,omitempty"`
	InScope   bool     `json:"in_scope"`
}
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
	Evidence string `json:"evidence,omitempty"`
}
type Report struct {
	Baseline     string       `json:"baseline"`
	Branch       string       `json:"branch"`
	Head         string       `json:"head"`
	Dirty        bool         `json:"dirty"`
	Changes      []FileChange `json:"changes"`
	Findings     []Finding    `json:"findings"`
	ChangedCount int          `json:"changed_count"`
	GeneratedAt  time.Time    `json:"generated_at"`
	HasBlocking  bool         `json:"has_blocking"`
}

func Analyze(ctx context.Context, root, base string, scopes []string) (Report, error) {
	if strings.TrimSpace(base) == "" {
		base = "HEAD"
	}
	r := Report{Baseline: base, GeneratedAt: time.Now().UTC()}
	var err error
	if r.Branch, err = git(ctx, root, "rev-parse", "--abbrev-ref", "HEAD"); err != nil {
		return r, err
	}
	if r.Head, err = git(ctx, root, "rev-parse", "HEAD"); err != nil {
		return r, err
	}
	status, err := git(ctx, root, "status", "--porcelain=v1")
	if err != nil {
		return r, err
	}
	r.Dirty = strings.TrimSpace(status) != ""
	nameStatus, err := git(ctx, root, "diff", "--name-status", "-M", base, "--")
	if err != nil {
		return r, fmt.Errorf("git diff name-status: %w", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(nameStatus), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		fc := FileChange{Status: parts[0], Path: normalize(parts[len(parts)-1]), InScope: inScope(parts[len(parts)-1], scopes)}
		if strings.HasPrefix(parts[0], "R") && len(parts) >= 3 {
			fc.OldPath = normalize(parts[1])
		}
		fc.Sensitive = classifySensitive(fc.Path)
		r.Changes = append(r.Changes, fc)
		if len(scopes) > 0 && !fc.InScope {
			r.Findings = append(r.Findings, Finding{Code: "GIT_OUT_OF_SCOPE", Severity: "warning", Path: fc.Path, Message: "changed file is outside declared scope"})
		}
		for _, tag := range fc.Sensitive {
			r.Findings = append(r.Findings, Finding{Code: "GIT_SENSITIVE_" + strings.ToUpper(tag), Severity: "info", Path: fc.Path, Message: "sensitive change area: " + tag})
		}
	}
	untracked, err := untrackedFiles(ctx, root)
	if err != nil {
		return r, err
	}
	known := make(map[string]bool, len(r.Changes))
	for _, change := range r.Changes {
		known[change.Path] = true
	}
	for _, path := range untracked {
		if known[path] {
			continue
		}
		fc := FileChange{Status: "A", Path: path, InScope: inScope(path, scopes), Sensitive: classifySensitive(path)}
		r.Changes = append(r.Changes, fc)
		if len(scopes) > 0 && !fc.InScope {
			r.Findings = append(r.Findings, Finding{Code: "GIT_OUT_OF_SCOPE", Severity: "warning", Path: fc.Path, Message: "untracked file is outside declared scope"})
		}
		for _, tag := range fc.Sensitive {
			r.Findings = append(r.Findings, Finding{Code: "GIT_SENSITIVE_" + strings.ToUpper(tag), Severity: "info", Path: fc.Path, Message: "sensitive change area: " + tag})
		}
		if findings, scanErr := scanUntrackedFile(root, path); scanErr == nil {
			r.Findings = append(r.Findings, findings...)
		}
	}
	r.ChangedCount = len(r.Changes)
	diff, err := git(ctx, root, "diff", "--unified=1", base, "--")
	if err != nil {
		return r, err
	}
	r.Findings = append(r.Findings, scanDiff(diff)...)
	for _, f := range r.Findings {
		if f.Severity == "error" || f.Severity == "critical" {
			r.HasBlocking = true
		}
	}
	sort.Slice(r.Changes, func(i, j int) bool { return r.Changes[i].Path < r.Changes[j].Path })
	sort.Slice(r.Findings, func(i, j int) bool {
		if r.Findings[i].Severity != r.Findings[j].Severity {
			return rank(r.Findings[i].Severity) > rank(r.Findings[j].Severity)
		}
		if r.Findings[i].Path != r.Findings[j].Path {
			return r.Findings[i].Path < r.Findings[j].Path
		}
		return r.Findings[i].Code < r.Findings[j].Code
	})
	return r, nil
}
func git(ctx context.Context, root string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Dir = root
	b, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(b)))
	}
	return strings.TrimSpace(string(b)), nil
}
func untrackedFiles(ctx context.Context, root string) ([]string, error) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git status untracked: %w", err)
	}
	var out []string
	for _, record := range strings.Split(string(b), "\x00") {
		if strings.HasPrefix(record, "?? ") {
			path := normalize(strings.TrimPrefix(record, "?? "))
			if path != "" {
				out = append(out, path)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

func scanUntrackedFile(root, rel string) ([]Finding, error) {
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.IndexByte(string(b), 0) >= 0 {
		return nil, nil
	}
	var diff strings.Builder
	fmt.Fprintf(&diff, "+++ b/%s\n", rel)
	for _, line := range strings.Split(string(b), "\n") {
		diff.WriteByte('+')
		diff.WriteString(line)
		diff.WriteByte('\n')
	}
	return scanDiff(diff.String()), nil
}

func normalize(p string) string { return filepath.ToSlash(strings.TrimSpace(p)) }
func inScope(p string, scopes []string) bool {
	if len(scopes) == 0 {
		return true
	}
	p = normalize(p)
	for _, s := range scopes {
		s = normalize(s)
		if strings.HasSuffix(s, "/**") {
			if strings.HasPrefix(p, strings.TrimSuffix(s, "**")) {
				return true
			}
		} else if ok, _ := filepath.Match(filepath.FromSlash(s), filepath.FromSlash(p)); ok {
			return true
		} else if p == s {
			return true
		}
	}
	return false
}
func classifySensitive(p string) []string {
	l := strings.ToLower(normalize(p))
	var out []string
	if strings.Contains(l, "migration") || strings.HasSuffix(l, ".sql") {
		out = append(out, "migration")
	}
	if strings.HasPrefix(l, ".github/") || strings.Contains(l, "ci.") {
		out = append(out, "ci")
	}
	if strings.Contains(l, "security") || strings.Contains(l, "semgrep") || strings.Contains(l, "gitleaks") || strings.Contains(l, "trivy") {
		out = append(out, "security")
	}
	if strings.Contains(l, "docker") || strings.Contains(l, "deploy") || strings.Contains(l, "k8s") || strings.Contains(l, "helm") {
		out = append(out, "deployment")
	}
	if strings.HasSuffix(l, "package.json") || strings.HasSuffix(l, "package-lock.json") || strings.HasSuffix(l, "pnpm-lock.yaml") || strings.HasSuffix(l, "yarn.lock") || strings.HasSuffix(l, "go.mod") || strings.HasSuffix(l, "go.sum") {
		out = append(out, "dependency")
	}
	return out
}

var (
	jsTestDisablePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^\+\s*(?:test|it|describe)\.(?:skip|only)\s*\(`),
		regexp.MustCompile(`(?i)^\+\s*(?:test|it|describe)\.(?:skip|only)\b`),
	}
	goTestDisablePattern      = regexp.MustCompile(`^\+\s*[A-Za-z_][A-Za-z0-9_]*\.Skip(?:Now|f)?\s*\(`)
	pythonTestDisablePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^\+\s*@pytest\.mark\.(?:skip|skipif)\b`),
		regexp.MustCompile(`(?i)^\+\s*@unittest\.skip(?:If|Unless)?\s*\(`),
	}
	tsIgnorePattern      = regexp.MustCompile(`(?i)^\+.*@ts-ignore`)
	eslintDisablePattern = regexp.MustCompile(`(?i)^\+.*eslint-disable`)
	ciWeakeningPatterns  = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^\+.*continue-on-error:\s*true`),
		regexp.MustCompile(`(?i)^\+.*allow_failure\s*[:=]\s*true`),
	}
	noVerifyPattern = regexp.MustCompile(`(?i)^\+.*--no-verify`)
)

func weakeningFinding(path, line string) (Finding, bool) {
	if !strings.HasPrefix(line, "+") || strings.HasPrefix(line, "+++") {
		return Finding{}, false
	}
	ext := strings.ToLower(filepath.Ext(path))
	lowerPath := strings.ToLower(normalize(path))
	code := "GIT_VALIDATION_WEAKENING"
	disabled := false

	switch ext {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		for _, re := range jsTestDisablePatterns {
			if re.MatchString(line) {
				disabled = true
				break
			}
		}
		if tsIgnorePattern.MatchString(line) || eslintDisablePattern.MatchString(line) {
			disabled = true
		}
	case ".go":
		disabled = goTestDisablePattern.MatchString(line)
	case ".py":
		for _, re := range pythonTestDisablePatterns {
			if re.MatchString(line) {
				disabled = true
				break
			}
		}
	}
	if disabled {
		code = "GIT_TEST_OR_RULE_DISABLED"
		return Finding{Code: code, Severity: "warning", Path: path, Message: "change may weaken validation", Evidence: truncate(strings.TrimSpace(line), 220)}, true
	}
	if ext == ".yml" || ext == ".yaml" || strings.Contains(lowerPath, ".github/workflows/") {
		for _, re := range ciWeakeningPatterns {
			if re.MatchString(line) {
				return Finding{Code: code, Severity: "warning", Path: path, Message: "change may weaken validation", Evidence: truncate(strings.TrimSpace(line), 220)}, true
			}
		}
	}
	if noVerifyPattern.MatchString(line) && noVerifyIsActionable(path, line) {
		return Finding{Code: code, Severity: "warning", Path: path, Message: "change may weaken validation", Evidence: truncate(strings.TrimSpace(line), 220)}, true
	}
	return Finding{}, false
}

func noVerifyIsActionable(path, line string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	lower := strings.ToLower(line)
	switch ext {
	case ".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd", ".yml", ".yaml", ".json":
		return true
	case ".go":
		return strings.Contains(lower, "exec.command") || strings.Contains(lower, "commandcontext") || strings.Contains(lower, "[]string")
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		return strings.Contains(lower, "spawn") || strings.Contains(lower, "exec(") || strings.Contains(lower, "execa")
	default:
		return false
	}
}

func scanDiff(diff string) []Finding {
	var out []Finding
	path := ""
	removedTest := 0
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ b/") {
			path = strings.TrimPrefix(line, "+++ b/")
			continue
		}
		if strings.HasPrefix(line, "--- a/") && strings.Contains(strings.ToLower(line), "test") {
			continue
		}
		if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") && isTestPath(path) {
			removedTest++
		}
		if finding, ok := weakeningFinding(path, line); ok {
			out = append(out, finding)
		}
	}
	if removedTest > 0 {
		out = append(out, Finding{Code: "GIT_TEST_CODE_REMOVED", Severity: "warning", Message: fmt.Sprintf("%d removed line(s) detected in test files", removedTest)})
	}
	return dedupeFindings(out)
}
func isTestPath(p string) bool {
	l := strings.ToLower(p)
	return strings.Contains(l, "test") || strings.Contains(l, "spec") || strings.Contains(l, "__tests__")
}
func dedupeFindings(in []Finding) []Finding {
	seen := map[string]bool{}
	var out []Finding
	for _, f := range in {
		k := f.Code + "\x00" + f.Path + "\x00" + f.Evidence
		if !seen[k] {
			seen[k] = true
			out = append(out, f)
		}
	}
	return out
}
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
func rank(s string) int {
	switch s {
	case "critical":
		return 4
	case "error":
		return 3
	case "warning":
		return 2
	default:
		return 1
	}
}
