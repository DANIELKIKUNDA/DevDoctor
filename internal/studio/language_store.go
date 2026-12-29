package studio

import (
	"os"
	"path/filepath"
	"strings"
)

// Keep preferences separate from signed-off settings. Never use a path from
// the audited project or browser, replace a link, or write inside a project.
func savedLanguage(base string, fallback bool) bool {
	base, resolveErr := filepath.EvalSymlinks(base)
	if resolveErr != nil || !filepath.IsAbs(base) {
		return fallback
	}
	path := filepath.Join(base, "VolcanoTech", "DevDoctor", "studio-language.txt")
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return fallback
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 2 {
		return fallback
	}
	v, err := os.ReadFile(path)
	if err != nil || (string(v) != "en" && string(v) != "fr") {
		return fallback
	}
	return string(v) == "en"
}

func (c *projectCatalog) rememberLanguage(en bool) {
	if !filepath.IsAbs(c.languageBase) || len(c.roots) == 0 {
		return
	}
	base, err := filepath.EvalSymlinks(c.languageBase)
	if err != nil {
		return
	}
	dir := filepath.Join(base, "VolcanoTech", "DevDoctor")
	for _, root := range c.roots {
		rel, err := filepath.Rel(root.root, dir)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return
		}
	}
	for _, path := range []string{filepath.Dir(dir), dir} {
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return
		}
		if resolved, err := filepath.EvalSymlinks(path); err != nil || resolved != path {
			return
		}
	}
	target := filepath.Join(dir, "studio-language.txt")
	if info, err := os.Lstat(target); err == nil && (!info.Mode().IsRegular() || info.Size() != 2) {
		return
	}
	f, err := os.CreateTemp(dir, ".locale-")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(localized(en, "fr", "en"))
	if f.Close() == nil && err == nil {
		_ = os.Rename(f.Name(), target)
	}
}
