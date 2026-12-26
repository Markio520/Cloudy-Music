#requires -Version 5.1
# Automatically update build/evidence/latest-ui/ only when UI source hashes change,
# cleaning stale screenshots for changed groups while never touching historical archives.
param(
    [string]$CloudydExe = '',
    [string]$OutDir = 'build/evidence/latest-ui',
    [switch]$Force,
    [switch]$CheckOnly
)
$ErrorActionPreference = 'Stop'

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
if (-not [string]::IsNullOrWhiteSpace($CloudydExe)) {
    if ([IO.Path]::IsPathRooted($CloudydExe)) {
        $CloudydExe = [IO.Path]::GetFullPath($CloudydExe)
    } else {
        $fromCwd = [IO.Path]::GetFullPath((Join-Path $PWD.Path $CloudydExe))
        $fromRepo = [IO.Path]::GetFullPath((Join-Path $repoRoot $CloudydExe))
        if (Test-Path -LiteralPath $fromCwd -PathType Leaf) {
            $CloudydExe = $fromCwd
        } elseif (Test-Path -LiteralPath $fromRepo -PathType Leaf) {
            $CloudydExe = $fromRepo
        } else {
            $CloudydExe = $fromCwd
        }
    }
}
$destDir = if ([IO.Path]::IsPathRooted($OutDir)) { $OutDir } else { Join-Path $repoRoot $OutDir }
$manifestPath = Join-Path $destDir 'manifest.json'
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)

