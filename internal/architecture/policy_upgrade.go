package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type ProposalCoverage struct {
	Verified            bool            `json:"verified"`
	Inventory           SourceInventory `json:"inventory"`
	Diagnostic          string          `json:"diagnostic,omitempty"`
	UnclassifiedPaths   []string        `json:"unclassified_paths,omitempty"`
	UnclassifiedOmitted int             `json:"unclassified_omitted,omitempty"`
}

type PolicyUpgradePreview struct {
	ApprovedSHA256 string `json:"approved_policy_sha256"`
	ProposalSHA256 string `json:"proposal_sha256"`
	config.PolicyUpgrade
	Before    ProposalCoverage `json:"before"`
	After     ProposalCoverage `json:"after"`
	SavedPath string           `json:"saved_path,omitempty"`
}

// Policy previews need actual static analyzer coverage counts, but must
// never invoke the project's Go toolchain (go list may fetch modules).
// This private context marker is inaccessible to external CLI/API callers
// performing normal architecture checks.
type proposalCoverageScanKey struct{}

func measureProposalCoverage(ctx context.Context, root string, p config.ArchitecturePolicy) (ProposalCoverage, SourceInventory) {
	rep, e := Check(context.WithValue(ctx, proposalCoverageScanKey{}, true), root, p)
	m := ProposalCoverage{Verified: e == nil, Inventory: rep.Inventory.CountsOnly()}
	for _, file := range rep.Inventory.UnclassifiedPaths {
		if len(m.UnclassifiedPaths) >= 100 {
			break
		}
		if safeDiagnosticPath(file) {
			m.UnclassifiedPaths = append(m.UnclassifiedPaths, file)
		}
	}
	m.UnclassifiedOmitted = rep.Inventory.UnclassifiedFiles - len(m.UnclassifiedPaths)
	if e != nil {
		m.Diagnostic = DeltaDiagnostic(e).Code
		if m.Diagnostic == "" {
			m.Diagnostic = "ARCH_ANALYSIS_UNVERIFIED"
		}
	}
	return m, rep.Inventory
}

