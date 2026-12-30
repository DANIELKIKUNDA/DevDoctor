package architecture

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Recognize just the common block mapping. Other YAML shapes are not guessed.
var packageKey = regexp.MustCompile(`^  ([a-z][a-z0-9_]*):$`)
var packageLocation = regexp.MustCompile(`^    (path|sdk):[ \t]+([A-Za-z0-9_./-]+)$`)
var simpleDartPath = regexp.MustCompile(`^[a-zA-Z0-9_./-]+\.dart$`)

func dartDependencies(data []byte) map[string]string {
	deps := map[string]string{}
	seen := map[string]bool{}
	section, active := "", ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(strings.SplitN(line, "#", 2)[0], " \t\r")
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			section = line
			active = ""
			if section == "dependency_overrides:" || strings.HasPrefix(section, "dependency_overrides:") {
				return nil
			}
			continue
		}
		if section != "dependencies:" && section != "dev_dependencies:" {
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			active = ""
			key, _, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok || seen[key] {
				return nil
			}
			seen[key] = true
			value := strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
			if packageKey.MatchString(line) {
				active = key
			}
			// A version, or a block without path, names a published package.
			if !strings.HasPrefix(value, "{") {
				deps[key] = ":hosted"
			}
			continue
		}
		if active != "" {
			if m := packageLocation.FindStringSubmatch(line); m != nil {
				if deps[active] != ":hosted" {
					return nil
				}
				if m[1] == "sdk" && m[2] == "flutter" {
					deps[active] = ":flutter"
				} else if m[1] == "path" {
					deps[active] = m[2]
				}
			}
		}
	}
	return deps
}

// lockedDartPackages adds packages that pub resolved from a registry. Path
// packages are skipped: they are local and must be declared with their path.
func lockedDartPackages(tree scanTree, dir string, deps map[string]string) {
	name := path.Join(dir, "pubspec.lock")
	st, err := tree.stat(name, true)
	if deps == nil || err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return
	}
	data, err := tree.readFile(name)
	if err != nil {
		return
	}
	active := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, " \t\r")
		if m := packageKey.FindStringSubmatch(line); m != nil {
			active = m[1]
		} else if active != "" && deps[active] == "" && (line == "    source: hosted" || line == "    source: git") {
			deps[active] = ":hosted"
		}
	}
}

// Only stat regular .dart files in the SDK selected by the operator.
// No location from .dart_tool or an untrusted project is opened outside the scan.
func flutterFile(project, name, tail string) bool {
	switch name {
	case "flutter", "flutter_test", "flutter_localizations", "flutter_driver", "flutter_web_plugins", "integration_test":
	default:
		return false
	}
	root := os.Getenv("DEVDOCTOR_FLUTTER_ROOT")
	if !filepath.IsAbs(root) || !simpleDartPath.MatchString(tail) || !filepath.IsLocal(tail) || path.Clean(tail) != tail {
		return false
	}
	sdk, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	project, err = filepath.Abs(project)
	if err != nil {
		return false
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		return false
	}
	if rel, e := filepath.Rel(project, sdk); e == nil && filepath.IsLocal(rel) {
		return false
	}
	bin, err := os.Lstat(filepath.Join(sdk, "bin", "flutter"))
	if err != nil || !bin.Mode().IsRegular() {
		bin, err = os.Lstat(filepath.Join(sdk, "bin", "flutter.bat"))
		if err != nil || !bin.Mode().IsRegular() {
			return false
		}
	}
	cur := sdk
	for _, part := range strings.Split("packages/"+name+"/lib/"+tail, "/") {
		cur = filepath.Join(cur, part)
		info, e := os.Lstat(cur)
		if e != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	resolved, e := filepath.EvalSymlinks(cur)
	if e != nil || !strings.EqualFold(resolved, cur) {
		return false
	}
	st, e := os.Stat(cur)
	return e == nil && st.Mode().IsRegular() && st.Size() > 0
}

func linkedDartPackage(tree scanTree, src dartPackage, uri string, selected map[string]bool, cache map[string]dartPackage) (string, bool) {
	if src.name == "" || !strings.HasPrefix(uri, "package:") {
		return "", false
	}
	name, tail, ok := strings.Cut(uri[8:], "/")
	if !ok || name == src.name || !simpleDartPath.MatchString(tail) || !filepath.IsLocal(tail) || path.Clean(tail) != tail {
		return "", false
	}
	dep := src.deps[name]
	if dep == "" || dep == ":hosted" {
		return "", false
	}
	if dep == ":flutter" {
		return "", flutterFile(tree.root, name, tail)
	}
	if path.IsAbs(dep) {
		return "", false
	}
	root := path.Join(src.root, dep)
	if !filepath.IsLocal(root) {
		return "", false
	}
	dest := path.Join(root, "lib", tail)
	if !selected[dest] {
		return "", false
	}
	pkg := findDartPackage(tree, path.Dir(dest), cache)
	if pkg.root != root || pkg.name != name {
		return "", false
	}
	return dest, false
}

// externalDart accepts only packages declared in pubspec.yaml. A package that
// also exists in the audited tree stays local, as in a pub workspace.
func externalDart(from, uri string, pkg dartPackage, selected map[string]bool, local map[string][]string) (string, bool) {
	if !strings.Contains(uri, ":") {
		// Generated parts belong to the same library and are often not committed.
		for _, suffix := range []string{".g.dart", ".freezed.dart", ".gr.dart", ".mocks.dart", ".config.dart"} {
			if strings.HasSuffix(uri, suffix) {
				return "", filepath.IsLocal(path.Join(path.Dir(from), uri))
			}
		}
		return "", false
	}
	if !strings.HasPrefix(uri, "package:") {
		return "", false
	}
	name, tail, ok := strings.Cut(uri[8:], "/")
	if !ok || !simpleDartPath.MatchString(tail) || !filepath.IsLocal(tail) || path.Clean(tail) != tail {
		return "", false
	}
	dep := pkg.deps[name]
	if roots := local[name]; len(roots) > 0 {
		if dest := path.Join(roots[0], "lib", tail); dep != "" && len(roots) == 1 && selected[dest] {
			return dest, false
		}
		return "", false
	}
	// With a configured SDK, a missing Flutter file remains an error.
	return "", dep == ":hosted" || dep == ":flutter" && os.Getenv("DEVDOCTOR_FLUTTER_ROOT") == ""
}
