# Cloudy Music 桌面架构与共享核心

2026-12-27 更新 · [共享核心架构](shared-core.md) · [平台矩阵和实机清单](platform-matrix.md) · [开发总计划](../ROADMAP.md)

Windows、Linux、macOS 共用 Go 业务核心和 MyGo 桌面界面。第四阶段 Android 已采用 Kotlin + Jetpack Compose、AndroidX Media3 和 Go AAR，此前做过隔离模拟器验证，本批只做离屏和自动化。按 2026-12-26 授权，第五阶段 Linux 与 macOS 适配已启动。iOS、iPadOS 暂缓。[产品边界](../product-scope.md) 保持不变，播放器可完全离线使用，Cloudy Server 可选并独立部署，网页只用于管理。

当系统没有提供托盘，Windows 和 Linux 登录启动会显示主窗口，明确要求后台启动的命令除外。关闭行为与设置说明按本次会话的实际托盘状态显示。macOS 以菜单栏或程序坞作为返回路径。Linux 和 macOS 通过系统选择输出设备。桌面共享界面的主机离屏结果不能证明上述系统集成在目标平台可用。

## 一、桌面候选怎么使用

Windows x64 验收沿用[既有指南](../testing/acceptance.md)。Linux 和 macOS 的当前桌面批次为 `polish-20261227-112042`。四个架构都已在 Windows 主机交叉构建，读取过二进制架构、包内资源和执行位，尚未在目标系统启动、播放或安装。**验包通过只说明交付文件符合检查项。**

| 目标 | 候选目录（相对仓库根） | 首次体验 |
|---|---|---|
| Linux x64 | `build/desktop/linux/polish-20261227-112042/linux-amd64/` | 选择 `linux-amd64.tar.gz` 结尾的包或 `_amd64.deb` |
| Linux ARM64 | `build/desktop/linux/polish-20261227-112042/linux-arm64/` | 选择 `linux-arm64.tar.gz` 结尾的包或 `_arm64.deb` |
| macOS Apple Silicon | `build/desktop/macos/polish-20261227-112042/darwin-arm64/` | 使用 `cloudy-music-1.0.0-darwin-arm64.zip` |
| macOS Intel | `build/desktop/macos/polish-20261227-112042/darwin-amd64/` | 使用 `cloudy-music-1.0.0-darwin-amd64.zip` |

1. 对照架构目录的 `SHA256SUMS.txt` 核对文件。Linux 可解压对应 tar 后运行 `./cloudy-music`；需要在用户目录安装时，将 tar 与同目录的 `install.sh` 放在一起运行 `sh install.sh`。Debian 包是另一种安装方式。用户级安装需要可写的 HOME，会替换 `~/.local/cloudy-music.app`，请用隔离账号。将 `XDG_DATA_HOME` 留空或设为绝对路径，菜单项由安装器改写后注册。两种安装使用同一桌面项标识，不要混装或手动复制未改写的 `.desktop`。
2. macOS 要求 13.0 或更高版本，优先传输 ZIP，解压得到 `Cloudy Music.app`，避免直接跨文件系统复制时丢失执行位。新候选的 Apple Silicon 程序只有 Go 链接器产生的临时签名元数据，Intel 程序无签名。没有 Developer ID 签名、公证或 DMG。若系统拦截启动，记录原因，保留系统安全策略。
3. 先用全新隔离配置离线打开合成 WAV、FLAC，验证队列、暂停、定位和自然结束。再验证已授权来源与私人云，分别记录输出设备、音频格式、冷暖启动、恢复和退出回收。不要用真实私人曲库验证删除、重命名或迁移。

构建方法见 [scripts/desktop](../../scripts/desktop/README.md)。当前冻结范围与归档记录见[本轮交接](../testing/polish-20261227.md)。目录扫描、拖入与文件管理器打开共用取消机制，退出会使未完成的批次失效。底层已提交的系统读取或排序仍需先返回。Windows 固定异步通知请求及缓冲区直到完成或取消排空，macOS 释放无效订阅，Linux 不接受远程主机的 file URI。

以下保留历史归属。R3 的输入清单、各架构构建及独立验包、`internal/app`、`internal/player` 和 `internal/syncclient` 交叉静态检查、六个包的摘要集中在 `build/evidence/quality-20261226-r3/platform/`。版本号、应用标识和正式图标源保持原样。旧批次 `quality-20261226-r2` 的包与证据仍在对应 R2 目录，保留作回归对照。

## 二、共享逻辑和平台代码怎么分