function Get-GroupDigest([string[]]$Paths) {
    $sha = [Security.Cryptography.SHA256]::Create()
    try {
        $sb = New-Object System.Text.StringBuilder
        foreach ($p in ($Paths | Sort-Object)) {
            $full = Join-Path $repoRoot $p
            if (Test-Path -LiteralPath $full -PathType Leaf) {
                $h = (Get-FileHash -LiteralPath $full -Algorithm SHA256).Hash.ToLowerInvariant()
                [void]$sb.Append($p.Replace('\', '/')).Append(':').Append($h).Append("`n")
            }
        }
        $bytes = $utf8NoBom.GetBytes($sb.ToString())
        return ([BitConverter]::ToString($sha.ComputeHash($bytes))).Replace('-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
    }
}

$webFiles = @(
    'internal/privatecloud/adminweb.html',
    'internal/privatecloud/adminweb.go',
    'internal/privatecloud/adminlayout.go',
    'internal/privatecloud/adminpages.go',
    'internal/privatecloud/admin.go',
    'internal/privatecloud/admin_users.go',
    'internal/privatecloud/admin_backups.go',
    'internal/privatecloud/family_auth.go',
    'internal/privatecloud/account.go',
    'internal/privatecloud/account_server.go',
    'internal/privatecloud/auth_pages.go',
    'internal/privatecloud/auth_admin.go'
)
$managerFiles = @(Get-ChildItem -LiteralPath (Join-Path $repoRoot 'internal\serverui') -Filter '*.go' -File |
    Where-Object { $_.Name -notlike '*_test.go' } |
    ForEach-Object { 'internal/serverui/' + $_.Name })

$currentWebHash = Get-GroupDigest $webFiles
$currentMgrHash = Get-GroupDigest $managerFiles

$prev = @{}
if (Test-Path -LiteralPath $manifestPath -PathType Leaf) {
    try {
        $raw = [IO.File]::ReadAllText($manifestPath, $utf8NoBom) | ConvertFrom-Json
        if ($raw.web_admin) { $prev['web_admin'] = [string]$raw.web_admin.source_sha256 }
        if ($raw.manager) { $prev['manager'] = [string]$raw.manager.source_sha256 }
    } catch {
        $prev = @{}
    }
}

$needWeb = $Force -or ($prev['web_admin'] -ne $currentWebHash) -or (-not (Test-Path (Join-Path $destDir 'web-admin\dashboard-light-1366x768.png')))
$needMgr = $Force -or ($prev['manager'] -ne $currentMgrHash) -or (-not (Test-Path (Join-Path $destDir 'manager-shots\server-0-0.png')))

Write-Output ("web_admin: " + $(if ($needWeb) { "UPDATE_REQUIRED ($currentWebHash)" } else { "UP_TO_DATE ($currentWebHash)" }))
Write-Output ("manager:   " + $(if ($needMgr) { "UPDATE_REQUIRED ($currentMgrHash)" } else { "UP_TO_DATE ($currentMgrHash)" }))

if ($CheckOnly) {
    exit 0
}
if (-not $needWeb -and -not $needMgr) {
    Write-Output 'All UI snapshots are up to date; skipped recapture.'
    exit 0
}

New-Item -ItemType Directory -Force -Path $destDir | Out-Null

# Resolve or build a temporary cloudyd.exe if not supplied
$tempBinDir = $null
if ([string]::IsNullOrWhiteSpace($CloudydExe) -or -not (Test-Path -LiteralPath $CloudydExe -PathType Leaf)) {
    $tempBinDir = Join-Path $repoRoot ('build\temp\ui-shots-bin-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $tempBinDir | Out-Null
    $CloudydExe = Join-Path $tempBinDir 'cloudyd.exe'
    Push-Location $repoRoot
    try {
        & go build -o $CloudydExe ./cmd/cloudyd
        if ($LASTEXITCODE -ne 0) { throw 'go build ./cmd/cloudyd failed' }
    } finally {
        Pop-Location
    }
}

try {
    if ($needMgr) {
        foreach ($sub in @('manager-shots', 'setup-shots', 'admin-lifecycle-shots')) {
            $dir = Join-Path $destDir $sub
            if (Test-Path -LiteralPath $dir) { Remove-Item -LiteralPath $dir -Recurse -Force }
            New-Item -ItemType Directory -Force -Path $dir | Out-Null
        }
        $oldDaemon = $env:CLOUDY_SERVER_TEST_DAEMON
        $oldS = $env:CLOUDY_SERVER_SHOTS
        $oldU = $env:CLOUDY_SETUP_SHOTS
        $oldA = $env:CLOUDY_ADMIN_SHOTS
        try {
            $env:CLOUDY_SERVER_TEST_DAEMON = $CloudydExe
            $env:CLOUDY_SERVER_SHOTS = Join-Path $destDir 'manager-shots'
            $env:CLOUDY_SETUP_SHOTS = Join-Path $destDir 'setup-shots'
            $env:CLOUDY_ADMIN_SHOTS = Join-Path $destDir 'admin-lifecycle-shots'
            Push-Location $repoRoot
            try {
                & go test -count=1 ./internal/serverui
                if ($LASTEXITCODE -ne 0) { throw 'go test ./internal/serverui failed' }
            } finally {
                Pop-Location
            }
        } finally {
            $env:CLOUDY_SERVER_TEST_DAEMON = $oldDaemon
            $env:CLOUDY_SERVER_SHOTS = $oldS
            $env:CLOUDY_SETUP_SHOTS = $oldU
            $env:CLOUDY_ADMIN_SHOTS = $oldA
        }
        Write-Output 'Updated manager/setup/admin-lifecycle screenshots (stale images cleaned).'
    }

    if ($needWeb) {
        $webDir = Join-Path $destDir 'web-admin'
        if (Test-Path -LiteralPath $webDir) { Remove-Item -LiteralPath $webDir -Recurse -Force }
        New-Item -ItemType Directory -Force -Path $webDir | Out-Null

        $browser = @(
            "$env:ProgramFiles\Google\Chrome\Application\chrome.exe",
            "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe",
            "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe"
        ) | Where-Object { Test-Path $_ } | Select-Object -First 1
        if (-not $browser) { throw 'Edge/Chrome headless browser not found' }

        $webTempRoot = Join-Path $repoRoot ('build\temp\ui-shots-web-' + [guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Force -Path $webTempRoot | Out-Null
        $pyFile = Join-Path $webTempRoot 'sync-web-shots.py'
        $pyCode = @'
import base64, json, os, pathlib, shutil, socket, struct, subprocess, sys, time, urllib.request

cloudyd, browser, out_dir_s, temp_root_s = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
out_dir = pathlib.Path(out_dir_s)
temp_root = pathlib.Path(temp_root_s)
work = temp_root / '_tmp_web_work'
profile = temp_root / '_tmp_edge_profile'
for d in (work, profile):
    if d.exists():
        shutil.rmtree(d)
    d.mkdir(parents=True)

def free_port():
    with socket.socket() as s:
        s.bind(('127.0.0.1', 0))
        return s.getsockname()[1]

sync_port, admin_port, cdp_port = free_port(), free_port(), free_port()
pw = 'CloudySnapshot#2026!'
pw_file = work / 'admin.pass'
pw_file.write_text(pw + '\n', encoding='utf-8')

class SimpleWS:
    def __init__(self, ws_url):
        hostport, path = ws_url[5:].split('/', 1)
        host, port = hostport.split(':')
        self.sock = socket.create_connection((host, int(port)), timeout=30)
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall((
            f"GET /{path} HTTP/1.1\r\nHost: {hostport}\r\nUpgrade: websocket\r\n"
            f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n"
        ).encode())
        resp = b""
        while b"\r\n\r\n" not in resp:
            resp += self.sock.recv(4096)
        self.buf = resp.split(b"\r\n\r\n", 1)[1]
        self.msg_id = 0

    def _recv_exact(self, n):
        while len(self.buf) < n:
            c = self.sock.recv(65536)
            if not c:
                raise EOFError("ws closed")
            self.buf += c
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def call(self, method, params=None):
        self.msg_id += 1
        cid = self.msg_id
        data = json.dumps({"id": cid, "method": method, "params": params or {}}).encode('utf-8')
        mask = os.urandom(4)
        hdr = bytearray([0x81])
        n = len(data)
        if n < 126:
            hdr.append(0x80 | n)
        elif n < 65536:
            hdr.append(0x80 | 126); hdr.extend(struct.pack("!H", n))
        else:
            hdr.append(0x80 | 127); hdr.extend(struct.pack("!Q", n))
        hdr.extend(mask)
        self.sock.sendall(bytes(hdr) + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))
        while True:
            chunks = []
            while True:
                b1, b2 = self._recv_exact(2)
                fin, op, m = b1 & 0x80, b1 & 0x0F, b2 & 0x80
                ln = b2 & 0x7F
                if ln == 126: ln = struct.unpack("!H", self._recv_exact(2))[0]
                elif ln == 127: ln = struct.unpack("!Q", self._recv_exact(8))[0]
                mk = self._recv_exact(4) if m else None
                pl = self._recv_exact(ln)
                if mk: pl = bytes(b ^ mk[i % 4] for i, b in enumerate(pl))
                if op == 8: raise EOFError("ws close")
                if op == 9: continue
                chunks.append(pl)
                if fin: break
            msg = json.loads(b"".join(chunks).decode('utf-8', errors='replace'))
            if msg.get("id") == cid:
                if "error" in msg: raise RuntimeError(str(msg["error"]))
                return msg.get("result", {})

    def close(self):
        try: self.sock.close()
        except Exception: pass

p_srv = subprocess.Popen([
    cloudyd, '-dir', str(work), '-listen', f'127.0.0.1:{sync_port}',
    '-base', f'http://127.0.0.1:{sync_port}', '-admin-listen', f'127.0.0.1:{admin_port}',
    '-admin-password-file', str(pw_file), '-log-stdout',
], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
p_br = subprocess.Popen([
    browser, '--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check',
    '--force-device-scale-factor=1', f'--remote-debugging-port={cdp_port}',
    f'--user-data-dir={profile}', 'about:blank',
], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

ws = None
try:
    health_ok = False
    last_health_err = None
    for _ in range(60):
        if p_srv.poll() is not None:
            print(f'ERROR: cloudyd exited prematurely with code {p_srv.returncode}', file=sys.stderr)
            sys.exit(1)
        try:
            with urllib.request.urlopen(f'http://127.0.0.1:{sync_port}/healthz', timeout=1) as r:
                if r.status == 200:
                    health_ok = True
                    break
        except Exception as e:
            last_health_err = e
        time.sleep(0.1)
    if not health_ok:
        print(f'ERROR: cloudyd /healthz did not become ready on 127.0.0.1:{sync_port} ({last_health_err})', file=sys.stderr)
        sys.exit(1)

    ws_url = None
    last_cdp_err = None
    for _ in range(60):
        if p_br.poll() is not None:
            print(f'ERROR: headless browser exited prematurely with code {p_br.returncode}', file=sys.stderr)
            sys.exit(1)
        try:
            with urllib.request.urlopen(f'http://127.0.0.1:{cdp_port}/json/list', timeout=1) as r:
                for t in json.loads(r.read().decode()):
                    if t.get('type') == 'page' and t.get('webSocketDebuggerUrl'):
                        ws_url = t['webSocketDebuggerUrl']
                        break
            if ws_url:
                break
        except Exception as e:
            last_cdp_err = e
        time.sleep(0.1)
    if not ws_url:
        print(f'ERROR: failed to obtain CDP page webSocketDebuggerUrl on 127.0.0.1:{cdp_port} ({last_cdp_err})', file=sys.stderr)
        sys.exit(1)
    ws = SimpleWS(ws_url)
    ws.call('Page.enable'); ws.call('Runtime.enable')
    def nav(u):
        ws.call('Page.navigate', {'url': u}); time.sleep(0.5)
        for _ in range(30):
            if ws.call('Runtime.evaluate', {'expression': 'document.readyState', 'returnByValue': True}).get('result', {}).get('value') == 'complete': break
            time.sleep(0.1)
        time.sleep(0.2)
    def js(e):
        result = ws.call('Runtime.evaluate', {'expression': e, 'returnByValue': True})
        if 'exceptionDetails' in result:
            raise RuntimeError("Browser action failed on the admin page")
        return result.get('result', {}).get('value')
    def snap(name, w, h, theme='light', full=False):
        ws.call('Emulation.setEmulatedMedia', {'features': [{'name': 'prefers-color-scheme', 'value': theme}]})
        ws.call('Emulation.setDeviceMetricsOverride', {'width': w, 'height': h, 'deviceScaleFactor': 1, 'mobile': (w <= 500)})
        time.sleep(0.25)
        m = json.loads(js('JSON.stringify({sw:document.documentElement.scrollWidth,iw:window.innerWidth,sh:document.documentElement.scrollHeight})'))
        assert m['sw'] <= m['iw'], f'overflow on {name}: {m}'
        params = {'format': 'png'}
        if full:
            full_h = max(h, m['sh'])
            ws.call('Emulation.setDeviceMetricsOverride', {'width': w, 'height': full_h, 'deviceScaleFactor': 1, 'mobile': (w <= 500)})
            time.sleep(0.2)
            params.update({'captureBeyondViewport': True, 'clip': {'x': 0, 'y': 0, 'width': w, 'height': full_h, 'scale': 1}})
        (out_dir / name).write_bytes(base64.b64decode(ws.call('Page.captureScreenshot', params)['data']))
    base = f'http://127.0.0.1:{admin_port}'
    nav(f'{base}/admin')
    assert js('!!document.querySelector("input[name=password]")'), 'Login form missing'
    snap('login-light-1366x768.png', 1366, 768, 'light')
    snap('login-dark-1366x768.png', 1366, 768, 'dark')
    snap('login-light-360x800.png', 360, 800, 'light')
    snap('login-dark-360x800.png', 360, 800, 'dark')
    js(f'document.querySelector("input[name=password]").value={json.dumps(pw)};document.querySelector("form").submit();')
    time.sleep(0.8)
    nav(f'{base}/admin/members')
    assert js(r'!!document.querySelector("form[action=\"/admin/users\"]")'), 'Login did not reach member management'
    js("(() => { const f = [...document.querySelectorAll('form')].find(x => (x.getAttribute('action')||'').endsWith('/admin/users')); f.querySelector('input[name=name]').value='family-demo'; f.submit(); })()")
    time.sleep(0.8)
    nav(f'{base}/admin/backups')
    js("(() => { const f = [...document.querySelectorAll('form')].find(x => (x.getAttribute('action')||'').endsWith('/admin/backup')); f.submit(); })()")
    time.sleep(0.9)
    nav(f'{base}/admin')
    for fn, w, h, th in [
        ('dashboard-light-1920x1080.png', 1920, 1080, 'light'),
        ('dashboard-light-1366x768.png', 1366, 768, 'light'),
        ('dashboard-dark-1366x768.png', 1366, 768, 'dark'),
        ('dashboard-light-768x1024.png', 768, 1024, 'light'),
        ('dashboard-light-430x932.png', 430, 932, 'light'),
        ('dashboard-light-390x844.png', 390, 844, 'light'),
        ('dashboard-light-360x800.png', 360, 800, 'light'),
        ('dashboard-dark-360x800.png', 360, 800, 'dark'),
    ]:
        snap(fn, w, h, th, True)
    nav(f'{base}/admin/security')
    snap('security-light-1366x768.png', 1366, 768, 'light', True)
    snap('security-dark-360x800.png', 360, 800, 'dark', True)
    nav(f'{base}/admin/members')
    assert js('document.body.innerText.includes("family-demo")'), 'Member was not created'
    js("(() => { const f = [...document.querySelectorAll('form')].find(x => (x.getAttribute('action')||'').endsWith('/admin/invite')); if (f) f.submit(); })()")
    time.sleep(0.8)
    assert js('!!document.querySelector(".dlg .link")'), 'Device invitation missing'
    snap('invite-qr-light-1366x768.png', 1366, 768, 'light', False)
    snap('invite-qr-dark-360x800.png', 360, 800, 'dark', True)
finally:
    if ws: ws.close()
    for p in (p_br, p_srv):
        try: p.terminate(); p.wait(timeout=5)
        except Exception:
            try: p.kill()
            except Exception: pass
    shutil.rmtree(work, ignore_errors=True)
    shutil.rmtree(profile, ignore_errors=True)
'@
        [IO.File]::WriteAllText($pyFile, ($pyCode -replace "`r`n", "`n"), $utf8NoBom)
        try {
            & python $pyFile $CloudydExe $browser $webDir $webTempRoot
            if ($LASTEXITCODE -ne 0) { throw 'Web admin CDP screenshot capture failed' }
        } finally {
            if (Test-Path -LiteralPath $webTempRoot) {
                Remove-Item -LiteralPath $webTempRoot -Recurse -Force -ErrorAction SilentlyContinue
            }
        }
        Write-Output 'Updated web-admin screenshots (16 images, stale images cleaned).'
    }

    $manifest = [ordered]@{
        updated_at = (Get-Date).ToString('o')
        web_admin  = [ordered]@{
            source_sha256 = $currentWebHash
            count         = (Get-ChildItem (Join-Path $destDir 'web-admin') -Filter '*.png' -ErrorAction SilentlyContinue).Count
        }
        manager    = [ordered]@{
            source_sha256 = $currentMgrHash
            count         = (Get-ChildItem (Join-Path $destDir 'manager-shots'), (Join-Path $destDir 'setup-shots'), (Join-Path $destDir 'admin-lifecycle-shots') -Filter '*.png' -ErrorAction SilentlyContinue).Count
        }
    } | ConvertTo-Json -Depth 4
    [IO.File]::WriteAllText($manifestPath, (($manifest -replace "`r`n", "`n") + "`n"), $utf8NoBom)
} finally {
    if ($tempBinDir -and (Test-Path -LiteralPath $tempBinDir)) {
        Remove-Item -LiteralPath $tempBinDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
