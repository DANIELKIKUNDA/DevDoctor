package studio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/audit"
)

type auditRequest struct {
	Kind   string          `json:"kind"`
	Policy json.RawMessage `json:"policy"`
}

// Static read-only operations only. Behavior replay requires explicit local owner
// approval and Docker isolation, and is deliberately never exposed over HTTP.
func (c *projectCatalog) staticAudit(w http.ResponseWriter, r *http.Request, id int, host string) {
	if !validStudioPost(r, host) {
		http.Error(w, "Requête non autorisée.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, audit.MaxPolicyBytes)
	var q auditRequest
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || (q.Kind != "routes" && q.Kind != "tenants" && q.Kind != "business") {
		http.Error(w, "Choisissez un audit statique et une configuration valide.", http.StatusBadRequest)
		return
	}
	if !c.mu.TryLock() {
		http.Error(w, "Un contrôle est déjà en cours ; réessayez.", http.StatusConflict)
		return
	}
	defer c.mu.Unlock()
	p := c.roots[id]
	if !p.valid() || !c.upgradeProvidersOutside() {
		http.Error(w, "Projet ou analyseur de confiance non vérifiable.", http.StatusConflict)
		return
	}
	// Portable compiler is optional, but if present it cannot be inside another
	// selected candidate checkout. It is independently hash-verified by routeaudit.
	if (q.Kind == "routes" || q.Kind == "business") && os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		if exe, e := os.Executable(); e == nil {
			candidate := filepath.Join(filepath.Dir(exe), "providers", "typescript.js")
			if _, e := os.Lstat(candidate); e == nil && !c.providerOutside(candidate) {
				http.Error(w, "Le fournisseur TypeScript doit rester hors de tous les projets.", http.StatusConflict)
				return
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	result, e := audit.Run(ctx, p.root, q.Kind, q.Policy)
	if ctx.Err() != nil {
		http.Error(w, "Analyse non terminée : délai dépassé ou interruption.", http.StatusRequestTimeout)
		return
	}
	if e != nil {
		http.Error(w, "Audit non établi : vérifiez les dossiers, les noms de tables et la configuration. Aucun résultat de conformité.", http.StatusBadRequest)
		return
	}
	if !p.valid() {
		http.Error(w, "Le dossier a changé pendant l’analyse.", http.StatusConflict)
		return
	}
	summary, e := audit.Summarize(q.Kind, result)
	if e != nil {
		http.Error(w, "Rapport non disponible.", http.StatusInternalServerError)
		return
	}
	writeReviewJSON(w, summary)
}
