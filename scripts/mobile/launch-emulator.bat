@echo off
chcp 65001 >nul
setlocal

set "ANDROID_HOME=D:\AndroidEnv\sdk"
set "ANDROID_SDK_ROOT=D:\AndroidEnv\sdk"
set "ANDROID_USER_HOME=D:\AndroidEnv\android-user"
set "ANDROID_AVD_HOME=D:\AndroidEnv\android-user\avd"
set "TEMP=D:\AndroidEnv\tmp"
set "TMP=D:\AndroidEnv\tmp"
set "ADB=%ANDROID_HOME%\platform-tools\adb.exe"
set "EMU=%ANDROID_HOME%\emulator\emulator.exe"

for %%I in ("%~dp0..\..") do set "REPO_ROOT=%%~fI"

set "APK="
for /f "usebackq delims=" %%I in (`powershell -NoProfile -Command "$roots = @('%REPO_ROOT%\build\mobile\android\deliverables', '%REPO_ROOT%\build\release'); $hits = foreach ($r in $roots) { if (Test-Path -LiteralPath $r) { Get-ChildItem -LiteralPath $r -Recurse -Filter 'CloudyMusic-android-debug.apk' -ErrorAction SilentlyContinue } }; $best = $hits | Sort-Object LastWriteTime -Descending | Select-Object -First 1; if (-not $best) { $fallback = '%REPO_ROOT%\build\mobile\android\gradle-out\app\outputs\apk\debug\app-debug.apk'; if (Test-Path -LiteralPath $fallback) { $best = Get-Item -LiteralPath $fallback } }; if ($best) { $best.FullName }"`) do set "APK=%%I"

"%ADB%" -s emulator-5554 get-state >nul 2>&1
if errorlevel 1 (
    echo 正在启动 Cloudy Music 安卓模拟器（简体中文）...
    start "" "%EMU%" -avd CloudyPreview -port 5554 -no-snapshot -gpu auto -prop persist.sys.locale=zh-CN -prop persist.sys.language=zh -prop persist.sys.country=CN
) else (
    echo 检测到 emulator-5554 已在运行，跳过重复启动模拟器...
)

echo 等待模拟器就绪...
"%ADB%" -s emulator-5554 wait-for-device >nul 2>&1
:wait_boot
set "BOOT="
for /f "delims=" %%i in ('"%ADB%" -s emulator-5554 shell getprop sys.boot_completed 2^>nul') do set "BOOT=%%i"
if not "%BOOT%"=="1" (
    timeout /t 2 /nobreak >nul
    goto wait_boot
)
timeout /t 2 /nobreak >nul

if defined APK (
    echo 正在安装最新版 Cloudy Music（保留数据覆盖安装）:
    echo   %APK%
    "%ADB%" -s emulator-5554 install -r -d "%APK%"
    if errorlevel 1 (
        echo 覆盖安装失败：可能是签名不同。如需重装请先手动卸载旧版。
        pause
        exit /b 1
    )
) else (
    echo 未找到构建好的 Debug APK，将直接打开模拟器中已安装的 Cloudy Music...
)

"%ADB%" -s emulator-5554 shell am start -n com.markio520.cloudymusic/.MainActivity >nul 2>&1
echo 已自动打开 Cloudy Music，现在可以直接在模拟器窗口里操作体验！
timeout /t 3 /nobreak >nul
endlocal
