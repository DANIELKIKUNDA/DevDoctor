package ciparity

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type ToolVersion struct {
	Tool     string   `json:"tool"`
	CI       string   `json:"ci,omitempty"`
	Local    string   `json:"local,omitempty"`
	Status   string   `json:"status"`
	Evidence []string `json:"evidence,omitempty"`
}
type MissingCheck struct {
	CheckID    string `json:"check_id"`
	Command    string `json:"command"`
	Confidence string `json:"confidence"`
	Message    string `json:"message"`
}
type Report struct {
	Workflows     []string       `json:"workflows"`
	CICommands    []string       `json:"ci_commands"`
	ToolVersions  []ToolVersion  `json:"tool_versions"`
	MissingChecks []MissingCheck `json:"missing_checks"`
	HasDrift      bool           `json:"has_drift"`
	Warnings      []string       `json:"warnings,omitempty"`
}

var versionLine = regexp.MustCompile(`(?i)^\s*(node-version|go-version|python-version)\s*:\s*["']?([^"'#\s]+)`)

func Analyze(ctx context.Context, root string, checks map[string]config.CheckConfig) (Report, error) {
	var r Report
	dir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			r.Warnings = append(r.Warnings, "no .github/workflows directory")
			return r, nil
		}
		return r, err
	}
	ciVersions := map[string]string{}
	commandSet := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		low := strings.ToLower(e.Name())
		if !strings.HasSuffix(low, ".yml") && !strings.HasSuffix(low, ".yaml") {
			continue
		}
		rel := filepath.ToSlash(filepath.Join(".github", "workflows", e.Name()))
		r.Workflows = append(r.Workflows, rel)
		path := filepath.Join(dir, e.Name())
		cmds, versions, warns, er := parseWorkflow(path)
		if er != nil {
			return r, er
		}
		r.CICommands = append(r.CICommands, cmds...)
		r.Warnings = append(r.Warnings, warns...)
		for k, v := range versions {
			if old := ciVersions[k]; old != "" && old != v {
				r.Warnings = append(r.Warnings, "multiple CI "+k+" versions observed: "+old+" and "+v)
			}
			ciVersions[k] = v
		}
		for _, c := range cmds {
			commandSet[normalizeCommand(c)] = true
		}
	}
	r.Workflows = unique(r.Workflows)
	r.CICommands = unique(r.CICommands)
	for _, tool := range []string{"go", "node", "python"} {
		ci := ciVersions[tool]
		local := localVersion(ctx, tool)
		if ci == "" && local == "" {
			continue
		}
		status := "unknown"
		if ci != "" && local != "" {
			if versionCompatible(tool, ci, local) {
				status = "match"
			} else {
				status = "drift"
				r.HasDrift = true
			}
		} else if ci != "" {
			status = "local-missing"
			r.HasDrift = true
		} else {
			status = "ci-unspecified"
		}
		r.ToolVersions = append(r.ToolVersions, ToolVersion{Tool: tool, CI: ci, Local: local, Status: status})
	}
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
		sig := normalizeCommand(strings.Join(append([]string{c.Command.Executable}, c.Command.Args...), " "))
		if sig == "" {
			continue
		}
		if !represented(sig, commandSet) {
			r.MissingChecks = append(r.MissingChecks, MissingCheck{CheckID: id, Command: sig, Confidence: "medium", Message: "configured check command was not found as a normalized CI run command"})
		}
	}
	if len(r.MissingChecks) > 0 {
		r.HasDrift = true
	}
	sort.Slice(r.ToolVersions, func(i, j int) bool { return r.ToolVersions[i].Tool < r.ToolVersions[j].Tool })
	return r, nil
}

func parseWorkflow(path string) ([]string, map[string]string, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, nil, err
	}
	defer f.Close()
	var cmds, warns []string
	vers := map[string]string{}
	s := bufio.NewScanner(f)
	var blockIndent int
	var block strings.Builder
	inRunBlock := false
	flush := func() {
		if inRunBlock {
			for _, ln := range strings.Split(block.String(), "\n") {
				ln = strings.TrimSpace(ln)
				if ln != "" && !strings.HasPrefix(ln, "#") {
					cmds = append(cmds, ln)
				}
			}
		}
		block.Reset()
		inRunBlock = false
	}
	for s.Scan() {
		line := s.Text()
		trim := strings.TrimSpace(line)
		itemTrim := strings.TrimSpace(strings.TrimPrefix(trim, "-"))
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if inRunBlock && trim != "" && indent <= blockIndent {
			flush()
		}
		if m := versionLine.FindStringSubmatch(line); m != nil {
			tool := strings.TrimSuffix(strings.ToLower(m[1]), "-version")
			vers[tool] = strings.TrimSpace(m[2])
		}
		if strings.HasPrefix(itemTrim, "run:") {
			rest := strings.TrimSpace(strings.TrimPrefix(itemTrim, "run:"))
			if rest == "|" || rest == ">" || rest == "|-" || rest == ">-" {
				flush()
				inRunBlock = true
				blockIndent = indent
				continue
			}
			if rest != "" {
				rest = strings.Trim(rest, "\"'")
				cmds = append(cmds, rest)
			}
		}
		if inRunBlock && indent > blockIndent {
			block.WriteString(trim)
			block.WriteByte('\n')
		}
	}
	flush()
	if err := s.Err(); err != nil {
		return nil, nil, nil, err
	}
	return unique(cmds), vers, warns, nil
}
func localVersion(ctx context.Context, tool string) string {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch tool {
	case "go":
		cmd = exec.CommandContext(cctx, "go", "version")
	case "node":
		cmd = exec.CommandContext(cctx, "node", "--version")
	case "python":
		for _, candidate := range [][]string{{"python", "--version"}, {"python3", "--version"}, {"py", "-V"}} {
			probe := exec.CommandContext(cctx, candidate[0], candidate[1:]...)
			b, err := probe.CombinedOutput()
			if err == nil {
				return strings.TrimSpace(string(b))
			}
		}
		return ""
	default:
		return ""
	}
	b, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func versionCompatible(tool, ci, local string) bool {
	ci = strings.TrimPrefix(strings.TrimSpace(ci), "v")
	local = strings.ToLower(local)
	switch tool {
	case "node":
		return strings.HasPrefix(strings.TrimPrefix(local, "v"), major(ci)+".")
	case "go":
		needle := ci
		if strings.Count(ci, ".") >= 1 {
			parts := strings.Split(ci, ".")
			needle = parts[0] + "." + parts[1]
		}
		return strings.Contains(local, "go"+needle)
	case "python":
		return strings.Contains(local, majorMinor(ci))
	default:
		return false
	}
}
func major(v string) string {
	p := strings.Split(v, ".")
	if len(p) > 0 {
		return p[0]
	}
	return v
}
func majorMinor(v string) string {
	p := strings.Split(v, ".")
	if len(p) >= 2 {
		return p[0] + "." + p[1]
	}
	return v
}
func normalizeCommand(v string) string {
	v = strings.TrimSpace(v)
	v = strings.Join(strings.Fields(v), " ")
	v = strings.TrimPrefix(v, "./")
	return strings.ToLower(v)
}
func represented(sig string, set map[string]bool) bool {
	if set[sig] {
		return true
	}
	for c := range set {
		if strings.Contains(c, sig) || strings.Contains(sig, c) {
			return true
		}
		parts := strings.Fields(sig)
		if len(parts) >= 2 && strings.Contains(c, parts[0]+" "+parts[1]) {
			return true
		}
	}
	return false
}
func unique(in []string) []string {
	set := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" {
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
