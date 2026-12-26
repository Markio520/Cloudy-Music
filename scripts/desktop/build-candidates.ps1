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
        if (Test-Path $src) { throw "Existing build snapshot. Choose a new -Batch or use -Mode Assemble: $src" }
        # The working tree includes new platform sources. Never include arbitrary
        # untracked resources, keys, tools, databases, delivery packs or test data.
        $paths = @(git -c core.quotepath=false ls-files -co --exclude-standard -- internal)
        if ($LASTEXITCODE) { throw 'Cannot enumerate working tree' }
        $files = @('go.mod','go.sum','main.go','mygo.json','icon/AppIcon.icon/icon.json')
        $files += $paths | Where-Object {
            ($_ -match '\.go$' -and $_ -notmatch '_test\.go$|/testdata/') -or
            $_ -match '^internal/(app/(brand/icon-[^/]+|tray/tray-(light|dark|template))\.png|privatecloud/adminweb\.html)$'
        } | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf }
        $files += Get-Content scripts/signedupdate/resources.txt | Where-Object { $_.Trim() } | ForEach-Object { "resources/$($_.Trim())" }
        $manifest = foreach ($file in ($files | Sort-Object -Unique)) {
            if ($file -notmatch '^(internal/|resources/|icon/|go\.mod$|go\.sum$|main\.go$|mygo\.json$)' -or
                $file -match '(^|/)\.\.(/|$)|[:\\]' -or (Get-Item -LiteralPath $file).LinkType) { throw "Invalid input $file" }
            $copy = Join-Path $src $file
            [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($copy)) | Out-Null
            [IO.File]::Copy((Join-Path $root $file), $copy)
            "$((Get-FileHash -LiteralPath $copy -Algorithm SHA256).Hash)  $file"
        }
        $manifest | Set-Content -Encoding utf8NoBOM "$evidence/snapshot.sha256"
    }
    if ($Mode -in 'Build','Stage','Resume') {
        $config = Get-Content "$src/mygo.json" -Raw -Encoding UTF8 | ConvertFrom-Json
        if ($config.updates -or $config.macos.provisioningProfile -or $config.resources) {
            throw 'Local candidates require an unsigned, resource-allowlisted configuration.'
        }
        if ($Mode -eq 'Resume') {
            foreach ($line in Get-Content "$evidence/snapshot.sha256") {
                $hash, $file = $line -split '  ', 2
                if ((Get-FileHash -LiteralPath (Join-Path $src $file)).Hash -ne $hash) {
                    throw "Snapshot changed: $file. Choose a new -Batch."
                }
            }
        }
        Push-Location $src
        try {
            foreach ($target in $Targets) {
                $platform = $target.Replace('-', '/')
                go tool mygo build -platform $platform -o $raw -sign - -skip-dmg -skip-notarize -skip-build-command 2>&1 |
                    Tee-Object -FilePath "$evidence/mygo-$target.log" -Append
                if ($LASTEXITCODE) { throw "MyGo build failed for $target" }
            }
        } finally { Pop-Location }
    }
    if ($Mode -notin 'Stage','Resume') {
        foreach ($target in $Targets) {
            go run ./scripts/desktop -batch $Batch -target $target "-verify=$($Mode -eq 'Verify')" 2>&1 |
                Tee-Object -FilePath "$evidence/$Mode-$target.log" -Append
            if ($LASTEXITCODE) { throw "$Mode failed for $target" }
        }
    }
} finally {
    Pop-Location
    foreach ($key in $vars) { [Environment]::SetEnvironmentVariable($key, $old[$key]) }
}
