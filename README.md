# DevDoctor

> Your AI says it is done. DevDoctor checks.

DevDoctor is a local tool that keeps AI coding assistants inside the architecture you chose. No account, no API key, no code sent anywhere.

## Start in two minutes

1. Start the program: double-click `devdoctor.exe` on Windows, or run `./devdoctor home`. The page opens in your browser.
2. Click **Create a project** or **Protect an existing project**.
3. Keep the recommended settings and click **Enable**.

![Dashboard](docs/captures-v1.1/12-interface-anglaise.png)

From then on, nobody has to ask for a check:

| Moment | What happens |
|---|---|
| While the assistant works | Instructions and a skill tell Codex, Claude Code, Cursor and Copilot to run DevDoctor |
| When the assistant finishes | DevDoctor runs by itself and sends the problems back once. Codex asks for your approval first |
| Before a Git commit | A commit that breaks a rule is refused |
| On GitHub (optional) | A pull request is checked with the rules of its target branch |

Guides: [English](docs/GUIDE-DEBUTANT-EN.md), [français](docs/GUIDE-DEBUTANT-FR.md). Tested versions of the assistants: [docs/COMPATIBILITE-ASSISTANTS.md](docs/COMPATIBILITE-ASSISTANTS.md).

Existing problems are recorded on the first day. Only new ones block. Checked languages: JavaScript, TypeScript, Vue, Svelte, Python, Java, C#, PHP, Dart and Go.

The rest of this page describes the complete engine.

DevDoctor is a local, deterministic-first software project doctor for humans, coding agents and CI. It orchestrates existing development tools, normalizes their results, records evidence and refuses to certify claims it cannot prove.

## V1 capabilities

```text
devdoctor preflight
devdoctor run
devdoctor resume <run-id>
devdoctor diagnose <issue-id>
devdoctor check --base <ref>
devdoctor inspect
devdoctor inspect database
devdoctor certify
devdoctor report --agent
devdoctor report --human
```

The V1 engine includes direct argv process execution, stdout/stderr streaming, startup/idle/hard timeouts, process-tree cancellation, retries, DAG scheduling, preflight, normalized diagnostics, Git change analysis, architecture policies, read-only PostgreSQL inspection, repository inspection, evidence freshness, certification, secret redaction and versioned reports.

## Premium deterministic automation

The Premium branch adds zero-config discovery, incremental impact-aware smart runs, a content-addressed PASS cache, watch/live dashboard, versioned policy packs, CI parity, native supply-chain/SBOM inventory, flaky/performance/health history, PostgreSQL migration-risk analysis, safe Docker sandbox plans, redacted agent handoff packs, deterministic remediation recipes, release gates, maturity levels and checksum-verified updates — still without an LLM or automatic project-source edits.

See `docs/PREMIUM_AUTOMATION.md`, `docs/PREMIUM_TESTING.md`, and `docs/STANDARD_ENVIRONMENTS.md`.

Use `devdoctor db persistence contract.json` for a real isolated PostgreSQL persistence acceptance. See [the persistence contract](docs/PERSISTENCE.md).

## Trust model

DevDoctor is deterministic-first, evidence-first, change-centric, local-first and safe by default. It does not modify audited source code in V1 and needs no paid LLM API. A PASS is not automatically a certification; blocking claims require fresh evidence.

## Quick start for contributors

Go 1.23+ is required to build DevDoctor itself:

```text
go test ./...
go vet ./...
go build -o bin/devdoctor ./cmd/devdoctor
./bin/devdoctor config validate
./bin/devdoctor preflight
./bin/devdoctor run
./bin/devdoctor certify
./bin/devdoctor report --agent
```

Released end-user binaries do not require Go to be installed unless the controlled project itself requires Go.

## Release-candidate status

All ten V1 implementation phases are represented in the current development tree. Linux local validation is performed before delivery. Native Windows/Linux CI and the final real-project acceptance run remain release gates; DevDoctor does not claim those external proofs until they have actually run.

See `docs/QUICKSTART.md`, `docs/ARCHITECTURE.md`, `docs/CONFIGURATION_V1.md`, `docs/ADAPTERS.md`, `docs/CERTIFICATION.md`, `docs/REPORT_AGENT_SCHEMA_V1.md`, and `docs/TROUBLESHOOTING.md`.

## Windows candidate and adoption

See the [French Windows quick start](docs/DEMARRAGE_WINDOWS.md), [GitHub
integration template](docs/INTEGRATION_GITHUB.md), and [independent delivery
gate](docs/UNIFIED_GATE.md). Use local impact-aware feedback during development
and fresh required checks at delivery. ContextForge is optional, not an
installation dependency.

### Configuration and editor integration

`devdoctor --project /path/to/copy studio` opens the optional local browser
assistant for architecture policies and quality/test configuration. It
proposes and validates YAML without running project checks or writing project
files. See [Studio (French)](docs/STUDIO.md).
Windows users can double-click **Ouvrir DevDoctor Studio.cmd** in the
verified RC2 portable package to choose a project or reopen a previously
approved manifest; no manual PowerShell configuration is needed. The
owner must explicitly select the Git reference and confirm the policy.
RC2 reports coverage gaps, supports opt-in recursive layer patterns, and
offers a disposable built-in architecture self-test.
The optional [VS Code extension](docs/EXTENSION_VSCODE.md) displays
architecture findings using an explicitly approved local binary, policy and
Git reference. DevDoctor remains independent of the editor and coding agent.
For a bounded, practical agent workflow, see [Flux agent](docs/FLUX_AGENT.md).

### RC5 complementary reviews

The local Studio and CLI expose optional advisory HTTP route matching,
tenant-scope review, and misplaced business-rule heuristics. These never
substitute for a required architecture gate or behavior tests. The explicit
approved behavior comparator uses independently isolated local Docker
scenarios. See the [French end-user guide](docs/AUDITS_RC5.md) and the
[independent multi-project robot](docs/RC5_PILOT.md).

### RC6 change-aware workflow

Use the existing approved Studio manifest for a read-only compact workflow quick review. For explicitly approved checks on disposable copies, workflow quick-gate selects relevant commands and reports skipped checks. Bounded workflow start / step (or start-gate / step-gate) persists the correction budget; a fresh independent gate is still required before delivery. See [the French guide](docs/FLUX_RC6.md).
