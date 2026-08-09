# Phase 1 — Foundation

## Mission

Establish a small, strict, cross-platform Go foundation without implementing Phase 2's execution engine prematurely.

## Delivered

- Go module with no runtime third-party dependencies.
- CLI bootstrap and complete Phase 1 help.
- Strict versioned `.devdoctor/devdoctor.yaml` loader.
- Explicit configuration defaults and profile resolution.
- Structured command specification (`executable` + `args`) frozen for later runner use.
- Typed application errors with stable error codes.
- Human and `agent-json` output modes.
- Structured logging foundation using the Go standard library.
- Cryptographically random run/check execution identifiers.
- Minimal filesystem port plus local OS adapter.
- Atomic run-state writer with restrictive default permissions.
- Unit and integration-style CLI/config/filesystem/state tests.
- Native CI matrix for Windows and Linux plus Linux race detection.
- Reproducible Phase 1 certification scripts.

## Explicitly not claimed in Phase 1

The following belong to later phases and are intentionally not presented as implemented:

- process execution engine;
- stdout/stderr streaming;
- timeout/idle timeout enforcement;
- process tree cancellation;
- retries;
- DAG scheduling;
- tool adapters and parsers;
- preflight environment diagnosis;
- Git/change analysis;
- architecture policy evaluation;
- PostgreSQL doctor;
- evidence/certification engine;
- final human/agent reports.

The root configuration already describes checks so Phase 2 can consume a stable contract, but Phase 1 never pretends to execute them.

## Acceptance criteria

Phase 1 is accepted when all of the following are true:

1. `go test ./...` passes.
2. `go vet ./...` passes.
3. `go test -race ./...` passes on Linux.
4. `gofmt -l cmd internal` returns no files.
5. Linux amd64 binary builds.
6. Windows amd64 binary cross-builds and is also built/tested natively in CI.
7. `devdoctor config validate` accepts the repository's own configuration.
8. `devdoctor --format agent-json config validate` emits one valid JSON document and no decorative prose.
9. malformed/hostile configuration fixtures are rejected deterministically.
10. runtime-state and build artifacts are not tracked by Git.

## Phase exit

The phase is not certified solely because Linux tests pass locally. Windows native CI/local validation remains a required cross-platform evidence item before the branch is merged to `main`.
