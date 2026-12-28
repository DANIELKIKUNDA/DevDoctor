package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

// Retain error schema v1 and the legacy string details. The aggregate is
// intentionally represented as typed arrays/counts, not a JSON-encoded string.
func (r *Runner) failArchitectureCoverage(opts globalOptions, failure *apperr.Error, coverage *architecture.CoverageDiagnostics) int {
	if coverage == nil {
		return r.fail(opts, failure)
	}
	if opts.Format != "agent-json" {
		code := r.fail(opts, failure)
		if opts.Lang == "en" {
			englishCoverage(r.deps.Stderr, coverage)
		} else {
			printCoverageDiagnostics(r.deps.Stderr, coverage)
		}
		return code
	}
	details := make(map[string]any, len(failure.Details)+12)
	for key, value := range failure.Details {
		details[key] = value
	}
	details["files"] = coverage.Files
	details["files_total"] = coverage.FilesTotal
	details["files_omitted"] = coverage.FilesOmitted
	details["baseline_files"] = coverage.BaselineFiles
	details["baseline_files_total"] = coverage.BaselineFilesTotal
	details["baseline_scan_complete"] = coverage.BaselineScanComplete
	details["current_files"] = coverage.CurrentFiles
	details["current_files_total"] = coverage.CurrentFilesTotal
	details["current_scan_complete"] = coverage.CurrentScanComplete
	details["directories"] = coverage.Directories
	details["directories_total"] = coverage.DirectoriesTotal
	details["directories_omitted"] = coverage.DirectoriesOmitted
	_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{
		"schema_version": 1, "status": "error",
		"error": map[string]any{"code": string(apperr.CodeOf(failure)), "message": safeErrorMessage(failure), "details": details},
	})
	return exitCodeFor(failure)
}

func printCoverageDiagnostics(w io.Writer, c *architecture.CoverageDiagnostics) {
	if c == nil {
		return
	}
	fmt.Fprintf(w, "\nCouverture stricte : %d fichier(s) non classé(s), %d dossier(s) concerné(s).\n", c.FilesTotal, c.DirectoriesTotal)
	fmt.Fprintf(w, "Référence : %d ; code actuel : %d (chemins uniques, le même fichier peut apparaître dans les deux).\n", c.BaselineFilesTotal, c.CurrentFilesTotal)
	if !c.BaselineScanComplete || !c.CurrentScanComplete {
		fmt.Fprintln(w, "ATTENTION : l’analyse d’au moins un arbre n’est pas terminée ; les comptes affichés sont des minimums observés.")
	}
	inBaseline, inCurrent := map[string]bool{}, map[string]bool{}
	for _, f := range c.BaselineFiles {
		inBaseline[f] = true
	}
	for _, f := range c.CurrentFiles {
		inCurrent[f] = true
	}
	for _, d := range c.Directories {
		fmt.Fprintf(w, "\nDossier %q : %d fichier(s)\n", d.Directory, d.FilesTotal)
		for _, f := range d.Files {
			origin := "code actuel"
			if inBaseline[f] {
				origin = "référence"
				if inCurrent[f] {
					origin = "référence et code actuel"
				}
			}
			fmt.Fprintf(w, "  - %q (%s)\n", f, origin)
		}
		if d.FilesOmitted > 0 {
			fmt.Fprintf(w, "  %d fichier(s) supplémentaire(s) non affiché(s).\n", d.FilesOmitted)
		}
		fmt.Fprint(w, "  Choix à valider : classer dans une couche")
		if len(d.LayerChoices) > 0 {
			fmt.Fprintf(w, " (%s)", strings.Join(d.LayerChoices, ", "))
		}
		if d.LayerChoicesOmitted > 0 {
			fmt.Fprintf(w, " et %d autre(s)", d.LayerChoicesOmitted)
		}
		fmt.Fprintln(w, " ou exclure explicitement si le fichier est réellement hors périmètre.")
	}
	if c.FilesOmitted > 0 || c.DirectoriesOmitted > 0 {
		fmt.Fprintf(w, "%d fichier(s) et %d dossier(s) non affichés (limite ou chemin non exposable).\n", c.FilesOmitted, c.DirectoriesOmitted)
	}
	fmt.Fprintln(w, "Aucune règle ni référence n’a été modifiée. Toute proposition doit être relue et approuvée par le responsable.")
}
