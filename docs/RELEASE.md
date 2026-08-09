# Release process

A V1 release requires green native CI on Windows and Linux; macOS is validated by the release matrix when available. The tag workflow reruns tests/vet, then builds standalone binaries for Linux amd64, Windows amd64 and macOS amd64/arm64, embeds version/commit/build date, emits `SHA256SUMS`, and creates the GitHub Release.

A local cross-build is evidence that code compiles for a target, not evidence that target-specific behavior passed natively.
