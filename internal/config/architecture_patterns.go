package config

import (
	"path"
	"path/filepath"
	"strings"
)

// ValidArchitecturePattern is shared by all architecture-policy path fields.
// Globs are project-relative, slash-delimited and platform independent.
// A whole "**" segment matches any number of levels; partial double
// stars and path traversal are rejected instead of being silently ignored.
func ValidArchitecturePattern(pattern string) bool {
	if pattern == "" || pattern == "." || !safeArchitectureRoot(pattern) ||
		strings.ContainsAny(pattern, "\\:\x00\r\n") || path.Clean(pattern) != pattern ||
		strings.TrimSpace(pattern) != pattern {
		return false
	}
	for _, segment := range strings.Split(pattern, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
		if strings.Contains(segment, "**") && segment != "**" {
			return false
		}
		if _, err := path.Match(segment, ""); err != nil {
			return false
		}
	}
	return true
}

// CompileLegacyArchitecturePattern preserves the RC1 interpretation of
// trailing /** as a literal directory prefix, even if its name contains
// brackets (for example a Next.js route). Previously approved patterns
// cannot expand to new directories without explicit recursive opt-in.
func CompileLegacyArchitecturePattern(pattern string) func(string) bool {
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "**")
		return func(file string) bool { return strings.HasPrefix(file, prefix) }
	}
	return func(file string) bool {
		ok, _ := filepath.Match(filepath.FromSlash(pattern), filepath.FromSlash(file))
		return ok
	}
}
func MatchLegacyArchitecturePattern(file, pattern string) bool {
	return CompileLegacyArchitecturePattern(pattern)(file)
}

// CompileArchitecturePattern validates once, and returns a matcher for
// repeated project-relative paths. A bad pattern never matches.
func CompileArchitecturePattern(pattern string) func(string) bool {
	if !ValidArchitecturePattern(pattern) {
		return func(string) bool { return false }
	}
	// Established policies usually use fixed subtree prefixes. Avoid
	// segment allocation for this common case.
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "**")
		if !strings.ContainsAny(prefix, "*?[") {
			return func(file string) bool {
				return strings.HasPrefix(file, prefix) && len(file) > len(prefix) && validMatchPath(file)
			}
		}
	}
	if !strings.Contains(pattern, "**") {
		return func(file string) bool {
			if !validMatchPath(file) {
				return false
			}
			ok, _ := path.Match(pattern, file)
			return ok
		}
	}
	segments := strings.Split(pattern, "/")
	return func(file string) bool {
		if !validMatchPath(file) {
			return false
		}
		return matchRecursive(file, segments)
	}
}

func validMatchPath(file string) bool {
	return file != "" && file != "." && path.Clean(file) == file && !path.IsAbs(file) && !strings.HasPrefix(file, "../") && file != ".."
}

// MatchArchitecturePattern matches single path segments with path.Match and
// recursive segments using bounded dynamic programming. Never uses filesystem
// glob expansion, so future modules are covered without reopening the policy.
func MatchArchitecturePattern(file, pattern string) bool {
	return CompileArchitecturePattern(pattern)(file)
}

func matchRecursive(file string, p []string) bool {
	f := strings.Split(file, "/")
	prev, curr := make([]bool, len(f)+1), make([]bool, len(f)+1)
	prev[0] = true
	for i, segment := range p {
		if segment == "**" {
			// Keep legacy trailing /** semantics: it denotes descendants,
			// not the named directory/file itself.
			if i+1 != len(p) {
				curr[0] = prev[0]
			}
			for j := 1; j <= len(f); j++ {
				if i+1 == len(p) {
					curr[j] = curr[j-1] || prev[j-1]
				} else {
					curr[j] = curr[j-1] || prev[j]
				}
			}
		} else {
			for j := 1; j <= len(f); j++ {
				ok, _ := path.Match(segment, f[j-1])
				curr[j] = prev[j-1] && ok
			}
		}
		prev, curr = curr, prev
		clear(curr)
	}
	return prev[len(f)]
}
