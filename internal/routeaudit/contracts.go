package routeaudit

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

type apiRule struct {
	caller   string
	required []string
}

func parseContracts(lines []string) (map[string]apiRule, error) {
	out := map[string]apiRule{}
	if len(lines) > 256 {
		return nil, fmt.Errorf("too many API contracts")
	}
	for i, line := range lines {
		bad := fmt.Errorf("invalid API contract %d", i+1)
		a := strings.Fields(line)
		if len(a) < 3 || len(a) > 35 {
			return nil, bad
		}
		method, route, dir := strings.ToUpper(a[0]), a[1], a[2]
		key := method + " " + route
		if !httpMethod(method) || routePath(route) != route || out[key].caller != "" || len(dir) > 256 {
			return nil, bad
		}
		if dir != "*" {
			if dir == "." || dir == ".." || path.Clean(dir) != dir || strings.HasPrefix(dir, "../") || path.IsAbs(dir) || strings.ContainsAny(dir, "\\:*") {
				return nil, bad
			}
		}
		seen := map[string]bool{}
		for _, field := range a[3:] {
			k, t, _ := strings.Cut(field, ":")
			if len(k) > 64 || !ident.MatchString(k) || seen[k] {
				return nil, bad
			}
			switch t {
			case "number", "string", "boolean", "array", "object":
			default:
				return nil, bad
			}
			seen[k] = true
		}
		out[key] = apiRule{dir, a[3:]}
	}
	return out, nil
}
func (r *Report) apiIssue(c Call, code, detail string) {
	r.APIIssues = append(r.APIIssues, Observation{File: c.File, Line: c.Line, Code: code, Message: strings.TrimSpace(c.Method + " " + c.Path + " " + detail)})
}
func (r *Report) checkContract(c Call, rule apiRule) {
	if rule.caller == "" {
		return
	}
	r.ContractCalls++
	if rule.caller != "*" && !strings.HasPrefix(c.File, rule.caller+"/") {
		r.apiIssue(c, "API_CALLER_DENIED", rule.caller+"/")
	}
	if len(rule.required) == 0 {
		return
	}
	if c.Shape == "" {
		r.apiIssue(c, "API_BODY_UNKNOWN", "")
		return
	}
	fields := map[string]string{}
	for _, f := range strings.Fields(c.Shape) {
		k, v, _ := strings.Cut(f, ":")
		fields[k] = v
	}
	for _, f := range rule.required {
		k, t, _ := strings.Cut(f, ":")
		v, ok := fields[k]
		switch {
		case !ok:
			r.apiIssue(c, "API_FIELD_MISSING", f)
		case v == "?":
			r.apiIssue(c, "API_BODY_UNKNOWN", f)
		case v == "integer" && t == "number":
			continue
		case v != t:
			r.apiIssue(c, "API_TYPE_MISMATCH", k+" · "+v+" → "+t)
		}
	}
}
func (r *Report) finishContracts(rules map[string]apiRule) {
	for _, d := range r.Declared {
		if d.Resolved {
			delete(rules, d.Method+" "+d.Path)
		}
	}
	var unused []string
	for k := range rules {
		unused = append(unused, k)
	}
	sort.Strings(unused)
	for _, k := range unused {
		r.apiIssue(Call{}, "API_RULE_UNBOUND", k)
	}
	for i := range r.Calls {
		r.Calls[i].Shape = ""
	}
	for i := range r.UnmatchedCalls {
		r.UnmatchedCalls[i].Shape = ""
	}
	for _, m := range r.Matched {
		for i := range m.Calls {
			m.Calls[i].Shape = ""
		}
	}
}
