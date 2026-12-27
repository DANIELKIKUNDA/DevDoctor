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
	comparisons := 0
	for _, route := range r.PotentiallyUnused {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		entry := AddressReference{Route: route, Evidence: []AddressEvidence{}}
		seen := map[AddressEvidence]bool{}
		segments := strings.Split(route.Path, "/")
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
