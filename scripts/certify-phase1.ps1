$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

$Unformatted = @(gofmt -l cmd internal)
if ($Unformatted.Count -gt 0) {
    throw "gofmt required for: $($Unformatted -join ', ')"
}

go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

go test -count=1 ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

New-Item -ItemType Directory -Force -Path bin | Out-Null
go build -trimpath -o bin/devdoctor-windows-amd64.exe ./cmd/devdoctor
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& ./bin/devdoctor-windows-amd64.exe config validate
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$Json = & ./bin/devdoctor-windows-amd64.exe --format agent-json config validate | ConvertFrom-Json
if ($Json.status -ne "pass" -or $Json.command -ne "config.validate") {
    throw "Invalid agent-json smoke result"
}

Write-Host "Phase 1 Windows certification checks: PASS"
