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
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		from := groupFor(rel, p.Groups)
		if from == "" {
			return nil
		}
		r.CheckedFiles++
		fset := token.NewFileSet()
		file, e := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if e != nil {
			return e
		}
		for _, imp := range file.Imports {
			v, e := strconv.Unquote(imp.Path.Value)
			if e != nil {
				continue
			}
			targetRel := ""
			if module != "" && strings.HasPrefix(v, module+"/") {
				targetRel = strings.TrimPrefix(v, module+"/") + "/placeholder.go"
			} else {
				continue
			}
			to := groupFor(targetRel, p.Groups)
			if to == "" || to == from {
				continue
			}
			if denied(from, to, p.Rules) {
				if wid, ok := activeWaiver(from, to, p.Waivers, time.Now()); ok {
					r.Waived++
					r.Findings = append(r.Findings, Finding{Code: "ARCH_WAIVED", Severity: "info", File: rel, From: from, To: to, Import: v, Message: "forbidden dependency explicitly waived", Waiver: wid})
				} else {
					r.Violations++
					r.Findings = append(r.Findings, Finding{Code: "ARCH_DEPENDENCY_FORBIDDEN", Severity: "error", File: rel, From: from, To: to, Import: v, Message: fmt.Sprintf("%s must not depend on %s", from, to)})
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
func groupFor(path string, groups map[string]config.ArchitectureGroup) string {
	path = filepath.ToSlash(path)
	for id, g := range groups {
		for _, pat := range g.Paths {
			pat = filepath.ToSlash(pat)
			if strings.HasSuffix(pat, "/**") {
				prefix := strings.TrimSuffix(pat, "**")
				if strings.HasPrefix(path, prefix) {
					return id
				}
			} else if ok, _ := filepath.Match(filepath.FromSlash(pat), filepath.FromSlash(path)); ok {
				return id
			}
		}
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
		return []string{strings.TrimSpace(text)}
	}
	return nil
}
