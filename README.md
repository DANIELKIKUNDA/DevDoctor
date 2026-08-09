# DevDoctor

DevDoctor is a local, deterministic-first software project diagnostic, audit, orchestration, evidence, and certification CLI.

## Product contract

DevDoctor V1 is:

- implemented in **Go**;
- **CLI-first** and local-first;
- deterministic-first and evidence-first;
- designed to orchestrate existing tools instead of reimplementing them;
- safe by default and non-destructive in V1;
- distributed as standalone binaries for Windows and Linux, with macOS targeted for release when validated;
- usable without any paid LLM API.

Target commands for V1 include:

```text
devdoctor preflight
devdoctor inspect
devdoctor run
devdoctor diagnose
devdoctor check
devdoctor certify
devdoctor report
```

Development proceeds in ten certifiable phases. A later phase must never be used to hide a blocking gap from an earlier phase.

## Current status

Phase 1 — Foundation is the first implementation phase. Until a phase is certified, its capabilities must not be presented as production-complete.

## Repository

Canonical product decisions and phase rules are documented under `docs/`. Runtime state belongs in `.devdoctor-state/` and is ignored by Git.

## Phase 1 quick start

With Go 1.23+ installed for development:

```text
go test ./...
go build -o devdoctor ./cmd/devdoctor
./devdoctor config validate
./devdoctor --format agent-json config validate
```

The shipped end-user binary will not require Go to be installed.

See `docs/CONFIGURATION_V1.md`, `docs/EXIT_CODES.md`, and `docs/PHASE_01_FOUNDATION.md` for the frozen Foundation contracts.
