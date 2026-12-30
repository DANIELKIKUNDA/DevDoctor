package routeaudit

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed python_routes.py
var pythonParser string

//go:embed typescript_routes.cjs
var jsParser string

const (
	maxFiles        = 10000
	maxEntries      = 100000
	maxBytes        = 64 << 20
	maxFileBytes    = 4 << 20
	maxObservations = 10000
	maxRoutes       = 40000
	maxMountedPaths = 40000
)

func Scan(ctx context.Context, project string, policy Policy) (Report, error) {
	r := Report{
		APIIssues: []Observation{}, Declared: []Route{}, Calls: []Call{}, Matched: []Match{}, PotentiallyUnused: []Route{}, NoFrontendTrace: []Route{}, AddressWithoutResolvedCall: []AddressReference{},
		External: []ExternalRoute{}, UnmatchedCalls: []Call{}, Unresolved: []Observation{}, Unsupported: []Observation{}, AdvisoryOnly: true,
		Limitations: []string{
			"Inventaire statique : un appel trouvé n'est pas une preuve qu'il est exécuté ni qu'il aboutit.",
			"Un appel absent des sources locales n'est pas une preuve d'inutilité : clients externes, applications mobiles, webhooks, supervision, intégrations et chemins calculés peuvent utiliser ces routes.",
			"Seules les déclarations HTTP et les rattachements pris en charge sont résolus ; préfixes de proxy, génération de code, plugins, IPC Electron et autres protocoles ne sont pas prouvés.",
			"Les modèles de chemin et valeurs de configuration par défaut sont des correspondances de forme, non des URL vérifiées en production.",
			"Une trace d’adresse littérale, de suffixe ou de modèle dynamique ne prouve ni un appel HTTP ni sa méthode ; l’absence de trace détectée n’est pas une preuve d’inutilité.",
		},
	}
	if ctx == nil {
		ctx = context.Background()
	}
	root, err := filepath.Abs(project)
	if err != nil {
		return r, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return r, err
	}
	stat, err := os.Stat(root)
	if err != nil || !stat.IsDir() {
		return r, fmt.Errorf("le dossier du projet est indisponible")
	}
	if err = validatePolicy(root, &policy); err != nil {
		return r, err
	}
	py, js := map[string]source{}, map[string]source{}
	entries, count := 0, 0
	var total int64
	r.Coverage.PythonProvider = "not_required"
	r.Coverage.JSProvider = "not_required"
	err = filepath.WalkDir(root, func(full string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			r.Unsupported = append(r.Unsupported, Observation{Code: "FILE_UNREADABLE", Message: "Une source ou un dossier ne peut pas être lu."})
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		entries++
		if entries > maxEntries {
			return errors.New("inventaire limité à 100 000 entrées ; réduisez les dossiers sélectionnés")
		}
		rel, e := filepath.Rel(root, full)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if !utf8.ValidString(rel) || len(rel) > 512 || strings.IndexFunc(rel, unicode.IsControl) >= 0 {
			r.Unsupported = append(r.Unsupported, Observation{Code: "SOURCE_PATH_UNSUPPORTED", Message: "Chemin de source non représentable ou trop long."})
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if rel != "." && skippedDir(d.Name()) {
				r.Coverage.ExcludedDirs++
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(rel))
		kind := sourceKind(ext)
		if kind == "" || testFile(rel) {
			return nil
		}
		back, front := roles(rel, policy)
		if !back && !front {
			r.Coverage.UnscopedFiles++
			return nil
		}
		if back {
			r.Coverage.BackendFiles++
		}
		if front {
			r.Coverage.FrontendFiles++
		}
		count++
		if count > maxFiles {
			return fmt.Errorf("inventaire limité à %d sources ; réduisez les dossiers sélectionnés", maxFiles)
		}
		if kind == "unsupported" || !d.Type().IsRegular() {
			r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "SOURCE_UNSUPPORTED", Message: "Type de source ou lien non pris en charge par cet audit HTTP."})
			return nil
		}
		if kind == "python" && !back {
			r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "PYTHON_CLIENT_UNSUPPORTED", Message: "Les clients Python locaux ne sont pas analysés par cet audit."})
			return nil
		}
		info, e := d.Info()
		if e != nil || info.Size() > maxFileBytes {
			r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "SOURCE_LIMIT", Message: "Source illisible ou trop volumineuse pour cet audit."})
			return nil
		}
		total += info.Size()
		if total > maxBytes {
			return errors.New("sources sélectionnées limitées à 64 Mio ; réduisez les dossiers")
		}
		b, e := readRegularSource(root, full, info)
		if e != nil {
			r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "FILE_UNREADABLE", Message: "Source illisible."})
			return nil
		}
		item := source{Data: b, Backend: back, Frontend: front}
		if kind == "vue" {
			if !front {
				r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "VUE_SCRIPT_UNSUPPORTED", Message: "Vue hors périmètre frontend sélectionné."})
				return nil
			}
			code, scriptKind, ok := vueScript(b)
			if !ok {
				r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "VUE_SCRIPT_UNSUPPORTED", Message: "Bloc script Vue absent, externe, multiple ou non reconnu ; aucun code n'est supposé."})
				return nil
			}
			item.Data, item.ScriptKind, item.Backend = code, scriptKind, false
			r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "VUE_TEMPLATE_UNSUPPORTED", Message: "Bloc script Vue analysé ; template, expressions et événements inline hors périmètre."})
		}
		if kind == "python" {
			py[rel] = item
		} else {
			js[rel] = item
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	parsed := map[string]parsedFile{}
	load := func(sources map[string]source, language string) {
		if len(sources) == 0 {
			return
		}
		data, status := runParser(ctx, root, sources, language)
		if language == "python" {
			r.Coverage.PythonProvider = status
		} else {
			r.Coverage.JSProvider = status
		}
		if status != "available" {
			for rel := range sources {
				r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "PROVIDER_UNAVAILABLE", Message: "Analyseur statique de confiance indisponible ou en échec ; aucun résultat n'est supposé."})
			}
			return
		}
		for rel, s := range sources {
			p, ok := data[rel]
			if !ok || p.Error {
				r.Unsupported = append(r.Unsupported, Observation{File: rel, Code: "SOURCE_PARSE_FAILED", Message: "Analyse syntaxique impossible ; cette source n'est pas contrôlée."})
				continue
			}
			if s.Backend {
				r.Coverage.BackendAnalyzed++
			}
			if s.Frontend && language == "javascript" {
				r.Coverage.FrontendAnalyzed++
			}
			parsed[rel] = p
		}
	}
	load(py, "python")
	load(js, "javascript")
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	files := make([]string, 0, len(parsed))
	for f := range parsed {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		p := parsed[f]
		for _, o := range p.Unresolved {
			o.File = f
			r.Unresolved = append(r.Unresolved, o)
		}
		for _, o := range p.Unsupported {
			o.File = f
			r.Unsupported = append(r.Unsupported, o)
		}
		for _, c := range p.Calls {
			c.File = f
			c.Path = clientPath(c.Path)
			if c.Path == "" || !httpMethod(c.Method) {
				r.Unresolved = append(r.Unresolved, Observation{File: f, Line: c.Line, Code: "CLIENT_DYNAMIC", Message: "Chemin ou méthode du client non vérifiable."})
				continue
			}
			r.Calls = append(r.Calls, c)
		}
	}
	if len(r.Calls) > maxRoutes || len(r.Unresolved)+len(r.Unsupported) > maxObservations {
		return r, errors.New("trop d'observations ; réduisez le périmètre")
	}
	if err = resolveRoutes(&r, parsed, files, policy); err != nil {
		return r, err
	}
	if len(r.Declared) > maxRoutes {
		return r, errors.New("trop de routes ; réduisez le périmètre")
	}
	if policy.UseSpec {
		policy.ops = r.loadSpec(root)
		r.checkResponses(policy.ops)
	}
	// A declared JSON endpoint is still an API. Ignore undeclared asset reads only.
	declared := map[string]bool{}
	for _, d := range r.Declared {
		if d.Resolved {
			declared[d.Path] = true
		}
	}
	calls := r.Calls[:0]
	for _, c := range r.Calls {
		if (c.Method == "GET" || c.Method == "HEAD") && !declared[c.Path] {
			switch strings.ToLower(filepath.Ext(c.Path)) {
			case ".css", ".js", ".mjs", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp", ".woff", ".woff2", ".webmanifest":
				continue
			case ".json":
				if !strings.Contains(c.Path[1:], "/") || strings.HasPrefix(c.Path, "/assets/") || strings.HasPrefix(c.Path, "/static/") {
					continue
				}
			}
		}
		calls = append(calls, c)
	}
	r.Calls = calls
	if err = matchRoutes(ctx, &r, policy); err != nil {
		return r, err
	}

	r.Coverage.ScopeStatus = "partial"
	if r.Coverage.BackendFiles == r.Coverage.BackendAnalyzed && r.Coverage.FrontendFiles == r.Coverage.FrontendAnalyzed && r.Coverage.UnscopedFiles == 0 && len(r.Unsupported) == 0 && len(r.Unresolved) == 0 {
		r.Coverage.ScopeStatus = "selected_sources_analyzed"
	}
	if len(r.Declared) == 0 {
		r.Unresolved = append(r.Unresolved, Observation{Code: "NO_HTTP_DECLARATIONS", Message: "Aucune déclaration HTTP prise en charge n'a été trouvée ; ce résultat ne prouve pas l'absence d'API."})
		r.Coverage.ScopeStatus = "partial"
	}
	if len(r.Unresolved)+len(r.Unsupported) > maxObservations || len(r.Declared) > maxRoutes || len(r.Calls) > maxRoutes {
		return r, errors.New("trop d'observations pour un audit borné ; réduisez le périmètre")
	}
	sortReport(&r)
	if err = classifyAddressTraces(ctx, &r, parsed, js, files); err != nil {
		return r, err
	}
	// Keep computed paths until traces have been attributed. A compatible
	// server template is shape evidence only, not a concrete URL.
	concrete := r.Calls[:0]
	for _, c := range r.Calls {
		if !variablePath(c.Path) {
			concrete = append(concrete, c)
		}
	}
	r.Calls = concrete
	r.Coverage.ResolvedCalls = len(concrete)
	return r, nil
}

