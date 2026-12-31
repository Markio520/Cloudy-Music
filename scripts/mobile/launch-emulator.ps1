[CmdletBinding()]
param(
    [string]$AvdName = "CloudyPreview",
    [int]$Port = 5554,
    [string]$ApkPath = "",
    [switch]$SkipInstall
)

$ErrorActionPreference = "Stop"

$env:ANDROID_HOME = "D:\AndroidEnv\sdk"
$env:ANDROID_SDK_ROOT = "D:\AndroidEnv\sdk"
$env:ANDROID_USER_HOME = "D:\AndroidEnv\android-user"
$env:ANDROID_AVD_HOME = "D:\AndroidEnv\android-user\avd"
$env:TEMP = "D:\AndroidEnv\tmp"
$env:TMP = "D:\AndroidEnv\tmp"

if (-not (Test-Path -LiteralPath $env:TEMP)) {
    New-Item -ItemType Directory -Path $env:TEMP -Force | Out-Null
}

$adb = Join-Path $env:ANDROID_HOME "platform-tools\adb.exe"
$emulator = Join-Path $env:ANDROID_HOME "emulator\emulator.exe"

if (-not (Test-Path -LiteralPath $adb)) {
    throw "未找到 Android ADB 工具: $adb"
}
if (-not (Test-Path -LiteralPath $emulator)) {
    throw "未找到 Android 模拟器: $emulator"
}

$repoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot "..\..")).Path
$serial = "emulator-$Port"

function Invoke-AdbQuiet {
    param([string[]]$Arguments)
    $prev = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        $output = & $adb @Arguments 2>&1
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $prev
    }
    return [pscustomobject]@{
        ExitCode = $code
        Output   = ($output | Out-String).Trim()
    }
}

$resolvedApk = $null
if (-not $SkipInstall) {
    if ($ApkPath) {
        if (-not (Test-Path -LiteralPath $ApkPath)) {
            throw "指定的 APK 文件不存在: $ApkPath"
        }
        $resolvedApk = (Resolve-Path -LiteralPath $ApkPath).Path
    } else {
        $roots = @(
            (Join-Path $repoRoot "build\mobile\android\deliverables"),
            (Join-Path $repoRoot "build\release")
        )
        $hits = foreach ($r in $roots) {
            if (Test-Path -LiteralPath $r) {
                Get-ChildItem -LiteralPath $r -Recurse -Filter "CloudyMusic-android-debug.apk" -File -ErrorAction SilentlyContinue
            }
        }
        $best = $hits | Sort-Object LastWriteTime -Descending | Select-Object -First 1
        if (-not $best) {
            $fallback = Join-Path $repoRoot "build\mobile\android\gradle-out\app\outputs\apk\debug\app-debug.apk"
            if (Test-Path -LiteralPath $fallback) {
                $best = Get-Item -LiteralPath $fallback
            }
        }
        if ($best) {
            $resolvedApk = $best.FullName
        }
    }
}

$state = Invoke-AdbQuiet -Arguments @("-s", $serial, "get-state")
if ($state.ExitCode -ne 0) {
    Write-Host "正在启动 Cloudy Music 安卓模拟器（简体中文）..." -ForegroundColor Cyan
    Start-Process -FilePath $emulator -ArgumentList @(
        "-avd", $AvdName,
        "-port", "$Port",
        "-no-snapshot",
        "-gpu", "auto",
        "-prop", "persist.sys.locale=zh-CN",
        "-prop", "persist.sys.language=zh",
        "-prop", "persist.sys.country=CN"
    )
} else {
    Write-Host "检测到 $serial 已在运行，跳过重复启动模拟器..." -ForegroundColor Cyan
}

Write-Host "等待模拟器就绪..." -ForegroundColor Cyan
$wait = Invoke-AdbQuiet -Arguments @("-s", $serial, "wait-for-device")
if ($wait.ExitCode -ne 0) {
    throw "等待模拟器连接失败 ($serial): $($wait.Output)"
}

$deadline = (Get-Date).AddSeconds(180)
while ($true) {
    $boot = Invoke-AdbQuiet -Arguments @("-s", $serial, "shell", "getprop", "sys.boot_completed")
    if ($boot.ExitCode -eq 0 -and $boot.Output -eq "1") {
        break
    }
    if ((Get-Date) -gt $deadline) {
        throw "等待模拟器启动完成超时 ($serial)"
    }
    Start-Sleep -Seconds 2
}
Start-Sleep -Seconds 2

if ($resolvedApk) {
    Write-Host "正在安装最新版 Cloudy Music（保留数据覆盖安装）:" -ForegroundColor Cyan
    Write-Host "  $resolvedApk"
    $install = Invoke-AdbQuiet -Arguments @("-s", $serial, "install", "-r", "-d", $resolvedApk)
    if ($install.Output) {
        Write-Host $install.Output
    }
    if ($install.ExitCode -ne 0) {
        throw "覆盖安装失败：可能是签名不同。如需重装请先手动卸载旧版。"
    }
} elseif (-not $SkipInstall) {
    Write-Host "未找到构建好的 Debug APK，将直接打开模拟器中已安装的 Cloudy Music..." -ForegroundColor Yellow
}

$launch = Invoke-AdbQuiet -Arguments @("-s", $serial, "shell", "am", "start", "-n", "com.markio520.cloudymusic/.MainActivity")
if ($launch.ExitCode -ne 0) {
    throw "启动 Cloudy Music 失败: $($launch.Output)"
}

Write-Host "已自动打开 Cloudy Music，现在可以直接在模拟器窗口里操作体验！" -ForegroundColor Green
