# DevDoctor Premium Automation

DevDoctor Premium extends the V1 deterministic/evidence-first engine without adding an LLM, a mandatory server, or automatic modification of audited source code.

## Premium commands

```text
devdoctor discover
devdoctor init [write]
devdoctor impact --base <ref>
devdoctor smart-run --base <ref>
devdoctor cache stats
devdoctor cache prune [duration]
devdoctor ci parity
devdoctor supply-chain [sbom]
devdoctor flaky
devdoctor performance record|ingest|compare
devdoctor health
devdoctor dashboard [watch]
devdoctor handoff [run-id]
devdoctor policy list|show|install
devdoctor sandbox plan|run
devdoctor watch [once]
devdoctor db risk
devdoctor db persistence <contract.json>
devdoctor remedy list|<issue-id>
devdoctor release check
devdoctor status
devdoctor update verify
```

Premium machine commands use `schema_version: 2` and preserve the same exit-code truth as human output. A JSON payload that says `fail`, `blocked`, `not-certified`, `timeout`, `cancelled`, or `error` cannot silently return exit code 0.

## Zero-config discovery

`discover` identifies project facts from manifests and conventional files. `init write` generates a strict V1 configuration only when `.devdoctor/devdoctor.yaml` does not already exist. Discovery is deterministic and deliberately conservative. Symlinks are not followed outside the project.

## Incremental Doctor

`impact` maps Git changes to configured adapters. `smart-run` combines that plan with a content-addressed PASS cache.

A previous PASS may be reused only when one of these is true:

1. its exact content/provider cache key still matches; or
2. the provider/command fingerprint is unchanged **and** deterministic impact analysis proves the current change does not affect that check.

Unknown adapters and `generic` checks are conservative: changes select them rather than assuming they are unrelated. Global manifests, lockfiles, DevDoctor policies and CI workflow changes broaden validation.

Cached results never impersonate new stdout/stderr artifacts. Artifact paths, byte counts, timestamps and duration from the originating run are stripped before reuse.

## Watch and dashboard

`watch` polls project content without third-party filesystem dependencies, ignores generated/state directories, debounces bursts, and triggers smart validation. A failed validation is displayed but does not silently terminate the watch loop.

`dashboard watch` is an interactive human stream showing run health, flaky checks, cache size and performance regressions. Machine JSON intentionally rejects the live stream; agents should call `dashboard` repeatedly instead.

## Policy packs

Built-in packs are versioned and installed below `.devdoctor/policies/<pack-id>/`. Every installed pack writes `pack.json` containing the pack version and SHA-256 for each policy file.

Current packs:

- `go-strict`
- `typescript-backend`
- `vue-frontend`
- `release-hardened`

Installation does not overwrite existing policies unless explicitly requested.

## CI Parity Doctor

`ci parity` reads GitHub Actions workflow facts and compares configured DevDoctor checks and Go/Node/Python versions with the local environment. The parser is intentionally a conservative workflow reader rather than a full YAML execution engine; ambiguity is reported, not guessed.

## Supply Chain Doctor

The native supply-chain layer inventories declared dependencies, lockfiles and tracked sensitive files. It can emit a CycloneDX 1.5 document marked `declared-dependencies-only` so the report cannot be mistaken for a resolved/transitive SBOM.

DevDoctor continues to rely on adapters such as Trivy/Gitleaks for their specialized security engines rather than reimplementing them.

## Database migration risk

`db risk` performs static, read-only analysis of configured PostgreSQL migration files. It flags destructive or operationally risky patterns such as DROP, TRUNCATE, unbounded DML, blocking index creation and potentially locking type/nullability changes. It does not execute SQL.

The SQL splitter is PostgreSQL-aware enough to ignore comments, quoted strings and dollar-quoted function bodies for these deterministic patterns. Findings are risk evidence, not proof that a migration is safe in production.

## Flaky and performance history

`flaky` classifies outcome transitions and retry-flakiness. `release check` uses a bounded recent run window so a repaired historical flake does not poison releases forever, while instability inside the active window remains blocking.

`performance` stores append-only samples and compares the newest value with the median previous baseline. Regressions above the configured threshold return a failing process exit code.

## Handoff pack

`handoff` produces a compact, redacted ZIP for a coding agent. It contains only the current summary, diagnostics/evidence/preflight/report when present, changed files, reproduction steps and bounded tails of relevant failing/flaky logs. It validates persisted artifact paths before reading them, preventing a tampered run state from exfiltrating arbitrary files.

## Sandbox

`sandbox plan` produces a Docker execution plan with source mounted read-only, network disabled by default, read-only container root, and temporary writable paths under `/tmp`. Windows drive-letter paths are represented with Docker `--mount`, avoiding `-v C:\...` ambiguity.

`sandbox run` is explicit; DevDoctor does not silently move checks into containers.

## Release Doctor and maturity

`release check` evaluates local gates: Git cleanliness, named branch, latest run, evidence ledger, fresh certification, recent flaky state, performance, supply chain and SBOM. External Windows/CI/provider gates remain `PENDING` until actually demonstrated.

Maturity levels are:

```text
UNPROVEN
CONFIGURED
READY
VERIFIED
CERTIFIED
RELEASE_CANDIDATE
RELEASE_READY
```

A local machine can truthfully reach `RELEASE_CANDIDATE`. `RELEASE_READY` requires the external native/CI/provider gates; DevDoctor never converts absence of those proofs into PASS.

## Update verification

`update verify` checks a binary against a SHA-256 manifest. It accepts Unix/Windows path separators and rejects conflicting duplicate manifest entries. Premium does not perform a silent network self-update.

## Unified delivery gate

Use the [pinned unified gate](UNIFIED_GATE.md) for a single fresh verdict
combining architecture, security, quality and applicable PostgreSQL
persistence checks under an externally approved manifest.
