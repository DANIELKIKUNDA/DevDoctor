package architecture

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed python_ast.py
var pythonAST string

type pythonImport struct {
	Module string `json:"module"`
	Level  int    `json:"level"`
	Name   string `json:"name"`
	Line   int    `json:"line"`
}
type pythonSQL struct {
	Line        int    `json:"line"`
	Fingerprint string `json:"fingerprint"`
}

// An attribute path such as pkg.other.value after import pkg.contract. Only a
// path that resolves to a project module is a dependency.
type pythonAttribute struct {
	Candidates []string `json:"candidates"`
	Line       int      `json:"line"`
}

type pythonResult struct {
	AttributeImports    []pythonAttribute    `json:"attribute_imports"`
	Imports             []pythonImport       `json:"imports"`
	DynamicImports      []pythonImport       `json:"dynamic_imports"`
	UnverifiableImports []unverifiableImport `json:"unverifiable_imports"`
	SQL                 []pythonSQL          `json:"sql"`
	Writes              []pythonSQL          `json:"writes"`
	ORMWrites           []pythonSQL          `json:"orm_writes"`
	Error               string               `json:"error"`
	ErrorKind           string               `json:"error_kind,omitempty"`
}

// Read only explicitly classified source. -I -S excludes project modules,
// PYTHONPATH and site customizations. No project code is imported or executed.
func scanPython(ctx context.Context, tree scanTree, paths []string, readOnly map[string][]string, dynamicImports ...bool) (map[string]pythonResult, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	sources := map[string][]byte{}
	result := map[string]pythonResult{}
	keys := map[string]astReuseKey{}
	cache := scanReuseFrom(ctx)
	dynamic := len(dynamicImports) > 0 && dynamicImports[0]
	finishProvider := stopTiming(ctx, "python_provider")
	var interpreter string
	var err error
	if cache != nil && cache.pythonProvider.path != "" {
		interpreter = cache.pythonProvider.path
		err = cache.pythonProvider.verify(interpreter)
	} else {
		interpreter, err = pythonInterpreter(ctx)
		if err == nil && cache != nil {
			stamp, e := stampProvider(interpreter)
			if e != nil {
				// Some working launchers/aliases do not expose an ordinary
				// file identity. Preserve the old scan, but never memoize it.
				cache = nil
			} else {
				cache.pythonProvider = stamp
			}
		}
	}
	finishProvider()
	if err != nil {
		return nil, err
	}
	finishRead := stopTiming(ctx, "python_read_and_hash")
	var total int64
	const maxSourceBytes = 64 << 20
	for _, rel := range paths {
		info, e := tree.stat(rel, true)
		if e != nil {
			return nil, diagnostic("ARCH_PYTHON_SOURCE_READ", "Python source could not be inspected.", rel, e)
		}
		if !info.Mode().IsRegular() {
			return nil, diagnostic("ARCH_PYTHON_SOURCE_NONREGULAR", "Python source is not a regular file.", rel, fmt.Errorf("non-regular Python source: %s", rel))
		}
		total += info.Size()
		if total > maxSourceBytes {
			return nil, diagnostic("ARCH_PYTHON_SOURCE_LIMIT", "The classified Python source batch exceeds 64 MiB while adding this file.", rel, fmt.Errorf("Python source batch exceeds 64 MiB; narrow the configured scope"))
		}
		b, e := tree.readFile(rel)
		if e != nil {
			return nil, diagnostic("ARCH_PYTHON_SOURCE_READ", "Python source could not be read.", rel, e)
		}
		if int64(len(b)) != info.Size() {
			return nil, diagnostic("ARCH_PYTHON_SOURCE_CHANGED", "Python source changed while reading.", rel, fmt.Errorf("Python source changed while reading: %s", rel))
		}
		if cache != nil {
			key := reuseKey(rel, b, len(readOnly[rel]) > 0, dynamic)
			keys[rel] = key
			if old, ok := cache.python[key]; ok {
				result[rel] = old
				countTiming(ctx, "python_sources_reused")
				continue
			}
		}
		// A verified empty Git blob may be represented by a nil slice.
		// JSON null is not base64; transmit the actual empty byte string.
		if b == nil {
			b = []byte{}
		}
		sources[rel] = b
		countTiming(ctx, "python_sources_parsed")
	}
	finishRead()
	if len(sources) == 0 {
		return result, nil
	}
	finishParse := stopTiming(ctx, "python_parse")
	defer finishParse()
	marked := make([]string, 0)
	for _, rel := range paths {
		if _, pending := sources[rel]; pending && len(readOnly[rel]) > 0 {
			marked = append(marked, rel)
		}
	}
	deadline, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	batches := pythonBatches(sources)
	outcomes := make([]map[string]pythonResult, len(batches))
	failures := make([]error, len(batches))
	var wait sync.WaitGroup
	for i, batch := range batches {
		countTiming(ctx, "python_ast_attempts")
		wait.Add(1)
		go func() {
			defer wait.Done()
			outcomes[i], failures[i] = parsePython(deadline, interpreter, batch, marked, dynamic)
		}()
	}
	wait.Wait()
	parsed := map[string]pythonResult{}
	for i := range batches {
		if failures[i] != nil {
			return nil, failures[i]
		}
		for rel, item := range outcomes[i] {
			parsed[rel] = item
		}
	}
	for _, rel := range paths {
		if _, pending := sources[rel]; !pending {
			continue
		}
		item, ok := parsed[rel]
		if !ok {
			return nil, diagnostic("ARCH_PYTHON_SOURCE_OMITTED", "The Python AST provider omitted a classified source file.", rel, fmt.Errorf("Python analysis omitted %s", rel))
		}
		if item.Error != "" && keepsUnreadable(ctx) {
			result[rel] = item
			continue
		}
		if item.Error != "" {
			if item.ErrorKind == "analysis" {
				return nil, diagnostic("ARCH_PYTHON_SOURCE_ANALYSIS", "Python source could not be decoded or parsed; inspect this file and the analyzer.", rel, fmt.Errorf("Python source analysis failed for %s", rel))
			}
			return nil, diagnostic("ARCH_PYTHON_SYNTAX", "Python syntax analysis failed; inspect this file with the installed Python version.", rel, fmt.Errorf("Python syntax analysis failed for %s: %s", rel, item.Error))
		}
		result[rel] = item
		if cache != nil {
			cache.rememberPython(keys[rel], item)
		}
	}
	return result, nil
}

