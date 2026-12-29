package architecture

import (
	"context"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Only the trial API receives this bounded summary. No extra fields on
// previously published agent reports or long-lived caches.
type evidenceKey struct{}

type AnalyzerEvidence struct {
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

func (e *AnalyzerEvidence) record(tree scanTree, engine, rel string, facts fileFacts) {
	e.Files[engine]++
	e.Dynamic += len(facts.unknown)
	for _, dep := range facts.imports {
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
		case strings.HasSuffix(target, "/placeholder.ts") && !verifiedPlaceholder(tree, target):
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

func verifiedPlaceholder(tree scanTree, target string) bool {
	info, err := tree.stat(target, false)
	return err == nil && info.Mode().IsRegular()
}

func TrialWithEvidence(ctx context.Context, root string, policy config.ArchitecturePolicy) (Report, AnalyzerEvidence, error) {
	e := AnalyzerEvidence{Contract: adapterContract, Files: map[string]int{}}
	report, err := Trial(context.WithValue(ctx, evidenceKey{}, &e), root, policy)
	if err != nil {
		return Report{}, AnalyzerEvidence{}, err
	}
	return report, e, nil
}
