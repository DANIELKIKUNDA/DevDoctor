package architecture

import (
	"encoding/json"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// projectLayout finds a local file the way the project's own tools do: path
// aliases of tsconfig, jsconfig and package.json, and Python packages imported
// from the folder that contains them. It reads names and manifests only, never
// runs anything, and an explicit alias of the approved policy always wins.
type projectLayout struct {
	tree     scanTree
	paths    map[string][]scriptPaths
	packages map[string]*scriptPackage
}

// scriptPaths is one compiler configuration, with paths relative to the root.
type scriptPaths struct {
	base    string // baseUrl, "" when absent
	targets map[string][]string
}

type scriptPackage struct {
	names   map[string]bool // declared libraries, and the package itself
	imports map[string][]string
}

type importKind int

const (
	importUnknown importKind = iota
	importLocal
	importLibrary    // declared, or part of the platform
	importOther      // an existing image, style, type or data file
	importMissing    // written as a local path, but nothing is there
	importUndeclared // looks like a library that no manifest declares
)

func newProjectLayout(tree scanTree) *projectLayout {
	return &projectLayout{tree: tree, paths: map[string][]scriptPaths{}, packages: map[string]*scriptPackage{}}
}

var nodeModules = func() map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Fields("assert async_hooks buffer child_process cluster console constants crypto dgram diagnostics_channel dns domain events fs http http2 https inspector module net os path perf_hooks process punycode querystring readline repl stream string_decoder sys timers tls trace_events tty url util v8 vm wasi worker_threads zlib") {
		out[name] = true
	}
	return out
}()

// Frameworks provide these names without any declaration.
var frameworkNames = map[string][]string{
	"@sveltejs/kit": {"$app/", "$env/", "$service-worker"},
	"nuxt":          {"#"},
}

// Shapes that no published library can have.
func aliasShape(spec string) bool {
	for _, prefix := range []string{"@/", "~/", "~~/", "@@/", "#", "$lib"} {
		if strings.HasPrefix(spec, prefix) {
			return true
		}
	}
	return false
}

func libraryName(spec string) string {
	parts := strings.SplitN(spec, "/", 3)
	if strings.HasPrefix(spec, "@") && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// ancestors lists the folders around a file, the nearest first.
func ancestors(rel string) []string {
	var out []string
	for dir := path.Dir(rel); ; dir = path.Dir(dir) {
		out = append(out, dir)
		if dir == "." || dir == "/" {
			return out
		}
	}
}

func inside(rel string) bool {
	return rel != ".." && !strings.HasPrefix(rel, "../") && !path.IsAbs(rel) && !strings.Contains(rel, ":")
}

func (l *projectLayout) script(rel, spec string) (string, importKind) {
	if spec == "" || strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") {
		return "", importUnknown
	}
	if strings.Contains(spec, ":") {
		return "", importLibrary // node:fs, virtual:…, https://…
	}
	spec, _, _ = strings.Cut(spec, "?")
	dirs := ancestors(rel)
	written := aliasShape(spec)
	try := func(base string) (string, importKind) {
		base = path.Clean(base)
		if !inside(base) {
			return "", importUnknown
		}
		for _, candidate := range scriptCandidates(base) {
			if !l.exists(candidate) {
				continue
			}
			if SourceLanguage(candidate) == "" {
				return "", importOther
			}
			return candidate, importLocal
		}
		for _, suffix := range []string{"", ".d.ts", ".mts", ".cts", ".json", ".vue", ".svelte", "/index.d.ts"} {
			if _, err := l.tree.stat(base+suffix, false); err == nil {
				return "", importOther
			}
		}
		return "", importUnknown
	}
	for _, dir := range dirs {
		for _, config := range l.scriptPaths(dir) {
			for _, match := range matchPaths(config.targets, spec) {
				written = written || !match.catchAll
				if target, kind := try(match.path); kind != importUnknown {
					return target, kind
				}
			}
			if config.base != "" {
				if target, kind := try(path.Join(config.base, spec)); kind != importUnknown {
					return target, kind
				}
			}
		}
	}
	if strings.HasPrefix(spec, "#") {
		for _, dir := range dirs {
			if p := l.scriptPackage(dir); p != nil {
				for _, match := range matchPaths(p.imports, spec) {
					if target, kind := try(match.path); kind != importUnknown {
						return target, kind
					}
				}
				break // the nearest package decides, as Node.js does
			}
		}
	}
	// Bundlers often define these prefixes alone, in a file made of code.
	for _, usual := range []struct {
		prefix  string
		folders []string
	}{{"@/", []string{"src", "app", "."}}, {"~/", []string{"src", "app", "."}}, {"~~/", []string{"."}}, {"@@/", []string{"."}}, {"$lib/", []string{"src/lib"}}} {
		rest, ok := strings.CutPrefix(spec, usual.prefix)
		if !ok {
			continue
		}
		for _, dir := range dirs {
			if l.scriptPackage(dir) == nil && dir != "." {
				continue
			}
			for _, folder := range usual.folders {
				if target, kind := try(path.Join(dir, folder, rest)); kind != importUnknown {
					return target, kind
				}
			}
		}
	}
	name, _, _ := strings.Cut(spec, "/")
	if nodeModules[name] {
		return "", importLibrary
	}
	manifest := false
	for _, dir := range dirs {
		p := l.scriptPackage(dir)
		if p == nil {
			continue
		}
		manifest = true
		library := libraryName(spec)
		if p.names[library] || p.names["@types/"+strings.ReplaceAll(strings.TrimPrefix(library, "@"), "/", "__")] {
			return "", importLibrary
		}
		for framework, prefixes := range frameworkNames {
			for _, prefix := range prefixes {
				if p.names[framework] && strings.HasPrefix(spec, prefix) {
					return "", importLibrary
				}
			}
		}
	}
	if written {
		return "", importMissing
	}
	if manifest {
		return "", importUndeclared
	}
	return "", importUnknown
}

