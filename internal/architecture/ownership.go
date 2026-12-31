package architecture

import (
	"context"
	"encoding/xml"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// A name that no audited source declares is either a library or a missing local
// file. The second one makes the coverage incomplete, and so does a doubt: a
// deleted file must never look like a library. The decision relies on the names
// declared by the project, on its folders and on its dependency manifests.
type projectNames struct {
	sep, lang string
	roots     []string // declared by the project: certainly local
	owners    []string // same company or product as a declared name
	own       []string // coordinates of the project itself (Java group identifiers)
	libraries []string // declared dependencies: group:artifact, or vendor/package
	layers    *layerMap
}

func newProjectNames[T any](scopes map[string]T, sep, lang string, layers *layerMap) projectNames {
	n := projectNames{sep: sep, lang: lang, roots: projectRoots(scopes, sep, lang), layers: layers}
	seen := map[string]bool{}
	for scope := range scopes {
		parts := strings.Split(scope, sep)
		if k := headLength(parts, lang); scope != "" && k > 0 && k <= len(parts) {
			if owner := strings.Join(parts[:k], sep); !seen[strings.ToLower(owner)] {
				seen[strings.ToLower(owner)] = true
				n.owners = append(n.owners, owner)
			}
		}
	}
	return n
}

// local reports a name that the project owns or may own.
func (n projectNames) local(name string) bool {
	if ownedName(name, n.roots, n.sep) || n.layers.contains(name, n.sep, n.lang) {
		return true
	}
	return ownedName(name, n.owners, n.sep) && !n.library(name)
}

// library needs a positive proof about this very name. Another library of the
// same publisher proves nothing: com.acme.utils says nothing about com.acme.data.
func (n projectNames) library(name string) bool {
	parts := strings.Split(name, n.sep)
	if n.lang == "php" {
		// composer uses lower case, often with separators: symfony/http-foundation
		// provides Symfony\Component\HttpFoundation.
		for _, id := range n.libraries {
			if vendor, product, ok := strings.Cut(id, "/"); ok && plainName(vendor) == plainName(parts[0]) && spells(parts[1:], plainName(product), true) {
				return true
			}
		}
		return false
	}
	covered := 0
	for _, id := range n.own {
		if ownedName(name, []string{id}, n.sep) {
			covered = max(covered, len(id))
		}
	}
	head := headLength(parts, n.lang)
	for _, id := range n.libraries {
		group, artifact, _ := strings.Cut(id, ":")
		if covered == 0 && springFamily(group) && springFamily(name) && len(parts) > 2 && springAreas[strings.ToLower(parts[2])] {
			return true
		}
		if !ownedName(name, []string{group}, n.sep) || len(group) <= covered {
			continue
		}
		if k := strings.Count(group, n.sep) + 1; k > head {
			return true
		}
		// The group is only the company: the artifact must name the package.
		product := plainName(artifact)
		if spells(parts[head:], product, false) || spells(parts[head:], strings.TrimPrefix(product, plainName(parts[head-1])), false) {
			return true
		}
	}
	return false
}

// spells tells whether consecutive segments give a product name, from the first
// one or, when anywhere is set, from any of them.
func spells(parts []string, product string, anywhere bool) bool {
	if product == "" {
		return false
	}
	for i := range parts {
		text := ""
		for _, part := range parts[i:] {
			if text += plainName(part); text == product {
				return true
			}
		}
		if !anywhere {
			break
		}
	}
	return false
}

func springFamily(name string) bool {
	return ownedName(name, []string{"org.springframework"}, ".")
}

// Packages published by Spring itself. Its libraries use other packages than
// their coordinates, and its sample projects share its name.
var springAreas = func() map[string]bool {
	areas := map[string]bool{}
	for _, area := range strings.Fields(`ai amqp aop aot asm batch beans boot cache cglib cloud context core dao data
		ejb expression format graphql hateoas http instrument integration jca jdbc jms jmx jndi kafka lang ldap mail
		messaging mock modulith objenesis orm oxm plugin r2dbc resilience restdocs retry scheduling scripting security
		session shell statemachine stereotype test transaction ui util validation vault web webflow ws`) {
		areas[area] = true
	}
	return areas
}()

func plainName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(name))
}

// layerMap links names to folders: package app.domain in src/domain shows that
// app is src. A missing app.infra.Db then belongs to the approved infra layer,
// even when that folder has just been deleted.
type layerMap struct {
	groups   *groupClassifier
	fixed    []string // approved folders, up to their first wildcard
	ext      string
	prefixes map[[2]string]bool
}

func newLayerMap(p config.ArchitecturePolicy, ext string) *layerMap {
	groups := map[string]config.ArchitectureGroup{}
	l := &layerMap{ext: ext, prefixes: map[[2]string]bool{}}
	for id, g := range p.Groups {
		var paths []string
		for _, pattern := range g.Paths {
			pattern = strings.ToLower(pattern)
			paths = append(paths, pattern)
			var fixed []string
			for _, segment := range strings.Split(pattern, "/") {
				if strings.ContainsAny(segment, "*?[{") {
					break
				}
				fixed = append(fixed, segment)
			}
			l.fixed = append(l.fixed, strings.Join(fixed, "/"))
		}
		groups[id] = config.ArchitectureGroup{Paths: paths}
	}
	l.groups = newGroupClassifier(groups, p.RecursivePatterns)
	return l
}

