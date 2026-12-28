#requires -Version 7.2
# Offline drift tests. Supply a new, isolated directory under build/tests.
param([Parameter(Mandatory)][string] $Scratch)
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/candidate-inputs.ps1"
$tests = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../../build/tests'))
$base = [IO.Path]::GetFullPath($Scratch)
if (-not $base.StartsWith($tests + [IO.Path]::DirectorySeparatorChar) -or (Test-Path -LiteralPath $base)) {
    throw 'Use a new directory under build/tests'
}
$source = Join-Path $base '原始 inputs'
$copy = Join-Path $base 'snapshot'
$manifest = Join-Path $base 'snapshot.sha256'
New-Item -ItemType Directory -Path $source | Out-Null
'one' | Set-Content -LiteralPath "$source/a.go"
'two' | Set-Content -LiteralPath "$source/中文 #.go"
Get-DesktopManifest $source @('a.go','中文 #.go') $copy | Set-Content -LiteralPath $manifest
Assert-DesktopManifest $manifest (Get-DesktopManifest $copy)
'PASS copy and spaces'

function Test-DesktopRejection([string] $Case, [scriptblock] $Action) {
    try { & $Action } catch {
        if ($_.Exception.Message -notmatch '^Desktop inputs differ|^Invalid input') { throw }
        "PASS $Case"
        return
    }
    throw "Drift accepted: $Case"
}

'three' | Set-Content -LiteralPath "$source/a.go"
Test-DesktopRejection 'source edited' { Assert-DesktopManifest $manifest (Get-DesktopManifest $source) }
Test-DesktopRejection 'snapshot missing file' { Assert-DesktopManifest $manifest (Get-DesktopManifest $copy @('a.go')) }
'extra' | Set-Content -LiteralPath "$copy/new.go"
Test-DesktopRejection 'snapshot added file' { Assert-DesktopManifest $manifest (Get-DesktopManifest $copy) }
Test-DesktopRejection 'path traversal' { Get-DesktopManifest $source @('../snapshot/a.go') }
foreach ($target in 'linux-amd64','linux-arm64','darwin-amd64','darwin-arm64') {
    $dir = New-Item -ItemType Directory -Path "$base/$target"
    $target | Set-Content -LiteralPath "$dir/program"
    Get-DesktopManifest $dir.FullName | Set-Content -LiteralPath "$base/$target.sha256"
    'another target' | Set-Content -LiteralPath "$dir/program"
    Test-DesktopRejection "$target raw mismatch" {
        Assert-DesktopManifest "$base/$target.sha256" (Get-DesktopManifest $dir.FullName)
    }
    $receipt = "$base/candidate-$target.sha256"
    'current manifest' | Set-Content -LiteralPath "$dir/SHA256SUMS.txt"
    Get-DesktopManifest $dir.FullName @('SHA256SUMS.txt') | Set-Content -LiteralPath $receipt
    Assert-DesktopManifest $receipt (Get-DesktopManifest $dir.FullName @('SHA256SUMS.txt'))
    'previous manifest' | Set-Content -LiteralPath "$dir/SHA256SUMS.txt"
    Test-DesktopRejection "$target candidate replaced" {
        Assert-DesktopManifest $receipt (Get-DesktopManifest $dir.FullName @('SHA256SUMS.txt'))
    }
}
