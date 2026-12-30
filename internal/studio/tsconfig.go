package studio

import (
	"bytes"
	"path"
	"strings"
)

// Remove comments and trailing commas only outside JSON strings.
func cleanConfig(src []byte) []byte {
	b := bytes.TrimPrefix(src, []byte{239, 187, 191})
	quoted := false
	last := -1
	for i := 0; i < len(b); i++ {
		c := b[i]
		if quoted {
			if c == '\\' {
				i++
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		if c == '"' {
			quoted = true
		}
		if c == '/' && i+1 < len(b) {
			if b[i+1] == '/' {
				for i < len(b) && b[i] != '\n' && b[i] != '\r' {
					b[i] = ' '
					i++
				}
				continue
			}
			if b[i+1] == '*' {
				n := bytes.Index(b[i+2:], []byte("*/"))
				if n < 0 {
					return nil
				}
				end := i + 4 + n
				for ; i < end; i++ {
					b[i] = ' '
				}
				i--
				continue
			}
		}
		if c == ' ' || c == '\n' || c == '\t' || c == '\r' {
			continue
		}
		if (c == ']' || c == '}') && last >= 0 && b[last] == ',' {
			b[last] = ' '
		}
		last = i
	}
	return b
}

type tsMetadata struct {
	Extends         string
	CompilerOptions struct {
		BaseURL *string
		Paths   map[string][]string
	}
	References []struct{ Path string }
}
type tsResolved struct {
	base, origin string
	paths        map[string][]string
}

func (w *workspaceScan) resolveConfig(name string, depth int) (tsResolved, bool) {
	var result tsResolved
	cfg, ok := w.configs[name]
	if !ok || depth >= 12 {
		return result, false
	}
	dir := path.Dir(name)
	if cfg.Extends != "" {
		if !strings.HasPrefix(cfg.Extends, "./") && !strings.HasPrefix(cfg.Extends, "../") {
			return result, false
		}
		parent := path.Join(dir, cfg.Extends)
		if !strings.HasSuffix(parent, ".json") {
			parent += ".json"
		}
		result, ok = w.resolveConfig(parent, depth+1)
		if !ok {
			return tsResolved{}, false
		}
	}
	if base := cfg.CompilerOptions.BaseURL; base != nil {
		if path.IsAbs(*base) || strings.ContainsAny(*base, "\\:") {
			return result, false
		}
		result.base = path.Join(dir, *base)
		if result.base == ".." || strings.HasPrefix(result.base, "../") {
			return result, false
		}
	}
	if cfg.CompilerOptions.Paths != nil {
		result.origin = dir
		result.paths = cfg.CompilerOptions.Paths
	}
	return result, true
}
func (w *workspaceScan) applyConfigs(s *Snapshot) {
	for name, cfg := range w.configs {
		if path.Base(name) != "tsconfig.json" {
			continue
		}
		resolved, ok := w.resolveConfig(name, 0)
		if !ok {
			w.partial = true
			continue
		}
		s.ConfigCount++
		if cfg.Extends != "" {
			s.InheritedCount++
		}
		for _, ref := range cfg.References {
			target := path.Join(path.Dir(name), ref.Path)
			if !strings.HasSuffix(target, ".json") {
				target = path.Join(target, "tsconfig.json")
			}
			if _, ok := w.resolveConfig(target, 0); !ok || ref.Path == "" || path.IsAbs(ref.Path) || target == name {
				w.partial = true
			}
		}
		// A package's private aliases must never become global aliases.
		if name != "tsconfig.json" {
			if len(resolved.paths) > 0 {
				w.partial = true
			}
			continue
		}
		w.paths = resolved.paths
		w.base = resolved.base
		if w.base == "" {
			w.base = resolved.origin
		}
	}
}
