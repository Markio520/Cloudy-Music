#requires -Version 7.3
# Verify NSIS payload without executing the installer against the user's profile.
param([Parameter(Mandatory)][string]$SevenZip,[string]$Candidate='build/windows-candidate',[switch]$InventoryOnly)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location "$PSScriptRoot/../.."
$root=(Resolve-Path -LiteralPath $Candidate).Path
$work=New-Item -ItemType Directory "build/验收 隔离 $([guid]::NewGuid())"
$files=@('Cloudy Server.exe','cloudyd.exe','cloudyd-ctl.exe','LICENSE','README.txt','SHA256SUMS.txt')
$player=@('Cloudy Music.exe') + @(Get-Content "$PSScriptRoot/../signedupdate/resources.txt") + @($files | ForEach-Object {"Server/$_"})
$payload=@($player | ForEach-Object {"Player/$_"}) + @($files | ForEach-Object {"Server/$_"}) +
    @('Server/Cloudy-Server.exe','Server/Cloudy-Server-Windows.zip','Installer/Cloudy-Music-Setup.exe','Portable/Cloudy-Music-Portable.zip')
function Assert-FileInventory([string[]]$Required, [string[]]$Actual, [string]$Label) {
    if ($Required.Count -ne $Actual.Count -or (Compare-Object -ReferenceObject $Required -DifferenceObject $Actual -CaseSensitive)) {
        throw "Unexpected, duplicate or missing files in $Label"
    }
}
function Get-RelativeInventory([string]$Base) {
    Get-ChildItem -LiteralPath $Base -File -Recurse -Force | ForEach-Object {
        [IO.Path]::GetRelativePath($Base,$_.FullName).Replace('\','/')
    }
}
function Assert-ZipInventory([string]$Path, [string[]]$Required) {
    $zip=[IO.Compression.ZipFile]::OpenRead($Path)
    try { Assert-FileInventory $Required @($zip.Entries | ForEach-Object {$_.FullName}) 'ZIP' }
    finally { $zip.Dispose() }
}
$actual=foreach($dir in 'Server','Player','Portable','Installer'){
    Get-RelativeInventory "$root/$dir" | ForEach-Object {"$dir/$_"}
}
Assert-FileInventory $payload $actual 'candidate'
$listed=foreach($line in Get-Content "$root/SHA256SUMS.txt"){
    if($line -notmatch '^([a-fA-F0-9]{64})  (.+)$'){throw 'malformed checksum'}
    $path=$Matches[2].Replace('\','/')
    if($path -cnotin $payload){throw 'unknown checksum entry'}
    if((Get-FileHash -LiteralPath (Join-Path $root $path)).Hash -ne $Matches[1]){throw 'checksum mismatch'}
    $path
}
Assert-FileInventory $payload $listed 'checksum manifest'
"Verified $($listed.Count) SHA256 entries"
Assert-ZipInventory "$root/Portable/Cloudy-Music-Portable.zip" $player
Assert-ZipInventory "$root/Server/Cloudy-Server-Windows.zip" $files
Expand-Archive -LiteralPath "$root/Portable/Cloudy-Music-Portable.zip" -DestinationPath "$work/便携"
Expand-Archive -LiteralPath "$root/Server/Cloudy-Server-Windows.zip" -DestinationPath "$work/独立服务"
& $SevenZip x "$root/Installer/Cloudy-Music-Setup.exe" "-o$work/安装内容" -y | Out-Null
$nsisExtras=@('$PLUGINSDIR/modern-wizard.bmp','$PLUGINSDIR/nsDialogs.dll','$PLUGINSDIR/nsExec.dll','$PLUGINSDIR/System.dll')
Assert-FileInventory ($player+$nsisExtras) @(Get-RelativeInventory "$work/安装内容") 'NSIS'
Assert-FileInventory $player @(Get-RelativeInventory "$work/便携") 'portable'
foreach($file in Get-ChildItem "$root/Player" -Recurse -File){
    $rel=[IO.Path]::GetRelativePath("$root/Player",$file.FullName)
    $hash=(Get-FileHash $file.FullName).Hash
    foreach($folder in '安装内容','便携'){
        if((Get-FileHash -LiteralPath "$work/$folder/$rel").Hash -ne $hash){throw "different payload $rel"}
    }
}
Assert-FileInventory $files @(Get-RelativeInventory "$work/独立服务") 'standalone'
if((Get-FileHash "$root/Server/Cloudy-Server.exe").Hash -ne (Get-FileHash "$root/Player/Server/Cloudy Server.exe").Hash){throw 'Standalone alias differs'}
foreach($file in $files){
    $bundledHash=(Get-FileHash "$root/Player/Server/$file").Hash
    if((Get-FileHash "$work/独立服务/$file").Hash -ne $bundledHash -or (Get-FileHash "$root/Server/$file").Hash -ne $bundledHash){throw 'Standalone file differs'}
}
"NSIS, portable and standalone contents agree"
if($InventoryOnly){return}
# go test returns success for missing or skipped test names. Require a
# top-level PASS for every case on each extracted copy independently.
function Invoke-CandidateTests([string[]]$Packages, [string[]]$Cases, [string]$Timeout) {
    $pattern = '^Test(' + ($Cases -join '|') + ')$'
    $passed = @{}
    go test @Packages -run $pattern -count=1 -v "-timeout=$Timeout" | ForEach-Object {
        if ($_ -match '^--- PASS: Test([A-Za-z0-9_]+) ') { $passed[$Matches[1]] = $true }
        $_
    }
    if ($LASTEXITCODE) { throw "Candidate tests failed in $Packages" }
    foreach ($case in $Cases) {
        if (!$passed[$case]) { throw "Test$case missing or skipped in $Packages" }
    }
}
$env:CLOUDY_TEST_BUNDLED_SERVER="$work/便携/Server"
Invoke-CandidateTests @('./internal/app') @('InstalledServerExport') '2m'
$env:CLOUDYD_EXE="$work/独立服务/cloudyd.exe"
$env:CLOUDY_SERVER_TEST_DAEMON=$env:CLOUDYD_EXE
$env:CLOUDY_MUSIC_TEST_SERVER=$env:CLOUDYD_EXE
$env:CLOUDY_MUSIC_TEST_EXE="$work/便携/Cloudy Music.exe"
$env:CLOUDY_TEST_LX_PLAYER=$env:CLOUDY_MUSIC_TEST_EXE
Invoke-CandidateTests @('./scripts/acceptance','./cmd/cloudyd','./internal/serverui') @(
    'CloudydBackupRestoreAndOldProtocol','Packaged','PackagedAccounts','PackagedLX',
    'PackagedFourProfiles','HeadlessBinary','ManagerLifecycle','ConfirmedDaemonMigration','AdminBinary'
) '4m'
Invoke-CandidateTests @('./internal/privatecloud') @('DistributionAndSyncMemory') '2m'
$env:CLOUDY_MUSIC_TEST_EXE="$work/安装内容/Cloudy Music.exe"
$env:CLOUDY_LAUNCH_PLAYER=$env:CLOUDY_MUSIC_TEST_EXE
$env:CLOUDY_LAUNCH_DESKTOP=$null
Invoke-CandidateTests @('./scripts/acceptance') @('Packaged','PackagedServerLaunch') '3m'
New-Item -ItemType Directory -Force -Path "$root/Performance" | Out-Null
go run ./scripts/server/measure -bin "$work/独立服务" -out "$root/Performance/server.json"
