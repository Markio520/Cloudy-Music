# Cloudy Music 私人云服务器管理脚本 (Windows PowerShell 5.1 / 7+)
# 支持 -DryRun 预检与模拟执行，不会未经明确操作修改真实系统服务或防火墙。
param(
    [ValidateSet('preflight','start','stop','restart','status','backup','verify','restore-preview','install-autostart','uninstall-autostart')]
    [string]$Action = 'preflight',
    [string]$ServerExe = (Join-Path $PSScriptRoot 'cloudyd.exe'),
    [string]$DataDir = (Join-Path $env:LOCALAPPDATA 'Cloudy Music Server'),
    [string]$Listen = '127.0.0.1:19763',
    [string]$PublicBase = '',
    [string]$BackupFile = '',
    [int]$BackupKeep = 7,
    [string]$BackupInterval = '12h',
    [int]$MemLimitMB = 10,
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$taskName = 'CloudyMusicPrivateServer'
$pidMetaFile = Join-Path $DataDir 'cloudyd.pid.json'
$legacyPidFile = Join-Path $DataDir 'cloudyd.pid'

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

function Resolve-FullPathSafe([string]$Path) {
    try {
        return [System.IO.Path]::GetFullPath($Path)
    } catch {
        return $Path
    }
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
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $iar = $client.BeginConnect($hostAddr, $port, $null, $null)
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

if ($Action -eq 'preflight') {
    Write-Host "=== Cloudy Server Preflight ==="
    if (!(Test-Path -LiteralPath $ServerExe)) { throw "未找到 cloudyd.exe: $ServerExe" }
    if (!(Test-LoopbackListen $Listen)) { throw "仅允许回环监听地址: $Listen" }
    $port = [int]($Listen -split ':')[-1]
    $occupied = Get-NetTCPConnection -LocalAddress '127.0.0.1' -LocalPort $port -State Listen -ErrorAction SilentlyContinue
    if ($occupied) {
        Write-Warning "端口 127.0.0.1:$port 已被 PID $($occupied[0].OwningProcess) 占用"
    } else {
        Write-Host "端口 127.0.0.1:$port 可用"
    }
    $os = Get-CimInstance Win32_OperatingSystem
    $freeMB = [math]::Round($os.FreePhysicalMemory / 1024, 1)
    Write-Host "系统可用内存: $freeMB MB (Cloudy 服务端目标峰值 <= 100 MB)"
    & $ServerExe -version
    exit 0
}

if ($DryRun) {
    Write-Host "[DryRun] Action=$Action ServerExe=$ServerExe DataDir=$DataDir Listen=$Listen PublicBase=$PublicBase MemLimitMB=$MemLimitMB"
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
        $meta | ConvertTo-Json -Compress | Set-Content -LiteralPath $pidMetaFile -Encoding UTF8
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

        # Prefer graceful shutdown via authenticated local control channel (no extra cloudyd process).
        $ctrlPath = Join-Path $resolvedData 'control.json'
        $stoppedViaControl = $false
        if (Test-Path -LiteralPath $ctrlPath) {
            try {
                $desc = Get-Content -LiteralPath $ctrlPath -Raw -Encoding UTF8 | ConvertFrom-Json
                if ($desc.addr -match '^127\.0\.0\.1:\d+$' -and $desc.token) {
                    Invoke-RestMethod -Method Post -Uri ("http://{0}/control/shutdown" -f $desc.addr) -Headers @{ 'X-Cloudy-Control-Token' = $desc.token } -TimeoutSec 5 | Out-Null
                    $stoppedViaControl = $true
                }
            } catch {}
        }
        if (-not $stoppedViaControl -and (Test-Path -LiteralPath $resolvedExe)) {
            try {
                & $resolvedExe -dir $resolvedData -stop | Out-Null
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
        & $PSCommandPath -Action stop -ServerExe $ServerExe -DataDir $DataDir -Listen $Listen
        Start-Sleep -Milliseconds 300
        & $PSCommandPath -Action start -ServerExe $ServerExe -DataDir $DataDir -Listen $Listen -PublicBase $PublicBase -BackupKeep $BackupKeep -BackupInterval $BackupInterval -MemLimitMB $MemLimitMB
    }
    'status' {
        $live = Get-VerifiedManagedProcess
        if ($null -ne $live) {
            $p = $live.Process
            $p.Refresh()
            Write-Host ("运行中 PID={0} WorkingSet={1}B Private={2}B" -f $p.Id, $p.WorkingSet64, $p.PrivateMemorySize64)
        } elseif ((Test-Path -LiteralPath $pidMetaFile) -or (Test-Path -LiteralPath $legacyPidFile)) {
            Write-Host "未运行（PID 记录已失效或进程身份不匹配）"
        } else {
            Write-Host "未运行"
        }
        if (Test-Path -LiteralPath (Join-Path $DataDir 'server.sqlite')) {
            & $ServerExe -dir $DataDir -status
        }
    }
    'backup' {
        $resolvedData = Resolve-FullPathSafe $DataDir
        $ctrlPath = Join-Path $resolvedData 'control.json'
        $doneViaControl = $false
        if (Test-Path -LiteralPath $ctrlPath) {
            try {
                $desc = Get-Content -LiteralPath $ctrlPath -Raw -Encoding UTF8 | ConvertFrom-Json
                if ($desc.addr -match '^127\.0\.0\.1:\d+$' -and $desc.token) {
                    $body = (@{ keep = $BackupKeep } | ConvertTo-Json -Compress)
                    $resp = Invoke-RestMethod -Method Post -Uri ("http://{0}/control/backup" -f $desc.addr) -Headers @{ 'X-Cloudy-Control-Token' = $desc.token } -ContentType 'application/json' -Body $body -TimeoutSec 45
                    if ($resp.path) {
                        Write-Output $resp.path
                        $doneViaControl = $true
                    }
                }
            } catch {
                # Fall back to offline CLI backup only if server is not listening.
            }
        }
        if (-not $doneViaControl) {
            & $ServerExe -dir $DataDir -backup -backup-keep $BackupKeep
        }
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
        $resolvedExe = Resolve-FullPathSafe $ServerExe
        $resolvedData = Resolve-FullPathSafe $DataDir
        $cmdLine = "`"$resolvedExe`" -dir `"$resolvedData`" -listen `"$Listen`" -backup-keep $BackupKeep -backup-interval $BackupInterval -mem-limit $MemLimitMB"
        if ($PublicBase -ne '') { $cmdLine += " -base `"$PublicBase`"" }
        schtasks /Create /TN $taskName /TR $cmdLine /SC ONSTART /RL LIMITED /F | Out-Host
    }
    'uninstall-autostart' {
        schtasks /Delete /TN $taskName /F | Out-Host
    }
}
