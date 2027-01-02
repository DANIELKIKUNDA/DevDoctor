package config

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type ArchitecturePolicy struct {
	Version                        int
	RequireCoverage                bool
	CoverageScope                  []string
	CoverageExclude                []string
	RecursivePatterns              bool
	PythonRoots                    []string
	TypeScriptAST                  bool
	CheckRelativeImports           bool
	RelativeImportsConfigured      bool
	StrictLocalImports             bool
	DynamicImports                 bool
	DenyUnverifiableDynamicImports bool
	ReadOnlyPythonPaths            []string
	ContextScope                   []string
	BoundedContexts                map[string]BoundedContext
	ImportAliases                  map[string]string
	Groups                         map[string]ArchitectureGroup
	Rules                          map[string]ArchitectureRule
	Waivers                        map[string]ArchitectureWaiver

	// Set by the everyday check, never read from a policy file.
	ProjectLayout  bool // follow tsconfig, package.json and Python folders
	KeepUnreadable bool // report a broken source, then check all the others
}
type ArchitectureGroup struct{ Paths []string }
type ArchitectureRule struct {
	Allow              []string
	Deny               []string
	DenyImports        []string
	DenyReachable      []string
	DenyCycles         bool
	DenyPackageCycles  bool // also between neighbours that need no import
	DenyPythonSQL      bool
	DenyTypeScriptHTTP bool
	TypeScriptEffects
}

// TypeScriptEffects applies only to JS/TS sources of the configured group.
type TypeScriptEffects struct {
	ReadOnlyClients []string `json:"clients,omitempty"`
	DenyClock       bool     `json:"clock,omitempty"`
	DenyRandom      bool     `json:"random,omitempty"`
	DenyEnvironment bool     `json:"environment,omitempty"`
}

func (e TypeScriptEffects) Enabled() bool {
	return len(e.ReadOnlyClients) > 0 || e.DenyClock || e.DenyRandom || e.DenyEnvironment
}

var clientName = regexp.MustCompile(`^(this\.)?[a-zA-Z_$][a-zA-Z0-9_$]*$`)

func parseEffects(mm map[string]*node, path string, ast bool, r *ArchitectureRule) error {
	for _, item := range []struct {
		key   string
		field *bool
	}{
		{"deny_typescript_clock", &r.DenyClock},
		{"deny_typescript_random", &r.DenyRandom},
		{"deny_typescript_environment", &r.DenyEnvironment},
	} {
		if v := mm[item.key]; v != nil {
			b, err := expectBool(v, path+"."+item.key)
			if err != nil {
				return err
			}
			*item.field = b
		}
	}
	if v := mm["read_only_typescript_clients"]; v != nil {
		names, err := expectStringSlice(v, path+".read_only_typescript_clients")
		if err != nil {
			return err
		}
		if len(names) == 0 || len(names) > 64 {
			return fmt.Errorf("%s requires 1 to 64 named clients", path)
		}
		seen := map[string]bool{}
		for _, name := range names {
			if len(name) > 100 || !clientName.MatchString(name) || seen[name] || name == "this" {
				return fmt.Errorf("%s requires unique client names such as prisma or this.db", path)
			}
			seen[name] = true
		}
		r.ReadOnlyClients = names
	}
	if r.TypeScriptEffects.Enabled() && !ast {
		return fmt.Errorf("%s effect rules require typescript_ast: true", path)
	}
	return nil
}

type ArchitectureWaiver struct {
	From    string
	To      string
	Reason  string
	Expires string
}

func LoadArchitecturePolicy(path string) (ArchitecturePolicy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ArchitecturePolicy{}, err
	}
	return ParseArchitecturePolicy(data)
}

