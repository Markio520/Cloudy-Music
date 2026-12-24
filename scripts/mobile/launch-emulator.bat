@echo off
set ANDROID_HOME=D:\AndroidEnv\sdk
set ANDROID_SDK_ROOT=D:\AndroidEnv\sdk
set ANDROID_USER_HOME=D:\AndroidEnv\android-user
set ANDROID_AVD_HOME=D:\AndroidEnv\android-user\avd
set TEMP=D:\AndroidEnv\tmp
set TMP=D:\AndroidEnv\tmp

echo 正在启动 Cloudy Music 安卓模拟器（简体中文）...
start "" "D:\AndroidEnv\sdk\emulator\emulator.exe" -avd CloudyPreview -port 5554 -no-snapshot-save -gpu auto -prop persist.sys.locale=zh-CN -prop persist.sys.language=zh -prop persist.sys.country=CN

echo 等待模拟器开机完成后自动打开 Cloudy Music...
"D:\AndroidEnv\sdk\platform-tools\adb.exe" -s emulator-5554 wait-for-device >nul 2>&1
:wait_boot
set BOOT=
for /f "delims=" %%i in ('"D:\AndroidEnv\sdk\platform-tools\adb.exe" -s emulator-5554 shell getprop sys.boot_completed 2^>nul') do set BOOT=%%i
if not "%BOOT%"=="1" (
    timeout /t 2 /nobreak >nul
    goto wait_boot
)
timeout /t 2 /nobreak >nul
"D:\AndroidEnv\sdk\platform-tools\adb.exe" -s emulator-5554 shell am start -n com.markio520.cloudymusic/.MainActivity >nul 2>&1
echo 已自动打开 Cloudy Music，现在可以直接在模拟器窗口里操作体验！
timeout /t 3 /nobreak >nul
