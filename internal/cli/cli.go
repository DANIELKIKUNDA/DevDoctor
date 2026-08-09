package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/logging"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/ports"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

type Dependencies struct {
	FS     ports.FileSystem
	Stdout io.Writer
	Stderr io.Writer
}

type globalOptions struct {
	Project string
	Profile string
	Format  string
	Verbose bool
	Help    bool
}

type Runner struct {
	deps Dependencies
}

func New(deps Dependencies) *Runner {
	return &Runner{deps: deps}
}

func (r *Runner) Run(args []string) int {
	opts, commandArgs, err := parseGlobalOptions(args)
	if err != nil {
		return r.fail(opts, err)
	}
	if len(commandArgs) == 0 {
		if opts.Help {
			printRootHelp(r.deps.Stdout)
			return ExitOK
		}
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli", "a command is required; use --help for usage"))
	}

	switch commandArgs[0] {
	case "help":
		printRootHelp(r.deps.Stdout)
		return ExitOK
	case "version":
		if opts.Help {
			printVersionHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.version", "version does not accept positional arguments"))
		}
		return r.runVersion(opts)
	case "config":
		if opts.Help && len(commandArgs) == 1 {
			printConfigHelp(r.deps.Stdout)
			return ExitOK
		}
		return r.runConfig(opts, commandArgs[1:])
	default:
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli", fmt.Sprintf("unknown command %q", commandArgs[0])))
	}
}

func (r *Runner) runVersion(opts globalOptions) int {
	info := version.Current()
	if opts.Format == "agent-json" {
		payload := map[string]any{
			"schema_version": 1,
			"command":        "version",
			"status":         "pass",
			"version":        info.Version,
			"commit":         info.Commit,
			"build_date":     info.Date,
		}
		return writeJSON(r.deps.Stdout, payload)
	}
	fmt.Fprintf(r.deps.Stdout, "DevDoctor %s (commit %s, built %s)\n", info.Version, info.Commit, info.Date)
	return ExitOK
}

func (r *Runner) runConfig(opts globalOptions, args []string) int {
	if len(args) == 0 {
		if opts.Help {
			printConfigHelp(r.deps.Stdout)
			return ExitOK
		}
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.config", "config subcommand is required; available: validate"))
	}
	if args[0] != "validate" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.config", fmt.Sprintf("unknown config subcommand %q", args[0])))
	}
	if len(args) != 1 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.config.validate", "config validate does not accept positional arguments"))
	}
	if opts.Help {
		printConfigValidateHelp(r.deps.Stdout)
		return ExitOK
	}

	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	if opts.Verbose {
		logger := logging.New(r.deps.Stderr, logging.Options{Level: "debug", Format: resolved.Config.Logging.Format})
		logger.Debug("configuration validated",
			"project_id", resolved.Config.Project.ID,
			"profile", resolved.Profile,
			"config", resolved.ConfigPath,
		)
	}

	if opts.Format == "agent-json" {
		checkIDs := make([]string, 0, len(resolved.Config.Checks))
		for id := range resolved.Config.Checks {
			checkIDs = append(checkIDs, id)
		}
		sort.Strings(checkIDs)
		payload := map[string]any{
			"schema_version": 1,
			"command":        "config.validate",
			"status":         "pass",
			"config_version": resolved.Config.Version,
			"project": map[string]any{
				"id":   resolved.Config.Project.ID,
				"name": resolved.Config.Project.Name,
				"root": resolved.Root,
			},
			"profile":      resolved.Profile,
			"max_parallel": resolved.MaxParallel,
			"check_count":  len(checkIDs),
			"check_ids":    checkIDs,
		}
		return writeJSON(r.deps.Stdout, payload)
	}

	profile := resolved.Profile
	if profile == "" {
		profile = "(none)"
	}
	fmt.Fprintln(r.deps.Stdout, "DevDoctor configuration: VALID")
	fmt.Fprintf(r.deps.Stdout, "Project: %s (%s)\n", resolved.Config.Project.Name, resolved.Config.Project.ID)
	fmt.Fprintf(r.deps.Stdout, "Schema: %d\n", resolved.Config.Version)
	fmt.Fprintf(r.deps.Stdout, "Profile: %s\n", profile)
	fmt.Fprintf(r.deps.Stdout, "Checks declared: %d\n", len(resolved.Config.Checks))
	fmt.Fprintf(r.deps.Stdout, "State directory: %s\n", resolved.StateDir)
	return ExitOK
}

func (r *Runner) fail(opts globalOptions, err error) int {
	code := exitCodeFor(err)
	if opts.Format == "agent-json" {
		appError, ok := apperr.As(err)
		payload := map[string]any{
			"schema_version": 1,
			"status":         "error",
			"error": map[string]any{
				"code":    string(apperr.CodeOf(err)),
				"message": safeErrorMessage(err),
			},
		}
		if ok && len(appError.Details) > 0 {
			payload["error"].(map[string]any)["details"] = appError.Details
		}
		_ = json.NewEncoder(r.deps.Stdout).Encode(payload)
		return code
	}
	fmt.Fprintf(r.deps.Stderr, "Error [%s]: %s\n", apperr.CodeOf(err), safeErrorMessage(err))
	if appError, ok := apperr.As(err); ok {
		if reason := appError.Details["reason"]; reason != "" {
			fmt.Fprintf(r.deps.Stderr, "Reason: %s\n", reason)
		}
	}
	return code
}

func safeErrorMessage(err error) string {
	if appError, ok := apperr.As(err); ok {
		return appError.Error()
	}
	return "internal error"
}

func writeJSON(w io.Writer, value any) int {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return ExitInternal
	}
	return ExitOK
}

func parseGlobalOptions(args []string) (globalOptions, []string, error) {
	opts := globalOptions{Project: ".", Format: "human"}
	remaining := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			remaining = append(remaining, args[i+1:]...)
			break
		}
		if arg == "--help" || arg == "-h" {
			opts.Help = true
			continue
		}
		if arg == "--verbose" || arg == "-v" {
			opts.Verbose = true
			continue
		}
		if strings.HasPrefix(arg, "--project=") {
			opts.Project = strings.TrimPrefix(arg, "--project=")
			continue
		}
		if arg == "--project" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--project requires a path")
			}
			i++
			opts.Project = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--profile=") {
			opts.Profile = strings.TrimPrefix(arg, "--profile=")
			continue
		}
		if arg == "--profile" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--profile requires a name")
			}
			i++
			opts.Profile = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--format=") {
			opts.Format = strings.TrimPrefix(arg, "--format=")
			continue
		}
		if arg == "--format" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--format requires human or agent-json")
			}
			i++
			opts.Format = args[i]
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return opts, nil, apperr.New(apperr.CodeUsage, "cli", fmt.Sprintf("unknown option %q", arg))
		}
		remaining = append(remaining, arg)
	}

	opts.Project = strings.TrimSpace(opts.Project)
	if opts.Project == "" {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--project cannot be empty")
	}
	if strings.ContainsRune(opts.Project, '\x00') {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--project contains an invalid NUL byte")
	}
	if strings.ContainsRune(opts.Profile, '\x00') {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--profile contains an invalid NUL byte")
	}
	switch strings.ToLower(strings.TrimSpace(opts.Format)) {
	case "human", "text":
		opts.Format = "human"
	case "agent-json", "json":
		opts.Format = "agent-json"
	default:
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--format must be human or agent-json")
	}
	if abs, err := filepath.Abs(opts.Project); err == nil {
		opts.Project = abs
	}
	return opts, remaining, nil
}
