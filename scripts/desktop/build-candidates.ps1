#requires -Version 7.2
# From a Windows checkout: pwsh -File scripts/desktop/build-candidates.ps1
[CmdletBinding()]
param(
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$')]
    [string] $Batch = "desktop-$(Get-Date -Format yyyyMMdd-HHmmss)",
    [ValidateSet('linux-amd64','linux-arm64','darwin-arm64','darwin-amd64')]
    [string[]] $Targets = @('linux-amd64','linux-arm64','darwin-arm64','darwin-amd64'),
    [ValidateSet('Build','Stage','Resume','Assemble','Verify')]
    [string] $Mode = 'Build'
)
$ErrorActionPreference = 'Stop'
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$temp = Join-Path $root "build/temp/$Batch/platform"
$evidence = Join-Path $root "build/evidence/$Batch/platform"
$src = Join-Path $temp 'src'
$raw = Join-Path $temp 'raw'
. "$PSScriptRoot/candidate-inputs.ps1"
$snapshot = "$evidence/snapshot.sha256"
$tools = "$evidence/tools.sha256"
function Assert-DesktopInputs {
    Assert-DesktopManifest $tools (Get-DesktopManifest $root (Get-DesktopTools))
    Assert-DesktopManifest $snapshot (Get-DesktopManifest $root (Get-DesktopSources))
    if ($Mode -ne 'Verify') { Assert-DesktopManifest $snapshot (Get-DesktopManifest $src) }
}
foreach ($key in 'MYGO_UPDATER_PRIVATE_KEY','MYGO_SIGNER','MYGO_SIGN_SETTINGS') {
    if (Test-Path "Env:$key") { throw 'Run candidates in an environment without production signing settings.' }
}
$vars = 'GOWORK','GOENV','GOFLAGS','GOMAXPROCS','CGO_ENABLED','GOOS','GOARCH','GOEXPERIMENT',
        'GOCACHEPROG','MYGO_INSPECTOR','MYGO_LDFLAGS','MYGO_UPDATER_DELTA_FEEDS','TEMP','TMP','TMPDIR'
$old = @{}
foreach ($key in $vars) { $old[$key] = [Environment]::GetEnvironmentVariable($key) }
Push-Location $root
try {
    foreach ($key in $vars) { [Environment]::SetEnvironmentVariable($key, $null) }
    $env:GOENV = $env:GOWORK = 'off'
    $env:CGO_ENABLED = '0'
    $env:GOMAXPROCS = '2'
    $env:GOFLAGS = '-p=1 -buildvcs=false'
    New-Item -ItemType Directory -Force $temp,$evidence | Out-Null
    $env:TEMP = $env:TMP = $env:TMPDIR = $temp
    if ($Mode -in 'Build','Stage') {
        if ((Test-Path $src) -or (Test-Path $snapshot) -or (Test-Path $tools) -or (Test-Path $raw)) {
            throw "Existing build snapshot. Choose a new -Batch or use -Mode Assemble: $src"
        }
        Get-DesktopManifest $root (Get-DesktopTools) | Set-Content -Encoding utf8NoBOM $tools
        Get-DesktopManifest $root (Get-DesktopSources) $src | Set-Content -Encoding utf8NoBOM $snapshot
    }
    Assert-DesktopInputs
    if ($Mode -in 'Build','Stage','Resume') {
        $config = Get-Content "$src/mygo.json" -Raw -Encoding UTF8 | ConvertFrom-Json
        if ($config.updates -or $config.macos.provisioningProfile -or $config.resources) {
            throw 'Local candidates require an unsigned, resource-allowlisted configuration.'
        }
        Push-Location $src
        try {
            foreach ($target in $Targets) {
                $platform = $target.Replace('-', '/')
                go tool mygo build -platform $platform -o $raw -sign - -skip-dmg -skip-notarize -skip-build-command 2>&1 |
                    Tee-Object -FilePath "$evidence/mygo-$target.log" -Append
                if ($LASTEXITCODE) { throw "MyGo build failed for $target" }
                Get-DesktopManifest "$raw/$target" | Set-Content -Encoding utf8NoBOM "$evidence/raw-$target.sha256"
            }
        } finally { Pop-Location }
        Assert-DesktopInputs
    }
    if ($Mode -notin 'Stage','Resume') {
        foreach ($target in $Targets) {
            $system = if ($target.StartsWith('linux-')) { 'linux' } else { 'macos' }
            $dest = "$root/build/desktop/$system/$Batch/$target"
            $receipt = "$evidence/candidate-$target.sha256"
            if ($Mode -ne 'Verify') {
                Assert-DesktopManifest "$evidence/raw-$target.sha256" (Get-DesktopManifest "$raw/$target")
            } else {
                Assert-DesktopManifest $receipt (Get-DesktopManifest $dest @('SHA256SUMS.txt'))
            }
            go run ./scripts/desktop -batch $Batch -target $target "-verify=$($Mode -eq 'Verify')" 2>&1 |
                Tee-Object -FilePath "$evidence/$Mode-$target.log" -Append
            if ($LASTEXITCODE) { throw "$Mode failed for $target" }
            if ($Mode -ne 'Verify') {
                Get-DesktopManifest $dest @('SHA256SUMS.txt') | Set-Content -Encoding utf8NoBOM $receipt
            }
        }
        Assert-DesktopInputs
    }
} finally {
    Pop-Location
    foreach ($key in $vars) { [Environment]::SetEnvironmentVariable($key, $old[$key]) }
}
