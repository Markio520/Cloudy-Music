# Android 客户端技术验证

2026-12-16 在 Windows 上使用 Go 1.27.5。独立模块 [mobile](../../mobile/) 通过相对路径复用本仓协议。界面使用 Gio v0.10.3，保留原 Windows 主程序。本阶段未生成 APK。

| 范围 | 实际结果 |
|---|---|
| 共享客户端 | 关闭 cgo 后编译 Android ARM64 Go 包归档成功。依赖清单包含歌词、音源包、私人云协议，不含 SQLite 服务端。归档不可安装。 |
| 主机测试 | Windows 回环地址启动临时 SQLite 服务，两端配对、拒绝重复邀请、收藏增删、120 条跨页刷新和撤销授权通过。临时密钥签名包预览、损坏包拒绝、歌词定位通过。共运行 5 次。 |
| Gio | Windows 可执行文件编译成功。隐藏启动未取得有效窗口截图，界面仍待目视验收。 |
| Android | 已写入原生选择音频、Media3 播放服务、会话及控制器代码。运行 gogio 返回 “please set ANDROID_HOME to the Android SDK path”。本次环境没有找到可用 SDK、NDK、Gradle 和 adb。未验证 Java 编译、装机、播放、音频焦点、锁屏或设备配对。 |

## 本地复现

从仓库根目录在 PowerShell 中执行。输出位于本地 build/mobile 目录。

~~~powershell
New-Item -ItemType Directory -Force build/mobile
Set-Location mobile
go test -count=5 ./...
go vet ./...
go build -o ../build/mobile/gio.exe .
& {
    $os, $arch, $cgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
    try {
        $env:GOOS="android"
        $env:GOARCH="arm64"
        $env:CGO_ENABLED="0"
        go build -o ../build/mobile/client.a ./client
        go list -deps ./client | Select-String 'Cloudy-Music|sqlite'
    } finally {
        $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $os, $arch, $cgo
    }
}
~~~

## 待验证的 Android 构建

在 mobile 目录，使用带 JDK、Gradle 8.11.1、Android SDK 35、构建工具及 NDK 的开发环境，配置 ANDROID_HOME 和 ANDROID_NDK_ROOT。Gradle 项目读取本地生成的 gio.aar。手机使用 arm64，x86_64 模拟器将 arch 值改为 amd64。只在专用测试设备上安装调试包。

~~~powershell
go run gioui.org/cmd/gogio@v0.10.3 -target android -arch arm64 -minsdk 28 -buildmode archive -o android/gio.aar .
if ($LASTEXITCODE -ne 0) { throw "Gio 构建失败" }
gradle -p android assembleDebug
adb devices
~~~

1. 选取 android/build/outputs/apk/debug 下生成的 APK 安装。断网冷启动，选择自己的本地录音。检查取消选择、播放、暂停、耳机拔出、锁屏续播、通知栏及锁屏控制、切回应用后进度。旋转屏幕不应重启播放。
2. 配对测试使用临时私人云服务和测试库。在手机通过 adb reverse tcp:端口 tcp:端口 回环转发同一端口，输入一次性邀请，检查第二台设备增删收藏后留空刷新与撤销授权。退出进程后令牌丢弃，需重新邀请。测试后撤销测试设备，移除转发。不要在日志或截图保存邀请。
3. 同法转发经授权的测试源服务，手动输入订阅地址，核对源、权限与签名指纹。这里只做预览，尚无安装、搜索和播放解析。歌词仅通过 Go 测试，未和 Android 播放时钟连接。收藏仅显示计数，未实现双向编辑与离线持久化。
4. 发布前复核调试环境外的网络行为、签名与第三方许可。Gio 源码许可见 Go 模块内 LICENSE，AndroidX Media3 使用 Apache-2.0。此目录不含分发用依赖包、密钥或正式签名配置。
