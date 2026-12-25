package cli

import (
	"encoding/json"
	"fmt"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/gate"
)

func (r *Runner) runGate(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "Usage: devdoctor --project PATH --format agent-json gate TRUSTED_MANIFEST_JSON MANIFEST_SHA256")
		return ExitOK
	}
	if len(args) != 2 || opts.Scope != "" || opts.Profile != "" || opts.Base != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.gate", "requires trusted manifest and SHA-256; baseline is pinned inside manifest"))
	}
	p, e := gate.Load(opts.Project, args[0], args[1])
	if e != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.gate", "invalid trusted gate manifest", e))
	}
	rep := gate.Run(r.ctx(), p)
	code := ExitOK
	if rep.Status == "failed" {
		code = ExitCheckFailed
	} else if rep.Status != "pass" {
		code = ExitBlocked
	}
	if opts.Format == "agent-json" {
		if e = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "gate", "status": rep.Status, "exit_code": code, "result": rep}); e != nil {
			return ExitInternal
		}
	} else {
		fmt.Fprintf(r.deps.Stdout, "DevDoctor gate: %s\n", rep.Status)
		for _, s := range rep.Stages {
			fmt.Fprintf(r.deps.Stdout, "  %s %s (%s) %s\n", s.Status, s.ID, s.Category, s.Detail)
			for _, f := range s.Findings {
				fmt.Fprintf(r.deps.Stdout, "    %s %s:%d\n", f.Code, f.File, f.Line)
			}
		}
		if rep.Architecture != nil {
			for _, a := range rep.Architecture.Actions {
				fmt.Fprintf(r.deps.Stdout, "  %s %s:%d %s\n", a.Code, a.File, a.Line, a.Correction)
			}
		}
	}
	return code
}
