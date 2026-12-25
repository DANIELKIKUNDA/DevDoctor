package impact

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/change"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type CheckImpact struct {
	CheckID string   `json:"check_id"`
	Run     bool     `json:"run"`
	Reasons []string `json:"reasons"`
}

type Plan struct {
	Baseline       string        `json:"baseline"`
	ChangedFiles   []string      `json:"changed_files"`
	Checks         []CheckImpact `json:"checks"`
	SelectedChecks []string      `json:"selected_checks"`
	FullRun        bool          `json:"full_run"`
	Reason         string        `json:"reason,omitempty"`
}

func Build(report change.Report, checks map[string]config.CheckConfig) Plan {
	changed := make([]string, 0, len(report.Changes))
	for _, c := range report.Changes {
		changed = append(changed, filepath.ToSlash(c.Path))
	}
	sort.Strings(changed)
	p := Plan{Baseline: report.Baseline, ChangedFiles: changed}
	global := false
	for _, path := range changed {
		low := strings.ToLower(path)
		if strings.HasPrefix(low, ".devdoctor/") || low == "go.mod" || low == "go.sum" || strings.HasSuffix(low, "package-lock.json") || strings.HasSuffix(low, "pnpm-lock.yaml") || strings.HasSuffix(low, "yarn.lock") || strings.HasPrefix(low, ".github/workflows/") {
			global = true
			break
		}
	}
	selected := map[string][]string{}
	ids := make([]string, 0, len(checks))
	for id := range checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := checks[id]
		if c.Enabled != nil && !*c.Enabled {
			continue
		}
		if global && len(changed) > 0 {
			selected[id] = append(selected[id], "global configuration/dependency/CI change")
			continue
		}
		for _, path := range changed {
			if ok, reason := affects(path, c); ok {
				selected[id] = append(selected[id], reason+": "+path)
			}
		}
	}
	// Dependencies of selected checks are always included; otherwise a reduced DAG could become invalid.
	var includeDeps func(string, string)
	includeDeps = func(id, from string) {
		for _, dep := range checks[id].DependsOn {
			if _, ok := selected[dep]; !ok {
				selected[dep] = []string{"dependency of " + from}
			}
			includeDeps(dep, from)
		}
	}
	for id := range selected {
		includeDeps(id, id)
	}
	if len(changed) > 0 && len(selected) == 0 {
		// Unknown mapping must not silently skip validation. Select every enabled check.
		for _, id := range ids {
			c := checks[id]
			if c.Enabled != nil && !*c.Enabled {
				continue
			}
			selected[id] = []string{"conservative fallback: changed files did not map safely"}
		}
		p.FullRun = true
		p.Reason = "conservative fallback"
	}
	for id := range config.FreshChecks(checks) {
		c := checks[id]
		if c.Enabled != nil && !*c.Enabled {
			continue
		}
		selected[id] = append(selected[id], "always-run check or dependent requires fresh execution")
		includeDeps(id, id)
	}
	for _, id := range ids {
		reasons := unique(selected[id])
		run := len(reasons) > 0
		p.Checks = append(p.Checks, CheckImpact{CheckID: id, Run: run, Reasons: reasons})
		if run {
			p.SelectedChecks = append(p.SelectedChecks, id)
		}
	}
	return p
}

func Selected(checks map[string]config.CheckConfig, plan Plan) map[string]config.CheckConfig {
	set := map[string]bool{}
	for _, id := range plan.SelectedChecks {
		set[id] = true
	}
	out := map[string]config.CheckConfig{}
	for id, c := range checks {
		if set[id] {
			out[id] = c
		}
	}
	return out
}

func affects(path string, c config.CheckConfig) (bool, string) {
	p := strings.ToLower(filepath.ToSlash(path))
	wd := strings.ToLower(strings.Trim(filepath.ToSlash(c.Command.WorkingDir), "/"))
	if wd != "" && !(p == wd || strings.HasPrefix(p, wd+"/")) {
		// Root manifests and DevDoctor policies can still affect a scoped command.
		if !isGlobalManifest(p) {
			return false, ""
		}
	}
	a := strings.ToLower(c.Adapter)
	ext := strings.ToLower(filepath.Ext(p))
	base := strings.ToLower(filepath.Base(p))
	switch a {
	case "typescript", "eslint", "vitest", "jest", "test", "playwright", "npm", "pnpm":
		if isJS(ext) || base == "package.json" || strings.Contains(base, "lock") || strings.HasPrefix(base, "tsconfig") || strings.Contains(base, "eslint") || strings.Contains(base, "playwright") || strings.Contains(base, "vitest") || strings.Contains(base, "jest") {
			return true, "javascript/typescript impact"
		}
	case "postgresql":
		if ext == ".sql" || strings.Contains(p, "migration") || strings.Contains(p, "schema") {
			return true, "database impact"
		}
	case "docker":
		if strings.Contains(base, "docker") || strings.Contains(base, "compose") || strings.Contains(p, "deploy/") {
			return true, "container/deployment impact"
		}
	case "github-actions":
		if strings.HasPrefix(p, ".github/workflows/") {
			return true, "CI impact"
		}
	case "semgrep", "gitleaks", "trivy":
		if isSource(ext) || isGlobalManifest(p) || strings.Contains(p, "security") {
			return true, "security/supply-chain impact"
		}
	case "redis":
		if strings.Contains(p, "redis") || isGlobalManifest(p) {
			return true, "redis/configuration impact"
		}
	case "generic":
		return true, "generic check is conservative"
	default:
		return true, "unknown adapter is conservative"
	}
	return false, ""
}
func isJS(ext string) bool {
	switch ext {
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".vue", ".json":
		return true
	}
	return false
}
func isSource(ext string) bool {
	if isJS(ext) {
		return true
	}
	switch ext {
	case ".go", ".py", ".java", ".kt", ".rs", ".c", ".cc", ".cpp", ".h", ".hpp", ".cs", ".php", ".rb", ".sh", ".ps1", ".sql", ".yaml", ".yml", ".toml":
		return true
	}
	return false
}
func isGlobalManifest(p string) bool {
	b := strings.ToLower(filepath.Base(p))
	return b == "go.mod" || b == "go.sum" || b == "package.json" || strings.Contains(b, "lock") || strings.HasPrefix(p, ".devdoctor/")
}
func unique(in []string) []string {
	set := map[string]bool{}
	var out []string
	for _, v := range in {
		if v != "" && !set[v] {
			set[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}
