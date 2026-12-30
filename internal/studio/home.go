package studio

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
)

//go:embed home.html home.css home.js
var homeAssets embed.FS

// home is the first page. The folder always comes from a system window, or from
// the owner's own typing where the system has none: a project cannot suggest it.
type home struct {
	store    guard.Store
	settings string // user configuration directory
	pick     func(en bool) (string, error)
	confirm  func(context.Context, string) (bool, error)
	quit     func()
	activity atomic.Int64
	working  atomic.Int32
	busy     sync.Mutex
	state    sync.Mutex
	paths    []string
	found    map[int]Detection
	advanced map[int]http.Handler
	host     string
	prefix   string
}

type homeProject struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Model string `json:"model"`
	Level string `json:"level"`
}

type homeRequest struct {
	ID      int           `json:"id"`
	Lang    string        `json:"lang"`
	Path    string        `json:"path"`
	Confirm bool          `json:"confirm"`
	Git     bool          `json:"git"`
	Setup   SetupRequest  `json:"setup"`
	Options guard.Options `json:"options"`
}

func (h *home) id(path string) int {
	h.state.Lock()
	defer h.state.Unlock()
	for i, p := range h.paths {
		if p == path {
			return i
		}
	}
	h.paths = append(h.paths, path)
	return len(h.paths) - 1
}

func (h *home) path(id int) (string, error) {
	h.state.Lock()
	defer h.state.Unlock()
	if id < 0 || id >= len(h.paths) {
		return "", errors.New("unknown project / projet inconnu")
	}
	return h.paths[id], nil
}

func (h *home) projects(en bool) []homeProject {
	out := []homeProject{}
	for _, e := range h.store.List() {
		if info, err := os.Stat(e.Path); err != nil || !info.IsDir() {
			continue
		}
		model := e.Config.Model
		if name, ok := presetNames[model]; ok {
			model = localized(en, name[0], name[1])
		} else if model == "basic" {
			model = localized(en, "Protection de base", "Basic protection")
		} else {
			for _, c := range newModels(en) {
				if c.ID == model {
					model = c.Title
				}
			}
		}
		out = append(out, homeProject{h.id(e.Path), filepath.Base(e.Path), e.Path, model, e.Config.Level})
	}
	return out
}

func (h *home) check(ctx context.Context, root string, en bool) (map[string]any, error) {
	guard.Providers(ctx, root, guard.Languages(ctx, root))
	_, r, err := h.store.Run(ctx, root)
	if err != nil {
		return nil, err
	}
	return map[string]any{"result": r, "prompt": r.Prompt(en)}, nil
}

