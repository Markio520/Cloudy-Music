# Cloudy Music 跨平台兼容性与风险矩阵

2026-12-21 · 代码基线：第三阶段本地验收完成（基于 `06888e0` 演进）。

本文严格区分六种状态，**严禁将「编译通过」写成「平台可用」**：
- **已实机验证**：在目标系统真实运行并留存可复核证据。
- **已自动化测试**：在目标系统执行过自动化单元测试或集成测试。
- **已编译通过**：仅完成本机或交叉编译（及 `go vet`），未在目标系统运行。
- **已实现**：源码已编写，尚未在目标系统完成完整编译或测试闭环。
- **尚未验证**：已有部分实现或编译条件，但缺乏目标系统运行与回归证据。
- **尚未实现**：当前仓库中无对应实现，或被平台桩文件明确返回不支持/空操作。

## 1. 平台整体就绪状态总览

| 目标平台 | 编译与 CI 状态 | 自动化测试 | 实机验证 | 当前定位 |
|---|---|---|---|---|
| **Windows x64** | **已编译通过**（MyGo 桌面 + Server + NSIS/便携/独立包，`phase3-candidate-20261221-01`） | **已自动化测试**（8 分片 936/63/0 + 56 非 `app` 包 + 实包验收含 `TestPackagedWelcomeImport`/双用户四配置/Tunnel/30s 压测 + 真实浏览器 Web 后台 6 档视口 + 多进程 100 MB 预算实测见 `docs/testing/phase-3-performance.md` 最新最终批次实测） | **部分已实机验证**（隐藏桌面/回环/Web 后台真实浏览器/多进程预算已验；真实双物理机、外部公网/局域网、Windows Sandbox 交互安装卸载向导与 24h 长稳待补） | 主力优先平台（阶段 2、3 本地交付完成） |
| **Linux x64** | **已编译并通过 `go vet`，Server 已打包**（`CGO_ENABLED=0`，`cloudy-server-linux-amd64.tar.gz` + `systemd` + `Dockerfile`/`Compose` 已交付） | **尚未验证**（宿主机无 Linux/WSL/Docker，未在 Linux 执行 `go test` 或容器实跑） | **尚未验证** | 阶段 3（Server 已打包待实机）/ 阶段 4（桌面） |
| **Linux ARM64** | **已编译并通过 `go vet`，Server 已打包**（`CGO_ENABLED=0`，`cloudy-server-linux-arm64.tar.gz` 已交付） | **尚未验证** | **尚未验证** | 阶段 3（Server 已打包待实机）/ 阶段 4（桌面） |
| **macOS Intel (`darwin/amd64`)** | **已编译并通过 `go vet`**（`CGO_ENABLED=0`，`go build ./...` 与 `go vet` 均通过） | **尚未验证**（仅 2 项测试条件限 macOS，Windows 跳过） | **尚未验证** | 阶段 4（桌面适配） |
| **macOS Apple Silicon (`darwin/arm64`)** | **已编译通过**（`CGO_ENABLED=0`，`go build ./...` 通过） | **尚未验证** | **尚未验证** | 阶段 4（桌面适配） |
| **Android** | **共享客户端归档已编译通过**（`mobile/client` 在 `android/arm64` `CGO_ENABLED=0` 通过，无 `sqlite` 依赖；APK 因缺 SDK/NDK/Gradle 未生成） | **仅主机模拟测试**（Windows 上运行 `mobile` 协议 `go vet` 与 `go test` 通过；无真机/模拟器测试） | **尚未验证** | 阶段 6（暂缓） |
| **iOS / iPadOS** | **尚未实现**（无构建配置与工程） | **尚未实现** | **尚未实现** | 阶段 6（暂缓） |

## 2. 分维度跨平台兼容性矩阵

