package routeaudit

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Read data only. Reject aliases, merges, explicit tags and extra documents.
func decodeYAML(raw []byte) object {
	d := yaml.NewDecoder(bytes.NewReader(raw))
	var n, extra yaml.Node
	if d.Decode(&n) != nil || len(n.Content) != 1 || d.Decode(&extra) != io.EOF {
		return nil
	}
	remaining := 100000
	var convert func(*yaml.Node, int) (any, bool)
	convert = func(n *yaml.Node, depth int) (any, bool) {
		remaining--
		if depth > 32 || remaining < 0 || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 {
			return nil, false
		}
		switch n.Kind {
		case yaml.MappingNode:
			m := object{}
			for i := 0; i < len(n.Content); i += 2 {
				k := n.Content[i]
				if k.Kind != yaml.ScalarNode || k.Anchor != "" || k.Style&yaml.TaggedStyle != 0 || k.Value == "<<" {
					return nil, false
				}
				if _, dup := m[k.Value]; dup {
					return nil, false
				}
				v, ok := convert(n.Content[i+1], depth+1)
				if !ok {
					return nil, false
				}
				m[k.Value] = v
			}
			return m, true
		case yaml.SequenceNode:
			a := []any{}
			for _, child := range n.Content {
				v, ok := convert(child, depth+1)
				if !ok {
					return nil, false
				}
				a = append(a, v)
			}
			return a, true
		case yaml.ScalarNode:
			if n.Tag == "!!int" || n.Tag == "!!float" {
				var number float64
				if n.Decode(&number) != nil || math.IsNaN(number) || math.IsInf(number, 0) {
					return nil, false
				}
				return number, true
			}
			if n.Tag == "!!bool" {
				return strings.EqualFold(n.Value, "true"), true
			}
			if n.Tag == "!!null" {
				return nil, true
			}
			return n.Value, true
		}
		return nil, false
	}
	v, ok := convert(n.Content[0], 0)
	if !ok {
		return nil
	}
	return obj(v)
}

// The parser sends fingerprints only. Never include enum values in findings.
func scalarID(value any) (string, bool) {
	var raw []byte
	switch x := value.(type) {
	case string:
		raw = []byte("s" + x)
	case bool:
		raw = []byte(strconv.FormatBool(x))
	case nil:
		raw = []byte("null")
	case float64:
		if math.Abs(x) > 9007199254740991 {
			return "", false
		}
		if x == 0 {
			x = 0
		}
		raw = binary.BigEndian.AppendUint64([]byte("n"), math.Float64bits(x))
	default:
		return "", false
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), true
}

type shapeRule struct {
	closed   bool
	enum     map[string]bool
	kind     string
	required bool
	nullable bool
	children map[string]*shapeRule
	keys     []string
	item     *shapeRule
}

func schemaTree(doc object, x any) (*shapeRule, bool) {
	budget := 256
	var parse func(any, int) *shapeRule
	parse = func(raw any, depth int) *shapeRule {
		budget--
		if budget < 0 || depth > 8 {
			return nil
		}
		s := localSchema(doc, raw)
		for _, k := range []string{"allOf", "anyOf", "oneOf", "not"} {
			if s[k] != nil {
				return nil
			}
		}
		n := &shapeRule{kind: str(s["type"]), nullable: s["nullable"] == true}
		if raw, exists := s["enum"]; exists {
			list, ok := raw.([]any)
			if !ok || len(list) == 0 || len(list) > 256 || n.kind == "object" || n.kind == "array" {
				return nil
			}
			n.enum = map[string]bool{}
			for _, v := range list {
				id, ok := scalarID(v)
				if !ok {
					return nil
				}
				n.enum[id] = true
			}
		}
		switch n.kind {
		case "array":
			n.item = parse(s["items"], depth+1)
			if n.item == nil {
				return nil
			}
		case "object":
			n.children = map[string]*shapeRule{}
			props := obj(s["properties"])
			n.closed = s["additionalProperties"] == false
			if s["properties"] != nil && props == nil {
				return nil
			}
			if len(props) == 0 && !n.closed || len(props) > 64 {
				return nil
			}
			for name, v := range props {
				if len(name) > 64 || !ident.MatchString(name) {
					return nil
				}
				child := parse(v, depth+1)
				if child == nil {
					return nil
				}
				n.keys = append(n.keys, name)
				n.children[name] = child
			}
			sort.Strings(n.keys)
			if raw, ok := s["required"]; ok {
				a, ok := raw.([]any)
				if !ok {
					return nil
				}
				for _, v := range a {
					child := n.children[str(v)]
					if child == nil || child.required {
						return nil
					}
					child.required = true
				}
			}
		case "string", "number", "integer", "boolean":
		default:
			return nil
		}
		return n
	}
	n := parse(x, 0)
	if n == nil {
		return nil, false
	}
	n.required = true
	return n, true
}
func (r *Report) compareShape(c Call, rule *shapeRule, response bool) {
	if rule == nil {
		return
	}
	issue := func(code, info string) {
		prefix := "API_"
		if response {
			prefix = "RESPONSE_"
		}
		r.apiIssue(c, prefix+code, info)
	}
	if c.Shape == "" {
		issue("BODY_UNKNOWN", "")
		return
	}
	fields := map[string]string{}
	if c.Shape != "-" {
		fields["$"] = "object"
	}
	for _, f := range strings.Fields(c.Shape) {
		k, t, ok := strings.Cut(f, ":")
		if ok {
			fields[k] = t
		}
	}
	var walk func(string, *shapeRule)
	walk = func(k string, n *shapeRule) {
		if len(r.APIIssues) > maxObservations {
			return
		}
		got := fields[k]
		if got == "" {
			if n.required {
				issue("FIELD_MISSING", k+":"+n.kind)
			}
			return
		}
		if got == "?" {
			issue("BODY_UNKNOWN", k)
			return
		}
		if n.enum != nil {
			if id := fields["@"+k]; id == "" {
				issue("BODY_UNKNOWN", k)
				return
			} else if !n.enum[id] {
				issue("ENUM_MISMATCH", k)
				return
			}
		}
		if got == "null" && n.nullable {
			return
		}
		if got != n.kind && !(got == "integer" && n.kind == "number") {
			issue("TYPE_MISMATCH", k+" · "+got+" → "+n.kind)
			return
		}
		if got == "array" {
			for i := 0; i < 64; i++ {
				key := k + "[" + strconv.Itoa(i) + "]"
				if fields[key] == "" {
					break
				}
				walk(key, n.item)
			}
		}
		if got == "object" {
			if n.closed {
				prefix := ""
				if k != "$" {
					prefix = k + "."
				}
				var extras []string
				for field := range fields {
					name, found := strings.CutPrefix(field, prefix)
					if !found || name == "$" || strings.HasPrefix(name, "@") || strings.ContainsAny(name, ".[") {
						continue
					}
					if n.children[name] == nil {
						extras = append(extras, field)
					}
				}
				sort.Strings(extras)
				for _, field := range extras {
					issue("ADDITIONAL_PROPERTY", field)
				}
			}
			for _, name := range n.keys {
				key := name
				if k != "$" {
					key = k + "." + name
				}
				walk(key, n.children[name])
			}
		}
	}
	walk("$", rule)
}
