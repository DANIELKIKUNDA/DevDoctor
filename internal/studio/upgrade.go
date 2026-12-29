package studio

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

// New policy proposals are not approvals. The original manifest, policy,
// base commit and active review state are never altered by these methods.
func (c *projectCatalog) upgradeProvidersOutside() bool {
	// Business and tenant audits may try a later PATH entry after a fake
	// Python launcher. Check all absolute candidates against every selected
	// project before any analyzer can probe a candidate-controlled binary.
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python3.exe", "python.exe"}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, name := range names {
			path := filepath.Join(dir, name)
			// Windows Store execution aliases may be reparse points that
			// cannot even be opened by Lstat. The shared audit provider
			// intentionally never probes them; still reject a readable
			// alias directory owned by a selected candidate.
			if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(dir), "WindowsApps") {
				if _, err := os.Stat(dir); err == nil && !c.externalPath(path) {
					return false
				}
				continue
			}
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return false
			}
			if !c.externalPath(path) {
				return false
			}
			if resolved, e := filepath.EvalSymlinks(path); e == nil && !c.externalPath(resolved) {
				return false
			}
		}
	}
	if executable, e := exec.LookPath("node"); e == nil && !c.providerOutside(executable) {
		return false
	}
	provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")
	return provider == "" || c.providerOutside(provider)
}

func (c *projectCatalog) buildUpgrade(ctx context.Context, id int, a approval) (architecture.PolicyUpgradePreview, error) {
	p := c.roots[id]
	data, e := c.readExternal(a.Policy)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != a.Digest || !p.valid() {
		return architecture.PolicyUpgradePreview{}, fmt.Errorf("politique ou projet approuvé non vérifiable")
	}
	if !c.upgradeProvidersOutside() {
		return architecture.PolicyUpgradePreview{}, fmt.Errorf("fournisseur d’analyse dans un dépôt candidat")
	}
	preview, e := architecture.BuildPolicyUpgrade(ctx, p.root, data, a.Digest)
	if e != nil {
		return preview, e
	}
	after, e := c.readExternal(a.Policy)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(after)) != a.Digest || !p.valid() {
		return architecture.PolicyUpgradePreview{}, fmt.Errorf("politique ou projet changé pendant la proposition")
	}
	return preview, nil
}

func (c *projectCatalog) checkNewProposal(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path ||
		(!strings.EqualFold(filepath.Ext(path), ".yaml") && !strings.EqualFold(filepath.Ext(path), ".yml")) ||
		(runtime.GOOS == "windows" && strings.Contains(strings.TrimPrefix(path, filepath.VolumeName(path)), ":")) {
		return fmt.Errorf("chemin YAML absolu canonique requis")
	}
	parent := filepath.Dir(path)
	canonical, e := filepath.EvalSymlinks(parent)
	if e != nil || canonical != parent || !c.externalPath(path) {
		return fmt.Errorf("le dossier de proposition doit être existant, canonique et hors de tous les projets")
	}
	if info, e := os.Stat(parent); e != nil || !info.IsDir() {
		return fmt.Errorf("dossier de proposition invalide")
	}
	if _, e = os.Lstat(path); !os.IsNotExist(e) {
		return fmt.Errorf("fichier existant ou inaccessible : aucun écrasement")
	}
	return nil
}
func (c *projectCatalog) saveUpgrade(path string, preview architecture.PolicyUpgradePreview) (architecture.PolicyUpgradePreview, error) {
	if len(preview.Changes) == 0 {
		return preview, fmt.Errorf("aucune modification de politique proposée")
	}
	if e := c.checkNewProposal(path); e != nil {
		return preview, e
	}
	data := []byte(preview.YAML)
	if fmt.Sprintf("%x", sha256.Sum256(data)) != preview.ProposalSHA256 {
		return preview, fmt.Errorf("empreinte de proposition invalide")
	}
	created, e := writeNewFile(path, data)
	if e != nil {
		if created {
			_ = os.Remove(path)
		}
		return preview, e
	}
	actual, e := c.readExternal(path)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(actual)) != preview.ProposalSHA256 {
		return preview, fmt.Errorf("nouveau fichier non vérifiable après écriture")
	}
	preview.SavedPath = path
	return preview, nil
}

