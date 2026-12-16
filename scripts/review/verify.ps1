#Requires -Version 7.2
param(
    [ValidateRange(1,20)][int]$Count=5,
    [string]$OutputDir='build\ds-round2b\probes'
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$false
$env:GOWORK='off'
$env:LIVE=$null
$env:NM_FRAMES=$null
$root=(Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
Set-Location -LiteralPath $root
if ((Get-Content -LiteralPath go.mod -First 1) -ne 'module github.com/Markio520/Cloudy-Music') {throw 'Unexpected module'}
$head=git rev-parse HEAD
git merge-base --is-ancestor d5863cebf73d5090c3f4a9e15a2e06392847724e HEAD
if ($LASTEXITCODE -ne 0) {throw 'Unexpected baseline. Use a full clone of the handoff branch.'}
$dest=(New-Item -ItemType Directory -Path (Join-Path $OutputDir ((Get-Date -Format yyyyMMdd-HHmmss-fff)+"-$PID")) -Force).FullName
git status --short --branch | Set-Content -LiteralPath "$dest\status.txt"
"HEAD $head" | Set-Content "$dest\summary.txt"
$failed=$false
foreach ($set in @(
    @{dir='round1';match='^TestCodexReview';n=5;files=@{'codex_review_test.go'='review_test.go.txt';'codex_identity_review_test.go'='identity_test.go.txt'}},
    @{dir='round2';match='^TestEdge';n=10;files=@{'codex_d5863ce_test.go'='edge_test.go.txt';'codex_extra_d5863ce_test.go'='more_test.go.txt'}}
)){
    $mapping=@{}
    foreach ($file in $set.files.GetEnumerator()){
        $virtual=Join-Path $root "internal\app\$($file.Key)"
        if (Test-Path -LiteralPath $virtual) {throw "Refusing to shadow existing file $virtual"}
        $mapping[$virtual]=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot "$($set.dir)\$($file.Value)")).Path
    }
    $overlay=Join-Path $dest "$($set.dir)-overlay.json"
    @{Replace=$mapping} | ConvertTo-Json | Set-Content -LiteralPath $overlay -Encoding utf8NoBOM
    $log=Join-Path $dest "$($set.dir).log"
    & go test "-overlay=$overlay" ./internal/app -run $set.match "-count=$Count" -timeout 5m -v *> $log
    $code=$LASTEXITCODE
    $pass=@(Select-String -LiteralPath $log -Pattern '^--- PASS: ').Count
    $skip=@(Select-String -LiteralPath $log -Pattern '^--- SKIP: ').Count
    $fail=@(Select-String -LiteralPath $log -Pattern '^--- FAIL: ').Count
    $expected=$Count*$set.n
    "$log exit=$code pass=$pass/$expected fail=$fail skip=$skip" | Tee-Object -FilePath "$dest\summary.txt" -Append
    if ($code -ne 0 -or $pass -ne $expected -or $skip -ne 0 -or $fail -ne 0) {$failed=$true}
}
if ((git rev-parse HEAD) -ne $head) {throw 'HEAD changed during verification'}
if ($failed) {exit 1}
exit 0
