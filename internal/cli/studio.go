package cli

import (
	"fmt"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

func (r *Runner) runStudio(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor --project PATH studio [AUTRES_PROJETS...]\nAssistant graphique local ; propose des règles et peut vérifier l’architecture avec DEVDOCTOR_STUDIO_APPROVALS, sans écrire dans le dépôt.")
		return ExitOK
	}
	if opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio", "requires --project PATH studio [OTHER_PROJECTS...]; no other options"))
	}
	paths := append([]string{opts.Project}, args...)
	if e := studio.ServeProjects(r.ctx(), paths, r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio", "invalid project list or local assistant could not start"))
	}
	return ExitOK
}
