package architecture

import (
	"sort"
	"strings"
)

// A name that no audited source declares is either a library or a missing local
// file. Only the second one makes the coverage incomplete. The decision relies
// on the namespaces and packages declared by the project itself.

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
