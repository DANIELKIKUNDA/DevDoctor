package architecture

import (
	"path"
	"sort"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const maxCoverageDiagnosticFiles = 100
const maxCoverageLayerChoices = 50

// CoverageDiagnostics aggregates strict-scope unclassified files without
// adopting any new rules. Counts are unique project-relative paths observed
// in each tree. If a scan did not complete, its counts are lower bounds;
// consumers must display that limitation. Paths exceeding the display limit
// or failing diagnostic-path validation are counted but not exposed.
type CoverageDiagnostics struct {
	Files                []string                    `json:"files"`
	FilesTotal           int                         `json:"files_total"`
	FilesOmitted         int                         `json:"files_omitted"`
	BaselineFiles        []string                    `json:"baseline_files"`
	BaselineFilesTotal   int                         `json:"baseline_files_total"`
	BaselineScanComplete bool                        `json:"baseline_scan_complete"`
	CurrentFiles         []string                    `json:"current_files"`
	CurrentFilesTotal    int                         `json:"current_files_total"`
	CurrentScanComplete  bool                        `json:"current_scan_complete"`
	Directories          []CoverageDirectoryProposal `json:"directories"`
	DirectoriesTotal     int                         `json:"directories_total"`
	DirectoriesOmitted   int                         `json:"directories_omitted"`
}

// CoverageDirectoryProposal lists review choices, not inferred approval.
// Neither classifying nor excluding a path modifies the pinned policy.
type CoverageDirectoryProposal struct {
	Directory           string   `json:"directory"`
	Files               []string `json:"files"`
	FilesTotal          int      `json:"files_total"`
	FilesOmitted        int      `json:"files_omitted"`
	BaselineFilesTotal  int      `json:"baseline_files_total"`
	CurrentFilesTotal   int      `json:"current_files_total"`
	LayerChoices        []string `json:"layer_choices"`
	LayerChoicesOmitted int      `json:"layer_choices_omitted"`
	Options             []string `json:"options"`
}

func aggregateCoverage(policy config.ArchitecturePolicy, baseline, current Report, baselineComplete, currentComplete bool) *CoverageDiagnostics {
	// Legacy policies still have group-level coverage and can report partial
	// inventories, but do not gain any new strict-scope diagnostics.
	if len(policy.CoverageScope) == 0 {
		return nil
	}
	paths := map[string]uint8{}
	add := func(report Report, origin uint8) {
		for _, f := range report.Findings {
			if f.Code == "ARCH_COVERAGE_UNCLASSIFIED" && f.Severity == "error" && f.File != "" {
				paths[f.File] |= origin
			}
		}
	}
	const baselineOrigin, currentOrigin = 1, 2
	add(baseline, baselineOrigin)
	add(current, currentOrigin)
	if len(paths) == 0 {
		return nil
	}

	layers := make([]string, 0, len(policy.Groups))
	for name := range policy.Groups {
		layers = append(layers, name)
	}
	sort.Strings(layers)
	displayLayers := layers
	if len(displayLayers) > maxCoverageLayerChoices {
		displayLayers = displayLayers[:maxCoverageLayerChoices]
	}

	result := &CoverageDiagnostics{
		Files: []string{}, BaselineFiles: []string{}, CurrentFiles: []string{}, Directories: []CoverageDirectoryProposal{},
		FilesTotal: len(paths), BaselineScanComplete: baselineComplete, CurrentScanComplete: currentComplete,
	}
	all := make([]string, 0, len(paths))
	for rel := range paths {
		all = append(all, rel)
	}
	sort.Strings(all)
	dirs := map[string]*CoverageDirectoryProposal{}
	for _, rel := range all {
		origin := paths[rel]
		dir := path.Dir(rel)
		p, exists := dirs[dir]
		if !exists {
			p = &CoverageDirectoryProposal{Directory: dir, Files: []string{}, LayerChoices: displayLayers,
				LayerChoicesOmitted: len(layers) - len(displayLayers), Options: []string{"classify", "exclude"}}
			dirs[dir] = p
		}
		p.FilesTotal++
		if origin&baselineOrigin != 0 {
			result.BaselineFilesTotal++
			p.BaselineFilesTotal++
		}
		if origin&currentOrigin != 0 {
			result.CurrentFilesTotal++
			p.CurrentFilesTotal++
		}
		// Keep the exact same safe path boundary as single-file diagnostics.
		if len(result.Files) >= maxCoverageDiagnosticFiles || !safeDiagnosticPath(rel) {
			continue
		}
		result.Files = append(result.Files, rel)
		p.Files = append(p.Files, rel)
		if origin&baselineOrigin != 0 {
			result.BaselineFiles = append(result.BaselineFiles, rel)
		}
		if origin&currentOrigin != 0 {
			result.CurrentFiles = append(result.CurrentFiles, rel)
		}
	}
	dirNames := make([]string, 0, len(dirs))
	for name := range dirs {
		dirNames = append(dirNames, name)
	}
	sort.Strings(dirNames)
	for _, name := range dirNames {
		p := dirs[name]
		if len(p.Files) == 0 {
			continue
		}
		p.FilesOmitted = p.FilesTotal - len(p.Files)
		result.Directories = append(result.Directories, *p)
	}
	result.FilesOmitted = result.FilesTotal - len(result.Files)
	result.DirectoriesTotal = len(dirs)
	result.DirectoriesOmitted = result.DirectoriesTotal - len(result.Directories)
	return result
}
