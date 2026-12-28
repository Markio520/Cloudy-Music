# Cloudy Music 跨平台兼容性与风险矩阵

2026-12-26 更新 · [桌面架构与验证方法](desktop-first.md) · [开发总计划](../ROADMAP.md) · [进度台账](../progress.md)

当前路线是第四阶段 Android、第五阶段 Linux 和 macOS 桌面适配。按 12 月 26 日的授权，第五阶段已提前启动。iOS 和 iPadOS 不在本轮范围。Cloudy Server 单独部署、单独验收。

**Linux 与 macOS 已生成四个本地桌面候选，尚无目标系统运行记录。** Windows 主机上的跨平台单测、模拟器记录、交叉编译和解包检查分别列示。表中的「已实现」只说明有源码路径，「已编译」包含目标二进制检查，「已运行」须注明实际系统、架构及验证内容。

## 1. 平台与交付等级

**本批 `ready-20261227-053839`** 的源码、自动化、产出和实测逐目标分列在[本轮交接](../testing/readiness-20261226.md)。Windows x64、Android 双 ABI、两种 Linux 桌面与两种 macOS 桌面、Windows 及 Linux 独立服务端均未进行本轮成品运行或安装。系统能力按[下一轮实测清单](../testing/readiness-live-20261226.md)分机验证。平台入口仍为 Go + MyGo 桌面、原生 Android、独立 Cloudy Server，版本和协议标识保持不变。

### 历史平台记录 · R3 及其同期 Android

| 目标 | 构建和交付 | 自动化与运行证据 | 未覆盖 |
|---|---|---|---|
| Windows x64 | Go + MyGo 桌面主力平台，已有安装、便携及独立 Server 候选 | 当时在 Windows 上实跑播放器、隔离曲库和回环测试。同期文件打开、菜单导航、唤醒和拖放等 18 项定向竞态测试通过 | 实体双机、全套安装升级回滚和 24 小时长稳按各自批次记录 |
| Linux x64 · `linux/amd64` | R3，ELF64 x86-64，`.tar.gz`、`install.sh`、`.deb` | Windows 交叉编译、静态检查、归档检查通过 | 未在 Linux 安装、启动、出声或验证桌面集成 |
| Linux ARM64 · `linux/arm64` | R3，ELF64 AArch64，同类包 | 同上，单独核对 ARM64 可执行文件和 Debian 架构 | 未在 ARM64 机器运行，不能套用 x64 结果 |
| macOS Apple Silicon · `darwin/arm64` | R3，Mach-O arm64，`.app` 和 ZIP，最低 macOS 13.0。只有 Go 链接器 ad hoc 签名元数据，无开发者身份 | Windows 交叉编译、静态检查、归档检查通过 | 未在 macOS 安装、启动、出声，未验证 Gatekeeper 或系统控制 |
| macOS Intel · `darwin/amd64` | R3，Mach-O x86-64，`.app` 和 ZIP，最低 macOS 13.0。无 `LC_CODE_SIGNATURE` | 同上，单独核对 Intel 产物 | 未在 Intel Mac 运行，无签名、公证或首次启动结论 |
| Android | Kotlin + Jetpack Compose、AndroidX Media3 和 Go AAR，已有双 ABI 调试 APK | JVM 单测、Windows 宿主 Go 测试及 Android 15/API 35 x86_64 隔离模拟器操作。详见第 5 节 | 未完成实体手机、蓝牙、来电、真机扫码及厂商后台策略验收 |
| iOS / iPadOS | 未实施 | 无目标构建与运行证据 | Android 交付后另行评估 |

### R3 候选的可复查范围

