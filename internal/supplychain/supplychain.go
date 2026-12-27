package supplychain

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Component struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Source    string `json:"source"`
}
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}
type Report struct {
	Components       []Component `json:"components"`
	Lockfiles        []string    `json:"lockfiles"`
	SensitiveTracked []string    `json:"sensitive_tracked,omitempty"`
	Findings         []Finding   `json:"findings"`
	Fingerprint      string      `json:"fingerprint"`
	GeneratedAt      time.Time   `json:"generated_at"`
	Partial          bool        `json:"partial"`
}
type CycloneDX struct {
	BomFormat   string           `json:"bomFormat"`
	SpecVersion string           `json:"specVersion"`
	Version     int              `json:"version"`
	Metadata    map[string]any   `json:"metadata"`
	Components  []map[string]any `json:"components"`
}

func Analyze(ctx context.Context, root string) (Report, error) {
	r := Report{GeneratedAt: time.Now().UTC(), Partial: true}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if n == ".git" || n == "node_modules" || n == "vendor" || n == ".devdoctor-state" || n == "dist" || n == "build" {
				if path == root {
					return nil
				}
				return filepath.SkipDir
			}
			return nil
		}
		name := strings.ToLower(d.Name())
		switch name {
		case "go.mod":
			cs, e := parseGoMod(path, rel)
			if e != nil {
				return e
			}
			r.Components = append(r.Components, cs...)
		case "package.json":
			cs, e := parsePackageJSON(path, rel)
			if e != nil {
				return e
			}
			r.Components = append(r.Components, cs...)
		case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "cargo.lock", "poetry.lock":
			r.Lockfiles = append(r.Lockfiles, rel)
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	r.Lockfiles = unique(r.Lockfiles)
	r.Components = dedupeComponents(r.Components)
	tracked, _ := gitTracked(ctx, root)
	for _, p := range tracked {
		if isSensitiveTrackedPath(p) {
			r.SensitiveTracked = append(r.SensitiveTracked, p)
			r.Findings = append(r.Findings, Finding{Code: "SUPPLY_SENSITIVE_TRACKED", Severity: "critical", Path: p, Message: "sensitive credential-like file is tracked by Git"})
		}
	}
	if len(r.Components) > 0 && len(r.Lockfiles) == 0 {
		r.Findings = append(r.Findings, Finding{Code: "SUPPLY_NO_LOCKFILE", Severity: "warning", Message: "dependencies were declared but no supported lockfile was detected"})
	}
	for _, c := range r.Components {
		if c.Ecosystem == "npm" && isLooseSemver(c.Version) {
			r.Findings = append(r.Findings, Finding{Code: "SUPPLY_LOOSE_VERSION", Severity: "info", Path: c.Source, Message: "dependency uses a non-exact declared version: " + c.Name + " " + c.Version})
		}
	}
	fp, err := fingerprint(r.Components, r.Lockfiles, r.SensitiveTracked)
	if err != nil {
		return r, err
	}
	r.Fingerprint = fp
	sort.Slice(r.Findings, func(i, j int) bool {
		if r.Findings[i].Severity != r.Findings[j].Severity {
			return severityRank(r.Findings[i].Severity) > severityRank(r.Findings[j].Severity)
		}
		if r.Findings[i].Path != r.Findings[j].Path {
			return r.Findings[i].Path < r.Findings[j].Path
		}
		return r.Findings[i].Code < r.Findings[j].Code
	})
	return r, nil
}
func SBOM(r Report, project string) CycloneDX {
	components := make([]map[string]any, 0, len(r.Components))
	for _, c := range r.Components {
		typ := "library"
		purl := ""
		switch c.Ecosystem {
		case "npm":
			purl = "pkg:npm/" + c.Name
			if c.Version != "" {
				purl += "@" + strings.TrimLeft(c.Version, "^~>=< ")
			}
		case "go":
			purl = "pkg:golang/" + c.Name
			if c.Version != "" {
				purl += "@" + c.Version
			}
		}
		m := map[string]any{"type": typ, "name": c.Name, "properties": []map[string]string{{"name": "devdoctor:source", "value": c.Source}, {"name": "devdoctor:scope", "value": c.Scope}}}
		if c.Version != "" {
			m["version"] = c.Version
		}
		if purl != "" {
			m["purl"] = purl
		}
		components = append(components, m)
	}
	return CycloneDX{BomFormat: "CycloneDX", SpecVersion: "1.5", Version: 1, Metadata: map[string]any{"component": map[string]any{"type": "application", "name": project}, "properties": []map[string]string{{"name": "devdoctor:completeness", "value": "declared-dependencies-only"}, {"name": "devdoctor:fingerprint", "value": r.Fingerprint}}}, Components: components}
}
func parseGoMod(path, rel string) ([]Component, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Component
	inBlock := false
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(strings.SplitN(s.Text(), "//", 2)[0])
		if line == "require (" {
			inBlock = true
			continue
		}
		if inBlock && line == ")" {
			inBlock = false
			continue
		}
		if strings.HasPrefix(line, "require ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "require "))
		}
		if !inBlock && !strings.HasPrefix(strings.TrimSpace(s.Text()), "require ") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			out = append(out, Component{Ecosystem: "go", Name: parts[0], Version: parts[1], Scope: "required", Source: rel})
		}
	}
	return out, s.Err()
}
func parsePackageJSON(path, rel string) ([]Component, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	var out []Component
	for scope, m := range map[string]map[string]string{"required": p.Dependencies, "development": p.DevDependencies, "optional": p.OptionalDependencies} {
		for n, v := range m {
			out = append(out, Component{Ecosystem: "npm", Name: n, Version: v, Scope: scope, Source: rel})
		}
	}
	return out, nil
}
func gitTracked(ctx context.Context, root string) ([]string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "--no-pager", "-c", "core.fsmonitor=false", "-c", "core.hooksPath="+os.DevNull, "-c", "protocol.allow=never", "ls-files", "-z")
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			out = append(out, filepath.ToSlash(p))
		}
	}
	return out, nil
}
func isSensitiveTrackedPath(path string) bool {
	low := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(low, ".example") || strings.HasSuffix(low, ".sample") || strings.HasSuffix(low, ".template") || strings.HasSuffix(low, ".dist") {
		return false
	}
	if low == ".env" || strings.HasPrefix(low, ".env.") {
		return true
	}
	return strings.HasSuffix(low, ".pem") || strings.HasSuffix(low, ".key") || strings.Contains(low, "id_rsa") || strings.Contains(low, "id_ed25519")
}

