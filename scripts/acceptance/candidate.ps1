#requires -Version 5.1
# Verify NSIS payload without executing the installer against the user's profile.
param(
    [string]$SevenZip = '',
    [string]$Candidate = 'build/windows-candidate',
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$')]
    [string]$Batch,
    [switch]$InventoryOnly
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Add-Type -AssemblyName System.IO.Compression.FileSystem

function Resolve-FullPath([string]$Path, [string]$BasePath) {
    if ([IO.Path]::IsPathRooted($Path)) {
        return [IO.Path]::GetFullPath($Path)
    }
    return [IO.Path]::GetFullPath((Join-Path $BasePath $Path))
}

function Get-RelativePathCompat([string]$BasePath, [string]$TargetPath) {
    $baseFull = [IO.Path]::GetFullPath($BasePath).TrimEnd('\', '/') + '\'
    $targetFull = [IO.Path]::GetFullPath($TargetPath)
    if ($targetFull.StartsWith($baseFull, [StringComparison]::OrdinalIgnoreCase)) {
        return $targetFull.Substring($baseFull.Length)
    }
    $baseUri = New-Object System.Uri($baseFull)
    $targetUri = New-Object System.Uri($targetFull)
    return [System.Uri]::UnescapeDataString($baseUri.MakeRelativeUri($targetUri).ToString()).Replace('/', '\')
}

function Resolve-SevenZip([string]$Explicit) {
    if (-not [string]::IsNullOrWhiteSpace($Explicit)) {
        if (-not (Test-Path -LiteralPath $Explicit -PathType Leaf)) {
            throw "Specified 7z executable not found: $Explicit"
        }
        return (Resolve-Path -LiteralPath $Explicit).Path
    }
    $cmd = Get-Command 7z.exe, 7z -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd -and $cmd.Source) { return $cmd.Source }

    $candidates = New-Object 'System.Collections.Generic.List[string]'
    if ($env:ProgramFiles) { [void]$candidates.Add((Join-Path $env:ProgramFiles '7-Zip\7z.exe')) }
    if (${env:ProgramFiles(x86)}) { [void]$candidates.Add((Join-Path ${env:ProgramFiles(x86)} '7-Zip\7z.exe')) }
    [void]$candidates.Add('C:\Program Files\7-Zip\7z.exe')
    [void]$candidates.Add('C:\Program Files (x86)\7-Zip\7z.exe')
    if ($env:LOCALAPPDATA) {
        $stDir = Join-Path $env:LOCALAPPDATA 'SourceTree'
        if (Test-Path -LiteralPath $stDir -PathType Container) {
            Get-ChildItem -LiteralPath $stDir -Directory -Filter 'app-*' -ErrorAction SilentlyContinue |
                Sort-Object Name -Descending |
                ForEach-Object { [void]$candidates.Add((Join-Path $_.FullName 'tools\7z.exe')) }
        }
    }

    foreach ($c in $candidates) {
        if ($c -and (Test-Path -LiteralPath $c -PathType Leaf)) {
            return $c
        }
    }
    throw '7z.exe not found in PATH or standard locations; pass -SevenZip <path>'
}

if (-not [string]::IsNullOrWhiteSpace($SevenZip)) {
    $SevenZip = Resolve-FullPath $SevenZip $PWD.Path
}
$savedCloudyEnv = @{}
foreach ($envName in @(
    'CLOUDY_TEST_BUNDLED_SERVER', 'CLOUDYD_EXE', 'CLOUDY_SERVER_TEST_DAEMON',
    'CLOUDY_MUSIC_TEST_SERVER', 'CLOUDY_MUSIC_TEST_EXE', 'CLOUDY_TEST_LX_PLAYER',
    'CLOUDY_LAUNCH_PLAYER', 'CLOUDY_LAUNCH_DESKTOP'
)) {
    if (Test-Path -LiteralPath "Env:$envName") {
        $savedCloudyEnv[$envName] = (Get-Item -LiteralPath "Env:$envName").Value
    } else {
        $savedCloudyEnv[$envName] = $null
    }
}
$work = $null
Push-Location (Resolve-FullPath '../..' $PSScriptRoot)
try {
$root = (Resolve-Path -LiteralPath $Candidate).Path
$files = @('Cloudy Server.exe', 'cloudyd.exe', 'cloudyd-ctl.exe', 'LICENSE', 'README.txt', 'SHA256SUMS.txt')
$player = @('Cloudy Music.exe') + @(Get-Content -LiteralPath (Join-Path $PSScriptRoot '../signedupdate/resources.txt')) + @($files | ForEach-Object { "Server/$_" })
$payload = @($player | ForEach-Object { "Player/$_" }) + @($files | ForEach-Object { "Server/$_" }) +
    @('Server/Cloudy-Server.exe', 'Server/Cloudy-Server-Windows.zip', 'Installer/Cloudy-Music-Setup.exe', 'Portable/Cloudy-Music-Portable.zip')

function Assert-FileInventory([string[]]$Required, [string[]]$Actual, [string]$Label) {
    if ($Required.Count -ne $Actual.Count -or (Compare-Object -ReferenceObject $Required -DifferenceObject $Actual -CaseSensitive)) {
        throw "Unexpected, duplicate or missing files in $Label"
    }
}

function Get-RelativeInventory([string]$Base) {
    Get-ChildItem -LiteralPath $Base -File -Recurse -Force | ForEach-Object {
        (Get-RelativePathCompat $Base $_.FullName).Replace('\', '/')
    }
}

# Reject links before hashing through them. Both source directories include the
# same six regular files, while only the five payloads are listed in each sum file.
function Assert-ServerPath([string]$Relative, [switch]$Folder) {
    $item = Get-Item -LiteralPath (Join-Path $root $Relative) -Force
    if (($item.Attributes -band ([IO.FileAttributes]::ReparsePoint -bor [IO.FileAttributes]::Device)) -or
        $item.PSIsContainer -ne $Folder.IsPresent -or (-not $Folder -and $item.Length -eq 0)) {
        throw "Invalid Server path or empty file: $Relative"
    }
}

function Assert-ServerManifest([string]$Directory, [hashtable]$Digests) {
    $path = Join-Path $root "$Directory/SHA256SUMS.txt"
    if ((Get-Item -LiteralPath $path).Length -gt 1024) { throw "Oversized manifest in $Directory" }
    # Read raw ASCII like the native verifier. Do not strip a BOM or whitespace
    # from a filename. Accept CRLF or LF and at most one final line break.
    $raw = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($path))
    $lines = ($raw -creplace '\r?\n\z', '') -csplit '\r?\n'
    $remaining = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::Ordinal)
    foreach ($name in $files) {
        if ($name -cne 'SHA256SUMS.txt') { [void]$remaining.Add($name) }
    }
    foreach ($line in $lines) {
        $entry = [regex]::Match($line, '\A([0-9a-fA-F]{64})  ([ -~]+)\z')
        if (-not $entry.Success) { throw "Malformed manifest in $Directory" }
        $name = $entry.Groups[2].Value
        if (-not $remaining.Remove($name)) { throw "Unexpected or duplicate entry in $Directory" }
        if ($Digests["$Directory/$name"] -ne $entry.Groups[1].Value) { throw "Inner checksum mismatch in $Directory" }
    }
    if ($remaining.Count) { throw "Missing entry in $Directory" }
}

function Assert-ZipInventory([string]$Path, [string[]]$Required, [string]$Prefix, [hashtable]$Digests) {
    $zip = [IO.Compression.ZipFile]::OpenRead($Path)
    try {
        Assert-FileInventory $Required @($zip.Entries | ForEach-Object { $_.FullName }) 'ZIP'
        # A valid directory manifest cannot vouch for substituted ZIP members.
        foreach ($entry in $zip.Entries) {
            $key = "$Prefix/$($entry.FullName)"
            if ($Prefix -eq 'Player' -and -not $entry.FullName.StartsWith('Server/', [StringComparison]::Ordinal)) { continue }
            # Accept unspecified or regular UNIX types only. The low Windows
            # bits 0x400, 0x40 and 0x10 indicate reparse, device and directory.
            $kind = ($entry.ExternalAttributes -shr 16) -band 0xf000
            if ($kind -notin 0, 0x8000 -or ($entry.ExternalAttributes -band 0x450) -or $entry.Length -eq 0) {
                throw "Invalid Server ZIP file: $key"
            }
            if ($entry.Length -ne (Get-Item -LiteralPath (Join-Path $root $key) -Force).Length) {
                throw "Server ZIP length mismatch: $key"
            }
            $stream = $entry.Open()
            try { $hash = (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash }
            finally { $stream.Dispose() }
            if ($hash -ne $Digests[$key]) { throw "Server ZIP checksum mismatch: $key" }
        }
    }
    finally { $zip.Dispose() }
}

Assert-ServerPath 'Player' -Folder
foreach ($dir in 'Player/Server', 'Server') {
    Assert-ServerPath $dir -Folder
    foreach ($file in $files) { Assert-ServerPath "$dir/$file" }
}
Assert-ServerPath 'Server/Cloudy-Server.exe'
$actual = @(foreach ($dir in 'Server', 'Player', 'Portable', 'Installer') {
    Get-RelativeInventory "$root/$dir" | ForEach-Object { "$dir/$_" }
})
Assert-FileInventory $payload $actual 'candidate'
$digests = @{}
$listed = @(foreach ($line in Get-Content -LiteralPath "$root/SHA256SUMS.txt") {
    if ($line -notmatch '^([a-fA-F0-9]{64})  (.+)$') { throw 'malformed checksum' }
    $path = $Matches[2].Replace('\', '/')
    if ($path -cnotin $payload) { throw 'unknown checksum entry' }
    $digests[$path] = (Get-FileHash -LiteralPath (Join-Path $root $path) -Algorithm SHA256).Hash
    if ($digests[$path] -ne $Matches[1]) { throw 'checksum mismatch' }
    $path
})
Assert-FileInventory $payload $listed 'checksum manifest'
"Verified $($listed.Count) SHA256 entries"
foreach ($dir in 'Player/Server', 'Server') { Assert-ServerManifest $dir $digests }
foreach ($file in $files) {
    if ($digests["Player/Server/$file"] -ne $digests["Server/$file"]) { throw 'Standalone file differs' }
}
if ($digests['Server/Cloudy-Server.exe'] -ne $digests['Server/Cloudy Server.exe']) { throw 'Standalone alias differs' }
"Verified both Server manifests (five payloads each)"
Assert-ZipInventory "$root/Portable/Cloudy-Music-Portable.zip" $player 'Player' $digests
Assert-ZipInventory "$root/Server/Cloudy-Server-Windows.zip" $files 'Server' $digests
$SevenZip = Resolve-SevenZip $SevenZip
$scratch = Resolve-FullPath 'build/temp' $PWD.Path
if ($Batch) { $scratch = Join-Path $scratch $Batch }
foreach ($dir in (Join-Path $PWD.Path 'build'), (Join-Path $PWD.Path 'build/temp'), $scratch) {
    if ((Test-Path -LiteralPath $dir) -and ((Get-Item -LiteralPath $dir -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw "Linked inventory staging directory: $dir"
    }
}
$workPath = [IO.Path]::GetFullPath((Join-Path $scratch "验收 隔离 $([guid]::NewGuid())"))
New-Item -ItemType Directory -Force -Path $scratch | Out-Null
$work = New-Item -ItemType Directory -Path $workPath
Expand-Archive -LiteralPath "$root/Portable/Cloudy-Music-Portable.zip" -DestinationPath "$work/便携"
Expand-Archive -LiteralPath "$root/Server/Cloudy-Server-Windows.zip" -DestinationPath "$work/独立服务"
& $SevenZip x "$root/Installer/Cloudy-Music-Setup.exe" "-o$work/安装内容" -y | Out-Null
if ($LASTEXITCODE -ne 0) { throw "7z extraction failed with exit code $LASTEXITCODE" }
$nsisExtras = @('$PLUGINSDIR/modern-wizard.bmp', '$PLUGINSDIR/nsDialogs.dll', '$PLUGINSDIR/nsExec.dll', '$PLUGINSDIR/System.dll')
# Newer 7-Zip versions extract the NSIS-generated uninstaller stub as Uninstall.exe.
$nsisActual = @(Get-RelativeInventory "$work/安装内容" | Where-Object { $_ -cne 'Uninstall.exe' })
Assert-FileInventory ($player + $nsisExtras) $nsisActual 'NSIS'
Assert-FileInventory $player @(Get-RelativeInventory "$work/便携") 'portable'
foreach ($file in Get-ChildItem "$root/Player" -Recurse -File) {
    $rel = Get-RelativePathCompat "$root/Player" $file.FullName
    $hash = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash
    foreach ($folder in '安装内容', '便携') {
        if ((Get-FileHash -LiteralPath "$work/$folder/$rel" -Algorithm SHA256).Hash -ne $hash) { throw "different payload $rel" }
    }
}
Assert-FileInventory $files @(Get-RelativeInventory "$work/独立服务") 'standalone'
if ((Get-FileHash -LiteralPath "$root/Server/Cloudy-Server.exe" -Algorithm SHA256).Hash -ne (Get-FileHash -LiteralPath "$root/Player/Server/Cloudy Server.exe" -Algorithm SHA256).Hash) { throw 'Standalone alias differs' }
foreach ($file in $files) {
    $bundledHash = (Get-FileHash -LiteralPath "$root/Player/Server/$file" -Algorithm SHA256).Hash
    if ((Get-FileHash -LiteralPath "$work/独立服务/$file" -Algorithm SHA256).Hash -ne $bundledHash -or (Get-FileHash -LiteralPath "$root/Server/$file" -Algorithm SHA256).Hash -ne $bundledHash) { throw 'Standalone file differs' }
}
"NSIS, portable and standalone contents agree"
if ($InventoryOnly) { return }
# go test returns success for missing or skipped test names. Require a
# top-level PASS for every case on each extracted copy independently.
function Invoke-CandidateTests([string[]]$Packages, [string[]]$Cases, [string]$Timeout) {
    $pattern = '^Test(' + ($Cases -join '|') + ')$'
    $passed = @{}
    & go test @Packages -run $pattern -count=1 -v "-timeout=$Timeout" | ForEach-Object {
        if ($_ -match '^--- PASS: Test([A-Za-z0-9_]+) ') { $passed[$Matches[1]] = $true }
        $_
    }
    if ($LASTEXITCODE) { throw "Candidate tests failed in $Packages" }
    foreach ($case in $Cases) {
        if (-not $passed[$case]) { throw "Test$case missing or skipped in $Packages" }
    }
}
$env:CLOUDY_TEST_BUNDLED_SERVER = "$work/便携/Server"
Invoke-CandidateTests @('./internal/app') @('InstalledServerExport') '2m'
$env:CLOUDYD_EXE = "$work/独立服务/cloudyd.exe"
$env:CLOUDY_SERVER_TEST_DAEMON = $env:CLOUDYD_EXE
$env:CLOUDY_MUSIC_TEST_SERVER = $env:CLOUDYD_EXE
$env:CLOUDY_MUSIC_TEST_EXE = "$work/便携/Cloudy Music.exe"
$env:CLOUDY_TEST_LX_PLAYER = $env:CLOUDY_MUSIC_TEST_EXE
Invoke-CandidateTests @('./scripts/acceptance', './cmd/cloudyd', './internal/serverui') @(
    'CloudydBackupRestoreAndOldProtocol', 'Packaged', 'PackagedAccounts', 'PackagedLX',
    'PackagedFourProfiles', 'HeadlessBinary', 'ManagerLifecycle', 'ConfirmedDaemonMigration', 'AdminBinary'
) '4m'
Invoke-CandidateTests @('./internal/privatecloud') @('DistributionAndSyncMemory') '2m'
$env:CLOUDY_MUSIC_TEST_EXE = "$work/安装内容/Cloudy Music.exe"
$env:CLOUDY_LAUNCH_PLAYER = $env:CLOUDY_MUSIC_TEST_EXE
$env:CLOUDY_LAUNCH_DESKTOP = $null
Invoke-CandidateTests @('./scripts/acceptance') @('Packaged', 'PackagedServerLaunch') '3m'
New-Item -ItemType Directory -Force -Path "$root/Performance" | Out-Null
& go run ./scripts/server/measure -bin "$work/独立服务" -out "$root/Performance/server.json"
if ($LASTEXITCODE -ne 0) { throw "server measure failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
    foreach ($kv in $savedCloudyEnv.GetEnumerator()) {
        if ($null -eq $kv.Value) {
            Remove-Item -LiteralPath "Env:$($kv.Key)" -ErrorAction SilentlyContinue
        } else {
            Set-Item -LiteralPath "Env:$($kv.Key)" -Value $kv.Value
        }
    }
    if ($work -and (Test-Path -LiteralPath $work.FullName)) {
        if ((Resolve-Path -LiteralPath $work.FullName).ProviderPath -ne $workPath -or
            [IO.Path]::GetDirectoryName($workPath) -ne $scratch -or
            ((Get-Item -LiteralPath $workPath -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw 'Unexpected candidate inventory directory'
        }
        Remove-Item -LiteralPath $work.FullName -Recurse -Force -ErrorAction SilentlyContinue
    }
}
