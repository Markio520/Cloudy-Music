$ErrorActionPreference = "Stop"

$env:ANDROID_HOME = "D:\AndroidEnv\sdk"
$env:ANDROID_SDK_ROOT = "D:\AndroidEnv\sdk"
$env:ANDROID_USER_HOME = "D:\AndroidEnv\android-user"
$env:ANDROID_AVD_HOME = "D:\AndroidEnv\android-user\avd"
$env:TEMP = "D:\AndroidEnv\tmp"
$env:TMP = "D:\AndroidEnv\tmp"

$emulator = Join-Path $env:ANDROID_HOME "emulator\emulator.exe"
if (-not (Test-Path $emulator)) {
    throw "未找到 Android 模拟器: $emulator"
}

Write-Host "正在启动 CloudyPreview Android 35 模拟器窗口..." -ForegroundColor Cyan
Start-Process -FilePath $emulator -ArgumentList "-avd", "CloudyPreview", "-no-snapshot-save", "-gpu", "auto"
