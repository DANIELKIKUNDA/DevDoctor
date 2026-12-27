# Install only the verified portable executable. No admin, registry or PATH edits.
[CmdletBinding()]
param(
    [string]$InstallDir = ([System.IO.Path]::Combine($env:LOCALAPPDATA, 'VolcanoTech', 'DevDoctor'))
)
$ErrorActionPreference = 'Stop'
# Use the .NET SHA-256 implementation, not optional PowerShell modules.
# In particular, a Windows PowerShell child of pwsh can inherit a module
# search path that does not expose Get-FileHash.
function Get-DevDoctorSHA256([string]$Path) {
    $algorithm = [System.Security.Cryptography.SHA256]::Create()
    try {
        $stream = [System.IO.File]::OpenRead($Path)
        try {
            return [System.BitConverter]::ToString($algorithm.ComputeHash($stream)).Replace('-', '')
        } finally {
            $stream.Dispose()
        }
    } finally {
        $algorithm.Dispose()
    }
}
$source = [System.IO.Path]::Combine($PSScriptRoot, 'devdoctor.exe')
$checksum = [System.IO.Path]::Combine($PSScriptRoot, 'SHA256SUMS.txt')
$lines = [System.IO.File]::ReadAllLines($checksum)
if ($lines.Count -ne 1 -or $lines[0] -notmatch '^([0-9a-fA-F]{64})  devdoctor\.exe$') {
    throw 'Invalid SHA256SUMS.txt.'
}
$expected = $Matches[1]
if ((Get-DevDoctorSHA256 $source) -ne $expected) {
    throw 'Checksum mismatch. Nothing installed.'
}
$target = [System.IO.Path]::Combine($InstallDir, 'devdoctor.exe')
if ([System.IO.File]::Exists($target)) {
    if ((Get-DevDoctorSHA256 $target) -ne $expected) {
        throw 'Another DevDoctor binary is already installed. Choose a new -InstallDir.'
    }
} else {
    $null = [System.IO.Directory]::CreateDirectory($InstallDir)
    # Stage then move without replacing an existing binary, even in a race.
    $temporary = [System.IO.Path]::Combine($InstallDir, ('.devdoctor-' + [Guid]::NewGuid().ToString('N') + '.tmp'))
    try {
        [System.IO.File]::Copy($source, $temporary, $false)
        if ((Get-DevDoctorSHA256 $temporary) -ne $expected) {
            throw 'Installed copy checksum mismatch.'
        }
        [System.IO.File]::Move($temporary, $target)
    } finally {
        if ([System.IO.File]::Exists($temporary)) { [System.IO.File]::Delete($temporary) }
    }
}
Write-Output "DevDoctor installed: $target"
Write-Output "Run: & '$target' version"
