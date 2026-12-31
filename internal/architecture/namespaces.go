package architecture

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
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

type namespaceDefinition struct {
	Scope, Name, Kind string
	Partial           bool
	Arity             int
}
type namespaceItem struct {
	URI, Kind, Scope string
	Line             int
	Value            bool // the first segment also names a value of this file
}
type namespaceOutput struct {
	Defs  []namespaceDefinition
	Items []namespaceItem
	Error string
}

// namespaceIndex answers what the audited project declares.
type namespaceIndex struct {
	php       bool
	sep       string
	types     map[string][]string
	functions map[string][]string
	spaces    map[string][]string
	names     projectNames
	packages  []string // NuGet identifiers declared by the project files
	duplicate map[string]bool
}

func (x *namespaceIndex) key(name string) string {
	if x.php {
		return strings.ToLower(name)
	}
	return name
}

func (x *namespaceIndex) join(scope, name string) string {
	if scope == "" {
		return name
	}
	return scope + x.sep + name
}

// lookup also accepts a nested type, a static member or a generic type. It never
// climbs above minimum name segments.
func (x *namespaceIndex) lookup(name string, minimum int) []string {
	name, _, _ = strings.Cut(name, "<")
	for {
		if owners := x.types[x.key(name)]; len(owners) > 0 {
			return owners
		}
		i := strings.LastIndex(name, x.sep)
		if i < 0 || strings.Count(name, x.sep) < minimum {
			return nil
		}
		name = name[:i]
	}
}

// enclosing lists a C# scope, then each of its parents, then the global one.
func (x *namespaceIndex) enclosing(scope string) []string {
	out := []string{}
	for scope != "" {
		out = append(out, scope)
		i := strings.LastIndex(scope, x.sep)
		if i < 0 {
			break
		}
		scope = scope[:i]
	}
	return append(out, "")
}

// resolve returns the local owners, or tells whether the name is ignorable or
// belongs to a library. A name that matches none of them is a missing source.
func (x *namespaceIndex) resolve(imp namespaceItem) (owners []string, ignore, external bool) {
	if x.php {
		switch imp.Kind {
		case "function":
			owners = x.functions[x.key(imp.URI)]
		default:
			owners = x.types[x.key(imp.URI)]
			if len(owners) == 0 && imp.Kind == "qualified" {
				owners = x.functions[x.key(imp.URI)]
			}
			if len(owners) == 0 && imp.Kind != "trait" {
				// "use App\\Models;" only shortens later names, resolved at each use.
				_, declared := x.spaces[x.key(imp.URI)]
				ignore = declared || declaredBelow(imp.URI, x.sep, x.spaces)
			}
		}
		if len(owners) > 0 || ignore {
			return owners, ignore, false
		}
		// A global name is a PHP or extension class unless a source declares it.
		global := !strings.Contains(imp.URI, x.sep)
		return nil, global && imp.Kind == "simple", global || !x.owned(imp.URI)
	}
	if imp.Kind == "simple" {
		// The nearest enclosing namespace wins, as for the compiler. An unknown
		// name may come from any library named by a using directive.
		for _, scope := range x.enclosing(imp.Scope) {
			full := x.join(scope, imp.URI)
			if x.duplicate[full] {
				return nil, false, false
			}
			if owners = x.types[full]; len(owners) > 0 {
				return owners, false, false
			}
		}
		return nil, true, false
	}
	reference := imp.Kind == "qualified" || imp.Kind == "member"
	if imp.Kind == "namespace" && x.spaces[imp.URI] != nil && !x.owned(imp.URI) {
		// An extension class placed in Microsoft.Extensions.DependencyInjection
		// does not turn that library namespace into a local layer.
		return nil, false, true
	}
	for _, scope := range x.enclosing(imp.Scope) {
		full := x.join(scope, imp.URI)
		base := 0
		if scope != "" {
			base = strings.Count(scope, x.sep) + 1
		}
		if reference {
			// At least one written segment must be a namespace: Order.Total is a
			// member of a neighbour, Infra.Order is a dependency.
			if owners = x.lookup(full, base+2); len(owners) > 0 {
				return owners, false, false
			}
			if hasProjectPrefix(full, x.spaces) && (scope == "" || imp.Kind == "qualified" && longerSpace(full, scope, x.spaces)) {
				return nil, false, false
			}
			continue
		}
		if imp.Kind != "type" {
			if owners = x.spaces[full]; len(owners) > 0 {
				return owners, false, false
			}
		}
		if imp.Kind != "namespace" {
			if owners = x.lookup(full, base+1); len(owners) > 0 {
				return owners, false, false
			}
		}
		if imp.Kind != "type" && declaredBelow(full, x.sep, x.spaces) && !ownedCaseMismatch(full, x.sep, x.spaces) {
			return nil, true, false
		}
	}
	if reference {
		// App.Missing.Db is a missing source. A member access starts with a value
		// most of the time: only an undeclared complete project name counts, and
		// the extractor has already removed the names declared by the file.
		if imp.Kind == "member" {
			return nil, !x.missingMember(imp), false
		}
		for _, scope := range x.enclosing(imp.Scope) {
			// The written part must reach a layer: the scope alone always does.
			if full := x.join(scope, imp.URI); x.names.layers.contains(full, x.sep, "cs") &&
				!x.names.layers.contains(x.join(scope, "x"), x.sep, "cs") {
				return nil, false, false
			}
		}
		return nil, !x.owned(imp.URI), false
	}
	return nil, false, !x.owned(imp.URI)
}

