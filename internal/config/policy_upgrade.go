package config

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Missing protections are informational only. Nothing is enabled in a
// parsed policy, and no digest or approved interpretation is changed.
type PolicyProtectionGap struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type PolicyChange struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type PolicyUpgrade struct {
	YAML     string         `json:"yaml"`
	Changes  []PolicyChange `json:"changes"`
	Warnings []string       `json:"warnings"`
}

var documentImports = []string{"reportlab", "weasyprint", "fpdf", "openpyxl", "xlsxwriter", "pypdf"}
var persistenceImports = []string{"sqlalchemy", "psycopg", "psycopg2"}

func layerRole(id string) string {
	switch strings.ToLower(id) {
	case "domain", "domaine":
		return "domain"
	case "application", "app", "usecases", "use-cases", "ports":
		return "application"
	case "infrastructure", "infra", "adapters", "persistence":
		return "infrastructure"
	case "interfaces", "interface", "api", "controllers", "presentation":
		return "interfaces"
	}
	return ""
}

func roleForGroup(id string, g ArchitectureGroup) string {
	if role := layerRole(id); role != "" {
		return role
	}
	role := ""
	for _, pattern := range g.Paths {
		r := layerRole(path.Base(strings.TrimSuffix(pattern, "/**")))
		if r == "" || (role != "" && role != r) {
			return ""
		}
		role = r
	}
	return role
}

