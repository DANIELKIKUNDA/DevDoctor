package architecture

import (
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Only resolved file edges from the approved analysis scope participate.
// Each rule is opt-in. A direct waiver does not grant a graph exemption.
func checkPaths(r *Report, edges map[string][]sourceDependency, groups *groupClassifier, rules map[string]config.ArchitectureRule) {
	if edges == nil {
		return
	}
	var files []string
	for file := range edges {
		files = append(files, file)
	}
	sort.Strings(files)
	reverse := map[string][]string{}
	for _, file := range files {
		for _, dep := range edges[file] {
			if _, ok := edges[dep.TargetRel]; ok {
				reverse[dep.TargetRel] = append(reverse[dep.TargetRel], file)
			}
		}
	}
	// Kosaraju components: flag every regulated edge in a cycle, including
	// a new edge inside an existing component. No enumeration of all paths.
	order := []string{}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(v string) {
		if seen[v] {
			return
		}
		seen[v] = true
		for _, e := range edges[v] {
			if _, ok := edges[e.TargetRel]; ok {
				visit(e.TargetRel)
			}
		}
		order = append(order, v)
	}
	for _, f := range files {
		visit(f)
	}
	component := map[string]string{}
	var label func(string, string)
	label = func(v, root string) {
		if component[v] != "" {
			return
		}
		component[v] = root
		for _, src := range reverse[v] {
			label(src, root)
		}
	}
	for i := len(order) - 1; i >= 0; i-- {
		label(order[i], order[i])
	}
	report := func(code, file, to, message string, e sourceDependency) {
		r.Violations++
		r.Findings = append(r.Findings, Finding{Target: e.TargetRel, Code: code, Severity: "error", File: file, Line: e.Line, From: groups.groupFor(file), To: to, Import: e.Import, Message: message})
	}
	wanted := map[string]map[string]bool{}
	for _, file := range files {
		rule := rules[groups.groupFor(file)]
		if rule.DenyCycles {
			for _, e := range edges[file] {
				if component[e.TargetRel] == component[file] {
					report("ARCH_FILE_CYCLE", file, groups.groupFor(e.TargetRel), "cycle edge to "+e.TargetRel, e)
				}
			}
		}
		for _, target := range rule.DenyReachable {
			if wanted[target] == nil {
				wanted[target] = map[string]bool{}
			}
			wanted[target][file] = true
		}
	}
	var targets []string
	for g := range wanted {
		targets = append(targets, g)
	}
	sort.Strings(targets)
	for _, g := range targets {
		// One multi-source BFS per forbidden group. Retain only next hops.
		next := map[string]string{}
		var queue []string
		for _, f := range files {
			if groups.groupFor(f) == g {
				next[f] = ""
				queue = append(queue, f)
			}
		}
		for i := 0; i < len(queue); i++ {
			for _, src := range reverse[queue[i]] {
				if _, ok := next[src]; !ok {
					next[src] = queue[i]
					queue = append(queue, src)
				}
			}
		}
		for _, f := range files {
			if !wanted[g][f] {
				continue
			}
			for _, e := range edges[f] {
				if _, hit := next[e.TargetRel]; !hit {
					continue
				}
				path := []string{f}
				for v := e.TargetRel; v != ""; v = next[v] {
					if len(path) == 20 {
						path = append(path, "... ("+g+")")
						break
					}
					path = append(path, v)
				}
				report("ARCH_REACHABLE_FORBIDDEN", f, g, strings.Join(path, " -> "), e)
			}
		}
	}
}
