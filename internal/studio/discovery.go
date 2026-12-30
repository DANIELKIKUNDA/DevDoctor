package studio

import (
	"encoding/json"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

type workspaceScan struct {
	configs  map[string]tsMetadata
	patterns []string
	names    map[string]string
	paths    map[string][]string
	base     string
	partial  bool
}

func (w *workspaceScan) read(rel, file string) {
	ts := strings.HasPrefix(path.Base(rel), "tsconfig") && strings.HasSuffix(rel, ".json")
	if !ts && rel != "pnpm-workspace.yaml" && path.Base(rel) != "package.json" {
		return
	}
	if len(w.names) >= 128 || len(w.configs) >= 128 {
		w.partial = true
		return
	}
	f, e := os.Open(file)
	if e != nil {
		w.partial = true
		return
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 131073))
	if e != nil || len(data) > 131072 {
		w.partial = true
		return
	}
	if ts {
		var cfg tsMetadata
		if json.Unmarshal(cleanConfig(data), &cfg) != nil {
			w.partial = true
			return
		}
		if w.configs == nil {
			w.configs = map[string]tsMetadata{}
		}
		w.configs[rel] = cfg
		return
	}
	switch rel {
	case "pnpm-workspace.yaml":
		active := false
		for _, row := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(row)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if line == "packages:" {
				active = true
				continue
			}
			if active && strings.HasPrefix(line, "- ") {
				w.patterns = append(w.patterns, strings.Trim(strings.TrimSpace(line[2:]), "'\""))
				continue
			}
			if strings.HasPrefix(line, "packages:") || active {
				w.partial = true
			}
			active = false
		}
	default:
		var pkg struct {
			Name       string
			Workspaces json.RawMessage
		}
		if json.Unmarshal(data, &pkg) != nil {
			w.partial = true
			return
		}
		if rel != "package.json" {
			if w.names == nil {
				w.names = map[string]string{}
			}
			w.names[path.Dir(rel)] = pkg.Name
			return
		}
		if len(pkg.Workspaces) > 0 {
			var patterns []string
			if json.Unmarshal(pkg.Workspaces, &patterns) != nil {
				var obj struct{ Packages []string }
				if json.Unmarshal(pkg.Workspaces, &obj) != nil || obj.Packages == nil {
					w.partial = true
					return
				}
				patterns = obj.Packages
			}
			w.patterns = append(w.patterns, patterns...)
		}
	}
}
func (w *workspaceScan) suggest(s *Snapshot) {
	w.applyConfigs(s)
	defer func() { s.DiscoveryPartial = w.partial }()
	if len(w.patterns) > 128 || len(w.paths) > 128 {
		w.partial = true
		return
	}
	dirs := map[string]bool{}
	files := map[string]bool{}
	for _, d := range s.Directories {
		dirs[d.Path] = true
	}
	for _, f := range s.files {
		files[f] = true
	}
	ids := map[string]string{}
	add := func(alias, dir string) {
		id := strings.ReplaceAll(strings.TrimPrefix(alias, "@"), "/", ".")
		if !strings.HasPrefix(alias, "@") || !moduleID.MatchString(id) || "@"+strings.ReplaceAll(id, ".", "/") != alias || !dirs[dir] || !modulePath.MatchString(dir) {
			w.partial = true
			return
		}
		if prev, ok := ids[id]; ok && prev != dir {
			w.partial = true
			ids[id] = ""
			return
		}
		ids[id] = dir
	}
	for key, targets := range w.paths {
		if !strings.HasSuffix(key, "/*") || len(targets) != 1 || !strings.HasSuffix(targets[0], "/*") || path.IsAbs(targets[0]) || path.IsAbs(w.base) {
			w.partial = true
			continue
		}
		add(strings.TrimSuffix(key, "/*"), path.Join(w.base, strings.TrimSuffix(targets[0], "/*")))
	}
	for _, pattern := range w.patterns {
		if strings.ContainsAny(pattern, "!{}[]?") || strings.Contains(pattern, "**") {
			w.partial = true
			return
		}
		for dir, name := range w.names {
			if yes, _ := path.Match(strings.TrimPrefix(pattern, "./"), dir); !yes {
				continue
			}
			if dirs[dir+"/src"] {
				dir += "/src"
			}
			add(name, dir)
		}
	}
	var rows []string
	for id, dir := range ids {
		if dir == "" {
			continue
		}
		row := id + " " + dir
		for _, entry := range []string{"public.ts", "index.ts", "public.js", "index.js", "models/public.ts", "models/public.js"} {
			if files[dir+"/"+entry] {
				row += " " + entry
				break
			}
		}
		rows = append(rows, row)
	}
	sort.Strings(rows)
	if len(rows) > 0 {
		proposal := strings.Join(rows, "\n")
		var b strings.Builder
		if modulePolicy(&b, *s, Proposal{Modules: proposal, TypeScriptAST: true}) != nil {
			w.partial = true
			return
		}
		s.SuggestedModules = proposal
	}
}
