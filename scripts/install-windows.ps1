# Install only the verified portable executable. No admin, registry or PATH edits.
[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'VolcanoTech\DevDoctor')
)
$ErrorActionPreference = 'Stop'
$source = Join-Path $PSScriptRoot 'devdoctor.exe'
$checksum = Join-Path $PSScriptRoot 'SHA256SUMS.txt'
$lines = @(Get-Content -LiteralPath $checksum)
if ($lines.Count -ne 1 -or $lines[0] -notmatch '^([0-9a-fA-F]{64})  devdoctor\.exe$') {
    throw 'Invalid SHA256SUMS.txt.'
}
$expected = $Matches[1]
if ((Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash -ne $expected) {
    throw 'Checksum mismatch. Nothing installed.'
}
$target = Join-Path $InstallDir 'devdoctor.exe'
if (Test-Path -LiteralPath $target) {
    if ((Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash -ne $expected) {
        throw 'Another DevDoctor binary is already installed. Choose a new -InstallDir.'
    }
} else {
    $null = New-Item -ItemType Directory -Path $InstallDir -Force
    # Stage then move without replacing an existing binary, even in a race.
    $temporary = Join-Path $InstallDir ('.devdoctor-' + [Guid]::NewGuid().ToString('N') + '.tmp')
    try {
        [System.IO.File]::Copy($source, $temporary, $false)
        if ((Get-FileHash -LiteralPath $temporary -Algorithm SHA256).Hash -ne $expected) {
            throw 'Installed copy checksum mismatch.'
        }
        [System.IO.File]::Move($temporary, $target)
    } finally {
        if (Test-Path -LiteralPath $temporary) { Remove-Item -LiteralPath $temporary -Force }
    }
}
Write-Output "DevDoctor installed: $target"
Write-Output "Run: & '$target' version"
