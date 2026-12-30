package architecture

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"strings"
)

//go:embed namespaces.py
var namespaceScript string

// Ordinary member access is not a dependency. Require a complete declared
// namespace/package prefix, not a substring such as App.Infra in App.Infrared.
func hasProjectPrefix[T any](name string, scopes map[string]T) bool {
	for i := 0; i < len(name); i++ {
		if name[i] == '.' {
			if _, ok := scopes[name[:i]]; ok {
				return true
			}
		}
	}
	return false
}

func nsEnabled() bool { return os.Getenv("DEVDOCTOR_NS_PYTHON") != "" }

var phpAdapter = analyzerAdapter{"php-use", 1, func(ctx context.Context, req analyzerRequest) (readFacts, error) {
	return namespaceFacts(ctx, req, "php")
}}
var csAdapter = analyzerAdapter{"csharp-using", 1, func(ctx context.Context, req analyzerRequest) (readFacts, error) {
	return namespaceFacts(ctx, req, "cs")
}}

type namespaceOutput struct {
	Defs  []struct{ Scope, Name string }
	Items []struct {
		URI, Kind string
		Line      int
	}
	Error string
}

func namespaceFacts(ctx context.Context, req analyzerRequest, lang string) (readFacts, error) {
	if len(req.paths) == 0 {
		return nil, nil
	}
	dec, err := directiveParser(ctx, req, lang, namespaceScript, "DEVDOCTOR_NS")
	if err != nil {
		return nil, err
	}
	php := lang == "php"
	sep := "."
	if php {
		sep = "\\"
	}
	key := func(name string) string {
		if php {
			return strings.ToLower(name)
		}
		return name
	}
	types := map[string][]string{}
	spaces := map[string][]string{}
	outputs := map[string]namespaceOutput{}
	facts := map[string]*fileFacts{}
	for _, p := range req.paths {
		var data namespaceOutput
		if err := dec.Decode(&data); err != nil {
			return nil, err
		}
		outputs[p] = data
		facts[p] = &fileFacts{directiveIssue: data.Error}
		seen := map[string]bool{}
		for _, def := range data.Defs {
			name := def.Name
			if def.Scope != "" {
				name = def.Scope + sep + def.Name
				if !seen[def.Scope] {
					spaces[def.Scope] = append(spaces[def.Scope], p)
					seen[def.Scope] = true
				}
			}
			types[key(name)] = append(types[key(name)], p)
		}
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("invalid namespace output")
	}
	for _, owners := range types {
		if len(owners) > 1 {
			for _, p := range owners {
				facts[p].directiveIssue = "duplicate type"
			}
		}
	}
	remaining := 50000
	for _, p := range req.paths {
		f := facts[p]
		for _, imp := range outputs[p].Items {
			if imp.URI == "" || imp.Line < 1 {
				return nil, fmt.Errorf("invalid namespace import")
			}
			owners := types[key(imp.URI)]
			if imp.Kind == "qualified" && sep == "." {
				if !hasProjectPrefix(imp.URI, spaces) {
					continue
				}
				target := imp.URI
				for len(owners) == 0 && strings.Count(target, ".") > 1 {
					target = target[:strings.LastIndexByte(target, '.')]
					owners = types[key(target)]
				}
			}
			if imp.Kind == "namespace" {
				owners = spaces[imp.URI]
			} else if imp.Kind == "alias" && len(spaces[imp.URI]) > 0 {
				if len(owners) > 0 {
					owners = nil
				} else {
					owners = spaces[imp.URI]
				}
			} else if len(owners) != 1 {
				owners = nil
			}
			if len(owners) == 0 {
				f.directiveIssue = "unresolved or ambiguous import"
				owners = []string{""}
			}
			remaining -= len(owners)
			if remaining < 0 {
				return nil, fmt.Errorf("namespace graph exceeds 50000 edges")
			}
			for _, owner := range owners {
				f.imports = append(f.imports, sourceDependency{Import: imp.URI, TargetRel: owner, Line: imp.Line})
			}
		}
	}
	return func(p string) (fileFacts, error) {
		f, ok := facts[p]
		if !ok {
			return fileFacts{}, fmt.Errorf("missing namespace source")
		}
		return *f, nil
	}, nil
}
