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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/updatecheck"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

//go:embed home.html home.css home.js archivo.woff2 icon.svg
var homeAssets embed.FS

// home is the first page. The folder always comes from a system window, or from
// the owner's own typing where the system has none: a project cannot suggest it.
type home struct {
	licence  *application.Service // nil: no licence rule
	store    guard.Store
	settings string // user configuration directory
	pick     func(en bool) (string, error)
	confirm  func(context.Context, string) (bool, error)
	quit     func()
	activity atomic.Int64
	working  atomic.Int32
	busy     sync.Mutex
	repair   sync.Once
	state    sync.Mutex
	paths    []string
	found    map[int]Detection
	results  map[string]lastCheck // last check of this session, by folder
	advanced map[int]http.Handler
	host     string
	prefix   string
}

// lastCheck keeps the details of a result that the page may show again.
type lastCheck struct {
	guard.Result
	at time.Time
}

type homeProject struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Model string `json:"model"`
	Level string `json:"level"`

	Last    *guard.Last `json:"last"`
	Agents  int         `json:"agents"`  // assistants checked at the end of their work
	Commits bool        `json:"commits"` // commits checked
}

type homeRequest struct {
	ID      int           `json:"id"`
	Lang    string        `json:"lang"`
	Path    string        `json:"path"`
	Confirm bool          `json:"confirm"`
	Git     bool          `json:"git"`
	Setup   SetupRequest  `json:"setup"`
	Options guard.Options `json:"options"`
	Name    string        `json:"name"`   // new project
	Inside  bool          `json:"inside"` // use the empty folder itself
	What    string        `json:"what"`   // one protection
	Key     string        `json:"key"`    // licence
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
	entries := h.store.List()
	found := make([]*homeProject, len(entries))
	fewAtOnce(len(entries), func(i int) {
		e := entries[i]
		if info, err := os.Stat(e.Path); err != nil || !info.IsDir() {
			return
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
		p := homeProject{ID: h.id(e.Path), Name: filepath.Base(e.Path), Path: e.Path, Model: model, Level: e.Config.Level, Last: h.store.Activity(e.Path).Last}
		p.Agents, p.Commits = h.store.Quick(e)
		found[i] = &p
	})
	out := []homeProject{}
	for _, p := range found {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// fewAtOnce keeps the first page fast: each project has its own files, and each
// one may need Git. The limit protects small computers.
func fewAtOnce(n int, work func(int)) {
	var wait sync.WaitGroup
	slots := make(chan struct{}, 6)
	for i := range n {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			work(i)
		}()
	}
	wait.Wait()
}

// check runs the engine; view shows what is known without running anything.
func (h *home) check(ctx context.Context, root string, en bool) (map[string]any, error) {
	guard.Providers(ctx, root, guard.Languages(ctx, root))
	_, r, err := h.store.Run(ctx, root)
	if err != nil {
		return nil, err
	}
	h.store.Record(root, "page", r)
	h.state.Lock()
	if h.results == nil {
		h.results = map[string]lastCheck{}
	}
	kept := lastCheck{Result: r}
	if last := h.store.Activity(root).Last; last != nil {
		kept.at = last.Time
	}
	h.results[root] = kept
	h.state.Unlock()
	out, err := h.view(ctx, root, en)
	if err == nil {
		out["fresh"] = true
	}
	return out, err
}

func (h *home) view(ctx context.Context, root string, en bool) (map[string]any, error) {
	e, err := h.store.Load(root)
	if err != nil {
		return nil, err
	}
	protections, err := h.store.Protections(ctx, root)
	if err != nil {
		return nil, err
	}
	titles := [2]string{e.Config.Model, e.Config.Model}
	if name, ok := presetNames[e.Config.Model]; ok {
		titles = name
	} else if e.Config.Model == "basic" {
		titles = [2]string{"Protection de base", "Basic protection"}
	}
	for _, c := range newModels(en) {
		if c.ID == e.Config.Model {
			titles = c.Titles
		}
	}
	last := h.store.Activity(root).Last
	out := map[string]any{"id": h.id(root), "name": filepath.Base(root), "path": root, "model": titles, "level": e.Config.Level,
		"protections": protections, "last": last, "brief": e.Config.Brief(filepath.Base(root), en), "tolerated": len(e.Config.Accepted)}
	h.state.Lock()
	kept, ok := h.results[root]
	h.state.Unlock()
	// A newer check, from Git or from an assistant, replaces these details.
	if ok && (last == nil || kept.at.Equal(last.Time)) {
		r := kept.Result.In(en)
		out["result"], out["prompt"] = r, r.Prompt(en)
	}
	return out, nil
}

// withoutLicence lets the owner read, leave and enter a key. Nothing else runs.
var withoutLicence = []string{"home", "lang", "activate-key", "update", "open", "remove", "unprotect"}

func (h *home) allowed(action string) error {
	if h.licence == nil || slices.Contains(withoutLicence, action) || h.licence.Status().Allowed() {
		return nil
	}
	return errors.New("the free trial is over; enter your key on the first page / l’essai gratuit est terminé ; entrez votre clé sur la première page")
}

func (h *home) licenceStatus() *domain.Status {
	if h.licence == nil {
		return nil
	}
	s := h.licence.Status()
	return &s
}

// notes keeps what the owner must know after an activation.
func notes(steps []guard.Step, en bool) []string {
	out := []string{}
	for _, s := range steps {
		if !s.Done {
			out = append(out, s.Name+localized(en, " : ", ": ")+strings.ReplaceAll(inLanguage(s.Note, en), "\n", ". "))
		}
	}
	return out
}

var reservedName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\..*)?$`)

func validName(name string) bool {
	return name != "" && len(name) <= 100 && !strings.ContainsAny(name, "<>:\"/\\|?*") && !reservedName.MatchString(name) &&
		strings.Trim(name, " .") == name && strings.IndexFunc(name, func(r rune) bool { return r < 32 }) < 0
}

// folder asks for a place: a system window, or the typed path without one.
func (h *home) folder(in homeRequest, en bool) (string, error) {
	path := strings.Trim(strings.TrimSpace(in.Path), `"`)
	if h.pick != nil {
		return h.pick(en)
	}
	if !filepath.IsAbs(path) {
		return "", errors.New(localized(en, "écrivez le chemin complet du dossier", "type the full path of the folder"))
	}
	return path, nil
}

