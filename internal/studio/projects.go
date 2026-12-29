// Project catalog contains only directories explicitly selected at startup.
// The browser cannot add a path, execute scripts, or access arbitrary files.
package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

const maxStudioProjects = 12

type projectRoot struct {
	root string
	name string
	info os.FileInfo
}

type projectLink struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Current bool   `json:"current"`
}

type projectCatalog struct {
	languageBase     string
	stateMu          sync.Mutex
	roots            []projectRoot
	mu               sync.Mutex // one inventory at a time; only the most recent snapshot is retained.
	cachedID         int
	cached           Snapshot
	approved         map[int]approval
	history          map[int][]reviewSummary
	latest           map[int]*reviewResult
	graphical        *graphicalOwner
	upgradeProposals map[int]architecture.PolicyUpgradePreview
}

func newCatalog(paths []string) (*projectCatalog, error) {
	if len(paths) == 0 || len(paths) > maxStudioProjects {
		return nil, fmt.Errorf("select 1 to %d project directories", maxStudioProjects)
	}
	c := &projectCatalog{cachedID: -1}
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			return nil, fmt.Errorf("empty project directory")
		}
		root, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(root)
		// On Windows SameFile loads the directory identity lazily. Resolve it now,
		// before the first browser request can trigger an inventory.
		if err != nil || !info.IsDir() || !os.SameFile(info, info) {
			return nil, fmt.Errorf("invalid project directory")
		}
		if filepath.Dir(root) == root {
			return nil, fmt.Errorf("select a project, not a filesystem root")
		}
		for _, p := range c.roots {
			if os.SameFile(info, p.info) {
				return nil, fmt.Errorf("duplicate project")
			}
		}
		c.roots = append(c.roots, projectRoot{root: root, name: filepath.Base(root), info: info})
	}
	return c, nil
}

// Reject a moved/replaced root instead of silently following a new symlink.
// This is a safeguard for ordinary changes, not a sandbox for a malicious
// local process racing filesystem operations.
func (p projectRoot) valid() bool {
	resolved, e := filepath.EvalSymlinks(p.root)
	if e != nil || resolved != p.root {
		return false
	}
	info, e := os.Stat(p.root)
	return e == nil && info.IsDir() && os.SameFile(info, p.info)
}

func (c *projectCatalog) snapshot(id int) (Snapshot, error) {
	if !c.mu.TryLock() {
		return Snapshot{}, fmt.Errorf("inventaire en cours ; réessayez")
	}
	defer c.mu.Unlock()
	p := c.roots[id]
	if !p.valid() {
		return Snapshot{}, fmt.Errorf("dossier changé ou indisponible ; redémarrez le Studio")
	}
	if c.cachedID == id {
		return c.cached, nil
	}
	s, e := Scan(p.root)
	if e != nil {
		var limit *metadataLimitError
		if errors.As(e, &limit) {
			return Snapshot{}, limit
		}
		return Snapshot{}, fmt.Errorf("inventaire du projet indisponible")
	}
	if !p.valid() || s.root != p.root {
		return Snapshot{}, fmt.Errorf("inventaire du projet indisponible")
	}
	s.RememberLanguage = c.languageBase != ""
	c.cachedID = id
	c.cached = s
	return s, nil
}

// A distinct immutable route binds all previews to their project. No global
// selected-project variable can make another tab interpret a proposal against
// the wrong inventory.
func projectPrefix(prefix string, id int) string {
	if id == 0 {
		return prefix
	}
	return prefix + "project/" + strconv.Itoa(id) + "/"
}

func (c *projectCatalog) handler(host, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setStudioHeaders(w)
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Forbidden", 403)
			return
		}
		id := 0
		relative := strings.TrimPrefix(r.URL.Path, prefix)
		if strings.HasPrefix(relative, "project/") {
			raw, _, ok := strings.Cut(strings.TrimPrefix(relative, "project/"), "/")
			n, e := strconv.Atoi(raw)
			if !ok || e != nil || n < 1 || n >= len(c.roots) || strconv.Itoa(n) != raw {
				http.NotFound(w, r)
				return
			}
			id = n
		}
		bound := projectPrefix(prefix, id)
		path := strings.TrimPrefix(r.URL.Path, bound)
		if path == "projects" {
			if r.Method != "GET" {
				http.Error(w, "Méthode non autorisée", 405)
				return
			}
			links := make([]projectLink, len(c.roots))
			for i, p := range c.roots {
				// Number distinguishes equal basenames; no absolute paths returned.
				links[i] = projectLink{Name: fmt.Sprintf("%s · %d", p.name, i+1), URL: projectPrefix(prefix, i), Current: i == id}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(links)
			return
		}
		if path == "approval" || path == "approval-state" {
			c.graphicalApproval(w, r, id, host, path)
			return
		}
		if path == "language" && c.languageBase != "" && validStudioPost(r, host) {
			lang := r.Header.Get("X-DevDoctor-Language")
			if lang != "fr" && lang != "en" {
				http.Error(w, "Invalid language", 400)
				return
			}
			c.rememberLanguage(lang == "en")
			w.WriteHeader(204)
			return
		}
		if path == "trial" {
			c.trial(w, r, id, host)
			return
		}
		if path == "workflow-quick" {
			c.workflowQuick(w, r, id, host)
			return
		}
		if path == "audit-static" {
			c.staticAudit(w, r, id, host)
			return
		}
		if path == "self-test" {
			c.selfTest(w, r, host)
			return
		}
		if path == "policy-upgrade-preview" || path == "policy-upgrade-save" {
			c.policyUpgrade(w, r, id, host, path)
			return
		}
		if path == "review" || path == "review-state" {
			c.review(w, r, id, host, path)
			return
		}
		var s Snapshot
		if (path == "inventory" && r.Method == "GET") || ((path == "preview" || path == "quality-preview") && validStudioPost(r, host)) {
			var e error
			s, e = c.snapshot(id)
			if e != nil {
				http.Error(w, e.Error(), 409)
				return
			}
		}
		handler(s, host, bound).ServeHTTP(w, r)
	})
}

// ServeProjects authorizes the paths once, inspects them only on demand,
// and binds the same loopback server to all project sessions.
func ServeProjects(ctx context.Context, paths []string, output io.Writer) error {
	c, e := newCatalog(paths)
	if e != nil {
		return e
	}
	if e = c.loadApprovals(os.Getenv("DEVDOCTOR_STUDIO_APPROVALS")); e != nil {
		return fmt.Errorf("invalid Studio approvals")
	}
	return serveStudio(ctx, c.handler, output)
}
