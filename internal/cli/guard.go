package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

const guardUsage = "devdoctor [--project PATH] guard [setup | git-hook | agent-hook | ci [BRANCH]]"

func (r *Runner) runHome(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.guardError(opts, errors.New("devdoctor home"), ExitUsage)
	}
	if err := studio.ServeHome(r.ctx(), r.deps.Stdout); err != nil {
		return r.guardError(opts, err, ExitConfiguration)
	}
	return ExitOK
}

func (r *Runner) guardError(opts globalOptions, err error, code int) int {
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]string{"state": "error", "summary": err.Error()})
	} else {
		fmt.Fprintln(r.deps.Stderr, "DevDoctor:", err)
	}
	return code
}

// runGuard is what assistants, Git and GitHub call. Errors are never a pass,
// except in the two hooks, which must not lock the user out of the project.
func (r *Runner) runGuard(opts globalOptions, args []string) int {
	mode, rest := "", args
	if len(args) > 0 {
		mode, rest = args[0], args[1:]
	}
	if opts.Help || len(rest) > 1 || len(rest) == 1 && mode != "ci" {
		fmt.Fprintln(r.deps.Stdout, guardUsage)
		if opts.Help {
			return ExitOK
		}
		return ExitUsage
	}
	store, err := guard.DefaultStore()
	if err != nil {
		return r.guardError(opts, err, ExitConfiguration)
	}
	ctx := r.ctx()
	en := opts.Lang == "en"
	prepare := func() { guard.Providers(ctx, opts.Project, guard.Languages(ctx, opts.Project)) }
	switch mode {
	case "setup":
		// First use only. An assistant cannot replace rules that already exist,
		// even from another settings folder. Setup checks it again.
		root, err := guard.Canonical(opts.Project)
		if err == nil {
			if now, before := guard.Existing(ctx, root); now || before {
				err = guard.ErrRulesExist
			}
		}
		var d studio.Detection
		if err == nil {
			d, err = studio.Detect(ctx, opts.Project, en)
		}
		if err == nil && d.New {
			err = errors.New("empty project: open DevDoctor to choose the rules / projet vide : ouvrez DevDoctor pour choisir les règles")
		}
		var c guard.Config
		if err == nil {
			c, _, err = d.Settings(studio.SetupRequest{Model: d.Models[0].ID, Level: "standard"}, en)
		}
		var steps []guard.Step
		if err == nil {
			steps, err = store.Setup(ctx, d.Path, c, guard.Options{Assistants: true, Commits: d.Git})
		}
		if err != nil {
			return r.guardError(opts, err, ExitConfiguration)
		}
		if opts.Format != "agent-json" {
			for _, s := range steps {
				mark := "OK "
				if !s.Done {
					mark = "-- "
				}
				fmt.Fprintln(r.deps.Stdout, mark+s.Name, s.Note)
			}
		}
	case "", "git-hook":
	case "agent-hook":
		var input struct {
			Active bool `json:"stop_hook_active"`
		}
		_ = json.NewDecoder(io.LimitReader(r.deps.Stdin, 8<<20)).Decode(&input)
		if input.Active {
			return ExitOK // one automatic correction round, never an endless loop
		}
		prepare()
		_, result, err := store.Run(ctx, opts.Project)
		_, e, _ := store.Find(opts.Project)
		english := e.Config.Lang == "en"
		reply := map[string]string{}
		switch {
		case errors.Is(err, guard.ErrNotConfigured):
			return ExitOK
		case err != nil:
			reply["systemMessage"] = "DevDoctor: " + err.Error()
		case result.State == guard.Red:
			reply["decision"], reply["reason"] = "block", result.Prompt(english)
		case result.State == guard.Orange:
			reply["systemMessage"] = "DevDoctor (orange): " + result.Summary
		default:
			return ExitOK
		}
		_ = json.NewEncoder(r.deps.Stdout).Encode(reply)
		return ExitOK
	case "ci":
		ref := ""
		if len(rest) == 1 {
			ref = rest[0]
		}
		prepare()
		result, err := guard.RunCI(ctx, opts.Project, ref)
		if err != nil {
			return r.guardError(opts, err, ExitConfiguration)
		}
		return r.guardResult(opts, result)
	default:
		return r.guardError(opts, errors.New(guardUsage), ExitUsage)
	}
	var result guard.Result
	if mode == "git-hook" {
		result, err = store.RunStaged(ctx, opts.Project) // the commit, not the disk
	} else {
		prepare()
		_, result, err = store.Run(ctx, opts.Project)
	}
	if err != nil {
		if mode == "git-hook" {
			_ = r.guardError(opts, err, 0)
			return ExitOK
		}
		if errors.Is(err, guard.ErrNotConfigured) {
			err = fmt.Errorf("%w. devdoctor guard setup", err)
		}
		return r.guardError(opts, err, ExitConfiguration)
	}
	code := r.guardResult(opts, result)
	if mode == "git-hook" && code == ExitBlocked {
		return ExitOK // shown, not blocking
	}
	return code
}

func (r *Runner) guardResult(opts globalOptions, result guard.Result) int {
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(result)
	} else {
		names := map[string]string{guard.Green: "GREEN / VERT", guard.Orange: "ORANGE", guard.Red: "RED / ROUGE"}
		fmt.Fprintf(r.deps.Stdout, "DevDoctor  %s\n%s\n", names[result.State], result.Summary)
		for _, i := range result.Issues {
			where := i.File
			if i.Line > 0 {
				where = fmt.Sprintf("%s:%d", i.File, i.Line)
			}
			fmt.Fprintf(r.deps.Stdout, "\n%s  %s\n%s\n%s\n", map[string]string{guard.Red: "RED", guard.Orange: "ORANGE"}[i.Level], where, i.Title, i.Fix)
		}
	}
	switch result.State {
	case guard.Red:
		return ExitCheckFailed
	case guard.Orange:
		return ExitBlocked
	}
	return ExitOK
}