- 主机为 Windows amd64，Go 1.27.5，`CGO_ENABLED=0`。使用 [构建和验包脚本](../../scripts/desktop/README.md) 顺序构建四目标。当前输入快照含 575 项，12:31:20 复核无变化。四个目标均通过 `go vet -p 1 ./internal/app ./internal/syncclient ./internal/player`。此前还分别构建了播放器和监听器测试程序，未在目标机执行这些测试程序。
- Linux 位于 `build/desktop/linux/quality-20261226-r3/linux-{amd64,arm64}/`，macOS 位于 `build/desktop/macos/quality-20261226-r3/darwin-{arm64,amd64}/`。六个归档的主程序均为 `0755`，资源为 `0644`。首轮发现 Windows 上 MyGo 生成的原始 Linux tar 和 deb 缺执行位，使用修正并复验的候选。首轮 macOS ZIP 条目日期异常，从 R2 起保留实际日期。
- `build/evidence/quality-20261226-r3/platform/` 的 `snapshot.sha256`、`snapshot-recheck.log`、`cross-vet.log`、`Verify-*.log`、`independent-inspection.log`、`packages.sha256` 和 `handoff.md` 分别记录输入、检查、包内容和哈希。每个架构目录另有 `SHA256SUMS.txt`。R3 是本地批次编号，应用版本仍为 1.0.0。
- 以下提到的首轮或主机测试日志相对 `build/evidence/quality-20261226/`。新旧候选保留各自记录，不能用早期图像或旧版运行结果代替 R3 实测。
- R2 的四架构交付保留在 `build/desktop/{linux,macos}/quality-20261226-r2/`，当时的输入、校验与签名记录见 `build/evidence/quality-20261226-r2/platform/`。R2 审查 `unixreview/brief.md` 记录了 Linux 登录隐藏且无托盘时的恢复入口缺失。R3 已修改对应启动逻辑，独立复核 R3 包时使用新目录，仍未进行 Linux 图形会话实测。
- Windows R2 的 8 个桌面测试分片合计 1,136 通过、66 条件跳过、0 失败。播放器和封面竞态测试通过，需外部素材目录的 `TestReproductionAudioEnd` 跳过。13 组实包用例包括首次导入、大库、账号、ADTS 回退与连续队列，均通过。见 `windows/r2-shards.log`、`windows/r2-race-player.log`、`windows/r2-tests.log` 和 `windows/r2-run.log`。这些结果仅属于 Windows 相应测试环境。

## 2. 桌面功能与系统边界