// learn records where a declared scope lives.
func (l *layerMap) learn(scope, file, sep string) {
	if l == nil || scope == "" || len(l.prefixes) >= 200 {
		return
	}
	names, dirs := strings.Split(strings.ToLower(scope), sep), strings.Split(strings.ToLower(path.Dir(file)), "/")
	// Names and folders usually end alike. Either may go one level deeper, as
	// for Acme.Domain.Fees in src/domain.
	for i := len(names); i > 0; i-- {
		for j := len(dirs); j > 0; j-- {
			if i < len(names) && j < len(dirs) || names[i-1] != dirs[j-1] {
				continue
			}
			for i > 0 && j > 0 && names[i-1] == dirs[j-1] {
				i, j = i-1, j-1
			}
			l.prefixes[[2]string{strings.Join(names[:i], sep), strings.Join(dirs[:j], "/")}] = true
			return
		}
	}
}

func (l *layerMap) contains(name, sep, lang string) bool {
	if l == nil {
		return false
	}
	name = strings.ToLower(name)
	for prefix := range l.prefixes {
		rest := name
		if prefix[0] != "" {
			var ok bool
			if rest, ok = strings.CutPrefix(name, prefix[0]+sep); !ok {
				continue
			}
		}
		parts := strings.Split(rest, sep)
		// com.google says nothing about a com folder: go past the owner.
		need := 1
		if prefix[0] == "" {
			need = max(1, headLength(parts, lang))
		}
		if len(parts) < need || lang != "cs" && len(parts) == need {
			continue
		}
		folder := path.Join(prefix[1], strings.Join(parts[:need], "/"))
		unknown := path.Join(prefix[1], strings.TrimSuffix(strings.Repeat("devdoctor-unknown/", need), "/"))
		if len(l.groups.groupsFor(folder+"/x"+l.ext)) > 0 && len(l.groups.groupsFor(unknown+"/x"+l.ext)) == 0 {
			return true
		}
		full := path.Join(prefix[1], strings.Join(parts, "/"))
		for _, fixed := range l.fixed {
			if (fixed == folder || strings.HasPrefix(fixed, folder+"/")) && (full == fixed || strings.HasPrefix(full, fixed+"/")) {
				return true
			}
		}
	}
	return false
}

// readManifests visits dependency manifests as text. Nothing is executed.
func readManifests(ctx context.Context, tree scanTree, wanted func(string) bool, visit func(rel string, data []byte)) error {
	return tree.walk(func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", ".devdoctor-state", "__pycache__", ".venv", "vendor", "bin", "obj", "target":
				if name != tree.root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !wanted(entry.Name()) || !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(tree.root, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if st, e := tree.stat(rel, true); e != nil || st.Size() > 1<<20 {
			return nil
		}
		if data, e := tree.readFile(rel); e == nil {
			visit(rel, data)
		}
		return nil
	})
}

func javaManifest(name string) bool {
	return name == "pom.xml" || name == "build.gradle" || name == "build.gradle.kts" || strings.HasSuffix(name, ".versions.toml")
}

var (
	xmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	pomExcluded = regexp.MustCompile(`(?s)<exclusions>.*?</exclusions>`)
	pomUsed     = regexp.MustCompile(`(?s)<(?:dependency|parent)>.*?</(?:dependency|parent)>`)
	pomGroup    = regexp.MustCompile(`<groupId>\s*([\w.-]+)\s*</groupId>`)
	pomArtifact = regexp.MustCompile(`<artifactId>\s*([\w.-]+)\s*</artifactId>`)
	gradleOwn   = regexp.MustCompile(`(?m)^\s*group\s*=?\s*["']([\w.-]+)["']`)
	gradleOther = regexp.MustCompile(`["']([\w-]+(?:\.[\w-]+)+):([\w.-]+)[^"'\s]*["']`)
	gradleParts = regexp.MustCompile(`\bgroup\s*[:=]\s*["']([\w.-]+)["']\s*,\s*(?:name|module)\s*[:=]\s*["']([\w.-]+)["']`)
	gradlePlug  = regexp.MustCompile(`\bid\s*(?:\(\s*|=\s*)?["']([\w-]+(?:\.[\w-]+)+)["']`)
	lineComment = regexp.MustCompile(`(?m)^\s*(?://|#).*$`)
)

