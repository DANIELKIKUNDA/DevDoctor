package architecture

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed typescript_ast.cjs
var typescriptAST string

type jsImport struct {
	Spec string `json:"spec"`
	Line int    `json:"line"`
}

var effectMessages = map[string]string{
	"ARCH_TS_UNVERIFIED": "read-only operation could not be established",
	"ARCH_TS_CQRS_WRITE": "write operation on a configured read-only client",
	"ARCH_TS_CLOCK":      "ambient clock used in a deterministic layer",
	"ARCH_TS_RANDOM":     "random source used in a deterministic layer",
	"ARCH_TS_ENV":        "ambient environment read in a configuration-independent layer",
}

type jsEffect struct {
	Code string `json:"code"`
	jsHTTP
}

type jsResult struct {
	ComponentIssue      string               `json:"component_issue,omitempty"`
	Effects             []jsEffect           `json:"effects"`
	EffectsChecked      bool                 `json:"effects_checked"`
	Imports             []jsImport           `json:"imports"`
	UnverifiableImports []unverifiableImport `json:"unverifiable_imports"`
	HTTP                []jsHTTP             `json:"http"`
	Error               string               `json:"error"`
}

type jsHTTP struct {
	API         string `json:"api"`
	Line        int    `json:"line"`
	Fingerprint string `json:"fingerprint"`
}

func trustedTypeScriptProvider(root string) (string, error) {
	provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")
	if !filepath.IsAbs(provider) {
		return "", fmt.Errorf("typescript_ast requires DEVDOCTOR_TYPESCRIPT_MODULE: absolute path to trusted typescript/lib/typescript.js outside project")
	}
	provider, err := filepath.EvalSymlinks(provider)
	if err != nil {
		return "", fmt.Errorf("trusted TypeScript provider unavailable")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absRoot, err = filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, provider)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("TypeScript provider must be outside audited project")
	}
	if info, err := os.Stat(provider); err != nil || !info.Mode().IsRegular() || filepath.Base(provider) != "typescript.js" {
		return "", fmt.Errorf("TypeScript provider must be a regular typescript.js file")
	}
	return provider, nil
}

func scanTypeScript(ctx context.Context, tree scanTree, files []string, httpFiles []string, dynamicImports ...bool) (map[string]jsResult, error) {
	return scanWithEffects(ctx, tree, files, httpFiles, nil, dynamicImports...)
}

func scanWithEffects(ctx context.Context, tree scanTree, files []string, httpFiles []string, effects map[string]config.TypeScriptEffects, dynamicImports ...bool) (map[string]jsResult, error) {
	return scanWithAliases(ctx, tree, files, httpFiles, effects, nil, dynamicImports...)
}