func (h *home) remind(id int, d Detection) {
	h.state.Lock()
	h.found[id] = d
	h.state.Unlock()
}

func (h *home) call(ctx context.Context, name string, in homeRequest) (any, error) {
	en := in.Lang == "en"
	if err := h.allowed(name); err != nil {
		return nil, err
	}
	switch name {
	case "activate-key":
		if h.licence == nil {
			return nil, errors.New("unknown action / action inconnue")
		}
		return h.licence.Activate(in.Key)
	case "update":
		return updatecheck.Ask(ctx, version.Version)
	case "home":
		// Repaired before the page shows any state, and never during an action.
		h.repair.Do(func() {
			entries := h.store.List()
			fewAtOnce(len(entries), func(i int) { h.store.Refresh(ctx, entries[i]) })
		})
		if in.Lang == "" {
			en = savedLanguage(h.settings, os.Getenv("DEVDOCTOR_LANG") == "en")
		} else {
			h.remember(en)
		}
		return map[string]any{"projects": h.projects(en), "picker": h.pick != nil, "native": h.confirm != nil, "lang": localized(en, "fr", "en"), "detected": guard.Detected(), "licence": h.licenceStatus(), "version": version.Version}, nil
	case "lang":
		h.remember(en)
		return map[string]any{}, nil
	case "place":
		// Where a new project will live. An empty folder may be the project itself.
		path, err := h.folder(in, en)
		if err != nil {
			return nil, err
		}
		if path == "" {
			return map[string]any{"cancelled": true}, nil
		}
		root, err := guard.Canonical(path)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": h.id(root), "path": root, "name": filepath.Base(root), "empty": len(entries) == 0}, nil
	case "pick":
		path, err := h.folder(in, en)
		if err != nil {
			return nil, err
		}
		if path == "" {
			return map[string]any{"cancelled": true}, nil
		}
		root, err := guard.Canonical(path)
		if err != nil {
			return nil, err
		}
		return h.open(ctx, root, en)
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
	case "new":
		target := root
		if !in.Inside {
			if !validName(in.Name) {
				return nil, errors.New(localized(en, "Choisissez un nom sans caractère spécial, par exemple « gestion-ecole ».", "Choose a name without special characters, such as “school-manager”."))
			}
			target = filepath.Join(root, in.Name)
		}
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			d := Detection{New: true, Name: in.Name, Path: target, Languages: []string{}, Missing: []missingTool{}, Unknown: []string{}, Models: newModels(en), create: true}
			id := h.id(target)
			h.remind(id, d)
			return map[string]any{"id": id, "project": d}, nil
		}
		if target, err = guard.Canonical(target); err != nil {
			return nil, err
		}
		_, configured := h.store.Load(target)
		now, before := guard.Existing(ctx, target)
		d, err := Detect(ctx, target, en)
		if err != nil {
			return nil, err
		}
		id := h.id(target)
		if now || configured == nil || !d.New {
			// Never over existing work: the page offers the other path.
			return map[string]any{"id": id, "existing": true, "name": filepath.Base(target)}, nil
		}
		h.remind(id, d)
		return map[string]any{"id": id, "project": d, "previous": before}, nil
	case "existing":
		// The folder was already chosen by the owner in "place".
		return h.open(ctx, root, en)
	case "plan":
		h.state.Lock()
		d, ok := h.found[in.ID]
		h.state.Unlock()
		if !ok {
			return nil, errors.New("choose the project again / choisissez de nouveau le projet")
		}
		_, folders, err := d.Settings(in.Setup, en)
		if err != nil {
			return nil, err
		}
		if folders == nil {
			folders = []string{}
		}
		return map[string]any{"changes": guard.Plan(ctx, root, in.Options), "folders": folders, "create": d.create}, nil
	case "open":
		return h.view(ctx, root, en)
	case "protect":
		note, err := h.store.Protect(ctx, root, in.What)
		if err != nil {
			return nil, err
		}
		out, err := h.view(ctx, root, en)
		if err == nil && note != "" {
			out["note"] = note
		}
		return out, err
	case "unprotect":
		ok, err := decide(localized(en, "Désactiver ce contrôle automatique ?\n\nLes fautes ne seront plus signalées à ce moment.", "Turn this automatic check off?\n\nMistakes will no longer be reported at that moment."))
		if err != nil {
			return nil, err
		}
		if !ok {
			return map[string]any{"cancelled": true}, nil
		}
		if err := h.store.Unprotect(ctx, root, in.What); err != nil {
			return nil, err
		}
		return h.view(ctx, root, en)
	case "github":
		repo := guard.Repo(ctx, root)
		if repo == "" {
			return nil, errors.New("no GitHub address in this project / pas d’adresse GitHub dans ce projet")
		}
		return guard.AskGitHub(ctx, repo), nil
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
			out["steps"], out["notes"], out["ready"] = steps, notes(steps, en), true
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
		if d.create {
			// The folder is created at the last moment, and only its last part.
			if err := os.Mkdir(root, 0755); err != nil {
				return nil, err
			}
			defer os.Remove(root) // only succeeds if nothing was installed
		}
		if d.New {
			empty, err := emptyProject(root)
			if err != nil {
				return nil, err
			}
			if !empty {
				return nil, errors.New(localized(en, "Ce dossier contient maintenant des fichiers. Choisissez « Projet existant » pour les examiner.", "This folder now contains files. Choose Existing project to review them."))
			}
			in.Options.NewProject = true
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
			out["steps"], out["notes"], out["ready"] = steps, notes(steps, en), true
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

// open leads a chosen folder to the right screen. It writes nothing.
func (h *home) open(ctx context.Context, root string, en bool) (any, error) {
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
	h.remind(id, d)
	return map[string]any{"id": id, "project": d, "previous": before}, nil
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
			if err := h.allowed("advanced"); err != nil {
				http.Error(w, inLanguage(err.Error(), false), http.StatusForbidden)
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
			http.Error(w, inLanguage(err.Error(), in.Lang == "en"), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
}

// inLanguage keeps one half of the messages written "English / français : path".
func inLanguage(message string, en bool) string {
	var out []string
	for _, line := range strings.Split(message, "\n") {
		english, french, both := strings.Cut(line, " / ")
		switch {
		case !both:
			out = append(out, line)
		case en:
			if _, path, ok := strings.Cut(french, " : "); ok && !strings.Contains(english, ": ") {
				english += ": " + path
			}
			out = append(out, english)
		default:
			out = append(out, french)
		}
	}
	return strings.Join(out, "\n")
}

// brandAsset serves the font and the icon shared by every page.
func brandAsset(w http.ResponseWriter, name string) {
	data, _ := homeAssets.ReadFile(name)
	w.Header().Set("Content-Type", map[string]string{"archivo.woff2": "font/woff2", "icon.svg": "image/svg+xml"}[name])
	_, _ = w.Write(data)
}

func (h *home) asset(w http.ResponseWriter, r *http.Request, path string) {
	types := map[string]string{"": "text/html; charset=utf-8", "home.css": "text/css; charset=utf-8", "home.js": "text/javascript; charset=utf-8", "archivo.woff2": "font/woff2", "icon.svg": "image/svg+xml"}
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
func ServeHome(ctx context.Context, output io.Writer, licence *application.Service) error {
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
	h := &home{licence: licence, store: store, settings: settings, pick: homePicker(), confirm: homeConfirm(), quit: stop, found: map[int]Detection{}, results: map[string]lastCheck{}, advanced: map[int]http.Handler{}}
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
