package inspect

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Technology struct {
	Name     string   `json:"name"`
	Observed bool     `json:"observed"`
	Evidence []string `json:"evidence,omitempty"`
}

type Module struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

type RepositoryReport struct {
	Root            string         `json:"root"`
	GeneratedAt     time.Time      `json:"generated_at"`
	FileCount       int            `json:"file_count"`
	TestFileCount   int            `json:"test_file_count"`
	ConfigFileCount int            `json:"config_file_count"`
	ByExtension     map[string]int `json:"by_extension"`
	Technologies    []Technology   `json:"technologies"`
	Modules         []Module       `json:"modules"`
	DockerFiles     []string       `json:"docker_files"`
	CIWorkflows     []string       `json:"ci_workflows"`
	PackageFiles    []string       `json:"package_files"`
	Facts           map[string]any `json:"facts"`
}

func Repository(root string) (RepositoryReport, error) {
	report := RepositoryReport{
		Root: filepath.Clean(root), GeneratedAt: time.Now().UTC(),
		ByExtension: map[string]int{}, Facts: map[string]any{},
	}
	seenTech := map[string][]string{}
	moduleSeen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == ".devdoctor-state" || name == "vendor" || name == "dist" || name == "build" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		report.FileCount++
		ext := strings.ToLower(filepath.Ext(path))
		if ext == "" {
			ext = "(none)"
		}
		report.ByExtension[ext]++
		low := strings.ToLower(rel)
		if strings.Contains(low, "test") || strings.Contains(low, "spec") || strings.Contains(low, "__tests__") {
			report.TestFileCount++
		}
		if isConfigFile(low) {
			report.ConfigFileCount++
		}
		base := strings.ToLower(filepath.Base(path))
		switch base {
		case "go.mod":
			seenTech["Go"] = append(seenTech["Go"], rel)
			report.PackageFiles = append(report.PackageFiles, rel)
			if mod := readGoModule(path); mod != "" {
				report.Facts["go_module"] = mod
			}
		case "package.json":
			seenTech["Node.js/TypeScript"] = append(seenTech["Node.js/TypeScript"], rel)
			report.PackageFiles = append(report.PackageFiles, rel)
			for _, tech := range readPackageTechnologies(path) {
				seenTech[tech] = append(seenTech[tech], rel)
			}
		case "package-lock.json", "pnpm-lock.yaml", "yarn.lock":
			report.PackageFiles = append(report.PackageFiles, rel)
		case "dockerfile":
			seenTech["Docker"] = append(seenTech["Docker"], rel)
			report.DockerFiles = append(report.DockerFiles, rel)
		}
		if strings.HasPrefix(low, ".github/workflows/") && (strings.HasSuffix(low, ".yml") || strings.HasSuffix(low, ".yaml")) {
			seenTech["GitHub Actions"] = append(seenTech["GitHub Actions"], rel)
			report.CIWorkflows = append(report.CIWorkflows, rel)
		}
		if strings.Contains(base, "docker-compose") || base == "compose.yml" || base == "compose.yaml" {
			seenTech["Docker"] = append(seenTech["Docker"], rel)
			report.DockerFiles = append(report.DockerFiles, rel)
		}
		if ext == ".go" {
			seenTech["Go"] = append(seenTech["Go"], rel)
		}
		if ext == ".ts" || ext == ".tsx" {
			seenTech["TypeScript"] = append(seenTech["TypeScript"], rel)
		}
		if ext == ".js" || ext == ".mjs" || ext == ".cjs" {
			seenTech["JavaScript"] = append(seenTech["JavaScript"], rel)
		}
		if ext == ".sql" {
			seenTech["SQL"] = append(seenTech["SQL"], rel)
		}
		if kind := moduleKind(rel); kind != "" {
			dir := filepath.ToSlash(filepath.Dir(rel))
			key := kind + "\x00" + dir
			if !moduleSeen[key] {
				moduleSeen[key] = true
				report.Modules = append(report.Modules, Module{Path: dir, Kind: kind})
			}
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	for name, evidence := range seenTech {
		evidence = uniqueSorted(evidence)
		if len(evidence) > 5 {
			evidence = evidence[:5]
		}
		report.Technologies = append(report.Technologies, Technology{Name: name, Observed: true, Evidence: evidence})
	}
	sort.Slice(report.Technologies, func(i, j int) bool { return report.Technologies[i].Name < report.Technologies[j].Name })
	sort.Slice(report.Modules, func(i, j int) bool {
		if report.Modules[i].Kind != report.Modules[j].Kind {
			return report.Modules[i].Kind < report.Modules[j].Kind
		}
		return report.Modules[i].Path < report.Modules[j].Path
	})
	report.DockerFiles = uniqueSorted(report.DockerFiles)
	report.CIWorkflows = uniqueSorted(report.CIWorkflows)
	report.PackageFiles = uniqueSorted(report.PackageFiles)
	return report, nil
}

func isConfigFile(low string) bool {
	base := filepath.Base(low)
	if strings.HasPrefix(base, ".") && strings.Contains(base, "rc") {
		return true
	}
	for _, ext := range []string{".yaml", ".yml", ".json", ".toml", ".ini"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return strings.Contains(low, "config")
}
func moduleKind(rel string) string {
	l := strings.ToLower(rel)
	switch {
	case strings.HasPrefix(l, "internal/"):
		parts := strings.Split(l, "/")
		if len(parts) >= 2 {
			return "internal:" + parts[1]
		}
	case strings.HasPrefix(l, "cmd/"):
		parts := strings.Split(l, "/")
		if len(parts) >= 2 {
			return "command:" + parts[1]
		}
	case strings.HasPrefix(l, "src/"):
		parts := strings.Split(l, "/")
		if len(parts) >= 2 {
			return "src:" + parts[1]
		}
	}
	return ""
}
func readGoModule(path string) string {
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}
func readPackageTechnologies(path string) []string {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil
	}
	var p struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(b, &p) != nil {
		return nil
	}
	all := map[string]bool{}
	for k := range p.Dependencies {
		all[k] = true
	}
	for k := range p.DevDependencies {
		all[k] = true
	}
	var out []string
	for dep := range all {
		switch dep {
		case "typescript":
			out = append(out, "TypeScript")
		case "eslint":
			out = append(out, "ESLint")
		case "vitest":
			out = append(out, "Vitest")
		case "jest":
			out = append(out, "Jest")
		case "@playwright/test", "playwright":
			out = append(out, "Playwright")
		}
	}
	return uniqueSorted(out)
}
func uniqueSorted(in []string) []string {
	set := map[string]bool{}
	for _, x := range in {
		if strings.TrimSpace(x) != "" {
			set[x] = true
		}
	}
	out := make([]string, 0, len(set))
	for x := range set {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}
