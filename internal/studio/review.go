package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

const maxApprovedFile = 1 << 20
const maxReviewHistory = 8
const maxReviewActions = 40

type approval struct {
	Project string `json:"project"`
	Base    string `json:"base_commit"`
	Policy  string `json:"policy"`
	Digest  string `json:"policy_sha256"`
}

var commitPattern = regexp.MustCompile("^(?:[a-f0-9]{40}|[a-f0-9]{64})$")
var digestPattern = regexp.MustCompile("^[a-f0-9]{64}$")

// The owner chooses the trust file at launch, never through HTTP. All files
// must be outside every candidate checkout, including symlink destinations.
// SameFile ancestor checks also handle filesystem case/alias differences.
func (c *projectCatalog) externalPath(path string) bool {
	for _, p := range c.roots {
		for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
			info, e := os.Stat(dir)
			if e != nil || os.SameFile(info, p.info) {
				return false
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return true
}

func (c *projectCatalog) readExternal(path string) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, fmt.Errorf("absolute canonical approval path required")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, fmt.Errorf("approval path unavailable or linked")
	}
	if !c.externalPath(path) {
		return nil, fmt.Errorf("approval file inside candidate or unavailable")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxApprovedFile {
		return nil, fmt.Errorf("approval file not regular or too large")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		return nil, fmt.Errorf("approval file changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxApprovedFile+1))
	if err != nil || len(data) > maxApprovedFile {
		return nil, fmt.Errorf("approval file unreadable or too large")
	}
	return data, nil
}

func (c *projectCatalog) providerOutside(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	resolved, e := filepath.EvalSymlinks(path)
	return e == nil && c.externalPath(resolved)
}

func (c *projectCatalog) loadApprovals(manifest string) error {
	if manifest == "" {
		return nil
	}
	data, err := c.readExternal(manifest)
	if err != nil {
		return err
	}
	entries, err := decodeApprovals(data)
	if err != nil {
		return err
	}
	return c.applyApprovals(entries)
}

func decodeApprovals(data []byte) ([]approval, error) {
	var entries []approval
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF || len(entries) == 0 || len(entries) > maxStudioProjects {
		return nil, fmt.Errorf("invalid approval list")
	}
	return entries, nil
}

func (c *projectCatalog) applyApprovals(entries []approval) error {
	if len(entries) > len(c.roots) {
		return fmt.Errorf("invalid approval list")
	}
	pins := make(map[int]approval)
	for _, a := range entries {
		if !filepath.IsAbs(a.Project) || !commitPattern.MatchString(a.Base) || !digestPattern.MatchString(a.Digest) {
			return fmt.Errorf("invalid approval")
		}
		id := -1
		for i, p := range c.roots {
			if a.Project == p.root {
				id = i
				break
			}
		}
		if id < 0 {
			return fmt.Errorf("approval for unknown project")
		}
		if _, ok := pins[id]; ok {
			return fmt.Errorf("duplicate approval")
		}
		data, e := c.readExternal(a.Policy)
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != a.Digest {
			return fmt.Errorf("unverified approval policy")
		}
		pins[id] = a
	}
	c.approved = pins
	return nil
}

type reviewSummary struct {
	Time        string `json:"time"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	Base        string `json:"base_commit"`
	Digest      string `json:"policy_sha256"`
	Checked     int    `json:"checked_files"`
	Existing    int    `json:"existing_count"`
	New         int    `json:"new_count"`
	Resolved    int    `json:"resolved_count"`
	ScopeStatus string `json:"scope_status,omitempty"`
	ElapsedMS   int64  `json:"elapsed_ms,omitempty"`
}
type reviewAction struct {
	Title      string `json:"title"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Correction string `json:"correction"`
}
type reviewResult struct {
	reviewSummary
	Actions       []reviewAction                    `json:"actions"`
	Truncated     bool                              `json:"truncated"`
	Inventory     *architecture.SourceInventory     `json:"inventory,omitempty"`
	Advisories    []architecture.ComparisonAdvisory `json:"advisories,omitempty"`
	Coverage      *architecture.CoverageDiagnostics `json:"coverage_diagnostics,omitempty"`
	Warnings      []reviewAction                    `json:"warnings,omitempty"`
	WarningsTotal int                               `json:"warnings_total,omitempty"`
}
type reviewState struct {
	Approved bool            `json:"approved"`
	Base     string          `json:"base_commit,omitempty"`
	Digest   string          `json:"policy_sha256,omitempty"`
	History  []reviewSummary `json:"history"`
	Latest   *reviewResult   `json:"latest,omitempty"`
}

func (c *projectCatalog) review(w http.ResponseWriter, r *http.Request, id int, host, path string) {
	if path == "review" {
		if !validStudioPost(r, host) {
			http.Error(w, "Forbidden", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256)
		var input struct {
			Confirm bool `json:"confirm"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || !input.Confirm {
			http.Error(w, "Confirmation explicite requise", 400)
			return
		}
	} else if r.Method != "GET" {
		http.Error(w, "Méthode non autorisée", 405)
		return
	}
	c.stateMu.Lock()
	a, ok := c.approved[id]
	if path == "review-state" {
		defer c.stateMu.Unlock()
		s := reviewState{Approved: ok, History: c.history[id], Latest: c.latest[id]}
		if ok {
			s.Base, s.Digest = a.Base, a.Digest
		}
		writeReviewJSON(w, s)
		return
	}
	c.stateMu.Unlock()
	// Shared with inventory: never overlap resource-heavy operations.
	if !c.mu.TryLock() {
		http.Error(w, "Un contrôle ou inventaire est déjà en cours ; réessayez.", 409)
		return
	}
	defer c.mu.Unlock()
	if !ok {
		http.Error(w, "Aucune référence et politique approuvées pour ce projet.", 409)
		return
	}
	result := reviewResult{reviewSummary: reviewSummary{Time: time.Now().UTC().Format(time.RFC3339), Status: "error", Message: "Contrôle non terminé : livraison bloquée.", Base: a.Base, Digest: a.Digest}, Actions: []reviewAction{}}
	// Reload and verify pinned policy each time; do not derive a new base or
	// accept anything from the candidate's current configuration.
	p := c.roots[id]
	data, e := c.readExternal(a.Policy)
	if !p.valid() {
		result.Message = "Dossier changé ou indisponible ; redémarrez le Studio."
	} else if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != a.Digest {
		result.Message = "La politique approuvée ne correspond plus à son empreinte ou est indisponible."
	} else if provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE"); provider != "" && !c.providerOutside(provider) {
		result.Message = "Le fournisseur TypeScript doit être installé hors de tous les projets sélectionnés."
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		started := time.Now()
		d, e := architecture.PinnedDelta(ctx, p.root, a.Base, data, a.Digest)
		result.ElapsedMS = time.Since(started).Milliseconds()
		if e != nil {
			result.Coverage = architecture.DeltaDiagnostic(e).Coverage
		}
		if ctx.Err() != nil {
			result.Message = "Délai maximal dépassé ou contrôle interrompu : livraison bloquée."
		} else if e != nil {
			diagnostic := architecture.DeltaDiagnostic(e)
			switch diagnostic.Code {
			case "ARCH_BASE_UNAVAILABLE", "ARCH_BASE_NOT_ANCESTOR", "ARCH_GIT_ROOT_UNAVAILABLE", "ARCH_PROJECT_NOT_GIT_ROOT":
				result.Message = "La référence Git approuvée ne peut pas être vérifiée. Vérifiez le dépôt et son historique."
			case "ARCH_PYTHON_PROVIDER_UNAVAILABLE":
				result.Message = "Python 3 utilisable est introuvable. Vérifiez son installation."
			case "ARCH_TYPESCRIPT_PROVIDER", "ARCH_TYPESCRIPT_PROVIDER_UNAVAILABLE":
				result.Message = "Le fournisseur TypeScript approuvé est indisponible."
			case "ARCH_COVERAGE_UNCLASSIFIED":
				result.Message = "Contrôle non terminé : des fichiers du périmètre strict ne sont pas classés dans la référence approuvée."
			case "ARCH_POLICY_INVALID", "ARCH_POLICY_COVERAGE_REQUIRED":
				result.Message = "La politique approuvée est invalide ou ne garantit pas la couverture attendue."
			default:
				result.Message = "L’analyse n’a pas pu aboutir. Vérifiez les sources et l’environnement avec le rapport CLI."
			}
			if regexp.MustCompile("^ARCH_[A-Z0-9_]{1,60}$").MatchString(diagnostic.Code) {
				result.Message += " (" + diagnostic.Code + ")"
			}
		}
		cancel()
		// Confirm that neither the approved file nor project identity changed.
		after, readErr := c.readExternal(a.Policy)
		if e == nil && p.valid() && readErr == nil && fmt.Sprintf("%x", sha256.Sum256(after)) == a.Digest {
			b := architecture.Brief(d)
			result.Checked, result.Existing, result.New, result.Resolved = b.CheckedFiles, b.ExistingCount, b.NewCount, b.ResolvedCount
			result.Status = "pass"
			result.Inventory = &d.Current.Inventory
			result.ScopeStatus = d.Current.Inventory.ScopeStatus
			result.Advisories = d.Advisories
			result.Coverage = d.Coverage
			result.WarningsTotal = len(b.Warnings)
			for _, warning := range b.Warnings {
				if len(result.Warnings) >= maxReviewActions {
					break
				}
				title, advice := architecture.FrenchFinding(warning.Code)
				file := warning.File
				if filepath.IsAbs(file) || strings.Contains(file, "../") || strings.Contains(file, "..\\") || len(file) > 500 {
					file = ""
				}
				result.Warnings = append(result.Warnings, reviewAction{Title: title, File: file, Line: warning.Line, Correction: advice})
			}
			result.Message = "Aucune nouvelle violation détectée."
			if result.ScopeStatus == "partial" {
				result.Message = "Aucune nouvelle violation dans le périmètre analysé. Couverture partielle : examinez les fichiers non contrôlés."
			}
			if b.NewCount == 0 {
				for _, advisory := range d.Advisories {
					if advisory.Code == "ARCH_SAME_SOURCE" {
						result.Message += " Référence identique : aucun nouveau code comparé."
					}
				}
			}
			if b.NewCount > 0 {
				result.Status = "failed"
				result.Message = "Livraison bloquée : corrigez les nouvelles violations."
			}
			for _, action := range b.Actions {
				if result.Coverage != nil && action.Code == "ARCH_COVERAGE_UNCLASSIFIED" {
					continue
				}
				if len(result.Actions) >= maxReviewActions {
					result.Truncated = true
					break
				}
				title, correction := architecture.FrenchFinding(action.Code)
				// Paths from the analyzer must be relative; do not expose
				// machine paths or raw import specifiers/source strings.
				file := action.File
				if filepath.IsAbs(file) || strings.Contains(file, "../") || strings.Contains(file, "..\\") || len(file) > 500 {
					file = ""
				}
				result.Actions = append(result.Actions, reviewAction{Title: title, File: file, Line: action.Line, Correction: correction})
			}
		}
	}
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if c.history == nil {
		c.history = make(map[int][]reviewSummary)
		c.latest = make(map[int]*reviewResult)
	}
	h := append([]reviewSummary{result.reviewSummary}, c.history[id]...)
	if len(h) > maxReviewHistory {
		h = h[:maxReviewHistory]
	}
	c.history[id] = h
	c.latest[id] = &result
	writeReviewJSON(w, result)
}
func writeReviewJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
