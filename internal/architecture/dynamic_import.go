package architecture

import "github.com/DANIELKIKUNDA/DevDoctor/internal/config"

type unverifiableImport struct {
	Line        int    `json:"line"`
	Fingerprint string `json:"fingerprint"`
}

// Unknown expressions are intentionally not guessed or exposed as source.
func addDynamicImportFindings(r *Report, rel, from string, p config.ArchitecturePolicy, imports []unverifiableImport) {
	if !p.DynamicImports {
		return
	}
	severity := "warning"
	if p.DenyUnverifiableDynamicImports {
		severity = "error"
	}
	for _, imp := range imports {
		if severity == "error" {
			r.Violations++
		}
		r.Findings = append(r.Findings, Finding{
			Code: "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE", Severity: severity,
			File: rel, Line: imp.Line, From: from, Fingerprint: imp.Fingerprint,
			Message: "dynamic import target cannot be determined statically",
		})
	}
}
