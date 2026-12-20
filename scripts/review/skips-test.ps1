#requires -Version 7.3
$ErrorActionPreference = 'Stop'
$dir = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) "cloudy-review-$([guid]::NewGuid())")
$full = Join-Path $dir 'Full.log'
$rerun = Join-Path $dir 'rerun.log'
$suite = @(
    'RUN go run ./scripts/testshard -n 1 -j 1'
    'results shard=1 pass=4 skip=1 fail=0'
    'skipped shard=1 TestExample'
    "FINISHED Full | $('a' * 40) | inspect"
)
$ok = 'ok  github.com/Markio520/Cloudy-Music/internal/app  1.0s'
$pass = '--- PASS: TestExample (0.01s)'
function Test-SkipReport($Name, $Summary, $Lines, [switch]$Valid) {
    $output = Join-Path $dir "$Name.csv"
    Set-Content -LiteralPath $full -Value $Summary
    Set-Content -LiteralPath $rerun -Value $Lines
    try {
        & "$PSScriptRoot/skips.ps1" -Full $full -Rerun $rerun -Output $output
    } catch {
        if ($Valid -or (Test-Path -LiteralPath $output)) { throw }
        "Rejected $Name"
        return
    }
    if (!$Valid) { throw "Accepted $Name" }
    $rows = @(Import-Csv -LiteralPath $output)
    if ($rows.Count -ne 1 -or $rows[0].测试用例 -cne 'TestExample' -or $rows[0].行号 -ne '2') {
        throw 'Incorrect test or line number'
    }
}
try {
    Test-SkipReport valid $suite @('=== RUN   TestExample', $pass, $ok) -Valid
    Test-SkipReport anotherPackage $suite @($ok, $pass, 'ok  example.com/another  1s')
    Test-SkipReport unfinished $suite @($pass)
    Test-SkipReport interrupted $suite @($pass, $ok, '=== RUN   TestOther')
    Test-SkipReport failed $suite @($pass, $ok, 'FAIL')
    Test-SkipReport skipped $suite @('--- SKIP: TestExample (0.00s)', $ok)
    Test-SkipReport partial $suite[0..2] @($pass, $ok)
    Test-SkipReport duplicate ($suite + $suite) @($pass, $ok)
} finally {
    # Only files created by this invocation live here. Never recurse.
    Get-ChildItem -LiteralPath $dir.FullName -File | Remove-Item
    Remove-Item -LiteralPath $dir.FullName
}