| 层次 | 已有实现 | 后续修改边界 |
|---|---|---|
| MyGo 桌面界面 | `internal/app` 的页面、拖放、焦点、菜单和多窗口 | 收集操作、提交任务并展示结果。耗时文件处理在工作协程执行，回调通过窗口调度返回主线程 |
| 共享 Go 规则 | `internal/model`、`library`、`local`、`lyrics`、`songmatch`、`playlistimport`、`history`、`recommend`、`syncclient` | 曲目标识、排序、标签、歌词定位、历史统计、推荐和同步逻辑可脱离桌面窗口测试。新规则优先放回已有包 |
| 桌面播放与系统适配 | `internal/player`、MyGo 音频、各平台目录监听与凭据后端 | 播放器使用主线程状态和后台解码。按真实平台差异实现小接口，非目标平台明确降级。Android 的播放生命周期由 Media3 管理 |
| 可选服务 | `internal/privatecloud`、`cmd/cloudyd`、独立管理工具 | 管理成员、设备、元数据同步和备份。设备本地路径、登录凭据和临时播放地址不跨端共享，不增加远程脚本执行、网页听歌或媒体转发 |

### 已落地的例子：歌单排序

把歌单 A、B、C、D 中的 B、D 一起拖到末尾时，[桌面层](../../internal/app/playlist_order.go) 先判断当前是否显示完整、可编辑且按原顺序排列的歌单，再交给 [library.MoveIDs 和 ReorderTracks](../../internal/library/order.go)。共享规则保留两组条目的相对顺序，得到 A、C、B、D。桌面层负责保存和刷新，当前播放队列不因歌单拖拽重排。保留[无窗口单测](../../internal/library/order_test.go)与[桌面拖拽回归](../../internal/app/playlist_order_test.go)。

同一包还提供重名判断和候选去重。私人 FM 使用 [recommend.FMState](../../internal/recommend/fm.go)，界面仍持有异步任务和操作反馈。播放队列按[完整曲目标识](../../internal/player/queue.go)处理不同来源、本地路径和节目，不能仅凭数字 ID 合并。同一批改动优先锁定旧行为，再迁移单一规则并复验调用方，不顺带改库表或同步标识。

## 三、桌面接入点和验收方法

### 打开文件、扫描与目录变化

- [应用入口](../../internal/app/app.go) 使用 `Cloudy Music` 作为用户数据和单实例技术名称，展示品牌仍为 Cloudy。首个窗口创建前注册 `OnOpenFile`。[打开文件通知](../../internal/app/open_files.go) 在窗口与播放器都就绪后按 400 毫秒静默间隔成批读取，保持顺序，退出时取消待发的通知。系统文件关联和窗口[拖放](../../internal/app/drop.go) 共用读歌与插队行为，测试须同时覆盖冷启动、已运行实例、迷你窗和慢目录。
- 下载目录优先取 MyGo 音乐文件夹，失败后依次回退到 `os.UserHomeDir()` 和当前目录，再附加 `Cloudy Music Downloads`。Windows 的路径键折叠大小写，Linux 和 macOS 保留大小写。测试要覆盖自定义 XDG、同名文件、中文和大小写敏感卷。
- [曲库](../../internal/app/local_library.go) 在工作协程为缺失目录登记监听，按扫描代次丢弃已取消任务，不在 UI 主线程遍历全库。Windows 原有目录通知继续使用。[Linux](../../internal/app/watch_linux.go) 递归登记 inotify，[macOS](../../internal/app/watch_darwin.go) 通过 MyGo 订阅 FSEvents 的目录变化提示。通知均交给现有防抖重扫流程。移动、重命名、失去权限、父目录丢失和重新挂载要分别测试。

### 播放、快捷键与恢复

- 独立模式的本地文件入口保留 FLAC、WAV 无损限制，实际打开还要通过采样率、位深等检查。Linux、macOS 可选 FFmpeg/FFprobe 仅补充已有策略允许的 AAC/M4A/WMA 路径。只输入已取得的完整字节，固定程序位置与协议，原采样率双声道 float32 输出。工具缺失或解码失败时明确返回失败。详见[格式、资源上限和目标依赖](platform-matrix.md)。
- 常用菜单使用 `CmdOrCtrl`，设置为 `CmdOrCtrl+,`，新建歌单为 `CmdOrCtrl+N`，正在播放为 `CmdOrCtrl+L`。上一首与下一首的组合方向键在编辑文本时让给输入框。全局按键独立注册，需测占用冲突、录制期间暂停和恢复。Linux 的 X11 与 Wayland 分开记录。macOS 另测应用菜单、Dock、菜单栏和媒体控制中心。
- Windows 走 WASAPI 和 SMTC。Linux 走 PulseAudio 兼容接口或 ALSA，系统媒体控制走 MPRIS。输出失败时系统可能用静音设备继续计时，须核对“没有可用的输出设备”提示和实际出声。macOS 走 Core Audio 和系统 Now Playing，菜单栏图标不可用时保留 Dock 入口。关闭、隐藏、切换输出与独占设备释放按系统分别验。
- R3 调整了 Linux 登录启动行为。选择登录后隐藏、但应用没能创建托盘时，主窗口会重新显示；显式传入 `--hidden` 或处于隔离配置时不触发这一回退。没有托盘对象时关闭主窗会退出。若托盘对象创建成功但面板不显示图标，仍须实测如何唤回。隐藏标题栏时可以尝试 Alt 或 F10 展开菜单。
- 挂起时保存已恢复的会话，唤醒时[刷新设备和本地服务发现状态](../../internal/app/outputs.go)，重新协调已加载曲库的监听，保持原暂停状态。Windows 主机上的相关定向检查见 `build/evidence/quality-20261226/windows/r2-race-app.log`。没有用模拟回调替代真实系统睡眠、切换音频设备、合盖或蓝牙验收。

