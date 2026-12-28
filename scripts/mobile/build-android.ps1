param(
    [string]$AndroidEnvRoot = "D:\AndroidEnv",
    [string]$GoExe = "D:\AndroidEnv\go\bin\go.exe",
    [string]$GradleBin = "D:\AndroidEnv\gradle-dist\gradle-8.11.1\bin\gradle.bat",
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$')]
    [string]$Batch,
    [switch]$Offline,
    [ValidateRange(1, 64)][int]$MaxWorkers = 2,
    [switch]$SkipTests,
    # 正式包：只含 arm64，需要签名密钥和更新公钥（环境变量或 mobile/android/release.properties，见 docs/mobile/android.md）
    [switch]$Release,
    [int]$MaxReleaseMB = 40
)

# Android 15 设备可能用 16 KB 内存页，64 位库的各段必须按 16 KB 对齐才能加载。
$goLdflags = "-s -w -extldflags=-Wl,-z,max-page-size=16384"

$ErrorActionPreference = "Stop"

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
$mobileDir = Join-Path $repoRoot "mobile"
$androidDir = Join-Path $mobileDir "android"
$outRoot = Join-Path $repoRoot "build\mobile\android"
$jniDirArm64 = Join-Path $outRoot "jniLibs\arm64-v8a"
$jniDirX86 = Join-Path $outRoot "jniLibs\x86_64"
$deliverDir = Join-Path $outRoot "deliverables"
# Keep each checksummed delivery intact when another build is archived.
if ($Batch) {
    $deliverDir = Join-Path $deliverDir $Batch
    if (Test-Path -LiteralPath $deliverDir) { throw "批次已存在，请改用新名称：$deliverDir" }
} elseif (Test-Path -LiteralPath (Join-Path $deliverDir "SHA256SUMS.txt")) {
    $deliverDir = Join-Path $deliverDir (Get-Date -Format "yyyyMMdd-HHmmss-fff")
}

# Enforce D: drive caches and temp dirs (zero C: drive growth)
$env:JAVA_HOME = Join-Path $AndroidEnvRoot "jdk"
$env:ANDROID_HOME = Join-Path $AndroidEnvRoot "sdk"
$env:ANDROID_SDK_ROOT = $env:ANDROID_HOME
$env:ANDROID_NDK_ROOT = Join-Path $env:ANDROID_HOME "ndk\27.2.12479018"
$env:GRADLE_USER_HOME = Join-Path $AndroidEnvRoot "gradle-home"
$env:ANDROID_USER_HOME = Join-Path $AndroidEnvRoot "android-user"
$env:TEMP = Join-Path $AndroidEnvRoot "tmp"
$env:TMP = Join-Path $AndroidEnvRoot "tmp"
$env:GOCACHE = Join-Path $AndroidEnvRoot "go-cache"
$env:GOMODCACHE = Join-Path $AndroidEnvRoot "go-mod"
$env:GRADLE_OPTS = "-Duser.home=$AndroidEnvRoot\android-user -Djava.io.tmpdir=$env:TEMP"
if ($Offline) { $env:GOPROXY = "off" }

New-Item -ItemType Directory -Force $jniDirArm64, $jniDirX86, $deliverDir, $env:TEMP, $env:GOCACHE | Out-Null

if (-not (Test-Path $GoExe)) {
    $cmd = Get-Command go -ErrorAction SilentlyContinue
    if ($cmd) { $GoExe = $cmd.Source } else { throw "未找到 Go 编译器: $GoExe" }
}
if (-not (Test-Path $GradleBin)) {
    throw "未找到 Gradle: $GradleBin"
}
$ndkClangArm64 = Join-Path $env:ANDROID_NDK_ROOT "toolchains\llvm\prebuilt\windows-x86_64\bin\aarch64-linux-android28-clang.cmd"
$ndkClangX86 = Join-Path $env:ANDROID_NDK_ROOT "toolchains\llvm\prebuilt\windows-x86_64\bin\x86_64-linux-android28-clang.cmd"
if (-not (Test-Path $ndkClangArm64)) {
    throw "未找到 Android NDK arm64 clang: $ndkClangArm64"
}
if (-not (Test-Path $ndkClangX86)) {
    throw "未找到 Android NDK x86_64 clang: $ndkClangX86"
}

Write-Host "=== [1/4] Go Shared Core Tests & Vet ===" -ForegroundColor Cyan
Push-Location $mobileDir
try {
    if (-not $SkipTests) {
        & $GoExe test -count=1 ./core ./client ./tools/...
        if ($LASTEXITCODE -ne 0) { throw "Go 移动端核心测试失败" }
    }
    & $GoExe vet ./core ./client ./tools/...
    if ($LASTEXITCODE -ne 0) { throw "Go vet 检查失败" }

    Write-Host "=== [2/4] Cross-Compile libcloudycore.so (arm64-v8a + x86_64) ===" -ForegroundColor Cyan
    $prevCgo, $prevOs, $prevArch, $prevCc = $env:CGO_ENABLED, $env:GOOS, $env:GOARCH, $env:CC
    try {
        $env:CGO_ENABLED = "1"
        $env:GOOS = "android"

        $env:GOARCH = "arm64"
        $env:CC = $ndkClangArm64
        & $GoExe build -trimpath -ldflags="$goLdflags" -buildmode=c-shared -o (Join-Path $jniDirArm64 "libcloudycore.so") ./core/jni
        if ($LASTEXITCODE -ne 0) { throw "编译 arm64 libcloudycore.so 失败" }

        $env:GOARCH = "amd64"
        $env:CC = $ndkClangX86
        & $GoExe build -trimpath -ldflags="$goLdflags" -buildmode=c-shared -o (Join-Path $jniDirX86 "libcloudycore.so") ./core/jni
        if ($LASTEXITCODE -ne 0) { throw "编译 x86_64 libcloudycore.so 失败" }
    } finally {
        $env:CGO_ENABLED, $env:GOOS, $env:GOARCH, $env:CC = $prevCgo, $prevOs, $prevArch, $prevCc
    }
    & $GoExe run ./tools/elfalign (Join-Path $outRoot "jniLibs")
    if ($LASTEXITCODE -ne 0) { throw "libcloudycore.so 没有按 16 KB 对齐" }
} finally {
    Pop-Location
}

