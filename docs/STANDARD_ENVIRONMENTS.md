# DevDoctor Standard Environments

DevDoctor Premium is designed so the released binary has no mandatory Go runtime dependency. Go is required only to build/contribute to DevDoctor or when the audited project itself uses Go.

## Contributor baseline

Recommended contributor environment:

- Go 1.23.x or newer compatible 1.x release validated by CI;
- Git 2.40+;
- Windows 11 x64, current Ubuntu LTS, or supported macOS;
- UTF-8 filesystem/content;
- project paths may contain spaces;
- no administrator/root privilege required for normal DevDoctor operation.

On Windows, PowerShell 7 is recommended for contributor scripts, although the compiled CLI itself does not require PowerShell.

## VS Code for Go

Install the official `Go` extension (`golang.go`). Through `Go: Install/Update Tools`, install at least:

- `gopls` — language server;
- `dlv` — Delve debugger;
- `staticcheck` — additional static analysis;
- `goimports` — formatting/import organization;
- `gofumpt` — optional stricter formatting.

`YAML` by Red Hat is useful for `.devdoctor/*.yaml`. Docker/GitHub extensions are optional conveniences, not DevDoctor runtime requirements.

## External providers

Provider tools are optional until a project config/policy requires them. Typical installations include Node/npm/pnpm, Docker, PostgreSQL `psql`, Redis tooling, Semgrep, Gitleaks, Trivy, k6 and GitHub CLI `gh`.

Preflight detects required executables and versions before expensive runs. Absence is reported as `BLOCKED`/not-ready rather than converted into a test failure or a false PASS.

## Portability rules

Premium code follows these defaults:

- commands are direct executable + argv, not implicit shell strings;
- project working directories cannot escape the project root;
- runtime state is project-local unless explicitly opted out;
- atomic state replacement has OS-specific implementations;
- Windows process trees use Windows-specific termination logic;
- Docker bind mounts avoid drive-letter colon parsing;
- symlinked discovery/dependency/migration files outside the project are not followed;
- generated/state/vendor/build directories are excluded from content watches and fingerprints where appropriate;
- machine JSON carries explicit schema/status/exit code.

These rules maximize portability but do not justify claiming a platform as certified before a native execution gate has passed.