func scanWithAliases(ctx context.Context, tree scanTree, files []string, httpFiles []string, effects map[string]config.TypeScriptEffects, aliases map[string]string, dynamicImports ...bool) (map[string]jsResult, error) {
	if len(files) == 0 {
		return nil, nil
	}
	provider, err := trustedTypeScriptProvider(tree.root)
	if err != nil {
		return nil, err
	}
	sources := map[string][]byte{}
	res := make(map[string]jsResult, len(files))
	keys := map[string]astReuseKey{}
	cache := scanReuseFrom(ctx)
	dynamic := len(dynamicImports) > 0 && dynamicImports[0]
	finishProvider := stopTiming(ctx, "typescript_provider")
	var node string
	if cache != nil && cache.nodeProvider.path != "" {
		node = cache.nodeProvider.path
		err = cache.nodeProvider.verify(node)
		if err == nil {
			err = cache.jsProvider.verify(provider)
		}
	} else {
		node, err = exec.LookPath("node")
		if err != nil {
			err = fmt.Errorf("typescript_ast requires trusted Node.js on PATH")
		}
		if err == nil && cache != nil {
			nodeStamp, nodeErr := stampProvider(node)
			jsStamp, jsErr := stampProvider(provider)
			if nodeErr != nil || jsErr != nil {
				cache = nil
			} else {
				cache.nodeProvider = nodeStamp
				cache.jsProvider = jsStamp
			}
		}
	}
	finishProvider()
	if err != nil {
		return nil, err
	}
	finishRead := stopTiming(ctx, "typescript_read_and_hash")
	marked := map[string]bool{}
	for _, rel := range httpFiles {
		marked[rel] = true
	}
	// A read-only caller depends on its imported files, including helpers
	// outside the caller's group. Reuse only an identical complete snapshot.
	linked := false
	for _, e := range effects {
		if len(e.ReadOnlyClients) > 0 {
			linked = true
			break
		}
	}
	var size int64
	for _, rel := range files {
		info, err := tree.stat(rel, true)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unreadable TypeScript source %s", rel)
		}
		size += info.Size()
		if size > 64<<20 {
			return nil, fmt.Errorf("TypeScript source exceeds 64 MiB; narrow scope")
		}
		data, err := tree.readFile(rel)
		if err != nil {
			return nil, err
		}
		if int64(len(data)) != info.Size() {
			return nil, fmt.Errorf("TypeScript source changed while reading: %s", rel)
		}
		if cache != nil {
			key := reuseKey(rel, data, marked[rel], dynamic)
			if e, ok := effects[rel]; ok {
				// Scope reuse to the exact configuration as well as the source.
				encoded, err := json.Marshal(e)
				if err != nil {
					return nil, err
				}
				key.Path = rel + "\x00" + string(encoded)
			}
			keys[rel] = key
			if old, ok := cache.js[key]; !linked && ok {
				res[rel] = old
				countTiming(ctx, "typescript_sources_reused")
				continue
			}
		}
		// A verified empty Git blob may be represented by a nil slice.
		// JSON null is not base64; transmit the actual empty byte string.
		if data == nil {
			data = []byte{}
		}
		sources[rel] = data
	}
	if linked && cache != nil {
		manifest, err := json.Marshal([]any{keys, aliases})
		if err != nil {
			return nil, err
		}
		suffix := fmt.Sprintf("\x00graph:%x", sha256.Sum256(manifest))
		for rel, key := range keys {
			key.Path += suffix
			keys[rel] = key
			if old, ok := cache.js[key]; ok {
				res[rel] = old
			}
		}
		if len(res) == len(files) {
			for range files {
				countTiming(ctx, "typescript_sources_reused")
			}
			finishRead()
			return res, nil
		}
	}
	for range sources {
		countTiming(ctx, "typescript_sources_parsed")
	}
	finishRead()
	if len(sources) == 0 {
		return res, nil
	}
	finishParse := stopTiming(ctx, "typescript_parse")
	defer finishParse()
	var pendingHTTP []string
	for _, rel := range httpFiles {
		if _, ok := sources[rel]; ok {
			pendingHTTP = append(pendingHTTP, rel)
		}
	}
	payload, err := json.Marshal(struct {
		Sources        map[string][]byte                   `json:"sources"`
		HTTPFiles      []string                            `json:"http_files"`
		DynamicImports bool                                `json:"dynamic_imports"`
		Effects        map[string]config.TypeScriptEffects `json:"effect_rules,omitempty"`
		Aliases        map[string]string                   `json:"aliases,omitempty"`
	}{sources, pendingHTTP, dynamic, effects, aliases})
	if err != nil {
		return nil, err
	}
	sub, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	countTiming(ctx, "typescript_ast_attempts")
	args := []string{"-e", typescriptAST, provider}
	if componentsEnabled() {
		for rel := range sources {
			if !isComponent(strings.ToLower(filepath.Ext(rel))) {
				continue
			}
			parser := filepath.Join(filepath.Dir(provider), "components.cjs")
			info, e := os.Lstat(parser)
			if e != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
				return nil, fmt.Errorf("Vue/Svelte provider unavailable")
			}
			blob, e := os.ReadFile(parser)
			if e != nil || fmt.Sprintf("%x", sha256.Sum256(blob)) != "c6c4a6ea51c332d05c642fbace9dbf4e879134034204a2900010877dfa2c1787" {
				return nil, fmt.Errorf("unexpected Vue/Svelte provider")
			}
			args = append(args, parser)
			break
		}
	}
	cmd := exec.CommandContext(sub, node, args...)
	cmd.Dir = filepath.Dir(provider)
	// In particular, never inherit NODE_OPTIONS/NODE_PATH, which could preload project code.
	cmd.Env = []string{}
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(k) {
		case "PATH", "SYSTEMROOT", "WINDIR", "LANG", "LC_ALL", "LC_CTYPE", "LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH":
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("TypeScript AST analysis failed: %w", err)
	}
	var parsed map[string]jsResult
	if err = json.Unmarshal(out, &parsed); err != nil {
		return nil, fmt.Errorf("invalid TypeScript parser response")
	}
	for _, file := range files {
		if _, pending := sources[file]; !pending {
			continue
		}
		r, ok := parsed[file]
		if !ok {
			return nil, fmt.Errorf("TypeScript analysis omitted %s", file)
		}
		if r.Error != "" && keepsUnreadable(ctx) {
			res[file] = r
			continue
		}
		if r.Error != "" {
			return nil, fmt.Errorf("%s: %s", file, r.Error)
		}
		if effects[file].Enabled() && !r.EffectsChecked {
			return nil, fmt.Errorf("TypeScript effect analysis omitted %s", file)
		}
		res[file] = r
		if cache != nil {
			cache.rememberJS(keys[file], r)
		}
	}
	return res, nil
}
