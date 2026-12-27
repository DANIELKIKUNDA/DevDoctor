package config

import (
	"fmt"
	"path"
	"strings"
)

// BoundedContext is independent of technical architecture layers. Allowed
// peers are directional; only the target's declared public interface is legal.
type BoundedContext struct {
	Paths       []string
	PublicPaths []string
	Allow       []string
}

func contextPatterns(n *node, label string, required, recursive bool) ([]string, error) {
	if n == nil {
		if required {
			return nil, fmt.Errorf("%s is required", label)
		}
		return nil, nil
	}
	patterns, err := expectStringSlice(n, label)
	if err != nil {
		return nil, err
	}
	if required && len(patterns) == 0 {
		return nil, fmt.Errorf("%s cannot be empty", label)
	}
	seen := map[string]bool{}
	for _, pattern := range patterns {
		valid := ValidArchitecturePattern(pattern)
		if !recursive {
			base := strings.TrimSuffix(pattern, "/**")
			_, matchErr := path.Match(base, "")
			valid = safeArchitectureRoot(base) && path.Clean(base) == base && base != "." &&
				!strings.Contains(base, "**") && matchErr == nil
		}
		if !valid || seen[pattern] {
			return nil, fmt.Errorf("%s contains invalid or duplicate pattern %q", label, pattern)
		}
		seen[pattern] = true
	}
	return patterns, nil
}

func parseBoundedContexts(m map[string]*node, p *ArchitecturePolicy) error {
	if m["bounded_contexts"] == nil && m["context_scope"] == nil {
		return nil
	}
	scope, err := contextPatterns(m["context_scope"], "context_scope", true, p.RecursivePatterns)
	if err != nil {
		return err
	}
	p.ContextScope = scope
	if m["bounded_contexts"] == nil {
		return fmt.Errorf("bounded_contexts is required with context_scope")
	}
	entries, err := expectMap(m["bounded_contexts"], "bounded_contexts")
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("bounded_contexts cannot be empty")
	}
	p.BoundedContexts = map[string]BoundedContext{}
	for id, n := range entries {
		if !profileIDPattern.MatchString(id) {
			return fmt.Errorf("invalid bounded context id %q", id)
		}
		label := "bounded_contexts." + id
		mm, err := expectMap(n, label)
		if err != nil {
			return err
		}
		if err = rejectUnknown(mm, label, "paths", "public_paths", "allow"); err != nil {
			return err
		}
		paths, err := contextPatterns(mm["paths"], label+".paths", true, p.RecursivePatterns)
		if err != nil {
			return err
		}
		public, err := contextPatterns(mm["public_paths"], label+".public_paths", false, p.RecursivePatterns)
		if err != nil {
			return err
		}
		var allow []string
		if mm["allow"] != nil {
			allow, err = expectStringSlice(mm["allow"], label+".allow")
			if err != nil {
				return err
			}
		}
		p.BoundedContexts[id] = BoundedContext{Paths: paths, PublicPaths: public, Allow: allow}
	}
	for id, c := range p.BoundedContexts {
		seen := map[string]bool{}
		for _, target := range c.Allow {
			if _, ok := p.BoundedContexts[target]; !ok || target == id || seen[target] {
				return fmt.Errorf("bounded context %s has invalid or duplicate allowed peer %q", id, target)
			}
			seen[target] = true
		}
	}
	return nil
}
