package businessaudit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const bundledTypeScriptSHA = "dd17428736a07e1db1a138d8a14295ddb2699ba780ee15038acdd2c6da5373a0"

func pathWithin(root, path string) bool {
	rel, e := filepath.Rel(root, path)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func resolveTSProvider(project, executable, configured string) (string, []byte, error) {
	// Canonicalize both comparison roots: macOS /var may resolve to
	// /private/var, and Windows has analogous directory aliases.
	project, e := filepath.EvalSymlinks(project)
	if e != nil || !filepath.IsAbs(project) {
		return "", nil, errors.New("canonical project root unavailable")
	}
	bundled := configured == ""
	candidate := configured
	if bundled {
		// Resolve only the executable directory; do not follow provider links.
		parent, err := filepath.EvalSymlinks(filepath.Dir(executable))
		if err != nil || !filepath.IsAbs(parent) {
			return "", nil, errors.New("canonical executable directory unavailable")
		}
		candidate = filepath.Join(parent, "providers", "typescript.js")
	}
	if !filepath.IsAbs(candidate) {
		return "", nil, errors.New("TypeScript provider absolute path required")
	}
	real, e := filepath.EvalSymlinks(candidate)
	if e != nil || pathWithin(project, real) || filepath.Base(real) != "typescript.js" {
		return "", nil, errors.New("TypeScript provider unavailable or within project")
	}
	info, e := os.Stat(real)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return "", nil, errors.New("TypeScript provider unavailable")
	}
	if !bundled {
		return real, nil, nil
	}
	if real != candidate {
		return "", nil, errors.New("bundled TypeScript path must not be linked")
	}
	raw, e := os.ReadFile(real)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != bundledTypeScriptSHA {
		return "", nil, errors.New("bundled TypeScript digest mismatch")
	}
	return real, raw, nil
}

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 64<<20 {
		return 0, errors.New("parser result limit exceeded")
	}
	return b.Buffer.Write(p)
}
func parseTypeScript(ctx context.Context, project string, sources map[string][]byte, terms vocabulary) (map[string]pythonItem, error) {
	project, e := filepath.EvalSymlinks(project)
	if e != nil || !filepath.IsAbs(project) {
		return nil, errors.New("canonical project root unavailable")
	}
	node, e := exec.LookPath("node")
	if e != nil || !filepath.IsAbs(node) {
		return nil, errors.New("trusted Node unavailable")
	}
	node, e = filepath.EvalSymlinks(node)
	if e != nil || pathWithin(project, node) {
		return nil, errors.New("Node must be outside project")
	}
	executable, e := os.Executable()
	if e != nil {
		return nil, e
	}
	executable, e = filepath.EvalSymlinks(executable)
	if e != nil {
		return nil, e
	}
	provider, verified, e := resolveTSProvider(project, executable, os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE"))
	if e != nil {
		return nil, e
	}
	tmp, e := os.MkdirTemp("", "devdoctor-business-ast-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(tmp)
	if verified != nil {
		provider = filepath.Join(tmp, "typescript.js")
		if e = os.WriteFile(provider, verified, 0600); e != nil {
			return nil, e
		}
	}
	payload, e := json.Marshal(providerInput{Sources: sources, Vocabulary: terms})
	if e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, node, "-e", typescriptHelper, provider)
	cmd.Dir = tmp
	// Never inherit project preloads (NODE_OPTIONS/NODE_PATH).
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "PATH", "SYSTEMROOT", "WINDIR", "LANG", "LC_ALL", "LC_CTYPE":
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Stdin = bytes.NewReader(payload)
	var output boundedOutput
	cmd.Stdout = &output
	if e = cmd.Run(); e != nil {
		return nil, e
	}
	var result map[string]pythonItem
	if e = json.Unmarshal(output.Bytes(), &result); e != nil {
		return nil, e
	}
	return result, nil
}