func variablePath(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if param(segment) {
			return true
		}
	}
	return false
}

// Read only a still-regular file whose identity agrees with the inventory;
// limit bytes before allocating and detect ordinary path replacements.
func readRegularSource(root, full string, expected fs.FileInfo) ([]byte, error) {
	real, e := filepath.EvalSymlinks(full)
	if e != nil || real != full || !within(root, real) {
		return nil, errors.New("source path changed")
	}
	f, e := os.Open(full)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || !os.SameFile(info, expected) || info.Size() != expected.Size() || info.Size() > maxFileBytes {
		return nil, errors.New("source identity changed")
	}
	raw, e := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if e != nil || len(raw) > maxFileBytes || int64(len(raw)) != info.Size() {
		return nil, errors.New("source size changed")
	}
	now, e := os.Lstat(full)
	if e != nil || !now.Mode().IsRegular() || !os.SameFile(now, info) || now.Size() != info.Size() || !now.ModTime().Equal(info.ModTime()) {
		return nil, errors.New("source changed during analysis")
	}
	real, e = filepath.EvalSymlinks(full)
	if e != nil || real != full || !within(root, real) {
		return nil, errors.New("source path changed")
	}
	return raw, nil
}

func validatePolicy(root string, p *Policy) error {
	if _, err := parseContracts(p.Contracts); err != nil {
		return err
	}
	for _, roots := range [][]string{p.BackendRoots, p.FrontendRoots} {
		if len(roots) > 64 {
			return fmt.Errorf("au maximum 64 racines par rôle")
		}
		for _, rel := range roots {
			if rel != "." && (rel == "" || path.Clean(rel) != rel || strings.ContainsAny(rel, "\\:\x00") || strings.HasPrefix(rel, "/") || rel == ".." || strings.HasPrefix(rel, "../")) {
				return fmt.Errorf("racine d'analyse non relative")
			}
			full := filepath.Join(root, filepath.FromSlash(rel))
			resolved, e := filepath.EvalSymlinks(full)
			if e != nil {
				return fmt.Errorf("racine d'analyse introuvable")
			}
			info, e := os.Stat(resolved)
			if e != nil || !info.IsDir() || !within(root, resolved) {
				return fmt.Errorf("racine d'analyse hors projet ou non dossier")
			}
			if resolved != full {
				return fmt.Errorf("les racines symboliques ne sont pas prises en charge")
			}
		}
	}
	if len(p.ExternalUses) > 1000 {
		return fmt.Errorf("au maximum 1000 exemptions externes")
	}
	seen := map[string]bool{}
	for i := range p.ExternalUses {
		u := &p.ExternalUses[i]
		u.Method = strings.ToUpper(u.Method)
		if !httpMethod(u.Method) || routePath(u.Path) != u.Path || strings.TrimSpace(u.Reason) == "" || len(u.Reason) > 500 || strings.ContainsAny(u.Reason, "\r\n\x00") {
			return fmt.Errorf("usage externe : méthode HTTP, chemin de route exact et justification nécessaires")
		}
		key := u.Method + " " + u.Path
		if seen[key] {
			return fmt.Errorf("usage externe dupliqué")
		}
		seen[key] = true
	}
	return nil
}

