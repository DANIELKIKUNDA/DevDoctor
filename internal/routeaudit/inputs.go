package routeaudit

import (
	"encoding/json"
	"sort"
	"strings"
)

// Presence and scheme only. Never include request metadata in exported calls.
type inputFacts struct {
	Headers        []string `json:"headers"`
	Query          []string `json:"query"`
	DynamicHeaders bool     `json:"dynamic_headers"`
	DynamicQuery   bool     `json:"dynamic_query"`
	Authorization  string   `json:"authorization"`
}

func (c *Call) UnmarshalJSON(b []byte) error {
	type plain Call
	var parsed struct {
		plain
		Facts *inputFacts `json:"facts"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		return err
	}
	*c = Call(parsed.plain)
	c.facts = parsed.Facts
	return nil
}

type requirement struct{ where, name, scheme string }
type requirements struct {
	fields  []requirement
	choices [][]requirement
}

func inputRules(doc, item, op object, v2 bool) (requirements, bool) {
	var rules requirements
	complete := true
	fields := map[string]requirement{}
	for _, src := range []object{item, op} {
		raw, exists := src["parameters"]
		if !exists {
			continue
		}
		params, ok := raw.([]any)
		if !ok || len(params) > 128 {
			return rules, false
		}
		for _, entry := range params {
			p := localSchema(doc, entry)
			if p == nil {
				complete = false
				continue
			}
			loc, name := str(p["in"]), str(p["name"])
			if loc == "path" || loc == "body" || loc == "formData" {
				continue
			}
			if loc == "header" {
				name = strings.ToLower(name)
			}
			if (loc != "header" && loc != "query") || name == "" || len(name) > 100 || likelySecret.MatchString(name) {
				complete = false
				continue
			}
			key := loc + " " + name
			if p["required"] == true {
				fields[key] = requirement{loc, name, ""}
			} else {
				delete(fields, key)
			}
		}
	}
	var keys []string
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rules.fields = append(rules.fields, fields[k])
	}
	raw, exists := op["security"]
	if !exists {
		raw, exists = doc["security"]
	}
	if !exists {
		return rules, complete
	}
	defs := obj(obj(doc["components"])["securitySchemes"])
	if v2 {
		defs = obj(doc["securityDefinitions"])
	}
	choices, ok := raw.([]any)
	if !ok || len(choices) > 32 {
		return rules, false
	}
	for _, choice := range choices {
		group := obj(choice)
		if group == nil || len(group) > 16 {
			return rules, false
		}
		var reqs []requirement
		for key := range group {
			def := localSchema(doc, defs[key])
			q := requirement{"header", "authorization", ""}
			switch def["type"] {
			case "apiKey":
				q.name = str(def["name"])
				q.where = str(def["in"])
				if q.where == "header" {
					q.name = strings.ToLower(q.name)
				}
				if q.name == "" || len(q.name) > 100 || (q.where != "header" && q.where != "query") {
					q.where = "unknown"
				}
			case "http":
				q.scheme = strings.ToLower(str(def["scheme"]))
				if q.scheme != "basic" && q.scheme != "bearer" {
					q.where = "unknown"
				}
			case "basic":
				q.scheme = "basic"
			default:
				q.where = "unknown"
			}
			reqs = append(reqs, q)
		}
		if len(reqs) == 0 {
			rules.choices = nil
			return rules, complete
		}
		rules.choices = append(rules.choices, reqs)
	}
	return rules, complete
}
func (r *Report) checkInputs(c Call, rules requirements) {
	if len(rules.fields)+len(rules.choices) == 0 {
		return
	}
	r.InputChecks++
	// 0 absent, 1 indeterminate, 2 visible. Alternatives are ORs of ANDs.
	check := func(q requirement) int {
		f := c.facts
		if f == nil || q.where == "unknown" {
			return 1
		}
		list, dynamic := f.Headers, f.DynamicHeaders
		if q.where == "query" {
			list, dynamic = f.Query, f.DynamicQuery
		}
		for _, name := range list {
			if name == q.name {
				if q.scheme == "" {
					return 2
				}
				if f.Authorization == "unknown" {
					return 1
				}
				if f.Authorization == q.scheme {
					return 2
				}
				return 0
			}
		}
		if dynamic {
			return 1
		}
		return 0
	}
	for _, q := range rules.fields {
		switch check(q) {
		case 0:
			r.apiIssue(c, "API_"+strings.ToUpper(q.where)+"_MISSING", q.name)
		case 1:
			r.apiIssue(c, "API_INPUT_UNKNOWN", q.where+" "+q.name)
		}
	}
	if len(rules.choices) == 0 {
		return
	}
	r.AuthChecks++
	best := 0
	for _, group := range rules.choices {
		state := 2
		for _, q := range group {
			state = min(state, check(q))
		}
		best = max(best, state)
	}
	if best == 0 {
		r.apiIssue(c, "API_AUTH_MISSING", "")
	} else if best == 1 {
		r.apiIssue(c, "API_AUTH_UNKNOWN", "")
	}
}
