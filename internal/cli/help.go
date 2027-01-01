package cli

import (
	"fmt"
	"io"
)

func printRootHelp(w io.Writer) {
	fmt.Fprint(w, `DevDoctor — deterministic software project doctor

Usage:
  devdoctor [global options] <command>

Start here:
  home              Open DevDoctor in the browser: choose a project, accept, done
  guard             Check the project with its approved rules (used by AI assistants)

Commands:
  config validate   Strictly validate .devdoctor/devdoctor.yaml
  preflight         Verify environment readiness before expensive checks
  run               Execute configured checks through the deterministic DAG engine
  discover          Detect project technologies and propose deterministic checks
  init              Preview or explicitly write a discovered DevDoctor configuration
  impact            Compute which checks are affected by Git changes
  smart-run         Incremental run with content-addressed PASS cache reuse
  cache             Inspect or prune deterministic check cache
  ci parity         Compare local DevDoctor checks/tool versions with GitHub Actions
  supply-chain      Inventory dependencies, risky tracked files, and generate SBOM
  flaky             Analyze historical instability across persisted runs
  performance       Record, ingest, and compare deterministic performance baselines
  health            Show longitudinal run/check health
  dashboard         Compact terminal quality dashboard; optional live watch mode
  handoff           Build a compact redacted agent handoff ZIP
  policy            List/show/install built-in deterministic policy packs
  sandbox           Plan or execute an isolated Docker check
  watch             Watch files and trigger smart validation after debounce
  release check     Evaluate local release gates without overstating external proof
  db risk           Statically classify PostgreSQL migration risks without executing SQL
  db persistence    Verify a configured application write/read using disposable PostgreSQL
  remedy            Show deterministic remediation recipes; never auto-edit project code
  status            Compute DevDoctor maturity level
  update verify     Verify a binary against a SHA-256 release manifest
  update check      Ask whether a newer version was published
  licence           Show the trial or the key; "licence activate KEY" enters one
  resume <run-id>   Resume only checks whose previous evidence is not reusable
  diagnose <id>     Show a normalized diagnostic and raw-artifact reference
  check             Analyze Git changes and configured architecture policies
  gate               Run a pinned unified architecture, security, quality and persistence gate
  workflow quick|quick-gate|start|step  Targeted approved checks and bounded correction cycle
  audit routes|tenants|business  Independent static advisories (not certification)
  audit expected EXPECTED SHA256 OBSERVED  Compare supplied results to pinned expectations
  audit behavior CONTRACT SHA256  Compare explicitly approved isolated behavior scenarios
  architecture self-test  Test built-in isolated architecture traps
  architecture delta Compare architecture debt against a pinned Git commit and policy
  architecture repair Generate a compact correction brief from a fresh pinned delta
  architecture review Localized summary or stable agent JSON; uses approved pins
  architecture propose-upgrade Prepare new external policy; never replace approval
  studio            Local visual assistant for architecture policy proposals
  studio-desktop    Launch the Windows graphical Studio
  studio-setup      Guided approval of external architecture rules
  studio-open       Open saved approved project list with SHA-256
  inspect           Inventory the repository; 'inspect database' inspects PostgreSQL
  certify           Evaluate claims against fresh evidence
  report [run-id]   Render the versioned agent JSON or human Markdown report
  version           Print DevDoctor build information
  help              Show this help

Global options:
  --lang fr|en              Architecture output language (DEVDOCTOR_LANG)
  --project <path>          Project root (default: current directory)
  --profile <name>          Execution profile override
  --timings                Emit architecture phase durations on stderr (JSON in agent mode)
  --format <format>         human | agent-json (json is accepted as an alias)
  --base <git-ref>          Baseline for change analysis
  --scope <patterns>        Comma-separated path patterns for declared scope
  --human                   Human report output (report command)
  --agent                   Agent JSON output (report command)
  --verbose, -v             Emit diagnostic logs to stderr
  --help, -h                Show help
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

Runs preflight first, then executes configured checks without shell interpolation.
Dependencies, parallelism, retries, startup/idle/hard timeouts, cancellation and
process trees are handled explicitly. Completed output is normalized, redacted,
bound to fresh evidence, and persisted as report-agent.json/report-human.md.
`)
}

func printResumeHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] resume <run-id>

Recomputes current fingerprints. PASS/SKIPPED checks are reused only when their
prior evidence remains fresh; stale or incomplete checks are executed again.
`)
}

func printDiagnoseHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: devdoctor [global options] diagnose <issue-id>

Loads a persisted normalized diagnostic by stable issue id. The compact output
contains provider, rule/code, location, message, quality, and raw artifact.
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
validation weakening, removed test code, out-of-scope files, and configured
architecture boundaries/waivers.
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
blocking claim is not satisfied by its explicit policy. Matching run reports are refreshed with the verdict.
`)
}

func printReportHelp(w io.Writer) {
	fmt.Fprint(w, `Usage:
  devdoctor [global options] report [run-id] --human
  devdoctor [global options] report [run-id] --agent

Without a run id, the latest persisted run is selected. Human output is Markdown.
Agent output uses versioned schema_version=1 JSON. Reports redact known/common
credentials and include raw-output versus agent-output context-reduction metrics.
`)
}