| 能力 | 共同行为或 Windows 基线 | Linux x64 / ARM64 | macOS Apple Silicon / Intel |
|---|---|---|---|
| 播放与输出 | 共享 Go 播放器、MyGo 音频输出。Windows 走 WASAPI，可选独占 | MyGo 先用 PulseAudio 简单接口，也可接提供 Pulse 服务的 PipeWire，再回退 ALSA 默认设备。无 Windows 独占模式 | MyGo Core Audio，有设备独占入口（hog mode）。共享输出、切换设备和独占恢复均待测 |
| 解码 | Go 已有 WAV、AIFF、FLAC、MP3、DSD 等解码器，Windows 的 AAC/M4A、WMA 等继续用 Media Foundation。独立模式的本地曲库仍接受 FLAC/WAV，并校验音质和时长（至少 16 位、44.1 kHz） | 可选系统 FFmpeg 补充解码，适用入口与限制见下文 | 同一补充解码逻辑，未引入独立播放器或改用 AudioToolbox |
| 打开、拖入、单实例 | [打开文件批次](../../internal/app/open_files.go) 与 [拖放](../../internal/app/drop.go) 共用读歌、插队逻辑。Windows 保留打开方式注册 | 包内 `.desktop` 含 `%U`、`audio/wav`、`audio/flac`，按实际安装路径注册。测试文件管理器、URI、拖放与第二实例 | Info.plist 登记 WAV/FLAC Viewer，测试 Finder 首次打开、多选、拖至 Dock、运行中再次打开与访问授权 |
| 路径与监听 | MyGo `PathUserData`、`PathCache`、`PathMusic`。Windows 用 `ReadDirectoryChangesW`，路径键忽略大小写 | 用户配置及缓存遵循 XDG，音乐目录读取 `user-dirs.dirs`。递归 inotify，过滤非音频，处理新子树、根目录失效与队列溢出 | 用户目录分别在 `~/Library/Application Support`、`~/Library/Caches`。MyGo 递归 FSEvents 提示不维护第二份全库快照，非音频变动也可能触发合并重扫 |
| 系统媒体控制 | Windows SMTC、任务栏缩略图和进度。MyGo NowPlaying 接收播放、暂停、上/下一首和定位，更新曲目、封面和进度 | MPRIS `org.mpris.MediaPlayer2` 依赖会话 D-Bus，控制入口不提供 Stop 或 OpenUri。需核对 GNOME、KDE、锁屏和媒体键 | `MPNowPlayingInfoCenter` 与 `MPRemoteCommandCenter`，需核对控制中心、耳机键和进度条 |
| 全局快捷键与菜单 | 自定义按键替换默认值，冲突时显示占用状态。录制期间释放快捷键。编辑文本时菜单让出 `CmdOrCtrl+←/→` | X11 可用 XGrabKey，Wayland 或无可用 X11 时依赖 GlobalShortcuts 门户和桌面授权。无法保证所有合成器均支持 | 全局注册走 Carbon `RegisterEventHotKey`。应用菜单有服务、隐藏、编辑、控制与窗口项，按 Command 习惯核验 |
| 托盘与关闭 | 关闭行为受“关闭时退出”设置约束。Windows 托盘保留专用弹层 | MyGo 使用 AppIndicator/StatusNotifierItem，需指示器库及支持它的面板。R3 在登录隐藏且未创建托盘时显示主窗，排除隔离配置及显式 `--hidden`。无托盘时关闭主窗会退出 | Dock、菜单栏或两者并存。仅菜单栏模式下可不出现在 Command-Tab，创建菜单栏图标失败则保留 Dock 恢复入口 |
| 休眠唤醒 | 就绪后挂起时保存会话快照。唤醒清除输出列表缓存及本地服务发现检查时间，已加载曲库时重新协调目录监听并重绘。保持原暂停状态 | MyGo 通过系统 D-Bus 的 logind `PrepareForSleep` 获取通知，需测无 logind 和设备热插拔 | MyGo 监听 NSWorkspace 睡眠与唤醒通知，需测合盖、蓝牙、耳机、外接屏和独占设备释放 |
| 歌词、窗口与外观 | 共用歌词、迷你窗、主题和图标入口。Win32 有任务栏避让、前台全屏检测等附加功能 | 非 Windows 对应辅助接口部分为空操作。需测 X11、Wayland 下置顶、焦点、穿透、缩放与多屏 | 同样没有 Win32 辅助行为。另有 `notch_darwin.go`，需测有无刘海、Retina、多屏、浅深色和全屏空间 |
| 系统凭据 | Windows DPAPI | Secret Service，详见第 3 节 | 登录钥匙串，详见第 3 节 |
| LX 脚本 | Windows x64 独立受限子进程，按既有专项单独验收 | [非 Windows 执行入口](../../internal/lxhost/process_other.go) 显式不支持。声明式来源与离线播放不依赖 LX | 同 Linux，未开放脚本执行 |

### 打开、编辑与唤醒的主机回归

1. 在窗口与播放器就绪前收到的路径先排队。最后一个通知到达后约 400 毫秒合并一批，慢批次读完才开始下一批，旧定时器不得抢先提交，退出时停止调度。拖入文件和目录最多取 2,000 首。普通队列有当前曲目时，插入后播放并保留后续队列。电台或空队列另按现有逻辑处理。
2. [菜单](../../internal/app/menu.go) 通过 `CmdOrCtrl+←/→` 切歌，[快捷键状态](../../internal/app/keys.go) 在文本编辑期间禁用这两项，避免夺走光标导航。未承诺非 Windows 能识别占用快捷键的进程。
3. [挂起和唤醒](../../internal/app/outputs.go) 不会擅自开始播放。Windows 上 `windows/r2-race-app.log` 含首次打开、过期定时器、慢读顺序、离开迷你窗、拖入保留队列、编辑焦点和暂停唤醒的定向回归。实际系统注册、硬件睡眠和跨实例传递仍须分平台实测。

### 补充解码的入口、成本及测试

