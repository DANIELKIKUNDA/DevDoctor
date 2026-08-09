package change

import (
	"context"
	"fmt"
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

var skipPatterns = []*regexp.Regexp{regexp.MustCompile(`(?i)^\+.*\.(skip|only)\s*\(`), regexp.MustCompile(`(?i)^\+.*\bdescribe\.skip\b`), regexp.MustCompile(`(?i)^\+.*\bit\.skip\b`), regexp.MustCompile(`(?i)^\+.*@ts-ignore`), regexp.MustCompile(`(?i)^\+.*eslint-disable`), regexp.MustCompile(`(?i)^\+.*continue-on-error:\s*true`), regexp.MustCompile(`(?i)^\+.*allow_failure\s*[:=]\s*true`), regexp.MustCompile(`(?i)^\+.*--no-verify`)}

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
		for _, re := range skipPatterns {
			if re.MatchString(line) {
				sev := "warning"
				code := "GIT_VALIDATION_WEAKENING"
				if strings.Contains(strings.ToLower(line), ".skip") || strings.Contains(strings.ToLower(line), "eslint-disable") {
					code = "GIT_TEST_OR_RULE_DISABLED"
				}
				out = append(out, Finding{Code: code, Severity: sev, Path: path, Message: "change may weaken validation", Evidence: truncate(strings.TrimSpace(line), 220)})
				break
			}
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
