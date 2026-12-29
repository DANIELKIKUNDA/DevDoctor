package architecture

// RepairBrief is a compact, advisory projection of a fresh DeltaReport.
// It deliberately does not repeat baseline findings, source text, or SQL.
type RepairBrief struct {
	Base                 string               `json:"base_commit"`
	Head                 string               `json:"head_commit"`
	PolicySHA256         string               `json:"policy_sha256"`
	CurrentTree          string               `json:"current_tree"`
	Coverage             *CoverageDiagnostics `json:"coverage_diagnostics,omitempty"`
	Inventory            SourceInventory      `json:"inventory"`
	Advisories           []ComparisonAdvisory `json:"advisories,omitempty"`
	ContextCheckedFiles  int                  `json:"context_checked_files,omitempty"`
	ReadOnlyCheckedFiles int                  `json:"read_only_checked_files,omitempty"`
	CheckedFiles         int                  `json:"checked_files"`
	ExistingCount        int                  `json:"existing_count"`
	NewCount             int                  `json:"new_count"`
	ResolvedCount        int                  `json:"resolved_count"`
	ActionsOmitted       int                  `json:"actions_omitted,omitempty"`
	Actions              []RepairItem         `json:"actions"`
	Warnings             []RepairItem         `json:"warnings,omitempty"`
	Verification         []string             `json:"verification"`
}

type RepairItem struct {
	Code       string `json:"code"`
	File       string `json:"file,omitempty"`
	Line       int    `json:"line,omitempty"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
	Import     string `json:"import,omitempty"`
	Correction string `json:"correction"`
}

func Brief(d DeltaReport) RepairBrief {
	b := RepairBrief{
		Base: d.Base, Head: d.Head, PolicySHA256: d.PolicySHA256, CurrentTree: d.CurrentTree, Coverage: d.Coverage, Inventory: d.Current.Inventory.CountsOnly(), Advisories: d.Advisories,
		ContextCheckedFiles: d.Current.ContextCheckedFiles, CheckedFiles: d.Current.CheckedFiles, ReadOnlyCheckedFiles: d.Current.ReadOnlyCheckedFiles, ExistingCount: len(d.Existing), NewCount: len(d.New),
		ResolvedCount: len(d.Resolved), Actions: make([]RepairItem, 0, len(d.New)),
		Verification: []string{
			"Re-run architecture repair with the same trusted base and policy digest; require exit 0.",
			"Preserve behavior and run impacted tests and existing project gates.",
			"Do not change the policy, baseline, waivers or gate to suppress a finding.",
		},
	}
	visibleUnclassified := map[string]bool{}
	if d.Coverage != nil {
		for _, rel := range d.Coverage.Files {
			visibleUnclassified[rel] = true
		}
	}
	for _, f := range d.New {
		if d.Coverage != nil && f.Code == "ARCH_COVERAGE_UNCLASSIFIED" && !visibleUnclassified[f.File] {
			b.ActionsOmitted++
			continue
		}
		b.Actions = append(b.Actions, RepairItem{
			Code: f.Code, File: f.File, Line: f.Line, From: f.From, To: f.To,
			Import: f.Import, Correction: correction(f.Code),
		})
	}
	for _, f := range d.Current.Findings {
		if f.Severity == "warning" {
			b.Warnings = append(b.Warnings, RepairItem{
				Code: f.Code, File: f.File, Line: f.Line, From: f.From, To: f.To,
				Import: f.Import, Correction: correction(f.Code),
			})
		}
	}
	return b
}

func correction(code string) string {
	switch code {
	case "ARCH_TS_UNVERIFIED":
		return "Review the imported helper, computed method, dynamic SQL or analysis limit. Use an explicit, tested read operation."
	case "ARCH_TS_CLOCK":
		return "Pass in the time or inject a clock controlled by the caller."
	case "ARCH_TS_RANDOM":
		return "Generate the random value outside this calculation and pass it in."
	case "ARCH_TS_ENV":
		return "Validate configuration at startup and inject the required setting."
	case "ARCH_TS_EFFECTS_EMPTY":
		return "Check the group and paths. No JavaScript or TypeScript file was analyzed for this rule."
	case "ARCH_REACHABLE_FORBIDDEN":
		return "Break the prohibited import path. Inspect re-exports and move implementation behind an approved port."
	case "ARCH_FILE_CYCLE":
		return "Remove a cycle edge by extracting a shared contract or inverting the dependency."
	case "ARCH_DEPENDENCY_FORBIDDEN", "ARCH_IMPORT_FORBIDDEN":
		return "Depend on an allowed port or domain abstraction; put technical implementation and wiring in the authorized outer layer."
	case "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE":
		return "Use a literal import target or an explicit reviewed dependency mapping; the analyzer cannot infer a computed target."
	case "ARCH_HTTP_FORBIDDEN":
		return "Move direct HTTP calls into an authorized network adapter behind a port; preserve authorization, errors and timeouts."
	case "ARCH_SQL_FORBIDDEN":
		return "Move SQL to a persistence adapter behind a port; preserve parameters, transaction and tenant scope."
	case "ARCH_AMBIGUOUS_GROUP", "ARCH_AMBIGUOUS_TARGET":
		return "Resolve the ambiguous source or import classification; request policy-owner review if the intended boundary is unclear."
	case "ARCH_TS_CQRS_WRITE", "ARCH_CQRS_WRITE_FORBIDDEN", "ARCH_CQRS_ORM_WRITE_FORBIDDEN":
		return "Keep this query/read adapter read-only; move the mutation to a command-side adapter behind an allowed port and retain transaction and tenant rules."
	case "ARCH_CONTEXT_EDGE_FORBIDDEN":
		return "Do not couple these bounded contexts directly; use an approved integration contract or request review of the context map."
	case "ARCH_CONTEXT_PRIVATE_IMPORT":
		return "Use the target context's declared public contract; do not import its private domain or infrastructure internals."
	case "ARCH_CONTEXT_UNCLASSIFIED", "ARCH_CONTEXT_AMBIGUOUS", "ARCH_CONTEXT_OUTSIDE_SCOPE", "ARCH_CONTEXT_UNCLASSIFIED_TARGET", "ARCH_CONTEXT_AMBIGUOUS_TARGET", "ARCH_CONTEXT_EMPTY_COVERAGE", "ARCH_CONTEXT_PUBLIC_EMPTY":
		return "Restore the declared context ownership and public-contract coverage; request policy-owner review if the boundary is intentionally changing."
	case "ARCH_COVERAGE_UNCLASSIFIED", "ARCH_COVERAGE_SCOPE_EMPTY", "ARCH_COVERAGE_EXCLUSION_OVERLAP", "ARCH_COVERAGE_UNSUPPORTED", "ARCH_COVERAGE_LIMITED":
		return "Review the declared scope and approved classification/provider; do not suppress uncovered sources."
	case "ARCH_CQRS_UNCLASSIFIED":
		return "Restore the intended architecture group classification or request policy-owner review."
	case "ARCH_CQRS_EMPTY_COVERAGE":
		return "Restore analyzed read-only Python files for this path pattern; do not weaken the policy."
	case "ARCH_EMPTY_COVERAGE":
		return "Restore analyzed source coverage for the configured group; do not bypass it."
	case "ARCH_NONREGULAR_SOURCE":
		return "Restore a regular source file within the worktree."
	case "ARCH_IMPORT_CYCLE":
		return "Inspect the full delta for cycle details; break the dependency cycle using an allowed abstraction."
	default:
		return "Inspect the full delta and reproduce the finding before changing code."
	}
}