// javaCoordinates reads the declared coordinates from Maven and Gradle files.
func javaCoordinates(ctx context.Context, tree scanTree) (own, libraries []string, err error) {
	err = readManifests(ctx, tree, javaManifest, func(rel string, data []byte) {
		if path.Base(rel) != "pom.xml" {
			text := lineComment.ReplaceAll(data, nil)
			for _, m := range gradleOwn.FindAllSubmatch(text, -1) {
				own = append(own, string(m[1]))
			}
			for _, pattern := range []*regexp.Regexp{gradleOther, gradleParts} {
				for _, m := range pattern.FindAllSubmatch(text, -1) {
					libraries = append(libraries, string(m[1])+":"+string(m[2]))
				}
			}
			for _, m := range gradlePlug.FindAllSubmatch(text, -1) {
				libraries = append(libraries, string(m[1]))
			}
			return
		}
		var project struct {
			Group  string `xml:"groupId"`
			Parent struct {
				Group string `xml:"groupId"`
			} `xml:"parent"`
		}
		if xml.Unmarshal(data, &project) == nil {
			if group := strings.TrimSpace(project.Group); group != "" {
				own = append(own, group)
			} else if group = strings.TrimSpace(project.Parent.Group); group != "" {
				own = append(own, group) // inherited
			}
		}
		for _, used := range pomUsed.FindAll(pomExcluded.ReplaceAll(xmlComment.ReplaceAll(data, nil), nil), -1) {
			if group, artifact := pomGroup.FindSubmatch(used), pomArtifact.FindSubmatch(used); group != nil && artifact != nil {
				libraries = append(libraries, string(group[1])+":"+string(artifact[1]))
			}
		}
	})
	// A module of the same build is not a library.
	libraries = slices.DeleteFunc(libraries, func(id string) bool {
		group, _, _ := strings.Cut(id, ":")
		return slices.Contains(own, group)
	})
	return own, libraries, err
}

// Reverse-domain heads need their owner segment: com.acme, not com.
var domainHeads = map[string]bool{
	"com": true, "org": true, "net": true, "io": true, "dev": true, "edu": true, "gov": true,
	"info": true, "biz": true, "eu": true, "fr": true, "cd": true, "be": true, "de": true,
	"nl": true, "uk": true, "us": true, "ca": true, "ch": true, "it": true, "es": true, "pt": true,
	"br": true, "in": true, "cn": true, "jp": true, "ru": true, "pl": true, "me": true, "ai": true,
	"tech": true, "cloud": true, "africa": true,
}

// Microsoft areas that applications commonly extend without owning them.
var microsoftAreas = map[string]bool{
	"extensions": true, "aspnetcore": true, "entityframeworkcore": true, "data": true, "csharp": true,
	"visualbasic": true, "win32": true, "identity": true, "identitymodel": true, "openapi": true,
	"codeanalysis": true, "azure": true, "build": true, "jsinterop": true, "net": true, "visualstudio": true,
	"testplatform": true, "maui": true, "ui": true, "windows": true, "graph": true, "owin": true,
}

func headLength(parts []string, lang string) int {
	head := strings.ToLower(parts[0])
	switch lang {
	case "java":
		if !domainHeads[head] {
			return 1
		}
		if len(parts) > 2 && (parts[1] == "github" || parts[1] == "gitlab") {
			return 3
		}
		return 2
	case "cs":
		if head == "system" || head == "windows" {
			return 0
		}
		if head == "microsoft" {
			if len(parts) < 2 || microsoftAreas[strings.ToLower(parts[1])] {
				return 0
			}
			return 2
		}
	}
	return 1
}

// projectRoots groups the declared scopes by owner, then keeps their longest
// common prefix. org.springframework.samples.petclinic therefore does not claim
// org.springframework. A lone scope also claims its siblings.
func projectRoots[T any](scopes map[string]T, sep, lang string) []string {
	common := map[string][]string{}
	count := map[string]int{}
	for scope := range scopes {
		parts := strings.Split(scope, sep)
		n := headLength(parts, lang)
		if n == 0 || scope == "" {
			continue
		}
		n = min(n, len(parts))
		id := strings.ToLower(strings.Join(parts[:n], sep))
		count[id]++
		if previous, ok := common[id]; ok {
			k := 0
			for k < len(previous) && k < len(parts) && strings.EqualFold(previous[k], parts[k]) {
				k++
			}
			parts = previous[:k]
		}
		common[id] = parts
	}
	var roots []string
	for id, parts := range common {
		if count[id] == 1 && len(parts) > strings.Count(id, sep)+1 {
			parts = parts[:len(parts)-1]
		}
		roots = append(roots, strings.Join(parts, sep))
	}
	sort.Strings(roots)
	return roots
}

// ownedName ignores case on purpose: a wrong case is a local mistake to review.
func ownedName(name string, roots []string, sep string) bool {
	for _, root := range roots {
		if strings.EqualFold(name, root) ||
			len(name) > len(root) && strings.EqualFold(name[:len(root)], root) && strings.HasPrefix(name[len(root):], sep) {
			return true
		}
	}
	return false
}

// declaredBelow reports a namespace that only contains other namespaces.
func declaredBelow[T any](name, sep string, scopes map[string]T) bool {
	for scope := range scopes {
		if len(scope) > len(name) && strings.EqualFold(scope[:len(name)], name) && strings.HasPrefix(scope[len(name):], sep) {
			return true
		}
	}
	return false
}