func within(root, p string) bool {
	r, e := filepath.Rel(root, p)
	return e == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
func skippedDir(n string) bool {
	switch strings.ToLower(n) {
	case ".git", "node_modules", ".venv", "venv", "__pycache__", ".devdoctor-state", "dist", "build", "coverage", "vendor", "test", "tests", "__tests__", "fixtures", "e2e":
		return true
	}
	return strings.HasPrefix(n, ".")
}
func testFile(s string) bool {
	n := strings.ToLower(path.Base(s))
	return strings.HasPrefix(n, "test_") || strings.HasSuffix(n, "_test.py") || strings.Contains(n, ".test.") || strings.Contains(n, ".spec.") || strings.HasSuffix(n, ".d.ts")
}
func sourceKind(ext string) string {
	switch ext {
	case ".py":
		return "python"
	case ".js", ".ts", ".tsx", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return "javascript"
	case ".vue":
		return "vue"
	case ".svelte", ".go", ".java", ".kt", ".php", ".rb", ".cs", ".rs", ".pyw", ".dart":
		return "unsupported"
	}
	return ""
}
func selected(rel string, roots []string) bool {
	for _, r := range roots {
		if r == "." || strings.HasPrefix(rel, r+"/") {
			return true
		}
	}
	return false
}
func roles(rel string, p Policy) (bool, bool) {
	parts := strings.Split(strings.ToLower(rel), "/")
	frontHint, backHint := false, false
	for _, v := range parts[:len(parts)-1] {
		switch v {
		case "frontend", "client", "web", "renderer", "ui", "mobile":
			frontHint = true
		case "backend", "server", "api":
			backHint = true
		}
	}
	back, front := false, false
	if len(p.BackendRoots) > 0 {
		back = selected(rel, p.BackendRoots)
	} else {
		back = !frontHint && (backHint || parts[0] == "src" || len(parts) == 1)
	}
	if len(p.FrontendRoots) > 0 {
		front = selected(rel, p.FrontendRoots)
	} else {
		front = frontHint
	}
	return back, front
}

func parserExecutable(ctx context.Context, root string, names ...string) (string, error) {
	for _, name := range names {
		p, e := exec.LookPath(name)
		if e != nil {
			continue
		}
		p, e = filepath.Abs(p)
		if e != nil {
			continue
		}
		p, e = filepath.EvalSymlinks(p)
		if e == nil && !within(root, p) && ctx.Err() == nil {
			return p, nil
		}
	}
	return "", errors.New("trusted provider unavailable")
}

func runParser(ctx context.Context, root string, sources map[string]source, language string) (map[string]parsedFile, string) {
	// Neither provider executes target source. They receive only base64-encoded
	// source through stdin, and run from an empty temporary working directory.
	sub, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	tmp, e := os.MkdirTemp("", "devdoctor-routeaudit-")
	if e != nil {
		return nil, "unavailable"
	}
	defer os.RemoveAll(tmp)
	var cmd *exec.Cmd
	if language == "python" {
		names := []string{"python3", "python"}
		if runtime.GOOS == "windows" {
			names = []string{"python", "python3"}
		}
		for _, name := range names {
			exe, e := parserExecutable(sub, root, name)
			if e != nil {
				continue
			}
			cmd = exec.CommandContext(sub, exe, "-I", "-S", "-c", pythonParser)
			break
		}
	} else {
		exe, e := parserExecutable(sub, root, "node")
		if e != nil {
			return nil, "unavailable"
		}
		provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")
		if provider == "" {
			current, e := os.Executable()
			if e != nil {
				return nil, "unavailable"
			}
			current, e = filepath.EvalSymlinks(current)
			if e != nil {
				return nil, "unavailable"
			}
			candidate := filepath.Join(filepath.Dir(current), "providers", "typescript.js")
			info, e := os.Lstat(candidate)
			if e != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
				return nil, "unavailable"
			}
			real, e := filepath.EvalSymlinks(candidate)
			if e != nil || real != candidate || within(root, real) {
				return nil, "unavailable"
			}
			f, e := os.Open(candidate)
			if e != nil {
				return nil, "unavailable"
			}
			raw, e := io.ReadAll(io.LimitReader(f, (16<<20)+1))
			f.Close()
			if e != nil || len(raw) > 16<<20 || fmt.Sprintf("%x", sha256.Sum256(raw)) != "dd17428736a07e1db1a138d8a14295ddb2699ba780ee15038acdd2c6da5373a0" {
				return nil, "unavailable"
			}
			// Execute precisely the bytes that were hashed, not a mutable
			// original after the digest check.
			provider = filepath.Join(tmp, "typescript.js")
			if e = os.WriteFile(provider, raw, 0600); e != nil {
				return nil, "unavailable"
			}
		}
		if !filepath.IsAbs(provider) {
			return nil, "unavailable"
		}
		provider, e = filepath.EvalSymlinks(provider)
		if e != nil || within(root, provider) || filepath.Base(provider) != "typescript.js" {
			return nil, "unavailable"
		}
		info, e := os.Stat(provider)
		if e != nil || !info.Mode().IsRegular() {
			return nil, "unavailable"
		}
		cmd = exec.CommandContext(sub, exe, "-e", jsParser, provider)
		// Do not inherit NODE_OPTIONS/NODE_PATH, including project preloads.
		cmd.Env = []string{}
		for _, s := range os.Environ() {
			k, _, _ := strings.Cut(s, "=")
			switch strings.ToUpper(k) {
			case "PATH", "SYSTEMROOT", "WINDIR", "LANG", "LC_ALL", "LC_CTYPE", "LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH":
				cmd.Env = append(cmd.Env, s)
			}
		}
	}
	if cmd == nil {
		return nil, "unavailable"
	}
	cmd.Dir = tmp
	payload, e := json.Marshal(sources)
	if e != nil {
		return nil, "failed"
	}
	cmd.Stdin = bytes.NewReader(payload)
	var out limitedOutput
	cmd.Stdout = &out
	if e = cmd.Run(); e != nil {
		return nil, "failed"
	}
	var data map[string]parsedFile
	if e = json.Unmarshal(out.Bytes(), &data); e != nil {
		return nil, "failed"
	}
	return data, "available"
}

