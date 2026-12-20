#requires -Version 7.3
# Run in a child pwsh process. Only use a locally built, trusted candidate.
param(
    [Parameter(Mandatory)][string]$SevenZip,
    [string]$Candidate='build/windows-candidate',
    [switch]$Continuous
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location "$PSScriptRoot/../.."
$root=(Resolve-Path -LiteralPath $Candidate).Path
$dir=(New-Item -ItemType Directory -Path "$root/Tests/experience-$([guid]::NewGuid())").FullName
"Evidence $dir"
# Validate before starting the player. The manifest alone is not a signature.
pwsh -NoProfile -File "$PSScriptRoot/candidate.ps1" -InventoryOnly -Candidate $root -SevenZip $SevenZip *> "$dir/inventory.log"
$player="$root/Player/Cloudy Music.exe"
$env:CLOUDY_WELCOME_PLAYER=$player
$env:CLOUDY_SCOPE_PLAYER=$player
$env:CLOUDY_TEST_LIBRARY_PLAYER=$player
$env:CLOUDY_TEST_MEMORY_PLAYER=$player
$env:CLOUDY_TEST_CONTINUOUS_PLAYER=$player
$env:CLOUDY_TEST_AAC_PLAYER=$player
$env:CLOUDY_TEST_TUNNEL_SERVER="$root/Server/cloudyd.exe"
$env:CLOUDY_WELCOME_SHOTS=(New-Item -ItemType Directory -Path "$dir/screens").FullName
$env:CLOUDY_MUSIC_SOURCE_CREDENTIALS=$null
$env:CLOUDY_MCP_AUDIBLE='0'
$env:GOWORK='off'
Get-FileHash -LiteralPath $player,$env:CLOUDY_TEST_TUNNEL_SERVER | Select-Object Hash,Path | ConvertTo-Json | Set-Content "$dir/binaries.json"
$tests=@('TestPackagedWelcomeImport','TestPackagedRestoreScope','TestPackagedRestoreConcurrent','TestPackagedADTSRewind','TestPackagedLargeLibrary','TestTunnelCurrent','TestPlayerMemory')
if($Continuous){$tests+='TestContinuousQueue'}
foreach($test in $tests){
    $log="$dir/$test.log"
    $pattern='^'+$test+'$'
    go test ./scripts/acceptance -run $pattern -v -count=1 -timeout 10m *> $log
    if(!(Select-String -LiteralPath $log -Pattern "^--- PASS: $test " -Quiet)){
        throw "$test did not run to completion. Inspect $log"
    }
    "PASS $test"
}
