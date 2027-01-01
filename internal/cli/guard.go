package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

const guardUsage = "devdoctor [--project PATH] guard [setup | git-hook | agent-hook [claude | codex | cursor | copilot] | ci [BRANCH]]"

func (r *Runner) runHome(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "devdoctor home\n\nOuvre la page de DevDoctor dans le navigateur. / Opens the DevDoctor page in the browser.")
		return ExitOK
	}
	if len(args) != 0 {
		return r.guardError(opts, errors.New("devdoctor home"), ExitUsage)
	}
	if err := studio.ServeHome(r.ctx(), r.deps.Stdout, r.deps.Licence); err != nil {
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
	if opts.Help || len(rest) > 1 || len(rest) == 1 && mode != "ci" && !(mode == "agent-hook" && slices.Contains(guard.Agents, rest[0])) {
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
	// On GitHub there is no buyer's computer: the shared rules stay checked.
	if licence := r.licensed(); licence != nil && mode != "ci" {
		switch mode {
		case "git-hook":
			_ = r.guardError(opts, licence, 0)
			return ExitOK
		case "agent-hook":
			return r.agentWithoutLicence(rest, licence)
		}
		return r.guardError(opts, licence, ExitConfiguration)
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
			steps, err = store.Setup(ctx, d.Path, c, guard.Options{Assistants: true, Agents: setupAgents(), Commits: d.Git})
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
		named := "claude"
		if len(rest) == 1 {
			named = rest[0]
		}
		return r.runAgentHook(opts, store, named)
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
	root, origin := "", "command"
	if mode == "git-hook" {
		root, _, _ = store.Find(opts.Project)
		origin = "git"
		result, err = store.RunStaged(ctx, opts.Project) // the commit, not the disk
	} else {
		prepare()
		root, result, err = store.Run(ctx, opts.Project)
	}
	if err == nil && root != "" {
		store.Record(root, origin, result)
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

// setupAgents installs the end-of-work check of the assistants found here, and
// of Claude Code as before.
func setupAgents() []string {
	found := guard.Detected()
	if !slices.Contains(found, "claude") {
		found = append(found, "claude")
	}
	return found
}

// agentWithoutLicence says that nothing was checked, and lets the work end.
func (r *Runner) agentWithoutLicence(rest []string, licence error) int {
	if len(rest) == 0 || rest[0] == "claude" || rest[0] == "codex" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]string{"systemMessage": "DevDoctor: " + licence.Error()})
	} else {
		fmt.Fprintln(r.deps.Stderr, "DevDoctor:", licence)
	}
	return ExitOK
}

// runAgentHook answers an assistant that finishes its work, in its own dialect.
func (r *Runner) runAgentHook(opts globalOptions, store guard.Store, named string) int {
	turn := guard.Turn{}
	if json.NewDecoder(io.LimitReader(r.deps.Stdin, 8<<20)).Decode(&turn) != nil || turn == nil {
		turn = guard.Turn{}
	}
	ctx := r.ctx()
	root, e, findErr := store.Find(opts.Project)
	host := turn.Host(named, os.Getenv)
	if host != named && findErr == nil && store.Installed(root, host) {
		return ExitOK // this assistant also calls its own hook
	}
	if turn.Again() {
		return ExitOK // one automatic correction round, never an endless loop
	}
	guard.Providers(ctx, opts.Project, guard.Languages(ctx, opts.Project))
	root, result, err := store.Run(ctx, opts.Project)
	if errors.Is(err, guard.ErrNotConfigured) {
		return ExitOK
	}
	reply, warning := map[string]string{}, ""
	if err != nil {
		warning = "DevDoctor: " + err.Error()
	} else {
		store.Record(root, host, result)
		switch {
		case result.State == guard.Orange:
			warning = "DevDoctor (orange): " + result.Summary
		case result.State == guard.Red && !turn.Counted() && !store.FirstReport(root, result):
			warning = "DevDoctor (red): " + result.Summary
		case result.State == guard.Red:
			prompt := result.Prompt(e.Config.Lang == "en")
			if host == "cursor" {
				reply["followup_message"] = prompt
			} else {
				reply["decision"], reply["reason"] = "block", prompt
			}
		}
	}
	if warning != "" {
		if host == "claude" || host == "codex" {
			reply["systemMessage"] = warning
		} else {
			fmt.Fprintln(r.deps.Stderr, warning) // no field for a message there
		}
	}
	if len(reply) > 0 {
		_ = json.NewEncoder(r.deps.Stdout).Encode(reply)
	}
	return ExitOK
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
