#requires -Version 7.4
# Invoke in a child pwsh process. All artifacts are disposable; no release keys.
param([string]$Sources = (Join-Path (Resolve-Path "$PSScriptRoot/../../..").Path 'Cloudy-Sources'))
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$savedEnv = @{}
foreach ($envName in @(
    'GOWORK', 'CLOUDY_MUSIC_SOURCE_CREDENTIALS', 'CLOUDY_OLD_CLOUDYD_EXE',
    'CLOUDY_TEST_BRIDGE_DIR', 'CLOUDY_TEST_PACK', 'CLOUDY_MUSIC_TEST_EXE'
)) {
    if (Test-Path -LiteralPath "Env:$envName") {
        $savedEnv[$envName] = (Get-Item -LiteralPath "Env:$envName").Value
    } else {
        $savedEnv[$envName] = $null
    }
}
$root = (Resolve-Path "$PSScriptRoot/../..").Path
$work = (New-Item -ItemType Directory -Force -Path "$root/build/temp/c3-temp/$([guid]::NewGuid())").FullName
$tests = (New-Item -ItemType Directory -Force -Path "$root/build/windows-candidate/Tests").FullName
$seed = Join-Path $work 'bridge.seed'
$sampleSeed = Join-Path $work 'sample.seed'
Push-Location $root
try {
    $env:GOWORK = 'off'
    $env:CLOUDY_MUSIC_SOURCE_CREDENTIALS = ''
    # The C3 assertions pin the historical 1.3.0 bridge, built from tracked source only.
    git -C $Sources archive --format=zip -o "$work/src.zip" e8edb01 cmd internal go.mod go.sum manifests/cloudy-sample-studio-1.1.0.v2.json
    Expand-Archive -LiteralPath "$work/src.zip" -DestinationPath "$work/src"
    go build -C "$work/src" -trimpath -ldflags='-s -w' -o "$work/bridge.exe" ./cmd/cloudy-sources-bridge
    git archive --format=zip -o "$work/old.zip" 1510890 cmd/cloudyd internal/privatecloud internal/sourcepack internal/customsource internal/model go.mod go.sum
    Expand-Archive -LiteralPath "$work/old.zip" -DestinationPath "$work/old"
    $env:CLOUDY_OLD_CLOUDYD_EXE = "$work/old.exe"
    go build -C "$work/old" -o $env:CLOUDY_OLD_CLOUDYD_EXE ./cmd/cloudyd
    $bin = Get-Item "$work/bridge.exe"
    @{
        schema=1; component='cloudy-sources-bridge'; version='1.3.0'; os='windows'
        arch='amd64'; protocol='http-v1'; size=$bin.Length; minClient='1.0.0'
        sha256=(Get-FileHash $bin.FullName).Hash.ToLowerInvariant()
    } | ConvertTo-Json | Set-Content "$work/manifest.json" -Encoding utf8NoBOM
    $pub = (go run ./cmd/bridgepack keygen $seed)[0] -replace '^public-key ',''
    if ($pub -notmatch '^[A-Za-z0-9+/]{43}=$') { throw 'missing temporary signing identity' }
    go run ./cmd/bridgepack sign $seed "$work/manifest.json" "$work/component.cloudybridge"
    $env:CLOUDY_TEST_BRIDGE_DIR = "$work/staged"
    go run ./cmd/bridgepack stage "$work/component.cloudybridge" $bin.FullName $env:CLOUDY_TEST_BRIDGE_DIR

    # Never touch a listener at the default port, including the two shutdown probes.
    $probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
    $probe.Start()
    $endpoint = $probe.LocalEndpoint.ToString()
    $probe.Stop()
    $replace = @{}
    foreach ($rel in 'internal/app/bridge_manager.go','scripts/acceptance/private_cloud_test.go') {
        $file = (Resolve-Path $rel).Path
        $target = Join-Path $work ((Split-Path $file -Leaf) + ".txt")
        $content = Get-Content -Raw -LiteralPath $file
        if (!$content.Contains('127.0.0.1:18100')) { throw 'bridge address changed; review fixture overlay' }
        $content.Replace('127.0.0.1:18100',$endpoint) | Set-Content $target -Encoding utf8NoBOM
        $replace[$file] = $target
    }
    @{Replace=$replace} | ConvertTo-Json | Set-Content "$work/overlay.json" -Encoding utf8NoBOM
    # C3 specifies two HTTP sample sources. The B fixture additionally ships
    # the mapped source; select the C3 inputs before signing the test package.
    $sample = (Get-Content -Raw "$work/src/manifests/cloudy-sample-studio-1.1.0.v2.json").Replace('127.0.0.1:18100',$endpoint) | ConvertFrom-Json
    $sample.sources = @($sample.sources | Where-Object { $_.id -in 'sample-lossless','sample-compressed' })
    $sample | ConvertTo-Json -Depth 20 | Set-Content "$work/sample.json" -Encoding utf8NoBOM
    $env:CLOUDY_TEST_PACK = "$work/sample.cloudysource"
    go run ./cmd/sourcepack keygen $sampleSeed | Out-Null
    go run ./cmd/sourcepack sign $sampleSeed "$work/sample.json" $env:CLOUDY_TEST_PACK
    $player = (New-Item -ItemType Directory "$work/player").FullName
    foreach ($name in 'fonts','licenses','icon.png') {
        Copy-Item -LiteralPath "resources/$name" -Destination $player -Recurse
    }
    $env:CLOUDY_MUSIC_TEST_EXE = "$player/C3-test.exe"
    $ld = "-s -w -H=windowsgui -X github.com/Markio520/Cloudy-Music/internal/app.bridgeTrustedKey=$pub"
    go build -overlay "$work/overlay.json" -ldflags $ld -o $env:CLOUDY_MUSIC_TEST_EXE .
    $PSNativeCommandUseErrorActionPreference = $false
    "Synthetic C3 | e8edb01 | bridge 1.3.0 | sample v2 1.1.0 (lossless + compressed) | old cloudyd 1510890 | isolated loopback $endpoint | ephemeral trust" | Set-Content "$tests/c3.log"
    go test -overlay "$work/overlay.json" ./scripts/acceptance -run '^TestPackaged(PrivateCloudAndBridge|NewClientOldServer)$' -count=1 -v -timeout 6m 2>&1 |
        ForEach-Object {
            if ("$_" -match '^\s*(private_cloud|oldserver)_test\.go:\d+: |^(=== RUN|--- (PASS|FAIL)|PASS|FAIL|ok\s)' -and
                "$_" -notmatch '([A-Za-z]:[\\/]|https?://|[0-9a-f]{48}|invite=|[{}])') { "$_" }
        } | Tee-Object -FilePath "$tests/c3.log" -Append
    if ($LASTEXITCODE -or !(Select-String -Quiet -LiteralPath "$tests/c3.log" -Pattern '^--- PASS: TestPackagedNewClientOldServer') -or !(Select-String -Quiet -LiteralPath "$tests/c3.log" -Pattern '^--- PASS: TestPackagedPrivateCloudAndBridge')) {throw 'C3 acceptance failed'}
} finally {
    Pop-Location
    foreach ($kv in $savedEnv.GetEnumerator()) {
        if ($null -eq $kv.Value) {
            Remove-Item -LiteralPath "Env:$($kv.Key)" -ErrorAction SilentlyContinue
        } else {
            Set-Item -LiteralPath "Env:$($kv.Key)" -Value $kv.Value
        }
    }
    foreach ($key in $seed,$sampleSeed) {
        if (Test-Path -LiteralPath $key) { Remove-Item -LiteralPath $key -Force -ErrorAction SilentlyContinue }
    }
    if ($work -and (Test-Path -LiteralPath $work)) {
        Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
    }
}