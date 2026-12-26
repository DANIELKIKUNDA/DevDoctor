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

func measureProposalCoverage(ctx context.Context, root string, p config.ArchitecturePolicy) ProposalCoverage {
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
	return m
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
	paths, unclassified, e := upgradeSourcePaths(ctx, root, p)
	if e != nil {
		return PolicyUpgradePreview{}, e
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
	out.Before = measureProposalCoverage(ctx, root, p)
	if len(proposal.Changes) == 0 {
		out.After = out.Before
	} else {
		out.After = measureProposalCoverage(ctx, root, newPolicy)
	}
	out.Warnings = append(out.Warnings, "Mesure ponctuelle du nombre de fichiers analysés. La comparaison concerne le dossier de travail actuel, sans référence Git, et sans lancer Go list ni les scripts du projet.")
	if !out.Before.Verified || !out.After.Verified {
		out.Warnings = append(out.Warnings, "Mesure avant/après incomplète : NON VÉRIFIÉ. Ne pas interpréter les nombres comme une réussite du contrôle.")
	}
	after, _, e := upgradeSourcePaths(ctx, root, p)
	if e != nil || !slices.Equal(paths, after) {
		return PolicyUpgradePreview{}, fmt.Errorf("périmètre des fichiers modifié pendant la proposition ; recommencez")
	}
	return out, nil
}

func upgradeSourcePaths(ctx context.Context, root string, p config.ArchitecturePolicy) ([]string, []string, error) {
	var files, unclassified []string
	classify := newGroupClassifier(p.Groups, p.RecursivePatterns)
	seen := 0
	e := filepath.WalkDir(root, func(f string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		seen++
		if seen > 100000 {
			return fmt.Errorf("inventaire de proposition trop volumineux")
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
		if !d.Type().IsRegular() || SourceLanguage(rel) == "" {
			return nil
		}
		files = append(files, rel)
		if supportedSourceExtension(strings.ToLower(filepath.Ext(rel))) && !matchAny(rel, p.CoverageExclude) && len(classify.groupsFor(rel)) == 0 && len(contextsFor(rel, p.BoundedContexts, p.RecursivePatterns)) == 0 {
			unclassified = append(unclassified, rel)
		}
		return nil
	})
	sort.Strings(files)
	sort.Strings(unclassified)
	return files, unclassified, e
}
