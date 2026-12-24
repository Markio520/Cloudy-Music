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
  - Caddyfile.example          HTTPS reverse proxy template for Caddy
  - nginx.conf.example         HTTPS reverse proxy template for Nginx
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
       sudo chown root:cloudy /etc/cloudy-server/cloudy-server.env
       sudo chmod 0640 /etc/cloudy-server/cloudy-server.env
  4. Install and start unit:
       sudo cp cloudy-server.service /etc/systemd/system/cloudy-server.service
       sudo systemctl daemon-reload
       sudo systemctl enable --now cloudy-server
  5. Configure an HTTPS reverse proxy with Caddyfile.example or nginx.conf.example. Besides the
     POST /v1/* interfaces it must forward GET / (exactly the root path), which explains
     invitation links opened in a browser. Set CLOUDYD_BASE to the public https:// address.
     Before publishing the web admin port (19764), read docs/server/web-admin.md.
  6. Pair the first device. Stop the service, then create a link that works once for 5 minutes:
       sudo systemctl stop cloudy-server
       sudo -u cloudy cloudyd -dir /var/lib/cloudy-server -base https://YOUR-DOMAIN -invite
     Keep it running, and in a second terminal read the link and paste it into Cloudy Music:
       sudo -u cloudy cat /var/lib/cloudy-server/invite.txt
     After pairing press Ctrl+C and run: sudo systemctl start cloudy-server
"@

Push-Location $repoRoot
try {
    foreach ($arch in $Arches) {
        $env:CGO_ENABLED = '0'
        $env:GOOS = 'linux'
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
        foreach ($proxy in @('Caddyfile.example', 'nginx.conf.example')) {
            Copy-UnixTextFile (Join-Path $PSScriptRoot "..\reverse-proxy\$proxy") (Join-Path $pkgDir $proxy)
        }
        Copy-UnixTextFile (Join-Path $repoRoot 'LICENSE') (Join-Path $pkgDir 'LICENSE')
        Write-UnixTextFile -Path (Join-Path $pkgDir 'README-LINUX.txt') -Text $readmeContent

        $sumLines = New-Object System.Collections.Generic.List[string]
        foreach ($f in (Get-ChildItem -LiteralPath $pkgDir -File | Sort-Object Name)) {
            $hash = (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
            $sumLines.Add("$hash  $($f.Name)")
        }
        Write-UnixTextFile -Path (Join-Path $pkgDir 'SHA256SUMS.txt') -Text (($sumLines -join "`n") + "`n")

        # Restore host Go target env before running the pure-Go POSIX tarpack tool.
        $env:CGO_ENABLED = $prevCgo
        $env:GOOS = $prevOs
        $env:GOARCH = $prevArch

        $archivePath = Join-Path $destDir "$pkgName.tar.gz"
        if (Test-Path -LiteralPath $archivePath) { Remove-Item -LiteralPath $archivePath -Force }
        & go run ./scripts/server/linux/tarpack -src $pkgDir -out $archivePath -root $pkgName
        if ($LASTEXITCODE -ne 0) { throw "tarpack packaging failed for linux/$arch" }

        & go run ./scripts/server/linux/tarpack -verify $archivePath
        if ($LASTEXITCODE -ne 0) { throw "tarpack verification failed for linux/$arch" }

        Write-Host "Created and verified $archivePath"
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
