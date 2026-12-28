#requires -Version 5.1
# Build only tracked files at HEAD by default, never local credentials or untracked resources.
# Pass -AllowWorkingTreeSnapshot for pre-commit verification using a clean isolated snapshot.
param(
    [string]$Output = 'build/windows-candidate',
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$')]
    [string]$Batch,
    [switch]$AllowWorkingTreeSnapshot,
    [string]$SevenZip = ''
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$env:GOWORK = 'off'
$env:GOENV = 'off'
$env:GOFLAGS = $null
$env:GOEXPERIMENT = $null
$env:GOCACHEPROG = $null
$env:GOAMD64 = 'v1'
$env:CGO_ENABLED = '0'
$env:GIT_NO_REPLACE_OBJECTS = '1'
$env:MYGO_SIGNER = $null
$env:MYGO_SIGN_SETTINGS = $null
$env:MYGO_LDFLAGS = $null
$env:MYGO_INSPECTOR = $null
$env:MYGO_UPDATER_PRIVATE_KEY = $null
$env:MYGO_UPDATER_DELTA_FEEDS = $null
$env:GOARCH = 'amd64'
$env:GOOS = 'windows'

function Assert-LastExitCode([string]$Step) {
    if ($LASTEXITCODE -ne 0) {
        throw "$Step failed with exit code $LASTEXITCODE"
    }
}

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

function Write-Utf8NoBom([string]$Path, [string]$Content) {
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [IO.File]::WriteAllText($Path, $Content, $utf8NoBom)
}

function Write-AsciiFile([string]$Path, [string]$Content) {
    [IO.File]::WriteAllText($Path, $Content, [Text.Encoding]::ASCII)
}

function Test-SnapshotExcluded([string]$RelativeSlashPath) {
    if ([string]::IsNullOrWhiteSpace($RelativeSlashPath)) { return $true }
    $norm = $RelativeSlashPath.Replace('\', '/').TrimStart('/')
    if ($norm -eq '.git' -or $norm.StartsWith('.git/', [StringComparison]::OrdinalIgnoreCase)) { return $true }
    if ($norm -eq 'build' -or $norm.StartsWith('build/', [StringComparison]::OrdinalIgnoreCase)) { return $true }
    if ($norm.StartsWith('resources/windows-amd64/Server/', [StringComparison]::OrdinalIgnoreCase)) { return $true }
    $leaf = [IO.Path]::GetFileName($norm)
    if ($leaf -match '(?i)\.(pfx|p12|pem|key|seed|jks|keystore|cloudysource|cloudybridge|apk|aar)$' -or
        $leaf -in @('release.properties', 'local.properties', 'custom-sources.json', 'cloud-device.json') -or
        ($leaf -like '.env*' -and $leaf -notlike '*.example')) { throw 'Private or generated file in candidate input' }
    if ($leaf -like '*.sqlite' -or $leaf -like '*.sqlite-*' -or $leaf -like '*.db' -or $leaf -like '*.log') { return $true }
    return $false
}

Set-Location (Resolve-FullPath '..' $PSScriptRoot)
$repoRoot = $PWD.Path
$dest = Resolve-FullPath $Output $repoRoot
if (Test-Path -LiteralPath $dest) {
    if (-not (Test-Path -LiteralPath $dest -PathType Container) -or
        (Get-Item -LiteralPath $dest -Force).Attributes -band [IO.FileAttributes]::ReparsePoint -or
        (Get-ChildItem -LiteralPath $dest -Force | Select-Object -First 1)) {
        throw "Candidate output must be a new or empty directory: $dest"
    }
}
$rev = (& git rev-parse HEAD).Trim()
Assert-LastExitCode 'git rev-parse HEAD'

$scratch = Join-Path $repoRoot 'build/temp'
if ($Batch) { $scratch = Join-Path $scratch $Batch }
$stagePath = [IO.Path]::GetFullPath((Join-Path $scratch "pack-$([guid]::NewGuid())"))
foreach ($dir in (Join-Path $repoRoot 'build'), (Join-Path $repoRoot 'build/temp'), $scratch) {
    if ((Test-Path -LiteralPath $dir) -and ((Get-Item -LiteralPath $dir -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw "Linked candidate staging directory: $dir"
    }
}
New-Item -ItemType Directory -Force -Path $scratch | Out-Null
$stage = New-Item -ItemType Directory -Path $stagePath
$srcDir = Join-Path $stage.FullName 'src'
$sourceZip = Join-Path $stage.FullName 'source.zip'
$changedFilesPath = Join-Path $stage.FullName 'changed-files.txt'
$changedLines = @()

try {
    if ($AllowWorkingTreeSnapshot) {
        $rawStatus = @(& git -c core.quotepath=false status --porcelain=v1 -uall)
        Assert-LastExitCode 'git status --porcelain'
        $changedLines = @($rawStatus | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
        Write-Utf8NoBom $changedFilesPath (($changedLines -join "`n") + $(if ($changedLines.Count -gt 0) { "`n" } else { '' }))

        $tracked = @(& git -c core.quotepath=false ls-files)
        Assert-LastExitCode 'git ls-files'
        $untracked = @(& git -c core.quotepath=false ls-files --others --exclude-standard)
        Assert-LastExitCode 'git ls-files --others'

        New-Item -ItemType Directory -Force -Path $srcDir | Out-Null
        $seen = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::Ordinal)
        foreach ($rel in ($tracked + $untracked)) {
            if ([string]::IsNullOrWhiteSpace($rel)) { continue }
            $norm = $rel.Replace('\', '/')
            if (Test-SnapshotExcluded $norm) { continue }
            if (-not $seen.Add($norm)) { continue }
            $srcPath = Join-Path $repoRoot ($norm.Replace('/', '\'))
            if (-not (Test-Path -LiteralPath $srcPath -PathType Leaf)) { continue }
            $item = Get-Item -LiteralPath $srcPath -Force
            if ($item.Attributes -band ([IO.FileAttributes]::ReparsePoint -bor [IO.FileAttributes]::Device)) {
                throw "Unexpected non-regular file: $norm"
            }
            for ($parent = $item.Directory; $parent -and $parent.FullName -ne $repoRoot; $parent = $parent.Parent) {
                if ($parent.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "Linked input directory: $norm" }
            }
            $dstPath = Join-Path $srcDir ($norm.Replace('/', '\'))
            $dstParent = [IO.Path]::GetDirectoryName($dstPath)
            if (-not (Test-Path -LiteralPath $dstParent)) {
                [IO.Directory]::CreateDirectory($dstParent) | Out-Null
            }
            [IO.File]::Copy($srcPath, $dstPath, $false)
        }
        & go run ./scripts/buildproof -pack-snapshot $srcDir -archive $sourceZip -revision $rev
        Assert-LastExitCode 'buildproof -pack-snapshot'
    } else {
        & git archive --format=zip --output="$sourceZip" $rev
        Assert-LastExitCode 'git archive'
        Expand-Archive -LiteralPath $sourceZip -DestinationPath $srcDir
    }

    Push-Location -LiteralPath $srcDir
    try {
        $config = Get-Content -LiteralPath 'mygo.json' -Raw -Encoding UTF8 | ConvertFrom-Json
        if ($config.updates -or $config.windows.certificate -or $config.windows.signCommand -or $config.resources) {
            throw 'Unsigned candidates require the public resource list and no signing or update settings.'
        }
        $inputs = Get-ChildItem -LiteralPath $srcDir -File -Recurse -Force | Sort-Object FullName | ForEach-Object {
            $path = (Get-RelativePathCompat $srcDir $_.FullName).Replace('\', '/')
            "$((Get-FileHash -LiteralPath $_.FullName).Hash)  $path"
        }
        $env:GOTOOLCHAIN = 'go' + (Get-Content -LiteralPath '.go-version' -Raw).Trim()
        $goVersion = (& go env GOVERSION).Trim()
        Assert-LastExitCode 'go env GOVERSION'
        if ($goVersion -cne $env:GOTOOLCHAIN) { throw "Incorrect Go toolchain: got $goVersion, expected $($env:GOTOOLCHAIN)" }

        $server = New-Item -ItemType Directory -Force 'resources/windows-amd64/Server'
        & go run ./scripts/buildproof -archive $sourceZip -revision $rev -server-license (Join-Path $server.FullName 'LICENSE')
        Assert-LastExitCode 'buildproof -server-license'

        $env:GOFIPS140 = 'certified'
        & go build -trimpath -ldflags='-s -w' -o (Join-Path $server.FullName 'cloudyd.exe') ./cmd/cloudyd
        Assert-LastExitCode 'go build cloudyd'
        & go build -trimpath -ldflags='-s -w' -o (Join-Path $server.FullName 'cloudyd-ctl.exe') ./cmd/cloudyd-ctl
        Assert-LastExitCode 'go build cloudyd-ctl'
        & go build -trimpath -ldflags='-s -w -H=windowsgui' -o (Join-Path $server.FullName 'Cloudy Server.exe') ./cmd/cloudy-server
        Assert-LastExitCode 'go build Cloudy Server'
        $env:GOFIPS140 = $null

        Copy-Item -LiteralPath 'docs/server/windows-server.txt' -Destination (Join-Path $server.FullName 'README.txt')
        $serverSumLines = Get-ChildItem -LiteralPath $server.FullName -File | Sort-Object Name | Get-FileHash -Algorithm SHA256 | ForEach-Object {
            "$($_.Hash)  $([IO.Path]::GetFileName($_.Path))"
        }
        Write-AsciiFile (Join-Path $server.FullName 'SHA256SUMS.txt') (($serverSumLines -join "`r`n") + "`r`n")

        $distDir = Join-Path $stage.FullName 'dist'
        & go tool mygo build -platform windows/amd64 -o $distDir -skip-build-command
        Assert-LastExitCode 'go tool mygo build'

        $appExe = Get-ChildItem -LiteralPath $distDir -Filter 'Cloudy Music.exe' -Recurse -File | Select-Object -First 1
        if (-not $appExe) { throw 'Cloudy Music.exe not found in mygo build output' }
        $app = $appExe.Directory
        foreach ($file in Get-ChildItem -LiteralPath $server.FullName -File) {
            $bundledFile = Join-Path $app.FullName (Join-Path 'Server' $file.Name)
            if (-not (Test-Path -LiteralPath $bundledFile -PathType Leaf)) {
                throw "Server file missing from mygo build output: $($file.Name)"
            }
            if ((Get-FileHash -LiteralPath $bundledFile -Algorithm SHA256).Hash -ne (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash) {
                throw "Server mismatch for $($file.Name)"
            }
        }

        foreach ($name in 'Player', 'Server', 'Installer', 'Portable') {
            $subDir = Join-Path $dest $name
            New-Item -ItemType Directory -Path $subDir | Out-Null
        }
        New-Item -ItemType Directory -Force -Path (Join-Path $dest 'Evidence') | Out-Null
        Write-Utf8NoBom (Join-Path $dest 'Evidence/source-inputs.sha256') (($inputs -join "`n") + "`n")

        if ($AllowWorkingTreeSnapshot) {
            $revLines = @(
                'source_mode: working-tree-snapshot',
                "base_commit: $rev",
                'changed_files:'
            )
            if ($changedLines.Count -gt 0) {
                $revLines += $changedLines
            } else {
                $revLines += '(none)'
            }
            Write-Utf8NoBom (Join-Path $dest 'Evidence/revision.txt') (($revLines -join "`r`n") + "`r`n")
        } else {
            Write-Utf8NoBom (Join-Path $dest 'Evidence/revision.txt') ($rev + "`r`n")
        }

        Push-Location -LiteralPath $server.FullName
        try {
            $serverBuildInfo = & go version -m cloudyd.exe cloudyd-ctl.exe 'Cloudy Server.exe'
            Assert-LastExitCode 'go version -m'
            Write-Utf8NoBom (Join-Path $dest 'Evidence/server-build.txt') (($serverBuildInfo -join "`r`n") + "`r`n")
        } finally { Pop-Location }

        $setupExe = Get-ChildItem -LiteralPath $app.FullName -Filter '*setup*.exe' -File | Select-Object -First 1
        if (-not $setupExe) { throw 'NSIS setup installer not found in mygo build output' }
        Copy-Item -LiteralPath $setupExe.FullName -Destination (Join-Path $dest 'Installer/Cloudy-Music-Setup.exe') -Force
        Get-ChildItem -LiteralPath $app.FullName | Where-Object { $_.Name -notlike '*setup*.exe' } | Copy-Item -Recurse -Force -Destination (Join-Path $dest 'Player')
        Copy-Item -Path (Join-Path $server.FullName '*') -Destination (Join-Path $dest 'Server') -Force
        Copy-Item -LiteralPath (Join-Path $server.FullName 'Cloudy Server.exe') -Destination (Join-Path $dest 'Server/Cloudy-Server.exe') -Force
        Add-Type -AssemblyName System.IO.Compression
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        function New-StandardZip([string]$SourceDir, [string]$ZipPath) {
            $zip = [IO.Compression.ZipFile]::Open($ZipPath, [IO.Compression.ZipArchiveMode]::Create)
            try {
                foreach ($f in Get-ChildItem -LiteralPath $SourceDir -File -Recurse | Sort-Object FullName) {
                    $entryName = (Get-RelativePathCompat $SourceDir $f.FullName).Replace('\', '/')
                    [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $f.FullName, $entryName, [IO.Compression.CompressionLevel]::Optimal)
                }
            } finally {
                $zip.Dispose()
            }
        }
        New-StandardZip $server.FullName (Join-Path $dest 'Server/Cloudy-Server-Windows.zip')
        New-StandardZip (Join-Path $dest 'Player') (Join-Path $dest 'Portable/Cloudy-Music-Portable.zip')

        $buildproofArgs = @('run', './scripts/buildproof', '-archive', $sourceZip, '-revision', $rev, '-candidate', $dest)
        if ($AllowWorkingTreeSnapshot) {
            $buildproofArgs += @('-allow-working-tree', '-changed-files', $changedFilesPath)
        }
        & go @buildproofArgs
        Assert-LastExitCode 'buildproof -candidate'

        # Follow the pinned MyGo compiler search order, including its download cache.
        $makensisCmd = Get-Command makensis.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        $compilerCandidates = New-Object 'System.Collections.Generic.List[string]'
        if ($makensisCmd -and $makensisCmd.Source) { [void]$compilerCandidates.Add($makensisCmd.Source) }
        if (${env:ProgramFiles(x86)}) { [void]$compilerCandidates.Add((Join-Path ${env:ProgramFiles(x86)} 'NSIS\makensis.exe')) }
        if ($env:ProgramFiles) { [void]$compilerCandidates.Add((Join-Path $env:ProgramFiles 'NSIS\makensis.exe')) }
        if ($env:LOCALAPPDATA) {
            $mygoCache = Join-Path $env:LOCALAPPDATA 'mygo'
            if (Test-Path -LiteralPath $mygoCache -PathType Container) {
                Get-ChildItem -LiteralPath $mygoCache -Directory -Filter 'nsis-*' -ErrorAction SilentlyContinue |
                    Sort-Object Name -Descending |
                    ForEach-Object {
                        [void]$compilerCandidates.Add((Join-Path $_.FullName 'Bin\makensis.exe'))
                        [void]$compilerCandidates.Add((Join-Path $_.FullName 'makensis.exe'))
                    }
            }
        }
        $compiler = $compilerCandidates | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) } | Select-Object -First 1
        if (-not $compiler) { throw 'NSIS compiler not found after build' }

        $signatures = @(foreach ($file in Get-ChildItem -Path (Join-Path $dest 'Player'), (Join-Path $dest 'Installer'), (Join-Path $dest 'Server') -Filter '*.exe' -File -Recurse) {
            $status = Get-AuthenticodeSignature -LiteralPath $file.FullName
            if ($status.Status -ne 'NotSigned') { throw "Unexpected signature status for $($file.Name)" }
            [ordered]@{
                Path   = Get-RelativePathCompat $dest $file.FullName
                Status = $status.Status.ToString()
            }
        })
        $nsisVersion = (& $compiler /VERSION)
        Assert-LastExitCode 'makensis /VERSION'
        $packagingJson = [ordered]@{
            Candidate      = 'unsigned'
            Version        = (Get-Content -LiteralPath 'mygo.json' -Encoding UTF8 -Raw | ConvertFrom-Json).version
            NSIS           = $nsisVersion
            CompilerSHA256 = (Get-FileHash -LiteralPath $compiler -Algorithm SHA256).Hash
            Authenticode   = $signatures
        } | ConvertTo-Json -Depth 4
        Write-Utf8NoBom (Join-Path $dest 'Evidence/packaging.json') ($packagingJson + "`r`n")

        # Consumers can start as soon as the manifest appears. Publish only
        # after all digests are written and the output stream has closed.
        $manifest = Join-Path $dest "SHA256SUMS-$([guid]::NewGuid()).tmp"
        $manifestLines = Get-ChildItem -Path (Join-Path $dest 'Player'), (Join-Path $dest 'Server'), (Join-Path $dest 'Installer'), (Join-Path $dest 'Portable') -File -Recurse | Get-FileHash -Algorithm SHA256 | ForEach-Object {
            "$($_.Hash)  $(Get-RelativePathCompat $dest $_.Path)"
        }
        Write-Utf8NoBom $manifest (($manifestLines -join "`r`n") + "`r`n")
        $targetManifest = Join-Path $dest 'SHA256SUMS.txt'
        [IO.File]::Move($manifest, $targetManifest)

        # Automatically verify the staged candidate, ZIPs, and NSIS installer internal payload.
        $verifyArgs = @('run', './scripts/buildproof', '-verify-candidate', $dest)
        if (-not [string]::IsNullOrWhiteSpace($SevenZip)) {
            $verifyArgs += @('-sevenzip', $SevenZip)
        }
        & go @verifyArgs
        Assert-LastExitCode 'buildproof -verify-candidate'
    } finally {
        Pop-Location
    }
} finally {
    if ($stage -and (Test-Path -LiteralPath $stage.FullName)) {
        if ((Resolve-Path -LiteralPath $stage.FullName).ProviderPath -ne $stagePath -or
            [IO.Path]::GetDirectoryName($stagePath) -ne $scratch -or
            ((Get-Item -LiteralPath $stagePath -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw 'Unexpected candidate staging directory'
        }
        Remove-Item -LiteralPath $stage.FullName -Recurse -Force -ErrorAction SilentlyContinue
    }
}
