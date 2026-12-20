#requires -Version 7.3
# Only validate or stage input files. Never open Sandbox or run a product here.
[CmdletBinding()]
param([switch]$Prepare, [ValidateNotNullOrEmpty()][string]$Candidate='build/windows-candidate')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$root=[System.IO.Path]::GetFullPath('../../..',$PSScriptRoot)
$source=[IO.Path]::GetFullPath($Candidate,$root)
$oldCheck=$env:CLOUDY_SANDBOX_CHECK
Push-Location -LiteralPath $root
try {
    $env:CLOUDY_SANDBOX_CHECK=$source
    go test -count=1 -v ./scripts/acceptance/sandbox
    if (-not $Prepare) {return}
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') {throw 'Expected a Windows amd64 Go toolchain'}
    $name='sandbox-'+[guid]::NewGuid().ToString('N')
    $stage=New-Item -ItemType Directory -Path (Join-Path $root "build/$name")
    foreach ($folder in 'Installer','Portable') {
        New-Item -ItemType Directory -Path (Join-Path $stage.FullName $folder) | Out-Null
    }
    foreach ($item in 'Installer/Cloudy-Music-Setup.exe','Portable/Cloudy-Music-Portable.zip','SHA256SUMS.txt') {
        Copy-Item -LiteralPath (Join-Path $source $item) -Destination (Join-Path $stage.FullName $item)
    }
    go build -trimpath -o (Join-Path $stage.FullName 'acceptance.exe') ./scripts/acceptance/sandbox
    $template=Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Cloudy.wsb.in') -Raw
    $file=Join-Path $root "build/$name.wsb"
    $template.Replace('@STAGE@',[Security.SecurityElement]::Escape($stage.FullName)) | Set-Content -LiteralPath $file -Encoding utf8
    Write-Output "Prepared for manual review: $file"
} finally {
    $env:CLOUDY_SANDBOX_CHECK=$oldCheck
    Pop-Location
}
