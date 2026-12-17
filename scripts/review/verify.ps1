#Requires -Version 7.2
# Unified standalone review-test runner for a full clone of Cloudy-Music.
# It only reads tracked files and writes its logs under OutputDir.
param(
    [ValidateRange(1,20)][int]$Count=5,
    [string]$OutputDir='build\ds-round2-final\probes'
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$false
$env:GOWORK='off'
$env:LIVE=$null
$env:NM_FRAMES=$null
$env:CLOUDY_MUSIC_SOURCE_CREDENTIALS=$null
$env:MYGO_UPDATER_PRIVATE_KEY=$null
$env:CLOUDY_MCP_AUDIBLE='0'
$root=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
Set-Location -LiteralPath $root
if ((Get-Content -LiteralPath go.mod -First 1) -ne 'module github.com/Markio520/Cloudy-Music') {throw 'Unexpected module'}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {throw 'go executable not found in PATH'}
$head=git rev-parse HEAD
if ($LASTEXITCODE -ne 0) {throw 'No HEAD'}
git merge-base --is-ancestor d5863cebf73d5090c3f4a9e15a2e06392847724e HEAD
if ($LASTEXITCODE -ne 0) {throw 'Unexpected baseline. Use a full clone of the handoff branch.'}

# Three independent sets: the original 15 probes plus the 13 independently
# reviewed probes kept in build/codex-review-b4fb99f. All 28 run through the
# same overlay path so the tracked tree is never modified.
$sets=@(
    @{Name='round1'; Match='^TestCodexReview'; Expected=5; Packages=@('./internal/app'); Files=@(
        @{Virtual='internal\app\codex_review_test.go'; Source='round1\review_test.go.txt'},
        @{Virtual='internal\app\codex_identity_review_test.go'; Source='round1\identity_test.go.txt'}
    )},
    @{Name='round2'; Match='^TestEdge'; Expected=10; Packages=@('./internal/app'); Files=@(
        @{Virtual='internal\app\codex_d5863ce_test.go'; Source='round2\edge_test.go.txt'},
        @{Virtual='internal\app\codex_extra_d5863ce_test.go'; Source='round2\more_test.go.txt'}
    )},
    @{Name='review'; Match='^TestIndependent'; Expected=13; Packages=@('./internal/app','./internal/player'); Files=@(
        @{Virtual='internal\app\codex_b4fb99f_extra_test.go'; Source='review\extra.go.txt'},
        @{Virtual='internal\app\codex_b4fb99f_more_test.go'; Source='review\more.go.txt'},
        @{Virtual='internal\player\codex_b4fb99f_player_test.go'; Source='review\player.go.txt'}
    )}
)

$allNames=@{}
$totalExpected=0
foreach ($set in $sets) {
    $set.Names=@()
    foreach ($file in $set.Files) {
        $src=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot $file.Source)).Path
        $found=@(Select-String -LiteralPath $src -Pattern '^func (Test\w+)\(t \*testing\.T\)' | ForEach-Object {$_.Matches[0].Groups[1].Value})
        if ($found.Count -eq 0) {throw "No test functions in $($file.Source)"}
        $set.Names += $found
    }
    if ($set.Names.Count -ne $set.Expected) {throw "Expected $($set.Expected) tests in $($set.Name), found $($set.Names.Count)"}
    foreach ($n in $set.Names) {
        if ($allNames.ContainsKey($n)) {throw "Duplicate test name $n"}
        $allNames[$n]=$true
    }
    $totalExpected += $set.Expected
}
if ($totalExpected -ne 28) {throw "Expected 28 independent tests, found $totalExpected"}

$stamp=(Get-Date -Format yyyyMMdd-HHmmss-fff)+"-$PID"
$dest=(New-Item -ItemType Directory -Path (Join-Path $OutputDir $stamp) -Force).FullName
git status --short --branch | Set-Content -LiteralPath "$dest\status.txt"
@("HEAD $head"; "count=$Count expectedTotal=28") | Set-Content -LiteralPath "$dest\summary.txt"

$failed=$false
$totalPass=0
foreach ($set in $sets) {
    $mapping=@{}
    foreach ($file in $set.Files) {
        $virtual=Join-Path $root $file.Virtual
        if (Test-Path -LiteralPath $virtual) {throw "Refusing to shadow existing file $virtual"}
        $mapping[$virtual]=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot $file.Source)).Path
    }
    $overlay=Join-Path $dest "$($set.Name)-overlay.json"
    @{Replace=$mapping} | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $overlay -Encoding utf8NoBOM
    $log=Join-Path $dest "$($set.Name).log"
    $match='^('+($set.Names -join '|')+')$'
    $goArgs=@("-overlay=$overlay") + $set.Packages + @('-run',$match,"-count=$Count",'-timeout','5m','-v')
    $code=1
    $execError=''
    try {
        & go test @goArgs *> $log
        $code=$LASTEXITCODE
    } catch {
        $execError=$_.Exception.Message
        $code=125
    }
    $pass=@(Select-String -LiteralPath $log -Pattern '^--- PASS: ').Count
    $fail=@(Select-String -LiteralPath $log -Pattern '^--- FAIL: ').Count
    $skip=@(Select-String -LiteralPath $log -Pattern '^--- SKIP: ').Count
    $expected=$Count*$set.Expected
    $reasons=@()
    if ($code -ne 0) {$reasons+="exit=$code"}
    if ($execError -ne '') {$reasons+="execution-exception: $execError"}
    if ($pass -ne $expected) {$reasons+="pass=$pass/$expected"}
    if ($fail -ne 0) {$reasons+="fail=$fail"}
    if ($skip -ne 0) {$reasons+="skip=$skip"}
    if ($pass -eq 0) {$reasons+='zero-match'}
    if (Select-String -LiteralPath $log -Pattern 'no tests to run' -Quiet) {$reasons+='no-tests-to-run'}
    foreach ($name in $set.Names) {
        $esc=[regex]::Escape($name)
        $p=@(Select-String -LiteralPath $log -Pattern "^--- PASS: $esc ").Count
        $f=@(Select-String -LiteralPath $log -Pattern "^--- FAIL: $esc ").Count
        $s=@(Select-String -LiteralPath $log -Pattern "^--- SKIP: $esc ").Count
        if ($p -ne $Count -or $f -ne 0 -or $s -ne 0) {
            $reasons+="$name pass=$p fail=$f skip=$s"
            $failed=$true
        }
        $totalPass+=$p
    }
    $ok=($reasons.Count -eq 0)
    if (-not $ok) {$failed=$true}
    $line="$($set.Name) exit=$code pass=$pass/$expected fail=$fail skip=$skip result=$(if($ok){'PASS'}else{'FAIL: '+($reasons -join '; ')})"
    $line | Tee-Object -FilePath "$dest\summary.txt" -Append
}
"TOTAL pass=$totalPass expected=$($Count*28) result=$(if($failed){'FAIL'}else{'PASS'})" | Tee-Object -FilePath "$dest\summary.txt" -Append
if ((git rev-parse HEAD) -ne $head) {throw 'HEAD changed during verification'}
if ($failed) {exit 1}
exit 0
