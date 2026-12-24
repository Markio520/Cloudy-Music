# Cloudy Music 私人云服务器管理脚本 (Windows PowerShell 5.1 / 7+)
# 支持 -DryRun 预检与模拟执行，不会未经明确操作修改真实系统服务或防火墙。
param(
    [ValidateSet('preflight','start','stop','restart','status','backup','verify','restore-preview','install-autostart','uninstall-autostart')]
    [string]$Action = 'preflight',
    [string]$ServerExe = (Join-Path $PSScriptRoot 'cloudyd.exe'),
    [string]$CtlExe = '',
    [string]$DataDir = (Join-Path $env:LOCALAPPDATA 'Cloudy Music Server'),
    [string]$Listen = '127.0.0.1:19763',
    [string]$PublicBase = '',
    [string]$BackupFile = '',
    [int]$BackupKeep = 7,
    [string]$BackupInterval = '12h',
    [int]$MemLimitMB = 10,
    # 网页管理后台（可选）。监听非回环地址时 cloudyd 要求同时提供证书和私钥。
    [string]$AdminListen = '',
    [string]$AdminCert = '',
    [string]$AdminKey = '',
    [string]$AdminPasswordFile = '',
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$taskName = 'CloudyMusicPrivateServer'
$pidMetaFile = Join-Path $DataDir 'cloudyd.pid.json'
$legacyPidFile = Join-Path $DataDir 'cloudyd.pid'

function Resolve-FullPathSafe([string]$Path) {
    try {
        return [System.IO.Path]::GetFullPath($Path)
    } catch {
        return $Path
    }
}

if ($CtlExe -eq '') {
    $resolvedServerPath = $null
    if (-not [string]::IsNullOrWhiteSpace($ServerExe) -and (Test-Path -LiteralPath $ServerExe)) {
        $resolvedObj = Resolve-Path -LiteralPath $ServerExe -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($resolvedObj) { $resolvedServerPath = $resolvedObj.Path }
    }
    $serverParent = ''
    try {
        if ($resolvedServerPath) {
            $serverParent = Split-Path -Parent $resolvedServerPath
        } elseif (-not [string]::IsNullOrWhiteSpace($ServerExe)) {
            $fullServerPath = Resolve-FullPathSafe $ServerExe
            if (-not [string]::IsNullOrWhiteSpace($fullServerPath)) {
                $serverParent = Split-Path -Parent $fullServerPath
            }
        }
    } catch {
        $serverParent = ''
    }
    if (-not [string]::IsNullOrWhiteSpace($serverParent)) {
        $CtlExe = Join-Path $serverParent 'cloudyd-ctl.exe'
    } else {
        $CtlExe = Join-Path $PSScriptRoot 'cloudyd-ctl.exe'
    }
}

function Invoke-LocalControl([string]$ResolvedDataDir, [string]$Endpoint, [string]$JsonBody = '', [int]$TimeoutSec = 15) {
    $ctrlPath = Join-Path $ResolvedDataDir 'control.json'
    if (!(Test-Path -LiteralPath $ctrlPath)) { return $null }
    $desc = Get-Content -LiteralPath $ctrlPath -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($desc.addr -notmatch '^127\.0\.0\.1:\d+$' -or -not $desc.token) {
        throw "本机管理通道配置无效: $ctrlPath"
    }
    $params = @{
        Method      = 'Post'
        Uri         = ("http://{0}{1}" -f $desc.addr, $Endpoint)
        Headers     = @{ 'X-Cloudy-Control-Token' = $desc.token }
        TimeoutSec  = $TimeoutSec
    }
    if ($JsonBody -ne '') {
        $params['ContentType'] = 'application/json'
        $params['Body'] = $JsonBody
    }
    return Invoke-RestMethod @params
}

function Test-LoopbackListen([string]$Addr) {
    return $Addr -match '^(127\.0\.0\.1|\[::1\]):(\d+)$'
}

function Format-QuotedArg([string]$Arg) {
    if ($Arg -eq '') { return '""' }
    if ($Arg -match '[\s"]') {
        return '"' + ($Arg -replace '(\\*)"', '$1$1\"' -replace '(\\+)$', '$1$1') + '"'
    }
    return $Arg
}

function Get-ProcessIdentity([int]$ProcId) {
    if ($ProcId -le 0) { return $null }
    try {
        $p = Get-Process -Id $ProcId -ErrorAction Stop
    } catch {
        return $null
    }
    $exePath = ''
    try {
        $exePath = $p.MainModule.FileName
    } catch {
        try {
            $cim = Get-CimInstance Win32_Process -Filter "ProcessId=$ProcId" -ErrorAction SilentlyContinue
            if ($cim -and $cim.ExecutablePath) { $exePath = $cim.ExecutablePath }
        } catch {}
    }
    $startMs = 0L
    try {
        $startMs = ([DateTimeOffset]$p.StartTime.ToUniversalTime()).ToUnixTimeMilliseconds()
    } catch {}
    return [PSCustomObject]@{
        Id              = $p.Id
        Process         = $p
        ExePath         = Resolve-FullPathSafe $exePath
        StartTimeUnixMs = $startMs
    }
}

function Read-PidMeta {
    if (Test-Path -LiteralPath $pidMetaFile) {
        try {
            return (Get-Content -LiteralPath $pidMetaFile -Raw -Encoding UTF8 | ConvertFrom-Json)
        } catch {
            return $null
        }
    }
    if (Test-Path -LiteralPath $legacyPidFile) {
        try {
            $raw = (Get-Content -LiteralPath $legacyPidFile -Raw -ErrorAction SilentlyContinue).Trim()
            if ($raw -match '^\d+$') {
                return [PSCustomObject]@{
                    pid             = [int]$raw
                    exe             = ''
                    startTimeUnixMs = 0L
                    dataDir         = (Resolve-FullPathSafe $DataDir)
                    listen          = $Listen
                }
            }
        } catch {}
    }
    return $null
}

function Get-VerifiedManagedProcess {
    $meta = Read-PidMeta
    if ($null -eq $meta -or [int]$meta.pid -le 0) { return $null }
    $live = Get-ProcessIdentity ([int]$meta.pid)
    if ($null -eq $live) { return $null }

    $expectedData = Resolve-FullPathSafe $DataDir
    if ($meta.dataDir -and ((Resolve-FullPathSafe $meta.dataDir) -ine $expectedData)) {
        return $null
    }
    if ($meta.exe) {
        $expectedExe = Resolve-FullPathSafe $meta.exe
        if (-not $live.ExePath -or ($live.ExePath -ine $expectedExe)) {
            return $null
        }
    } else {
        $expectedExe = Resolve-FullPathSafe $ServerExe
        if (-not $live.ExePath -or ($live.ExePath -ine $expectedExe)) {
            return $null
        }
    }
    if ($meta.startTimeUnixMs -and $live.StartTimeUnixMs) {
        if ([Math]::Abs([int64]$meta.startTimeUnixMs - [int64]$live.StartTimeUnixMs) -gt 2000) {
            return $null
        }
    }
    return $live
}

function Test-TcpReady([string]$Addr) {
    if ($Addr -notmatch '^(127\.0\.0\.1|\[::1\]):(\d+)$') { return $false }
    $hostAddr = $Matches[1].Trim('[', ']')
    $port = [int]$Matches[2]
    $ip = [System.Net.IPAddress]::Parse($hostAddr)
    $client = New-Object System.Net.Sockets.TcpClient($ip.AddressFamily)
    try {
        $iar = $client.BeginConnect($ip, $port, $null, $null)
        if ($iar.AsyncWaitHandle.WaitOne(250, $false) -and $client.Connected) {
            $client.EndConnect($iar)
            return $true
        }
        return $false
    } catch {
        return $false
    } finally {
        $client.Close()
    }
}

$adminArgs = @()
if ($AdminListen -ne '') {
    $adminArgs += @('-admin-listen', $AdminListen)
    if ($AdminCert -ne '') { $adminArgs += @('-admin-cert', (Resolve-FullPathSafe $AdminCert)) }
    if ($AdminKey -ne '') { $adminArgs += @('-admin-key', (Resolve-FullPathSafe $AdminKey)) }
    if ($AdminPasswordFile -ne '') { $adminArgs += @('-admin-password-file', (Resolve-FullPathSafe $AdminPasswordFile)) }
}

if ($DryRun) {
    Write-Host "[DryRun] Action=$Action ServerExe=$ServerExe CtlExe=$CtlExe DataDir=$DataDir Listen=$Listen PublicBase=$PublicBase MemLimitMB=$MemLimitMB AdminListen=$AdminListen"
    exit 0
}

if ($Action -eq 'preflight') {
    Write-Host "=== Cloudy Server Preflight ==="
    if (!(Test-Path -LiteralPath $ServerExe)) { throw "未找到 cloudyd.exe: $ServerExe" }
    if ($Listen -notmatch '^(127\.0\.0\.1|\[::1\]):(\d+)$') { throw "仅允许回环监听地址: $Listen" }
    $listenHost = $Matches[1].Trim('[', ']')
    $port = [int]$Matches[2]
    if ($port -lt 1 -or $port -gt 65535) { throw "无效的监听端口: $Listen" }
    $checkAddrs = if ($listenHost -eq '::1') { @('::1', '::') } else { @($listenHost, '0.0.0.0') }
    $occupied = @(Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
        Where-Object { $_.LocalAddress -in $checkAddrs })
    if ($occupied.Count -gt 0) {
        Write-Warning "端口 $Listen 已被 PID $($occupied[0].OwningProcess) ($($occupied[0].LocalAddress):$port) 占用"
    } else {
        Write-Host "端口 $Listen 可用"
    }
    $os = Get-CimInstance Win32_OperatingSystem
    $freeMB = [math]::Round($os.FreePhysicalMemory / 1024, 1)
    Write-Host "系统可用内存: $freeMB MB (Cloudy 服务端目标峰值 <= 100 MB)"
    & $ServerExe -version
    exit 0
}

switch ($Action) {
    'start' {
        if (!(Test-Path -LiteralPath $ServerExe)) { throw "未找到 cloudyd.exe: $ServerExe" }
        if (!(Test-LoopbackListen $Listen)) { throw "仅允许回环监听地址: $Listen" }
        $resolvedExe = Resolve-FullPathSafe $ServerExe
        $resolvedData = Resolve-FullPathSafe $DataDir
        New-Item -ItemType Directory -Force -Path $resolvedData | Out-Null

        $existing = Get-VerifiedManagedProcess
        if ($null -ne $existing) {
            Write-Host "cloudyd 已在运行 (PID=$($existing.Id))"
            exit 0
        }

        $argList = @(
            '-dir', $resolvedData,
            '-listen', $Listen,
            '-backup-keep', "$BackupKeep",
            '-backup-interval', $BackupInterval,
            '-mem-limit', "$MemLimitMB"
        )
        if ($PublicBase -ne '') {
            $argList += @('-base', $PublicBase)
        }
        $argList += $adminArgs
        $argString = ($argList | ForEach-Object { Format-QuotedArg $_ }) -join ' '

        $psi = New-Object System.Diagnostics.ProcessStartInfo
        $psi.FileName = $resolvedExe
        $psi.Arguments = $argString
        $psi.UseShellExecute = $false
        $psi.CreateNoWindow = $true
        $proc = [System.Diagnostics.Process]::Start($psi)
        if ($null -eq $proc) { throw "启动 cloudyd 失败" }

        $ready = $false
        $deadline = (Get-Date).AddSeconds(10)
        $ctrlPath = Join-Path $resolvedData 'control.json'
        while ((Get-Date) -lt $deadline) {
            if ($proc.HasExited) {
                throw "cloudyd 启动后提前退出 (ExitCode=$($proc.ExitCode))"
            }
            if ((Test-TcpReady $Listen) -and (Test-Path -LiteralPath $ctrlPath)) {
                $ready = $true
                break
            }
            Start-Sleep -Milliseconds 120
        }
        if (-not $ready) {
            try { $proc.Kill() } catch {}
            throw "等待 cloudyd 监听 $Listen 就绪超时"
        }

        $ident = Get-ProcessIdentity $proc.Id
        $meta = [ordered]@{
            pid             = $proc.Id
            exe             = $resolvedExe
            startTimeUnixMs = if ($ident) { $ident.StartTimeUnixMs } else { 0L }
            dataDir         = $resolvedData
            listen          = $Listen
        }
        $metaJson = ($meta | ConvertTo-Json -Compress) + "`n"
        [System.IO.File]::WriteAllText($pidMetaFile, $metaJson, [System.Text.UTF8Encoding]::new($false))
        if (Test-Path -LiteralPath $legacyPidFile) {
            Remove-Item -LiteralPath $legacyPidFile -Force -ErrorAction SilentlyContinue
        }
        Write-Host "cloudyd 已启动并就绪 (PID=$($proc.Id), Listen=$Listen)"
    }
    'stop' {
        $resolvedExe = Resolve-FullPathSafe $ServerExe
        $resolvedData = Resolve-FullPathSafe $DataDir
        $live = Get-VerifiedManagedProcess
        if ($null -eq $live) {
            if ((Test-Path -LiteralPath $pidMetaFile) -or (Test-Path -LiteralPath $legacyPidFile)) {
                Write-Warning "PID 记录与当前进程不匹配或进程已退出，已拒绝误杀其他进程并清理残留记录"
                Remove-Item -LiteralPath $pidMetaFile -Force -ErrorAction SilentlyContinue
                Remove-Item -LiteralPath $legacyPidFile -Force -ErrorAction SilentlyContinue
            }
            Write-Host "cloudyd 未运行"
            exit 0
        }

        # Prefer graceful shutdown via authenticated local control channel (never spawn a second cloudyd.exe while running).
        $stoppedViaControl = $false
        try {
            $r = Invoke-LocalControl -ResolvedDataDir $resolvedData -Endpoint '/control/shutdown' -TimeoutSec 5
            if ($null -ne $r) { $stoppedViaControl = $true }
        } catch {}
        if (-not $stoppedViaControl -and (Test-Path -LiteralPath $CtlExe)) {
            try {
                & $CtlExe -dir $resolvedData -stop | Out-Null
            } catch {}
        }
        $exited = $false
        try {
            $exited = $live.Process.WaitForExit(5000)
        } catch {
            $exited = $true
        }
        if (-not $exited) {
            $recheck = Get-VerifiedManagedProcess
            if ($null -ne $recheck -and $recheck.Id -eq $live.Id) {
                Stop-Process -Id $recheck.Id -Force -ErrorAction SilentlyContinue
                try { $recheck.Process.WaitForExit(3000) | Out-Null } catch {}
            }
        }
        Remove-Item -LiteralPath $pidMetaFile -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $legacyPidFile -Force -ErrorAction SilentlyContinue
        Write-Host "cloudyd 已停止"
    }
    'restart' {
        & $PSCommandPath -Action stop -ServerExe $ServerExe -CtlExe $CtlExe -DataDir $DataDir -Listen $Listen
        Start-Sleep -Milliseconds 300
        & $PSCommandPath -Action start -ServerExe $ServerExe -CtlExe $CtlExe -DataDir $DataDir -Listen $Listen -PublicBase $PublicBase -BackupKeep $BackupKeep -BackupInterval $BackupInterval -MemLimitMB $MemLimitMB -AdminListen $AdminListen -AdminCert $AdminCert -AdminKey $AdminKey -AdminPasswordFile $AdminPasswordFile
    }
    'status' {
        $resolvedData = Resolve-FullPathSafe $DataDir
        $live = Get-VerifiedManagedProcess
        if ($null -ne $live) {
            $p = $live.Process
            $p.Refresh()
            Write-Host ("运行中 PID={0} WorkingSet={1}B Private={2}B" -f $p.Id, $p.WorkingSet64, $p.PrivateMemorySize64)
            # Never spawn a second cloudyd.exe when the server is running; query local control channel directly.
            try {
                $st = Invoke-LocalControl -ResolvedDataDir $resolvedData -Endpoint '/control/status' -TimeoutSec 10
                if ($null -ne $st) {
                    Write-Host ("library={0} devices={1} backups={2}" -f $st.library, $st.devices, $st.backups)
                }
            } catch {
                if (Test-Path -LiteralPath $CtlExe) {
                    & $CtlExe -dir $resolvedData -status
                } else {
                    Write-Warning ("本机管理通道查询状态失败: {0}" -f $_.Exception.Message)
                }
            }
        } elseif ((Test-Path -LiteralPath $pidMetaFile) -or (Test-Path -LiteralPath $legacyPidFile)) {
            Write-Host "未运行（PID 记录已失效或进程身份不匹配）"
            if (Test-Path -LiteralPath (Join-Path $resolvedData 'server.sqlite')) {
                & $ServerExe -dir $resolvedData -status
            }
        } else {
            Write-Host "未运行"
            if (Test-Path -LiteralPath (Join-Path $resolvedData 'server.sqlite')) {
                & $ServerExe -dir $resolvedData -status
            }
        }
    }
    'backup' {
        $resolvedData = Resolve-FullPathSafe $DataDir
        $live = Get-VerifiedManagedProcess
        $ctrlPath = Join-Path $resolvedData 'control.json'
        $serverRunning = ($null -ne $live)
        if (-not $serverRunning -and (Test-Path -LiteralPath $ctrlPath)) {
            try {
                $desc = Get-Content -LiteralPath $ctrlPath -Raw -Encoding UTF8 | ConvertFrom-Json
                if ($desc.pid -and (Get-Process -Id ([int]$desc.pid) -ErrorAction SilentlyContinue)) {
                    $serverRunning = $true
                }
            } catch {}
        }
        if ($serverRunning) {
            # Online hot backup MUST NOT fall back to spawning a second cloudyd.exe while the server is alive.
            $body = (@{ keep = $BackupKeep } | ConvertTo-Json -Compress)
            try {
                $resp = Invoke-LocalControl -ResolvedDataDir $resolvedData -Endpoint '/control/backup' -JsonBody $body -TimeoutSec 45
                if ($null -ne $resp -and $resp.path) {
                    Write-Output $resp.path
                    exit 0
                }
            } catch {
                if (Test-Path -LiteralPath $CtlExe) {
                    $outPath = & $CtlExe -dir $resolvedData -backup -backup-keep $BackupKeep
                    if ($LASTEXITCODE -eq 0 -and $outPath) {
                        Write-Output $outPath
                        exit 0
                    }
                }
                throw ("在线热备份失败（服务运行中，已拒绝拉起第二个 cloudyd.exe 实例）: {0}" -f $_.Exception.Message)
            }
            throw "在线热备份未返回有效快照路径（服务运行中，已拒绝拉起第二个 cloudyd.exe 实例）"
        }
        # Server is confirmed offline: safe to run standalone offline SQLite backup.
        & $ServerExe -dir $resolvedData -backup -backup-keep $BackupKeep
    }
    'verify' {
        if ($BackupFile -eq '') { throw '请通过 -BackupFile 指定待校验的 .sqlite 备份路径' }
        & $ServerExe -verify-backup $BackupFile
    }
    'restore-preview' {
        if ($BackupFile -eq '') { throw '请通过 -BackupFile 指定待预览的 .sqlite 备份路径' }
        & $ServerExe -dir $DataDir -restore $BackupFile
    }
    'install-autostart' {
        # 计划任务的命令行最长 261 个字符，放不下管理页参数；改用环境变量。
        if ($AdminListen -ne '') {
            throw '开机启动请改用系统环境变量 CLOUDYD_ADMIN_LISTEN / CERT / KEY / PASSWORD_FILE，不要传 -Admin* 参数'
        }
        $resolvedExe = Resolve-FullPathSafe $ServerExe
        $resolvedData = Resolve-FullPathSafe $DataDir
        $trArgs = @(
            '-dir', $resolvedData,
            '-listen', $Listen,
            '-backup-keep', "$BackupKeep",
            '-backup-interval', $BackupInterval,
            '-mem-limit', "$MemLimitMB"
        )
        if ($PublicBase -ne '') {
            $trArgs += @('-base', $PublicBase)
        }
        $cmdLine = (Format-QuotedArg $resolvedExe) + ' ' + (($trArgs | ForEach-Object { Format-QuotedArg $_ }) -join ' ')
        $schArgs = @('/Create', '/TN', $taskName, '/TR', $cmdLine, '/SC', 'ONSTART', '/RL', 'LIMITED', '/F')
        $psi = New-Object System.Diagnostics.ProcessStartInfo
        $psi.FileName = 'schtasks.exe'
        $psi.Arguments = ($schArgs | ForEach-Object { Format-QuotedArg $_ }) -join ' '
        $psi.UseShellExecute = $false
        $psi.RedirectStandardOutput = $true
        $psi.RedirectStandardError = $true
        $proc = [System.Diagnostics.Process]::Start($psi)
        if ($null -eq $proc) { throw "启动 schtasks.exe 失败" }
        $errTask = $proc.StandardError.ReadToEndAsync()
        $stdout = $proc.StandardOutput.ReadToEnd()
        $proc.WaitForExit()
        $stderr = $errTask.GetAwaiter().GetResult()
        if ($stdout) { Write-Host $stdout.TrimEnd() }
        if ($proc.ExitCode -ne 0) {
            throw ("注册开机启动任务失败 (ExitCode={0}): {1}" -f $proc.ExitCode, $stderr.Trim())
        }
    }
    'uninstall-autostart' {
        schtasks /Delete /TN $taskName /F | Out-Host
    }
}
