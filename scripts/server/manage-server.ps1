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
    [int]$MemLimitMB = 56,
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$taskName = 'CloudyMusicPrivateServer'
$pidFile = Join-Path $DataDir 'cloudyd.pid'

function Test-LoopbackListen([string]$Addr) {
    return $Addr -match '^(127\.0\.0\.1|\[::1\]):(\d+)$'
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
        if (!(Test-Path -LiteralPath $ServerExe)) { throw "未找到 cloudyd.exe" }
        New-Item -ItemType Directory -Force -Path $DataDir | Out-Null
        if (Test-Path -LiteralPath $pidFile) {
            $oldPid = [int](Get-Content -LiteralPath $pidFile -ErrorAction SilentlyContinue)
            if ($oldPid -gt 0 -and (Get-Process -Id $oldPid -ErrorAction SilentlyContinue)) {
                Write-Host "cloudyd 已在运行 (PID=$oldPid)"
                exit 0
            }
        }
        $args = @('-dir', $DataDir, '-listen', $Listen, '-backup-keep', "$BackupKeep", '-backup-interval', $BackupInterval, '-mem-limit', "$MemLimitMB")
        if ($PublicBase -ne '') { $args += @('-base', $PublicBase) }
        $proc = Start-Process -FilePath $ServerExe -ArgumentList $args -WindowStyle Hidden -PassThru
        Set-Content -LiteralPath $pidFile -Value $proc.Id -Encoding ascii
        Write-Host "cloudyd 已启动 (PID=$($proc.Id), Listen=$Listen)"
    }
    'stop' {
        if (Test-Path -LiteralPath $pidFile) {
            $oldPid = [int](Get-Content -LiteralPath $pidFile -ErrorAction SilentlyContinue)
            if ($oldPid -gt 0) {
                Stop-Process -Id $oldPid -ErrorAction SilentlyContinue
            }
            Remove-Item -LiteralPath $pidFile -Force -ErrorAction SilentlyContinue
        }
        Write-Host "cloudyd 已停止"
    }
    'restart' {
        & $PSCommandPath -Action stop -DataDir $DataDir
        Start-Sleep -Milliseconds 300
        & $PSCommandPath -Action start -ServerExe $ServerExe -DataDir $DataDir -Listen $Listen -PublicBase $PublicBase -BackupKeep $BackupKeep -BackupInterval $BackupInterval -MemLimitMB $MemLimitMB
    }
    'status' {
        if (Test-Path -LiteralPath $pidFile) {
            $oldPid = [int](Get-Content -LiteralPath $pidFile -ErrorAction SilentlyContinue)
            $p = if ($oldPid -gt 0) { Get-Process -Id $oldPid -ErrorAction SilentlyContinue } else { $null }
            if ($p) {
                Write-Host ("运行中 PID={0} WorkingSet={1}B Private={2}B" -f $p.Id, $p.WorkingSet64, $p.PrivateMemorySize64)
            } else {
                Write-Host "未运行（残留 PID 文件）"
            }
        } else {
            Write-Host "未运行"
        }
        if (Test-Path -LiteralPath (Join-Path $DataDir 'server.sqlite')) {
            & $ServerExe -dir $DataDir -status
        }
    }
    'backup' {
        & $ServerExe -dir $DataDir -backup -backup-keep $BackupKeep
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
        $cmdLine = "`"$ServerExe`" -dir `"$DataDir`" -listen `"$Listen`" -backup-keep $BackupKeep -backup-interval $BackupInterval -mem-limit $MemLimitMB"
        if ($PublicBase -ne '') { $cmdLine += " -base `"$PublicBase`"" }
        schtasks /Create /TN $taskName /TR $cmdLine /SC ONSTART /RL LIMITED /F | Out-Host
    }
    'uninstall-autostart' {
        schtasks /Delete /TN $taskName /F | Out-Host
    }
}