| 能力维度 | Windows x64 | Linux x64 / ARM64 | macOS Intel / Apple Silicon | Android | iOS / iPadOS |
|---|---|---|---|---|---|
| **编译条件与 CGO** | `CGO_ENABLED=0`，零 `import "C"`；**已编译通过** | `CGO_ENABLED=0`，零 CGO；**已编译通过** | `CGO_ENABLED=0`，零 CGO；**已编译通过** | `mobile/client` `CGO_ENABLED=0` **已编译通过**；Gio APK 需 NDK/SDK（**尚未验证**）；`automix`/`onnx`/`speech` 的 `darwin \|\| linux` 标签排除 Android | **尚未实现**；`modernc.org/sqlite`（`modernc.org/libc`）不支持 `ios/arm64`，需评估系统 SQLite3/CGO 方案 |
| **音频输出** | `mygo/audio`（WASAPI）；**已自动化测试** | `mygo/audio`（ALSA/PulseAudio/PipeWire）；**尚未验证** | `mygo/audio`（CoreAudio）；**尚未验证** | `mobile/android` 已写 Java `Media3 ExoPlayer` 骨架（**已实现、尚未验证**），尚未桥接 Go；`internal/player` 耦合 `mygo/audio` | **尚未实现**（需 AVAudioEngine/CoreAudio） |
| **补充解码（AAC/M4A 等）** | 自有解码（WAV/FLAC/MP3/AIFF/DSD）+ `mf_windows.go`（Media Foundation AAC）；**已自动化测试** | 仅自有解码；`other_other.go` 返回不支持（**尚未实现**） | 仅自有解码；`other_other.go` 返回不支持（**尚未实现**，需评估 AudioToolbox via `purego`） | 计划依赖 ExoPlayer 原生解码（**尚未验证**） | 计划依赖 AVFoundation 原生解码（**尚未实现**） |
| **文件系统与路径** | `mygo.App.Path` + `watch_windows.go`（`ReadDirectoryChangesW`）；**已自动化测试** | `mygo.App.Path`；`watch_other.go` 为空操作（**尚未实现**）；`defaultDownloadFolder` 回退读取 `USERPROFILE` 在 Linux 下为空（**已知风险**） | `mygo.App.Path`；`watch_other.go` 为空操作（**尚未实现**）；存在同样 `USERPROFILE` 回退缺陷 | 需适配 Scoped Storage / SAF（**尚未实现**） | 需适配 App Sandbox（**尚未实现**） |
| **托盘、快捷键与系统媒体控制** | `mygo.Tray` + Win32 弹层、全局快捷键、SMTC、任务栏缩略图按钮与进度；**已实现、部分已自动化测试** | `mygo.Tray` / `GlobalShortcut`（Wayland 受限）/ MPRIS（通过 MyGo）；`keys_holder_other.go` 为空桩；**尚未验证** | 菜单栏托盘、全局快捷键、NowPlaying、`notch_darwin.go` 刘海 HUD（`purego/objc`）；**尚未验证** | `PlaybackService.java` 已写 `MediaSessionService` 骨架（**尚未验证**） | **尚未实现**（需 `MPNowPlayingInfoCenter`） |
| **桌面歌词与窗口管理** | 完整 Win32 实现（`desk_*_windows.go`、`mini_*_windows.go` 全屏/任务栏避让）；**已自动化测试** | `desk_*_other.go`、`mini_*_other.go` 均为空桩（**尚未实现**） | `desk_*_other.go`、`mini_*_other.go` 均为空桩（**尚未实现**） | 不适用（移动端改用通知栏/锁屏/画中画） | 不适用（移动端改用锁屏/灵动岛） |
| **私人云凭据保护** | Windows DPAPI（`internal/winsecret` → `cloud-device.protected`）；**已自动化测试** | `cloud_cred_other.go` 写入 `0600` 明文 JSON；私人曲库登录项硬报错（**安全缺口，尚未实现 Secret Service**） | `cloud_cred_other.go` 写入 `0600` 明文 JSON；私人曲库登录项硬报错（**安全缺口，尚未实现 Keychain**） | `mobile/client` 仅存内存、退出丢失（**尚未实现 Android Keystore**） | **尚未实现**（需 iOS Keychain） |
| **LX 脚本隔离机制** | 独立子进程 + Windows Job Object（96 MiB 内存、4s CPU、8s 墙钟、单进程）+ `goja`；**已自动化测试** | `lxhost/process_other.go` 显式关闭返回不支持（**尚未实现**，需独立安全评审与 `rlimit`/cgroups 方案） | `lxhost/process_other.go` 显式关闭返回不支持（**尚未实现**） | **禁用**（移动端不提供子进程脚本执行） | **禁用**（系统与商店政策禁止动态执行子进程） |
| **第三方依赖** | `nya-owo/mygo`、`modernc.org/sqlite`、`purego`、`goja`、`go-mp3`、`mewkiz/flac`、`rsc.io/qr`；**已验证** | 全部纯 Go / `purego` 依赖支持 `linux/amd64` 与 `linux/arm64`；**已编译通过** | 全部纯 Go / `purego` 依赖支持 `darwin/amd64` 与 `darwin/arm64`；**已编译通过** | `gioui.org v0.10.3`、`internal/lyrics`/`privatecloud`/`sourcepack` 已通过主机单测；`modernc.org/sqlite` 在 `android/arm64` 需实机验证 | `modernc.org/sqlite` 与 `mygo` 均不支持 iOS；需在阶段 6 独立评估 |
| **打包、签名与分发** | `scripts/windows-candidate.ps1`（NSIS 安装包、便携 ZIP、独立 Server ZIP）+ `signedupdate` 演练；**已自动化测试（未正式 Authenticode 签名）** | 桌面端**尚未实现**（无 AppImage/Flatpak/deb/rpm 打包脚本）；Linux Server **已交付** amd64/arm64 规范权限 `tar.gz`、`systemd`、`Dockerfile`/`Dockerfile.prebuilt`/Compose 与 NAS 手册（待 Linux/Docker/NAS 实机运行验证） | **尚未实现**（无 `.app`/DMG/codesign/公证流程） | `mobile/android/` 有 Gradle 工程骨架，无 CI 与签名配置（**尚未验证**） | **尚未实现** |
| **移动端共享代码可用性** | 不适用 | 不适用 | 不适用 | 当前仅 `lyrics`、`privatecloud`（客户端子集）、`sourcepack` 直接可用；曲库/同步/推荐仍滞留 `internal/app` | 同 Android，另受 SQLite 驱动限制 |