type pathMatch struct {
	path     string
	catchAll bool
}

// matchPaths follows the compiler: an exact name first, then the longest prefix.
func matchPaths(targets map[string][]string, spec string) []pathMatch {
	if exact, ok := targets[spec]; ok {
		out := []pathMatch{}
		for _, target := range exact {
			out = append(out, pathMatch{target, false})
		}
		return out
	}
	best, found := "", false
	for pattern := range targets {
		before, after, star := strings.Cut(pattern, "*")
		if !star || len(spec) < len(before)+len(after) || !strings.HasPrefix(spec, before) || !strings.HasSuffix(spec, after) {
			continue
		}
		length, _, _ := strings.Cut(best, "*")
		if !found || len(before) > len(length) {
			best, found = pattern, true
		}
	}
	if !found {
		return nil
	}
	before, after, _ := strings.Cut(best, "*")
	part := spec[len(before) : len(spec)-len(after)]
	out := []pathMatch{}
	for _, target := range targets[best] {
		out = append(out, pathMatch{strings.Replace(target, "*", part, 1), best == "*"})
	}
	return out
}

func (l *projectLayout) scriptPackage(dir string) *scriptPackage {
	if known, ok := l.packages[dir]; ok {
		return known
	}
	l.packages[dir] = nil
	data := l.manifest(path.Join(dir, "package.json"))
	var raw struct {
		Name         string                     `json:"name"`
		Imports      map[string]json.RawMessage `json:"imports"`
		Dependencies map[string]any             `json:"dependencies"`
		Dev          map[string]any             `json:"devDependencies"`
		Peer         map[string]any             `json:"peerDependencies"`
		Optional     map[string]any             `json:"optionalDependencies"`
	}
	if data == nil || json.Unmarshal(data, &raw) != nil {
		return nil
	}
	p := &scriptPackage{names: map[string]bool{raw.Name: raw.Name != ""}, imports: map[string][]string{}}
	for _, group := range []map[string]any{raw.Dependencies, raw.Dev, raw.Peer, raw.Optional} {
		for name := range group {
			p.names[name] = true
		}
	}
	for name, value := range raw.Imports {
		var decoded any
		if json.Unmarshal(value, &decoded) == nil {
			for _, target := range stringValues(decoded) {
				if strings.HasPrefix(target, "./") {
					p.imports[name] = append(p.imports[name], path.Join(dir, target))
				}
			}
		}
	}
	l.packages[dir] = p
	return p
}

// stringValues keeps every target of a conditional import, in a stable order.
func stringValues(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, item := range v {
			out = append(out, stringValues(item)...)
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var out []string
		for _, key := range keys {
			out = append(out, stringValues(v[key])...)
		}
		return out
	}
	return nil
}

const maxManifest = 1 << 20

func (l *projectLayout) manifest(name string) []byte {
	if !inside(name) {
		return nil
	}
	info, err := l.tree.stat(name, true)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxManifest {
		return nil
	}
	data, err := l.tree.readFile(name)
	if err != nil {
		return nil
	}
	return []byte(strings.TrimPrefix(string(data), "\ufeff"))
}

func (l *projectLayout) scriptPaths(dir string) []scriptPaths {
	if known, ok := l.paths[dir]; ok {
		return known
	}
	var out []scriptPaths
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		file := path.Join(dir, name)
		if _, err := l.tree.stat(file, false); err != nil {
			continue
		}
		config, references := l.compiler(file, 0)
		out = append(out, config)
		// A root file may only list the real configurations of the folder.
		for _, reference := range references {
			if other, _ := l.compiler(reference, 0); len(other.targets) > 0 || other.base != "" {
				out = append(out, other)
			}
		}
		break
	}
	l.paths[dir] = out
	return out
}

