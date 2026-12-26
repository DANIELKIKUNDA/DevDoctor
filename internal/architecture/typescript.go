package architecture

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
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
type jsResult struct {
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

func scanTypeScript(ctx context.Context, root string, files []string, httpFiles []string, dynamicImports ...bool) (map[string]jsResult, error) {
	if len(files) == 0 {
		return nil, nil
	}
	provider, err := trustedTypeScriptProvider(root)
	if err != nil {
		return nil, err
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return nil, fmt.Errorf("typescript_ast requires trusted Node.js on PATH")
	}
	sources := map[string][]byte{}
	var size int64
	for _, rel := range files {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unreadable TypeScript source %s", rel)
		}
		size += info.Size()
		if size > 64<<20 {
			return nil, fmt.Errorf("TypeScript source exceeds 64 MiB; narrow scope")
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		sources[rel] = data
	}
	payload, err := json.Marshal(struct {
		Sources        map[string][]byte `json:"sources"`
		HTTPFiles      []string          `json:"http_files"`
		DynamicImports bool              `json:"dynamic_imports"`
	}{sources, httpFiles, len(dynamicImports) > 0 && dynamicImports[0]})
	if err != nil {
		return nil, err
	}
	sub, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	countTiming(ctx, "typescript_ast_attempts")
	cmd := exec.CommandContext(sub, node, "-e", typescriptAST, provider)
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
	res := make(map[string]jsResult, len(files))
	for _, file := range files {
		r, ok := parsed[file]
		if !ok {
			return nil, fmt.Errorf("TypeScript analysis omitted %s", file)
		}
		if r.Error != "" {
			return nil, fmt.Errorf("%s: %s", file, r.Error)
		}
		res[file] = r
	}
	return res, nil
}