func (h *home) call(ctx context.Context, name string, in homeRequest) (any, error) {
	en := in.Lang == "en"
	switch name {
	case "home":
		if in.Lang == "" {
			en = savedLanguage(h.settings, os.Getenv("DEVDOCTOR_LANG") == "en")
		} else {
			h.remember(en)
		}
		return map[string]any{"projects": h.projects(en), "picker": h.pick != nil, "native": h.confirm != nil, "lang": localized(en, "fr", "en")}, nil
	case "pick":
		path := strings.Trim(strings.TrimSpace(in.Path), `"`)
		if h.pick != nil {
			var err error
			if path, err = h.pick(en); err != nil {
				return nil, err
			}
			if path == "" {
				return map[string]any{"cancelled": true}, nil
			}
		} else if !filepath.IsAbs(path) {
			return nil, errors.New(localized(en, "écrivez le chemin complet du dossier", "type the full path of the folder"))
		}
		root, err := guard.Canonical(path)
		if err != nil {
			return nil, err
		}
		if _, err := h.store.Load(root); err == nil {
			return map[string]any{"configured": true, "id": h.id(root)}, nil
		}
		now, before := guard.Existing(ctx, root)
		if now {
			// The rules of a colleague: approve them as they are, or leave.
			return map[string]any{"shared": true, "id": h.id(root), "name": filepath.Base(root)}, nil
		}
		d, err := Detect(ctx, root, en)
		if err != nil {
			return nil, err
		}
		id := h.id(root)
		h.state.Lock()
		h.found[id] = d
		h.state.Unlock()
		return map[string]any{"id": id, "project": d, "previous": before}, nil
	}
	root, err := h.path(in.ID)
	if err != nil {
		return nil, err
	}
	// decide asks in a system window, where the page and an assistant cannot
	// answer. Systems without one rely on the page.
	decide := func(question string) (bool, error) {
		if !in.Confirm {
			return false, errors.New("confirmation required / confirmation requise")
		}
		if h.confirm == nil {
			return true, nil
		}
		return h.confirm(ctx, question+"\n\n"+displayPlain(root, 1024))
	}
	switch name {
	case "adopt":
		ok, err := decide(localized(en, "Approuver les règles DevDoctor déjà présentes dans ce projet ?", "Approve the DevDoctor rules already present in this project?"))
		if err != nil {
			return nil, err
		}
		if !ok {
			return map[string]any{"cancelled": true}, nil
		}
		steps, err := h.store.Adopt(ctx, root, in.Options)
		if err != nil {
			return nil, err
		}
		out, err := h.check(ctx, root, en)
		if err == nil {
			out["steps"] = steps
		}
		return out, err
	case "setup":
		h.state.Lock()
		d, ok := h.found[in.ID]
		h.state.Unlock()
		if !ok {
			return nil, errors.New("choose the project again / choisissez de nouveau le projet")
		}
		c, folders, err := d.Settings(in.Setup, en)
		if err != nil {
			return nil, err
		}
		now, before := guard.Existing(ctx, root)
		if now {
			return nil, guard.ErrRulesExist
		}
		if before {
			ok, err := decide(localized(en, "Ce projet avait déjà des règles DevDoctor dans Git. Les remplacer par de nouvelles règles ?", "This project already had DevDoctor rules in Git. Replace them with new rules?"))
			if err != nil {
				return nil, err
			}
			if !ok {
				return map[string]any{"cancelled": true}, nil
			}
		}
		in.Options.Owner = true
		if d.New {
			if err := prepareFolders(ctx, root, folders, in.Git && !d.Git); err != nil {
				return nil, err
			}
			guard.Providers(ctx, root, map[string]bool{map[string]string{"java": "Java", "csharp": "C#", "php": "PHP", "dart": "Dart"}[in.Setup.Language]: true})
		}
		steps, err := h.store.Setup(ctx, root, c, in.Options)
		if err != nil {
			return nil, err
		}
		out, err := h.check(ctx, root, en)
		if err == nil {
			out["steps"] = steps
		}
		return out, err
	case "check":
		return h.check(ctx, root, en)
	case "accept", "remove":
		question := localized(en, "Accepter tous les problèmes actuels de ce projet ?\n\nIls ne seront plus signalés. Seuls les nouveaux problèmes bloqueront.", "Accept every current problem of this project?\n\nThey will no longer be reported. Only new problems will block.")
		if name == "remove" {
			question = localized(en, "Retirer DevDoctor de ce projet ?\n\nVotre code ne change pas. Les règles, les consignes et les contrôles automatiques seront supprimés. Vos propres fichiers sont rétablis.", "Remove DevDoctor from this project?\n\nYour code does not change. The rules, instructions and automatic checks will be deleted. Your own files are restored.")
		}
		ok, err := decide(question)
		if err != nil {
			return nil, err
		}
		if !ok {
			return map[string]any{"cancelled": true}, nil
		}
		if name == "remove" {
			kept, err := h.store.Uninstall(ctx, root)
			return map[string]any{"removed": true, "kept": kept}, err
		}
		guard.Providers(ctx, root, guard.Languages(ctx, root))
		if err := h.store.Rebaseline(ctx, root); err != nil {
			return nil, err
		}
		return h.check(ctx, root, en)
	case "restore":
		if err := h.store.Restore(root); err != nil {
			return nil, err
		}
		return h.check(ctx, root, en)
	case "advanced":
		url := h.prefix + "advanced/" + strconv.Itoa(in.ID) + "/"
		h.state.Lock()
		defer h.state.Unlock()
		if h.advanced[in.ID] == nil {
			c, err := newCatalog([]string{root})
			if err != nil {
				return nil, err
			}
			c.languageBase = h.settings
			if h.confirm != nil {
				c.graphical = &graphicalOwner{storeBase: h.settings, confirm: h.confirm}
			}
			h.advanced[in.ID] = c.handler(h.host, url)
		}
		return map[string]any{"url": url + localized(en, "", "?lang=en")}, nil
	}
	return nil, errors.New("unknown action / action inconnue")
}

