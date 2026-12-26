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

func (r *Runner) runStudioSetup(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor studio-setup : assistant interactif de configuration approuvée, hors dépôts.")
		return ExitOK
	}
	if len(args) != 0 || opts.ProjectExplicit || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio-setup", "utilisez studio-setup sans autre argument"))
	}
	if e := studio.Setup(r.ctx(), r.deps.Stdin, r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio-setup", e.Error()))
	}
	return ExitOK
}

func (r *Runner) runStudioOpen(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor studio-open MANIFESTE_JSON SHA256_APPROUVE")
		return ExitOK
	}
	if len(args) != 2 || opts.ProjectExplicit || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio-open", "fichier d'approbation et empreinte requis"))
	}
	if e := studio.ServeApproved(r.ctx(), args[0], args[1], r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio-open", "fichier d'approbation ou politique non vérifiable ; Studio non ouvert"))
	}
	return ExitOK
}

func (r *Runner) runStudioDesktop(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor studio-desktop : lanceur graphique Windows, choix natif du projet et approbation explicite.")
		return ExitOK
	}
	if len(args) != 0 || opts.ProjectExplicit || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio-desktop", "utilisez studio-desktop sans autre argument"))
	}
	if e := studio.ServeDesktop(r.ctx(), r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio-desktop", e.Error()))
	}
	return ExitOK
}
