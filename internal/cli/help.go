package cli

import (
	"fmt"
	"io"
)

func printRootHelp(w io.Writer) {
	fmt.Fprint(w, `DevDoctor — deterministic software project doctor

Usage:
  devdoctor [global options] <command>

Commands available through Phase 2:
  config validate   Validate .devdoctor/devdoctor.yaml without modifying the project
  run               Execute configured checks through the deterministic DAG engine
  resume <run-id>   Resume incomplete/failed checks from a persisted run
  diagnose <id>     Show a normalized diagnostic and its raw-artifact reference
  preflight         Verify environment readiness before expensive checks
  check             Analyze Git changes against a baseline
  inspect           Inventory the repository; 'inspect database' inspects PostgreSQL
  certify           Evaluate claims against fresh evidence
  version           Print DevDoctor build information
  help              Show this help

Global options:
  --project <path>          Project root (default: current directory)
  --profile <name>          Execution profile override
  --format <format>         human | agent-json (json is accepted as an alias)
  --base <git-ref>          Baseline for change analysis
  --scope <patterns>        Comma-separated path patterns for declared scope
  --verbose, -v             Emit diagnostic logs to stderr
  --help, -h                Show help

Later V1 commands (preflight, diagnose, check, inspect, certify, report) are
introduced only in their implementation phases.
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

func printRunHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] run

Executes configured checks without shell interpolation, respecting dependencies,
parallelism, retries, startup/idle/hard timeouts, cancellation, and process trees.
`)
}

func printResumeHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] resume <run-id>

Reuses completed PASS/SKIPPED checks from a persisted run and re-executes the
remaining checks. Phase 9 adds evidence-freshness invalidation before reuse.
`)
}

func printDiagnoseHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] diagnose <issue-id>

Loads a persisted normalized diagnostic by stable issue id. The compact output
contains the provider, rule/code, location, message, quality, and raw artifact.
`)
}

func printPreflightHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] preflight

Checks configured tools/versions, environment-variable presence, TCP services,
project paths, state-directory writability, disk space, OS and architecture.
Secret values are never emitted.
`)
}

func printCheckHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] check [--base REF] [--scope PATTERN,...]

Analyzes changed files, dependency/lockfiles, migrations, CI/security/deploy zones,
validation weakening, removed test code, and files outside the declared scope.
`)
}

func printInspectHelp(w io.Writer) {
	fmt.Fprint(w, `Usage:
  devdoctor [global options] inspect
  devdoctor [global options] inspect database

Repository inspection reports observed technologies, modules, tests, configuration,
Docker and CI facts. Database inspection is structural and read-only by default.
`)
}

func printCertifyHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] certify

Loads the versioned certification policy, recomputes current fingerprints, marks
stale evidence conservatively, evaluates all claims, and refuses CERTIFIED when a
blocking claim is not proven.
`)
}
