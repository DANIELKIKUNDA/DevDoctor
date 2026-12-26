$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

$Root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Set-Location $Root
$BinDir = if ($env:DEVDOCTOR_CERT_BIN_DIR) { $env:DEVDOCTOR_CERT_BIN_DIR } else { "bin" }
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
$Bin = Join-Path $BinDir "devdoctor-premium-cert.exe"

function Invoke-Checked {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "$Program $($Arguments -join ' ') failed with exit code $LASTEXITCODE"
    }
}

Write-Host "== DevDoctor Premium: format =="
$Unformatted = @(gofmt -l .)
if ($LASTEXITCODE -ne 0) { throw "gofmt failed" }
if ($Unformatted.Count -gt 0) { throw "gofmt required: $($Unformatted -join ', ')" }
Invoke-Checked git @("diff", "--check")

Write-Host "== DevDoctor Premium: static analysis =="
Invoke-Checked go @("vet", "./...")

Write-Host "== DevDoctor Premium: deterministic tests =="
Invoke-Checked go @("test", "-count=1", "./...")

if ($env:DEVDOCTOR_SKIP_RACE -ne "1") {
    Write-Host "== DevDoctor Premium: race detector =="
    Invoke-Checked go @("test", "-race", "-count=1", "./...")
}

Write-Host "== DevDoctor Premium: native Windows build =="
$oldCgo = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = "0"
    Invoke-Checked go @("build", "-trimpath", "-o", $Bin, "./cmd/devdoctor")
} finally {
    $env:CGO_ENABLED = $oldCgo
}

Write-Host "== DevDoctor Premium: optional VS Code extension acceptance =="
$oldTestBinary = $env:DEVDOCTOR_TEST_BINARY
try {
    $env:DEVDOCTOR_TEST_BINARY = (Resolve-Path $Bin).Path
    $ExtensionTests = @(Get-ChildItem -LiteralPath "extensions/vscode/test" -Filter "*.test.js" | ForEach-Object { $_.FullName })
    if ($ExtensionTests.Count -eq 0) { throw "No extension tests found" }
    Invoke-Checked node (@("--test") + $ExtensionTests)
} finally {
    $env:DEVDOCTOR_TEST_BINARY = $oldTestBinary
}

Write-Host "== DevDoctor Premium: self contracts =="
Invoke-Checked $Bin @("--format", "agent-json", "config", "validate")
Invoke-Checked $Bin @("--format", "agent-json", "preflight")
Invoke-Checked $Bin @("--format", "agent-json", "inspect")
Invoke-Checked $Bin @("--base", "HEAD", "--format", "agent-json", "check")

Write-Host "== DevDoctor Premium: incremental/cache acceptance =="
Invoke-Checked $Bin @("--format", "agent-json", "smart-run")
Invoke-Checked $Bin @("--format", "agent-json", "smart-run")

Write-Host "== DevDoctor Premium: evidence/certification =="
Invoke-Checked $Bin @("--format", "agent-json", "certify")
Invoke-Checked $Bin @("--format", "agent-json", "supply-chain", "sbom")
Invoke-Checked $Bin @("--format", "agent-json", "ci", "parity")
Invoke-Checked $Bin @("--format", "agent-json", "health")
Invoke-Checked $Bin @("--format", "agent-json", "dashboard")
Invoke-Checked $Bin @("--format", "agent-json", "status")
Invoke-Checked $Bin @("--format", "agent-json", "handoff")

Write-Host "== DevDoctor Premium: local release gate =="
Invoke-Checked $Bin @("--format", "agent-json", "release", "check")

Write-Host "== DevDoctor Premium: Git integrity =="
Invoke-Checked git @("fsck", "--full", "--no-reflogs")
Invoke-Checked git @("diff", "--check")

Write-Host "DevDoctor Premium local certification: PASS"
