#!/usr/bin/env sh
# Uses the external trusted TypeScript provider from the existing CI job.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
BINARY=${DEVDOCTOR_BINARY:-"$ROOT/bin/devdoctor"}
if [ ! -x "$BINARY" ]; then
  mkdir -p "$(dirname "$BINARY")"
  (cd "$ROOT" && go build -trimpath -o "$BINARY" ./cmd/devdoctor)
fi
if [ -z "${DEVDOCTOR_TYPESCRIPT_MODULE:-}" ]; then
  DEVDOCTOR_TYPESCRIPT_MODULE="$(npm root -g)/typescript/lib/typescript.js"
  export DEVDOCTOR_TYPESCRIPT_MODULE
fi
TMP=$(mktemp -d)
OUT=$(mktemp -d)
trap 'rm -rf "$TMP" "$OUT"' EXIT HUP INT TERM
mkdir -p "$TMP/src/domain" "$TMP/src/infra"
printf 'export const db = {};\n' > "$TMP/src/infra/db.ts"
printf 'export const model = {};\n' > "$TMP/src/domain/model.ts"
(
 cd "$TMP"
 git init -q
 git add .
 git -c user.name=Acceptance -c user.email=acceptance@example.invalid commit -qm baseline
)
BASE=$(git -C "$TMP" rev-parse HEAD)
cat > "$OUT/policy.yaml" <<'YAML'
version: 1
require_coverage: true
typescript_ast: true
groups:
  domain:
    paths: ["src/domain/**"]
  infra:
    paths: ["src/infra/**"]
rules:
  domain:
    deny: ["infra"]
    deny_typescript_http: true
YAML
DIGEST=$(node -e 'process.stdout.write(require("node:crypto").createHash("sha256").update(require("node:fs").readFileSync(process.argv[1])).digest("hex"))' "$OUT/policy.yaml")
cat > "$TMP/src/domain/model.ts" <<'TS'
// import ignored from "../infra/db"
const text = "require('../infra/db')"
const real = import("../infra/db")
export { db } from "../infra/db"
const remote = fetch("https://example.invalid");
const browser = new globalThis.XMLHttpRequest();
function local(fetch: (s: string) => string) { return fetch("port"); }
TS
code=0
"$BINARY" --project "$TMP" --base "$BASE" --format agent-json architecture repair "$OUT/policy.yaml" "$DIGEST" > "$OUT/bad.json" || code=$?
test "$code" = 10
node -e 'const r=JSON.parse(require("node:fs").readFileSync(process.argv[1])); if(r.result.new_count!==4||r.result.actions.filter(a=>a.code==="ARCH_DEPENDENCY_FORBIDDEN").length!==2||r.result.actions.filter(a=>a.code==="ARCH_HTTP_FORBIDDEN").length!==2)process.exit(1)' "$OUT/bad.json"
printf 'export const model = {};\n' > "$TMP/src/domain/model.ts"
"$BINARY" --project "$TMP" --base "$BASE" --format agent-json architecture repair "$OUT/policy.yaml" "$DIGEST" > "$OUT/fixed.json"
printf 'const broken = ;\n' > "$TMP/src/domain/model.ts"
code=0
"$BINARY" --project "$TMP" --base "$BASE" --format agent-json architecture repair "$OUT/policy.yaml" "$DIGEST" > "$OUT/syntax.json" || code=$?
test "$code" = 3
printf '%s\n' "TypeScript AST: four real violations blocked; comment/string/local shadow ignored; correction passed; syntax failure blocked."