func isLooseSemver(v string) bool {
	v = strings.TrimSpace(v)
	return strings.HasPrefix(v, "^") || strings.HasPrefix(v, "~") || strings.ContainsAny(v, "*xX") || strings.Contains(v, ">") || strings.Contains(v, "<")
}
func dedupeComponents(in []Component) []Component {
	m := map[string]Component{}
	for _, c := range in {
		k := c.Ecosystem + "\x00" + c.Name + "\x00" + c.Version + "\x00" + c.Scope + "\x00" + c.Source
		m[k] = c
	}
	out := make([]Component, 0, len(m))
	for _, c := range m {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ecosystem != out[j].Ecosystem {
			return out[i].Ecosystem < out[j].Ecosystem
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].Version != out[j].Version {
			return out[i].Version < out[j].Version
		}
		return out[i].Source < out[j].Source
	})
	return out
}
func fingerprint(cs []Component, locks, sensitive []string) (string, error) {
	b, err := json.Marshal(struct {
		C    []Component `json:"components"`
		L, S []string
	}{cs, unique(locks), unique(sensitive)})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func unique(in []string) []string {
	m := map[string]bool{}
	for _, v := range in {
		if v != "" {
			m[v] = true
		}
	}
	out := make([]string, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
func severityRank(v string) int {
	switch v {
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

var _ = errors.Is

// SensitivePath identifies credential-like file names without reading contents.
func SensitivePath(path string) bool { return isSensitiveTrackedPath(path) }
