package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// legacyLoader retains the single manifest path selected by the native file
// picker. No HTTP parameter supplies a path. The original terminal-created
// manifest is never rewritten or migrated to a new base.
type legacyLoader struct {
	manifest, storeBase string
	confirm             func(context.Context, string) (bool, error)
	mu                  sync.Mutex
	stateMu             sync.RWMutex
	catalog             *projectCatalog
}

// Only manifests in the canonical managed layout use the short reopen flow.
// A relocated or RC1 file requires an independently supplied digest.
func isManagedApproval(manifest, store string) bool {
	m, e := filepath.EvalSymlinks(manifest)
	s, se := filepath.EvalSymlinks(store)
	if e != nil || se != nil || m != manifest || s != store {
		return false
	}
	rel, e := filepath.Rel(store, manifest)
	if e != nil || filepath.IsAbs(rel) {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "approval-") {
		return false
	}
	name := parts[1]
	digest := strings.TrimSuffix(strings.TrimPrefix(name, "approval-"), ".json")
	return name == "approval-"+digest+".json" && digestPattern.MatchString(digest)
}

func sameCatalogRoots(before, after *projectCatalog) bool {
	if before == nil || after == nil || len(before.roots) != len(after.roots) {
		return false
	}
	for i, p := range before.roots {
		if p.root != after.roots[i].root || !p.valid() || !after.roots[i].valid() || !os.SameFile(p.info, after.roots[i].info) {
			return false
		}
	}
	return true
}

func bindDesktopApprovals(c *projectCatalog, manifest, digest, store string, confirm func(context.Context, string) (bool, error)) {
	saved := make(map[int]desktopApproval)
	for i, a := range c.approved {
		saved[i] = commandForApproval(a.Project, manifest, digest)
	}
	c.graphical = &graphicalOwner{storeBase: store, confirm: confirm, saved: saved}
}

func (l *legacyLoader) handler(host, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setStudioHeaders(w)
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		l.stateMu.RLock()
		catalog := l.catalog
		l.stateMu.RUnlock()
		if catalog != nil {
			catalog.handler(host, prefix).ServeHTTP(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if path == "open-legacy" {
			l.open(w, r, host)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "Méthode non autorisée", http.StatusMethodNotAllowed)
			return
		}
		var mime string
		switch path {
		case "":
			path, mime = "legacy.html", "text/html; charset=utf-8"
		case "legacy.js", "i18n.js":
			mime = "text/javascript; charset=utf-8"
		case "style.css":
			mime = "text/css; charset=utf-8"
		case "archivo.woff2", "icon.svg":
			brandAsset(w, path)
			return
		default:
			http.NotFound(w, r)
			return
		}
		data, e := assets.ReadFile(path)
		if e != nil {
			http.Error(w, "Interface indisponible", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", mime)
		_, _ = w.Write(data)
	})
}

func (l *legacyLoader) open(w http.ResponseWriter, r *http.Request, host string) {
	if !validStudioPost(r, host) || l.confirm == nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256)
	var input struct {
		Digest  string `json:"manifest_sha256"`
		Confirm bool   `json:"confirm"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || !input.Confirm || !digestPattern.MatchString(input.Digest) {
		http.Error(w, "Empreinte SHA-256 complète et confirmation requises.", http.StatusBadRequest)
		return
	}
	if !l.mu.TryLock() {
		http.Error(w, "Ouverture déjà en cours.", http.StatusConflict)
		return
	}
	defer l.mu.Unlock()
	l.stateMu.RLock()
	opened := l.catalog != nil
	l.stateMu.RUnlock()
	if opened {
		http.Error(w, "Configuration déjà ouverte.", http.StatusConflict)
		return
	}
	c, e := loadPinnedCatalog(l.manifest, input.Digest)
	if e != nil {
		http.Error(w, "Le fichier choisi ou ses règles ne correspondent pas aux empreintes approuvées. N'utilisez pas une nouvelle empreinte calculée sur le fichier actuel.", http.StatusConflict)
		return
	}
	var recap strings.Builder
	fmt.Fprintf(&recap, localized(r.Header.Get("X-DevDoctor-Language") == "en", "Ouvrir la configuration EXISTANTE sans changer aucune référence ?\n\nManifest : %s\nSHA-256 reçu du responsable : %s\n", "Open the EXISTING configuration without changing the baseline?\n\nManifest · %s\nOwner supplied SHA-256 · %s\n"), displayPlain(l.manifest, 800), input.Digest)
	for i, p := range c.roots {
		fmt.Fprintf(&recap, "\n%d. %s\nCommit : %s\n", i+1, displayPlain(p.name, 100), c.approved[i].Base)
	}
	fmt.Fprintln(&recap, localized(r.Header.Get("X-DevDoctor-Language") == "en", "\nAucune approbation ne sera créée ou remplacée.", "\nNo approval will be created or replaced."))
	ok, e := l.confirm(r.Context(), recap.String())
	if e != nil || !ok || r.Context().Err() != nil {
		http.Error(w, "Ouverture annulée. Aucun fichier modifié.", http.StatusConflict)
		return
	}
	verified, e := loadPinnedCatalog(l.manifest, input.Digest)
	if e != nil || !sameCatalogRoots(c, verified) {
		http.Error(w, "Configuration modifiée depuis la confirmation.", http.StatusConflict)
		return
	}
	bindDesktopApprovals(verified, l.manifest, input.Digest, l.storeBase, l.confirm)
	if os.Getenv("DEVDOCTOR_REMEMBER_LANGUAGE") == "1" {
		verified.languageBase = l.storeBase
		verified.rememberLanguage(r.Header.Get("X-DevDoctor-Language") == "en")
	}
	l.stateMu.Lock()
	l.catalog = verified
	l.stateMu.Unlock()
	writeReviewJSON(w, struct {
		Opened bool `json:"opened"`
	}{true})
}
