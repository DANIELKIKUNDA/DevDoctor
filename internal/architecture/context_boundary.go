package architecture

import (
	"fmt"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func boundaryMatch(file, pattern string, recursive bool) bool {
	if !recursive {
		return config.MatchLegacyArchitecturePattern(file, pattern)
	}
	return config.MatchArchitecturePattern(file, pattern)
}
func matchAny(file string, patterns []string) bool {
	return matchContextAny(file, patterns, true)
}
func matchContextAny(file string, patterns []string, recursive bool) bool {
	for _, pattern := range patterns {
		if boundaryMatch(file, pattern, recursive) {
			return true
		}
	}
	return false
}
func contextsFor(file string, contexts map[string]config.BoundedContext, recursive bool) []string {
	var ids []string
	for id, c := range contexts {
		if matchContextAny(file, c.Paths, recursive) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
func permittedPeer(from config.BoundedContext, to string) bool {
	for _, id := range from.Allow {
		if id == to {
			return true
		}
	}
	return false
}
func contextDependency(from, file string, d sourceDependency, p config.ArchitecturePolicy) *Finding {
	target := d.ContextTarget
	if target == "" {
		target = d.TargetRel
	}
	if from == "" || target == "" {
		return nil
	}
	matches := contextsFor(target, p.BoundedContexts, p.RecursivePatterns)
	if len(matches) == 0 {
		if matchContextAny(target, p.ContextScope, p.RecursivePatterns) {
			return &Finding{Code: "ARCH_CONTEXT_UNCLASSIFIED_TARGET", Severity: "error", File: file, Line: d.Line, From: from, Import: d.Import, Message: "context import target has no owner"}
		}
		return nil // Composition root/shared services outside the declared scope.
	}
	if len(matches) != 1 {
		return &Finding{Code: "ARCH_CONTEXT_AMBIGUOUS_TARGET", Severity: "error", File: file, Line: d.Line, From: from, To: strings.Join(matches, ","), Import: d.Import, Message: "context import target has multiple owners"}
	}
	to := matches[0]
	if to == from {
		return nil
	}
	if !permittedPeer(p.BoundedContexts[from], to) {
		return &Finding{Code: "ARCH_CONTEXT_EDGE_FORBIDDEN", Severity: "error", File: file, Line: d.Line, From: from, To: to, Import: d.Import, Message: fmt.Sprintf("context %s is not permitted to depend on %s", from, to)}
	}
	if !matchContextAny(target, p.BoundedContexts[to].PublicPaths, p.RecursivePatterns) {
		return &Finding{Code: "ARCH_CONTEXT_PRIVATE_IMPORT", Severity: "error", File: file, Line: d.Line, From: from, To: to, Import: d.Import, Message: fmt.Sprintf("context %s must access %s through its declared public interface", from, to)}
	}
	return nil
}
