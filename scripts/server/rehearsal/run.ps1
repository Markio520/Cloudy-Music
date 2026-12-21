#requires -Version 7.0
param(
    [string]$Build = (Join-Path (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path 'build'),
    [string]$OutputDir = (Join-Path $env:TEMP ("cloudy-d-evidence-" + [guid]::NewGuid()))
)
$ErrorActionPreference = 'Stop'
if (-not (Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path -LiteralPath 'D:\Cloudy\build\go\bin')) {
    $env:Path = 'D:\Cloudy\build\go\bin;' + $env:Path
}
$env:GOWORK = 'off'
$env:GOPROXY = 'off'
Remove-Item Env:LIVE -ErrorAction SilentlyContinue
$env:D_C3 = (Resolve-Path "$Build/sources-C3-20261219-160707").Path
$env:D_OLD = (Resolve-Path "$Build/sources-B4-20261219-115000/server/windows-x64/cloudyd.exe").Path
$env:D_PROXY = Join-Path $PSScriptRoot proxy.py
$env:D_PYTHON = python -I -S -c "import sys;print(sys.executable)"
if ($LASTEXITCODE -or !(Test-Path -LiteralPath $env:D_PYTHON)) {throw 'Need Python 3'}
$env:D_OUTPUT = (New-Item -ItemType Directory -Path $OutputDir).FullName
$work = (New-Item -ItemType Directory -Path (Join-Path $env:TEMP ("cloudy-d-" + [guid]::NewGuid()))).FullName
Push-Location "$PSScriptRoot/../../.."
try {
    & "$env:D_C3/evidence/verify.ps1"
    if ((Get-FileHash $env:D_OLD).Hash -ne 'ac346efbff4acb9c8eb865411e9e1c18d4206284091308faae83a4100db61446') {throw 'B4 mismatch'}
    go version
    & $env:D_PYTHON -I -S -c "import sys,ssl;print(sys.version.split()[0],ssl.OPENSSL_VERSION)"
    $probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
    $probe.Start()
    $addr = $probe.LocalEndpoint.ToString()
    $probe.Stop()
    & ./scripts/server/manage-server.ps1 -Action preflight -ServerExe "$env:D_C3/server/windows-x64/cloudyd.exe" -Listen $addr -DataDir $work
    if ($LASTEXITCODE) {throw 'preflight failed'}
    $env:D_PLAYER = Join-Path $work 'D-test.exe'
    foreach ($resource in 'fonts','licenses','icon.png') {
        Copy-Item -Recurse -LiteralPath "$env:D_C3/package/windows-amd64/$resource" -Destination $work
    }
    $src = Join-Path (Get-Location) 'd_test_roots.go'
    @{Replace=@{$src=(Join-Path $PSScriptRoot 'roots.go.txt')}} | ConvertTo-Json | Set-Content "$work/overlay.json"
    $ld = '-H=windowsgui -X github.com/Markio520/Cloudy-Music/internal/app.bridgeTrustedKey=VXncwVNH66dLthBo9GCljrj88YZhS6fLmD0LgBs8CbU='
    go build -overlay "$work/overlay.json" -ldflags $ld -o $env:D_PLAYER .
    if ($LASTEXITCODE) {throw 'test client build failed'}
    "test client sha256=$((Get-FileHash $env:D_PLAYER).Hash)"
    go test ./scripts/acceptance -run '^TestWindowsHTTPSRehearsal$' -count=1 -v -timeout 6m 2>&1 |
        ForEach-Object {
            # Existing client helpers can include profile details on failure.
            if ("$_" -match '^\s*https_(memory_)?windows_test\.go:\d+: |^(=== RUN|--- (PASS|FAIL)|PASS|FAIL|ok\s)' -and
                "$_" -notmatch '([A-Za-z]:[\\/]|https?://|[0-9a-f]{48}|invite=|[{}])') { "$_" }
        } | Tee-Object -FilePath "$env:D_OUTPUT/accept.log"
    if ($LASTEXITCODE -or !(Select-String -Quiet -LiteralPath "$env:D_OUTPUT/accept.log" -Pattern '^--- PASS: TestWindowsHTTPSRehearsal')) {throw 'D rehearsal failed'}
    & $env:D_PYTHON -I -S "$PSScriptRoot/audit.py" $env:D_OUTPUT | Set-Content "$env:D_OUTPUT/resource-audit.log"
    if ($LASTEXITCODE) {throw 'D independent sum check failed'}
} finally {
    Pop-Location
    if ((Split-Path $work -Parent) -eq (Resolve-Path $env:TEMP).Path.TrimEnd('\') -and (Split-Path $work -Leaf) -match '^cloudy-d-[a-f0-9-]{36}$') {
        Remove-Item -LiteralPath $work -Recurse -Force
    }
}
