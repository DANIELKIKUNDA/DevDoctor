#!/usr/bin/env sh
set -eu

BINARY="${DEVDOCTOR_BINARY:-./bin/devdoctor}"
mkdir -p "$(dirname "$BINARY")"
go build -trimpath -o "$BINARY" ./cmd/devdoctor
"$BINARY" config validate
"$BINARY" preflight
"$BINARY" inspect
"$BINARY" check --base HEAD
"$BINARY" run
"$BINARY" certify
"$BINARY" report --agent >/dev/null
"$BINARY" report --human >/dev/null
printf 'DevDoctor self-audit completed successfully.\n'