type limitedOutput struct{ bytes.Buffer }

func (b *limitedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 48<<20 {
		return 0, errors.New("parser output limit")
	}
	return b.Buffer.Write(p)
}

var ident = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var segmentLiteral = regexp.MustCompile(`^[A-Za-z0-9._~%-]+$`)
var longOpaque = regexp.MustCompile(`(?i)^[0-9a-f]{32,}$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var likelySecret = regexp.MustCompile(`(?i)^(?:gh[pousr]_[A-Za-z0-9_]{12}|github_pat_[A-Za-z0-9_]{12}|sk[-_][A-Za-z0-9_-]{15}|xox[baprs]-[A-Za-z0-9_-]{15}|eyJ[A-Za-z0-9_-]{15})`)

func httpMethod(s string) bool {
	switch s {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE", "CONNECT":
		return true
	}
	return false
}
func param(s string) bool {
	if strings.HasPrefix(s, ":") {
		return ident.MatchString(s[1:])
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		inner := s[1 : len(s)-1]
		return ident.MatchString(inner) || inner == "*"
	}
	return false
}
func routePath(s string) string {
	if len(s) > 512 || !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "?#\\\r\n\x00") {
		return ""
	}
	if s == "/" {
		return s
	}
	for _, v := range strings.Split(strings.TrimSuffix(s, "/")[1:], "/") {
		if len(v) > 128 || v == "." || v == ".." || (!param(v) && (!segmentLiteral.MatchString(v) || longOpaque.MatchString(v) || likelySecret.MatchString(v))) {
			return ""
		}
	}
	return s
}
func clientPath(s string) string {
	// Query and fragment never form evidence in this audit.
	s, _, _ = strings.Cut(s, "?")
	s, _, _ = strings.Cut(s, "#")
	return routePath(s)
}
func joinPrefix(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return strings.TrimSuffix(a, "/") + "/" + strings.TrimPrefix(b, "/")
}
