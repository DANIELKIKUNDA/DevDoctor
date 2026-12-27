#!/usr/bin/env sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
BINARY=${DEVDOCTOR_BINARY:-"$ROOT/bin/devdoctor"}
if [ ! -x "$BINARY" ]; then
  mkdir -p "$(dirname "$BINARY")"
  (cd "$ROOT" && go build -trimpath -o "$BINARY" ./cmd/devdoctor)
fi
if ! command -v tsc >/dev/null 2>&1; then
  echo "tsc is required for the TypeScript acceptance fixture" >&2
  exit 14
fi

TMP=$(mktemp -d)
OUT=$(mktemp -d)
trap 'rm -rf "$TMP" "$OUT"' EXIT INT TERM
cp -R "$ROOT/testdata/typescript-project/." "$TMP/"
(
  cd "$TMP"
  git init -q
  git config user.name "DevDoctor Acceptance"
  git config user.email "devdoctor@example.invalid"
  git add .
  git commit -q -m baseline
)

"$BINARY" --project "$TMP" config validate >/dev/null
"$BINARY" --project "$TMP" preflight >/dev/null
"$BINARY" --project "$TMP" inspect >/dev/null

# Controlled regression: DevDoctor must detect the real TypeScript failure.
cat > "$TMP/src/index.ts" <<'BROKEN'
export const broken: number = "not-a-number";
BROKEN
set +e
"$BINARY" --project "$TMP" --format agent-json run > "$OUT/broken-run.json"
BROKEN_EXIT=$?
set -e
if [ "$BROKEN_EXIT" -ne 10 ]; then
  echo "expected functional failure exit 10, got $BROKEN_EXIT" >&2
  cat "$OUT/broken-run.json" >&2
  exit 1
fi
if ! grep -q 'TS2322' "$OUT/broken-run.json"; then
  echo "TypeScript diagnostic TS2322 was not normalized" >&2
  cat "$OUT/broken-run.json" >&2
  exit 1
fi

# Correct the controlled regression and establish the new Git state.
cat > "$TMP/src/index.ts" <<'FIXED'
export function total(values: number[]): number {
  return values.reduce((sum, value) => sum + value, 0);
}
export const sampleTotal: number = total([10, 20, 30]);
FIXED
(
  cd "$TMP"
  git add src/index.ts
  git commit -q -m "fix controlled type error"
)
"$BINARY" --project "$TMP" --format agent-json run > "$OUT/green-run.json"
"$BINARY" --project "$TMP" --format agent-json certify > "$OUT/certification.json"
"$BINARY" --project "$TMP" report --agent > "$OUT/report-agent.json"
if ! grep -q '"verdict": "CERTIFIED"' "$OUT/report-agent.json"; then
  echo "final TypeScript fixture did not certify" >&2
  cat "$OUT/report-agent.json" >&2
  exit 1
fi
printf 'TypeScript acceptance fixture: controlled failure detected, correction certified.\n'
DEVDOCTOR_BINARY="$BINARY" sh "$ROOT/scripts/validate-typescript-architecture.sh"