// ParseArchitecturePolicy decodes the exact bytes of a trusted policy.
func ParseArchitecturePolicy(data []byte) (ArchitecturePolicy, error) {
	n, err := parseYAML(data)
	if err != nil {
		return ArchitecturePolicy{}, err
	}
	m, err := expectMap(n, "root")
	if err != nil {
		return ArchitecturePolicy{}, err
	}
	if err := rejectUnknown(m, "root", "version", "groups", "rules", "waivers", "require_coverage", "python_roots", "import_aliases", "read_only_python_paths", "context_scope", "bounded_contexts", "typescript_ast", "strict_local_imports", "check_relative_imports", "coverage_scope", "coverage_exclude", "recursive_patterns", "dynamic_imports", "deny_unverifiable_dynamic_imports"); err != nil {
		return ArchitecturePolicy{}, err
	}
	p := ArchitecturePolicy{Groups: map[string]ArchitectureGroup{}, Rules: map[string]ArchitectureRule{}, Waivers: map[string]ArchitectureWaiver{}}
	if x := m["version"]; x != nil {
		p.Version, err = expectInt(x, "version")
		if err != nil {
			return p, err
		}
	}
	if p.Version != 1 {
		return p, fmt.Errorf("architecture policy version must be 1")
	}
	if x := m["require_coverage"]; x != nil {
		p.RequireCoverage, err = expectBool(x, "require_coverage")
		if err != nil {
			return p, err
		}
	}
	if x := m["recursive_patterns"]; x != nil {
		p.RecursivePatterns, err = expectBool(x, "recursive_patterns")
		if err != nil {
			return p, err
		}
	}
	// An explicit scope strengthens group coverage; legacy policies still
	// retain their group-coverage semantics and disclose uncovered sources.
	if m["coverage_scope"] != nil {
		p.CoverageScope, err = contextPatterns(m["coverage_scope"], "coverage_scope", true, true)
		if err != nil {
			return p, err
		}
		if !p.RequireCoverage {
			return p, fmt.Errorf("coverage_scope requires require_coverage: true")
		}
	}
	if m["coverage_exclude"] != nil {
		p.CoverageExclude, err = contextPatterns(m["coverage_exclude"], "coverage_exclude", true, true)
		if err != nil {
			return p, err
		}
		if len(p.CoverageScope) == 0 {
			return p, fmt.Errorf("coverage_exclude requires an explicit coverage_scope")
		}
	}
	if x := m["check_relative_imports"]; x != nil {
		p.RelativeImportsConfigured = true
		p.CheckRelativeImports, err = expectBool(x, "check_relative_imports")
		if err != nil {
			return p, err
		}
	}
	if x := m["typescript_ast"]; x != nil {
		p.TypeScriptAST, err = expectBool(x, "typescript_ast")
		if err != nil {
			return p, err
		}
	}
	if x := m["dynamic_imports"]; x != nil {
		p.DynamicImports, err = expectBool(x, "dynamic_imports")
		if err != nil {
			return p, err
		}
	}
	if x := m["deny_unverifiable_dynamic_imports"]; x != nil {
		p.DenyUnverifiableDynamicImports, err = expectBool(x, "deny_unverifiable_dynamic_imports")
		if err != nil {
			return p, err
		}
		if p.DenyUnverifiableDynamicImports && !p.DynamicImports {
			return p, fmt.Errorf("deny_unverifiable_dynamic_imports requires dynamic_imports: true")
		}
	}
	if x := m["python_roots"]; x != nil {
		p.PythonRoots, err = expectStringSlice(x, "python_roots")
		if err != nil {
			return p, err
		}
		for _, root := range p.PythonRoots {
			if !safeArchitectureRoot(root) {
				return p, fmt.Errorf("invalid Python root %q", root)
			}
		}
	}
	if x := m["read_only_python_paths"]; x != nil {
		p.ReadOnlyPythonPaths, err = expectStringSlice(x, "read_only_python_paths")
		if err != nil {
			return p, err
		}
		if len(p.ReadOnlyPythonPaths) == 0 {
			return p, fmt.Errorf("read_only_python_paths cannot be empty")
		}
		seen := map[string]bool{}
		for _, pattern := range p.ReadOnlyPythonPaths {
			if !ValidArchitecturePattern(pattern) || (!p.RecursivePatterns && strings.Contains(pattern, "**")) ||
				!strings.HasSuffix(pattern, ".py") || seen[pattern] {
				return p, fmt.Errorf("invalid or duplicate read-only Python path %q (use project-relative .py glob)", pattern)
			}
			seen[pattern] = true
		}
	}
	if x := m["strict_local_imports"]; x != nil {
		p.StrictLocalImports, err = expectBool(x, "strict_local_imports")
		if err != nil {
			return p, err
		}
		if p.StrictLocalImports && !p.TypeScriptAST {
			return p, fmt.Errorf("strict_local_imports requires typescript_ast")
		}
	}
	p.ImportAliases = map[string]string{}
	if x := m["import_aliases"]; x != nil {
		aliases, e := expectStringSlice(x, "import_aliases")
		if e != nil {
			return p, e
		}
		for _, item := range aliases {
			key, target, ok := strings.Cut(item, "=")
			if !ok || key == "" || strings.HasPrefix(key, ".") || !strings.HasSuffix(key, "/") || !safeArchitectureRoot(target) {
				return p, fmt.Errorf("invalid import alias %q (expected prefix=project-relative-directory)", item)
			}
			if _, exists := p.ImportAliases[key]; exists {
				return p, fmt.Errorf("duplicate import alias %q", key)
			}
			p.ImportAliases[key] = target
		}
	}
	if x := m["groups"]; x != nil {
		gm, e := expectMap(x, "groups")
		if e != nil {
			return p, e
		}
		for id, n := range gm {
			if !profileIDPattern.MatchString(id) {
				return p, fmt.Errorf("invalid architecture group id %q", id)
			}
			path := "groups." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return p, e
			}
			if e = rejectUnknown(mm, path, "paths"); e != nil {
				return p, e
			}
			var g ArchitectureGroup
			if z := mm["paths"]; z != nil {
				g.Paths, e = expectStringSlice(z, path+".paths")
				if e != nil {
					return p, e
				}
			}
			if len(g.Paths) == 0 {
				return p, fmt.Errorf("%s.paths cannot be empty", path)
			}
			seenPaths := map[string]bool{}
			for _, pattern := range g.Paths {
				valid := ValidArchitecturePattern(pattern)
				if !p.RecursivePatterns {
					// Trailing /** was a literal prefix, not a recursive
					// wildcard grammar. Preserve reviewed RC1 policies.
					if strings.HasSuffix(pattern, "/**") {
						base := strings.TrimSuffix(pattern, "/**")
						valid = safeArchitectureRoot(base) && base != "." && pathpkgClean(base)
					} else {
						valid = ValidArchitecturePattern(pattern) && !strings.Contains(pattern, "**")
					}
				}
				if !valid {
					return p, fmt.Errorf("%s contains invalid project-relative path pattern %q", path, pattern)
				}
				if seenPaths[pattern] {
					return p, fmt.Errorf("%s contains duplicate path pattern %q", path, pattern)
				}
				seenPaths[pattern] = true
			}
			p.Groups[id] = g
		}
	}
	if x := m["rules"]; x != nil {
		rm, e := expectMap(x, "rules")
		if e != nil {
			return p, e
		}
		for id, n := range rm {
			path := "rules." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return p, e
			}
			if e = rejectUnknown(mm, path, "allow", "deny", "deny_imports", "deny_python_sql", "deny_typescript_http", "read_only_typescript_clients", "deny_typescript_clock", "deny_typescript_random", "deny_typescript_environment", "deny_reachable", "deny_cycles", "deny_package_cycles"); e != nil {
				return p, e
			}
			var r ArchitectureRule
			if e = parseEffects(mm, path, p.TypeScriptAST, &r); e != nil {
				return p, e
			}
			if z := mm["allow"]; z != nil {
				r.Allow, e = expectStringSlice(z, path+".allow")
				if e != nil {
					return p, e
				}
			}
			if z := mm["deny"]; z != nil {
				r.Deny, e = expectStringSlice(z, path+".deny")
				if e != nil {
					return p, e
				}
			}
			if z := mm["deny_reachable"]; z != nil {
				r.DenyReachable, e = expectStringSlice(z, path+".deny_reachable")
				if e != nil {
					return p, e
				}
				for _, to := range r.DenyReachable {
					if to == id {
						return p, fmt.Errorf("%s cannot forbid reaching itself; use deny_cycles", path)
					}
				}
			}
			if z := mm["deny_cycles"]; z != nil {
				r.DenyCycles, e = expectBool(z, path+".deny_cycles")
				if e != nil {
					return p, e
				}
			}
			if z := mm["deny_package_cycles"]; z != nil {
				r.DenyPackageCycles, e = expectBool(z, path+".deny_package_cycles")
				if e != nil {
					return p, e
				}
				if r.DenyPackageCycles && !r.DenyCycles {
					return p, fmt.Errorf("%s.deny_package_cycles requires deny_cycles: true", path)
				}
			}
			if z := mm["deny_imports"]; z != nil {
				r.DenyImports, e = expectStringSlice(z, path+".deny_imports")
				if e != nil {
					return p, e
				}
				for _, prefix := range r.DenyImports {
					if strings.TrimSpace(prefix) == "" {
						return p, fmt.Errorf("%s has an empty denied import", path)
					}
				}
			}
			if z := mm["deny_python_sql"]; z != nil {
				r.DenyPythonSQL, e = expectBool(z, path+".deny_python_sql")
				if e != nil {
					return p, e
				}
			}
			if z := mm["deny_typescript_http"]; z != nil {
				r.DenyTypeScriptHTTP, e = expectBool(z, path+".deny_typescript_http")
				if e != nil {
					return p, e
				}
				if r.DenyTypeScriptHTTP && !p.TypeScriptAST {
					return p, fmt.Errorf("%s.deny_typescript_http requires typescript_ast: true", path)
				}
			}
			seenTargets := map[string]string{}
			for _, to := range r.Allow {
				if prior, exists := seenTargets[to]; exists {
					return p, fmt.Errorf("%s duplicates target %s in %s/allow", path, to, prior)
				}
				seenTargets[to] = "allow"
			}
			for _, to := range r.Deny {
				if prior, exists := seenTargets[to]; exists {
					return p, fmt.Errorf("%s target %s appears in both %s and deny", path, to, prior)
				}
				seenTargets[to] = "deny"
			}
			p.Rules[id] = r
		}
	}
	if x := m["waivers"]; x != nil {
		wm, e := expectMap(x, "waivers")
		if e != nil {
			return p, e
		}
		for id, n := range wm {
			if !profileIDPattern.MatchString(id) {
				return p, fmt.Errorf("invalid architecture waiver id %q", id)
			}
			path := "waivers." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return p, e
			}
			if e = rejectUnknown(mm, path, "from", "to", "reason", "expires"); e != nil {
				return p, e
			}
			var w ArchitectureWaiver
			for key, dst := range map[string]*string{"from": &w.From, "to": &w.To, "reason": &w.Reason, "expires": &w.Expires} {
				if z := mm[key]; z != nil {
					*dst, e = expectString(z, path+"."+key)
					if e != nil {
						return p, e
					}
				}
			}
			if strings.TrimSpace(w.Reason) == "" {
				return p, fmt.Errorf("%s.reason is required", path)
			}
			if strings.TrimSpace(w.From) == "" || strings.TrimSpace(w.To) == "" {
				return p, fmt.Errorf("%s.from and .to are required", path)
			}
			if w.Expires != "" {
				if _, parseErr := time.Parse("2006-01-02", w.Expires); parseErr != nil {
					return p, fmt.Errorf("%s.expires must use YYYY-MM-DD", path)
				}
			}
			p.Waivers[id] = w
		}
	}
	if err = parseBoundedContexts(m, &p); err != nil {
		return p, err
	}
	if p.RequireCoverage && len(p.Groups) == 0 && len(p.BoundedContexts) == 0 {
		return p, fmt.Errorf("require_coverage needs at least one configured group")
	}
	for from, r := range p.Rules {
		if _, ok := p.Groups[from]; !ok {
			return p, fmt.Errorf("rule references unknown group %s", from)
		}
		for _, to := range append(append(append([]string{}, r.Allow...), r.Deny...), r.DenyReachable...) {
			if _, ok := p.Groups[to]; !ok {
				return p, fmt.Errorf("rule %s references unknown group %s", from, to)
			}
		}
	}
	for id, w := range p.Waivers {
		if _, ok := p.Groups[w.From]; !ok {
			return p, fmt.Errorf("waiver %s references unknown from group %s", id, w.From)
		}
		if _, ok := p.Groups[w.To]; !ok {
			return p, fmt.Errorf("waiver %s references unknown to group %s", id, w.To)
		}
	}
	return p, nil
}

func safeArchitectureRoot(value string) bool {
	if strings.TrimSpace(value) == "" || looksAbsoluteCrossPlatform(value) || strings.Contains(value, "\\") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(value))
	return clean != ".." && !strings.HasPrefix(clean, "../")
}

func pathpkgClean(value string) bool {
	return path.Clean(value) == value && !strings.ContainsAny(value, "\\:\x00\r\n")
}
