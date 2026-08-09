$ErrorActionPreference = "Stop"
$binary = if ($env:DEVDOCTOR_BINARY) { $env:DEVDOCTOR_BINARY } else { ".\bin\devdoctor.exe" }
New-Item -ItemType Directory -Force -Path (Split-Path $binary) | Out-Null
go build -trimpath -o $binary ./cmd/devdoctor
if ($LASTEXITCODE -ne 0) { throw "go build failed" }
& $binary config validate; if ($LASTEXITCODE -ne 0) { throw "config validate failed" }
& $binary preflight; if ($LASTEXITCODE -ne 0) { throw "preflight failed" }
& $binary inspect; if ($LASTEXITCODE -ne 0) { throw "inspect failed" }
& $binary check --base HEAD; if ($LASTEXITCODE -ne 0) { throw "check failed" }
& $binary run; if ($LASTEXITCODE -ne 0) { throw "run failed" }
& $binary certify; if ($LASTEXITCODE -ne 0) { throw "certify failed" }
& $binary report --agent | Out-Null; if ($LASTEXITCODE -ne 0) { throw "agent report failed" }
& $binary report --human | Out-Null; if ($LASTEXITCODE -ne 0) { throw "human report failed" }
Write-Host "DevDoctor self-audit completed successfully."
