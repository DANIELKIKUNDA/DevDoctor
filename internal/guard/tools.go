package guard

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/pythonprovider"
)

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// probe runs a tool found outside the project, with a short limit.
func probe(ctx context.Context, name string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = filepath.Dir(name)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func outside(root, name string) bool {
	rel, err := filepath.Rel(root, name)
	return err != nil || !filepath.IsLocal(rel)
}

func findJava(ctx context.Context, root string) string {
	var candidates []string
	if home := os.Getenv("JAVA_HOME"); filepath.IsAbs(home) {
		candidates = append(candidates, filepath.Join(home, "bin", exeName("java")))
	}
	if path, err := exec.LookPath("java"); err == nil && filepath.IsAbs(path) {
		candidates = append(candidates, path)
	}
	if runtime.GOOS == "windows" {
		for _, vendor := range []string{"Java", "Eclipse Adoptium", "Microsoft", "Amazon Corretto", "Zulu"} {
			found, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramFiles"), vendor, "*21*", "bin", "java.exe"))
			candidates = append(candidates, found...)
		}
	}
	for _, name := range candidates {
		real, err := filepath.EvalSymlinks(name)
		if err != nil || !outside(root, real) {
			continue
		}
		if out, ok := probe(ctx, real, "--list-modules"); ok && strings.Contains(out, "jdk.compiler@21") {
			return real
		}
	}
	return ""
}

func findParsers(ctx context.Context, root, bundled string) (string, string) {
	const load = "import sys\nif len(sys.argv)>1: sys.path.insert(0,sys.argv[1])\nimport tree_sitter as t,tree_sitter_php,tree_sitter_c_sharp,tree_sitter_dart as d\nt.Parser(t.Language(d.language()))"
	var candidates []string
	if python, err := pythonprovider.Resolve(ctx, root); err == nil {
		candidates = append(candidates, python)
	}
	if runtime.GOOS == "windows" {
		for _, base := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Python"), os.Getenv("ProgramFiles")} {
			if filepath.IsAbs(base) {
				candidates = append(candidates, filepath.Join(base, "Python313", "python.exe"))
			}
		}
	}
	for _, python := range candidates {
		if !isFile(python) || !outside(root, python) {
			continue
		}
		if info, err := os.Stat(bundled); err == nil && info.IsDir() {
			if _, ok := probe(ctx, python, "-I", "-B", "-c", load, bundled); ok {
				return python, bundled
			}
		}
		if _, ok := probe(ctx, python, "-I", "-B", "-c", load); ok {
			return python, ""
		}
	}
	return "", ""
}

// Languages lists the recognized languages without reading any source.
func Languages(ctx context.Context, root string) map[string]bool {
	found := map[string]bool{}
	seen := 0
	_ = filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil || seen > 200000 {
			return filepath.SkipAll
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", ".devdoctor-state", "__pycache__", ".venv", "vendor", "build", "dist", "target", "bin", "obj":
				return filepath.SkipDir
			}
			return nil
		}
		seen++
		if l := architecture.SourceLanguage(d.Name()); l != "" {
			found[l] = true
		}
		return nil
	})
	return found
}