// No baseline or commit is selected in a proposal. The two measurements
// use the same current tree paths, approved bytes and proposed bytes only.
// Neither the existing policy nor the project is modified.
func BuildPolicyUpgrade(ctx context.Context, root string, data []byte, expectedDigest string) (PolicyUpgradePreview, error) {
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	if sum != expectedDigest || !sha256Hash.MatchString(expectedDigest) {
		return PolicyUpgradePreview{}, fmt.Errorf("politique approuvée non vérifiable")
	}
	p, e := config.ParseArchitecturePolicy(data)
	if e != nil || !p.RequireCoverage {
		return PolicyUpgradePreview{}, fmt.Errorf("politique approuvée invalide")
	}
	if e = verifyWorktree(root); e != nil {
		return PolicyUpgradePreview{}, fmt.Errorf("arborescence du projet non vérifiable")
	}
	// The approved policy's actual repair inventory is the authoritative
	// input of a proposal: it counts recognized sources, not every asset or
	// directory entry on disk. Only fall back to equivalent metadata when a
	// configured static analyzer could not complete.
	before, beforeInventory := measureProposalCoverage(ctx, root, p)
	paths, unclassified := recognizedInventoryPaths(beforeInventory), beforeInventory.UnclassifiedPaths
	if before.Verified && len(paths) != beforeInventory.SourceFiles {
		return PolicyUpgradePreview{}, fmt.Errorf("inventaire de réparation incohérent : %d chemins pour %d sources reconnues ; relancez le contrôle", len(paths), beforeInventory.SourceFiles)
	}
	if !before.Verified {
		paths, unclassified, e = upgradeSourcePaths(ctx, root, p)
		if e != nil {
			return PolicyUpgradePreview{}, e
		}
	}
	proposal, e := config.ProposeArchitectureUpgrade(data, paths, unclassified)
	if e != nil {
		return PolicyUpgradePreview{}, e
	}
	newPolicy, e := config.ParseArchitecturePolicy([]byte(proposal.YAML))
	if e != nil {
		return PolicyUpgradePreview{}, e
	}
	out := PolicyUpgradePreview{ApprovedSHA256: sum, ProposalSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(proposal.YAML))), PolicyUpgrade: proposal}
	out.Before = before
	if len(proposal.Changes) == 0 {
		out.After = out.Before
	} else {
		var afterInventory SourceInventory
		out.After, afterInventory = measureProposalCoverage(ctx, root, newPolicy)
		if out.After.Verified {
			afterPaths := recognizedInventoryPaths(afterInventory)
			if len(afterPaths) != afterInventory.SourceFiles {
				return PolicyUpgradePreview{}, fmt.Errorf("inventaire de réparation incohérent : %d chemins pour %d sources reconnues ; relancez le contrôle", len(afterPaths), afterInventory.SourceFiles)
			}
			if !slices.Equal(paths, afterPaths) {
				return PolicyUpgradePreview{}, fmt.Errorf("périmètre des fichiers modifié pendant la proposition ; recommencez")
			}
		}
	}
	out.Warnings = append(out.Warnings, "Mesure ponctuelle du nombre de fichiers analysés. La comparaison concerne le dossier de travail actuel, sans référence Git, et sans lancer Go list ni les scripts du projet.")
	if !out.Before.Verified || !out.After.Verified {
		out.Warnings = append(out.Warnings, "Mesure avant/après incomplète : NON VÉRIFIÉ. Ne pas interpréter les nombres comme une réussite du contrôle.")
	}
	after, _, e := upgradeSourcePaths(ctx, root, p)
	if e != nil {
		return PolicyUpgradePreview{}, e
	}
	if !slices.Equal(paths, after) {
		return PolicyUpgradePreview{}, fmt.Errorf("périmètre des fichiers modifié pendant la proposition ; recommencez")
	}
	return out, nil
}

func upgradeSourcePaths(ctx context.Context, root string, p config.ArchitecturePolicy) ([]string, []string, error) {
	var files, unclassified []string
	classify := newGroupClassifier(p.Groups, p.RecursivePatterns)
	e := filepath.WalkDir(root, func(f string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		rel, e := filepath.Rel(root, f)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && technicalDirectory(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if SourceLanguage(rel) == "" {
			return nil
		}
		files = append(files, rel)
		ext := strings.ToLower(filepath.Ext(rel))
		if !supportedSourceExtension(ext) || matchAny(rel, p.CoverageExclude) || (ext == ".go" && strings.HasSuffix(rel, "_test.go")) {
			return nil
		}
		groups := classify.groupsFor(rel)
		contexts := contextsFor(rel, p.BoundedContexts, p.RecursivePatterns)
		inScope := matchContextAny(rel, p.ContextScope, p.RecursivePatterns)
		if inScope || len(contexts) > 0 {
			// Invalid ownership is rejected, not silently reclassified.
			return nil
		}
		if ext == ".py" && len(groups) == 0 && matchAny(rel, p.ReadOnlyPythonPaths) {
			return nil
		}
		if len(groups) == 0 {
			unclassified = append(unclassified, rel)
		}
		return nil
	})
	sort.Strings(files)
	sort.Strings(unclassified)
	return files, unclassified, e
}

// LimitedPaths is a subset of CheckedPaths, never a second source. The
// five mutually exclusive primary statuses compose the repair inventory.
func recognizedInventoryPaths(i SourceInventory) []string {
	paths := make([]string, 0, i.SourceFiles)
	for _, status := range [][]string{i.CheckedPaths, i.UnclassifiedPaths, i.ExcludedPaths, i.UnsupportedPaths, i.RejectedPaths} {
		paths = append(paths, status...)
	}
	sort.Strings(paths)
	return paths
}
