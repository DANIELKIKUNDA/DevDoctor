package studio

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var moduleID = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,47}([.][A-Za-z0-9_-]{1,31})?$")
var modulePath = regexp.MustCompile("^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$")

func modulePolicy(b *strings.Builder, s Snapshot, p Proposal) error {
	if strings.TrimSpace(p.Modules) == "" && strings.TrimSpace(p.Links) == "" {
		return nil
	}
	if !p.TypeScriptAST {
		return fmt.Errorf("activez l’analyse approfondie JS/TS / enable deep JS/TS analysis")
	}
	invalid := fmt.Errorf("vérifiez les modules, dossiers, fichiers publics et autorisations / check modules, directories, public files and permissions")
	if len(p.Modules)+len(p.Links) > 8192 {
		return invalid
	}
	files := map[string]bool{}
	for _, f := range s.files {
		files[f] = true
	}
	dirs, pub := map[string]string{}, map[string]string{}
	var ids, scope, aliases []string
	safe := func(v string) bool {
		return modulePath.MatchString(v) && !strings.Contains("/"+v+"/", "/../") && !strings.Contains("/"+v+"/", "/./")
	}
	for _, row := range strings.Split(p.Modules, "\n") {
		fields := strings.Fields(row)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 2 || len(fields) > 3 {
			return invalid
		}
		id, dir := fields[0], fields[1]
		if len(id) > 64 || !moduleID.MatchString(id) || !safe(dir) || dirs[id] != "" || len(ids) >= 64 {
			return invalid
		}
		for _, prev := range dirs {
			if strings.HasPrefix(prev+"/", dir+"/") || strings.HasPrefix(dir+"/", prev+"/") {
				return invalid
			}
		}
		found := false
		for f := range files {
			if strings.HasPrefix(f, dir+"/") {
				found = true
				break
			}
		}
		if !found {
			return invalid
		}
		if len(fields) == 3 {
			file := dir + "/" + fields[2]
			if !safe(fields[2]) || !files[file] {
				return invalid
			}
			pub[id] = file
		}
		dirs[id] = dir
		ids = append(ids, id)
		aliases = append(aliases, "@"+strings.ReplaceAll(id, ".", "/")+"/="+dir)
		scope = append(scope, dir+"/**")
	}
	if len(ids) < 2 {
		return invalid
	}
	allow := map[string][]string{}
	seen := map[string]bool{}
	for _, row := range strings.Split(p.Links, "\n") {
		if strings.TrimSpace(row) == "" {
			continue
		}
		a, z, ok := strings.Cut(row, ">")
		a, z = strings.TrimSpace(a), strings.TrimSpace(z)
		if !ok || a == z || dirs[a] == "" || pub[z] == "" || seen[a+">"+z] {
			return invalid
		}
		seen[a+">"+z] = true
		allow[a] = append(allow[a], z)
	}
	sort.Strings(ids)
	fmt.Fprintf(b, "strict_local_imports: true\nimport_aliases: %s\ncontext_scope: %s\nbounded_contexts:\n", yamlList(aliases), yamlList(scope))
	for _, id := range ids {
		fmt.Fprintf(b, "  %s:\n    paths: %s\n", id, yamlList([]string{dirs[id] + "/**"}))
		if pub[id] != "" {
			fmt.Fprintf(b, "    public_paths: %s\n", yamlList([]string{pub[id]}))
		}
		if len(allow[id]) > 0 {
			fmt.Fprintf(b, "    allow: %s\n", yamlList(allow[id]))
		}
	}
	return nil
}