// Large projects are divided between a few interpreters. Each source is analyzed
// alone, so the division cannot change a result; at most two processes keep the
// memory use reasonable on a small computer.
func pythonBatches(sources map[string][]byte) []map[string][]byte {
	const perProcess = 150
	n := min(2, runtime.GOMAXPROCS(0), max(1, runtime.NumCPU()/2), 1+len(sources)/perProcess)
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if a, b := len(sources[names[i]]), len(sources[names[j]]); a != b {
			return a > b
		}
		return names[i] < names[j]
	})
	batches := make([]map[string][]byte, n)
	for i := range batches {
		batches[i] = map[string][]byte{}
	}
	for i, name := range names {
		batches[i%n][name] = sources[name]
	}
	return batches
}

func parsePython(ctx context.Context, interpreter string, sources map[string][]byte, marked []string, dynamic bool) (map[string]pythonResult, error) {
	readOnly := make([]string, 0)
	for _, rel := range marked {
		if _, ok := sources[rel]; ok {
			readOnly = append(readOnly, rel)
		}
	}
	payload, err := json.Marshal(struct {
		Sources        map[string][]byte `json:"sources"`
		ReadOnly       []string          `json:"read_only"`
		DynamicImports bool              `json:"dynamic_imports"`
	}{sources, readOnly, dynamic})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, interpreter, "-I", "-S", "-c", pythonAST)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Dir = filepath.Dir(interpreter)
	output, err := cmd.Output()
	if err != nil {
		return nil, diagnostic("ARCH_PYTHON_EXEC_FAILED", "The Python AST provider failed or timed out; verify a trusted Python 3 installation.", "", fmt.Errorf("Python AST analysis failed: %w", err))
	}
	var parsed map[string]pythonResult
	if err = json.Unmarshal(output, &parsed); err != nil {
		return nil, diagnostic("ARCH_PYTHON_RESPONSE_INVALID", "The Python AST provider returned an invalid response.", "", fmt.Errorf("invalid Python analysis response: %w", err))
	}
	return parsed, nil
}

// A Windows python3 alias may exist even when the usable installation is
// python.exe. Probe the interpreter with fixed isolated code, never candidate
// source. Select a working provider before analysis; do not fall back through
// a different interpreter after an actual source-analysis failure.
func pythonInterpreter(ctx context.Context) (string, error) {
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python", "python3"}
	}
	for _, name := range names {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		sub, cancel := context.WithTimeout(ctx, 5*time.Second)
		countTiming(ctx, "python_probe_attempts")
		cmd := exec.CommandContext(sub, p, "-I", "-S", "-c", "import sys, ast; print('devdoctor-python3' if sys.version_info.major == 3 else 'unsupported')")
		out, err := cmd.Output()
		cancel()
		if err == nil && strings.TrimSpace(string(out)) == "devdoctor-python3" {
			return p, nil
		}
	}
	return "", diagnostic("ARCH_PYTHON_PROVIDER_UNAVAILABLE", "No usable Python 3 interpreter was found on PATH; verify python --version and python3 --version.", "", fmt.Errorf("Python analysis requires a trusted working Python 3 interpreter on PATH"))
}

