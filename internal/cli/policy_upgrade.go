package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

func (r *Runner) runPolicyUpgrade(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor --project PATH [--format agent-json] architecture propose-upgrade MANIFESTE SHA256 NOUVELLE_PROPOSITION_YAML")
		return ExitOK
	}
	if len(args) != 3 || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.architecture.propose-upgrade", "manifest, SHA-256 and new external proposal YAML required; no baseline selection"))
	}
	preview, e := studio.ProposeApprovedPolicyUpgrade(r.ctx(), opts.Project, args[0], args[1], args[2])
	if e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.architecture.propose-upgrade", e.Error()))
	}
	if opts.Format == "agent-json" {
		if e = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "architecture.propose-upgrade", "status": "proposal", "exit_code": ExitOK, "result": preview}); e != nil {
			return ExitInternal
		}
	} else {
		printPolicyUpgrade(r.deps.Stdout, preview)
	}
	return ExitOK
}
func printPolicyUpgrade(w io.Writer, p architecture.PolicyUpgradePreview) {
	fmt.Fprintln(w, "DevDoctor | PROPOSITION NON APPROUVÉE (aucune règle active modifiée)")
	fmt.Fprintf(w, "Ancienne politique SHA-256 : %s\nNouvelle proposition SHA-256 : %s\n", p.ApprovedSHA256, p.ProposalSHA256)
	for _, c := range p.Changes {
		fmt.Fprintf(w, "  %s :\n    avant : %s\n    après : %s\n", c.Path, c.Before, c.After)
	}
	coverage := func(label string, c architecture.ProposalCoverage) {
		if !c.Verified {
			fmt.Fprintf(w, "%s : NON VÉRIFIÉ (%s)\n", label, c.Diagnostic)
			return
		}
		fmt.Fprintf(w, "%s : %d fichiers analysés ; %d non classés ; %d exclus\n", label, c.Inventory.CheckedFiles, c.Inventory.UnclassifiedFiles, c.Inventory.ExcludedFiles)
	}
	coverage("Avant", p.Before)
	coverage("Après", p.After)
	for _, warning := range p.Warnings {
		fmt.Fprintln(w, "ATTENTION :", warning)
	}
	fmt.Fprintln(w, "Nouveau fichier :", p.SavedPath)
	fmt.Fprintln(w, "Relisez la proposition. Aucune approbation ni référence Git n'a été créée.")
}

func printPolicyAdvisories(w io.Writer, advisories []architecture.ComparisonAdvisory) {
	for _, a := range advisories {
		if strings.HasPrefix(a.Code, "ARCH_POLICY_") {
			fmt.Fprintf(w, "[WARNING] %s : %s\n", a.Code, a.Message)
		}
	}
}
