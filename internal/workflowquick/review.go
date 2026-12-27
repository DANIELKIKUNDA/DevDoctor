// Package workflowquick implements non-executing development feedback. It
// never claims a full delivery gate passed, even when no changed files exist.
package workflowquick

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/gate"
)

const maxPaths = 50
const maxActions = 100

type Report struct {
	Status                string                    `json:"status"`
	BaseCommit            string                    `json:"base_commit"`
	PolicySHA256          string                    `json:"policy_sha256"`
	WorktreeSHA256        string                    `json:"worktree_sha256,omitempty"`
	ChangedCount          int                       `json:"changed_count"`
	ChangedFiles          []string                  `json:"changed_files"`
	ChangedFilesTruncated bool                      `json:"changed_files_truncated"`
	Architecture          *architecture.RepairBrief `json:"architecture,omitempty"`
	DurationMS            int64                     `json:"duration_ms"`
	DeliveryCertified     bool                      `json:"delivery_certified"`
	Reason                string                    `json:"reason,omitempty"`
	NextAction            string                    `json:"next_action"`
}

func Review(ctx context.Context, root, base string, policy []byte, digest string) (rep Report, err error) {
	start := time.Now()
	rep = Report{Status: "blocked", BaseCommit: base, PolicySHA256: digest, ChangedFiles: []string{}, NextAction: "stop_and_review"}
	defer func() { rep.DurationMS = time.Since(start).Milliseconds() }()
	abs, e := filepath.Abs(root)
	if e != nil {
		return rep, e
	}
	root, e = filepath.EvalSymlinks(abs)
	if e != nil {
		return rep, e
	}
	// Reject a subdirectory: the approval and Git inventory describe one root.
	// gate fingerprint uses Git paths relative to the approved repository root.
	// Verify that root is actually a Git root, not merely inside a repository.
	if _, e = os.Lstat(filepath.Join(root, ".git")); e != nil {
		rep.Reason = "repository_root_required"
		return rep, nil
	}
	before, e := gate.WorktreeFingerprint(ctx, root)
	if e != nil {
		rep.Reason = "worktree_fingerprint_unavailable"
		return rep, nil
	}
	changes, e := gate.ChangedPaths(ctx, root, base)
	if e != nil {
		rep.Reason = "git_changes_unavailable"
		return rep, nil
	}
	rep.ChangedCount = len(changes)
	for _, p := range changes {
		if len(rep.ChangedFiles) == maxPaths {
			rep.ChangedFilesTruncated = true
			break
		}
		// Names only. Strip control characters to keep human/editor output safe.
		rep.ChangedFiles = append(rep.ChangedFiles, strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return '�'
			}
			return r
		}, p))
	}
	d, e := architecture.PinnedDelta(ctx, root, base, policy, digest)
	if e != nil {
		diag := architecture.DeltaDiagnostic(e)
		rep.Reason = diag.Code
		return rep, nil
	}
	after, e := gate.WorktreeFingerprint(ctx, root)
	if e != nil || before != after {
		rep.Reason = "worktree_changed_during_review"
		return rep, nil
	}
	rep.WorktreeSHA256 = after
	brief := architecture.Brief(d)
	// Cap payload but never silently omit findings or count them as fixed.
	if len(brief.Actions) > maxActions {
		brief.ActionsOmitted += len(brief.Actions) - maxActions
		brief.Actions = brief.Actions[:maxActions]
	}
	rep.Architecture = &brief
	if brief.NewCount > 0 {
		rep.Status = "failed"
		rep.NextAction = "correct_then_recheck"
	} else if coverageBlocks(d, changes) {
		rep.Reason = "partial_coverage"
		if brief.Inventory.ScopeStatus == "complete" {
			rep.Reason = "baseline_partial_coverage_changed"
		}
		rep.NextAction = "review_scope"
	} else {
		rep.Status = "pass"
		if brief.Inventory.ScopeStatus == "partial" {
			rep.Reason = "partial_coverage_advisory"
		}
		rep.NextAction = "run_approved_tests_and_full_gate"
	}
	return rep, nil
}

func (r Report) ExitCode() int {
	switch r.Status {
	case "pass":
		return 0
	case "failed":
		return 10
	default:
		return 14
	}
}

func (r Report) HumanSummary() string {
	return fmt.Sprintf("%d fichier(s) modifié(s) ; %d ms ; contrôle ciblé non certifiant.", r.ChangedCount, r.DurationMS)
}

// A strict policy violation is already a failing delta. A legacy inventory
// may legitimately have pre-existing sources outside its approved scope.
// Only gaps affecting this change, or unavailable/limited analysis, block
// quick review. Use the complete internal inventories, not truncated output.
func coverageBlocks(d architecture.DeltaReport, changes []string) bool {
	now, old := d.Current.Inventory, d.Baseline.Inventory
	if now.CheckedFiles == 0 || now.RejectedFiles > 0 || now.LimitedFiles > 0 {
		return true
	}
	changed := map[string]bool{}
	for _, p := range changes {
		changed[p] = true
	}
	prior := map[string]bool{}
	for _, paths := range [][]string{old.UnclassifiedPaths, old.UnsupportedPaths, old.RejectedPaths, old.LimitedPaths} {
		for _, p := range paths {
			prior[p] = true
			if changed[p] {
				return true
			}
		}
	}
	for _, paths := range [][]string{now.UnclassifiedPaths, now.UnsupportedPaths} {
		for _, p := range paths {
			if changed[p] || !prior[p] {
				return true
			}
		}
	}
	return false
}