// ProposeApprovedPolicyUpgrade is the CLI entry point. The owner explicitly
// supplies the existing manifest and its digest, plus a new external YAML
// destination. No project, policy or manifest path is accepted from an agent
// inside the currently analyzed repository.
func ProposeApprovedPolicyUpgrade(ctx context.Context, project, manifest, digest, output string) (architecture.PolicyUpgradePreview, error) {
	c, e := loadPinnedCatalog(manifest, digest)
	if e != nil {
		return architecture.PolicyUpgradePreview{}, e
	}
	selected, e := newCatalog([]string{project})
	if e != nil {
		return architecture.PolicyUpgradePreview{}, e
	}
	id := -1
	for i, p := range c.roots {
		if os.SameFile(p.info, selected.roots[0].info) && p.valid() {
			id = i
			break
		}
	}
	if id < 0 {
		return architecture.PolicyUpgradePreview{}, fmt.Errorf("projet non approuvé")
	}
	if e = c.checkNewProposal(output); e != nil {
		return architecture.PolicyUpgradePreview{}, e
	}
	preview, e := c.buildUpgrade(ctx, id, c.approved[id])
	if e != nil {
		return preview, e
	}
	verified, e := loadPinnedCatalog(manifest, digest)
	if e != nil || !sameCatalogRoots(c, verified) {
		return preview, fmt.Errorf("approbation d’origine modifiée")
	}
	return c.saveUpgrade(output, preview)
}

func (c *projectCatalog) policyUpgrade(w http.ResponseWriter, r *http.Request, id int, host, endpoint string) {
	if !validStudioPost(r, host) {
		http.Error(w, "Forbidden", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	var input struct {
		Confirm     bool   `json:"confirm"`
		ProposalSHA string `json:"proposal_sha256,omitempty"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || !input.Confirm {
		http.Error(w, "Confirmation explicite requise", 400)
		return
	}
	if !c.mu.TryLock() {
		http.Error(w, "Un contrôle ou une proposition est déjà en cours.", 409)
		return
	}
	defer c.mu.Unlock()
	c.stateMu.Lock()
	a, ok := c.approved[id]
	old := c.upgradeProposals[id]
	c.stateMu.Unlock()
	if !ok {
		http.Error(w, "Aucune politique approuvée.", 409)
		return
	}
	if endpoint == "policy-upgrade-preview" {
		c.stateMu.Lock()
		delete(c.upgradeProposals, id)
		c.stateMu.Unlock()
		if input.ProposalSHA != "" {
			http.Error(w, "Empreinte imprévue.", 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		result, e := c.buildUpgrade(ctx, id, a)
		if e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		c.stateMu.Lock()
		if c.upgradeProposals == nil {
			c.upgradeProposals = map[int]architecture.PolicyUpgradePreview{}
		}
		c.upgradeProposals[id] = result
		c.stateMu.Unlock()
		writeReviewJSON(w, struct {
			architecture.PolicyUpgradePreview
			CanSave bool `json:"can_save"`
		}{result, c.graphical != nil})
		return
	}
	if c.graphical == nil || c.graphical.confirm == nil {
		http.Error(w, "Enregistrement réservé au lanceur graphique ; la commande propose-upgrade est également disponible.", 403)
		return
	}
	if !digestPattern.MatchString(input.ProposalSHA) || old.ProposalSHA256 != input.ProposalSHA || old.ApprovedSHA256 != a.Digest || len(old.Changes) == 0 {
		http.Error(w, "Générez et relisez d’abord une nouvelle proposition.", 409)
		return
	}
	verify := func() bool {
		data, e := c.readExternal(a.Policy)
		return e == nil && fmt.Sprintf("%x", sha256.Sum256(data)) == a.Digest && c.roots[id].valid()
	}
	if !verify() {
		http.Error(w, "Politique d'origine modifiée.", 409)
		return
	}
	confirmed, e := c.graphical.confirm(r.Context(), fmt.Sprintf(localized(r.Header.Get("X-DevDoctor-Language") == "en", "Enregistrer cette PROPOSITION non approuvée hors du projet ?\n\nProjet : %s\nAncienne politique : %s\nProposition : %s\n%d modification(s) de règle.\n\nAucun commit ni aucune règle active ne seront remplacés. Vous devrez approuver cette proposition séparément.", "Save this UNAPPROVED proposal outside the project?\n\nProject · %s\nPrevious policy · %s\nProposal · %s\nRule changes · %d\n\nNo commit or active rule will be replaced. Approve separately."), displayPlain(c.roots[id].root, 800), a.Digest, old.ProposalSHA256, len(old.Changes)))
	if e != nil || !confirmed || r.Context().Err() != nil {
		http.Error(w, "Enregistrement annulé ; aucun fichier créé.", 409)
		return
	}
	if !verify() {
		http.Error(w, "Politique d'origine modifiée depuis la confirmation.", 409)
		return
	}
	store, e := c.graphicalStore()
	if e != nil {
		http.Error(w, "Dossier privé de configuration indisponible.", 409)
		return
	}
	dir, e := os.MkdirTemp(store, "proposal-")
	if e != nil {
		http.Error(w, "Impossible de créer un nouveau dossier de proposition.", 409)
		return
	}
	result, e := c.saveUpgrade(filepath.Join(dir, "architecture-proposition.yaml"), old)
	if e != nil {
		_ = os.Remove(dir)
		http.Error(w, e.Error(), 409)
		return
	}
	writeReviewJSON(w, result)
}
