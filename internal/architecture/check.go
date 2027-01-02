package architecture

import (
	"bufio"
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type Finding struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	File        string `json:"file"`
	Line        int    `json:"line,omitempty"`
	From        string `json:"from"`
	To          string `json:"to"`
	Import      string `json:"import"`
	Message     string `json:"message"`
	Waiver      string `json:"waiver,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`

	// Target is the other end of a loop. It stays out of the published reports.
	Target string `json:"-"`
}
type Report struct {
	Findings             []Finding       `json:"findings"`
	Inventory            SourceInventory `json:"inventory"`
	ContextCheckedFiles  int             `json:"context_checked_files,omitempty"`
	ContextCoverage      map[string]int  `json:"context_coverage,omitempty"`
	ReadOnlyCheckedFiles int             `json:"read_only_checked_files,omitempty"`
	CheckedFiles         int             `json:"checked_files"`
	Coverage             map[string]int  `json:"coverage"`
	Violations           int             `json:"violations"`
	Waived               int             `json:"waived"`
	Cycles               []string        `json:"cycles,omitempty"`
}

func Check(ctx context.Context, root string, p config.ArchitecturePolicy) (Report, error) {
	return checkTree(ctx, scanTree{root: root}, p)
}

func checkTree(ctx context.Context, tree scanTree, p config.ArchitecturePolicy) (Report, error) {
	tree.targets = map[string]string{}
	root := tree.root
	var edges map[string][]sourceDependency
	effects := map[string]config.TypeScriptEffects{}
	active := map[string]int{}
	for name, rule := range p.Rules {
		if rule.TypeScriptEffects.Enabled() {
			if !p.TypeScriptAST {
				return Report{}, fmt.Errorf("effect rules require typescript_ast: true")
			}
			active[name] = 0
		}
		if rule.DenyCycles || len(rule.DenyReachable) > 0 {
			edges = map[string][]sourceDependency{}
		}
		if rule.DenyTypeScriptHTTP && !p.TypeScriptAST {
			return Report{}, fmt.Errorf("deny_typescript_http requires typescript_ast: true")
		}
	}
	var javaFiles, dartFiles, phpFiles, csFiles []string
	// Local sources without an architecture group. They are never audited, but an
	// import that reaches one of them is neither a library nor a missing file.
	outside := map[string][]string{}
	module := ""
	if tree.projected == nil {
		module = readModule(root)
	}
	r := Report{Coverage: map[string]int{}, Inventory: newInventory()}
	classify := newGroupClassifier(p.Groups, p.RecursivePatterns)
	var files, pythonFiles, tsFiles, httpFiles []string
	readOnly := map[string][]string{}
	readOnlyCoverage := map[string]int{}
	contextOwners := map[string]string{}
	contextPublicCoverage := map[string]map[string]int{}
	scopeCoverage := map[string]int{}
	if len(p.BoundedContexts) > 0 {
		r.ContextCoverage = map[string]int{}
	}
	finishInventory := stopTiming(ctx, "inventory")
	err := tree.walk(func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && technicalDirectory(d.Name()) {
				r.Inventory.ExcludedDirectories = append(r.Inventory.ExcludedDirectories, rel)
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if SourceLanguage(rel) == "" {
			return nil
		}
		supported := supportedSourceExtension(ext)
		r.Inventory.discover(rel, supported)
		fromGroups := classify.groupsFor(rel)
		contexts := contextsFor(rel, p.BoundedContexts, p.RecursivePatterns)
		inScope := matchContextAny(rel, p.ContextScope, p.RecursivePatterns)
		coverageScope := matchAny(rel, p.CoverageScope)
		excluded := matchAny(rel, p.CoverageExclude)
		// Explicit exclusions may not silence an architecture/context
		// classification or read-only contract, even under a broad glob.
		if excluded {
			if len(fromGroups) > 0 || len(contexts) > 0 || inScope || matchAny(rel, p.ReadOnlyPythonPaths) {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_COVERAGE_EXCLUSION_OVERLAP", Severity: "error", File: rel, Message: "explicit coverage exclusion overlaps an approved rule"})
				r.Inventory.record(rel, "rejected")
			} else {
				r.Inventory.record(rel, "excluded")
				if supported && d.Type().IsRegular() {
					outside[ext] = append(outside[ext], rel)
				}
			}
			return nil
		}
		if !supported {
			r.Inventory.record(rel, "unsupported")
			if coverageScope {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_COVERAGE_UNSUPPORTED", Severity: "error", File: rel, Message: "no architecture analyzer is available for this source language"})
			}
			return nil
		}
		if ext == ".go" && strings.HasSuffix(rel, "_test.go") {
			r.Inventory.record(rel, "excluded")
			return nil
		}
		if inScope || len(contexts) > 0 {
			if !inScope || len(contexts) != 1 {
				code := "ARCH_CONTEXT_UNCLASSIFIED"
				if len(contexts) > 1 {
					code = "ARCH_CONTEXT_AMBIGUOUS"
				}
				if !inScope {
					code = "ARCH_CONTEXT_OUTSIDE_SCOPE"
				}
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: code, Severity: "error", File: rel, From: strings.Join(contexts, ","), Message: "each context source must be inside the declared scope and have exactly one owner"})
				r.Inventory.record(rel, "rejected")
				return nil
			}
			contextOwners[rel] = contexts[0]
		}
		if ext == ".py" {
			for _, pattern := range p.ReadOnlyPythonPaths {
				if config.MatchArchitecturePattern(rel, pattern) {
					readOnly[rel] = append(readOnly[rel], pattern)
				}
			}
		}
		if len(readOnly[rel]) > 0 && len(fromGroups) == 0 {
			r.Inventory.record(rel, "rejected")
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_CQRS_UNCLASSIFIED", Severity: "error", File: rel, Message: "read-only Python source must belong to one architecture group"})
			return nil
		}
		if len(fromGroups) == 0 && contextOwners[rel] == "" {
			r.Inventory.record(rel, "unclassified")
			if d.Type().IsRegular() {
				outside[ext] = append(outside[ext], rel)
			}
			if coverageScope {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_COVERAGE_UNCLASSIFIED", Severity: "error", File: rel, Message: "source belongs to the explicit coverage scope but matches no approved group or context"})
			}
			return nil
		}
		if len(fromGroups) > 1 {
			r.Inventory.record(rel, "rejected")
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_AMBIGUOUS_GROUP", Severity: "error", File: rel, From: strings.Join(fromGroups, ","), Message: "source file matches multiple architecture groups"})
			return nil
		}
		if !d.Type().IsRegular() {
			r.Inventory.record(rel, "rejected")
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_NONREGULAR_SOURCE", Severity: "error", File: rel, Message: "classified source is not a regular file"})
			return nil
		}
		files = append(files, rel)
		if ext == ".py" {
			pythonFiles = append(pythonFiles, rel)
		} else if ext == ".php" {
			phpFiles = append(phpFiles, rel)
		} else if ext == ".cs" {
			csFiles = append(csFiles, rel)
		} else if ext == ".dart" {
			dartFiles = append(dartFiles, rel)
		} else if ext == ".java" {
			javaFiles = append(javaFiles, rel)
		} else if ext != ".go" && p.TypeScriptAST {
			tsFiles = append(tsFiles, rel)
			group := classify.groupFor(rel)
			if effect := p.Rules[group].TypeScriptEffects; effect.Enabled() {
				effects[rel] = effect
				active[group]++
			}
			if p.Rules[group].DenyTypeScriptHTTP {
				httpFiles = append(httpFiles, rel)
			}
		}
		return nil
	})
	finishInventory()
	if err != nil {
		return r, err
	}
	if len(pythonFiles) > 0 {
		for _, sourceRoot := range p.PythonRoots {
			info, e := tree.stat(sourceRoot, false)
			if e != nil || !info.IsDir() {
				return r, fmt.Errorf("configured Python root does not exist or is not a directory: %s", sourceRoot)
			}
		}
	}
	finishPython := stopTiming(ctx, "python")
	py, err := pythonAdapter.prepare(ctx, analyzerRequest{tree: tree, policy: p, paths: pythonFiles, readOnly: readOnly})
	finishPython()
	if err != nil {
		return r, err
	}
	finishTS := stopTiming(ctx, "typescript")
	tsImports, err := scriptAdapter.prepare(ctx, analyzerRequest{tree: tree, policy: p, paths: tsFiles, http: httpFiles, effects: effects})
	finishTS()
	if err != nil {
		return r, err
	}
	java, err := javaAdapter.prepare(ctx, analyzerRequest{tree: tree, policy: p, paths: javaFiles, outside: outside[".java"]})
	if err != nil {
		return r, err
	}
	dart, err := dartAdapter.prepare(ctx, analyzerRequest{tree: tree, policy: p, paths: dartFiles, outside: outside[".dart"]})
	if err != nil {
		return r, err
	}
	php, err := phpAdapter.prepare(ctx, analyzerRequest{tree: tree, policy: p, paths: phpFiles, outside: outside[".php"]})
	if err != nil {
		return r, err
	}
	cs, err := csAdapter.prepare(ctx, analyzerRequest{tree: tree, policy: p, paths: csFiles, outside: outside[".cs"]})
	if err != nil {
		return r, err
	}
	finishRules := stopTiming(ctx, "resolution_and_rules")
	defer finishRules()
	trace, _ := ctx.Value(evidenceKey{}).(*AnalyzerEvidence)
	if trace != nil {
		trace.index(files)
	}
	selectedScripts := map[string]bool{}
	if p.StrictLocalImports {
		for _, name := range files {
			selectedScripts[name] = true
		}
	}
	for _, rel := range files {
		from := classify.groupFor(rel)
		contextID := contextOwners[rel]
		path := filepath.Join(root, filepath.FromSlash(rel))
		ext := strings.ToLower(filepath.Ext(rel))
		var facts fileFacts
		var factErr error
		engine := scriptAdapter.id
		switch ext {
		case ".php":
			engine = phpAdapter.id
			facts, factErr = php(rel)
		case ".cs":
			engine = csAdapter.id
			facts, factErr = cs(rel)
		case ".dart":
			engine = dartAdapter.id
			facts, factErr = dart(rel)
		case ".java":
			engine = javaAdapter.id
			facts, factErr = java(rel)
		case ".py":
			engine = pythonAdapter.id
			facts, factErr = py(rel)
		case ".go":
			engine = "go-imports"
			facts.imports, factErr = sourceDependencies(tree, path, rel, module, ext, p.ImportAliases, p.TypeScriptAST, nil)
		default:
			if !p.TypeScriptAST {
				engine = "js-ts-limited"
			}
			facts, factErr = tsImports(rel)
			if isComponent(ext) {
				engine = ext[1:] + "-script"
			}
		}
		if factErr != nil {
			return r, factErr
		}
		if p.DynamicImports && ext != ".go" {
			addDynamicImportFindings(&r, rel, from, p, facts.unknown)
		}
		if patterns := readOnly[rel]; len(patterns) > 0 {
			r.ReadOnlyCheckedFiles++
			for _, pattern := range patterns {
				readOnlyCoverage[pattern]++
			}
		}
		if err := applySignals(&r, p, rel, from, len(readOnly[rel]) > 0, facts.signals); err != nil {
			return r, err
		}
		if trace != nil {
			trace.record(engine, rel, facts, p.ImportAliases)
		}
		deps := facts.imports
		r.CheckedFiles++
		r.Inventory.record(rel, "checked")
		if facts.unreadable != "" {
			r.Inventory.record(rel, "limited")
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_SOURCE_UNREADABLE", Severity: "error", File: rel, Line: unreadableLine(facts.unreadable), From: from, Message: facts.unreadable})
		}
		if facts.directiveIssue != "" {
			r.Inventory.record(rel, "limited")
			r.Violations++
			kind := map[string]string{".dart": "DART", ".cs": "CSHARP", ".php": "PHP", ".vue": "VUE", ".svelte": "SVELTE"}[ext]
			finding := Finding{Code: "ARCH_" + kind + "_INCOMPLETE", Severity: "error", File: rel, Message: kind + ": " + facts.directiveIssue}
			for _, dep := range facts.imports {
				if !dep.Platform && !dep.External && !dep.Generated && !dep.Other && dep.TargetRel == "" {
					finding.Line = dep.Line
					finding.Import = dep.Import
					break
				}
			}
			r.Findings = append(r.Findings, finding)
		}
		if facts.javaLimited {
			r.Inventory.record(rel, "limited")
			r.Violations++
			finding := Finding{Code: "ARCH_JAVA_INCOMPLETE", Severity: "error", File: rel, Message: "Java: ambiguous or unresolved import, duplicate type, module or missing declaration"}
			for _, dep := range facts.imports {
				if !dep.Platform && !dep.External && !dep.Generated && dep.TargetRel == "" {
					finding.Line, finding.Import = dep.Line, dep.Import
					break
				}
			}
			r.Findings = append(r.Findings, finding)
		}
		if !p.TypeScriptAST && !isComponent(ext) && ext != ".java" && ext != ".dart" && ext != ".php" && ext != ".cs" && ext != ".py" && ext != ".go" {
			r.Inventory.record(rel, "limited")
			if matchAny(rel, p.CoverageScope) {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_COVERAGE_LIMITED", Severity: "error", File: rel, Message: "strict coverage scope requires the TypeScript AST provider for JavaScript/TypeScript sources"})
			}
		}
		if from != "" {
			r.Coverage[from]++
		}
		if contextID != "" {
			r.ContextCheckedFiles++
			r.ContextCoverage[contextID]++
			for _, pattern := range p.ContextScope {
				if boundaryMatch(rel, pattern, p.RecursivePatterns) {
					scopeCoverage[pattern]++
				}
			}
			if contextPublicCoverage[contextID] == nil {
				contextPublicCoverage[contextID] = map[string]int{}
			}
			for _, pattern := range p.BoundedContexts[contextID].PublicPaths {
				if boundaryMatch(rel, pattern, p.RecursivePatterns) {
					contextPublicCoverage[contextID][pattern]++
				}
			}
		}
		if edges != nil && ext != ".go" {
			if !isComponent(ext) && ext != ".py" && ext != ".java" && ext != ".dart" && ext != ".php" && ext != ".cs" && !p.TypeScriptAST {
				return r, fmt.Errorf("file graph checks require typescript_ast for JS/TS")
			}
			// Neighbours of one namespace may refer to each other freely inside a
			// layer, unless its rule says otherwise. The same reference to another
			// layer always stays in the graph.
			edges[rel] = deps
			if !p.Rules[from].DenyPackageCycles && slices.ContainsFunc(deps, func(d sourceDependency) bool { return d.Implicit }) {
				edges[rel] = slices.DeleteFunc(slices.Clone(deps), func(d sourceDependency) bool {
					return d.Implicit && classify.groupFor(d.TargetRel) == from
				})
			}
		}
		for i, dep := range deps {
			if dep.Undeclared {
				r.Findings = append(r.Findings, Finding{Code: "ARCH_LIBRARY_UNDECLARED", Severity: "warning", File: rel, Line: dep.Line, Import: dep.Import, Message: "library is not declared by the project"})
			}
			if dep.Missing && p.CheckRelativeImports {
				r.Findings = append(r.Findings, Finding{Code: "ARCH_LOCAL_MISSING", Severity: "warning", File: rel, Line: dep.Line, Import: dep.Import, Message: "local import has no resolved source"})
			} else if p.CheckRelativeImports && missingRelative(tree, rel, engine, dep, p) {
				severity := "error"
				if engine == scriptAdapter.id && filepath.Ext(dep.Import) == "" || engine == pythonAdapter.id && !strings.HasPrefix(dep.Import, ".") {
					severity = "warning"
				} else {
					r.Violations++
				}
				r.Findings = append(r.Findings, Finding{Code: "ARCH_LOCAL_MISSING", Severity: severity, File: rel, Line: dep.Line, Import: dep.Import, Message: "local import has no resolved source"})
			}
			if p.StrictLocalImports && (engine == scriptAdapter.id || isComponent(ext)) {
				base := scriptBase(rel, dep.Import, p.ImportAliases)
				if base != "" {
					matches := 0
					for _, name := range scriptCandidates(base) {
						if selectedScripts[name] {
							matches++
						}
					}
					if matches != 1 || !selectedScripts[dep.TargetRel] {
						code := "ARCH_LOCAL_UNRESOLVED"
						if matches > 1 {
							code = "ARCH_LOCAL_AMBIGUOUS"
						}
						r.Violations++
						r.Findings = append(r.Findings, Finding{Code: code, Severity: "error", File: rel, Line: dep.Line, Import: dep.Import, Message: "local import must resolve to one audited source"})
						// Keep import-name rules, but never follow a guessed target in a graph.

						dep.TargetRel, dep.ContextTarget = "", ""
						deps[i] = dep
					}
				}
			}
			if finding := contextDependency(contextID, rel, dep, p); finding != nil {
				r.Violations++
				r.Findings = append(r.Findings, *finding)
			}
			if from == "" {
				continue
			}
			for _, prefix := range p.Rules[from].DenyImports {
				if dep.Import == prefix || strings.HasPrefix(dep.Import, prefix+".") || (ext == ".php" && strings.HasPrefix(strings.ToLower(dep.Import)+"\\", strings.ToLower(prefix)+"\\")) || strings.HasPrefix(dep.Import, prefix+"/") || (strings.HasSuffix(prefix, ":") && strings.HasPrefix(dep.Import, prefix)) {
					r.Violations++
					r.Findings = append(r.Findings, Finding{Code: "ARCH_IMPORT_FORBIDDEN", Severity: "error", File: rel, Line: dep.Line, From: from, Import: dep.Import, Message: "forbidden import: " + prefix})
					break
				}
			}
			if dep.TargetRel == "" {
				continue
			}
			targetGroups := classify.groupsFor(dep.TargetRel)
			if len(targetGroups) == 0 {
				continue
			}
			if len(targetGroups) > 1 {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_AMBIGUOUS_TARGET", Severity: "error", File: rel, Line: dep.Line, From: from, To: strings.Join(targetGroups, ","), Import: dep.Import, Message: "import target matches multiple architecture groups"})
				continue
			}
			to := targetGroups[0]
			if to == from {
				continue
			}
			if denied(from, to, p.Rules) {
				if wid, ok := activeWaiver(from, to, p.Waivers, time.Now()); ok {
					r.Waived++
					r.Findings = append(r.Findings, Finding{Code: "ARCH_WAIVED", Severity: "info", File: rel, Line: dep.Line, From: from, To: to, Import: dep.Import, Message: "forbidden dependency explicitly waived", Waiver: wid})
				} else {
					r.Violations++
					r.Findings = append(r.Findings, Finding{Target: dep.TargetRel, Code: "ARCH_DEPENDENCY_FORBIDDEN", Severity: "error", File: rel, Line: dep.Line, From: from, To: to, Import: dep.Import, Message: fmt.Sprintf("%s must not depend on %s", from, to)})
				}
			}
		}
	}
	checkPaths(&r, edges, classify, p.Rules)
	if p.RequireCoverage {
		ids := make([]string, 0, len(p.Groups))
		for id := range p.Groups {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			if r.Coverage[id] == 0 {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_EMPTY_COVERAGE", Severity: "error", From: id, Message: "no supported source files analyzed for configured group"})
			}
		}
	}
	for _, pattern := range p.ReadOnlyPythonPaths {
		if readOnlyCoverage[pattern] == 0 {
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_CQRS_EMPTY_COVERAGE", Severity: "error", File: pattern, Message: "read-only Python path matched no analyzed files"})
		}
	}
	ids := make([]string, 0, len(p.BoundedContexts))
	for id := range p.BoundedContexts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, pattern := range p.ContextScope {
		if scopeCoverage[pattern] == 0 {
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_CONTEXT_EMPTY_COVERAGE", Severity: "error", File: pattern, Message: "context scope analyzed no files"})
		}
	}
	for _, id := range ids {
		if r.ContextCoverage[id] == 0 {
			r.Violations++
			r.Findings = append(r.Findings, Finding{Code: "ARCH_CONTEXT_EMPTY_COVERAGE", Severity: "error", From: id, Message: "bounded context analyzed no files"})
		}
		for _, pattern := range p.BoundedContexts[id].PublicPaths {
			if contextPublicCoverage[id][pattern] == 0 {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_CONTEXT_PUBLIC_EMPTY", Severity: "error", File: pattern, From: id, Message: "declared public interface has no owned analyzed source"})
			}
		}
	}
	// Reject an empty explicit scope rather than silently matching nothing.
	if len(p.CoverageScope) > 0 {
		for _, pattern := range p.CoverageScope {
			if !matchInventoryAny(r.Inventory, pattern) {
				r.Violations++
				r.Findings = append(r.Findings, Finding{Code: "ARCH_COVERAGE_SCOPE_EMPTY", Severity: "error", File: pattern, Message: "declared coverage scope matched no recognized source files"})
			}
		}
	}
	var missing []string
	for group, count := range active {
		if count == 0 {
			missing = append(missing, group)
		}
	}
	sort.Strings(missing)
	for _, group := range missing {
		r.Violations++
		r.Findings = append(r.Findings, Finding{Code: "ARCH_TS_EFFECTS_EMPTY", Severity: "error", From: group, Message: "effect rule has no analyzed JavaScript or TypeScript source"})
	}
	r.Inventory.finish()
	if tree.projected == nil && ctx.Value(proposalCoverageScanKey{}) == nil {
		r.Cycles = detectGoCycles(ctx, root)
	}
	for _, c := range r.Cycles {
		r.Violations++
		r.Findings = append(r.Findings, Finding{Code: "ARCH_IMPORT_CYCLE", Severity: "error", Message: c})
	}
	return r, nil
}

