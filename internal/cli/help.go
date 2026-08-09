package cli

import (
	"fmt"
	"io"
)

func printRootHelp(w io.Writer) {
	fmt.Fprint(w, `DevDoctor — deterministic software project doctor

Usage:
  devdoctor [global options] <command>

Foundation commands:
  config validate   Validate .devdoctor/devdoctor.yaml without modifying the project
  version           Print DevDoctor build information
  help              Show this help

Global options:
  --project <path>          Project root (default: current directory)
  --profile <name>          Execution profile override
  --format <format>         human | agent-json (json is accepted as an alias)
  --verbose, -v             Emit diagnostic logs to stderr
  --help, -h                Show help

V1 target commands such as preflight, run, diagnose, check, inspect, certify,
and report are introduced only in their certified implementation phases.
`)
}

func printVersionHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [--format human|agent-json] version

Print version, commit, and build date. This command does not load project configuration.
`)
}

func printConfigHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] config <subcommand>

Subcommands:
  validate   Strictly load and validate .devdoctor/devdoctor.yaml
`)
}

func printConfigValidateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [--project PATH] [--profile NAME] [--format human|agent-json] config validate

The command is read-only. It rejects unknown schema keys, unsupported YAML features,
unsafe shell-command strings, invalid durations, unknown check dependencies, and
unsupported configuration versions.
`)
}