// owned separates project names from libraries. A declared package wins over a
// shared company prefix, but never over an approved folder.
func (x *namespaceIndex) owned(name string) bool {
	return x.names.layers.contains(name, x.sep, x.names.lang) || x.names.local(name) && !x.packaged(name)
}

// packaged needs a package that says more than the company or the project name:
// a package called Acme proves nothing about Acme.Data.
func (x *namespaceIndex) packaged(name string) bool {
	covered := 0
	for _, root := range x.names.roots {
		if ownedName(name, []string{root}, x.sep) {
			covered = max(covered, len(root))
		}
	}
	for _, id := range x.packages {
		if ownedName(name, []string{id}, x.sep) && len(id) > covered && strings.Count(id, x.sep)+1 > headLength(strings.Split(name, x.sep), x.names.lang) {
			return true
		}
	}
	return false
}

// missingMember keeps App.Missing.Db.Open() and drops App.Current.Name when a
// class named App is in reach.
func (x *namespaceIndex) missingMember(imp namespaceItem) bool {
	if imp.Value {
		return false
	}
	first, _, _ := strings.Cut(imp.URI, x.sep)
	for _, scope := range x.enclosing(imp.Scope) {
		if len(x.types[x.join(scope, first)]) > 0 {
			return false
		}
	}
	for _, root := range x.names.roots {
		if strings.HasPrefix(imp.URI, root+x.sep) && strings.Count(imp.URI[len(root):], x.sep) > 1 {
			return !x.packaged(imp.URI)
		}
	}
	return false
}

// longerSpace requires the declared namespace to consume a written segment.
func longerSpace(full, scope string, spaces map[string][]string) bool {
	for i := len(scope) + 1; i < len(full); i++ {
		if full[i] == '.' {
			if _, ok := spaces[full[:i]]; ok {
				return true
			}
		}
	}
	return false
}

func ownedCaseMismatch(name, sep string, spaces map[string][]string) bool {
	for space := range spaces {
		if strings.HasPrefix(space, name+sep) {
			return false
		}
	}
	return true
}

