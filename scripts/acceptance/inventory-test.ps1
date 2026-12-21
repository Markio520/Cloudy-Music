#requires -Version 7.3
# Negative tests run before any executable or extractor can start.
$ErrorActionPreference='Stop'
$savedCloudyEnv=@{}
foreach ($item in (Get-ChildItem Env:CLOUDY* -ErrorAction SilentlyContinue)) {
    $savedCloudyEnv[$item.Name]=$item.Value
}
$root=(New-Item -ItemType Directory -Force -Path "$PSScriptRoot/../../build/temp/inventory-$([guid]::NewGuid())").FullName
try {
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
function Assert-RejectedInventory([string]$Expected, [switch]$AfterOuter) {
    $seen=[Collections.Generic.List[string]]::new()
    Push-Location
    try {
        & "$PSScriptRoot/candidate.ps1" -Candidate $root -SevenZip "$root/nonexistent" -InventoryOnly |
            ForEach-Object { $seen.Add($_) }
        throw 'invalid inventory accepted'
    } catch {
        if(!$_.Exception.Message.Contains($Expected)){throw}
        if($AfterOuter -and !$seen.Contains('Verified 26 SHA256 entries')) {throw 'Did not reach inner validation'}
        "PASS $Expected"
    } finally { Pop-Location }
}
$valid=@(foreach ($name in $server) {
    if ($name -cne 'SHA256SUMS.txt') { "$((Get-FileHash -LiteralPath "$root/Server/$name").Hash)  $name" }
})
foreach ($dir in 'Player/Server','Server') {
    [IO.File]::WriteAllText("$root/$dir/SHA256SUMS.txt",($valid -join "`r`n"))
}
Write-FixtureManifest
Add-Content "$root/SHA256SUMS.txt" (Get-Content "$root/SHA256SUMS.txt" -First 1)
Assert-RejectedInventory 'files in checksum manifest'
Write-FixtureManifest
Add-Content "$root/SHA256SUMS.txt" "$('0'*64)  ../unexpected"
Assert-RejectedInventory 'unknown checksum entry'
# The outer digests are recomputed for every mutation. Each inner manifest
# must fail on its own before cross-copy or ZIP comparison.
foreach ($dir in 'Player/Server','Server') {
    $file="$root/$dir/SHA256SUMS.txt"
    $raw=[IO.File]::ReadAllText($file)
    $badName="Unexpected or duplicate entry in $dir"
    $malformed="Malformed manifest in $dir"
    $cases=@(
        @{Label='wrong digest'; Text=('0'*64)+$raw.Substring(64); Expected="Inner checksum mismatch in $dir"}
        @{Label='non-hex'; Text='g'+$raw.Substring(1); Expected=$malformed}
        @{Label='missing'; Text=($valid[1..4] -join "`n"); Expected="Missing entry in $dir"}
        @{Label='duplicate instead of fifth'; Text=($valid[0,1,2,3,3] -join "`n"); Expected=$badName}
        @{Label='sixth entry'; Text=$raw+"`n"+$valid[0]; Expected=$badName}
        @{Label='self reference'; Text=$raw.Replace('README.txt','SHA256SUMS.txt'); Expected=$badName}
        @{Label='different case'; Text=$raw.Replace('README.txt','readme.txt'); Expected=$badName}
        @{Label='traversal'; Text=$raw.Replace('LICENSE','../LICENSE'); Expected=$badName}
        @{Label='extra blank line'; Text=$raw+"`n`n"; Expected=$malformed}
        @{Label='byte order mark'; Text=([string][char]0xfeff)+$raw; Expected=$malformed}
    )
    foreach ($case in $cases) {
        [IO.File]::WriteAllText($file,$case.Text)
        Write-FixtureManifest
        "Testing $dir $($case.Label)"
        Assert-RejectedInventory $case.Expected -AfterOuter
    }
    [IO.File]::WriteAllText($file,$raw)
    # Even a listed, correctly hashed zero-byte payload is unusable.
    $target="$root/$dir/cloudyd.exe"
    [IO.File]::WriteAllText($target,'')
    $empty=(Get-FileHash -LiteralPath $target).Hash
    [IO.File]::WriteAllText($file,($raw.Replace($valid[1],"$empty  cloudyd.exe")))
    Write-FixtureManifest
    Assert-RejectedInventory "Invalid Server path or empty file: $dir/cloudyd.exe"
    [IO.File]::WriteAllText($target,'fixture')
    [IO.File]::WriteAllText($file,$raw)
}
foreach($extra in 'Cloudy Music.exe','private.sqlite','../outside'){
    $stream=[IO.File]::Create("$root/Portable/Cloudy-Music-Portable.zip")
    $zip=[IO.Compression.ZipArchive]::new($stream,[IO.Compression.ZipArchiveMode]::Create)
    try { foreach($name in ($player+@($extra))){ $zip.CreateEntry($name) | Out-Null } }
    finally { $zip.Dispose(); $stream.Dispose() }
    Write-FixtureManifest
    Assert-RejectedInventory 'files in ZIP'
}
# Correct names and outer digests cannot hide links or substituted inner files.
function Write-FixtureArchive([string]$Directory,[string]$Fault) {
    if ($Directory -eq 'Player') {
        $archive='Portable/Cloudy-Music-Portable.zip'
        $entries=$player
    } else {
        $archive='Server/Cloudy-Server-Windows.zip'
        $entries=$server
    }
    $stream=[IO.File]::Create("$root/$archive")
    $zip=[IO.Compression.ZipArchive]::new($stream,[IO.Compression.ZipArchiveMode]::Create)
    try {
        foreach ($name in $entries) {
            $entry=$zip.CreateEntry($name)
            $bytes=[IO.File]::ReadAllBytes("$root/$Directory/$name")
            if ($name.EndsWith('SHA256SUMS.txt')) {
                if ($Fault -eq 'link') { $entry.ExternalAttributes=0xa000 -shl 16 }
                if ($Fault -eq 'reparse') { $entry.ExternalAttributes=0x400 }
                if ($Fault -eq 'digest') { $bytes[0]=$bytes[0] -bxor 1 }
                if ($Fault -eq 'length') { $bytes=[byte[]](0) }
            }
            $out=$entry.Open()
            try { $out.Write($bytes,0,$bytes.Length) } finally { $out.Dispose() }
        }
    } finally { $zip.Dispose(); $stream.Dispose() }
}
foreach ($dir in 'Player','Server') {
    foreach ($fault in 'link','reparse','digest','length') {
        Write-FixtureArchive $dir $fault
        Write-FixtureManifest
        $expected=switch ($fault) {
            'digest' {'Server ZIP checksum mismatch'}
            'length' {'Server ZIP length mismatch'}
            default {'Invalid Server ZIP file'}
        }
        "Testing $dir ZIP $fault"
        Assert-RejectedInventory $expected -AfterOuter
    }
    Write-FixtureArchive $dir ''
}
[IO.File]::WriteAllText("$root/Player/Server/profile.sqlite",'fixture')
Assert-RejectedInventory 'files in candidate'

# These directory substitutes must fail before reading any checksum through them.
foreach ($name in 'Server/cloudyd.exe','Player/Server/SHA256SUMS.txt') {
    Rename-Item -LiteralPath "$root/$name" -NewName 'fixture.bak'
    [IO.Directory]::CreateDirectory("$root/$name") | Out-Null
    Assert-RejectedInventory "Invalid Server path or empty file: $name"
}
} finally {
    foreach ($item in (Get-ChildItem Env:CLOUDY* -ErrorAction SilentlyContinue)) {
        if (-not $savedCloudyEnv.ContainsKey($item.Name)) {
            Remove-Item -LiteralPath "Env:$($item.Name)" -ErrorAction SilentlyContinue
        }
    }
    foreach ($kv in $savedCloudyEnv.GetEnumerator()) {
        Set-Item -LiteralPath "Env:$($kv.Key)" -Value $kv.Value
    }
    if ($root -and (Test-Path -LiteralPath $root)) {
        Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
    }
}
