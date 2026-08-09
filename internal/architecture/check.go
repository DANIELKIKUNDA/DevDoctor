package architecture

import (
	"bufio"
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	File     string `json:"file"`
	From     string `json:"from"`
	To       string `json:"to"`
	Import   string `json:"import"`
	Message  string `json:"message"`
	Waiver   string `json:"waiver,omitempty"`
}
type Report struct {
	Findings     []Finding `json:"findings"`
	CheckedFiles int       `json:"checked_files"`
	Violations   int       `json:"violations"`
	Waived       int       `json:"waived"`
	Cycles       []string  `json:"cycles,omitempty"`
}

func Check(ctx context.Context, root string, p config.ArchitecturePolicy) (Report, error) {
	module := readModule(root)
	r := Report{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == ".devdoctor-state" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !supportedSourceExtension(ext) || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		fromGroups := groupsFor(rel, p.Groups)
		if len(fromGroups) == 0 {
			return nil
		}
		if len(fromGroups) > 1 {
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_AMBIGUOUS_GROUP", Severity: "error", File: rel, From: strings.Join(fromGroups, ","), Message: "source file matches multiple architecture groups"})
			return nil
		}
		from := fromGroups[0]
		r.CheckedFiles++
		deps, depErr := sourceDependencies(path, rel, module, ext)
		if depErr != nil {
			return depErr
		}
		for _, dep := range deps {
			targetGroups := groupsFor(dep.TargetRel, p.Groups)
			if len(targetGroups) == 0 {
				continue
			}
			if len(targetGroups) > 1 {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_AMBIGUOUS_TARGET", Severity: "error", File: rel, From: from, To: strings.Join(targetGroups, ","), Import: dep.Import, Message: "import target matches multiple architecture groups"})
				continue
			}
			to := targetGroups[0]
			if to == from {
				continue
			}
			if denied(from, to, p.Rules) {
				if wid, ok := activeWaiver(from, to, p.Waivers, time.Now()); ok {
					r.Waived++
					r.Findings = append(r.Findings, Finding{Code: "ARCH_WAIVED", Severity: "info", File: rel, From: from, To: to, Import: dep.Import, Message: "forbidden dependency explicitly waived", Waiver: wid})
				} else {
					r.Violations++
					r.Findings = append(r.Findings, Finding{Code: "ARCH_DEPENDENCY_FORBIDDEN", Severity: "error", File: rel, From: from, To: to, Import: dep.Import, Message: fmt.Sprintf("%s must not depend on %s", from, to)})
				}
			}
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	r.Cycles = detectGoCycles(ctx, root)
	for _, c := range r.Cycles {
		r.Violations++
		r.Findings = append(r.Findings, Finding{Code: "ARCH_IMPORT_CYCLE", Severity: "error", Message: c})
	}
	return r, nil
}

type sourceDependency struct {
	Import    string
	TargetRel string
}

var (
	jsImportFrom = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+(?:type\s+)?(?:[^\n;]*?\s+from\s+)?["']([^"']+)["']`)
	jsRequire    = regexp.MustCompile(`(?m)^\s*(?:const|let|var)?[^\n;]*?require\(\s*["']([^"']+)["']\s*\)`)
)

func supportedSourceExtension(ext string) bool {
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

func sourceDependencies(path, rel, module, ext string) ([]sourceDependency, error) {
	if ext == ".go" {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		var out []sourceDependency
		for _, imp := range file.Imports {
			v, err := strconv.Unquote(imp.Path.Value)
			if err != nil || module == "" || !strings.HasPrefix(v, module+"/") {
				continue
			}
			out = append(out, sourceDependency{Import: v, TargetRel: strings.TrimPrefix(v, module+"/") + "/placeholder.go"})
		}
		return out, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []sourceDependency
	add := func(spec string) {
		if !strings.HasPrefix(spec, ".") {
			return // package aliases require a provider-aware resolver; never guess them.
		}
		target := filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(filepath.FromSlash(rel)), filepath.FromSlash(spec))))
		if strings.HasPrefix(target, "../") || target == ".." {
			return
		}
		target += "/placeholder.ts"
		key := spec + "\x00" + target
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, sourceDependency{Import: spec, TargetRel: target})
	}
	text := string(b)
	for _, re := range []*regexp.Regexp{jsImportFrom, jsRequire} {
		for _, match := range re.FindAllStringSubmatch(text, -1) {
			if len(match) > 1 {
				add(match[1])
			}
		}
	}
	return out, nil
}

func readModule(root string) string {
	f, e := os.Open(filepath.Join(root, "go.mod"))
	if e != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}
func groupsFor(path string, groups map[string]config.ArchitectureGroup) []string {
	path = filepath.ToSlash(path)
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var matches []string
	for _, id := range ids {
		g := groups[id]
		matched := false
		for _, pat := range g.Paths {
			pat = filepath.ToSlash(pat)
			if strings.HasSuffix(pat, "/**") {
				prefix := strings.TrimSuffix(pat, "**")
				matched = strings.HasPrefix(path, prefix)
			} else if ok, _ := filepath.Match(filepath.FromSlash(pat), filepath.FromSlash(path)); ok {
				matched = true
			}
			if matched {
				break
			}
		}
		if matched {
			matches = append(matches, id)
		}
	}
	return matches
}

func groupFor(path string, groups map[string]config.ArchitectureGroup) string {
	matches := groupsFor(path, groups)
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}
func denied(from, to string, rules map[string]config.ArchitectureRule) bool {
	r, ok := rules[from]
	if !ok {
		return false
	}
	for _, x := range r.Deny {
		if x == to {
			return true
		}
	}
	if len(r.Allow) > 0 {
		for _, x := range r.Allow {
			if x == to {
				return false
			}
		}
		return true
	}
	return false
}
func activeWaiver(from, to string, ws map[string]config.ArchitectureWaiver, now time.Time) (string, bool) {
	for id, w := range ws {
		if w.From != from || w.To != to {
			continue
		}
		if w.Expires == "" {
			return id, true
		}
		d, e := time.Parse("2006-01-02", w.Expires)
		if e == nil && now.Before(d.Add(24*time.Hour)) {
			return id, true
		}
	}
	return "", false
}
func detectGoCycles(ctx context.Context, root string) []string {
	if _, e := os.Stat(filepath.Join(root, "go.mod")); e != nil {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "go", "list", "./...")
	cmd.Dir = root
	b, e := cmd.CombinedOutput()
	if e == nil {
		return nil
	}
	text := string(b)
	if strings.Contains(strings.ToLower(text), "import cycle") {
		message := strings.TrimSpace(text)
		if len(message) > 4096 {
			message = message[:4096] + "...[truncated]"
		}
		return []string{message}
	}
	return nil
}
