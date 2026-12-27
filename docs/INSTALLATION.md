# Installation

Release archives contain standalone binaries for Windows amd64, Linux amd64 and macOS amd64/arm64 when the release pipeline is green.

Download the binary for the platform, verify it against `SHA256SUMS`, place it on `PATH`, then run `devdoctor version` and `devdoctor --help`.

Building from source requires Go 1.23+:

```text
go build -trimpath -o bin/devdoctor ./cmd/devdoctor
```

The released binary itself does not require a Go runtime.

For an unsigned private Windows x64 candidate, build the binary in a reviewed
checkout, then package it with `python3 scripts/package-windows.py BINARY ZIP`.
The package includes a checksum, an optional per-user installer and
[French instructions](DEMARRAGE_WINDOWS.md). The package script prints the
ZIP hash for separate delivery. Cross-compilation alone is not native
Windows installation evidence; the Windows integration test exercises
the installer with a locally built binary in an isolated test directory.
