#!/usr/bin/env bash
# Build DevDoctor and its optional analyzers in one folder, ready to run.
# Usage: prepare-providers.sh DESTINATION   (needs Go, npm and pip)
set -euo pipefail
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:?destination folder required}"
mkdir -p "$out/providers"
out="$(cd "$out" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

suffix=""
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) suffix=".exe" ;; esac
commit="$(git -C "$repo" rev-parse HEAD 2>/dev/null || echo unknown)"
(cd "$repo" && CGO_ENABLED=0 go build -buildvcs=false -trimpath \
  -ldflags "-X github.com/DANIELKIKUNDA/DevDoctor/internal/version.Commit=$commit" \
  -o "$out/devdoctor$suffix" ./cmd/devdoctor)

# Font of the pages, inside the program: its licence travels with it.
cp "$repo/internal/studio/archivo-OFL.txt" "$out/providers/Archivo-LICENSE.txt"

# TypeScript compiler, same bytes as the reviewed package.
npm install --prefix "$work/ts" --no-audit --no-fund --ignore-scripts --silent typescript@5.8.3
cp "$work/ts/node_modules/typescript/lib/typescript.js" "$out/providers/typescript.js"
cp "$work/ts/node_modules/typescript/LICENSE.txt" "$out/providers/TypeScript-LICENSE.txt"
cp "$work/ts/node_modules/typescript/ThirdPartyNoticeText.txt" "$out/providers/TypeScript-Notices.txt"

# Vue and Svelte. DevDoctor refuses the bundle if its digest changes.
cp -R "$repo/phase05/components" "$work/components"
(cd "$work/components" && npm ci --ignore-scripts --no-audit --no-fund --silent &&
  npx --no-install esbuild extract.cjs --bundle --platform=node --format=cjs --minify --legal-comments=inline --outfile="$out/providers/components.cjs" --log-level=warning)

# PHP, C# and Dart parsers for this Python version.
python="$(command -v python3 || command -v python)"
"$python" -m pip install --quiet --disable-pip-version-check --only-binary=:all: --no-compile \
  --target "$out/providers/python" -r "$repo/phase05/requirements.txt"
echo "$out"
