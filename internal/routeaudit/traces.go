package routeaudit

import (
	"context"
	"fmt"
	"strings"
)

const maxTraceEvidence = 8

// classifyAddressTraces partitions the legacy advisory set. Calls and external
// uses remain authoritative for that set; a trace adds evidence, never a match.
func classifyAddressTraces(ctx context.Context, r *Report, parsed map[string]parsedFile, js map[string]source, files []string) error {
	if len(r.PotentiallyUnused) == 0 {
		return nil
	}
	type locatedTrace struct {
		addressTrace
		file string
	}
	byCount := map[int][]locatedTrace{}
	traceCount := 0
	for _, f := range files {
		if !js[f].Frontend {
			continue
		}
		if parsed[f].TraceLimited {
			return fmt.Errorf("trop de traces d’adresses dans une source ; réduisez le périmètre")
		}
		for _, t := range parsed[f].Traces {
			if t.Line < 1 || (t.Kind != "literal" && t.Kind != "template" && t.Kind != "dynamic_template") {
				continue
			}
			t.Path = clientPath(t.Path)
			if t.Path == "" || t.Path == "/" {
				continue
			}
			traceCount++
			if traceCount > maxRoutes {
				return fmt.Errorf("trop de traces d’adresses ; réduisez le périmètre")
			}
			count := len(strings.Split(t.Path, "/"))
			byCount[count] = append(byCount[count], locatedTrace{t, f})
		}
	}
	computed := map[string][]Call{}
	for _, call := range r.Calls {
		if strings.HasSuffix(call.Path, "/{*}") && call.Line > 0 {
			key := bucket(call.Method, call.Path)
			computed[key] = append(computed[key], call)
		}
	}
	comparisons := 0
	for _, route := range r.PotentiallyUnused {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		entry := AddressReference{Route: route, Evidence: []AddressEvidence{}}
		seen := map[AddressEvidence]bool{}
		segments := strings.Split(route.Path, "/")
		for _, call := range computed[bucket(route.Method, route.Path)] {
			comparisons++
			if comparisons > 8000000 {
				return fmt.Errorf("trop de comparaisons de traces d’adresses ; réduisez le périmètre")
			}
			if comparisons%1024 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			if !compatibleComputedCall(route.Path, call.Path) {
				continue
			}
			e := AddressEvidence{File: call.File, Line: call.Line, Kind: "computed_call"}
			if seen[e] {
				continue
			}
			seen[e] = true
			if len(entry.Evidence) < maxTraceEvidence {
				entry.Evidence = append(entry.Evidence, e)
			} else {
				entry.EvidenceOmitted++
			}
		}
		// Match the entire shape, or a meaningful suffix of two or more
		// literal segments. A generic single-segment suffix is too ambiguous.
		for size := len(segments); size >= 2; size-- {
			suffix := size < len(segments)
			if suffix && size < 3 {
				break
			}
			candidate := "/" + strings.Join(segments[len(segments)-size+1:], "/")
			for _, t := range byCount[size] {
				comparisons++
				if comparisons%1024 == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
				if comparisons > 8000000 {
					return fmt.Errorf("trop de comparaisons de traces d’adresses ; réduisez le périmètre")
				}
				score, ok := matchPath(candidate, t.Path)
				if !ok || score == 0 || (suffix && score < 2) {
					continue
				}
				kind := t.Kind
				if suffix {
					kind = "suffix_" + kind
				}
				e := AddressEvidence{File: t.file, Line: t.Line, Kind: kind}
				if seen[e] {
					continue
				}
				seen[e] = true
				if len(entry.Evidence) < maxTraceEvidence {
					entry.Evidence = append(entry.Evidence, e)
				} else {
					entry.EvidenceOmitted++
				}
			}
		}
		if len(entry.Evidence) == 0 {
			r.NoFrontendTrace = append(r.NoFrontendTrace, route)
		} else {
			r.AddressWithoutResolvedCall = append(r.AddressWithoutResolvedCall, entry)
		}
	}
	return nil
}

// A whole final wildcard may name any endpoint in the same literal prefix;
// this is weaker than a resolved match, and not proof of actual invocation.
// Require at least two shared literal segments and no wildcard in a fixed
// prefix position naming a literal segment of another route.
func compatibleComputedCall(route, call string) bool {
	r, c := strings.Split(route, "/"), strings.Split(call, "/")
	if len(r) != len(c) || len(c) < 4 || c[len(c)-1] != "{*}" || r[len(r)-1] == "" {
		return false
	}
	literals := 0
	for i := 1; i < len(c)-1; i++ {
		if param(r[i]) {
			if c[i] == "" {
				return false
			}
			continue
		}
		if param(c[i]) || r[i] != c[i] {
			return false
		}
		literals++
	}
	return literals >= 2
}
