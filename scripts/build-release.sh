#!/usr/bin/env sh
set -eu

VERSION="${1:-dev}"
COMMIT="${2:-$(git rev-parse HEAD 2>/dev/null || printf unknown)}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
DIST="${DIST_DIR:-dist}"

rm -rf "$DIST"
mkdir -p "$DIST"

LDFLAGS="-s -w -X github.com/DANIELKIKUNDA/DevDoctor/internal/version.Version=${VERSION} -X github.com/DANIELKIKUNDA/DevDoctor/internal/version.Commit=${COMMIT} -X github.com/DANIELKIKUNDA/DevDoctor/internal/version.Date=${BUILD_DATE}"

build() {
  os="$1"; arch="$2"; suffix="$3"
  out="$DIST/devdoctor-${VERSION}-${os}-${arch}${suffix}"
  echo "building $out"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/devdoctor
}

build linux amd64 ""
build linux arm64 ""
build windows amd64 ".exe"
build windows arm64 ".exe"
build darwin amd64 ""
build darwin arm64 ""

(
  cd "$DIST"
  sha256sum devdoctor-* > SHA256SUMS
)
