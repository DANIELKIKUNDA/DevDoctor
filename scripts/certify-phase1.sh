#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

unformatted="$(gofmt -l cmd internal)"
if [[ -n "$unformatted" ]]; then
  echo "gofmt required for:"
  echo "$unformatted"
  exit 1
fi

go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...

mkdir -p bin
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/devdoctor-linux-amd64 ./cmd/devdoctor
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o bin/devdoctor-windows-amd64.exe ./cmd/devdoctor

./bin/devdoctor-linux-amd64 config validate
./bin/devdoctor-linux-amd64 --format agent-json config validate >/tmp/devdoctor-phase1-agent.json
python3 - <<'PY'
import json
with open('/tmp/devdoctor-phase1-agent.json', encoding='utf-8') as f:
    payload = json.load(f)
assert payload['status'] == 'pass'
assert payload['command'] == 'config.validate'
PY

echo "Phase 1 local certification checks: PASS"