func pythonDependencies(tree scanTree, rel string, roots []string, result pythonResult, checkRelative ...bool) []sourceDependency {
	return pythonDependenciesIn(nil, tree, rel, roots, result, checkRelative...)
}

func pythonDependenciesIn(layout *projectLayout, tree scanTree, rel string, roots []string, result pythonResult, checkRelative ...bool) []sourceDependency {
	if len(roots) == 0 {
		roots = []string{".", "src"}
	}
	var out []sourceDependency
	for _, imp := range result.Imports {
		name := imp.Module
		if imp.Level > 0 {
			// Relative imports are resolved relative to the current module's package.
			dir := filepath.Dir(filepath.FromSlash(rel))
			for i := 1; i < imp.Level; i++ {
				dir = filepath.Dir(dir)
			}
			base := filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(imp.Module, ".", "/")))
			if strings.HasPrefix(filepath.ToSlash(base), "../") || base == ".." {
				continue
			}
			if imp.Name != "" && imp.Name != "*" {
				if target := pythonTarget(tree, filepath.Join(base, imp.Name)); target != "" {
					out = append(out, sourceDependency{Import: strings.Repeat(".", imp.Level) + name + "." + imp.Name, TargetRel: target, Line: imp.Line})
					continue
				}
			}
			if target := pythonTarget(tree, base); target != "" {
				out = append(out, sourceDependency{Import: strings.Repeat(".", imp.Level) + name, TargetRel: target, Line: imp.Line})
			} else if len(checkRelative) > 0 && checkRelative[0] && name != "" {
				// A named relative module must exist. "from . import x" may
				// instead refer to an attribute provided by the package.
				out = append(out, sourceDependency{Import: strings.Repeat(".", imp.Level) + name, Line: imp.Line})
			}
			continue
		}
		// from pkg import x: also resolve x as a submodule if it exists.
		spec := name
		if imp.Name != "" && imp.Name != "*" {
			spec += "." + imp.Name
		}
		found := false
		for _, prefix := range roots {
			for _, candidate := range []string{spec, name} {
				if candidate == "" {
					continue
				}
				target := pythonTarget(tree, filepath.Join(filepath.FromSlash(prefix), filepath.FromSlash(strings.ReplaceAll(candidate, ".", "/"))))
				if target != "" {
					out = append(out, sourceDependency{Import: spec, TargetRel: target, Line: imp.Line})
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			dep := sourceDependency{Import: spec, Line: imp.Line}
			if layout != nil {
				dep.TargetRel, dep.Missing = layout.python(rel, name, imp.Name)
			}
			out = append(out, dep)
		}
	}
	for _, attribute := range result.AttributeImports {
		if target, name := pythonAttributeTarget(tree, roots, attribute.Candidates); target != "" {
			out = append(out, sourceDependency{Import: name, TargetRel: target, Line: attribute.Line})
		}
	}
	return out
}

func pythonAttributeTarget(tree scanTree, roots, candidates []string) (string, string) {
	for _, name := range candidates {
		for _, prefix := range roots {
			path := filepath.Join(filepath.FromSlash(prefix), filepath.FromSlash(strings.ReplaceAll(name, ".", "/")))
			if target := pythonTarget(tree, path); target != "" {
				return target, name
			}
		}
	}
	return "", ""
}

func pythonTarget(tree scanTree, relative string) string {
	relative = filepath.Clean(relative)
	if filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(filepath.ToSlash(relative), "../") {
		return ""
	}
	if tree.targets != nil {
		if known, ok := tree.targets[relative]; ok {
			return known
		}
		found := pythonTargetOnDisk(tree, relative)
		tree.targets[relative] = found
		return found
	}
	return pythonTargetOnDisk(tree, relative)
}

func pythonTargetOnDisk(tree scanTree, relative string) string {
	for _, candidate := range []string{relative + ".py", filepath.Join(relative, "__init__.py")} {
		if st, e := tree.stat(candidate, false); e == nil && st.Mode().IsRegular() {
			return filepath.ToSlash(candidate)
		}
	}
	if st, e := tree.stat(relative, false); e == nil && st.IsDir() {
		return filepath.ToSlash(filepath.Join(relative, "__init__.py"))
	}
	return ""
}
