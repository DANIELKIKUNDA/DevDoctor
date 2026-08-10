# DevDoctor Premium Testing Strategy

The Premium test program is designed to maximize deterministic evidence, not to claim exhaustive proof. No non-trivial systems program can enumerate every possible OS/process/filesystem/tool state.

## Required local matrix

Before a Premium candidate is packaged:

```text
gofmt -l .
git diff --check
go vet ./...
go test -count=1 ./...
go test -shuffle=on -count=5 ./...
go test -race -count=1 ./...
```

Coverage is measured and reported, never used as a substitute for behavior evidence.

## Fuzz targets

Short deterministic certification fuzz campaigns exercise high-risk parsers and path boundaries:

- PostgreSQL SQL statement splitting/risk scanning;
- discovery identifier/path safety;
- cache identifier/key safety;
- SHA-256 release manifest parsing.

Longer fuzz campaigns may be run before major releases.

## Failure-path scenarios

Tests cover, among others:

- corrupt persisted state/cache/manifest;
- path traversal and symlink escape attempts;
- missing external executables;
- provider/version drift;
- cached PASS artifact provenance;
- dependency blocking semantics;
- cancellation and timeouts;
- human/agent JSON exit-code parity;
- sensitive-file detection and redaction;
- database destructive-pattern false positives inside SQL strings/comments;
- stale/healed flaky history;
- performance regressions;
- untracked Git changes;
- generated config validation and no-overwrite behavior;
- impact-proven cache reuse versus conservative generic checks.

## Cross-platform gates

Source is cross-built with `CGO_ENABLED=0` for:

- linux/amd64
- linux/arm64
- windows/amd64
- windows/arm64
- darwin/amd64
- darwin/arm64

Cross-build is a portability signal, **not** a replacement for native Windows/macOS execution.

The real GitHub Actions matrix executes tests on Ubuntu, Windows and macOS, plus Linux race and TypeScript acceptance jobs. `feat/**` branches are included so Premium itself is validated before merge.

## Premium self-certification

Use:

```text
./scripts/certify-premium.sh
```

or on Windows PowerShell:

```powershell
.\scripts\certify-premium.ps1
```

The scripts are non-destructive with respect to project source and prior runtime history. They validate formatting, Git diff, vet, tests, optional race detector, native build, config, preflight, inspect, change analysis, two incremental smart runs, certification, SBOM, CI parity, health/dashboard/status, handoff and local release gate.

Set `DEVDOCTOR_SKIP_RACE=1` only when the race detector is already an independent CI gate. This does not convert the skipped proof into a PASS.

## External acceptance still required

Before a production release, obtain evidence for:

- native Windows process-tree cancellation/atomic replacement/path behavior;
- real GitHub Actions jobs;
- each external provider actually claimed by the release (Docker, PostgreSQL/psql, Redis, Semgrep, Gitleaks, Trivy, k6, npm/pnpm/Node and GitHub CLI as applicable).

Provider acceptance should include a happy path and a controlled failure path and should verify parser, normalized diagnostic, evidence linkage and redaction.