## 3. 平台专属文件清单摘要

- **`internal/app`**（16 组平台对 + 1 个 Windows 专属）：`app_icon`、`assoc`、`bridge`、`cloud_cred`、`cputime`、`desk_fly`、`desk_fullscreen`、`desk_taskbar`、`keys_holder`、`mini_layer`、`mini_mouse`、`notch`（`darwin`/`other`）、`osversion`、`thumbswitch`、`tray_dismiss`、`tray_place_windows.go`、`watch`。
- **`internal/player`**：`mf_windows.go`、`other_windows.go` / `other_other.go`。
- **`internal/lxhost`**：`process_windows.go` / `process_other.go`。
- **`internal/winsecret`**：`key_windows.go`（无 `!windows` 桩，仅允许被 `*_windows.go` 引用）。
- **`internal/privatecloud`**：20+ 服务端文件带 `//go:build !android`，客户端协议文件无构建标签、全平台可用。
- **`internal/serverui` 与 `cmd/cloudy-server`**：全量 `*_windows.go`（Windows 专属原生管理窗口；Linux/NAS 服务端通过无界面 `cmd/cloudyd` + 内置网页管理提供服务）。
- **`internal/automix` / `internal/onnx` / `internal/speech`**：`*_windows.go` + `*_unix.go`（`darwin || linux`，不包含 `android`/`ios`）。

## 4. 关键风险与阶段分工

1. **第一阶段已修复的两项历史跨平台代码缺陷**：
   - 已将 `internal/app/private_sync_round5_test.go` 中的 Windows DPAPI 专属测试拆分至 `private_sync_round5_windows_test.go`，保留其余 3 项跨平台通用测试；`GOOS=linux` 与 `GOOS=darwin` 下 `go vet ./internal/... ./scripts/... ./cmd/...` 均已恢复通过。
   - 已将 `PackageInfo` / `PackageSourceInfo` 从 `internal/privatecloud/packages.go`（`!android`）迁至跨平台 `packages_client.go`；`mobile/client` 在 `GOOS=android GOARCH=arm64 CGO_ENABLED=0` 下已恢复编译通过，且不引入 `sqlite`。
2. **Linux / macOS 桌面核心缺口（阶段 4 重点，阶段 1 已抽离 `SecretStore` 边界接口）**：
   - 补齐非 Windows 系统的安全凭据存储（Linux Secret Service / macOS Keychain 或显式会话模式）与凭据迁移。
   - 评估并实现 macOS AudioToolbox / Linux 补充解码方案，修复 `USERPROFILE` 下载目录回退缺陷。
   - 在 CI 中补齐 Linux/macOS 的非 UI 核心包 `go test` 执行，并完成真实系统播放与分发验证。
3. **Linux Server 独立验收（阶段 3 / L1）**：
   - `cmd/cloudyd` 与 `cmd/cloudyd-ctl` 无 `mygo` 依赖，已可纯 Go 交叉编译至 `linux/amd64` 与 `linux/arm64`，并已交付规范权限 `tar.gz`、`systemd`、`Dockerfile`/`Dockerfile.prebuilt`/Compose 与 NAS 手册，待补齐真实 Linux/Docker/NAS 持久化与实机验收。
4. **安全红线**：
   - 未通过资源限制、网络权限、崩溃与超时隔离验收前，非 Windows 端 LX 脚本运行保持关闭。
   - 不得擅自在私人云服务端增加远程脚本执行或媒体转发能力。