func groupIDs(p ArchitecturePolicy) []string {
	ids := make([]string, 0, len(p.Groups))
	for id := range p.Groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func hasDeniedImport(imports []string, target string) bool {
	for _, prefix := range imports {
		if target == prefix || strings.HasPrefix(target, prefix+".") || strings.HasPrefix(target, prefix+"/") {
			return true
		}
	}
	return false
}

func hasPathSegment(value, segment string) bool {
	for _, part := range strings.Split(value, "/") {
		if strings.EqualFold(part, segment) {
			return true
		}
	}
	return false
}

func moduleGeneralization(pattern, role string) string {
	if !strings.HasSuffix(pattern, "/**") {
		return ""
	}
	dir := strings.TrimSuffix(pattern, "/**")
	if strings.ContainsAny(dir, "*?[") {
		return ""
	}
	parts := strings.Split(dir, "/")
	if len(parts) < 3 || layerRole(parts[len(parts)-1]) != role {
		return ""
	}
	switch strings.ToLower(parts[len(parts)-3]) {
	case "modules", "contexts", "bounded_contexts", "features":
		parts[len(parts)-2] = "*"
		return strings.Join(parts, "/") + "/**"
	}
	return ""
}

// PolicyProtectionGaps reports missing RC2 protections. Known current paths
// are used to avoid flagging ports already classified under a parent layer.
func PolicyProtectionGaps(p ArchitecturePolicy, unclassified []string) []PolicyProtectionGap {
	gaps := []PolicyProtectionGap{}
	add := func(code, message string) { gaps = append(gaps, PolicyProtectionGap{Code: code, Message: message}) }
	futureMissing := !p.RecursivePatterns
	portsMissing := false
	portPattern := false
	appGroup := false
	apiMissing := false
	interfaceGroup := false
	missingExportLibraries := []string{}
	for _, id := range groupIDs(p) {
		g := p.Groups[id]
		role := roleForGroup(id, g)
		rule := p.Rules[id]
		if role == "application" {
			appGroup = true
		}
		for _, pattern := range g.Paths {
			if hasPathSegment(pattern, "ports") {
				portPattern = true
			}
			if candidate := moduleGeneralization(pattern, role); candidate != "" {
				found := false
				for _, other := range g.Paths {
					if other == candidate {
						found = true
						break
					}
				}
				if !found {
					futureMissing = true
				}
			}
		}
		if role == "interfaces" {
			interfaceGroup = true
			if !rule.DenyPythonSQL {
				apiMissing = true
			}
		}
		if role == "domain" || role == "application" {
			missing := []string{}
			for _, lib := range documentImports {
				if !hasDeniedImport(rule.DenyImports, lib) {
					missing = append(missing, lib)
				}
			}
			if len(missing) > 0 {
				sort.Strings(missing)
				missingExportLibraries = append(missingExportLibraries, id+" : "+strings.Join(missing, ", "))
			}
		}
	}
	for _, f := range unclassified {
		if hasPathSegment(f, "ports") {
			portsMissing = true
			break
		}
	}
	if !interfaceGroup {
		for _, f := range unclassified {
			for _, segment := range strings.Split(f, "/") {
				if layerRole(segment) == "interfaces" {
					apiMissing = true
					break
				}
			}
		}
	}
	if futureMissing {
		add("ARCH_POLICY_RECURSIVE_PATTERNS_MISSING", "Motifs des futurs modules absents ou incomplets ; les nouvelles couches peuvent rester hors contrôle.")
	}
	if portsMissing || (appGroup && !portPattern) {
		add("ARCH_POLICY_PORTS_UNCLASSIFIED", "Des dossiers ports peuvent rester non classés ; vérifier leur rattachement au domaine ou à l’application.")
	}
	if apiMissing {
		add("ARCH_POLICY_INTERFACE_SQL_MISSING", "SQL direct dans les interfaces : protection absente.")
	}
	if len(missingExportLibraries) > 0 {
		add("ARCH_POLICY_DOCUMENT_EXPORT_MISSING", "Bibliothèques techniques PDF/Excel non toutes interdites dans le domaine ou l’application. Protections manquantes : "+strings.Join(missingExportLibraries, " ; ")+".")
	}
	if len(p.CoverageScope) == 0 {
		add("ARCH_POLICY_STRICT_SCOPE_MISSING", "Périmètre strict absent : des sources non classées ne bloquent pas ce contrôle.")
	}
	if !p.DynamicImports {
		add("ARCH_POLICY_DYNAMIC_IMPORTS_MISSING", "Analyse des imports dynamiques absente : importlib, __import__, import() et require() calculés peuvent échapper au contrôle.")
	}
	return gaps
}

// The old grammar treated trailing /** as a literal prefix, including names
// containing brackets. Never reinterpret such a reviewed path automatically.
func recursiveUpgradeSafe(p ArchitecturePolicy) bool {
	check := func(paths []string) bool {
		for _, pat := range paths {
			if !ValidArchitecturePattern(pat) {
				return false
			}
			if strings.HasSuffix(pat, "/**") && strings.ContainsAny(strings.TrimSuffix(pat, "/**"), "*?[") {
				return false
			}
		}
		return true
	}
	for _, g := range p.Groups {
		if !check(g.Paths) {
			return false
		}
	}
	if !check(p.ContextScope) {
		return false
	}
	for _, ctx := range p.BoundedContexts {
		if !check(ctx.Paths) || !check(ctx.PublicPaths) {
			return false
		}
	}
	return true
}

// Conservative overlap check. Literal unequal segments prove separation;
// uncertain wildcard intersections are rejected rather than weakening a
// reviewed mapping or masking an explicit exclusion.
func possibleOverlap(a, b string) bool {
	x, y := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(x) && i < len(y); i++ {
		l, r := x[i], y[i]
		if l == "**" || r == "**" {
			return true
		}
		lwild, rwild := strings.ContainsAny(l, "*?["), strings.ContainsAny(r, "*?[")
		if !lwild && !rwild && l != r {
			return false
		}
		if lwild && !rwild {
			if matched, e := path.Match(l, r); e == nil && !matched {
				return false
			}
		}
		if !lwild && rwild {
			if matched, e := path.Match(r, l); e == nil && !matched {
				return false
			}
		}
	}
	return true
}

func uniqueStrings(xs []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, x := range xs {
		if !seen[x] {
			out = append(out, x)
			seen[x] = true
		}
	}
	return out
}
func listNode(values []string) *node {
	n := sequenceNode(0)
	for _, v := range values {
		n.sequence = append(n.sequence, scalarNode(0, v))
	}
	return n
}
func renderInline(n *node) string {
	if n == nil || n.kind == nodeNull || n.scalar == nil && n.kind == nodeScalar {
		return "null"
	}
	switch n.kind {
	case nodeScalar:
		switch value := n.scalar.(type) {
		case string:
			return strconv.Quote(value)
		case bool:
			return strconv.FormatBool(value)
		case int:
			return strconv.Itoa(value)
		}
	case nodeSequence:
		values := make([]string, 0, len(n.sequence))
		for _, child := range n.sequence {
			values = append(values, renderInline(child))
		}
		return "[" + strings.Join(values, ", ") + "]"
	case nodeMap:
		if len(n.mapping) == 0 {
			return "{}"
		}
	}
	return "(mapping)"
}
func writePolicyNode(b *strings.Builder, n *node, indent int) {
	keys := make([]string, 0, len(n.mapping))
	for key := range n.mapping {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	// Put the format version first in the new human-readable proposal.
	if indent == 0 {
		for i, key := range keys {
			if key == "version" {
				keys = append([]string{key}, append(keys[:i:i], keys[i+1:]...)...)
				break
			}
		}
	}
	for _, key := range keys {
		v := n.mapping[key]
		b.WriteString(strings.Repeat(" ", indent) + key + ":")
		if v.kind == nodeMap && len(v.mapping) > 0 {
			b.WriteByte('\n')
			writePolicyNode(b, v, indent+2)
		} else {
			b.WriteString(" " + renderInline(v) + "\n")
		}
	}
}

// ProposeArchitectureUpgrade modifies a fresh YAML syntax tree, not the old
// bytes. Unrelated map entries, existing rule lists, aliases, context
// contracts and waivers survive. Only conservative additions are proposed.
func ProposeArchitectureUpgrade(data []byte, sourcePaths, unclassified []string) (PolicyUpgrade, error) {
	p, e := ParseArchitecturePolicy(data)
	if e != nil {
		return PolicyUpgrade{}, e
	}
	n, e := parseYAML(data)
	if e != nil {
		return PolicyUpgrade{}, e
	}
	out := PolicyUpgrade{Changes: []PolicyChange{}, Warnings: []string{"PROPOSITION NON APPROUVÉE. Aucun commit n’est choisi ; les règles et les exclusions doivent être revues par le responsable."}}
	set := func(parent *node, key, label string, v *node) {
		old := parent.mapping[key]
		if old != nil && renderInline(old) == renderInline(v) {
			return
		}
		before := "absent"
		if old != nil {
			before = renderInline(old)
		}
		out.Changes = append(out.Changes, PolicyChange{Path: label, Before: before, After: renderInline(v)})
		parent.mapping[key] = v
	}
	warn := func(message string) { out.Warnings = append(out.Warnings, message) }
	if !p.RecursivePatterns {
		if recursiveUpgradeSafe(p) {
			set(n, "recursive_patterns", "recursive_patterns", scalarNode(0, true))
			p.RecursivePatterns = true
		} else {
			warn("Motifs historiques littéraux ou ambigus : activation récursive à revoir manuellement pour ne pas changer leur sens.")
		}
	}
	addPattern := func(id, candidate string) bool {
		if !ValidArchitecturePattern(candidate) {
			return false
		}
		for other, g := range p.Groups {
			for _, old := range g.Paths {
				if id == other {
					if old == candidate {
						return true
					}
					continue
				}
				if possibleOverlap(candidate, old) {
					return false
				}
			}
		}
		for _, exclude := range p.CoverageExclude {
			if possibleOverlap(candidate, exclude) {
				return false
			}
		}
		g := p.Groups[id]
		g.Paths = append(g.Paths, candidate)
		p.Groups[id] = g
		return true
	}
	if p.RecursivePatterns {
		for _, id := range groupIDs(p) {
			g := p.Groups[id]
			for _, old := range append([]string(nil), g.Paths...) {
				candidate := moduleGeneralization(old, roleForGroup(id, g))
				if candidate != "" && !addPattern(id, candidate) {
					warn("Motif de futurs modules non ajouté (chevauchement possible) : " + candidate)
				}
			}
		}
	}
	var applications []string
	for _, id := range groupIDs(p) {
		if roleForGroup(id, p.Groups[id]) == "application" {
			applications = append(applications, id)
		}
	}
	// Ports not classified by the existing policy: propose the conventional
	// application placement only when a single such group exists. Never move
	// any directory already classified or silently add an exclusion.
	for _, f := range unclassified {
		parts := strings.Split(f, "/")
		for i, part := range parts[:len(parts)-1] {
			if !strings.EqualFold(part, "ports") {
				continue
			}
			dir := strings.Join(parts[:i+1], "/")
			covered := false
			for _, g := range p.Groups {
				for _, pat := range g.Paths {
					match := MatchLegacyArchitecturePattern(f, pat)
					if p.RecursivePatterns {
						match = MatchArchitecturePattern(f, pat)
					}
					if match {
						covered = true
					}
				}
			}
			if covered {
				break
			}
			if len(applications) != 1 || strings.ContainsAny(dir, "*?[") {
				warn("Classer manuellement le dossier ports : " + dir)
				break
			}
			candidate := dir + "/**"
			if addPattern(applications[0], candidate) {
				if p.RecursivePatterns {
					if generic := moduleGeneralization(candidate, "application"); generic != "" && !addPattern(applications[0], generic) {
						warn("Motif futur ports non ajouté : " + generic)
					}
				}
			} else {
				warn("Classer manuellement le dossier ports (chevauchement possible) : " + dir)
			}
			break
		}
	}
	interfaceGroup := false
	for _, id := range groupIDs(p) {
		if roleForGroup(id, p.Groups[id]) == "interfaces" {
			interfaceGroup = true
		}
	}
	if !interfaceGroup {
		for _, f := range unclassified {
			parts := strings.Split(f, "/")
			for i, segment := range parts[:len(parts)-1] {
				if layerRole(segment) == "interfaces" {
					warn("Classer manuellement les interfaces avant d’activer leurs interdictions SQL : " + strings.Join(parts[:i+1], "/"))
					break
				}
			}
		}
	}
	for _, id := range groupIDs(p) {
		g := p.Groups[id]
		set(n.mapping["groups"].mapping[id], "paths", "groups."+id+".paths", listNode(g.Paths))
	}
	for _, id := range groupIDs(p) {
		role := roleForGroup(id, p.Groups[id])
		if role != "domain" && role != "application" && role != "interfaces" {
			continue
		}
		if n.mapping["rules"] == nil {
			n.mapping["rules"] = mapNode(0)
		}
		r := n.mapping["rules"].mapping[id]
		if r == nil {
			r = mapNode(0)
			n.mapping["rules"].mapping[id] = r
		}
		libs := documentImports
		if role == "interfaces" {
			set(r, "deny_python_sql", "rules."+id+".deny_python_sql", scalarNode(0, true))
			libs = persistenceImports
		}
		denied := append([]string(nil), p.Rules[id].DenyImports...)
		for _, lib := range libs {
			if !hasDeniedImport(denied, lib) {
				denied = append(denied, lib)
			}
		}
		set(r, "deny_imports", "rules."+id+".deny_imports", listNode(denied))
	}
	if len(p.CoverageScope) == 0 && p.RequireCoverage {
		hasPy := false
		extensions := []string{}
		for _, f := range sourcePaths {
			ext := strings.ToLower(path.Ext(f))
			if ext == ".py" {
				hasPy = true
			}
			if ext == ".go" || (p.TypeScriptAST && (ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".mjs" || ext == ".cjs")) {
				extensions = append(extensions, ext)
			}
		}
		scope := []string{}
		if hasPy {
			roots := p.PythonRoots
			if len(roots) == 0 {
				roots = []string{"."}
			}
			for _, root := range roots {
				if root == "." {
					scope = append(scope, "**/*.py")
				} else if !strings.ContainsAny(root, "*?[") && ValidArchitecturePattern(root+"/**/*.py") {
					scope = append(scope, root+"/**/*.py")
				}
			}
		}
		for _, ext := range uniqueStrings(extensions) {
			scope = append(scope, "**/*"+ext)
		}
		scope = uniqueStrings(scope)
		sort.Strings(scope)
		if len(scope) > 0 {
			set(n, "coverage_scope", "coverage_scope", listNode(scope))
			warn("Périmètre strict proposé sans nouvelle exclusion : chaque source non classée doit être examinée avant approbation.")
		} else {
			warn("Périmètre strict à définir manuellement pour les analyseurs réellement disponibles.")
		}
	}
	// Explicit opt-in in the unapproved NEW policy only. Computed imports
	// remain nonblocking warnings unless the owner chooses stricter rules.
	set(n, "dynamic_imports", "dynamic_imports", scalarNode(0, true))
	out.Warnings = uniqueStrings(out.Warnings)
	if len(out.Changes) == 0 {
		out.YAML = string(data)
		return out, nil
	}
	var b strings.Builder
	b.WriteString("# PROPOSITION DevDoctor — à relire et approuver séparément.\n")
	writePolicyNode(&b, n, 0)
	out.YAML = b.String()
	if len(out.YAML) > 1<<20 {
		return PolicyUpgrade{}, fmt.Errorf("proposition trop volumineuse")
	}
	if _, e = ParseArchitecturePolicy([]byte(out.YAML)); e != nil {
		return PolicyUpgrade{}, fmt.Errorf("proposition non valide : %w", e)
	}
	return out, nil
}
