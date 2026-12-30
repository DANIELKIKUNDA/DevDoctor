package architecture

import (
	"context"
	"slices"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Only the trial API receives this bounded summary. No extra fields on
// previously published agent reports or long-lived caches.
type evidenceKey struct{}

type AnalyzerEvidence struct {
	Platform int `json:"platform,omitempty"`
	// Libraries are counted and named, never silently dropped.
	External      int      `json:"external,omitempty"`
	ExternalNames []string `json:"external_names,omitempty"`
	// Absent files that a declared generator writes next to their source.
	Generated int `json:"generated,omitempty"`
	selected  map[string]bool

	Contract int            `json:"contract"`
	Files    map[string]int `json:"files"`
	Local    int            `json:"local"`
	Unlinked int            `json:"unlinked"`
	Dynamic  int            `json:"dynamic"`
	Examples []limitExample `json:"examples,omitempty"`
}

type limitExample struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

func (e *AnalyzerEvidence) index(files []string) {
	e.selected = make(map[string]bool, len(files))
	for _, path := range files {
		e.selected[path] = true
	}
}

func (e *AnalyzerEvidence) record(engine, rel string, facts fileFacts, aliases map[string]string) {
	e.Files[engine]++
	e.Dynamic += len(facts.unknown)
	for _, dep := range facts.imports {
		if dep.Platform {
			e.Platform++
			continue
		}
		if dep.Generated {
			e.Generated++
			continue
		}
		if dep.External {
			e.External++
			if len(e.ExternalNames) < 20 && !slices.Contains(e.ExternalNames, dep.Import) {
				e.ExternalNames = append(e.ExternalNames, dep.Import)
			}
			continue
		}
		target := dep.TargetRel
		if engine == "js-ts-limited" {
			target = dep.ContextTarget
		}
		reason := ""
		switch {
		case engine == "go-imports":
			reason = "package-only"
		case target == "":
			reason = "no-local-target"
		case engine == scriptAdapter.id || engine == "js-ts-limited":
			count := 0
			for _, path := range scriptCandidates(scriptBase(rel, dep.Import, aliases)) {
				if e.selected[path] {
					count++
				}
			}
			if count > 1 {
				reason = "ambiguous"
			} else if count == 1 && e.selected[target] {
				e.Local++
				continue
			} else {
				reason = "path-only"
			}
		case !e.selected[target]:
			reason = "path-only"
		default:
			e.Local++
			continue
		}
		e.Unlinked++
		if len(e.Examples) < 8 {
			e.Examples = append(e.Examples, limitExample{rel, dep.Line, reason})
		}
	}
}

func TrialWithEvidence(ctx context.Context, root string, policy config.ArchitecturePolicy) (Report, AnalyzerEvidence, error) {
	e := AnalyzerEvidence{Contract: adapterContract, Files: map[string]int{}}
	report, err := Trial(context.WithValue(ctx, evidenceKey{}, &e), root, policy)
	if err != nil {
		return Report{}, AnalyzerEvidence{}, err
	}
	e.selected = nil
	return report, e, nil
}