Write-Host "=== [3/4] Gradle AAR + $(if ($Release) { "Release" } else { "Debug" }) APK + Unit Tests ===" -ForegroundColor Cyan
$variant = if ($Release) { "release" } else { "debug" }
$gradleTasks = @(":cloudycore:assembleRelease", ":app:assemble$(if ($Release) { "Release" } else { "Debug" })")
if (-not $SkipTests) {
    $gradleTasks = @(":cloudycore:testDebugUnitTest", ":app:testDebugUnitTest") + $gradleTasks
}
$gradleOptions = @("--no-daemon", "--max-workers=$MaxWorkers")
if ($Offline) {
    $gradleOptions += @("--offline", "--no-parallel", "-Pkotlin.compiler.execution.strategy=in-process")
}
& $GradleBin -p $androidDir @gradleOptions @gradleTasks
if ($LASTEXITCODE -ne 0) { throw "Gradle 构建失败" }

Write-Host "=== [4/4] Archive Deliverables & SHA256SUMS ===" -ForegroundColor Cyan
$gradleOut = Join-Path $outRoot "gradle-out"
$aarSrc = Join-Path $gradleOut "cloudycore\outputs\aar\cloudycore-release.aar"
$apkSrc = Join-Path $gradleOut "app\outputs\apk\$variant\app-$variant.apk"
if (-not (Test-Path $aarSrc)) { throw "未生成 AAR: $aarSrc" }
if (-not (Test-Path $apkSrc)) { throw "未生成 APK: $apkSrc" }

# 包里还有别的库带来的 .so，连同它们在 APK 中的位置一起检查。
Push-Location $mobileDir
try {
    if ($Release) {
        & $GoExe run ./tools/elfalign $apkSrc $aarSrc
    } else {
        & $GoExe run ./tools/elfalign -jni (Join-Path $outRoot "jniLibs") $apkSrc $aarSrc
    }
    if ($LASTEXITCODE -ne 0) { throw "原生库的 16 KB 对齐、架构或内容核验失败" }
} finally {
    Pop-Location
}

$aarDst = Join-Path $deliverDir "cloudycore-arm64-v8a.aar"
if ($Batch -and !$Release) { $aarDst = Join-Path $deliverDir "cloudycore.aar" }
$apkDst = Join-Path $deliverDir "CloudyMusic-android-$variant.apk"
if ($Release) {
    # 只有 arm64、不超过大小上限、签名有效，三样都过才归档；mapping.txt 用来还原崩溃日志，每个版本都要留。
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [System.IO.Compression.ZipFile]::OpenRead($apkSrc)
    try { $abis = @($zip.Entries | Where-Object { $_.FullName -like "lib/*/*" } | ForEach-Object { $_.FullName.Split("/")[1] } | Sort-Object -Unique) }
    finally { $zip.Dispose() }
    if (($abis -join ",") -ne "arm64-v8a") { throw "正式包应只含 arm64-v8a，实际为：$($abis -join ',')" }
    $sizeMB = (Get-Item -LiteralPath $apkSrc).Length / 1MB
    if ($sizeMB -gt $MaxReleaseMB) { throw ("正式包 {0:N1} MB，超过上限 {1} MB" -f $sizeMB, $MaxReleaseMB) }
    $apksigner = Get-ChildItem (Join-Path $env:ANDROID_HOME "build-tools") -Recurse -Filter "apksigner.bat" | Sort-Object FullName -Descending | Select-Object -First 1
    if (-not $apksigner) { throw "未找到 apksigner，无法核对签名" }
    & $apksigner.FullName verify --print-certs $apkSrc
    if ($LASTEXITCODE -ne 0) { throw "正式包签名无效" }
    Copy-Item -Force (Join-Path $gradleOut "app\outputs\mapping\release\mapping.txt") (Join-Path $deliverDir "mapping.txt")
}
Copy-Item -Force $aarSrc $aarDst
Copy-Item -Force $apkSrc $apkDst

$sumLines = @(
    (Get-FileHash -Algorithm SHA256 $apkDst),
    (Get-FileHash -Algorithm SHA256 $aarDst)
) | ForEach-Object { "$($_.Hash.ToLowerInvariant())  $(Split-Path -Leaf $_.Path)" }
if ($Batch -and !$Release) {
    foreach ($abi in "arm64-v8a", "x86_64") {
        $rel = "jniLibs/$abi/libcloudycore.so"
        $native = Join-Path $deliverDir $rel
        New-Item -ItemType Directory -Path (Split-Path $native) -Force | Out-Null
        Copy-Item -LiteralPath (Join-Path $outRoot $rel) -Destination $native
        $sumLines += "$((Get-FileHash -LiteralPath $native).Hash.ToLowerInvariant())  $rel"
    }
}
Set-Content -Encoding UTF8 -Path (Join-Path $deliverDir "SHA256SUMS.txt") -Value $sumLines

Write-Host "构建完成！交付目录: $deliverDir" -ForegroundColor Green
Get-ChildItem $deliverDir | Format-Table Name, Length, LastWriteTime
