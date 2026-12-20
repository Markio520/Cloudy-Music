#requires -Version 7.3
# Join a completed Full run with verbose go test reruns. Only internal/app
# can supply evidence for internal/app, even in a multi-package log.
param(
    [Parameter(Mandatory)][string]$Full,
    [Parameter(Mandatory)][string[]]$Rerun,
    [Parameter(Mandatory)][string]$Output
)
$ErrorActionPreference = 'Stop'
$lines = Get-Content -LiteralPath $Full
$counts = @{}
$totals = @{}
$finished = @{}
$groups = @{}
$cases = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
$shards = 0
foreach ($line in $lines) {
    if ($line -cmatch '^RUN go run \./scripts/testshard -n (\d+)( |$)') {
        if ($shards) { throw 'Multiple Full runs' }
        $shards = [int]$Matches[1]
    } elseif ($line -cmatch '^results shard=(\d+) pass=(\d+) skip=(\d+) fail=0$') {
        $counts.Add([int]$Matches[1], [int]$Matches[3])
        $totals.Add([int]$Matches[1], ([int]$Matches[2] + [int]$Matches[3]))
    } elseif ($line -cmatch '^ok\s+shard (\d+) of (\d+)\s+(\d+) tests\s+') {
        if ([int]$Matches[2] -ne $shards) { throw 'Wrong shard count' }
        $finished.Add([int]$Matches[1], [int]$Matches[3])
    } elseif ($line -cmatch '^skipped shard=(\d+) (.+)$') {
        $names = $Matches[2].Split(' ')
        $groups.Add([int]$Matches[1], $names.Count)
        foreach ($name in $names) {
            if ($name -cnotmatch '^Test\w+$' -or !$cases.Add($name)) { throw "Invalid or duplicate skip $name" }
        }
    } elseif ($line -cmatch '^(FAIL|--- FAIL:|panic:|results shard=|EXIT (?!0$))') {
        throw "Failed Full run in $Full"
    }
}
if (!$shards -or $counts.Count -ne $shards -or $finished.Count -ne $shards -or $lines[-1] -cnotmatch '^FINISHED Full \| [0-9a-f]{40} \|') {
    throw 'Incomplete Full run'
}
foreach ($id in 1..$shards) {
    if (!$counts.ContainsKey($id) -or $counts[$id] -ne [int]$groups[$id] -or $finished[$id] -ne $totals[$id]) {
        throw "Incomplete shard $id"
    }
}
if ($cases.Count -ne ($counts.Values | Measure-Object -Sum).Sum) { throw 'Unexpected skip list' }

$found = [Collections.Generic.Dictionary[string,object]]::new([StringComparer]::Ordinal)
$root = Split-Path -Parent ([IO.Path]::GetFullPath($Full, $PWD.Path))
foreach ($file in $Rerun) {
    $path = (Resolve-Path -LiteralPath $file).Path
    if ((Split-Path -Parent $path) -ne $root) { throw 'Use logs in the same Tests directory' }
    $pending = @{}
    $lineNumber = 0
    $app = $false
    $running = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    foreach ($line in Get-Content -LiteralPath $path) {
        $lineNumber++
        if ($line -cmatch '^(FAIL|--- FAIL:|panic:|fatal error:|EXIT (?!0$))') { throw "Failed rerun in $path" }
        if ($line -cmatch '^=== RUN\s+(Test\w+)$') {
            if (!$running.Add($Matches[1])) { throw "Duplicate start in $path" }
        } elseif ($line -cmatch '^--- (PASS|SKIP): (Test\w+) \(') {
            $name = $Matches[2]
            if (!$running.Remove($name)) { throw "Missing start for $name in $path" }
            if ($Matches[1] -ceq 'PASS' -and $cases.Contains($name)) { $pending[$name] = $lineNumber }
        } elseif ($line -cmatch '^ok\s+(\S+)\s+') {
            if ($running.Count) { throw "Missing test result in $path" }
            if ($Matches[1] -ceq 'github.com/Markio520/Cloudy-Music/internal/app') {
                $app = $true
                foreach ($name in $pending.Keys) {
                    $found[$name] = @{ file = 'Tests/' + [IO.Path]::GetFileName($path); number = $pending[$name] }
                }
            }
            $pending.Clear()
        }
    }
    if (!$app -or $running.Count -or $pending.Count) { throw "Missing internal/app package result or truncated log in $path" }
}
$rows = foreach ($name in ($cases | Sort-Object -CaseSensitive)) {
    $hit = $found[$name]
    $status = if ($hit) { '通过' }
        elseif ($IsWindows -and $name -cin 'TestNotchGreetsOnce','TestNotchGreetingKeptUnderPointer') {
            $hit = @{ file = 'internal/app/notch_test.go' }
            '仅 macOS'
        }
        else { throw "No successful rerun for $name" }
    [pscustomobject]@{测试用例=$name; 全量检查='跳过'; 专项复验=$status; 原始证据=$hit.file; 行号=$hit.number}
}
$rows | Export-Csv -LiteralPath $Output -Encoding utf8BOM -NoClobber
"Verified $($found.Count) reruns of $($cases.Count) skipped tests"