// remember stores the language choice next to the other user settings.
func (h *home) remember(en bool) {
	if savedLanguage(h.settings, !en) == en {
		return
	}
	// rememberLanguage needs one project root to check that it stays outside it.
	c := &projectCatalog{languageBase: h.settings, roots: []projectRoot{{root: filepath.Join(h.settings, "no-project")}}}
	c.rememberLanguage(en)
}

func (h *home) handler(host, prefix string) http.Handler {
	h.host, h.prefix = host, prefix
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
		h.activity.Add(1)
		h.working.Add(1)
		defer h.working.Add(-1)
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if rest, ok := strings.CutPrefix(path, "advanced/"); ok {
			number, _, _ := strings.Cut(rest, "/")
			id, err := strconv.Atoi(number)
			h.state.Lock()
			next := h.advanced[id]
			h.state.Unlock()
			if err != nil || next == nil {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		name, isCall := strings.CutPrefix(path, "api/")
		if !isCall {
			h.asset(w, r, path)
			return
		}
		if !validStudioPost(r, host) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		var in homeRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid request / requête invalide", http.StatusBadRequest)
			return
		}
		switch name {
		case "ping":
			w.WriteHeader(http.StatusNoContent)
			return
		case "quit":
			w.WriteHeader(http.StatusNoContent)
			go func() {
				time.Sleep(300 * time.Millisecond)
				h.quit()
			}()
			return
		}
		if !h.busy.TryLock() {
			http.Error(w, localized(in.Lang == "en", "Une action est déjà en cours.", "Another action is already running."), http.StatusConflict)
			return
		}
		defer h.busy.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 9*time.Minute)
		defer cancel()
		out, err := h.call(ctx, name, in)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
}

func (h *home) asset(w http.ResponseWriter, r *http.Request, path string) {
	types := map[string]string{"": "text/html; charset=utf-8", "home.css": "text/css; charset=utf-8", "home.js": "text/javascript; charset=utf-8"}
	kind, ok := types[path]
	if !ok || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if path == "" {
		path = "home.html"
	}
	data, _ := homeAssets.ReadFile(path)
	w.Header().Set("Content-Type", kind)
	_, _ = w.Write(data)
}

// ServeHome opens the page at once: no window to answer first, no project to
// load. It stops by itself after ten minutes without an open page.
func ServeHome(ctx context.Context, output io.Writer) error {
	settings, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(settings, 0700); err != nil {
		return err
	}
	if settings, err = filepath.EvalSymlinks(settings); err != nil {
		return err
	}
	store, err := guard.DefaultStore()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	h := &home{store: store, settings: settings, pick: homePicker(), confirm: homeConfirm(), quit: stop, found: map[int]Detection{}, advanced: map[int]http.Handler{}}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	var secret [24]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return err
	}
	prefix := "/" + hex.EncodeToString(secret[:]) + "/"
	host := ln.Addr().String()
	// A person may take several minutes in the folder window.
	srv := &http.Server{Handler: h.handler(host, prefix), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	url := "http://" + host + prefix
	fmt.Fprintf(output, "DevDoctor\n\n  %s\n\n", url)
	if err := homeOpen(url); err != nil {
		fmt.Fprintln(output, "Ouvrez cette adresse dans votre navigateur. / Open this address in your browser.")
	}
	fmt.Fprintln(output, "Cette fenêtre peut rester réduite. / Keep this window minimized.")
	go func() {
		for _, e := range store.List() {
			store.Refresh(ctx, e)
		}
	}()
	// Ticks do not advance while the computer sleeps, unlike a clock.
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	last, idle := int64(-1), 0
	for {
		select {
		case err := <-served:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-ctx.Done():
			_ = srv.Close()
			return nil
		case <-ticker.C:
			if now := h.activity.Load(); now != last || h.working.Load() > 0 {
				last, idle = now, 0
			} else if idle++; idle >= 20 {
				_ = srv.Close()
				return nil
			}
		}
	}
}