- [固定程序选择](../../internal/player/other_unix.go) 只查 Linux 的 `/usr/bin` 及 macOS 的 `/opt/homebrew/bin`、`/usr/local/bin`。需要同一前缀下的 `ffmpeg`、`ffprobe` 和相应解码器。缺少工具时明确不支持，候选不附带这些程序。工具存在也不扩大独立模式本地 FLAC/WAV 准入，不绕过来源授权、试听时长或码率策略。
- [解码适配](../../internal/player/ffmpeg_unix.go) 将播放器已有的完整音频字节交给标准输入。固定 AAC、M4A（AAC/ALAC）和 WMA 的容器与编解码器白名单，仅允许 `cache,pipe`，禁用 MOV 外部引用，不将来源 URL、密钥或用户路径交给解码器。输出为原采样率双声道 float32。上限为同时四路、单路压缩输入 512 MiB、时长 24 小时，等待完整数据与探测合计 15 秒，阻塞读限时 15 秒。缓存占用临时磁盘，定位时重启解码。慢速下载、长文件和仅取片段的快速探测受限。
- `linux/ffmpeg-final-race.log` 记录 Windows 上以测试编译覆盖方式接入已校验的 FFmpeg 9.1，实际解码 AAC、M4A AAC 和 ALAC，验证定位、帧数、取消、关闭和音质门限。另有 `linux/ffmpeg-wma.log` 的 48 kHz 合成 WMA。Windows 的 `linux/watch-mygo-win-adapter.log` 仅验证 MyGo 监听适配层，未运行 Linux inotify 或 macOS FSEvents。

## 3. 安全存储、权限和依赖

- [设备和私人曲库登录](../../internal/app/cloud_cred_other.go) 共用 [桌面密钥环存储](../../internal/syncclient/secret_desktop.go)。密钥环保存随机标识对应的 32 字节密钥，设备与来源登录数据使用不同用途标识，以 AES-256-GCM 保护。设备文件 `cloud-device.protected` 以 `0600` 原子写入并回读。密钥环锁定、缺失或拒绝时返回错误，离线播放仍可用，不回退写明文。
- 只有缺少受保护文件时才尝试迁移旧 `cloud-device.json`。新记录验证成功后才能删除旧文件。若迁移失败，旧文件可能仍为历史明文，应保护原目录并在密钥环可用后复验。受保护记录损坏时不会恢复过期授权。清理本机凭据与服务端撤销设备分开验收。
- [Linux](../../internal/syncclient/secret_linux.go) 使用固定 `/usr/bin/secret-tool`、会话 D-Bus 和已解锁 Secret Service，写入值走标准输入。x64 与 ARM64 包的 ELF 解释器分别是 `/lib64/ld-linux-x86-64.so.2` 和 `/lib/ld-linux-aarch64.so.1`。桌面 UI 需要可用图形会话、GLib、GObject、GIO、GDK 3、GTK 3、Cairo 和 GdkPixbuf，Debian 包声明 `libgtk-3-0 | libgtk-3-0t64`。按需安装 PulseAudio 兼容服务、ALSA、指示器库 `libayatana-appindicator3`、桌面门户与密钥环工具。CGO 关闭不代表系统动态库可省略。
- [macOS](../../internal/syncclient/secret_darwin.go) 通过 Security.framework 的通用密码接口访问默认登录钥匙串。使用时可能需要操作系统授权，未接入 Apple 开发者账号或发布身份。文件、外接卷和受保护目录访问按用户授权范围检查。
- Windows 主机测试 `windows/credentials-test.log` 使用内存测试密钥环，覆盖并发首次写入、迁移、重新打开、失败保留旧记录、断开后不恢复旧授权；另测 Windows DPAPI。Linux/macOS 的 [应用测试夹具](../../internal/app/cloud_cred_native_test.go) 也使用临时密钥环，隔离配置禁止直接触及真实登录密钥环。**这些测试没有验证真实 Secret Service、Keychain 或用户授权提示。**

## 4. 分发与逐项实机待测

所有目标均使用隔离配置、合成音频和回环测试服务。Linux x64、Linux ARM64、macOS Apple Silicon、macOS Intel 各自填写系统版本、桌面环境、安装来源、包摘要、设备、操作、通过或失败原因及证据路径。

