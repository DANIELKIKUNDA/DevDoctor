package architecture

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Adapter version is independent of the installed interpreter version.
// There is deliberately no lookup of plugins in an inspected repository.
const adapterContract = 1

type analyzerRequest struct {
	tree     scanTree
	policy   config.ArchitecturePolicy
	paths    []string
	outside  []string // existing local sources that the policy does not audit
	readOnly map[string][]string
	http     []string
	effects  map[string]config.TypeScriptEffects
}

// fileFacts is consumed one file at a time. Keep the source position and
// fingerprint, and leave policy decisions, waivers and graph rules downstream.
type fileFacts struct {
	javaLimited    bool
	directiveIssue string
	unreadable     string // syntax error: nothing else is known about the file
	imports        []sourceDependency
	unknown        []unverifiableImport
	signals        []signal
}

type signal struct {
	kind        string
	line        int
	api         string
	fingerprint string
}

type readFacts func(string) (fileFacts, error)

type analyzerAdapter struct {
	id      string
	version int
	load    func(context.Context, analyzerRequest) (readFacts, error)
}

func (a analyzerAdapter) prepare(ctx context.Context, req analyzerRequest) (readFacts, error) {
	if a.version != adapterContract || a.id == "" || a.load == nil {
		return nil, fmt.Errorf("unsupported analyzer contract")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return a.load(ctx, req)
}

var pythonAdapter = analyzerAdapter{"python-ast", 1, loadPythonFacts}
var scriptAdapter = analyzerAdapter{"js-ts-ast", 1, loadScriptFacts}

func loadPythonFacts(ctx context.Context, req analyzerRequest) (readFacts, error) {
	p := req.policy
	out, err := scanPython(keepUnreadable(ctx, p), req.tree, req.paths, req.readOnly, p.DynamicImports)
	if err != nil {
		return nil, err
	}
	var layout *projectLayout
	if p.ProjectLayout {
		layout = newProjectLayout(req.tree)
	}
	return func(rel string) (fileFacts, error) {
		x, ok := out[rel]
		if !ok {
			return fileFacts{}, fmt.Errorf("missing Python analyzer output for %s", rel)
		}
		if x.Error != "" {
			return fileFacts{unreadable: x.Error}, nil
		}
		var f fileFacts
		if p.DynamicImports {
			x.Imports = append(append([]pythonImport(nil), x.Imports...), x.DynamicImports...)
			f.unknown = x.UnverifiableImports
		}
		f.imports = pythonDependenciesIn(layout, req.tree, rel, p.PythonRoots, x, p.CheckRelativeImports)
		emit := func(kind string, events []pythonSQL) {
			for _, e := range events {
				f.signals = append(f.signals, signal{kind, e.Line, "", e.Fingerprint})
			}
		}
		emit("orm-write", x.ORMWrites)
		emit("sql-write", x.Writes)
		emit("sql", x.SQL)
		return f, nil
	}, nil
}

func loadScriptFacts(ctx context.Context, req analyzerRequest) (readFacts, error) {
	p := req.policy
	selected := map[string]bool{}
	for _, p := range req.paths {
		selected[p] = true
	}
	out, err := scanWithAliases(keepUnreadable(ctx, p), req.tree, req.paths, req.http, req.effects, p.ImportAliases, p.DynamicImports)
	if err != nil {
		return nil, err
	}
	var layout *projectLayout
	if p.ProjectLayout && p.TypeScriptAST {
		layout = newProjectLayout(req.tree)
	}
	return func(rel string) (fileFacts, error) {
		x, ok := out[rel]
		if p.TypeScriptAST && !ok {
			return fileFacts{}, fmt.Errorf("missing JS/TS analyzer output for %s", rel)
		}
		if x.Error != "" {
			return fileFacts{unreadable: x.Error}, nil
		}
		ext := strings.ToLower(filepath.Ext(rel))
		if isComponent(ext) && !p.TypeScriptAST {
			return fileFacts{directiveIssue: "requires TypeScript AST"}, nil
		}
		deps, err := sourceDependencies(req.tree, filepath.Join(req.tree.root, filepath.FromSlash(rel)), rel, "", ext, p.ImportAliases, p.TypeScriptAST, x.Imports)
		if err != nil {
			return fileFacts{}, err
		}
		if layout != nil {
			layout.link(rel, deps)
		}
		f := fileFacts{imports: deps}
		if isComponent(ext) {
			f.directiveIssue = x.ComponentIssue
			if len(x.UnverifiableImports) > 0 {
				f.directiveIssue = "computed import"
			}
			for i, d := range f.imports {
				// Libraries and files that exist need no remark. Missing and
				// undeclared names have their own one.
				if layout != nil && (d.External || d.Other || d.Missing || d.Undeclared || layout.single(rel, d)) {
					continue
				}
				base := scriptBase(rel, d.Import, p.ImportAliases)
				count := 0
				if base != "" {
					for _, candidate := range scriptCandidates(base) {
						if selected[candidate] {
							count++
						}
					}
				}
				if count != 1 || !selected[d.TargetRel] {
					f.directiveIssue = "missing, external or ambiguous component import"
					f.imports[i].TargetRel = ""
					f.imports[i].ContextTarget = ""
				}
			}
		}
		if p.DynamicImports {
			if p.DenyUnverifiableDynamicImports && !p.TypeScriptAST {
				return fileFacts{}, fmt.Errorf("deny_unverifiable_dynamic_imports requires typescript_ast: true for classified JavaScript/TypeScript sources")
			}
			f.unknown = x.UnverifiableImports
		}
		for _, e := range x.Effects {
			if _, ok := effectMessages[e.Code]; !ok {
				return fileFacts{}, fmt.Errorf("invalid effect diagnostic")
			}
			f.signals = append(f.signals, signal{e.Code, e.Line, e.API, e.Fingerprint})
		}
		for _, e := range x.HTTP {
			f.signals = append(f.signals, signal{"http", e.Line, e.API, e.Fingerprint})
		}
		return f, nil
	}, nil
}

func applySignals(r *Report, p config.ArchitecturePolicy, rel, from string, marked bool, signals []signal) error {
	for _, s := range signals {
		code, message := "", ""
		switch s.kind {
		case "orm-write":
			if !marked {
				continue
			}
			code, message = "ARCH_CQRS_ORM_WRITE_FORBIDDEN", "potential SQLAlchemy mutation in configured read-only Python source"
		case "sql-write":
			if !marked {
				continue
			}
			code, message = "ARCH_CQRS_WRITE_FORBIDDEN", "potential database mutation in configured read-only Python source"
		case "sql":
			if !p.Rules[from].DenyPythonSQL {
				continue
			}
			code, message = "ARCH_SQL_FORBIDDEN", "SQL literal forbidden in this layer; use a persistence adapter behind a port"
		case "http":
			if !p.Rules[from].DenyTypeScriptHTTP {
				continue
			}
			code, message = "ARCH_HTTP_FORBIDDEN", "direct global HTTP API forbidden in this layer; use an adapter behind a port"
		default:
			msg, known := effectMessages[s.kind]
			if !known || s.line <= 0 || !sha256Hash.MatchString(s.fingerprint) {
				return fmt.Errorf("invalid effect diagnostic")
			}
			code, message = s.kind, msg
		}
		r.Violations++
		r.Findings = append(r.Findings, Finding{Code: code, Severity: "error", File: rel, Line: s.line, From: from, Import: s.api, Fingerprint: s.fingerprint, Message: message})
	}
	return nil
}
