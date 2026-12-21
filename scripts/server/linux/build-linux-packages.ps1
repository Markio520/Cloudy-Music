# Cross-compile and package Cloudy Server for Linux (amd64 & arm64).
# Compatible with Windows PowerShell 5.1 and PowerShell 7+.
param(
    [string]$Output = 'build/linux-server',
    [string[]]$Arches = @('amd64', 'arm64')
)
$ErrorActionPreference = 'Stop'

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$destDir = if ([System.IO.Path]::IsPathRooted($Output)) { $Output } else { Join-Path $repoRoot $Output }
$stageRoot = Join-Path $repoRoot ("build\temp\linux-pkg-" + [guid]::NewGuid().ToString('N'))

function Write-UnixTextFile([string]$Path, [string]$Text) {
    $lf = $Text -replace "`r`n", "`n"
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($Path, $lf, $utf8NoBom)
}

function Copy-UnixTextFile([string]$Src, [string]$Dst) {
    $raw = [System.IO.File]::ReadAllText($Src, [System.Text.Encoding]::UTF8)
    Write-UnixTextFile -Path $Dst -Text $raw
}

New-Item -ItemType Directory -Force -Path $destDir | Out-Null
New-Item -ItemType Directory -Force -Path $stageRoot | Out-Null

$prevCgo = $env:CGO_ENABLED
$prevOs = $env:GOOS
$prevArch = $env:GOARCH

$readmeContent = @"
Cloudy Server (Linux)
=====================

Included files:
  - cloudyd                    Private cloud sync daemon
  - cloudyd-ctl                Loopback control CLI (status/backup/devices/revoke/stop)
  - cloudy-server.service      Hardened systemd service unit
  - cloudy-server.env.example  Environment configuration template (loopback defaults)
  - manage-server.sh           Preflight, status, backup, verify, restore-preview & upgrade-check helper
  - LICENSE                    GNU AGPL v3 license
  - SHA256SUMS.txt             SHA-256 manifest of all package files

Quick start (systemd):
  1. Verify integrity:
       sha256sum -c SHA256SUMS.txt
  2. Install binaries:
       sudo install -m 0755 cloudyd cloudyd-ctl /usr/local/bin/
       sudo install -m 0755 manage-server.sh /usr/local/bin/cloudy-server-manage
  3. Create service user and config:
       sudo useradd --system --no-create-home --shell /usr/sbin/nologin cloudy
       sudo mkdir -p /etc/cloudy-server /var/lib/cloudy-server
       sudo cp cloudy-server.env.example /etc/cloudy-server/cloudy-server.env
       sudo chown cloudy:cloudy /var/lib/cloudy-server
       sudo chmod 0700 /var/lib/cloudy-server
       sudo chmod 0600 /etc/cloudy-server/cloudy-server.env
  4. Install and start unit:
       sudo cp cloudy-server.service /etc/systemd/system/cloudy-server.service
       sudo systemctl daemon-reload
       sudo systemctl enable --now cloudy-server
  5. Configure HTTPS reverse proxy (Caddy or Nginx) to forward POST /v1/* to 127.0.0.1:19763.
     NEVER expose the web admin port (19764) publicly.
"@

Push-Location $repoRoot
try {
    $tarExe = Get-Command tar.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'linux'

    foreach ($arch in $Arches) {
        $env:GOARCH = $arch
        $pkgName = "cloudy-server-linux-$arch"
        $pkgDir = Join-Path $stageRoot $pkgName
        New-Item -ItemType Directory -Force -Path $pkgDir | Out-Null

        Write-Host "Building linux/$arch..."
        & go build -trimpath -ldflags='-s -w' -o (Join-Path $pkgDir 'cloudyd') ./cmd/cloudyd
        if ($LASTEXITCODE -ne 0) { throw "go build cloudyd failed for linux/$arch" }

        & go build -trimpath -ldflags='-s -w' -o (Join-Path $pkgDir 'cloudyd-ctl') ./cmd/cloudyd-ctl
        if ($LASTEXITCODE -ne 0) { throw "go build cloudyd-ctl failed for linux/$arch" }

        Copy-UnixTextFile (Join-Path $PSScriptRoot 'cloudy-server.service') (Join-Path $pkgDir 'cloudy-server.service')
        Copy-UnixTextFile (Join-Path $PSScriptRoot 'cloudy-server.env.example') (Join-Path $pkgDir 'cloudy-server.env.example')
        Copy-UnixTextFile (Join-Path $PSScriptRoot 'manage-server.sh') (Join-Path $pkgDir 'manage-server.sh')
        Copy-UnixTextFile (Join-Path $repoRoot 'LICENSE') (Join-Path $pkgDir 'LICENSE')
        Write-UnixTextFile -Path (Join-Path $pkgDir 'README-LINUX.txt') -Text $readmeContent

        $sumLines = New-Object System.Collections.Generic.List[string]
        foreach ($f in (Get-ChildItem -LiteralPath $pkgDir -File | Sort-Object Name)) {
            $hash = (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
            $sumLines.Add("$hash  $($f.Name)")
        }
        Write-UnixTextFile -Path (Join-Path $pkgDir 'SHA256SUMS.txt') -Text (($sumLines -join "`n") + "`n")

        if ($tarExe) {
            $archivePath = Join-Path $destDir "$pkgName.tar.gz"
            if (Test-Path -LiteralPath $archivePath) { Remove-Item -LiteralPath $archivePath -Force }
            & $tarExe.Source -czf $archivePath -C $stageRoot $pkgName
            if ($LASTEXITCODE -ne 0) { throw "tar packaging failed for linux/$arch" }
            Write-Host "Created $archivePath"
        } else {
            $archivePath = Join-Path $destDir "$pkgName.zip"
            if (Test-Path -LiteralPath $archivePath) { Remove-Item -LiteralPath $archivePath -Force }
            Compress-Archive -Path $pkgDir -DestinationPath $archivePath -Force
            Write-Host "Created $archivePath"
        }
    }
} finally {
    Pop-Location
    $env:CGO_ENABLED = $prevCgo
    $env:GOOS = $prevOs
    $env:GOARCH = $prevArch
    if (Test-Path -LiteralPath $stageRoot) {
        Remove-Item -LiteralPath $stageRoot -Recurse -Force -ErrorAction SilentlyContinue
    }
}
