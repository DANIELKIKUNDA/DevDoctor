# Phase 10 — Agent integration and release

Phase 10 closes the V1 product contract: stable machine/human reporting, redaction, exit codes, adapter registry, provider fingerprints, bounded parsing, self-audit, a real TypeScript acceptance fixture, cross-platform CI and tagged binary release automation.

## Local release-candidate gates

Before Phase 10 is committed, the development tree must pass:

- `gofmt` / clean diff formatting;
- `go test ./...`;
- `go vet ./...`;
- `go test -race ./...` on Linux;
- Linux, Windows amd64, macOS amd64 and macOS arm64 builds;
- DevDoctor self-audit;
- controlled TypeScript failure → normalized diagnostic → correction → certification;
- Git transport reconstruction with identical final tree.

## External release gates

Local completion is not final production certification. The final candidate still requires evidence that cannot be honestly manufactured in the Linux sandbox:

- native Windows execution and process-tree behavior;
- GitHub Actions matrix on Windows/Linux/macOS;
- external provider runs for tools actually installed/configured in the validation environment (Docker, PostgreSQL, Semgrep, Gitleaks, Trivy, k6 and GitHub integration as applicable);
- independent review of the code and CI that actually reached GitHub.

A production V1 tag is created only after those gates are green or an explicitly documented product policy marks a non-blocking provider as not applicable.
