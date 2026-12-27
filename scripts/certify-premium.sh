#!/usr/bin/env sh
set -eu

# DevDoctor Premium local certification. This script is intentionally non-destructive:
# it never deletes prior evidence/cache and never modifies audited project source files.
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"

# GitHub checks a pull request out at its synthetic merge commit with detached
# HEAD. Give only that verified CI snapshot a local branch so the release gate
# still rejects detached HEAD in ordinary project use. Nothing is pushed.
if [ "${GITHUB_ACTIONS:-}" = "true" ] && [ "${GITHUB_EVENT_NAME:-}" = "pull_request" ] &&
   ! git symbolic-ref -q HEAD >/dev/null; then
  test -n "${GITHUB_SHA:-}" && test "$(git rev-parse HEAD)" = "$GITHUB_SHA"
  git switch -c "devdoctor-ci-pr-${GITHUB_RUN_ID:?}-${GITHUB_RUN_ATTEMPT:-1}"
fi

BIN_DIR="${DEVDOCTOR_CERT_BIN_DIR:-bin}"
BIN="$BIN_DIR/devdoctor-premium-cert"
mkdir -p "$BIN_DIR"

printf '%s\n' '== DevDoctor Premium: format =='
UNFORMATTED=$(gofmt -l .)
if [ -n "$UNFORMATTED" ]; then
  printf 'gofmt required:\n%s\n' "$UNFORMATTED" >&2
  exit 1
fi

git diff --check

printf '%s\n' '== DevDoctor Premium: static analysis =='
go vet ./...

printf '%s\n' '== DevDoctor Premium: deterministic tests =='
go test -count=1 ./...

if [ "${DEVDOCTOR_SKIP_RACE:-0}" != "1" ]; then
  printf '%s\n' '== DevDoctor Premium: race detector =='
  go test -race -count=1 ./...
fi

printf '%s\n' '== DevDoctor Premium: build =='
CGO_ENABLED=0 go build -trimpath -o "$BIN" ./cmd/devdoctor

printf '%s\n' '== DevDoctor Premium: optional VS Code extension acceptance =='
# Node is a test prerequisite here, not a dependency of the DevDoctor binary.
DEVDOCTOR_TEST_BINARY="$(cd "$(dirname "$BIN")" && pwd)/$(basename "$BIN")" node --test extensions/vscode/test/*.test.js

printf '%s\n' '== DevDoctor Premium: self contracts =='
"$BIN" --format agent-json config validate
"$BIN" --format agent-json preflight
"$BIN" --format agent-json inspect
"$BIN" --base HEAD --format agent-json check

printf '%s\n' '== DevDoctor Premium: incremental/cache acceptance =='
"$BIN" --format agent-json smart-run
"$BIN" --format agent-json smart-run

printf '%s\n' '== DevDoctor Premium: evidence/certification =='
"$BIN" --format agent-json certify
"$BIN" --format agent-json supply-chain sbom
"$BIN" --format agent-json ci parity
"$BIN" --format agent-json health
"$BIN" --format agent-json dashboard
"$BIN" --format agent-json status
"$BIN" --format agent-json handoff

printf '%s\n' '== DevDoctor Premium: local release gate =='
"$BIN" --format agent-json release check

printf '%s\n' '== DevDoctor Premium: Git integrity =='
git fsck --full --no-reflogs
git diff --check

printf '%s\n' 'DevDoctor Premium local certification: PASS'
