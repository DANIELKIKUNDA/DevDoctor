package studio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func independentTools(root string, names ...string) bool {
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil || !filepath.IsAbs(path) {
			return false
		}
		rel, err := filepath.Rel(root, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return false
		}
	}
	return true
}

// This is a separate, provisional check. It accepts no project path, policy
// bytes, executable, reference or approval, and never updates review history.
func (c *projectCatalog) trial(w http.ResponseWriter, r *http.Request, id int, host string) {
	if !validStudioPost(r, host) {
		http.Error(w, "Forbidden", 403)
		return
	}
	var request struct {
		Proposal Proposal `json:"proposal"`
		Digest   string   `json:"policy_sha256"`
	}
	en := r.Header.Get("X-DevDoctor-Language") == "en"
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&request) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, localized(en, "Demande invalide.", "Invalid request."), 400)
		return
	}
	if !c.mu.TryLock() {
		http.Error(w, localized(en, "Contrôle en cours.", "Check in progress."), 409)
		return
	}
	defer c.mu.Unlock()
	project := c.roots[id]
	stale := func() {
		http.Error(w, localized(en, "Projet ou proposition modifié. Actualisez et recommencez.", "Project or proposal changed. Refresh and retry."), 409)
	}
	if !project.valid() {
		stale()
		return
	}
	s, err := Scan(project.root)
	if err != nil || s.root != project.root || !project.valid() {
		stale()
		return
	}
	preview, err := s.Propose(request.Proposal)
	if err != nil || preview.SHA256 != request.Digest {
		stale()
		return
	}
	p, err := config.ParseArchitecturePolicy([]byte(preview.YAML))
	if err != nil || !p.RequireCoverage {
		stale()
		return
	}
	if !independentTools(project.root, "python", "python3", "node") || (p.TypeScriptAST && !s.ASTReady) {
		http.Error(w, localized(en, "Vérifiez les outils de confiance hors du projet et le fournisseur TypeScript.", "Check trusted tools outside the project and the TypeScript provider."), 409)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 85*time.Second)
	defer cancel()
	report, evidence, err := architecture.TrialWithEvidence(ctx, project.root, p)
	if err != nil || ctx.Err() != nil || !project.valid() {
		http.Error(w, localized(en, "Analyse incomplète. Vérifiez les sources, les outils et le délai, puis réessayez.", "Incomplete analysis. Check sources, tools and time limits, then retry."), 409)
		return
	}
	findings := report.Findings
	if len(findings) > 50 {
		findings = findings[:50]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"provisional": true, "analysis": evidence, "inventory": report.Inventory.CountsOnly(), "violations": report.Violations,
		"findings": findings, "total": len(report.Findings), "policy_sha256": preview.SHA256,
	})
}
