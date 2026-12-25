package architecture

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

type pythonResult struct {
	Imports   []pythonImport `json:"imports"`
	SQL       []pythonSQL    `json:"sql"`
	Writes    []pythonSQL    `json:"writes"`
	ORMWrites []pythonSQL    `json:"orm_writes"`
	Error     string         `json:"error"`
}

// Read only explicitly classified source. -I -S excludes project modules,
// PYTHONPATH and site customizations. No project code is imported or executed.
func scanPython(ctx context.Context, root string, paths []string, readOnly map[string][]string) (map[string]pythonResult, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	interpreter, err := exec.LookPath("python3")
	if err != nil {
		interpreter, err = exec.LookPath("python")
	}
	if err != nil {
		return nil, fmt.Errorf("Python analysis requires a trusted Python 3 interpreter on PATH")
	}
	sources := map[string][]byte{}
	var total int64
	const maxSourceBytes = 64 << 20
	for _, rel := range paths {
		path := filepath.Join(root, filepath.FromSlash(rel))
		info, e := os.Lstat(path)
		if e != nil {
			return nil, e
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("non-regular Python source: %s", rel)
		}
		total += info.Size()
		if total > maxSourceBytes {
			return nil, fmt.Errorf("Python source batch exceeds 64 MiB; narrow the configured scope")
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		sources[rel] = b
	}
	marked := make([]string, 0)
	for _, rel := range paths {
		if len(readOnly[rel]) > 0 {
			marked = append(marked, rel)
		}
	}
	payload, err := json.Marshal(struct {
		Sources  map[string][]byte `json:"sources"`
		ReadOnly []string          `json:"read_only"`
	}{sources, marked})
	if err != nil {
		return nil, err
	}
	deadline, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(deadline, interpreter, "-I", "-S", "-c", pythonAST)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Python AST analysis failed: %w", err)
	}
	var result map[string]pythonResult
	if err = json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("invalid Python analysis response: %w", err)
	}
	for _, rel := range paths {
		item, ok := result[rel]
		if !ok {
			return nil, fmt.Errorf("Python analysis omitted %s", rel)
		}
		if item.Error != "" {
			return nil, fmt.Errorf("Python syntax analysis failed for %s: %s", rel, item.Error)
		}
	}
	return result, nil
}

func pythonDependencies(root, rel string, roots []string, result pythonResult) []sourceDependency {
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
				if target := pythonTarget(root, filepath.Join(base, imp.Name)); target != "" {
					out = append(out, sourceDependency{Import: strings.Repeat(".", imp.Level) + name + "." + imp.Name, TargetRel: target, Line: imp.Line})
					continue
				}
			}
			if target := pythonTarget(root, base); target != "" {
				out = append(out, sourceDependency{Import: strings.Repeat(".", imp.Level) + name, TargetRel: target, Line: imp.Line})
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
				target := pythonTarget(root, filepath.Join(filepath.FromSlash(prefix), filepath.FromSlash(strings.ReplaceAll(candidate, ".", "/"))))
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
			out = append(out, sourceDependency{Import: spec, Line: imp.Line})
		}
	}
	return out
}

func pythonTarget(root, relative string) string {
	relative = filepath.Clean(relative)
	if filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(filepath.ToSlash(relative), "../") {
		return ""
	}
	for _, candidate := range []string{relative + ".py", filepath.Join(relative, "__init__.py")} {
		if st, e := os.Stat(filepath.Join(root, candidate)); e == nil && st.Mode().IsRegular() {
			return filepath.ToSlash(candidate)
		}
	}
	if st, e := os.Stat(filepath.Join(root, relative)); e == nil && st.IsDir() {
		return filepath.ToSlash(filepath.Join(relative, "__init__.py"))
	}
	return ""
}
