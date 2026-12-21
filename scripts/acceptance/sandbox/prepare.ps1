#requires -Version 5.1
# Only validate or stage input files. Never open Sandbox or run a product here.
[CmdletBinding()]
param(
    [switch]$Prepare,
    [ValidateNotNullOrEmpty()][string]$Candidate = 'build/windows-candidate',
    [ValidateNotNullOrEmpty()][string]$PreviousCandidate
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

function Resolve-FullPath([string]$Path, [string]$BasePath) {
    if ([IO.Path]::IsPathRooted($Path)) {
        return [IO.Path]::GetFullPath($Path)
    }
    return [IO.Path]::GetFullPath((Join-Path $BasePath $Path))
}

$root = Resolve-FullPath '../../..' $PSScriptRoot
$source = Resolve-FullPath $Candidate $root
$previous = $null
if ($PSBoundParameters.ContainsKey('PreviousCandidate')) {
    $previous = Resolve-FullPath $PreviousCandidate $root
}
$oldPrevious = $env:CLOUDY_SANDBOX_PREVIOUS
$oldCheck = $env:CLOUDY_SANDBOX_CHECK
Push-Location -LiteralPath $root
try {
    $env:CLOUDY_SANDBOX_CHECK = $source
    $env:CLOUDY_SANDBOX_PREVIOUS = $previous
    & go test -count=1 -v ./scripts/acceptance/sandbox
    if ($LASTEXITCODE -ne 0) { throw "sandbox tests failed with exit code $LASTEXITCODE" }
    if (-not $Prepare) { return }
    $goos = (& go env GOOS).Trim()
    if ($LASTEXITCODE -ne 0) { throw 'go env GOOS failed' }
    $goarch = (& go env GOARCH).Trim()
    if ($LASTEXITCODE -ne 0) { throw 'go env GOARCH failed' }
    if ($goos -ne 'windows' -or $goarch -ne 'amd64') { throw 'Expected a Windows amd64 Go toolchain' }
    $name = 'sandbox-' + [guid]::NewGuid().ToString('N')
    $stage = New-Item -ItemType Directory -Force -Path (Join-Path $root "build/temp/$name")
    $sources = @{ '.' = $source }
    $items = @('Installer/Cloudy-Music-Setup.exe', 'Portable/Cloudy-Music-Portable.zip', 'SHA256SUMS.txt')
    if ($previous) {
        $sources['Previous'] = $previous
        $items += 'Evidence/revision.txt'
    }
    foreach ($entry in $sources.GetEnumerator()) {
        $dest = Join-Path $stage.FullName $entry.Key
        foreach ($item in $items) {
            $from = Join-Path $entry.Value $item
            $to = Join-Path $dest $item
            [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($to)) | Out-Null
            [IO.File]::Copy($from, $to, $false)
            if ((Get-FileHash -LiteralPath $from -Algorithm SHA256).Hash -ne (Get-FileHash -LiteralPath $to -Algorithm SHA256).Hash) {
                throw "Staging mismatch for $item"
            }
        }
    }
    & go build -trimpath -o (Join-Path $stage.FullName 'acceptance.exe') ./scripts/acceptance/sandbox
    if ($LASTEXITCODE -ne 0) { throw "go build acceptance.exe failed with exit code $LASTEXITCODE" }
    $template = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Cloudy.wsb.in') -Encoding UTF8 -Raw
    $file = Join-Path $root "build/temp/$name.wsb"
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [IO.File]::WriteAllText($file, $template.Replace('@STAGE@', [Security.SecurityElement]::Escape($stage.FullName)), $utf8NoBom)
    Write-Output "Prepared for manual review: $file"
} finally {
    $env:CLOUDY_SANDBOX_CHECK = $oldCheck
    $env:CLOUDY_SANDBOX_PREVIOUS = $oldPrevious
    Pop-Location
}
