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
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// graphicalOwner is installed only by the native desktop entry point, never
// by the ordinary studio/studio-open commands or an environment variable.
// The callback is an OS modal confirmation, with a test double only in Go tests.
type graphicalOwner struct {
	storeBase string
	confirm   func(context.Context, string) (bool, error)
	saved     map[int]desktopApproval
}

type desktopApproval struct {
	Manifest string `json:"manifest,omitempty"`
	Digest   string `json:"manifest_sha256,omitempty"`
	Command  string `json:"command,omitempty"`
}

type commitCandidate struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
}

type graphicalState struct {
	Enabled    bool              `json:"enabled"`
	Approved   bool              `json:"approved"`
	Candidates []commitCandidate `json:"candidates"`
	Warning    string            `json:"warning,omitempty"`
	desktopApproval
}

type approvalRequest struct {
	Proposal Proposal `json:"proposal"`
	Digest   string   `json:"policy_sha256"`
	Base     string   `json:"base_commit"`
	Confirm  bool     `json:"confirm"`
}

func (c *projectCatalog) graphicalApproval(w http.ResponseWriter, r *http.Request, id int, host, endpoint string) {
	if endpoint == "approval-state" {
		if r.Method != http.MethodGet {
			http.Error(w, "Méthode non autorisée", http.StatusMethodNotAllowed)
			return
		}
		c.stateMu.Lock()
		_, approved := c.approved[id]
		state := graphicalState{Enabled: c.graphical != nil, Approved: approved, Candidates: []commitCandidate{}}
		if c.graphical != nil {
			state.desktopApproval = c.graphical.saved[id]
		}
		c.stateMu.Unlock()
		if state.Enabled && !approved {
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			defer cancel()
			candidates, e := c.recentCommits(ctx, id)
			if e != nil {
				state.Warning = "Historique Git indisponible : vérifiez le projet et Git."
			} else {
				state.Candidates = candidates
			}
		}
		writeReviewJSON(w, state)
		return
	}
	if c.graphical == nil || !validStudioPost(r, host) {
		http.Error(w, "Approbation réservée au Studio ouvert depuis le lanceur natif.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var req approvalRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if e := dec.Decode(&req); e != nil || dec.Decode(new(any)) != io.EOF ||
		!req.Confirm || !commitPattern.MatchString(req.Base) || !digestPattern.MatchString(req.Digest) {
		http.Error(w, "Proposition, empreinte, commit entier et confirmation explicite requis.", http.StatusBadRequest)
		return
	}

	// Serialize with inventory/review; a second browser tab cannot replace
	// the first approval, and the native dialog never runs concurrently.
	if !c.mu.TryLock() {
		http.Error(w, "Un contrôle ou une approbation est déjà en cours.", http.StatusConflict)
		return
	}
	defer c.mu.Unlock()
	c.stateMu.Lock()
	_, already := c.approved[id]
	c.stateMu.Unlock()
	if already {
		http.Error(w, "Référence déjà approuvée. Aucun remplacement automatique.", http.StatusConflict)
		return
	}

	project := c.roots[id]
	if !project.valid() || !c.trustedGitAvailable() {
		http.Error(w, "Projet ou installation Git non vérifiable.", http.StatusConflict)
		return
	}
	s, e := Scan(project.root)
	if e != nil || !project.valid() || s.root != project.root {
		http.Error(w, "Inventaire indisponible ; recommencez.", http.StatusConflict)
		return
	}
	preview, e := s.Propose(req.Proposal)
	if e != nil || preview.SHA256 != req.Digest {
		http.Error(w, "Proposition modifiée ou invalide ; générez et relisez une nouvelle proposition.", http.StatusConflict)
		return
	}
	policy := []byte(preview.YAML)
	pol, e := config.ParseArchitecturePolicy(policy)
	if e != nil || !pol.RequireCoverage || fmt.Sprintf("%x", sha256.Sum256(policy)) != req.Digest {
		http.Error(w, "Politique d’architecture non vérifiable.", http.StatusConflict)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	e = architecture.ValidateReference(ctx, project.root, req.Base)
	cancel()
	if e != nil {
		http.Error(w, "La référence doit être un commit complet, présent dans l’historique de ce projet et ancêtre de HEAD.", http.StatusBadRequest)
		return
	}
	if c.graphical.confirm == nil {
		http.Error(w, "Confirmation native indisponible.", http.StatusConflict)
		return
	}

	recap := fmt.Sprintf(localized(r.Header.Get("X-DevDoctor-Language") == "en", "Enregistrer une NOUVELLE configuration approuvée ?\n\nProjet : %s\nCommit choisi : %s\nSHA-256 de la politique : %s\nFichiers classés : %d ; non classés : %d ; explicitement exclus : %d\n\nLes fichiers seront conservés hors du projet. Aucun code ne sera modifié.\nCette comparaison statique ne certifie pas le métier. Ne changez jamais les références pour masquer des erreurs.", "Save a NEW approved configuration?\n\nProject · %s\nSelected commit · %s\nPolicy SHA-256 · %s\nClassified files · %d / unclassified · %d / explicitly excluded · %d\n\nFiles will be saved outside the project. Source code will not change. Static analysis cannot certify behavior. Never change a baseline to hide errors."),
		displayPlain(project.root, 1024), req.Base, req.Digest, preview.Classified, preview.Unclassified, preview.Excluded)
	recap += fmt.Sprintf(localized(r.Header.Get("X-DevDoctor-Language") == "en", "\nSources repérées · %d / sans analyseur · %d", "\nRecognized sources · %d / unsupported · %d"), s.Coverage.SourceFiles, s.Coverage.UnsupportedFiles)
	accepted, e := c.graphical.confirm(r.Context(), recap)
	if e != nil || !accepted || r.Context().Err() != nil {
		http.Error(w, "Approbation annulée ; aucun fichier créé.", http.StatusConflict)
		return
	}
	// Revalidate both project identity and base after the user has accepted
	// (they may have switched Git branches while reading the native dialog).
	ctx, cancel = context.WithTimeout(r.Context(), 15*time.Second)
	e = architecture.ValidateReference(ctx, project.root, req.Base)
	cancel()
	if e != nil || !project.valid() || !c.trustedGitAvailable() {
		http.Error(w, "Projet ou référence modifiée depuis la confirmation ; recommencez.", http.StatusConflict)
		return
	}
	// Do not accept a changed inventory/preview after owner confirmation.
	fresh, e := Scan(project.root)
	if e != nil {
		http.Error(w, "Inventaire modifié ou indisponible ; recommencez.", http.StatusConflict)
		return
	}
	freshPreview, e := fresh.Propose(req.Proposal)
	if e != nil || freshPreview.SHA256 != req.Digest || freshPreview.Classified != preview.Classified || freshPreview.Unclassified != preview.Unclassified || freshPreview.Excluded != preview.Excluded || !slices.Equal(freshPreview.ExcludedPaths, preview.ExcludedPaths) || !slices.Equal(freshPreview.UnclassifiedPaths, preview.UnclassifiedPaths) || !slices.Equal(fresh.files, s.files) || !slices.Equal(fresh.Coverage.UnsupportedPaths, s.Coverage.UnsupportedPaths) || !slices.Equal(fresh.Coverage.ExcludedPaths, s.Coverage.ExcludedPaths) {
		http.Error(w, "Périmètre modifié depuis la confirmation ; recommencez.", http.StatusConflict)
		return
	}
	if r.Context().Err() != nil {
		http.Error(w, "Approbation annulée ; aucun fichier créé.", http.StatusConflict)
		return
	}
	a, saved, e := c.saveGraphical(project.root, req.Base, policy)
	if e != nil {
		http.Error(w, "Impossible d’enregistrer la nouvelle approbation hors du projet.", http.StatusConflict)
		return
	}
	c.cachedID, c.cached = id, fresh
	c.stateMu.Lock()
	if c.approved == nil {
		c.approved = map[int]approval{}
	}
	if c.graphical.saved == nil {
		c.graphical.saved = map[int]desktopApproval{}
	}
	c.approved[id] = a
	c.graphical.saved[id] = saved
	c.stateMu.Unlock()
	writeReviewJSON(w, graphicalState{Enabled: true, Approved: true, Candidates: []commitCandidate{}, desktopApproval: saved})
}

// Reject Git binaries from the selected project(s), including symlink targets.
// No repository-controlled command is used to enumerate or validate references.
func (c *projectCatalog) trustedGitAvailable() bool {
	git, e := exec.LookPath("git")
	if e != nil || !filepath.IsAbs(git) {
		return false
	}
	git, e = filepath.EvalSymlinks(git)
	return e == nil && c.externalPath(git)
}

func (c *projectCatalog) recentCommits(ctx context.Context, id int) ([]commitCandidate, error) {
	project := c.roots[id]
	if !project.valid() || !c.trustedGitAvailable() {
		return nil, fmt.Errorf("invalid Git root")
	}
	cmd := exec.CommandContext(ctx, "git", "--no-pager", "-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "log", "-n", "20", "--no-show-signature", "--format=%H%x00%s", "HEAD", "--")
	cmd.Dir = project.root
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	// Limit maliciously long Git subjects without unbounded buffering.
	data, e := io.ReadAll(io.LimitReader(pipe, 128<<10))
	if e != nil || len(data) == 128<<10 {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("historique trop volumineux")
	}
	if e = cmd.Wait(); e != nil || !project.valid() {
		return nil, fmt.Errorf("historique Git indisponible")
	}
	var candidates []commitCandidate
	for _, line := range strings.Split(string(data), "\n") {
		hash, subject, ok := strings.Cut(line, "\x00")
		if ok && commitPattern.MatchString(hash) {
			candidates = append(candidates, commitCandidate{hash, displayPlain(subject, 160)})
		}
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("historique Git vide")
	}
	// Never list commits from a parent repository when the chosen path is
	// just a subdirectory. The validator also checks reference ancestry.
	if e = architecture.ValidateReference(ctx, project.root, candidates[0].Commit); e != nil {
		return nil, e
	}
	return candidates, nil
}

func displayPlain(s string, limit int) string {
	var b strings.Builder
	for _, ch := range s {
		if unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) {
			continue
		}
		if b.Len()+len(string(ch)) > limit {
			break
		}
		b.WriteRune(ch)
	}
	return b.String()
}

const desktopStoreName = "V1-Approvals"

// The only writable destination is a fixed application-owned path, created
// under the existing OS per-user config directory, outside every candidate.
// No HTTP parameter supplies a destination or names an existing policy file.
func (c *projectCatalog) graphicalStore() (string, error) {
	base := c.graphical.storeBase
	canonical, e := filepath.EvalSymlinks(base)
	if e != nil || !filepath.IsAbs(base) || canonical != base {
		return "", fmt.Errorf("invalid user configuration directory")
	}
	if !c.externalPath(filepath.Join(base, "unused")) {
		return "", fmt.Errorf("configuration directory inside project")
	}
	for _, part := range []string{"VolcanoTech", "DevDoctor", desktopStoreName} {
		base = filepath.Join(base, part)
		if !c.externalPath(base) {
			return "", fmt.Errorf("configuration directory inside project")
		}
		if e := os.Mkdir(base, 0700); e != nil && !os.IsExist(e) {
			return "", e
		}
		info, e := os.Lstat(base)
		actual, resolveErr := filepath.EvalSymlinks(base)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || resolveErr != nil || actual != base ||
			!c.externalPath(filepath.Join(base, "unused")) {
			return "", fmt.Errorf("configuration directory linked or not external")
		}
	}
	return base, nil
}

func (c *projectCatalog) saveGraphical(project, base string, policy []byte) (approval, desktopApproval, error) {
	store, e := c.graphicalStore()
	if e != nil {
		return approval{}, desktopApproval{}, e
	}
	folder, e := os.MkdirTemp(store, "approval-")
	if e != nil {
		return approval{}, desktopApproval{}, e
	}
	policyPath := filepath.Join(folder, "architecture.yaml")
	manifest := ""
	complete := false
	policyCreated, manifestCreated := false, false
	defer func() {
		if !complete {
			if manifestCreated {
				_ = os.Remove(manifest)
			}
			if policyCreated {
				_ = os.Remove(policyPath)
			}
			_ = os.Remove(folder) // only the exact new directory, never RemoveAll
		}
	}()
	actual, e := filepath.EvalSymlinks(folder)
	if e != nil || actual != folder || !c.externalPath(policyPath) {
		return approval{}, desktopApproval{}, fmt.Errorf("invalid private directory")
	}
	if policyCreated, e = writeNewFile(policyPath, policy); e != nil {
		return approval{}, desktopApproval{}, e
	}
	a := approval{Project: project, Base: base, Policy: policyPath, Digest: fmt.Sprintf("%x", sha256.Sum256(policy))}
	data, e := json.MarshalIndent([]approval{a}, "", "  ")
	if e != nil {
		return approval{}, desktopApproval{}, e
	}
	data = append(data, '\n')
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	manifest = filepath.Join(folder, "approval-"+digest+".json")
	if e = c.checkNewManifest(manifest); e != nil {
		return approval{}, desktopApproval{}, e
	}
	if manifestCreated, e = writeNewFile(manifest, data); e != nil {
		return approval{}, desktopApproval{}, e
	}
	// Independently verify the saved manifest, policy and external paths.
	verify, e := loadPinnedCatalog(manifest, digest)
	if e != nil || len(verify.approved) != 1 || verify.approved[0] != a {
		return approval{}, desktopApproval{}, fmt.Errorf("configuration non vérifiable après écriture")
	}
	complete = true
	return a, commandForApproval(project, manifest, digest), nil
}

func writeNewFile(path string, data []byte) (bool, error) {
	if len(data) == 0 || len(data) > maxApprovedFile {
		return false, fmt.Errorf("configuration invalide")
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return false, e
	}
	n, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if n != len(data) || writeErr != nil || syncErr != nil || closeErr != nil {
		return true, fmt.Errorf("écriture incomplète")
	}
	return true, nil
}

func commandForApproval(project, manifest, digest string) desktopApproval {
	return desktopApproval{
		Manifest: manifest, Digest: digest,
		Command: fmt.Sprintf("%s --project %s --format agent-json architecture review-approved %s %s",
			binaryExample(), quoteShell(project), quoteShell(manifest), digest),
	}
}

// Reopening uses the full content digest encoded in the immutable filename.
// The native owner still selects and reviews the stored pins. Keep a copy of
// that digest outside a candidate; a same-account process that can replace ALL
// trusted files can also manufacture a new file name. This is not a signature.
func reopenGraphical(manifest string) (*projectCatalog, string, error) {
	name := filepath.Base(manifest)
	digest := strings.TrimSuffix(strings.TrimPrefix(name, "approval-"), ".json")
	if name != "approval-"+digest+".json" || !digestPattern.MatchString(digest) {
		return nil, "", fmt.Errorf("sélectionnez un fichier d’approbation créé par le lanceur Studio")
	}
	c, e := loadPinnedCatalog(manifest, digest)
	if e != nil {
		return nil, "", e
	}
	if len(c.roots) != 1 {
		return nil, "", fmt.Errorf("configuration graphique non valide")
	}
	return c, digest, nil
}