func matchInventoryAny(inventory SourceInventory, pattern string) bool {
	for _, files := range [][]string{inventory.CheckedPaths, inventory.UnclassifiedPaths, inventory.UnsupportedPaths, inventory.RejectedPaths} {
		for _, file := range files {
			if config.MatchArchitecturePattern(file, pattern) {
				return true
			}
		}
	}
	return false
}

type sourceDependency struct {
	Platform      bool
	External      bool // declared by a library, not by this project
	Generated     bool // absent output of a declared code generator
	Implicit      bool // same namespace, no import statement
	Import        string
	TargetRel     string
	ContextTarget string
	Line          int
	Other         bool // existing style, image or data file
	Missing       bool // written as a local path, but nothing is there
	Undeclared    bool // no manifest of the project declares this library
}

var (
	jsImportFrom = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+(?:type\s+)?(?:[^\n;]*?\s+from\s+)?["']([^"']+)["']`)
	jsRequire    = regexp.MustCompile(`(?m)^\s*(?:const|let|var)?[^\n;]*?require\(\s*["']([^"']+)["']\s*\)`)
)

func isComponent(ext string) bool { return ext == ".vue" || ext == ".svelte" }
func componentsEnabled() bool     { return os.Getenv("DEVDOCTOR_COMPONENTS") == "1" }
func supportedSourceExtension(ext string) bool {
	if isComponent(ext) {
		return componentsEnabled()
	}
	if ext == ".php" || ext == ".cs" {
		return nsEnabled()
	}
	if ext == ".dart" {
		return dartEnabled()
	}
	if ext == ".java" {
		return javaEnabled()
	}
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".py":
		return true
	default:
		return false
	}
}

func sourceDependencies(tree scanTree, path, rel, module, ext string, aliases map[string]string, strictAST bool, imports []jsImport) ([]sourceDependency, error) {
	if ext == ".go" {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		var out []sourceDependency
		for _, imp := range file.Imports {
			v, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			dep := sourceDependency{Import: v, Line: fset.Position(imp.Pos()).Line}
			if module != "" && strings.HasPrefix(v, module+"/") {
				dep.TargetRel = strings.TrimPrefix(v, module+"/") + "/placeholder.go"
			}
			out = append(out, dep)
		}
		return out, nil
	}
	seen := map[string]bool{}
	var out []sourceDependency
	add := func(spec string, line int) {
		target := scriptBase(rel, spec, aliases)
		contextTarget := ""
		if target != "" {
			if strings.HasPrefix(target, "../") || target == ".." || filepath.IsAbs(target) {
				target = ""
			} else {
				contextTarget = jsContextTargetInTree(tree, target)
				if strictAST {
					target = contextTarget
				} else {
					target += "/placeholder.ts"
				}
			}
		}
		key := spec + "\x00" + target
		if !strictAST && seen[key] {
			return
		}
		seen[key] = true
		out = append(out, sourceDependency{Import: spec, TargetRel: target, ContextTarget: contextTarget, Line: line})
	}
	if strictAST {
		for _, imp := range imports {
			add(imp.Spec, imp.Line)
		}
		return out, nil
	}
	b, err := tree.readFile(rel)
	if err != nil {
		return nil, err
	}
	text := string(b)
	for _, re := range []*regexp.Regexp{jsImportFrom, jsRequire} {
		for _, match := range re.FindAllStringSubmatchIndex(text, -1) {
			if len(match) > 3 {
				add(text[match[2]:match[3]], 1+strings.Count(text[:match[2]], "\n"))
			}
		}
	}
	return out, nil
}

func scriptBase(rel, spec string, aliases map[string]string) string {
	target := ""
	if strings.HasPrefix(spec, ".") {
		target = filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(filepath.FromSlash(rel)), filepath.FromSlash(spec))))
	} else {
		longest := ""
		for alias := range aliases {
			if strings.Count(alias, "/") == 2 && alias == spec+"/" {
				return aliases[alias]
			}
			if strings.HasPrefix(spec, alias) && len(alias) > len(longest) {
				longest = alias
			}
		}
		if longest != "" {
			target = filepath.ToSlash(filepath.Clean(filepath.Join(aliases[longest], strings.TrimPrefix(spec, longest))))
		}
	}
	return target
}

func jsContextTarget(root, candidate string) string {
	return jsContextTargetInTree(scanTree{root: root}, candidate)
}
func scriptCandidates(candidate string) []string {
	paths := []string{candidate}

	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"} {
		paths = append(paths, candidate+ext)
	}
	if strings.HasSuffix(candidate, ".js") {
		paths = append(paths, strings.TrimSuffix(candidate, ".js")+".ts", strings.TrimSuffix(candidate, ".js")+".tsx")
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"} {
		paths = append(paths, candidate+"/index"+ext)
	}
	if componentsEnabled() && candidate != "" && filepath.Ext(candidate) == "" {
		paths = append(paths, candidate+".vue", candidate+".svelte", candidate+"/index.vue", candidate+"/index.svelte")
	}
	return paths
}

func jsContextTargetInTree(tree scanTree, candidate string) string {
	for _, rel := range scriptCandidates(candidate) {
		if st, err := tree.stat(rel, false); err == nil && st.Mode().IsRegular() {
			return rel
		}
	}
	return candidate + "/placeholder.ts"
}

func readModule(root string) string {
	f, e := os.Open(filepath.Join(root, "go.mod"))
	if e != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

type groupedMatcher struct {
	id       string
	patterns []func(string) bool
}

// Reuse group classification for repeated dependency targets within a single
// scan. Matchers and memo are always recreated per Check (never retained
// across policy, project, working tree or baseline changes).
type groupClassifier struct {
	groups []groupedMatcher
	memo   map[string][]string
}

func newGroupClassifier(groups map[string]config.ArchitectureGroup, recursive bool) *groupClassifier {
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	c := &groupClassifier{memo: map[string][]string{}}
	for _, id := range ids {
		g := groupedMatcher{id: id}
		for _, pattern := range groups[id].Paths {
			if recursive {
				g.patterns = append(g.patterns, config.CompileArchitecturePattern(pattern))
			} else {
				g.patterns = append(g.patterns, config.CompileLegacyArchitecturePattern(pattern))
			}
		}
		c.groups = append(c.groups, g)
	}
	return c
}
func (c *groupClassifier) groupsFor(path string) []string {
	path = filepath.ToSlash(path)
	if matches, ok := c.memo[path]; ok {
		return matches
	}
	var matches []string
	for _, group := range c.groups {
		for _, match := range group.patterns {
			if match(path) {
				matches = append(matches, group.id)
				break
			}
		}
	}
	c.memo[path] = matches
	return matches
}
func (c *groupClassifier) groupFor(path string) string {
	matches := c.groupsFor(path)
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}
func denied(from, to string, rules map[string]config.ArchitectureRule) bool {
	r, ok := rules[from]
	if !ok {
		return false
	}
	for _, x := range r.Deny {
		if x == to {
			return true
		}
	}
	if len(r.Allow) > 0 {
		for _, x := range r.Allow {
			if x == to {
				return false
			}
		}
		return true
	}
	return false
}
func activeWaiver(from, to string, ws map[string]config.ArchitectureWaiver, now time.Time) (string, bool) {
	for id, w := range ws {
		if w.From != from || w.To != to {
			continue
		}
		if w.Expires == "" {
			return id, true
		}
		d, e := time.Parse("2006-01-02", w.Expires)
		if e == nil && now.Before(d.Add(24*time.Hour)) {
			return id, true
		}
	}
	return "", false
}
func detectGoCycles(ctx context.Context, root string) []string {
	if _, e := os.Stat(filepath.Join(root, "go.mod")); e != nil {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	countTiming(ctx, "go_list_attempts")
	cmd := goCycleCommand(cctx, root)
	b, e := cmd.CombinedOutput()
	if e == nil {
		return nil
	}
	text := string(b)
	if strings.Contains(strings.ToLower(text), "import cycle") {
		message := strings.TrimSpace(text)
		if len(message) > 4096 {
			message = message[:4096] + "...[truncated]"
		}
		return []string{message}
	}
	return nil
}

// A local Python package or extensionless script can have additional
// runtime resolvers. These uncertain cases are advisory only.
func missingRelative(tree scanTree, rel, engine string, d sourceDependency, p config.ArchitecturePolicy) bool {
	if engine == pythonAdapter.id {
		if d.TargetRel != "" {
			return false
		}
		if strings.HasPrefix(d.Import, ".") {
			return true
		}
		// Only report a missing submodule under a confirmed regular package.
		name, _, qualified := strings.Cut(d.Import, ".")
		if !qualified || name == "" {
			return false
		}
		roots := p.PythonRoots
		if len(roots) == 0 {
			roots = []string{".", "src"}
		}
		for _, root := range roots {
			if info, err := tree.stat(filepath.ToSlash(filepath.Join(root, name, "__init__.py")), false); err == nil && info.Mode().IsRegular() {
				return true
			}
		}
		return false
	}
	if engine != scriptAdapter.id || p.StrictLocalImports || !p.TypeScriptAST ||
		!(strings.HasPrefix(d.Import, "./") || strings.HasPrefix(d.Import, "../")) {
		return false
	}
	switch filepath.Ext(d.Import) {
	case "", ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
	default:
		return false
	}
	if strings.ContainsAny(d.Import, "?#") {
		return false
	}
	base := scriptBase(rel, d.Import, nil)
	if base == ".." || strings.HasPrefix(base, "../") || filepath.IsAbs(base) {
		return false
	}
	for _, candidate := range scriptCandidates(base) {
		if info, err := tree.stat(candidate, false); err == nil && info.Mode().IsRegular() {
			return false
		}
	}
	return true
}