### 登录与可选服务

Windows 沿用 DPAPI。Linux 通过 Secret Service 与 `/usr/bin/secret-tool`、macOS 通过 Security.framework 的登录钥匙串保存随机密钥。[共享存储](../../internal/syncclient/secret_desktop.go) 加密设备和私人曲库登录记录，迁移时先验证新文件再清理旧文件。密钥环不可用时报告错误，离线播放不依赖登录。Windows 上的内存测试密钥环验证了迁移、失败保留与并发首次写入。目标机仍须验证锁定、拒绝授权、重新解锁、迁移与撤权，禁止拿真实凭据做回归。

[LX 脚本](../sources/lx-prototype.md) 的独立进程隔离单独验收。Windows x64 保留既有受限范围，Linux、macOS [明确不支持](../../internal/lxhost/process_other.go)，Android 不执行桌面脚本。Linux Server 的 systemd、Docker、NAS 部署按 L1 单独验收，服务器包不能证明同架构桌面播放器可用。

## 四、Android 的共享边界

[Android 客户端](../mobile/android.md) 由 Kotlin + Jetpack Compose（Material 3）负责界面，AndroidX Media3 的 ExoPlayer 与 MediaLibraryService 负责播放、后台通知和媒体会话。[mobile/core](../../mobile/core/) 通过 JNI 将 Go 共享逻辑编为 `libcloudycore.so` 并封装进 AAR。调试包覆盖 `arm64-v8a` 和 `x86_64`，正式构建配置限 `arm64-v8a`。本机曲库使用 MediaStore、SAF 与 SQLite，设备凭据由 Android Keystore 保护。

Android 15 x86_64 隔离模拟器已操作本地曲库、搜索、队列、暂停跳转和系统媒体会话。测试设备没有实体音频输出。真机首次安装与升级、扫码、锁屏、音频焦点、耳机和来电、后台回收、跨设备离线冲突与恢复仍分项验收。Android 模拟器证据见 `build/evidence/quality-20261226/android/`，不能移作 Linux 或 macOS 播放证据。

## 五、2026-12-21 历史基线

以下保留第一阶段架构讨论所引用的旧证据。主线从 `9f203f5` 到 `dab209d` 的 12 个提交覆盖私人云恢复、歌单同步、搜索范围、队列、私人 FM、推荐、下载索引及空闲刷新。该段历史中的移动模块只补了间接依赖。

| 已有证据 | 还缺什么 |
|---|---|
| Windows x64 测试批次 `v1.0.1-opt-server` 的源码归档与当时核对的 1,129 个受版本控制文件逐一相符。构建副本为 `ecd2027` | 批次名与程序版本不同。该包未签名，安装器仅做了解包核验，需补全新安装、覆盖、卸载和数据保留验证 |
| 该批次播放器 8 个分片共 924 项通过、63 项跳过、0 项失败。另有 13 次实包测试通过 | 跳过项按平台、夹具和实包条件逐项归类。回环测试与短时资源采样不能替代双机、真实网络和长时间运行 |
| [工作流](../../.github/workflows/test.yml) 已列出 Linux、macOS 的 amd64 与 arm64 交叉构建 | 在当前基线上复核构建，再按系统、架构、安装包记录实际运行结果。桌面播放器与 Linux Server 分开验收 |

本地证据位于 `build/release/delivery-2026-12-21-v1.0.1-opt-server/` 下的 `BUILD-INFO.txt`、`Evidence/source.zip`、`Evidence/final-full.log` 和 `Evidence/final-acceptance.log`。以上引用该历史批次的测试，后续版本使用各自的验收记录。
