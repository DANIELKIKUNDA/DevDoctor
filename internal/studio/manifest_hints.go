package studio

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// Only read a bounded regular manifest already found during traversal.
// Never return scripts, versions or arbitrary dependency names to the UI.
func componentHint(path string) string {
	const limit = 128 << 10
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		return ""
	}
	var doc struct {
		Dependencies    map[string]string
		DevDependencies map[string]string
	}
	if json.Unmarshal(b, &doc) != nil {
		return ""
	}
	for _, pkg := range []string{"react", "vue", "@angular/core", "svelte", "preact", "solid-js"} {
		if doc.Dependencies[pkg] != "" || doc.DevDependencies[pkg] != "" {
			return pkg
		}
	}
	return ""
}

func nearestHint(parent string, hints map[string]string) string {
	for {
		if hint, exists := hints[parent]; exists || parent == "." {
			return hint
		}
		parent = filepath.ToSlash(filepath.Dir(parent))
	}
}

func roleWithHint(path, hint string) string {
	base := filepath.Base(path)
	if hint != "" {
		switch base {
		case "ui":
			return "component"
		case "routes":
			return "page"
		}
	}
	return profileRole(base)
}
