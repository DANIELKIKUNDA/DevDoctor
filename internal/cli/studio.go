package cli

import (
	"fmt"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

func (r *Runner) runStudio(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, localizedStudio(opts, "devdoctor --project PATH studio [AUTRES_PROJETS...]\nAssistant graphique local ; propose des règles et peut vérifier l’architecture avec DEVDOCTOR_STUDIO_APPROVALS, sans écrire dans le dépôt.", "devdoctor --lang en --project PATH studio [OTHER_PROJECTS...]\nLocal assistant for rule proposals and read-only reviews with DEVDOCTOR_STUDIO_APPROVALS."))
		return ExitOK
	}
	if opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio", "requires --project PATH studio [OTHER_PROJECTS...]; no other options"))
	}
	paths := append([]string{opts.Project}, args...)
	if e := studio.ServeProjects(studio.WithLanguage(r.ctx(), opts.Lang), paths, r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio", localizedStudio(opts, "Liste de projets invalide ou démarrage du Studio impossible", "Invalid project list or local assistant could not start")))
	}
	return ExitOK
}

func (r *Runner) runStudioSetup(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, localizedStudio(opts, "devdoctor studio-setup : assistant interactif de configuration approuvée, hors dépôts.", "devdoctor studio-setup · Interactive setup outside the project."))
		return ExitOK
	}
	if len(args) != 0 || opts.ProjectExplicit || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio-setup", localizedStudio(opts, "utilisez studio-setup sans autre argument", "Run studio-setup without additional arguments")))
	}
	if e := studio.Setup(studio.WithLanguage(r.ctx(), opts.Lang), r.deps.Stdin, r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio-setup", e.Error()))
	}
	return ExitOK
}

func (r *Runner) runStudioOpen(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, localizedStudio(opts, "devdoctor studio-open MANIFESTE_JSON SHA256_APPROUVE", "devdoctor studio-open MANIFEST_JSON APPROVED_SHA256"))
		return ExitOK
	}
	if len(args) != 2 || opts.ProjectExplicit || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio-open", localizedStudio(opts, "fichier d'approbation et empreinte requis", "Approval file and digest required")))
	}
	if e := studio.ServeApproved(studio.WithLanguage(r.ctx(), opts.Lang), args[0], args[1], r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio-open", localizedStudio(opts, "fichier d'approbation ou politique non vérifiable ; Studio non ouvert", "Unable to verify the approval file or policy. Studio did not open")))
	}
	return ExitOK
}

func (r *Runner) runStudioDesktop(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, localizedStudio(opts, "devdoctor studio-desktop : lanceur graphique Windows, choix natif du projet et approbation explicite.", "devdoctor studio-desktop · Windows launcher with native project selection and explicit approval."))
		return ExitOK
	}
	if len(args) != 0 || opts.ProjectExplicit || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio-desktop", localizedStudio(opts, "utilisez studio-desktop sans autre argument", "Run studio-desktop without additional arguments")))
	}
	if e := studio.ServeDesktop(studio.WithLanguage(r.ctx(), opts.Lang), r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio-desktop", e.Error()))
	}
	return ExitOK
}

func localizedStudio(o globalOptions, fr, en string) string {
	if o.Lang == "en" {
		return en
	}
	return fr
}
