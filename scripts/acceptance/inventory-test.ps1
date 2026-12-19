#requires -Version 7.3
# Negative tests run before any executable or extractor can start.
$ErrorActionPreference='Stop'
$root=(New-Item -ItemType Directory -Path "$PSScriptRoot/../../build/inventory-$([guid]::NewGuid())").FullName
$server=@('Cloudy Server.exe','cloudyd.exe','cloudyd-ctl.exe','LICENSE','README.txt','SHA256SUMS.txt')
$player=@('Cloudy Music.exe') + @(Get-Content "$PSScriptRoot/../signedupdate/resources.txt") + @($server | ForEach-Object {"Server/$_"})
$paths=@($player | ForEach-Object {"Player/$_"}) + @($server | ForEach-Object {"Server/$_"}) +
    @('Server/Cloudy-Server.exe','Server/Cloudy-Server-Windows.zip','Installer/Cloudy-Music-Setup.exe','Portable/Cloudy-Music-Portable.zip')
foreach($path in $paths){
    [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName("$root/$path")) | Out-Null
    [IO.File]::WriteAllText("$root/$path",'fixture')
}
function Write-FixtureManifest {
    $paths | ForEach-Object { "$((Get-FileHash -LiteralPath "$root/$_").Hash)  $_" } | Set-Content "$root/SHA256SUMS.txt"
}
function Assert-RejectedInventory([string]$Expected) {
    Push-Location
    try {
        & "$PSScriptRoot/candidate.ps1" -Candidate $root -SevenZip "$root/nonexistent" -InventoryOnly
        throw 'invalid inventory accepted'
    } catch {
        if(!$_.Exception.Message.Contains($Expected)){throw}
        "PASS $Expected"
    } finally { Pop-Location }
}
Write-FixtureManifest
Add-Content "$root/SHA256SUMS.txt" (Get-Content "$root/SHA256SUMS.txt" -First 1)
Assert-RejectedInventory 'files in checksum manifest'
Write-FixtureManifest
Add-Content "$root/SHA256SUMS.txt" "$('0'*64)  ../unexpected"
Assert-RejectedInventory 'unknown checksum entry'
foreach($extra in 'Cloudy Music.exe','private.sqlite','../outside'){
    $stream=[IO.File]::Create("$root/Portable/Cloudy-Music-Portable.zip")
    $zip=[IO.Compression.ZipArchive]::new($stream,[IO.Compression.ZipArchiveMode]::Create)
    try { foreach($name in ($player+@($extra))){ $zip.CreateEntry($name) | Out-Null } }
    finally { $zip.Dispose(); $stream.Dispose() }
    Write-FixtureManifest
    Assert-RejectedInventory 'files in ZIP'
}
[IO.File]::WriteAllText("$root/Player/Server/profile.sqlite",'fixture')
Assert-RejectedInventory 'files in candidate'
