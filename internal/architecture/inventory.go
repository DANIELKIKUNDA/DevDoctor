package architecture

import (
	"path/filepath"
	"sort"
	"strings"
)

// SourceInventory is an accounting of recognizable source files encountered
// outside explicitly pruned technical directories. Pruned directories are listed,
// but file counts within those trees are deliberately unknown.
type SourceInventory struct {
	SourceFiles         int                         `json:"source_files"`
	SupportedFiles      int                         `json:"supported_files"`
	CheckedFiles        int                         `json:"checked_files"`
	UnclassifiedFiles   int                         `json:"unclassified_files"`
	ExcludedFiles       int                         `json:"excluded_files"`
	UnsupportedFiles    int                         `json:"unsupported_files"`
	RejectedFiles       int                         `json:"rejected_files"`
	LimitedFiles        int                         `json:"limited_files"`
	ExcludedDirCount    int                         `json:"excluded_directory_count"`
	ScopeStatus         string                      `json:"scope_status"`
	Languages           map[string]LanguageCoverage `json:"languages"`
	CheckedPaths        []string                    `json:"checked_paths,omitempty"`
	UnclassifiedPaths   []string                    `json:"unclassified_paths,omitempty"`
	ExcludedPaths       []string                    `json:"excluded_paths,omitempty"`
	UnsupportedPaths    []string                    `json:"unsupported_paths,omitempty"`
	RejectedPaths       []string                    `json:"rejected_paths,omitempty"`
	LimitedPaths        []string                    `json:"limited_paths,omitempty"`
	ExcludedDirectories []string                    `json:"excluded_directories,omitempty"`
}

type LanguageCoverage struct {
	Discovered   int `json:"discovered"`
	Checked      int `json:"checked"`
	Unclassified int `json:"unclassified"`
	Excluded     int `json:"excluded"`
	Unsupported  int `json:"unsupported"`
	Rejected     int `json:"rejected"`
	Limited      int `json:"limited"`
}

func newInventory() SourceInventory {
	return SourceInventory{Languages: map[string]LanguageCoverage{}, ScopeStatus: "partial"}
}

// SourceLanguage intentionally lists recognized languages only. No assertion is
// made that unknown extensions, extensionless scripts or templates were analyzed.
func SourceLanguage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".py", ".pyw", ".pyi":
		return "Python"
	case ".go":
		return "Go"
	case ".ts", ".tsx", ".mts", ".cts":
		return "TypeScript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "JavaScript"
	case ".java":
		return "Java"
	case ".kt", ".kts":
		return "Kotlin"
	case ".scala":
		return "Scala"
	case ".cs":
		return "C#"
	case ".fs", ".fsx", ".fsi":
		return "F#"
	case ".vb":
		return "Visual Basic"
	case ".rs":
		return "Rust"
	case ".php":
		return "PHP"
	case ".rb":
		return "Ruby"
	case ".h":
		// A shared header extension alone does not establish a C source file.
		return "C/C++"
	case ".c":
		return "C"
	case ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx":
		return "C++"
	case ".m", ".mm":
		return "Objective-C"
	case ".swift":
		return "Swift"
	case ".dart":
		return "Dart"
	case ".lua":
		return "Lua"
	case ".pl", ".pm":
		return "Perl"
	case ".r":
		return "R"
	case ".sql":
		return "SQL"
	case ".sh", ".bash", ".zsh", ".fish":
		return "Shell"
	case ".ps1", ".psm1", ".psd1":
		return "PowerShell"
	case ".bat", ".cmd":
		return "Batch"
	case ".vue":
		return "Vue"
	case ".svelte":
		return "Svelte"
	case ".html", ".htm":
		return "HTML"
	case ".css", ".scss", ".sass", ".less":
		return "CSS"
	case ".ex", ".exs":
		return "Elixir"
	case ".erl", ".hrl":
		return "Erlang"
	default:
		return ""
	}
}

func technicalDirectory(name string) bool {
	switch name {
	case ".git", "node_modules", ".devdoctor-state", "__pycache__", ".venv":
		return true
	default:
		return false
	}
}

func (i *SourceInventory) discover(rel string, supported bool) {
	lang := SourceLanguage(rel)
	l := i.Languages[lang]
	l.Discovered++
	i.SourceFiles++
	if supported {
		i.SupportedFiles++
	}
	i.Languages[lang] = l
}
func (i *SourceInventory) record(rel, status string) {
	lang := SourceLanguage(rel)
	l := i.Languages[lang]
	switch status {
	case "checked":
		i.CheckedFiles++
		i.CheckedPaths = append(i.CheckedPaths, rel)
		l.Checked++
	case "unclassified":
		i.UnclassifiedFiles++
		i.UnclassifiedPaths = append(i.UnclassifiedPaths, rel)
		l.Unclassified++
	case "unsupported":
		i.UnsupportedFiles++
		i.UnsupportedPaths = append(i.UnsupportedPaths, rel)
		l.Unsupported++
	case "excluded":
		i.ExcludedFiles++
		i.ExcludedPaths = append(i.ExcludedPaths, rel)
		l.Excluded++
	case "rejected":
		i.RejectedFiles++
		i.RejectedPaths = append(i.RejectedPaths, rel)
		l.Rejected++
	case "limited":
		i.LimitedFiles++
		i.LimitedPaths = append(i.LimitedPaths, rel)
		l.Limited++
	}
	i.Languages[lang] = l
}
func (i *SourceInventory) finish() {
	i.ExcludedDirCount = len(i.ExcludedDirectories)
	for _, paths := range [][]string{i.CheckedPaths, i.UnclassifiedPaths, i.UnsupportedPaths, i.ExcludedPaths, i.RejectedPaths, i.LimitedPaths, i.ExcludedDirectories} {
		sort.Strings(paths)
	}
	// "complete" is relative to known sources outside approved/technical
	// exclusions, not a claim about every file or all architectural properties.
	if i.CheckedFiles > 0 && i.UnclassifiedFiles+i.UnsupportedFiles+i.RejectedFiles+i.LimitedFiles == 0 {
		i.ScopeStatus = "complete"
	} else {
		i.ScopeStatus = "partial"
	}
}

func (i SourceInventory) CountsOnly() SourceInventory {
	i.CheckedPaths, i.UnclassifiedPaths, i.UnsupportedPaths, i.ExcludedPaths, i.RejectedPaths, i.LimitedPaths, i.ExcludedDirectories = nil, nil, nil, nil, nil, nil, nil
	return i
}
