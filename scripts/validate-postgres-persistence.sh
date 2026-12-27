#!/usr/bin/env sh
# Real PostgreSQL acceptance: no production services, no Docker, no mock DB.
# Requires PostgreSQL server/client binaries and Python on PATH.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
cd "$ROOT"
go build -trimpath -o "$TMP/devdoctor" ./cmd/devdoctor
cp testdata/persistence-app/application.py testdata/persistence-app/contract.json "$TMP/"
python - "$TMP" <<'PY'
import json, pathlib, sys
p=pathlib.Path(sys.argv[1])
c=json.loads((p/"contract.json").read_text())
for case, field, command in [
 ("memory", "write", "memory"),
 ("fake-read", "read", "fake-read"),
 ("unlogged", "setup", "setup-unlogged"),
]:
    changed=dict(c)
    changed[field]=["python","application.py",command]
    (p/(case+".json")).write_text(json.dumps(changed))
PY
verify() {
  name=$1; expected=$2; phase=$3
  code=0
  "$TMP/devdoctor" --project "$TMP" --format agent-json db persistence "$name.json" > "$TMP/$name-result.json" || code=$?
  test "$code" = "$expected"
  python - "$TMP/$name-result.json" "$expected" "$phase" <<'PY'
import json, sys
d=json.load(open(sys.argv[1]))
expected=int(sys.argv[2])
assert d["exit_code"]==expected
r=d["result"]
assert r["status"]==("pass" if expected==0 else "failed"),r
assert any(s["name"]==sys.argv[3] and s["status"]==("PASS" if expected==0 else "FAIL") for s in r["steps"]),r
assert r["steps"][-1]=={"name":"cleanup","status":"PASS"},r
print(f"{sys.argv[3]}: expected exit {expected}, verified ({r['database_version']})")
PY
}
verify contract 0 fresh-application-read
verify memory 10 independent-db-read
verify fake-read 10 fresh-application-read
verify unlogged 10 permanent-table
printf '%s\n' "PostgreSQL persistence acceptance: 4/4 expected outcomes"
