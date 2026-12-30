package architecture

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed dart_ast.py
var dartScript string

var dartAdapter = analyzerAdapter{"dart-directives", 1, loadDartFacts}

func dartEnabled() bool { return os.Getenv("DEVDOCTOR_DART_PYTHON") != "" }

type dartImport struct {
	URI   string
	Line  int
	Owner bool
	Part  bool
}
type dartOutput struct {
	Items []dartImport
	Error string
}
type dartPackage struct {
	root, name string
	deps       map[string]string
}

// Only a plain top-level pubspec name is accepted. No workspace or dependency
// scripts are read. Missing or complex metadata cannot authorize a package URI.
var dartName = regexp.MustCompile(`(?m)^name:[ \t]*([a-z][a-z0-9_]*)[ \t]*(?:#[^\r\n]*)?\r?$`)

var dartNameKey = regexp.MustCompile(`(?m)^name[ \t]*:`)

func findDartPackage(tree scanTree, dir string, cache map[string]dartPackage) dartPackage {
	if pkg, ok := cache[dir]; ok {
		return pkg
	}
	p := path.Join(dir, "pubspec.yaml")
	st, err := tree.stat(p, true)
	var pkg dartPackage
	if os.IsNotExist(err) && dir != "." {
		pkg = findDartPackage(tree, path.Dir(dir), cache)
	} else if err == nil && st.Mode().IsRegular() && st.Size() <= 256<<10 {
		if data, e := tree.readFile(p); e == nil && len(data) <= 256<<10 {
			if m := dartName.FindAllSubmatch(data, 2); len(m) == 1 && len(dartNameKey.FindAll(data, 2)) == 1 {
				pkg = dartPackage{dir, string(m[0][1]), dartDependencies(data)}
				lockedDartPackages(tree, dir, pkg.deps)
			}
		}
	}
	cache[dir] = pkg
	return pkg
}

func dartTarget(rel, uri string, pkg dartPackage, selected map[string]bool) (string, bool) {
	if strings.HasPrefix(uri, "dart:") {
		switch uri[5:] {
		case "async", "collection", "convert", "core", "developer", "ffi", "html", "io", "isolate", "js", "js_interop", "js_interop_unsafe", "js_util", "math", "mirrors", "typed_data", "ui":
			return "", true
		}
		return "", false
	}
	if strings.ContainsAny(uri, "?#%\\") || path.IsAbs(uri) {
		return "", false
	}
	var target string
	if strings.HasPrefix(uri, "package:") {
		name, tail, ok := strings.Cut(uri[8:], "/")
		if !ok || pkg.name == "" || name != pkg.name || !filepath.IsLocal(tail) || path.Clean(tail) != tail {
			return "", false
		}
		target = path.Join(pkg.root, "lib", tail)
	} else {
		if strings.Contains(uri, ":") {
			return "", false
		}
		target = path.Join(path.Dir(rel), uri)
	}
	if selected[target] {
		return target, false
	}
	return "", false
}

