# Installation

Release archives contain standalone binaries for Windows amd64, Linux amd64 and macOS amd64/arm64 when the release pipeline is green.

Download the binary for the platform, verify it against `SHA256SUMS`, place it on `PATH`, then run `devdoctor version` and `devdoctor --help`.

Building from source requires Go 1.23+:

```text
go build -trimpath -o bin/devdoctor ./cmd/devdoctor
```

The released binary itself does not require a Go runtime.
