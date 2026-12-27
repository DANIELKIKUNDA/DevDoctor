package studio

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/workflowquick"
)

// Browser only receives a compact projection of the static report. Do not
// expose candidate-provided import strings, raw diagnostics or shell commands.
type quickView struct {
	Status                string             `json:"status"`
	BaseCommit            string             `json:"base_commit"`
	PolicySHA256          string             `json:"policy_sha256"`
	WorktreeSHA256        string             `json:"worktree_sha256"`
	ChangedCount          int                `json:"changed_count"`
	ChangedFiles          []string           `json:"changed_files"`
	ChangedFilesTruncated bool               `json:"changed_files_truncated"`
	DurationMS            int64              `json:"duration_ms"`
	DeliveryCertified     bool               `json:"delivery_certified"`
	Reason                string             `json:"reason,omitempty"`
	Architecture          *quickArchitecture `json:"architecture,omitempty"`
}
type quickArchitecture struct {
	Checked        int            `json:"checked_files"`
	Existing       int            `json:"existing_count"`
	New            int            `json:"new_count"`
	ScopeStatus    string         `json:"scope_status"`
	Actions        []reviewAction `json:"actions"`
	ActionsOmitted int            `json:"actions_omitted"`
	Warnings       int            `json:"warnings_total"`
	Advisories     int            `json:"advisories_total"`
}

func quickPath(s string) string {
	if len(s) > 500 || filepath.IsAbs(s) || strings.ContainsAny(s, "\\:") || strings.HasPrefix(s, "../") || strings.Contains(s, "/../") || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return ""
	}
	return s
}

func (c *projectCatalog) workflowQuick(w http.ResponseWriter, r *http.Request, id int, host string) {
	if !validStudioPost(r, host) {
		http.Error(w, "Requête non autorisée.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256)
	var input struct {
		Confirm bool `json:"confirm"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || !input.Confirm {
		http.Error(w, "Confirmation explicite requise.", http.StatusBadRequest)
		return
	}
	if !c.mu.TryLock() {
		http.Error(w, "Un contrôle est en cours ; réessayez.", http.StatusConflict)
		return
	}
	defer c.mu.Unlock()
	c.stateMu.Lock()
	a, ok := c.approved[id]
	c.stateMu.Unlock()
	if !ok {
		http.Error(w, "Aucune référence et politique approuvées pour ce projet.", http.StatusConflict)
		return
	}
	p := c.roots[id]
	git, gitErr := exec.LookPath("git")
	data, e := c.readExternal(a.Policy)
	if e != nil || !p.valid() || fmt.Sprintf("%x", sha256.Sum256(data)) != a.Digest || !c.upgradeProvidersOutside() || gitErr != nil || !c.providerOutside(git) {
		http.Error(w, "La configuration approuvée, le dossier ou l’analyseur ne peut pas être vérifié.", http.StatusConflict)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	report, e := workflowquick.Review(ctx, p.root, a.Base, data, a.Digest)
	if ctx.Err() != nil {
		http.Error(w, "Contrôle interrompu ou délai dépassé.", http.StatusRequestTimeout)
		return
	}
	if e != nil {
		http.Error(w, "Contrôle non établi : vérifiez le dépôt et les références approuvées.", http.StatusConflict)
		return
	}
	after, e := c.readExternal(a.Policy)
	c.stateMu.Lock()
	current, stillApproved := c.approved[id]
	c.stateMu.Unlock()
	if !stillApproved || current != a || !p.valid() || e != nil || fmt.Sprintf("%x", sha256.Sum256(after)) != a.Digest || report.BaseCommit != a.Base || report.PolicySHA256 != a.Digest {
		http.Error(w, "La référence, la politique ou le projet a changé pendant le contrôle.", http.StatusConflict)
		return
	}
	result := quickView{Status: report.Status, BaseCommit: report.BaseCommit, PolicySHA256: report.PolicySHA256, WorktreeSHA256: report.WorktreeSHA256, ChangedCount: report.ChangedCount, ChangedFiles: []string{}, ChangedFilesTruncated: report.ChangedFilesTruncated, DurationMS: report.DurationMS, DeliveryCertified: false}
	for _, path := range report.ChangedFiles {
		if path = quickPath(path); path != "" {
			result.ChangedFiles = append(result.ChangedFiles, path)
		} else {
			result.ChangedFilesTruncated = true
		}
	}
	switch report.Reason {
	case "partial_coverage", "baseline_partial_coverage_changed":
		result.Reason = "Couverture partielle bloquante : vérifiez les sources modifiées non couvertes ou les limites d’analyse."
	case "partial_coverage_advisory":
		result.Reason = "Couverture partielle préexistante, sans nouveau fichier modifié non couvert. Contrôle non certifiant."
	case "worktree_changed_during_review":
		result.Reason = "Le dossier a changé pendant le contrôle ; relancez après le lot de modifications."
	case "git_changes_unavailable", "repository_root_required":
		result.Reason = "Inventaire Git indisponible ; vérifiez la racine du dépôt et la référence approuvée."
	case "worktree_fingerprint_unavailable":
		result.Reason = "L’état du dossier ne peut pas être vérifié ; consultez le diagnostic CLI."
	default:
		if report.Reason != "" {
			result.Reason = "Analyse non établie ; consultez le contrôle détaillé."
		}
	}
	if b := report.Architecture; b != nil {
		v := quickArchitecture{Checked: b.CheckedFiles, Existing: b.ExistingCount, New: b.NewCount, ScopeStatus: b.Inventory.ScopeStatus, Actions: []reviewAction{}, ActionsOmitted: b.ActionsOmitted, Warnings: len(b.Warnings), Advisories: len(b.Advisories)}
		for _, action := range b.Actions {
			if len(v.Actions) >= maxReviewActions {
				v.ActionsOmitted++
				continue
			}
			title, correction := architecture.FrenchFinding(action.Code)
			v.Actions = append(v.Actions, reviewAction{Title: title, File: quickPath(action.File), Line: action.Line, Correction: correction})
		}
		result.Architecture = &v
	}
	writeReviewJSON(w, result)
}