func namespaceFacts(ctx context.Context, req analyzerRequest, lang string) (readFacts, error) {
	if len(req.paths) == 0 {
		return nil, nil
	}
	audited := len(req.paths)
	req.paths = append(slices.Clone(req.paths), readableOutside(req)...)
	dec, err := directiveParser(ctx, req, lang, namespaceScript, "DEVDOCTOR_NS")
	if err != nil {
		return nil, err
	}
	index := &namespaceIndex{php: lang == "php", sep: ".", types: map[string][]string{}, functions: map[string][]string{}, spaces: map[string][]string{}, duplicate: map[string]bool{}}
	if index.php {
		index.sep = "\\"
	}
	layers := newLayerMap(req.policy, "."+lang)
	outputs := map[string]namespaceOutput{}
	facts := map[string]*fileFacts{}
	selected := map[string]bool{}
	type declaration struct {
		files   []string
		partial bool
	}
	declared := map[string]*declaration{}
	mine := map[string]bool{}
	for number, p := range req.paths {
		selected[p] = true
		var data namespaceOutput
		if err := dec.Decode(&data); err != nil {
			return nil, err
		}
		outputs[p] = data
		if number < audited {
			facts[p] = &fileFacts{directiveIssue: data.Error}
		}
		seen := map[string]bool{}
		for _, def := range data.Defs {
			name := index.join(def.Scope, def.Name)
			if space := index.key(def.Scope); def.Scope != "" && !seen["s:"+space] {
				layers.learn(def.Scope, p, index.sep)
				index.spaces[space] = append(index.spaces[space], p)
				seen["s:"+space] = true
			}
			names := index.types
			if def.Kind == "function" {
				names = index.functions
			}
			id := def.Kind + ":" + index.key(name)
			if number < audited {
				mine[id] = true
			} else if mine[id] {
				continue // the audited declaration stays the reference
			}
			if !seen[id] {
				names[index.key(name)] = append(names[index.key(name)], p)
				seen[id] = true
			}
			// Partial classes and generic variants are one valid design. Global
			// names cannot be imported, so several programs may reuse them.
			if number < audited && def.Kind == "" && (def.Scope != "" || index.php) {
				id := fmt.Sprintf("%s`%d", index.key(name), def.Arity)
				d := declared[id]
				if d == nil {
					d = &declaration{partial: true}
					declared[id] = d
				}
				if len(d.files) == 0 || d.files[len(d.files)-1] != p {
					d.files = append(d.files, p)
				}
				d.partial = d.partial && def.Partial
			}
		}
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("invalid namespace output")
	}
	index.names = newProjectNames(index.spaces, index.sep, lang, layers)
	if index.php {
		roots, libraries := composerNames(req.tree, req.paths[:audited])
		index.names.roots = append(index.names.roots, roots...)
		index.names.libraries = libraries
	} else if index.packages, err = nugetPackages(ctx, req.tree); err != nil {
		return nil, err
	}
	duplicate := index.duplicate
	for id, d := range declared {
		name, _, _ := strings.Cut(id, "`")
		// Several projects may each extend the same library namespace.
		if len(d.files) > 1 && !d.partial && (index.php || index.owned(name)) {
			duplicate[name] = true
			for _, p := range d.files {
				facts[p].directiveIssue = "duplicate type"
			}
		}
	}
	for name := range duplicate {
		delete(index.types, name)
	}
	remaining := 50000
	for _, p := range req.paths[:audited] {
		f := facts[p]
		for _, imp := range outputs[p].Items {
			if imp.URI == "" || imp.Line < 1 {
				return nil, fmt.Errorf("invalid namespace import")
			}
			var owners []string
			var ignore, external bool
			if imp.Kind == "include" {
				owners, external = phpInclude(p, imp.URI, selected)
			} else if duplicate[index.key(imp.URI)] {
				owners = nil
			} else {
				owners, ignore, external = index.resolve(imp)
			}
			if ignore {
				continue
			}
			if external {
				f.imports = append(f.imports, sourceDependency{Import: imp.URI, Line: imp.Line, External: true})
				continue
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
				if (imp.Kind == "simple" || imp.Kind == "inheritance" || imp.Kind == "construct") && owner == p {
					continue
				}
				f.imports = append(f.imports, sourceDependency{Import: imp.URI, TargetRel: owner, Line: imp.Line, Implicit: imp.Kind == "simple"})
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

// readableOutside bounds the declaration-only sources: the audited files keep
// priority, and an unusual unaudited file never stops the analysis.
func readableOutside(req analyzerRequest) []string {
	var total int64
	for _, p := range req.paths {
		if st, err := req.tree.stat(p, true); err == nil {
			total += st.Size()
		}
	}
	var out []string
	for _, p := range req.outside {
		if len(req.paths)+len(out) >= 2000 {
			break
		}
		st, err := req.tree.stat(p, true)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 512<<10 || total+st.Size() > 15<<20 {
			continue
		}
		data, err := req.tree.readFile(p)
		if err != nil || !utf8.Valid(data) || len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		total += st.Size()
		out = append(out, p)
	}
	return out
}

// phpInclude follows a constant path. Composer's own files are a library.
func phpInclude(from, target string, selected map[string]bool) ([]string, bool) {
	target = strings.TrimPrefix(strings.ReplaceAll(target, "\\", "/"), "./")
	if strings.HasPrefix(target, "/") {
		return nil, false
	}
	target = strings.TrimPrefix(target, "./")
	// "." is what the extractor returns for __DIR__.
	if strings.HasPrefix(target, ".") && !strings.HasPrefix(target, "..") {
		target = target[1:]
	}
	resolved := path.Join(path.Dir(from), target)
	if selected[resolved] {
		return []string{resolved}, false
	}
	return nil, resolved == "vendor" || strings.HasPrefix(resolved, "vendor/") || strings.Contains(resolved, "/vendor/")
}

// composerNames reads only the declared PSR-4 and PSR-0 prefixes and the required
// packages. Nothing in the project is executed and an unreadable manifest simply
// adds no name.
func composerNames(tree scanTree, paths []string) (roots, libraries []string) {
	visited := map[string]bool{}
	for _, p := range paths {
		for dir := path.Dir(p); !visited[dir]; dir = path.Dir(dir) {
			visited[dir] = true
			name := path.Join(dir, "composer.json")
			st, err := tree.stat(name, true)
			if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
				continue
			}
			data, err := tree.readFile(name)
			if err != nil {
				continue
			}
			type autoload struct {
				PSR4 map[string]json.RawMessage `json:"psr-4"`
				PSR0 map[string]json.RawMessage `json:"psr-0"`
			}
			var manifest struct {
				Autoload    autoload `json:"autoload"`
				AutoloadDev autoload `json:"autoload-dev"`

				Require    map[string]json.RawMessage `json:"require"`
				RequireDev map[string]json.RawMessage `json:"require-dev"`
			}
			if json.Unmarshal(data, &manifest) != nil {
				continue
			}
			for _, packages := range []map[string]json.RawMessage{manifest.Require, manifest.RequireDev} {
				for id := range packages {
					libraries = append(libraries, id)
				}
			}
			for _, prefixes := range []map[string]json.RawMessage{manifest.Autoload.PSR4, manifest.Autoload.PSR0, manifest.AutoloadDev.PSR4, manifest.AutoloadDev.PSR0} {
				for prefix := range prefixes {
					if prefix = strings.Trim(prefix, "\\"); prefix != "" {
						roots = append(roots, prefix)
					}
				}
			}
		}
	}
	return roots, libraries
}

var nugetReference = regexp.MustCompile(`<Package(?:Reference|Version)\s[^>]*(?:Include|Update)\s*=\s*"([A-Za-z0-9_.-]+)"`)

// nugetPackages reads package identifiers from project files, never builds them.
func nugetPackages(ctx context.Context, tree scanTree) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	err := readManifests(ctx, tree, func(name string) bool {
		return name == "Directory.Packages.props" || strings.HasSuffix(name, ".csproj")
	}, func(_ string, data []byte) {
		for _, m := range nugetReference.FindAllSubmatch(data, -1) {
			if id := string(m[1]); !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	})
	return out, err
}