func directiveParser(ctx context.Context, req analyzerRequest, lang, script, prefix string) (*json.Decoder, error) {
	if len(req.paths) > 2000 {
		return nil, fmt.Errorf("directive: more than 2000 files")
	}
	exe := os.Getenv(prefix + "_PYTHON")
	if !filepath.IsAbs(exe) {
		return nil, fmt.Errorf("absolute directive provider required")
	}
	root, err := filepath.Abs(req.tree.root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	args := []string{"-I", "-B", "-c", script}
	if deps := os.Getenv(prefix + "_DEPS"); deps != "" {
		args = append(args, deps)
	}
	for _, tool := range []string{exe, os.Getenv(prefix + "_DEPS")} {
		if tool == "" {
			continue
		}
		abs, e := filepath.EvalSymlinks(tool)
		if e != nil || !filepath.IsAbs(abs) {
			return nil, fmt.Errorf("invalid directive provider")
		}
		if rel, e := filepath.Rel(root, abs); e == nil && filepath.IsLocal(rel) {
			return nil, fmt.Errorf("directive provider inside project")
		}
	}

	var in bytes.Buffer
	enc := json.NewEncoder(&in)
	enc.SetEscapeHTML(false)
	remaining := int64(16 << 20)
	for _, p := range req.paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fi, e := req.tree.stat(p, true)
		if e != nil || !fi.Mode().IsRegular() || fi.Size() > remaining || fi.Size() > 2<<20 {
			return nil, fmt.Errorf("directive input rejected: %s", p)
		}
		data, e := req.tree.readFile(p)
		remaining -= int64(len(data))
		if e != nil || remaining < 0 || len(data) > 2<<20 || !utf8.Valid(data) || len(bytes.TrimSpace(data)) == 0 {
			return nil, fmt.Errorf("invalid directive input: %s", p)
		}
		var payload any = string(data)
		if lang != "dart" {
			kind := lang
			if strings.HasSuffix(p, ".blade.php") {
				kind = "blade"
			}
			payload = []string{kind, string(data)}
		}
		if err := enc.Encode(payload); err != nil {
			return nil, err
		}
	}
	tmp, err := os.MkdirTemp("", "dd-dart-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = tmp
	cmd.Stdin = &in
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("directive parser unavailable: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec, nil
}

func loadDartFacts(ctx context.Context, req analyzerRequest) (readFacts, error) {
	if len(req.paths) == 0 {
		return nil, nil
	}
	dec, err := directiveParser(ctx, req, "dart", dartScript, "DEVDOCTOR_DART")
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, p := range req.paths {
		selected[p] = true
	}
	for _, p := range req.outside {
		selected[p] = true
	}
	facts := map[string]fileFacts{}
	cache := map[string]dartPackage{}
	localPackages := map[string][]string{}
	known := map[string]bool{}
	for _, p := range append(slices.Clone(req.paths), req.outside...) {
		if pkg := findDartPackage(req.tree, path.Dir(p), cache); pkg.name != "" && !known[pkg.root] {
			known[pkg.root] = true
			localPackages[pkg.name] = append(localPackages[pkg.name], pkg.root)
		}
	}
	for _, p := range req.paths {
		var out dartOutput
		if err := dec.Decode(&out); err != nil {
			return nil, err
		}
		f := fileFacts{directiveIssue: out.Error}
		for _, item := range out.Items {
			if item.Line < 1 || item.URI == "" {
				return nil, fmt.Errorf("invalid Dart directive")
			}
			pkg := dartPackage{}
			if strings.HasPrefix(item.URI, "package:") {
				pkg = findDartPackage(req.tree, path.Dir(p), cache)
			}
			target, platform := dartTarget(p, item.URI, pkg, selected)
			external := false
			if !platform && target == "" {
				target, platform = linkedDartPackage(req.tree, pkg, item.URI, selected, cache)
			}
			if !platform && target == "" {
				target, external = externalDart(p, item.URI, pkg, selected, localPackages)
			}
			generated := false
			if !platform && !external && target == "" {
				generated = generatedDart(p, item, findDartPackage(req.tree, path.Dir(p), cache))
			}
			if !platform && !external && !generated && target == "" {
				f.directiveIssue = "unresolved directive"
			}
			// The library already points to its part. Avoid a synthetic reverse cycle.
			if item.Owner && target != "" {
				continue
			}
			f.imports = append(f.imports, sourceDependency{Import: item.URI, TargetRel: target, Line: item.Line, Platform: platform, External: external, Generated: generated})
		}
		facts[p] = f
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("unexpected Dart result")
	}
	return func(p string) (fileFacts, error) {
		f, ok := facts[p]
		if !ok {
			return f, fmt.Errorf("missing Dart source")
		}
		return f, nil
	}, nil
}
