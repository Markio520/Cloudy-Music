#requires -Version 7.3
# Only validate or stage input files. Never open Sandbox or run a product here.
[CmdletBinding()]
param(
    [switch]$Prepare,
    [ValidateNotNullOrEmpty()][string]$Candidate='build/windows-candidate',
    [ValidateNotNullOrEmpty()][string]$PreviousCandidate
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$root=[System.IO.Path]::GetFullPath('../../..',$PSScriptRoot)
$source=[IO.Path]::GetFullPath($Candidate,$root)
$previous=$null
if ($PSBoundParameters.ContainsKey('PreviousCandidate')) {
    $previous=[IO.Path]::GetFullPath($PreviousCandidate,$root)
}
$oldPrevious=$env:CLOUDY_SANDBOX_PREVIOUS
$oldCheck=$env:CLOUDY_SANDBOX_CHECK
Push-Location -LiteralPath $root
try {
    $env:CLOUDY_SANDBOX_CHECK=$source
    $env:CLOUDY_SANDBOX_PREVIOUS=$previous
    go test -count=1 -v ./scripts/acceptance/sandbox
    if (-not $Prepare) {return}
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') {throw 'Expected a Windows amd64 Go toolchain'}
    $name='sandbox-'+[guid]::NewGuid().ToString('N')
    $stage=New-Item -ItemType Directory -Force -Path (Join-Path $root "build/temp/$name")
    $sources=@{'.'=$source}
    $items=@('Installer/Cloudy-Music-Setup.exe','Portable/Cloudy-Music-Portable.zip','SHA256SUMS.txt')
    if ($previous) {
        $sources['Previous']=$previous
        $items+='Evidence/revision.txt'
    }
    foreach ($entry in $sources.GetEnumerator()) {
        $dest=Join-Path $stage.FullName $entry.Key
        foreach ($item in $items) {
            $from=Join-Path $entry.Value $item
            $to=Join-Path $dest $item
            [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($to)) | Out-Null
            [IO.File]::Copy($from,$to,$false)
            if ((Get-FileHash -LiteralPath $from).Hash -ne (Get-FileHash -LiteralPath $to).Hash) {
                throw "Staging mismatch for $item"
            }
        }
    }
    go build -trimpath -o (Join-Path $stage.FullName 'acceptance.exe') ./scripts/acceptance/sandbox
    $template=Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Cloudy.wsb.in') -Raw
    $file=Join-Path $root "build/temp/$name.wsb"
    $template.Replace('@STAGE@',[Security.SecurityElement]::Escape($stage.FullName)) | Set-Content -LiteralPath $file -Encoding utf8
    Write-Output "Prepared for manual review: $file"
} finally {
    $env:CLOUDY_SANDBOX_CHECK=$oldCheck
    $env:CLOUDY_SANDBOX_PREVIOUS=$oldPrevious
    Pop-Location
}
