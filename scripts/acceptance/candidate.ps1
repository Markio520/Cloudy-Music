#requires -Version 7.3
# Verify NSIS payload without executing the installer against the user's profile.
param([Parameter(Mandatory)][string]$SevenZip,[string]$Candidate='build/windows-candidate')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location "$PSScriptRoot/../.."
$root=(Resolve-Path -LiteralPath $Candidate).Path
$work=New-Item -ItemType Directory "build/验收 隔离 $([guid]::NewGuid())"
$expected=0
foreach($line in Get-Content "$root/SHA256SUMS.txt"){
    if($line -notmatch '^([a-fA-F0-9]{64})  (.+)$'){throw 'malformed checksum'}
    if((Get-FileHash -LiteralPath (Join-Path $root $Matches[2])).Hash -ne $Matches[1]){throw 'checksum mismatch'}
    $expected++
}
if($expected -eq 0){throw 'empty checksum file'}
"Verified $expected SHA256 entries"
Expand-Archive -LiteralPath "$root/Portable/Cloudy-Music-Portable.zip" -DestinationPath "$work/便携"
Expand-Archive -LiteralPath "$root/Server/Cloudy-Server-Windows.zip" -DestinationPath "$work/独立服务"
& $SevenZip x "$root/Installer/Cloudy-Music-Setup.exe" "-o$work/安装内容" -y | Out-Null
foreach($file in Get-ChildItem "$root/Player" -Recurse -File){
    $rel=[IO.Path]::GetRelativePath("$root/Player",$file.FullName)
    $hash=(Get-FileHash $file.FullName).Hash
    foreach($folder in '安装内容','便携'){
        if((Get-FileHash -LiteralPath "$work/$folder/$rel").Hash -ne $hash){throw "different payload $rel"}
    }
}
$files=@('Cloudy Server.exe','cloudyd.exe','cloudyd-ctl.exe','LICENSE','README.txt','SHA256SUMS.txt')
if(Compare-Object $files @(Get-ChildItem "$work/独立服务" -Force -Name)){throw 'Unexpected standalone files'}
foreach($file in $files){
    if((Get-FileHash "$work/独立服务/$file").Hash -ne (Get-FileHash "$root/Player/Server/$file").Hash){throw 'Standalone file differs'}
}
"NSIS, portable and standalone contents agree"
$env:CLOUDY_TEST_BUNDLED_SERVER="$work/便携/Server"
go test ./internal/app -run '^TestInstalledServerExport$' -count=1 -v -timeout 2m
$env:CLOUDYD_EXE="$work/独立服务/cloudyd.exe"
$env:CLOUDY_SERVER_TEST_DAEMON=$env:CLOUDYD_EXE
$env:CLOUDY_MUSIC_TEST_SERVER=$env:CLOUDYD_EXE
$env:CLOUDY_MUSIC_TEST_EXE="$work/便携/Cloudy Music.exe"
$env:CLOUDY_TEST_LX_PLAYER=$env:CLOUDY_MUSIC_TEST_EXE
go test ./scripts/acceptance ./cmd/cloudyd ./internal/serverui -run '^Test(CloudydBackupRestoreAndOldProtocol|Packaged|PackagedAccounts|PackagedLX|PackagedFourProfiles|HeadlessBinary|ManagerLifecycle|AdminBinary)$' -count=1 -v -timeout 4m
$env:CLOUDY_MUSIC_TEST_EXE="$work/安装内容/Cloudy Music.exe"
go test ./scripts/acceptance -run '^TestPackaged$' -count=1 -v -timeout 3m
New-Item -ItemType Directory -Force -Path "$root/Performance" | Out-Null
go run ./scripts/server/measure -bin "$work/独立服务" -out "$root/Performance/server.json"
