package routeaudit

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
)

func resolveRoutes(r *Report, parsed map[string]parsedFile, files []string, policy Policy) error {
	nodes := map[string]instance{}
	declarations := map[string][]declaration{}
	pyModules := map[string][]string{}
	for _, f := range files {
		p := parsed[f]
		for _, n := range p.Nodes {
			n.File = f
			nodes[n.ID] = n
		}
		for _, d := range p.Declarations {
			d.File = f
			declarations[d.Instance] = append(declarations[d.Instance], d)
		}
		if strings.HasSuffix(f, ".py") {
			for _, m := range pythonModules(f, policy.BackendRoots) {
				pyModules[m] = append(pyModules[m], f)
			}
		}
	}
	edges := map[string][]mounting{}
	for _, f := range files {
		for _, m := range parsed[f].Mounts {
			m.File = f
			if !m.Known {
				r.Unresolved = append(r.Unresolved, Observation{File: f, Line: m.Line, Code: "MOUNT_DYNAMIC", Message: "Préfixe ou enregistrement de route dynamique ; chemin effectif non vérifié."})
				continue
			}
			if m.Child == "" {
				targets := []string{}
				if m.Language == "python" {
					name := m.Module
					if strings.HasPrefix(name, ".") {
						name = resolveRelativeModule(f, name, policy.BackendRoots)
					}
					targets = append(targets, pyModules[name]...)
				} else {
					targets = jsModules(f, m.Module, parsed)
				}
				candidates := []string{}
				for _, target := range targets {
					for _, n := range parsed[target].Nodes {
						if m.Language == "python" && n.Name == m.Symbol && hasString(n.Exports, m.Symbol) {
							candidates = append(candidates, n.ID)
						}
						if m.Language != "python" && hasString(n.Exports, m.Symbol) {
							candidates = append(candidates, n.ID)
						}
					}
				}
				sort.Strings(candidates)
				if len(candidates) == 1 {
					m.Child = candidates[0]
				}
			}
			parent, pok := nodes[m.Parent]
			_, cok := nodes[m.Child]
			if !pok || !cok {
				r.Unresolved = append(r.Unresolved, Observation{File: f, Line: m.Line, Code: "ROUTER_UNRESOLVED", Message: "Rattachement d'un routeur non résolu statiquement."})
				continue
			}
			if m.Prefix != "" && routePath(m.Prefix) == "" {
				r.Unresolved = append(r.Unresolved, Observation{File: f, Line: m.Line, Code: "MOUNT_PATH_UNSUPPORTED", Message: "Motif de préfixe non pris en charge."})
				continue
			}
			_ = parent
			edges[m.Parent] = append(edges[m.Parent], m)
		}
	}
	reached := map[string]bool{}
	keys := make([]string, 0, len(nodes))
	for id := range nodes {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	routeSeen := map[string]bool{}
	states := 0
	add := func(n instance, d declaration, full string, resolved bool) {
		if resolved && routePath(full) == "" {
			resolved = false
			full = ""
		}
		if !resolved {
			full = "" // Never present an unmounted or dynamic suffix as a known URL.
			r.Unresolved = append(r.Unresolved, Observation{File: d.File, Line: d.Line, Code: "ROUTE_PATH_UNRESOLVED", Message: "Route déclarée, mais son chemin HTTP effectif n'est pas vérifiable."})
		}
		if !httpMethod(d.Method) {
			r.Unsupported = append(r.Unsupported, Observation{File: d.File, Line: d.Line, Code: "METHOD_UNSUPPORTED", Message: "Méthode ou protocole de route non pris en charge."})
			return
		}
		route := Route{status: d.Status, response: d.Response, Method: d.Method, Path: full, File: d.File, Line: d.Line, Framework: n.Framework, Resolved: resolved}
		key := fmt.Sprintf("%s\x00%d\x00%s\x00%s\x00%t", route.File, route.Line, route.Method, route.Path, route.Resolved)
		if routeSeen[key] {
			return
		}
		routeSeen[key] = true
		if len(r.Declared) >= maxRoutes+1 {
			return
		}
		r.Declared = append(r.Declared, route)
		if resolved {
			r.Coverage.ResolvedRoutes++
		}
	}
	var visit func(string, string, map[string]bool) error
	visit = func(id, prefix string, stack map[string]bool) error {
		states++
		if states > maxMountedPaths {
			return fmt.Errorf("trop de chemins de routeurs imbriqués ; réduisez le périmètre")
		}
		if stack[id] {
			n := nodes[id]
			r.Unresolved = append(r.Unresolved, Observation{File: n.File, Line: n.Line, Code: "ROUTER_CYCLE", Message: "Cycle de rattachements de routeurs ; chemin non vérifiable."})
			return nil
		}
		n := nodes[id]
		reached[id] = true
		stack[id] = true
		defer delete(stack, id)
		base := joinPrefix(prefix, n.Prefix)
		if !n.Known || (n.Prefix != "" && routePath(n.Prefix) == "") {
			for _, d := range declarations[id] {
				add(n, d, "", false)
			}
			return nil
		}
		for _, d := range declarations[id] {
			if len(r.Declared) > maxRoutes {
				return fmt.Errorf("trop de routes déclarées")
			}
			full := joinPrefix(base, d.Path)
			if full == "" {
				full = "/"
			}
			add(n, d, full, d.Known)
		}
		for _, m := range edges[id] {
			if e := visit(m.Child, joinPrefix(base, m.Prefix), stack); e != nil {
				return e
			}
		}
		return nil
	}
	// Routers only gain a resolved URL when reachable from a recognized app.
	for _, id := range keys {
		if nodes[id].Kind == "app" {
			if e := visit(id, "", map[string]bool{}); e != nil {
				return e
			}
		}
	}
	for _, id := range keys {
		if !reached[id] {
			n := nodes[id]
			for _, d := range declarations[id] {
				add(n, d, "", false)
			}
		}
	}
	return nil
}
func hasString(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
func pyName(p string) string {
	p = strings.TrimSuffix(p, ".py")
	p = strings.TrimSuffix(p, "/__init__")
	if p == "__init__" {
		return ""
	}
	return strings.ReplaceAll(p, "/", ".")
}
func pythonModules(f string, roots []string) []string {
	candidates := []string{pyName(f)}
	for _, r := range roots {
		if r == "." {
			continue
		}
		if strings.HasPrefix(f, r+"/") {
			candidates = append(candidates, pyName(strings.TrimPrefix(f, r+"/")))
		}
	}
	parts := strings.Split(f, "/")
	for i, p := range parts[:len(parts)-1] {
		if p == "src" || p == "backend" || p == "server" {
			candidates = append(candidates, pyName(strings.Join(parts[i+1:], "/")))
		}
	}
	result := []string{}
	for _, s := range candidates {
		if s != "" && !hasString(result, s) {
			result = append(result, s)
		}
	}
	return result
}
func resolveRelativeModule(f, m string, roots []string) string {
	modules := pythonModules(f, roots)
	if len(modules) == 0 {
		return ""
	}
	// Prefer shortest credible project-relative name (src or explicit root).
	base := modules[0]
	for _, v := range modules {
		if len(v) < len(base) {
			base = v
		}
	}
	if !strings.HasSuffix(f, "/__init__.py") {
		i := strings.LastIndex(base, ".")
		if i < 0 {
			return ""
		}
		base = base[:i]
	}
	level := len(m) - len(strings.TrimLeft(m, "."))
	for i := 1; i < level; i++ {
		j := strings.LastIndex(base, ".")
		if j < 0 {
			return ""
		}
		base = base[:j]
	}
	if suffix := m[level:]; suffix != "" {
		base += "." + suffix
	}
	return base
}
func jsModules(f, m string, parsed map[string]parsedFile) []string {
	if !strings.HasPrefix(m, ".") || strings.ContainsAny(m, "\\:\x00") {
		return nil
	}
	p := path.Clean(path.Join(path.Dir(f), m))
	if p == ".." || strings.HasPrefix(p, "../") {
		return nil
	}
	paths := []string{p}
	if e := path.Ext(p); e == ".js" || e == ".mjs" || e == ".cjs" {
		paths = append(paths, strings.TrimSuffix(p, e)+".ts", strings.TrimSuffix(p, e)+".tsx")
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"} {
		paths = append(paths, p+ext, p+"/index"+ext)
	}
	res := []string{}
	for _, q := range paths {
		if _, ok := parsed[q]; ok && !hasString(res, q) {
			res = append(res, q)
		}
	}
	return res
}

func matchRoutes(ctx context.Context, r *Report, p Policy) error {
	rules, err := parseContracts(p.Contracts)
	if err != nil {
		return err
	}
	external := map[string]string{}
	for _, e := range p.ExternalUses {
		external[e.Method+" "+e.Path] = e.Reason
	}
	matched := map[int][]Call{}
	// Index by trailing slash and number of segments to bound common comparisons.
	buckets := map[string][]int{}
	for i, route := range r.Declared {
		if route.Resolved {
			key := bucket("", route.Path)
			buckets[key] = append(buckets[key], i)
		}
	}
	work := 0
	for index, call := range r.Calls {
		if len(r.APIIssues) > maxObservations {
			return fmt.Errorf("trop de constats API")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		candidates := []int{}
		best := -1
		methods := map[string]bool{}
		wrongMethodCount := 0
		possible := false
		for _, i := range buckets[bucket("", call.Path)] {
			work++
			if work > 8000000 {
				return fmt.Errorf("trop de comparaisons de chemins ; réduisez le périmètre")
			}
			score, ok := matchPath(r.Declared[i].Path, call.Path)
			if !ok {
				// /m/${action} may be the literal route POST /m/close.
				possible = possible || r.Declared[i].Method == call.Method && couldMatch(r.Declared[i].Path, call.Path)
				continue
			}
			if method := r.Declared[i].Method; method != call.Method {
				methods[method] = true
				wrongMethodCount++
				continue
			}
			if score > best {
				best = score
				candidates = []int{i}
			} else if score == best {
				candidates = append(candidates, i)
			}
		}
		// A unique parameterized route has the same contract obligations as a
		// literal route. One path with a different verb is a method mismatch. When
		// the variable may also hold a literal route of the same verb, nothing
		// tells which contract applies, unless it is named like the parameter.
		if possible && len(candidates) == 1 && namedLikeRoute(r.Declared[candidates[0]].Path, call) {
			possible = false
		}
		call.Variables = nil
		r.Calls[index].Variables = nil
		if variablePath(call.Path) && (possible || len(candidates) != 1) && !(len(candidates) == 0 && wrongMethodCount == 1 && !possible) {
			r.Calls[index].unresolved = true
			r.Unresolved = append(r.Unresolved, Observation{File: call.File, Line: call.Line, Code: "CLIENT_DYNAMIC", Message: "Segment variable du chemin client non résolu."})
			continue
		}
		if len(candidates) == 1 {
			d := r.Declared[candidates[0]]
			rule := rules[d.Method+" "+d.Path]
			r.checkContract(call, rule)
			if op, ok := p.ops[specKey(d.Method, d.Path)]; ok {
				r.checkInputs(call, op.inputs)
				if rule.caller == "" {
					r.ContractCalls++
				}
				if op.required || call.Shape != "-" {
					r.compareShape(call, op.request, false)
				}
			}
			call.Shape = ""
			matched[candidates[0]] = append(matched[candidates[0]], call)
		} else {
			r.UnmatchedCalls = append(r.UnmatchedCalls, call)
			if len(candidates) == 0 {
				if len(methods) == 0 {
					r.apiIssue(call, "API_ROUTE_NOT_FOUND", "")
				} else {
					var allowed []string
					for m := range methods {
						allowed = append(allowed, m)
					}
					sort.Strings(allowed)
					r.apiIssue(call, "API_METHOD_MISMATCH", "→ "+strings.Join(allowed, ", "))
				}
			} else {
				r.apiIssue(call, "API_AMBIGUOUS", "")
				r.Unresolved = append(r.Unresolved, Observation{File: call.File, Line: call.Line, Code: "CLIENT_AMBIGUOUS", Message: "Plusieurs routes déclarées correspondent au chemin et à la méthode ; correspondance non attribuée."})
			}
		}
	}
	r.finishContracts(rules)
	if len(r.APIIssues) > maxObservations {
		return fmt.Errorf("trop de constats API")
	}
	for i, route := range r.Declared {
		if !route.Resolved {
			continue
		}
		if why := external[route.Method+" "+route.Path]; why != "" {
			r.External = append(r.External, ExternalRoute{Route: route, Reason: why})
		}
		if len(matched[i]) > 0 {
			r.Matched = append(r.Matched, Match{Route: route, Calls: matched[i]})
			continue
		}
		if external[route.Method+" "+route.Path] != "" {
			continue
		}
		if r.Coverage.FrontendAnalyzed == 0 {
			continue // Absence of local frontend is not even a candidate for unused.
		}
		r.PotentiallyUnused = append(r.PotentiallyUnused, route)
	}
	if r.Coverage.FrontendAnalyzed == 0 && r.Coverage.ResolvedRoutes > 0 {
		r.Unresolved = append(r.Unresolved, Observation{Code: "NO_LOCAL_FRONTEND_EVIDENCE", Message: "Aucun client frontend local analysé ; les routes ne sont pas classées comme potentiellement inutilisées."})
	}
	for _, e := range p.ExternalUses {
		found := false
		for _, rte := range r.Declared {
			if rte.Resolved && rte.Method == e.Method && rte.Path == e.Path {
				found = true
				break
			}
		}
		if !found {
			r.Unresolved = append(r.Unresolved, Observation{Code: "EXTERNAL_ALLOWLIST_UNMATCHED", Message: "Un usage externe approuvé ne correspond à aucune route résolue."})
		}
	}
	return nil
}
func bucket(method, p string) string {
	return fmt.Sprintf("%s:%d:%t", method, len(strings.Split(p, "/")), strings.HasSuffix(p, "/"))
}

// namedLikeRoute accepts /students/${studentId} for /students/:id, and refuses
// /m/${action}: the second one may be a literal route such as /m/close.
func namedLikeRoute(route string, call Call) bool {
	r, c := strings.Split(route, "/"), strings.Split(call.Path, "/")
	k := 0
	for i, segment := range c {
		if segment != "{*}" {
			continue
		}
		if k >= len(call.Variables) || i >= len(r) || !param(r[i]) {
			return false
		}
		name, wanted := call.Variables[k], strings.Trim(r[i], ":{}")
		k++
		short := func(s string) bool {
			return strings.EqualFold(s, "id") || strings.HasSuffix(s, "Id") || strings.HasSuffix(s, "ID") || strings.HasSuffix(s, "_id")
		}
		plain := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }
		if name == "" || plain(name) != plain(wanted) && !(short(name) && strings.EqualFold(wanted, "id")) && !(strings.EqualFold(name, "id") && short(wanted)) {
			return false
		}
	}
	return k > 0 && k == len(call.Variables)
}

// couldMatch compares paths of equal length when a client variable may hold any
// literal segment.
func couldMatch(route, call string) bool {
	r, c := strings.Split(route, "/"), strings.Split(call, "/")
	if len(r) != len(c) {
		return false
	}
	for i, v := range r {
		if v != c[i] && (v == "" || c[i] == "" || !param(v) && !param(c[i])) {
			return false
		}
	}
	return true
}

func matchPath(route, call string) (int, bool) {
	r, c := strings.Split(route, "/"), strings.Split(call, "/")
	if len(r) != len(c) {
		return 0, false
	}
	score := 0
	for i, v := range r {
		if v == "" {
			if c[i] != "" {
				return 0, false
			}
			continue
		}
		if param(v) {
			if c[i] == "" {
				return 0, false
			}
			continue
		}
		if param(c[i]) || v != c[i] {
			return 0, false
		}
		score++
	}
	return score, true
}
func sortReport(r *Report) {
	routeKey := func(a Route) string { return fmt.Sprintf("%s\x00%s\x00%s\x00%09d", a.Method, a.Path, a.File, a.Line) }
	callKey := func(a Call) string { return fmt.Sprintf("%s\x00%s\x00%s\x00%09d", a.Method, a.Path, a.File, a.Line) }
	for _, ls := range [][]Route{r.Declared, r.PotentiallyUnused} {
		sort.Slice(ls, func(i, j int) bool { return routeKey(ls[i]) < routeKey(ls[j]) })
	}
	for _, ls := range [][]Call{r.Calls, r.UnmatchedCalls} {
		sort.Slice(ls, func(i, j int) bool { return callKey(ls[i]) < callKey(ls[j]) })
	}
	sort.Slice(r.Matched, func(i, j int) bool { return routeKey(r.Matched[i].Route) < routeKey(r.Matched[j].Route) })
	for i := range r.Matched {
		l := r.Matched[i].Calls
		sort.Slice(l, func(i, j int) bool { return callKey(l[i]) < callKey(l[j]) })
	}
	sort.Slice(r.External, func(i, j int) bool { return routeKey(r.External[i].Route) < routeKey(r.External[j].Route) })
	for _, ls := range [][]Observation{r.Unresolved, r.Unsupported} {
		sort.Slice(ls, func(i, j int) bool {
			a, b := ls[i], ls[j]
			if a.File != b.File {
				return a.File < b.File
			}
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			return a.Code < b.Code
		})
	}
}