| 场景 | 各目标实机验收内容 |
|---|---|
| 安装和升级 | Linux 分别测用户级 `sh install.sh` 配套 tar、Debian 包、启动器图标、更新与卸载保留数据。macOS 从 ZIP 解压保留执行位，测首次启动、系统安全提示和替换安装。没有 DMG、Developer ID 签名或公证，不能绕开系统提示宣称可发布 |
| 本地与离线 | 断网冷启、空库、文件选择、整目录拖入、同名不同大小写、中文和特殊字符路径、增量扫描、目录重命名与移除、监听失效后恢复。Linux 分测 XDG 自定义目录和 inotify 配额不足，macOS 分测区分和不区分大小写的卷 |
| 播放与控制 | WAV/FLAC 首帧、快切、暂停、定位、自然结束、队列顺序、恢复位置、无封面和大图；授权来源分测系统解码工具齐备和缺失。实听内置、USB 与蓝牙设备，验证切换、拔出和睡眠恢复。无输出时 MyGo 可能继续静音计时，不能以时间轴前进判定出声。逐项检查 MPRIS 或控制中心状态与设备按钮 |
| 桌面交互 | 多选打开、慢批次、二次启动、输入框和快捷键冲突、托盘缺失、关闭恢复、迷你窗、桌面歌词、多屏缩放及主题切换。Linux 分开记录 X11/Wayland、登录隐藏时缺指示器库、指示器库存在但无面板宿主、显式后台启动及 Alt/F10 菜单；macOS 另测 Dock、菜单栏与 Retina |
| 私人云与凭据 | 用合成账号、临时系统用户和测试密钥环检查首次配对、锁定与拒绝、迁移失败、离线重启、撤权和重新连接。双机或真机接续另记，禁止使用真实用户登录数据 |
| 长稳 | 每架构分别核对工作集、私有提交、CPU、句柄、子进程、缓存增长、退后台及退出回收。短测与 24 小时验收分开报告 |

## 5. Android 与服务端边界

- Android 正式工程在 [mobile/android](../../mobile/android/)，采用 Kotlin + Jetpack Compose（Material 3）、AndroidX Media3 ExoPlayer / MediaLibraryService 和 [Go 共享核心](../../mobile/core/)。JNI 以 `c-shared` 生成 `libcloudycore.so` 并打入 AAR。调试 APK 含 `arm64-v8a` 与 `x86_64`，正式配置限 `arm64-v8a`。当前 minSdk 28，compileSdk/targetSdk 35，应用标识沿用 `com.markio520.cloudymusic`。旧 Gio 原型不代表当前 Android 客户端。
- 使用 MediaStore 与 SAF、本地 SQLite、Android Keystore 和媒体播放前台服务。API 33 起读取媒体库需 `READ_MEDIA_AUDIO`，旧版读外部存储权限截止 API 32；按功能核验文件选择授权、通知、扫码相机和悬浮歌词权限。蓝牙、来电、后台回收、厂商电源策略与硬件密钥保护留待真机。
- `android/final-verify.log` 与 `android/resumed-real-apk.log` 的调试包摘要一致（`ec99d346…e37a6f80`），两个 ABI 的 APK/AAR 内原生库分别一致。隔离 Android 15 x86_64 模拟器使用 128 首合成 WAV，核验曲库、搜索、队列、暂停位置、系统媒体会话与界面反馈。没有实体音频输出，不能据此评估听感。该批 JVM 测试 app 531、cloudycore 12，失败和跳过均为 0，见 `android/polish-totals.log`。详见 [Android 构建与验收](../mobile/android.md)。
- Linux Server 已有独立 amd64/arm64 包、systemd、Docker 和 NAS 路径，L1 按服务器专项核对持久化、恢复和网络。Windows 原生管理器与跨平台桌面播放器分开交付。服务端不增加脚本执行、媒体转发或网页播放。

## 6. 历史记录索引

- 2026-12-21 第三阶段本地验收（由 `06888e0` 演进）已记录 Windows `phase3-candidate-20261221-01`、8 分片 936 通过与 63 跳过、56 个非 app 包、实包欢迎导入、双用户四配置、Tunnel、30 秒压力和浏览器 6 档视口。原测试条件、100 MB 服务端预算与保留项见 [第三阶段性能报告](../testing/phase-3-performance.md) 及 [进度台账](../progress.md)。此处不重判历史验收。
- 第一阶段已将 Windows DPAPI 专项测试拆到 `private_sync_round5_windows_test.go`，并将 `PackageInfo`、`PackageSourceInfo` 移至 `internal/privatecloud/packages_client.go`，恢复了当时 Linux/macOS 检查及 Android 共享客户端归档构建。历史的 Android Go 归档、Gio 依赖与 Java 播放骨架只代表当时的进度。