func (l *projectLayout) compiler(file string, depth int) (scriptPaths, []string) {
	out := scriptPaths{}
	if info, err := l.tree.stat(file, false); err == nil && info.IsDir() {
		file = path.Join(file, "tsconfig.json")
	}
	data := l.manifest(file)
	var raw struct {
		Extends    any `json:"extends"`
		References []struct {
			Path string `json:"path"`
		} `json:"references"`
		Options struct {
			BaseURL *string             `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if data == nil || depth > 8 || json.Unmarshal(plainJSON(data), &raw) != nil {
		return out, nil
	}
	dir := path.Dir(file)
	for _, parent := range stringValues(raw.Extends) {
		if !strings.HasPrefix(parent, ".") {
			continue // a shared package: it holds no path of this project
		}
		name := path.Join(dir, parent)
		if _, err := l.tree.stat(name, false); err != nil {
			name += ".json"
		}
		inherited, _ := l.compiler(name, depth+1)
		if inherited.base != "" {
			out.base = inherited.base
		}
		if inherited.targets != nil {
			out.targets = inherited.targets
		}
	}
	if raw.Options.BaseURL != nil {
		out.base = path.Join(dir, *raw.Options.BaseURL)
	}
	if raw.Options.Paths != nil {
		from := dir
		if out.base != "" {
			from = out.base
		}
		out.targets = map[string][]string{}
		for pattern, targets := range raw.Options.Paths {
			for _, target := range targets {
				out.targets[pattern] = append(out.targets[pattern], path.Join(from, target))
			}
		}
	}
	var references []string
	for _, reference := range raw.References {
		references = append(references, path.Join(dir, reference.Path))
	}
	return out, references
}

// plainJSON removes the comments and final commas that tsconfig files accept.
func plainJSON(data []byte) []byte {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == '"':
			start := i
			for i++; i < len(data) && data[i] != '"'; i++ {
				if data[i] == '\\' {
					i++
				}
			}
			out = append(out, data[start:min(i+1, len(data))]...)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
			out = append(out, '\n')
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			for i += 2; i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/'); i++ {
			}
			i++
		case c == '}' || c == ']':
			last := len(out) - 1
			for last >= 0 && strings.IndexByte(" \t\r\n", out[last]) >= 0 {
				last--
			}
			if last >= 0 && out[last] == ',' {
				out = append(out[:last], out[last+1:]...)
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// link completes the imports that the explicit policy leaves without a target.
func (l *projectLayout) link(rel string, deps []sourceDependency) {
	for i, d := range deps {
		if d.TargetRel != "" && !strings.HasSuffix(d.TargetRel, "/placeholder.ts") {
			continue
		}
		target, kind := l.script(rel, d.Import)
		switch kind {
		case importLocal:
			deps[i].TargetRel, deps[i].ContextTarget = target, target
		case importLibrary:
			deps[i].External = true
		case importOther:
			deps[i].Other = true
		case importMissing:
			deps[i].Missing = true
		case importUndeclared:
			deps[i].Undeclared = true
		case importUnknown:
			// A relative style, image or data file needs no rule.
			if name, _, _ := strings.Cut(d.Import, "?"); strings.HasPrefix(name, ".") {
				base := path.Join(path.Dir(rel), name)
				if info, err := l.tree.stat(base, false); inside(base) && err == nil && info.Mode().IsRegular() {
					deps[i].Other, deps[i].TargetRel, deps[i].ContextTarget = true, "", ""
				}
			}
		}
	}
}

// single tells that a local import leads to exactly one existing file.
func (l *projectLayout) single(rel string, d sourceDependency) bool {
	if d.TargetRel == "" || !l.exists(d.TargetRel) {
		return false
	}
	if !strings.HasPrefix(d.Import, ".") {
		return true
	}
	found := 0
	for _, candidate := range scriptCandidates(scriptBase(rel, d.Import, nil)) {
		if l.exists(candidate) {
			found++
		}
	}
	return found == 1
}

// python resolves a package from the folders around the importing file: with
// "from src.infrastructure.db import save", "src" is a folder, not a library.
// At least two names must match, so that a library called like a neighbouring
// folder is never mistaken for it.
func (l *projectLayout) python(rel, module, name string) (target string, missing bool) {
	full := module
	if name != "" && name != "*" {
		full += "." + name
	}
	first, rest, qualified := strings.Cut(full, ".")
	if first == "" || !qualified {
		return "", false
	}
	at := func(dir, dotted string) string {
		return pythonTarget(l.tree, filepath.Join(filepath.FromSlash(dir), filepath.FromSlash(strings.ReplaceAll(dotted, ".", "/"))))
	}
	for _, dir := range ancestors(rel) {
		if at(dir, first) == "" {
			continue
		}
		for _, candidate := range []string{full, module} {
			if strings.Contains(candidate, ".") {
				if found := at(dir, candidate); found != "" {
					return found, false
				}
			}
		}
		// The file lives in this very package: the name cannot be a library.
		if !strings.HasPrefix(rel, path.Join(dir, first)+"/") {
			continue
		}
		second, _, deeper := strings.Cut(rest, ".")
		if first == "src" && (module != first || !l.exists(path.Join(dir, first, "__init__.py"))) ||
			deeper && at(dir, first+"."+second) != "" {
			missing = true
		}
	}
	return "", missing
}

func (l *projectLayout) exists(name string) bool {
	info, err := l.tree.stat(name, false)
	return err == nil && info.Mode().IsRegular()
}
