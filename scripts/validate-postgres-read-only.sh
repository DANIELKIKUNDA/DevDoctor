#!/usr/bin/env sh
# Requires PostgreSQL binaries, Go, and Python with SQLAlchemy/psycopg on PATH.
# All database roles, data and tables are disposable.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
cd "$ROOT"
go build -trimpath -o "$TMP/devdoctor" ./cmd/devdoctor
cp testdata/persistence-orm/application.py testdata/persistence-orm/contract.json "$TMP/"
python - "$TMP" <<'PY'
import json, pathlib, sys
p=pathlib.Path(sys.argv[1])
c=json.loads((p/"contract.json").read_text())
for name, field, command in [("public-write", "setup", "setup-public-write"), ("mutating-reader", "read", "read-mutates")]:
    variant=dict(c)
    variant[field]=["python", "application.py", command]
    (p/(name+".json")).write_text(json.dumps(variant))
PY
verify() {
  name=$1; expected=$2; phase=$3
  code=0
  "$TMP/devdoctor" --project "$TMP" --format agent-json db persistence "$name.json" > "$TMP/$name-result.json" || code=$?
  cat "$TMP/$name-result.json"
  test "$code" = "$expected"
  python - "$TMP/$name-result.json" "$expected" "$phase" <<'PY'
import json, sys
d=json.load(open(sys.argv[1]))
expected=int(sys.argv[2])
assert d["exit_code"]==expected
r=d["result"]
assert r["status"]==("pass" if expected==0 else "failed"),r
assert any(s["name"]==sys.argv[3] and s["status"]==("PASS" if expected==0 else "FAIL") for s in r["steps"]),r
if expected==0:
    assert all({"name":"read-only-denies-"+verb,"status":"PASS"} in r["steps"] for verb in ("insert","update","delete"))
assert r["steps"][-1]=={"name":"cleanup","status":"PASS"},r
PY
}
verify contract 0 read-only-postcondition
verify public-write 10 read-only-enforcement
verify mutating-reader 10 fresh-application-read
printf '%s\n' "PostgreSQL read-only acceptance: 3/3 expected outcomes"
