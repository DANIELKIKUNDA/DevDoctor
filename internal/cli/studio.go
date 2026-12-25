package cli

import (
	"fmt"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

func (r *Runner) runStudio(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor --project PATH studio\nAssistant graphique local ; prépare une proposition de politique, sans écrire dans le dépôt.")
		return ExitOK
	}
	if len(args) != 0 || opts.Format != "human" || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.studio", "requires --project PATH studio; no other options"))
	}
	s, e := studio.Scan(opts.Project)
	if e != nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.studio", "cannot safely inventory selected project"))
	}
	if e = studio.Serve(r.ctx(), s, r.deps.Stdout); e != nil {
		return r.fail(opts, apperr.New(apperr.CodeInternal, "cli.studio", "local assistant could not start"))
	}
	return ExitOK
}
