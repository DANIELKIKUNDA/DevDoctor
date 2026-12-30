package routeaudit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type object = map[string]any

func obj(x any) object { m, _ := x.(object); return m }
func str(x any) string { v, _ := x.(string); return v }

type operation struct {
	request   *shapeRule
	inputs    requirements
	responses map[string]*shapeRule
	implicit  string
	statuses  map[string]bool
	required  bool
}

func specKey(method, url string) string {
	a := strings.Split(url, "/")
	for i, v := range a {
		if param(v) {
			a[i] = "{}"
		}
	}
	return method + " " + strings.Join(a, "/")
}
func localSchema(doc object, x any) object {
	s := obj(x)
	for i := 0; i < 12; i++ {
		if _, ok := s["$ref"]; !ok {
			return s
		}
		ref := str(s["$ref"])
		if len(s) != 1 || len(ref) > 512 || !strings.HasPrefix(ref, "#/") {
			return nil
		}
		s = doc
		for _, k := range strings.Split(ref[2:], "/") {
			s = obj(s[strings.ReplaceAll(strings.ReplaceAll(k, "~1", "/"), "~0", "~")])
		}
	}
	return nil
}
func (r *Report) loadSpec(root string) map[string]operation {
	fail := func(code string) map[string]operation { r.apiIssue(Call{}, code, ""); return nil }
	var data []byte
	yamlFile := false
	for _, name := range []string{"openapi.json", "swagger.json", "openapi.yaml", "swagger.yaml", "openapi.yml", "swagger.yml"} {
		p := filepath.Join(root, name)
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !st.Mode().IsRegular() || data != nil {
			return fail("SPEC_INVALID")
		}
		yamlFile = !strings.HasSuffix(name, ".json")
		data, e = readRegularSource(root, p, st)
		if e != nil {
			return fail("SPEC_INVALID")
		}
	}
	if data == nil {
		return fail("SPEC_MISSING")
	}
	var doc object
	if yamlFile {
		doc = decodeYAML(data)
		if doc == nil {
			return fail("SPEC_INVALID")
		}
	} else if uniqueSpecJSON(data) != nil || json.Unmarshal(data, &doc) != nil {
		return fail("SPEC_INVALID")
	}
	v2 := doc["swagger"] == "2.0"
	v := str(doc["openapi"])
	if v2 == (strings.HasPrefix(v, "3.0.") || strings.HasPrefix(v, "3.1.")) {
		return fail("SPEC_INVALID")
	}
	prefix := ""
	if v2 {
		prefix = str(doc["basePath"])
	} else if doc["servers"] != nil {
		servers, ok := doc["servers"].([]any)
		if !ok || len(servers) != 1 {
			return fail("SPEC_INVALID")
		}
		prefix = str(obj(servers[0])["url"])
		if routePath(prefix) == "" || strings.Contains(prefix, "{") {
			return fail("SPEC_INVALID")
		}
	}
	if prefix == "/" {
		prefix = ""
	}
	paths := obj(doc["paths"])
	if len(paths) == 0 || len(paths) > 512 {
		return fail("SPEC_INVALID")
	}
	var urls []string
	for u := range paths {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	ops := map[string]operation{}
	for _, url := range urls {
		item := obj(paths[url])
		full := joinPrefix(prefix, url)
		if routePath(url) == "" || routePath(full) == "" || item == nil || item["$ref"] != nil || item["servers"] != nil {
			return fail("SPEC_INVALID")
		}
		for _, method := range []string{"get", "post", "put", "patch", "delete", "options", "head", "trace"} {
			if _, exists := item[method]; !exists {
				continue
			}
			o := obj(item[method])
			key := specKey(strings.ToUpper(method), full)
			if _, ok := ops[key]; ok || o == nil || len(ops) >= 512 || o["servers"] != nil {
				return fail("SPEC_INVALID")
			}
			c := Call{Method: strings.ToUpper(method), Path: full}
			var op operation
			var complete bool
			op.inputs, complete = inputRules(doc, item, o, v2)
			if !complete {
				r.apiIssue(c, "SPEC_PARTIAL", "parameters")
			}
			var body object
			if v2 {
				for _, ps := range []any{item["parameters"], o["parameters"]} {
					params, _ := ps.([]any)
					for _, p := range params {
						a := localSchema(doc, p)
						if a == nil || a["in"] == "formData" {
							r.apiIssue(c, "SPEC_PARTIAL", "request")
							continue
						}
						if a["in"] == "body" {
							body = a
						}
					}
				}
			} else if o["requestBody"] != nil {
				body = localSchema(doc, o["requestBody"])
				if body == nil {
					r.apiIssue(c, "SPEC_PARTIAL", "request")
				}
			}
			schema := func(a object) any {
				if v2 {
					return a["schema"]
				}
				return obj(obj(a["content"])["application/json"])["schema"]
			}
			if body != nil {
				op.required = body["required"] == true
				var ok bool
				op.request, ok = schemaTree(doc, schema(body))
				if !ok {
					r.apiIssue(c, "SPEC_PARTIAL", "request")
				}
			}
			responses := obj(o["responses"])
			op.statuses = map[string]bool{}
			if len(responses) == 0 || len(responses) > 32 {
				return fail("SPEC_INVALID")
			}
			op.responses = map[string]*shapeRule{}
			var success []string
			partial := false
			for code, ref := range responses {
				if strings.HasPrefix(code, "x-") {
					continue
				}
				if code != "default" && (len(code) != 3 || code[0] < '1' || code[0] > '5' || (code[1:] != "XX" && strings.Trim(code[1:], "0123456789") != "")) {
					return fail("SPEC_INVALID")
				}
				op.statuses[code] = true
				if code[0] == '2' {
					success = append(success, code)
				}
				if code == "204" || code == "304" {
					continue
				}
				resp := localSchema(doc, ref)
				if resp == nil {
					partial = true
					continue
				}
				if schema(resp) == nil && resp["description"] != nil && resp["content"] == nil {
					continue
				}
				tree, ok := schemaTree(doc, schema(resp))
				if !ok {
					partial = true
					continue
				}
				op.responses[code] = tree
			}
			if partial {
				r.apiIssue(c, "SPEC_PARTIAL", "response")
			}
			if len(success) == 1 {
				op.implicit = success[0]
			}
			ops[key] = op
		}
	}
	if len(ops) == 0 {
		return fail("SPEC_INVALID")
	}
	r.SpecOperations = len(ops)
	return ops
}
func (r *Report) checkResponses(ops map[string]operation) {
	if ops == nil {
		return
	}
	seen := map[string]bool{}
	for _, d := range r.Declared {
		if !d.Resolved {
			continue
		}
		k := specKey(d.Method, d.Path)
		op, ok := ops[k]
		c := Call{File: d.File, Line: d.Line, Method: d.Method, Path: d.Path, Shape: d.response}
		if !ok {
			r.apiIssue(c, "SPEC_UNDOCUMENTED", "")
			continue
		}
		seen[k] = true
		code := d.status
		if code != "" {
			r.StatusChecks++
			if !op.statuses[code] {
				if op.statuses[code[:1]+"XX"] {
					code = code[:1] + "XX"
				} else if op.statuses["default"] {
					code = "default"
				} else {
					r.apiIssue(c, "RESPONSE_STATUS", code)
					if strings.HasPrefix(code, "2") {
						code = op.implicit
					} else {
						code = ""
					}
				}
			}
		} else {
			code = op.implicit
			if code == "" && len(op.responses) > 0 {
				r.apiIssue(c, "RESPONSE_STATUS_UNKNOWN", "")
			}
		}
		if rule := op.responses[code]; rule != nil {
			r.ResponseChecks++
			r.compareShape(c, rule, true)
		}
		if len(r.APIIssues) > maxObservations {
			return
		}
	}
	var keys []string
	for k := range ops {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		r.apiIssue(Call{}, "SPEC_NO_ROUTE", k)
	}
}
func uniqueSpecJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var scan func(int) error
	scan = func(depth int) error {
		if depth > 32 {
			return errors.New("configuration JSON trop imbriquée")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				key, ok := k.(string)
				if !ok {
					return errors.New("clé JSON invalide")
				}
				if seen[key] {
					return errors.New("clé JSON dupliquée")
				}
				seen[key] = true
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for d.More() {
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
		default:
			return errors.New("structure JSON invalide")
		}
		end, e := d.Token()
		if e != nil {
			return e
		}
		if (delim == '{' && end != json.Delim('}')) || (delim == '[' && end != json.Delim(']')) {
			return errors.New("structure JSON invalide")
		}
		return nil
	}
	if e := scan(0); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("contenu après la configuration JSON")
	}
	return nil
}
