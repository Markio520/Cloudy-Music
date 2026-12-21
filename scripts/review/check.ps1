# Run in a standalone PowerShell 7 process. This helper does not commit, upload or install.
#Requires -Version 7.2
param(
    [ValidateSet('Inspect','Quick','Full','Upgrade','Desktop')]
    [string]$Mode = 'Inspect',
    [string]$Root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path,
    [string]$Mcp = (Join-Path $PSScriptRoot '..\..\..\Cloudy\mcp'),
    [ValidateRange(1,8)][int]$ShardJobs = 8
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
if (-not (Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path -LiteralPath 'C:\Program Files\Go\bin')) {
    $env:Path = 'C:\Program Files\Go\bin;' + $env:Path
}
$env:GOWORK = 'off'
foreach ($n in @('LIVE','CLOUDY_UPGRADE_TEST','CLOUDY_MUSIC_TEST_EXE','CLOUDY_MUSIC_TEST_SERVER','MYGO_UPDATER_PRIVATE_KEY','MYGO_UPDATER_DELTA_FEEDS','CLOUDY_MCP_AUDIBLE','CLOUDY_MCP_PROFILE','CLOUDY_AUTOMATION_SOCKET','CLOUDY_MCP_SESSION','NM_FRAMES','NM_SCENE')) {
    [Environment]::SetEnvironmentVariable($n,$null,'Process')
}
Set-Location -LiteralPath $Root
$base = 'b971e546fb65742d7e7473870befba6d76e0981a'
$head = git rev-parse HEAD
if ($LASTEXITCODE -ne 0 -or (git rev-parse --show-toplevel) -ne ($PWD.Path.Replace('\','/'))) { throw 'Root must be the Cloudy-Music repository root' }
git merge-base --is-ancestor $base HEAD
if ($LASTEXITCODE -ne 0) { throw 'Unexpected baseline. Do not switch, reset or overwrite any work.' }
if ((Get-Content -LiteralPath go.mod -First 1) -ne 'module github.com/Markio520/Cloudy-Music') { throw 'Unexpected module' }
$stamp = (Get-Date -Format 'yyyyMMdd-HHmmss') + '-' + $PID
$dir = Join-Path $PWD "build\ds-evidence\$stamp-$Mode"
New-Item -ItemType Directory -Path $dir | Out-Null
$log = Join-Path $dir 'run.log'
function Write-CheckLog([string]$Line) {
    $Line | Tee-Object -FilePath $log -Append
}
function Invoke-CloudyCheck {
    param([string]$Program, [string[]]$Arguments)
    Write-CheckLog ("RUN " + $Program + " " + ($Arguments -join ' '))
    & $Program @Arguments 2>&1 | ForEach-Object { $_.ToString() } | Tee-Object -FilePath $log -Append
    $code = $LASTEXITCODE
    Write-CheckLog "EXIT $code"
    if ($code -ne 0) { throw "Failed $Program ($code). See $log" }
}
Write-CheckLog "Evidence $dir"
Write-CheckLog "HEAD $head | base $base | mode $Mode"
Invoke-CloudyCheck git @('status','--short','--branch')
Invoke-CloudyCheck git @('diff','--stat',"$base..HEAD")
Invoke-CloudyCheck git @('diff','--check',$base,'--')
Invoke-CloudyCheck go @('version')
Invoke-CloudyCheck go @('env','GOOS','GOARCH','CGO_ENABLED')
if ($Mode -eq 'Inspect') {
    $refs = @(git grep -l 'internal/netease"' -- '*.go' ':!*_test.go')
    if ($LASTEXITCODE -gt 1) {throw 'git grep failed'}
    $refs | Set-Content -Encoding utf8 -LiteralPath (Join-Path $dir 'platform-imports.txt')
    Write-CheckLog "Tracked non-test imports of internal/netease: $($refs.Count)"
    $deps = @(go list -deps .)
    if ($LASTEXITCODE -ne 0) {throw 'go list failed'}
    $deps | Set-Content -Encoding utf8 -LiteralPath (Join-Path $dir 'desktop-dependencies.txt')
    foreach ($d in $deps) { if ($d -match 'internal/(netease|recognition|wordlyrics)$|Audio-Recognize-Reverse') {Write-CheckLog "REVIEW $d"} }
    $manifest = Join-Path $Root 'build\review\SHA256SUMS.txt'
    if (Test-Path -LiteralPath $manifest) {
        $artifacts = (Resolve-Path -LiteralPath 'build\review').Path + '\'
        $checked = 0
        foreach ($line in Get-Content -LiteralPath $manifest) {
            if ($line -notmatch '^([a-fA-F0-9]{64})  (.+)$') { throw 'Malformed digest file' }
            $expected = $Matches[1]
            $path = [IO.Path]::GetFullPath($Matches[2], $artifacts)
            if (!$path.StartsWith($artifacts,[StringComparison]::OrdinalIgnoreCase)) {throw 'Artifact outside build/review'}
            if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $expected) {throw "Digest mismatch $path"}
            $checked++
        }
        if ($checked -eq 0) {throw 'Empty digest file'}
        Write-CheckLog "Baseline hashes verified against local manifest: $checked"
    } else { Write-CheckLog 'SKIP no local baseline manifest in this checkout' }
} elseif ($Mode -eq 'Quick') {
    Invoke-CloudyCheck go @('test','-count=1','./internal/customsource','./internal/sourcepack','./internal/privatecloud','./cmd/...')
    $names='TestIndependentNetworkBoundary|TestIndependentCatalogSearch|TestIndependentAutoEffects|TestCheckForUpdatesFromSettings|TestPrivateLibrarySync|TestCloudModeSelection|TestSourcePackSubscription'
    $available = @(go test ./internal/app -list "^($names)$")
    if ($LASTEXITCODE -ne 0) {throw 'Cannot enumerate tests'}
    foreach ($n in ($names -split '\|')) {if ($available -notcontains $n) {throw "Expected test not found $n"}}
    Invoke-CloudyCheck go @('test','./internal/app','-run',"^($names)$",'-count=5','-timeout','10m')
} elseif ($Mode -eq 'Full') {
    Invoke-CloudyCheck go @('vet','./internal/...','./scripts/...','./cmd/...')
    Invoke-CloudyCheck go @('tool','mygo','vet','.')
    $packages = @(go list ./internal/... ./scripts/... ./cmd/...)
    if ($LASTEXITCODE -ne 0 -or $packages.Count -eq 0) {throw 'Cannot enumerate packages'}
    $other = @($packages | Where-Object { $_ -ne 'github.com/Markio520/Cloudy-Music/internal/app' })
    Invoke-CloudyCheck go (@('test','-count=1','-timeout','20m') + $other)
    Invoke-CloudyCheck go @('run','./scripts/testshard','-n','8','-j',"$ShardJobs")
} elseif ($Mode -eq 'Upgrade') {
    $env:CLOUDY_UPGRADE_TEST='1'
    Invoke-CloudyCheck go @('test','./scripts/signedupdate','-count=1','-v','-timeout=15m')
    if (!(Select-String -LiteralPath $log -Pattern '--- PASS: TestUpgrade ' -Quiet)) {throw 'Upgrade integration test did not pass or was skipped'}
} elseif ($Mode -eq 'Desktop') {
    if (!(Test-Path -LiteralPath (Join-Path $Mcp 'workspace.go'))) { throw 'Missing local MCP source. See docs/testing/acceptance.md' }
    Invoke-CloudyCheck pwsh @('-NoProfile','-File','scripts/acceptance/run.ps1','-Mcp',$Mcp)
    if (!(Test-Path -LiteralPath 'build\acceptance\local.wav')) {throw 'Missing acceptance fixture'}
    $shots = New-Item -ItemType Directory -Path (Join-Path $dir 'screenshots')
    Get-ChildItem -LiteralPath build\acceptance -Filter '*.png' -File | Copy-Item -Destination $shots.FullName
    $out = Join-Path $dir 'package'
    Invoke-CloudyCheck go @('tool','mygo','build','-platform','windows/amd64','-o',$out)
    $env:CLOUDY_MUSIC_TEST_EXE = (Resolve-Path -LiteralPath (Join-Path $out 'windows-amd64\Cloudy Music.exe')).Path
    $env:CLOUDY_MUSIC_TEST_SERVER = Join-Path $dir 'cloudyd.exe'
    Invoke-CloudyCheck go @('build','-o',$env:CLOUDY_MUSIC_TEST_SERVER,'./cmd/cloudyd')
    Invoke-CloudyCheck go @('test','./scripts/acceptance','./cmd/cloudyd','-count=1','-timeout=5m','-v')
    foreach ($testName in @('TestPackaged','TestHeadlessBinary')) {
        if (!(Select-String -LiteralPath $log -Pattern "--- PASS: $testName " -Quiet)) {throw "Not passed or skipped: $testName"}
    }
    Get-ChildItem -LiteralPath $dir -File -Recurse -Filter '*.exe' | Get-FileHash -Algorithm SHA256 |
        Select-Object Hash,Path | Export-Csv -NoTypeInformation -LiteralPath (Join-Path $dir 'artifacts.csv')
}
if ((git rev-parse HEAD) -ne $head) {throw 'HEAD changed during verification. Repeat against one revision.'}
Invoke-CloudyCheck git @('status','--short','--branch')
Write-CheckLog "FINISHED $Mode | $head | inspect skips, uncommitted changes and visual results separately"
