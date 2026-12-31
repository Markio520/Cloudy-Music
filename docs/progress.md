# Cloudy 进度与验收台账

快照日期 2026-12-31 · [文档导航](README.md) · [产品形态](product-scope.md) · [开发总计划](ROADMAP.md)

## 2026-12-30 至 31 日 · 三批工程与性能专项优化（桌面渲染、SQLite 大库、私人云预算与 CI 补齐）

- 基于 `865a89a`（含 12-30～31 已合入的安卓精修、`serverui`/网页后台设备重命名、Windows 圆形柔光窗控按钮）及当前未提交工作树（含本轮第一、二批桌面/安卓状态与渲染优化及第三批专项优化），在 Windows x64、Go 1.27.5 隔离环境下完成验证；未执行 `git commit`、`git push`、发布或操作生产私人云，未改动 `D:\Cloudy-Sources`、SQLite 业务表结构、同步协议与品牌/版本号。
- **第一、二批（工作树既有优化）**：统一桌面窗口控制按钮、歌词动效/全屏/主界面细节及安卓组件、数据库、播放/状态管理与回归测试（`Section3And4OptimizationTest`、`StateAndPlayerOptimizationTest` 等）。
- **第三批（本轮完成与验证）**：
  - **Windows 桌面渲染与退出清理**：在 `internal/lyrics/motion` 抽离单帧共享 `FrameContext` 消除每行重复二分查找，`lyric_motion.go` 增加非 `Pair` 样式视口行裁剪与边缘虚化降采样（最坏 `7×12` 降至 `4×4`）；`lyric_sweep.go`、`ui_barglass.go`、`backdrop*.go` 统一 `sync.OnceValue` + `NewValues()` 预绑定着色器 uniform 零分配；`artwork.go` 复解析 `still`/配置、提色后即时释放 `img` 引用避免双倍 4K 像素峰值，并用单一合并定时器替代逐图 `time.AfterFunc`；`app.go`/`ui_zoom.go` 补齐 `cleanupOnQuit` 定时器停止与退出期 `cancelPending()`，新增 `cleanup_quit_test.go`。
  - **`syncclient` 与 `library` 大库 SQLite 优化**：`syncclient/replica.go` 将 `CommitPlan` 的 `Blocked` 清理降至 O(N+M)，`Apply("remove")` / `Capture` / `MergePlaylistSongs` 改为 map 索引，未变更歌单跳过重写并复用 `tx.Prepare`；`independent_store.go` 消除同步提交后二次全库解码并缓存冲突副本（切歌 `"play"` 不再查库）；`library/store.go` 的 `ReorderPlaylist` 改用 `tx.Prepare`，`RelinkTrack` 优先按 `track_key` 检索并在存在历史无键行时回退全表扫描；新增 `perf_opt_test.go`、`store_opt_test.go`、`independent_store_opt_test.go`（800 曲目 + 802 条阻塞记录清理实测 ~11 ms）。
  - **私人云 100 MB 预算加固与 ServerUI 响应性**：`admitSync` 增加并发预读槽位门控、解码后立即置 `r.Body = http.NoBody` 并去除下游重复 `MaxBytesReader`；`readStateFingerprint` 改为流式 `sha256.New()` 逐行哈希并覆盖 `device_names`；`/healthz` 在热备持写锁期间通过原子 `backupActive` 走轻量存活通道；定时热备与不可信恢复校验分离；为 `faultLog.last`、`adminServer.submitted` 封顶，补齐 `ReadHeaderTimeout`（5s）、节流 `maybeReleaseMem`（5s）、`handleUpload` 复用 `pkgCache`；`cloudyd` 与 `cloudyd-ctl` 补齐 `-rename-device` / `-device-name`；`internal/serverui` 将网卡枚举移至后台 goroutine 异步刷新；新增 `hardening_test.go`、`cmd/cloudyd/main_test.go`、`cmd/cloudyd-ctl/main_test.go`、`lan_async_windows_test.go`。
  - **CI、脚本与目录卫生**：`.github/workflows/test.yml` 补齐 `go tool mygo vet .`、根包 `.`、Linux `-race` 服务端/同步单测与 `mobile-go` 检查；`scripts/mobile/launch-emulator.ps1` 对齐 `launch-emulator.bat` 自动发现/安装最新 Debug APK 与启动逻辑；核验根目录未跟踪的 `cloudy-android-refine-20261231.zip` 内补丁与 `git diff 4d063c4..c8a92e8` SHA-256 完全一致，已移至 `build/temp/cloudy-android-refine-20261231.zip` 留存。
- **本轮验证结果**：
  - `gofmt -l main.go cmd internal scripts` 及 `mobile`（`core`、`client`、`tools`）：均为空（0 项未格式化）。
  - `go vet ./internal/... ./cmd/... ./scripts/...`、`go tool mygo vet .`、`mobile` 下 `go vet ./core ./client ./tools/...`：全部通过。
  - 核心/服务端/歌词/命令与脚本单测（22 个包，含 `internal/privatecloud`、`internal/serverui`、`internal/syncclient`、`internal/library`、`internal/lyrics/...`、`cmd/...`、`scripts/...`）与 `mobile` 单测（`./core ./client ./tools/...`）：全部通过，0 失败。
  - Windows 桌面 8 分片全量回归（`go run ./scripts/testshard`）：共 1,274 通过、70 跳过（环境/图集门控用例）、0 失败。
  - 跨平台检查：`GOOS=linux GOARCH=amd64` 与 `GOOS=darwin GOARCH=arm64` 下 `go build ./...` 与 `go vet ./...` 全部通过。
  - UI 快照同步：已运行 `scripts/server/sync-ui-shots.ps1` 更新 `build/evidence/latest-ui/` 下 `manager` 与 `web-admin`（16 张）快照并清理过期旧图。
- **受限与尚未验证项**：Windows 本机未安装 `gcc`/`clang`，无法在宿主机执行 `go test -race`（已接入 GitHub Actions `ubuntu-latest` CI）；Linux/macOS 目标机运行、Android 真机/模拟器本轮合入实测、真实多物理机私人云与长期稳定性尚未实测。

## 2026-12-29 · 私人云配对修复与多端界面

- 基于 `4ea4f06` 和既有未提交工作树，在 Windows x64、Go 1.27.5、JDK 17、Android API 35 下验证。记录位于 `build/tests/pairing-1229/`，交付包位于 `build/release/pairing-20261229/`。未提交、推送、发布或操作生产服务。
- Android 旧 Release 在只读 x86_64 模拟器中使用合成成员、空曲库与回环 Cloudy Server，确认首次合并后及重启时重复触发 ClassCastException。旧包映射定位到 CloudSyncHost.kt 原 443 行。将备份导出状态和文件选择器独立于同步任务与预览的条件组合。旧包再现崩溃后保留数据覆盖安装，离线启动成功，随后用本次 Windows 服务端完成另一成员的六位码配对、首次合并和冷启动。见 `old-crash.txt`、`crash-comparison.txt`、`upgrade.log`、`final-upgrade-offline.png`、`final-sync.png`、`final-merged.png`、`final-cold-start.png`。未实测 ARM64 手机、真实局域网扫码和跨物理机。
- 统一 Android 操作菜单、歌曲动作、筛选等贴底，确认与编辑对话框居中。调整账号卡片、地址和六位码顺序，移除单独粘贴按钮，保留系统粘贴和完整邀请链接。首次预览折叠可选范围并保留选择。首轮 1,105 项中窄屏大字 1 项失败，改为自适应换行。最终应用 1,106 项、共享库 12 项通过，无跳过，Lint 0 错误、18 警告。Go 移动端测试与 vet 通过。签名与旧版一致，APK 内容与安装摘要一致，完成 ELF、zipalign 16 KB 检查。详见 `full1.log`、`full3.log`、`final-app-results/`、`final-core-results/`、`release3.log`、`zipalign.log`、`mobile-go.log`。
- Windows 播放器、独立管理器与网页后台按连接类型展示地址、配对码或指纹说明。管理器拆分手动创建和邀请，新增普通成员按昵称二次确认删除。仅针对当前数据库，不移除历史备份和本地文件。回环服务覆盖管理员保护、确认错误、事务回滚、授权和邀请清理、其他成员隔离及网页确认。Go vet、MyGo vet、服务端测试、桌面私人云专项通过。已按脚本更新管理器和网页快照，见 `build/evidence/latest-ui/`、`ui-sync.log`、`go-core.log`、`desktop-cloud.log`。
- Windows 桌面八分片共 1,268 通过、70 跳过、1 失败。跳过项含未启用的图集及特定环境用例，逐项见 `shards.log`。唯一失败 TestMotionInkWithoutShader 在独立 HEAD 归档与当前工作树复测得到相同的三组像素差异，见 `lyrics-head.log` 与 `lyrics-single.log`。未调整歌词实现或对比阈值。Windows 未签名候选通过安装器载荷、便携包和 26 项摘要校验，未执行安装或真实用户数据迁移，详见 `windows.log`、`hashes.log`。

## 2026-12-29 · 第四阶段 Android 客户端整改

从 `main@4ea4f06` 开始，本地工作树未提交。沿用现有包名、版本、签名配置和 Go 核心。验证环境为 Windows、D 盘 Android 环境、JDK 17、API 35 Robolectric 与 CloudyPreview x86_64 模拟器。本轮测试输出位于 `build/tests/android-20261229/`，不随仓库分发。

- 第一批恢复主页面五槽底栏，二级页保留独立迷你条。播放页拆分进度和播控，接入缓冲进度、FM 反馈、歌词定位和三种舞台动效。首轮 1,018 项中 5 项失败、6 项跳过，涉及两项播控断言、大字底栏、明亮场景译文和歌词负偏移。模拟器保留原数据覆盖安装，冷启动后点击底栏唱片、切换三种舞台并返回，截图见 `first-home.png` 和 `b1-stage-1.png` 至 `b1-stage-3.png`。

  - 复测逐项修复全部 5 项失败，亮封面柔光跟唱和余韵当前行译文相对紧邻背景的对比度均为 3.40，未达到 4.5。6 项跳过源于未配置回环桥，自源码编译后已在 `b1d-results` 补测通过。最终两组专项 10 项全过，Lint 0 错误、16 警告。首轮包 `build/release/refine-20261229-b1/android/` 通过 v2 签名及 8 个库 16 KB 校验，仅作过程记录。随后按负责人要求恢复进度条与三键同排，扩展功能回到「更多」。

- 第二批新增 Media3 分段缓存和容量控制、直链重解析、按点击顺序插队、随机顺序预览、末曲渐弱以及专辑标签和车载映射。数据库从 v3 到 v4 追加五列，保留原记录。按反馈恢复紧凑播控，撤下无歌词界面的搜索和导入按钮。首轮 352 项中 1 项因合成曲目时间戳不同失败，固定输入时间。删除舞台回调后修正一处位置参数，复测 59 项全过，Lint 0 错误、16 警告。见 `b2a-results/`、`b2c-results/`、`b2-clean.png`。第二批调试包 `build/release/refine-20261229-b2/android/` 在模拟器覆盖安装，v2 签名及 8 个库 16 KB 检查通过。
  - [Google Maven 发布索引](https://dl.google.com/dl/android/maven2/androidx/media3/group-index.xml)和本机 Media3 1.5.1 缓存均无 decoder-ffmpeg 成品。没有引入未核验的第三方二进制。ALAC、APE、WMA 仍依赖现有系统和容器支持，未取得带扩展的 APK 体积或对齐数据。

- 第三批接通授权 MP3、FLAC 标签与封面编辑、扫描丢失记录认回、扫描排除、旁挂歌词、下载封面转换、主动联网匹配、M3U8 跳过统计和本地备份治理。应用专项 432 项中 3 项失败，修正数据库查询列名和单轨 CUE 判定后复测 91 项全过。Lint 0 错误、16 警告。共享库 12 项通过。Go 1.27.5 在 `internal/download`、`internal/lyrics/...` 和移动端 `./core ./client ./tools/...` 通过 vet 和非缓存测试，cloudbridge 无独立用例。详见 `b3-go.log`、`b3a-results/`、`b3b-results/`。KRC、QRC 只验证了明文格式。移位认回限同类来源、唯一可信的扫描缺失记录，不自动合并主动移除或有歧义的歌曲。
- 第四批统一图标、浅色层次、三档材质、顶栏和弹层，调整私人云、设置、歌词管理、音效、统计、导入、我的和小组件。修正一处曲库条件分支后，433 项中 5 项失败，涉及对比度、头像和云状态点击区、查重页大字布局。复测 64 项全过，Lint 0 错误、16 警告。见 `b4b-results/`、`b4c-results/`。过程包 `build/release/refine-20261229-b4/android/` 通过签名与对齐检查，当时模拟器离线，未安装此过程包。
- 第五批完成系统文件过滤、悬浮歌词授权和通知锁定检查、外部音频副本治理、二级页状态保持与预测性返回，以及首页、曲库、歌单、最近播放、搜索、下载和音源操作。修正编译期间尚未接入的链接校验函数。1,105 项中 20 项失败，主要是刷新容器内曲库切换未更新。改为内联容器，修复搜索建议，区分顶栏和行菜单，补齐下载多选状态检查。复测 82 项全过，详见 `b5b-results/`、`b5c-results/`。

### 12 月 29 日最终验证

- 应用 1,105 项及共享库 12 项全部通过，无跳过。覆盖隔离 SQLite、合成文件、回环缓存、双客户端互通和 API 35 界面。Lint 0 错误、18 警告，含 API 版本属性、清单声明、Media3 服务导出、存储容量提示等。详见 `b5full.log`、`b5full-results/` 及 `b5full-lint.txt`。亮底全屏动态译文紧邻对比度 3.59，经典展开态 1.45，仍有可读性改进空间。
- 在单独完成测试后执行两次 `scripts/mobile/build-android.ps1 -Offline -SkipTests`，正式包另加 `-Release`。归档于 `build/release/refine-20261229-final/android/`，含 APK、AAR、mapping 和 `SHA256SUMS.txt`，4 项摘要均已复核。Debug 为双 ABI、86,475,223 字节，Release 仅 arm64-v8a、18,625,724 字节（17.76 MiB）。两包通过 APK v2 签名和 zipalign 16 KB 检查，含 AAR 分别核验 10、6 个 64 位 ELF。构建记录为 `refine-20261229-final-debug.log` 和 `refine-20261229-final-release.log`。
- 桌面启动脚本已指向最终 Debug。CloudyPreview API 35 保留原数据覆盖安装并冷启动，设备上 APK 的 SHA-256 与归档一致。实测音乐库切换、底栏打开播放页、无歌词仅提示、进度与三键同排。系统查询普通 text/plain TXT 无匹配，text/plain M3U8 命中 Cloudy。见 `final-install.log`、`final-home.png`、`final-songs.png`、`final-albums.png`、`final-player.png`。未验证 ARM64 真机、真实蓝牙与车载、厂商桌面、SAF 授权原件写入、真实网络切换及耗电。未发布或推送。

## 2026-12-28 · R8 审计返修与双端歌词动效

[本轮报告](testing/lyrics-20261228.md) · [时序契约](architecture/lyric-motion.md) · [追加实测清单](testing/lyrics-live-20261228.md)

- 从 `main@509762e` 接续，改动未提交。独立审计的四个问题先复现、后修复，再由另一人复查，复查找出的 7 处缺陷也已修好。
- Android 与桌面常规播放页新增六种可选歌词动效，共用一份时序样本，各自原生绘制。默认仍为经典，旧偏好不变。
- 第二轮：Android 亮封面译文比原来清楚，但 4.5 基本未达到，方案待定；桌面移除重复歌曲改为只移除选中那一份。
- 自动化：桌面分片 1318 项中 6 项失败（5 项桥接在基线同样失败，1 项限时用例高负载下超时、单独重跑通过），Android 单测 975 项无失败，Lint 无错误，桌面五个目标交叉编译通过。
- 未完成：Android 安装包与原生库未重建（无 NDK）；全部平台未实测。

## 2026-12-27 至 28 日 · 产品体验精修与离线复核

[本轮交接与平台状态](testing/polish-20261227.md) · [用户流程](testing/polish-flows-20261227.md) · [视觉复核](testing/polish-visual-20261227.md) · [性能](testing/polish-performance-20261227.md) · [问题台账](testing/polish-issues-20261227.md) · [实测清单](testing/polish-live-20261227.md)

- 从 `main@ea3d92d` 和 `ready-20261227-053839` 的有效工作树接续。开工前备份公开输入 1,722 项，保留历史修改、证据和包。当前批次 `polish-20261227-112042`，本机从 `build/release/polish-20261227-112042-r8/index.html` 进入。
- Windows 宿主使用隔离 Go、临时 SQLite、回环夹具、Robolectric 和 MyGo 测试器。Android 首页与播放页按同状态原图复核，分开验证内容层级、动画中断和窄屏大字。十万条合成数据核对顺序、分配、检索与位置。新旧推荐固定历史分别计数。未操作真实应用、设备、浏览器、音频输出或生产服务。
- 处理旧歌单重排覆盖新成员、重复移除多发云端操作、撤销过期、目录查询不完整、下载删除与副本损坏、跨账号回调、切歌与歌词重影等问题。开发中发现的失败、修复和重测分开登记。R4 双模块 JVM 755 项通过。补验中发现清空最近记录仅取了可见页，1,000 项样本加入 1 条新记录后，撤销原本只剩 503 条。改为同一事务内保留全部标识和时间，修后恢复 1,001 条。修订专项 `restore-green1` 187 项通过。R5 双模块 JVM 780 项通过。R6 双模块 JVM 819 项通过。R7 双模块 JVM 824 项通过。最终数字以 R8 交接和当批打包 XML 为准。`common01` 并发发布读取遇 Windows 共享冲突，定向反例与 `common02` 已通过。常规和竞态八分片均完成。LX 受 96 MiB 限制的子进程不计内部竞态通过。
- Linux 与 macOS 双架构的 188 个 Go 测试包完成离线链接，未在目标系统执行。补齐移动模块对主模块既有 purego 版本的声明后，macOS 两架构恢复离线解析。R8 的完整交接以 Android、Windows 新子批次和已复核未变的四份桌面、两份 Linux 服务端输入为准。
- R5 离屏复查发现 320 dp、140% 字号下同步配置仅显示 3/7 字，设备移除同一坐标双击会触发确认。R6 让操作按可用宽度排列，分离确认和取消，按成员绑定与请求行限制重复提交。备份中保留暂时缺失文件的收藏，恢复按实际分组筛选，SQLite 提交后才通知歌词界面。写入失败不二次合并旧歌单。给已提交但刷新失败的情况单独提示。`cloud-check6` 专项 304 项通过，含新增 39 项。初次 `cloud-preview-green` 和 `cloud-actions-green` 的失败日志与旧图均保留。详见[本轮问题台账](testing/polish-issues-20261227.md)。
- R7 对照最近播放批选、当前歌曲和底部导航。320 dp、140% 字号下，深色未选行主字和歌手对比度从 3.61、2.38 提高至 14.26、6.82。240 个播放与选中底色样本中，低于 4.5∶1 的组合从 111 个降到 0。整行提供复选状态，缺失音源沿用普通列表提示。修前 `track-final-red` 的 5 例均失败，修后 `track-check7` 两模块 298 例通过。样本和硬件边界见[视觉复核](testing/polish-visual-20261227.md)。
- R8 复查定时关闭、歌词卡片、搜索、歌单入口和私人云通知。320 dp、140% 字号的定时摘要从四行回到一行。补齐实际删除行数、绑定代次和成员归属核对。按通知限制重复提交，局部更新最近通知，无需重读曲库。首次修后专项 153 项中歌词页底部回到原文未通过，改用随宽度折行的布局，保留测试断言。扩展复验 `sheet-check8` 241 项通过。十万首独立路径与标签的 ZIP64 已按条核对，校准信号复用万首母样本。详见[专项复验](../build/evidence/polish-20261227-112042/main/sheet-results8.md)和[实测材料](../build/evidence/polish-20261227-112042/E/expand100k.md)。
- Go 常规顶层通过 2,437，完整竞态覆盖 2,426，另 11 项限父进程与通信路径。43 项跳过、4 项预先排除。补绘 594 对按名称对照，独立固定矩阵 39 对逐字节相同。七秒时钟偏移的 50 对中有 44 对变化，同相位复跑 50 对均相同。结果用于归因，未据此推定真实流畅度。
- 静态、构建、验包与尚待实测项目按平台分栏。Web 管理页需后续重拍。原生管理器沿用原始来源检查。保持原品牌、版本、离线运行与可选私人云边界。无提交、正式签发、对外发布、部署或升级。

## 2026-12-26 至 27 日 · 全端离线优化与未发布候选

从 `main@ea3d92d` 的工作树继续开发。施工与试包批次为 `ready-20261226-141056`，追加复核使用 `ready-20261226-223009`，桌面补验见 `ready-20261227-012740`，清单时间复核见 `ready-20261227-034241`，最终候选批次为 `ready-20261227-053839`。采用 Go 1.27.5、原 MyGo、Android SDK 35、NDK 27.2 和 Gradle 8.11.1。样本限于合成信号、项目测试素材、临时库和回环夹具。Windows 宿主只运行工具和测试器。本轮未启动或安装应用，未访问私人云或设备。

- 第四阶段 Android 的列表、状态、封面、播放服务、车机入口、歌词、队列、设置、配对与跨端接续完成本轮代码和离屏回归。调试 APK 与双架构 AAR、独立 JNI 已验包。应用 625 项加共享库 12 项共 637 项 JVM 测试通过，无失败或跳过。91 张离屏 PNG。Lint 0 错误、23 条警告。两种 ABI 对齐、内容和调试签名均有独立证据。
- 桌面共享核心复核 W23、封面归属、暂停恢复、重复队列、窗口退出、目录通知和 200% 缩放。离屏复查发现欢迎页等八种空页面的末项可能落入播放栏，单独加入三档缩放下 24 个操作检查。修前 11 个失败，修后 24 个均通过，原例及复验分别见 `build/evidence/ready-20261227-012740/main/empty-baseline.log` 与同目录的 `empty-final.log`。私人云复核审批与领取、名额回收、身份映射、确认接续和回执。第五阶段四目标完成 Windows 主机侧交叉检查。服务端补齐 Linux 双架构严格验包，控制工具无响应时避免把活进程误报为已停止。
- 统一结果见[本批交接](testing/readiness-20261226.md)和[独立实测清单](testing/readiness-live-20261226.md)。本机按 `build/release/ready-20261227-053839/index.html` 选包。施工过程、失败原件及分组报告见 `build/evidence/ready-20261226-141056/status.md` 和同级 `main/`、`A/` 至 `H/`。最终冻结、验包与离屏复核见 `build/evidence/ready-20261227-053839/`。下载队列的测试替身已改为按实例绑定，后台任务在派发时捕获。扩大竞态检查还定位并修复了自动同步测试驱动与计时器的线程顺序。复核时另发现导入清单隔离用例在跨秒读取时误报，将响应年龄按每次请求的实际时间窗验证，再在同一时点比较完整清单。未改变生产程序和协议。修正后 3 次跨秒、12 次常规及 10 次定向竞态回归通过，6 个错误输入均被拒绝。封面优先级的回归增加了逐项出队检查，并让八个并行读取器按批推进。原来的零耗时替身在 100 轮中有 24 轮受完成次序干扰。两档并发下，修后常规与竞态各 200 轮通过。测试调整不改变封面引擎。历次冻结的原件与失败均保留。导出的工程记录和后续实测清单不参与程序编译。
- 测试器不触碰设备、用户凭据和注册表。双物理机与参考机、Windows 安装升级、Linux/macOS 桌面集成、Android 真实帧时间与功耗仍未验证。旧候选时长与实拍保留历史归属。未提交、上传、正式签名、公证或发布。

## 2026-12-26 全平台质量复验、R3 本地候选与第五阶段启动

[本轮报告与 20 项决策](testing/quality-20261226.md) · [Windows 操作与截图](testing/windows-visual-20261226.md) · [播放长测](testing/playback-soak-20261226.md) · [Android](testing/android-quality-20261226.md) · [服务端](testing/server-quality-20261226.md) · [双向互通](testing/cloud-interop-20261226.md) · [平台矩阵](architecture/platform-matrix.md)

- main 基线 159131d，候选构建与测量使用提交前的工作树快照。本轮本机目录为 build/evidence/quality-20261226、build/performance/quality-20261226。Windows 体验入口为 build/windows-candidate-20261226-quality-r3，Android 最终调试包在 android/final-candidate 下。名称、版本、标识与授权边界不变。
- Windows 11 x64、Go 1.27.5、i5-13600KF。合成音频、临时库、回环服务、隔离窗口。R1 旧音频输出在结束回调中被持有，70 分钟末次 GC 后 875 MiB，R2 70 分钟同负载 19 MiB。R3 独立 38 分钟 212 次自然结束，2,336 项检查成功，末次 GC 后 18 MiB。8 分片、全库 vet、MyGo vet 与 13 项实包均通过，环境跳过另列。R3 冻结后发现旧缓存二次中断显示缺图，追加源码修复在相同三组故障注入全部通过，未改写原包。另建 build/windows-candidate-20261226-compat 通过包校验和短测，未重复长测。
- Android 15 模拟器双 ABI 包实装的是 x86_64，JVM 543 项通过。后台播放 30 分钟，31 次均在播放。封面提取重复失败减少，卡顿率和 P99 仍不稳定。R3 Windows 与 Android 仓库层/JNI 回环实测 4 项均通过。双物理机、真实音频输出和网络切换待验。
- 服务端两用户四设备，65 分钟 15,552 次交换和 4 次在线备份校验通过。另测同刻全进程合计工作集 80,162,816 B、私有提交 51,064,832 B，满足本机双门槛。参考机、独立网关、24 小时长稳仍需补测。
- Linux 和 macOS amd64、arm64 在 Windows 上完成 R3 交叉构建、执行权限与包结构检查。产物在 build/desktop/linux/quality-20261226-r3 和 build/desktop/macos/quality-20261226-r3。无目标机运行结论。原阶段归档保留，未签发或发布软件。下一轮以包含兼容修补的同一份源码为基线，统一构建并重新核对各平台产物。

## 2026-12-25 合入安卓完整补丁并重新构建（本地提交 b6dfda0，未推送）

- **合入**：`git am` 干净合入补丁（127 个文件），本地提交 b6dfda0。
- **验证（Windows）**：gofmt、`go vet`、`mygo vet` 通过；`internal/privatecloud`、`internal/serverui`、`internal/customsource`、`cmd/cloudyd`、`cmd/cloudyd-ctl`、`cmd/cloudy-server` 单测通过。安卓脚本含 `mobile/core`、`mobile/client` 测试，及 `:cloudycore`、`:app` JVM 单测，通过。`internal/app` 全量未跑。
- **构建**：Windows 候选包 `build/windows-candidate-20261225-v3/`（基线 b6dfda0，通过载荷与安装器校验，未签名）；安卓调试包 `build/mobile/android/deliverables/20261225-195100-996/`，SHA-256 `93f5e377…8b2a9e`；正式包 `…/20261225-195740-543/`（只含 arm64，已用发布密钥签名）。核心库已重编并通过 16 KB 对齐检查。
- **模拟器**：CloudyPreview（Android 35）冷启动后覆盖安装调试包并打开主界面；未逐项走验证步骤。
- **尚未验证**：Windows 实机局域网访问（防火墙、网卡）、安卓真机与扫码、验证步骤文档里的各项手测。

## 2026-12-25 局域网直连（基线 21602ca，补丁交付，未推送）

- **范围**：电脑端与服务端新增“局域网访问”开关（默认关）；同步端口以持久保存的自签证书提供 HTTPS；邀请链接带证书指纹，手机与桌面客户端按指纹固定校验；电脑地址变化后广播查找并凭指纹认回；网卡选择；仅专用网络的防火墙规则；手机端分开提示本机地址、http、证书不符与连不上；本机地址的邀请不再显示二维码。
- **验证**（Linux）：`internal/privatecloud` 全量通过（含指纹不符拒绝、地址变化认回、本机以外的明文连接断开）；`internal/app` 按相关性挑跑、`syncclient`、`cloudyd`、`cloudyd-ctl`、手机共享核心通过；安卓 JVM 单测通过；`go vet`（Linux、`GOOS=windows`）与 `mygo vet` 通过。`cloudyd -lan` 在本机以局域网地址短暂实测后已停止。
- **尚未验证**：Windows 实机（网卡枚举、防火墙授权与规则、私钥权限、界面）及其单元测试运行；安卓真机扫码与广播查找；缺 Android NDK，手机用核心库未实编。

## 2026-12-25 安卓审查修复（基线 f91836b，补丁交付，未推送）

- **范围**：按安卓端深度审查报告逐条核对后修改，涉及安卓客户端、共享核心、私人云服务端与同步协议、电脑端配合部分。属实和部分属实中成立的部分已改，不成立与建议不做的未改，逐条清单与理由见随补丁交付的说明。
- **协议与数据**：续播、偏移回复增加服务端时间与来源标记，偏好档案增加歌词显示方式，手机收发导入明细；先升级服务端。安卓本地库由版本 2 升到 3，歌单、收藏、最近播放和移出记录保留，播放队列、歌单置顶/封面/简介、导入明细和音源包需重新建立；升级后不能装回旧版。手机与共享核心接口改变，核心库须重新编译。
- **权限、依赖与包**：新增后台下载与安装更新所需权限；应用无新依赖，移除 `material-icons-extended`；正式包开启 R8、只含 arm64，不含核心库时 8.9 MB。签名密钥与更新公钥只留配置位。版本号未改。
- **验证**（Linux）：安卓 JVM 单测 app 467、cloudycore 12，0 失败 0 跳过（含 6 条与真实服务端互通）；根模块除 `internal/app` 外 928 条顶层用例通过、15 跳过、3 失败；`internal/app` 按相关性挑跑 425 条，403 通过、17 跳过、5 失败；`mobile` 模块核心与工具 28 条通过；`go vet`（Linux、`GOOS=windows`）与 `mygo vet` 通过。
- **没过的用例（基线 f91836b 上同样不过）**：3 个 `internal/player` AAC 用例、5 个桥接组件用例。`mobile` 根目录的旧 Gio 示例缺 `pkg-config`，未编译。
- **尚未验证**：安卓真机、模拟器与车机；缺 Android NDK，手机用核心库与 16 KB 对齐未实编；打包脚本与 Windows 实机未跑。差分更新未做。

## 2026-12-25 各端检查与修复（基线 ba6520f，补丁交付，未推送）

- **范围**：服务端、网页后台、Windows 管理窗口、桌面端、安卓端和跨端同步，共 290 条：已修 275、部分修 12、未修 1、核对后不是问题 2。没有发现 P0。没有改同步协议、依赖和版本号。
- **数据库**：安卓本地库由版本 1 升到 2，新增两张导入明细表和一个索引；升级后不能直接装回旧版应用。
- **新增能力**：恢复旧备份后可在桌面和安卓“重新开始同步”，两边内容合并、都不删；登录按来访地址限流（要配置可信代理才生效）；两端认出已下载的在线歌曲，不重复下载，播放先用本地文件；安卓本机歌曲编号每台手机不同；安卓重新导入不再加回移出过的歌。
- **没有完全修好的**：磁盘写满时一台没用上的设备可能多占一个名额（R4-SRV-10，未修；注：2026-12-26 已在代码层修复）；另有 12 条部分修，见随补丁交付的改动清单。
- **验证**（Linux）：`internal/app` 1160 条，1080 通过、75 跳过、5 失败；服务端 183 条、安卓 286 条（JVM，含手机共享核心接口 7 条）、同步、曲库、下载、音源、命令行工具、部署脚本和手机共享核心全部通过；安卓调试包能编出；Linux 与 `GOOS=windows` 的 `go vet`、`mygo vet` 通过。
- **没过的用例（基线上同样不过）**：5 个桥接组件用例、`internal/player` 3 个 AAC 用例；`TestCadenzaSeekShowsThePlayedFrame` 要求逐字节相同，之前几次差 3 个像素、各 1/255 而没过，这次全量通过。
- **尚未验证**：Windows 和 macOS 实机、安卓真机与模拟器、NAS、Docker、反向代理、真实音源与弱网、真的写满磁盘和断电。

## 2026-12-24 服务端三分支合并与联测（分支 server-web-b，仅本机）

- **合并**：server-auth、server-web、server-native 合入基线 82b82bd。安全页套用网页后台版式并进入侧栏与手机底栏；公网未开二次验证提醒显示在各管理页顶部；Nginx / Caddy 模板只额外放行 `GET /`（替代下文“模板未改”的记录）。
- **验证**：`go vet`（Linux 与 `GOOS=windows`）、Windows x64 交叉编译通过；`internal/serverui` 测试在 Linux 临时副本中以 Win32 替身运行通过；回环 HTTPS 起服务，无头 Chromium 走通登录、递增锁定、二次验证、备用码、信任设备、本机重置、邀请说明页（经 Caddy 仓库模板）与侧栏收起。
- **基线原有失败（未改）**：`TestAccountConcurrentLoginAndRegisterFairness`、`internal/app` 5 个桥接组件用例及默认 10 分钟超时、`internal/player` 3 个 AAC 用例（Linux 不支持 AAC）。
- **尚未验证**：Windows 实机、Nginx 实跑、真实公网与受信证书、真实验证器 App 扫码、Safari / Firefox、手机真机。

## 2026-12-24 服务端网页后台改版与邀请链接说明页（分支 server-web，仅本机）

- 网页后台按设计稿 B 版重做：侧栏 / 底栏分页、成员「列表 + 详情」、弹窗与轻提示叠在原页面上；桌面侧栏可收起为图标栏（偏好 cookie）；仍为零脚本、原 CSP、原 CSRF 与同源检查。登录、限流逻辑未改。
- 同步端口新增只读说明页 `GET /`，Tunnel 网关仅额外放行该请求；Nginx / Caddy 模板未改。
- 验证：`go test`（`internal/privatecloud`、`cmd/cloudyd`、`cmd/cloudyd-ctl`、`scripts/server`）与 `go vet`，Windows x64 交叉编译；虚构数据起服务，Linux 无头 Chromium 桌面与手机、浅深色截图。`TestAccountConcurrentLoginAndRegisterFairness` 在改版前基线上即会随机失败。**未验证**：Windows 实机、`sync-ui-shots.ps1` 实跑、Safari / Firefox、手机真机、反向代理与公网。

## 2026-12-24 Cloudy Server 管理窗口按 B 版样稿改版（分支 server-native，仅 Linux 离屏验证）

- **范围**：只改 `internal/serverui`。成员页三栏、设备槽位、「⋯」菜单、邀请与重置码对话框、概览统计与待处理、备份开关即时保存；默认窗口 1040×700，600～959 宽导航收成图标栏（更宽时可手动收起、展开，选择记在 appearance.json），760 以下成员列表与详情轮换单栏，600 以下沿用顶部导航。网页管理密码长度改为只建议至少 12 位。
- **验证**：`GOOS=windows` 下 `go vet`、`go test -c`、`go build` 通过；测试在 Linux 临时副本中以 Win32 替身运行通过；各页离屏渲染逐张查看。
- **尚未验证**：未在 Windows 上运行测试或实机打开窗口（字体、DPI、焦点、托盘、对话框均未实测）；`scripts/server/sync-ui-shots.ps1` 未运行。

## 2026-12-23 Android 界面按终稿改版（分支 android-ui-final，仅本机编译与 JVM 测试）

依据终稿设计包（29 张界面 + 3 张场景图）逐页改版。全程未改 Go 代码、业务表结构、同步协议、版本号、包名与 applicationId。**未实机验证、未在模拟器验证、未带 Go .so 运行**：本机无 KVM，所有结论只来自 Kotlin 编译、JVM 单测和 Robolectric 截图。

- **分阶段提交与测试数**（JVM 用例，`:app` + `:cloudycore`，起点 148 项）：
  - 底栏改为五位、统一字号规范，151 项。
  - 场景图系统与换场景面板，168 项。
  - 播放页沉浸场景布局与逐字歌词，177 项。
  - 首页整页场景与渐进模糊、内置场景改用公共领域照片，183 项。
  - 音乐库与详情页统一头部、播放全部栏与歌曲行，186 项。
  - 我的与工具页，188 项。
  - 终稿精修与删减（本节下两次提交），189 项（新增播放时间格式测试）。
  - 动效轮（「补充播放页展开收起、页面切换与微交互动效」），196 项（新增动效判定测试 7 项：系统关闭动画、依次浮现窗口与上限、圆盘转速、页面方向、下滑收起阈值与快甩、播放页展开几何）。
- **终稿精修**：深色页顶部去掉偏红的主题色雾，浅色减淡，与稿面平铺底色一致；首页头像在场景上改为实心主题色；播放时间改为稿面的 `1:16 / 4:12` 格式；修复播放页歌词标题的点击区铺满整个舞台、导致点空白处进了歌词而不是隐藏控件（08b 进不去）的问题。
- **按终稿删减**（店主要求「稿里没有的就删」）：设置只留账号、外观、播放、存储四组稿面内容，补上稿面的「单击歌曲时 · 插播 / 替换列表」（默认替换列表，存在 `kv_state`）；「我的」去掉无损音乐、智能歌单、查重整理入口；音乐库歌单页去掉智能歌单与「新建歌单…」行，改为「我创建的 · N」右侧小加号；下载页去掉失败分页与批量多选，失败任务留在「下载中」列表内（红字，点按重试）；本地与扫描页去掉按文件夹浏览；播放页更多菜单去掉播放模式、歌曲详细信息；歌曲操作菜单去掉立即播放、分享音频文件、绑定本地歌词、不喜欢、从队列移除；搜索页去掉管理音源链接和在线未启用提示；听歌统计去掉总览、时段分布、日历热力、新收藏、隐私卡片、排行依据切换与生成歌单；歌手页去掉「常听」分页；全站空状态副标题及稿外说明小字一并删除。迷你播放条补到下载、最近播放、导入记录等子页。
- **待店主确认后再定的稿外功能**（本轮保留未动，清单见工作区 `extras-inventory.md`；已按下条处理）：设置里的桌面悬浮歌词、失效与重复体检、私人云同步范围、推荐偏好、蓝牙续播、关于；「我的」推荐偏好；播放页更多菜单的专业播放与书签；歌曲操作菜单的相似歌曲、编辑歌曲信息、从歌单移除、删除本地文件。锁屏歌词、投屏、混响等稿面未出现的能力本轮未做。跳过静音、设为铃声按店主意见取消，未加入。
- **动效**（店主「该有的动效也要补上」，共用时长/曲线集中在 `ui/components/Motion.kt`，150–350 ms 标准曲线，红心与按压用弹簧）：播放页从底栏圆盘或迷你条封面处放大展开（缩放+平移+圆角裁切），跟手下滑、松手过阈值（屏高 22% 或快甩）收回圆盘，返回键/预测性返回同样收起；控件点按淡入淡出；换歌时场景图、模糊封面、歌词行交叉淡入（场景图解码期间保留旧图，不再闪底色）；子页从右滑入、返回向右滑出，Tab 切换淡入淡出，底栏与迷你条随页面滑入滑出；音乐库分段指示条滑动；详情页标题随折叠淡入上移；红心弹跳（曲目行、首页、搜索、播放页、操作菜单、专辑收藏）；按钮、首页入口、我的方块、搜索浏览卡、专辑卡、播放全部按压缩放 0.96；底栏圆盘与迷你条封面播放时 20 秒一圈、暂停停住，进度环平滑跟随；音乐库、歌单详情、每日推荐、首页最近播放首次出现时依次浮现（滚动出来的不动）；对话框缩放淡入。系统「移除动画」（动画时长缩放 0）时全部改为瞬时、圆盘与 Ken Burns 不动。**仅编译与 JVM 抽帧渲染，未实机验证**；底部弹层沿用 Material 自带上滑，代码关闭的弹层与对话框退出仍为瞬时。
- **截图对照**：在临时分支上用 Roborazzi + Robolectric（NATIVE 图形，412×915 dp、xhdpi）在 JVM 里渲染各页浅深色，与终稿 PNG 并排对照；渲染环境与截图不随仓库提交，临时分支已删除。JVM 渲染不等同真机，字体、模糊和动效仍需真机复核。
- **构建**：`:app:compileDebugKotlin` 通过；`:cloudycore:testDebugUnitTest` 7 项、`:app:testDebugUnitTest` 182 项，均 0 失败 0 错误；`:app:assembleDebug` 产出调试 APK（未签发布）。场景照片署名已在 [credits.md](credits.md) 列明。
- **按确认清单归位与删除**（店主答「按建议」）：归位——关于改为「我的」页最底一行小字（版本、GNU AGPL v3、原作署名，点按看完整说明）；桌面悬浮歌词整套移到播放页 ⋯ › 歌词 子面板；设置页只剩账号、外观、播放、存储四组。歌单详情「从歌单移除」、私人云已连接态的同步范围、下载页「手机存储 … 管理」进入的缓存与下载设置、听歌统计右上 ⋯ 的记录管理、每日推荐 ⋯ 的推荐偏好原本已在对应位置，未改。删除——A-B 复读与书签（更多菜单「专业播放与书签」行去掉，音效面板只留响度、渐变等）、相似歌曲、编辑歌曲信息（已存的标签覆盖仍照常生效，只是不能再改）、删除本地文件、失效与重复体检（查重整理保留）、蓝牙重连自动续播（断开仍自动暂停）、播放页顶部定时 / 倍速小胶囊、首页跨设备续播提示行，连同各自的死代码与 9 项对应测试。未改表结构与同步协议：同步下载端仍会解析远端续播信息，只是界面不再显示。测试 `:cloudycore` 7 项、`:app` 173 项，0 失败 0 错误；`:app:assembleDebug` 通过。未实机验证。
- **像素对齐（店主「要完美还原，包括玻璃阴影」）**：用 JVM 渲染图与终稿逐页并排、按 1 dp 网格量差，按稿面 CSS 改：玻璃与阴影改为共用组件（`ui/components/Glass.kt`），底栏、迷你条、弹层、对话框统一实时背景模糊 30 dp + 饱和度 1.8 + 0.5 dp 内描边 + 稿面阴影；迷你条按稿重排；全局去掉 Material 默认 21 sp 行高（此前所有列表行偏高 2–6 dp）；全站图标换为稿面线性图标；播放页底部控件、08c/08d 浮层，音乐库、详情、搜索、我的、听歌统计、设置、本地与扫描逐页修正间距与字号。`:app` 180 项 + `:cloudycore` 7 项单测 0 失败，`assembleDebug` 通过。**仍未实机**：Robolectric 能渲染实时模糊与阴影，但真机模糊观感、安卓 9–11 退化效果（首页用预模糊场景图，其它页只有加深底色）、字体（JVM 用 Noto CJK，标题下沿约差 2–4 dp）都要真机复核；首页浅色雾比稿淡（单测锁定的有意取舍）未改。
- **去掉稿外说明文字，关于移到设置**（店主「这种多余的文字都不要」「不要这种解释性的文字」）：全站删掉稿面没有的灰色说明段、脚注、设置行解释副标题、隐私说明与长空状态文字（换场景面板底部 CC0 说明、缓存管理安全隔离提示、私人云同步范围各项副标题、推荐偏好与听歌记录说明、音效与查重整理说明、播放页样式/播放模式/定时/倍速/悬浮歌词副标题等）；稿面原有文字、数据标签、错误提示保留，删除/清空等确认框只留一句短提示。**关于移到设置**：「我的」页底部小字去掉，设置末尾单独一行「关于 ›」，点按只弹出版本与 GNU AGPL v3 的极简对话框（完整的关于页与检查更新另行处理）。许可与版权声明以文件形式随 APK 附带：`LICENSE` 与 `docs/credits.md` 的副本放在 `app/src/main/assets/licenses/`（`LICENSE.txt`、`credits.md`），界面暂不显示；两份源文件更新时需同步复制。
- **关于页、首次同意与检查更新入口**（店主确认预览 关于-预览v2 / 首次同意-预览）：设置末尾「关于 ›」改为进入关于子页（图标、名称、版本；检查更新 / 更新日志、隐私政策 / 用户协议 / 开源许可、意见反馈 / 官网，底部版权小字），开源许可页为「许可证 | 版权声明」分段长文（懒加载列表），隐私政策、用户协议、更新日志为应用内文本页。`LICENSE`、`docs/credits.md`、`docs/legal/*.md`、`docs/mobile/android-changelog.md` 由构建任务 `bundleDocs` 复制进 APK，删除了上次提交在 `assets/licenses/` 里的副本，仓库内只留一份源文件。首次启动弹出不可用返回键或点外部关闭的同意框，链接打开应用内协议页后返回；「不同意」→「需要你的同意」（退出 / 返回查看）；同意版本存 `CONSENT_VERSION`（升版本会重新弹出）。同意前不读曲库与 MediaStore、不连私人云与同步、不刷新音源、不恢复下载、不注册网络回调、不连播放服务（服务端也拒绝外部绑定）、不申请权限，外部打开的文件与快捷方式等同意后再处理。检查更新：仅在点按时请求一次 GitHub Release 最新版的 `update-android.json`（格式写入 [签名更新](desktop/updates.md)「Android 清单格式」），404 显示「已是最新版本」，网络错误显示「检查失败，点按重试」；Ed25519 验签为自带实现（API 28 起可用），公钥由构建属性 `cloudy.updatePublicKey` 写入 `BuildConfig`，目前为空，所以清单按未验证处理：显示「发现新版本」对话框（有匹配本机 APK 摘要的差分时显示增量大小），「立即更新」只打开 GitHub Release 页面。**下载、bsdiff 合成、校验与系统安装器交接尚未实现**，只留 `UpdateInstaller` 接口，等正式签名密钥（决定 22–23）。新增单元测试 25 项（清单解析、版本比较、设备兼容、差分匹配、RFC 8032 向量与测试密钥验签、假 HTTP 下 404 / 网络错误 / 无公钥 / 坏签名 / 未同意不联网、同意门控与升版本重弹、协议与许可文本解析）；`:app:testDebugUnitTest` 205 项、`:cloudycore:testDebugUnitTest` 7 项，均 0 失败 0 错误；`:app:assembleDebug` 通过。界面只做了 JVM 渲染对照，同意流程、浏览器跳转与真实 GitHub 请求均未在真机上验证。

## 2026-12-23 Android 第三轮本地交付与同包复验

本轮 [专项矩阵](testing/android-round3-checklist.md) 覆盖上一轮 31 个检查项、38 个审计问题和本轮 46 项任务。已接通本地推荐、私人 FM、听歌账本、智能歌单、歌手和专辑、进阶搜索、可选同步、专业音频、分享与系统集成。用户确认把推荐理由改为歌名右侧短标签。「新入库」按加入时间起算，满 7×24 小时失效。原 14 天旧歌回听规则保持不变。

- 本地交付位于 `build/mobile/android/deliverables/20261223-133314-938/`。调试 APK 采用 v2 签名，SHA-256 为 `fdcfb51bbe75920b3544a23a209f1f5f0b112d89c6be2f883839852dcd5cd755`。AAR 为 `109f69c8066296ee0751819297b3b3f6579c599d388d0d1cdd36ce7a73f159cb`。两者的 arm64-v8a 与 x86_64 原生库逐一比对相同。CloudyPreview 原地升级后摘要相同，保留两个桌面入口，点击原图标正常启动。
- Go 1.27.3、Windows x64 与 D 盘 Android 工具链。移动模块测试 10 项、vet、共享核心相关 5 个 Go 包通过。Gradle 应用 141 项、共享库 7 项均无失败或跳过，共享库复用缓存。未改 Windows 应用代码。已复验独立 Windows Go 客户端与 Android 15 隔离进程双向同步、成员隔离、撤权和 17 秒至 42 秒的进度交换。开发阶段发现的跨成员待上传操作问题已修复并复验。
- 同一 APK 在 Android 15 x86_64 CloudyReview35 验证七种合成音频、后台连播、飞行模式、15 次进度手势、8 次进出播放页、撤销通知权限、恢复前台、横竖屏及 140% 字体。首页、推荐详情、相似列表、大字体和恢复后共核对 24 处标签位置。7 天边界用合成时间验证。
- 同一模拟器的 5 万条合成元数据检索，首次含建索引约 1.04 秒，三次中位数由 6919 ms 降至 225 ms。未测全部规模的 UI 端到端延迟。SwiftShader 软件渲染滚动样本 475 帧中 84 帧被标为卡顿。840×1550、140% 字体下「查看列表」发生换行，歌名与短标签仍同排。
- 记录见 `build/tests/android-round3-20261223/report.md`，同包图与设备日志在 `final/`。ARM64 真机、物理耳机与车机、厂商权限及省电、真实移动网络切换、长期稳定性、双物理机 MyGo 界面续播未完成验收。没有操作生产私人云、私有音源仓库、Git 提交或发布。

## 2026-12-23 Android 客户端第二轮完整功能开发与验收（本地构建、62 项 JVM 单测、9 项 Go 单测与模拟器实测通过，真机待验）

依据本轮完整功能开发任务，建立专项清单 [android-round2-checklist.md](testing/android-round2-checklist.md) 并完整交付 7 个专项（P01～P05、Q01～Q04、D01～D05、L01～L05、B01～B05、E01～E03、S01～S04）。严守不修改 SQLite 业务表结构、不改同步协议与版本号、不修改 Windows 已有行为、不动 `D:\Cloudy-Sources`、不执行 Git 提交/推送/发布；全部新配置与元数据持久化在 `kv_state` 与应用私有目录。完整报告与实拍截图归档于 `build/tests/android-round2-20261223/report.md`。

- **Go 共享核心扩展（`mobile/core` & `:cloudycore`）**：新增 `download.safe_filename`（复用 `internal/download.FileName`）、`download.validate_header`（校验音频魔数并拦截 HTML/JSON 错误响应）与 `playlist.export`（M3U8/CSV/JSON 导出）。Go 移动 9 项单测与 `go vet`、`gofmt` 全部通过；主仓 `internal/download` 回归全绿。
- **Android 客户端 7 大专项落地**：
  - **播放与队列（P01～P05、Q01～Q04）**：修复顺序播放误循环，落地 4 种独立播放模式；新增后台睡眠定时（预设/自定义/播完当前/播完 N 首/最后 10 秒渐弱）、0.5×~2.0× 倍速与保音调、分类错误提示与防全不可用死循环、重启保暂停恢复；新增统一歌曲底部面板与增强队列弹窗（总时长/搜队列/调序/批量移除/存为歌单/三类清空二次确认与撤销）。
  - **下载与缓存（D01～D05）**：新增 `DownloadManager` 与独立 `DownloadsScreen`，严格校验音源与曲目 `downloadable` 许可、真断点续传与 200 降级、MediaStore/SAF 自选目录、Wi-Fi 限制与移动网络确认、存储空间预检、`.part` 隔离与音频魔数校验、区分删记录与删文件、缓存统计/上限/安全清理。
  - **本地曲库与批量歌单（L01～L05、B01～B05）**：音乐库新增文件夹层级浏览、独立扫描管理页（授权目录/排除规则/最短时长/不删原文件）、8 维排序与格式/无损/Hi-Res 独立分类筛选、真实音频详情面板（绝不伪造参数）、失效与重复检测维护；全站接入可见范围批量操作、歌单置顶/简介/封面/复制/去重/邻近位置移除撤销、歌单导入记录管理与重导保护、SAF 真正文件导出（M3U8/CSV/JSON）与按日期分组的最近播放管理页。
  - **歌词、音效与系统集成（E01～E03、S01～S04）**：新增本地歌词绑定/解绑、±0.5s 偏移与复位、字号与原文/翻译/音译/双语切换、复制歌词；新增原生 `Equalizer`/`BassBoost` + Media3 `ChannelBalanceAudioProcessor` 声道平衡（不支持时明确提示）、启停淡入淡出；支持系统文件打开与音频分享（`ACTION_VIEW`/`ACTION_SEND`）、3 种尺寸桌面小组件（小/中/大）、通知栏收藏快捷按钮与蓝牙/耳机断开自动暂停及默认关闭重连续播。
- **构建、自动化测试与模拟器核验**：
  - 执行 `scripts/mobile/build-android.ps1` 零错误零 Kotlin 编译警告通过；Gradle `:cloudycore` 6 项 + `:app` 56 项 = **62 项 JVM 单测 100% 通过**；APK/AAR 双架构 `arm64-v8a` + `x86_64` 与 `apksigner` v2 签名验证通过。
  - 交付目录：`build/mobile/android/deliverables/20261223-091040-814/`（APK SHA-256 `dbd0f9a39777a7654a6a8d339e5ae71f2b46a15755d9475a54bf92005890e54b`，AAR SHA-256 `82df83735db121ee905e9321ceaa0f37416f9ae8a647efb76090c773d48633b2`）。
  - 在 `emulator-5580`（`CloudyReview35`，Android 15 x86_64）保留数据覆盖安装，核对远端 APK 摘要一致、零崩溃、3 种桌面小组件已注册，完成三轮界面精修并实拍 8 张高清 PNG 截图。ARM64 真机、实体耳机/蓝牙、真机息屏定时、蜂窝网络切换与厂商桌面小组件待真机复核。

## 2026-12-23 Cloudy 双端体验整改与隔离复验

依据[双端整改任务书](testing/desktop-android-ux-remediation.md)处理 B01、W01～W18、A01～A22。全部编号已进入实现和双端构建，逐项证据深度有差别。完整改动文件、操作、失败重试及未覆盖场景见本机 `build/tests/ux-20261223-01/report.md`，自动核验为 `accept.log`，安装包与配套文件摘要为 `SHA256SUMS.txt`。本地证据不随 Git 分发。两轮原审查、历史包与工作区原有修改保留。

- **Windows 实现与自动化**。选择、路径及点击定位复用完整曲目标识。批量提交按当前可见范围和排序，确认后不扩大删除。修正收藏差额、下载确认与可用性、最近播放和单曲撤销位置、首页与歌单入口、播放器与提示布局、搜索范围及断开授权提示。用合成同号曲目、101 首长列表、临时文件、SQLite 和回环服务复验。新增测试发现撤销最近播放会把期间的新歌排在旧记录后，已单独处理本机撤销，云端历史合并保持原逻辑。
- **Windows 验收**。Go 1.27.3。限定范围 gofmt 无输出，受影响包 vet、MyGo vet、核心测试通过。`go run ./scripts/testshard` 八分片 995 通过、64 条件跳过、0 失败。详见 `win-final/shards-last.log`。跳过项包含截图、需指定环境的验收和安装组件测试，另设 NM_FRAMES 的定向测试 71 项通过，见 `win-final/app.log`。独立补测 401、403 和离线退出，见 `win-final/logout.log`。首份 22.05 kHz 文件因原有播放门槛被拒，实包换为 44.1 kHz 合成 WAV。
- **Windows 实包**。从上次播放器在隔离目录生成曲库、UXcheck 歌单、深色与自选猫图标。新包读取同一配置，验证状态、播放、暂停、搜索和队列。深浅色分别核对 880、1040、1180 × 760，另由 MyGo 测试器验证缩放和键鼠。实包证据为 `upgrade/proof-*`、`light/light-*`。正式渐变和暖色测试图标分支、快捷方式自选图标用测试验证。保留 MyGo 安装名、EXE、数据路径、更新身份和文件关联，常规播放器界面使用 Cloudy。隔离进程显示 Cloudy Test。未在当前用户系统执行安装覆盖、改写真实快捷方式或验证物理显示器切换。
- **Android 实现与自动化**。单曲插播和已有队列项移动、导入事务和真实计数、待匹配保护、调序、快捷入口、搜索与专辑分组、临时歌词、软键盘、统计卡与低高度舞台。使用 D 盘 AndroidEnv，完整执行 `scripts/mobile/build-android.ps1`。Go core、client 的 vet 与 8 项单测通过，Gradle 两模块 24 + 5 项 JVM 用例通过。详见 `android5.log`、`jvm5.log`。核对两个包的 arm64-v8a 和 x86_64 ELF、对应库摘要、APK v2 调试签名和模拟器实际安装摘要。
- **Android 15 x86_64 模拟器**。独立只读 AVD，420 dpi，1080×2400、840×1550、1550×840 改窗和系统旋转分开记录。覆盖 100% 与 140% 字体、浅深色、输入法、手势和系统返回。用旧 APK 覆盖升级对照五组数据，随后在临时实例重建隔离曲库。4 行 CSV 加入 3 首，其中 1 首待匹配，取消和无有效标题不建单。回环在线首地址 403 后重解析恢复。实测修复同一索引移动后媒体会话与界面标题不一致、关横滑时误入歌词。用本地临时 Cloudy Server 配对时，早期中间包空来源键导致待匹配记录重复；修复回读身份后用同一份同步前合成快照复验，仍为 3 首，调序后服务端第二版顺序一致。测试账号已退出，临时服务授权数 1→0，模拟器与临时服务已结束。
- **边界**。五次 Android 构建分批复验，最终 APK 再验证同步、调序、待匹配、队列和退出，未对最终包重放全部矩阵。未接 ARM64 真机、跨物理设备同步、实体相机扫码或真实在线来源。未穷举系统主题图标、无障碍读屏和安装器升级组合。未将旧缓冲观察归因于待匹配条目。未改业务表、协议或版本，未动私有音源及生产私人云，未提交、推送或发布。

| 本次本地包 | SHA-256 |
|---|---|
| `build/desktop/windows/ux-20261223-03/windows-amd64/Cloudy Music.exe` | `2d15ac467cd0f9c6b01536318103c8a09e08997a058ec4078221be78680990b0` |
| `build/desktop/windows/ux-20261223-03/windows-amd64/cloudy-music-setup-1.0.0-amd64.exe` | `f36024b49c97d21cd4bb709e9fec764d94cc6e70a093efb8dc678b0c6fc07f8d` |
| `build/mobile/android/deliverables/20261223-024058-019/CloudyMusic-android-debug.apk` | `ce9682f3575e5a31d7a90a546fae3de72fd2c0fe4b11d825531696a92cec5391` |
| `build/mobile/android/deliverables/20261223-024058-019/cloudycore-arm64-v8a.aar` | `eb556795cddd12e14be56e1da3865b019748813f3467e3c2afa28c81b6444c2f` |

NSIS 为 x86 引导程序，解包所得播放器与独立 amd64 EXE 逐字节摘要一致。本轮是播放器本地包，未捆绑独立 Cloudy Server。

## 2026-12-22 Android 空曲库排版、添加音乐面板与胶囊底栏

- 按确认的布局重排发现和音乐库空状态。主按钮和音乐库加号共用底部面板，保留私人云直达入口。文案对应现有能力，未增加外链导入、WebDAV 或网盘。短屏且无歌可播时收起私人 FM 卡片。一级页底栏显示歌曲封面和进度环，点按展开，长按播停。
- 本轮证据位于 `build/tests/android-layout-20261222/`。首次编译的图标引用错误已修复。移动 Go 核心与客户端测试、vet、双架构构建和 25 项 JVM 单测通过。APK 和 AAR 均含 arm64-v8a、x86_64，清单摘要及 APK v2 签名验证通过。归档见 `build/mobile/android/deliverables/20261222-174038-684/`，两台模拟器安装后读取的 APK SHA-256 均为 `530fff4e3c97da119c1a8fc4399cbf81ccde362f30051b9bb5aac69211936389`。
- 在 Android 15 x86_64 独立模拟器上检查了浅色和深色、1080×2400 及 840×1550 窗口。初测短屏入口被遮挡、字体放大后卡片不等高，修正后复验 320dp 宽的空状态与 140% 字体的面板。文件夹、歌曲、歌单分别打开对应系统选择器，两个私人云入口进入配对页。未实测选取后的完整导入或云端登录。见 `empty.png`、`sheet.png`、`dark-sheet.png`、`small.png`、`small-font.png`、`cloud*.xml` 与选择器日志。
- 授权扫描两首带内嵌封面的合成 FLAC，实测切歌换封面、长按暂停和继续、点按展开、列表滚动至末尾。删除搜索词 Amber 后冷启动，Blue 保留，Amber 未恢复。见 `cover-blue.png`、`cover-amber.png`、`capsule.png`、`paused.log`、`playing.log`、`player.xml`、`end.png` 与 `history-*.xml`。ARM64 真机仍待验证。
- Windows 沿用上轮 `build/release/desktop-latest-20261222-04/`。上轮单条搜索删除测试及分片结果见 `build/tests/history-cover-20261222/windows-tests.log`。本轮复核交付清单 26 个文件均匹配，未重构建桌面端。

## 2026-12-22 Windows 与 Android 两轮审查修复及分端回归

先完成 Windows 修复和分片回归，再推进 Android。保留 Go/MyGo 与 Kotlin/Compose/Media3 技术栈、既有业务表结构、产品名、版本和历史交付物。未访问生产私人云，未修改私有音源实现，未提交或推送。测试证据根目录为 `build/tests/review-20261222/`。

### Windows 桌面端

- 非当前曲目可从已启用的自定义音源导出歌词。批量下载按实际入队数提示，整批持久化后调度，写入失败撤回新增任务。队列渲染及移除共用五字段曲目标识，清空需确认且可撤销。修复随机播放、退出电台、预载与交叉淡化的状态同步，以及空下载对象和自选歌词删除失败的处理。
- 「我的账号」提供密码、授权设备、即时保存的自动同步和登出。「私人云与同步」管理连接、同步范围、共享音源、备份和服务端部署。清理贴底栏、搜索、歌曲菜单、下载页、本地批量栏、迷你窗口与材质设置中的重复入口。统一页头、播歌按钮、静音操作和浅色警告色，恢复快捷键上下文，提升歌词工具可见性并支持原文、意译、音译轮换。
- Windows amd64 环境下，`gofmt -l main.go cmd internal scripts` 无输出，`go vet`、`go tool mygo vet .`、`internal/player` 和 `internal/privatecloud` 单测通过。MyGo 应用 8 分片初次出现两项迷你窗口失败，调整布局与测试取点后，最终常规回归 **984 通过、63 条件跳过、0 失败**。证据见 `windows.log`、`windows-shards.log`。
- 追加验证使用隔离 SQLite、回环服务、合成曲目及既有交付包只读副本。修复右键静音关闭音量面板、模拟窗口未消费共享音源加载回调、导出测试未先初始化空库的问题。启用截图、缩放与实包导出后 22 项均通过，见 `windows-extra-final.log`、`windows-frames/`。未修改服务端程序或历史校验清单。
- 按当前 `go test -list` 清单与 8 分片记录核对，常规跳过的 63 项中有 **61 项补测通过**（含上述 22 项）。截图批次在 `TestPageGalleryDeleteFrames` 达到默认 10 分钟超时，保留已完成用例的结果，开启所需动效与截图选项后将剩余批次时限调至 60 分钟，17 项全部通过。另用本地桥接程序和回环模拟端点通过歌单授权导入测试。合计 **1,047 项中 1,045 项通过、2 项跳过、0 项失败**。仅 `TestNotchGreetsOnce` 和 `TestNotchGreetingKeptUnderPointer` 限 macOS，Windows 无法验证。详见 `windows-coverage-final.log`、`other-frames.log`、`other-frames-retry.log`、`bridge-fixture.log`。格式、两项 vet、播放器与私人云包复测记录见 `windows-recheck.log`。

### Android 客户端

- 移除旧品牌文案。Media3 按曲目身份延迟解析在线音频，预取与切歌共用请求，地址失效后重新解析一次。改用原队列定位与原位插队，串联首次连接、存活会话恢复、可取消的歌词加载与缓存。仅在实际播放后记录最近播放。
- 本地扫描按 MediaStore 差集清理，补充封面、码率及文件选择器标识处理，保留已有歌词、音频地址与封面。歌单顺序通过 `cloud.exchange_order` 交换，保护分页游标。失效授权回退离线，区分本机断开与服务器名额释放，修正共享客户端误把 HTTP 403 当作 401 的问题。调整凭据、文件与数据库的 I/O 调度，相机退出先解绑再关闭执行器，网络明文默认禁用，仅允许回环例外。
- 使用多层返回栈。播放页支持三键、横滑切歌和下滑收起，迷你条直达队列。每日推荐按日期确定，音乐库按来源分类，与全局搜索独立筛选。按最新反馈将搜索范围收进搜索框右侧漏斗菜单，移除下方常驻分段栏。统一设置、我的、歌单和私人云的入口与提示。音质接入无损优先和高品质，未获底层独立支持的标准省流选项隐藏，旧值按高品质读取。
- `D:\AndroidEnv\` 下使用 JDK 17、SDK 35、NDK 27.2、Gradle 8.11.1。移动核心及客户端 **8 项 Go 测试与 vet 通过**，含回环配对、排序、退出后 401 与拒绝登出 403、音质请求。Gradle **25 项 JVM 单测通过**（应用 20、桥接 5），双架构原生库、Release AAR 和 Debug APK 构建成功。首次整合的未解析引用已修复，最终编译、签名及摘要验证见 `android-final.log`、`junit.log`、`apk.log`。
- **模拟器验证**使用独立 Android 15 x86_64 AVD、3 份合成 WAV 和回环 HTTP 测试音源。验证断网冷启动、音频和相机权限拒绝提示、应用设置入口、播放通知权限请求、扫描 3 首后删除 1 首再扫描余 2 首、播放暂停、媒体键、左右切歌与下滑收起、队列抽屉、新建歌单并加入、搜索范围与多层返回。回环首条地址返回 403 后，观察到第二次解析和正常播放，以及后续自动切换和在线插队。最终归档 APK 复验安装、冷启动、筛选菜单、本地播放与队列。证据见 `final-menu.png`、`final-local.png`、`final-queue.xml`、`final-media.log`、`stream-events.log`、`media-insert.log` 及各操作 XML。
- **待实机验证**包括 ARM64 真机、耳机与音频焦点、锁屏和通知栏手势、实际相机扫码及持续开关、密钥失效恢复、真实授权音源及 Windows 与 Android 跨设备同步和撤权。模拟器与回环验证不代表这些场景已通过。
- 本轮交付在 `build/mobile/android/deliverables/20261222-134345-391/`。双架构 `CloudyMusic-android-debug.apk` 为 95,195,900 字节，SHA-256 为 `c2e0048045e9740f58b9ace6aa0a6309dfa502ff69a42866f7f5d89caaf23423`。同目录含 AAR 与 `SHA256SUMS.txt`，保留历史交付及其原始清单。
- 收尾复核重新执行了 8 项 Go 测试、移动端 vet 和 25 项 JVM 单测，均通过，无跳过。离线 Gradle 检查确认 Debug 构建为最新。逐包核对 APK 和 AAR 均含 `arm64-v8a`、`x86_64` 两份原生库，两个文件的 SHA-256 均与原清单一致，APK v2 签名验证通过。见 `android-recheck.log`、`android-jvm-rerun.log`、`junit-recheck.log` 和 `delivery-recheck.log`。

## 2026-12-22 第四阶段：Android 客户端 v2.1 六屏高保真 UI/UX 重构与功能精修（本地构建与单测通过，待真机实测）

基于 `D:\AndroidEnv\` 全套 D 盘开发环境（JDK 17、Android SDK 35、Build-Tools 35.0.0、Platform-Tools、NDK `27.2.12479018`、Gradle 8.11.1），严格按已定稿 v2.1 六屏高保真概念设计稿完成 Android 客户端全面 UI/UX 重构与功能精修，未执行 `git commit` / `git push`，未改动 `D:\Cloudy-Sources`，未修改任何 Windows 桌面端、Cloudy Server 代码与历史证据。

- **桌面端 1:1 主题与材质引擎（`CloudyTheme.kt`、`CoverPalette.kt`、`MusicModels.kt`）**：
  - 默认主题色校准为桌面端**经典红**（浅色 `#E14249` / 深色 `#F0585B`），完整支持 **8 种桌面预设主题色**（经典红/陶土/琥珀/青草/湖水/海蓝/紫罗兰/玫瑰）+ **跟随封面动态取色** + `2.8%~3.6%` 画布呼吸轻染 + WCAG AA `inkOnAccent` 自动对比度。
  - 支持 **浅色（`#FFFFFF`）/ 深色（`#141416`）/ 跟随系统** 与 **纯色 / 柔和磨砂 / 通透玻璃** 三档材质实时切换并持久化至 SQLite `kv_state`，严守四档圆角（`8/14/20/26/999dp`）与 `tnum` 等宽数字，提取并复用桌面端双态 Cloudy 渐变图标（`ic_cloudy_brand_light.png` / `ic_cloudy_brand_dark.png`）。
- **六屏高保真重构与全功能零缩水连通**：
  - **底栏与导航**：主页面重构为酷狗概念版同款**全宽边到边玻璃底栏**（左 `发现` — 中旋转圆形封面唱片带极细主题色进度环 — 右 `我的`，零多余角标）；歌单详情子页底部采用桌面同源悬浮迷你播放胶囊条。
  - **① 发现页**：顶部 `发现 / 音乐库 / 私人FM` + 搜索与一键浅/深色切换；磨砂层叠「私人 FM」双唱片卡片（一键漫游播放）；去噪版「每日推荐」（直出标题与播放键、纤细 `SQ / Hi-Res` 描边标 + `歌手 · 专辑`）；底部无框三列「常听专辑」画廊；空库提供扫描本机/SAF 选歌/导入歌单/连接私人云一站式引导。
  - **② 沉浸播放页（恒定 `onDark`）**：移除遮挡左下角无损胶囊；实现默认开启的**下滑切下一首 / 上滑切上一首**跟手手势（左上角 `⌄` 独立收起零冲突，设置页可开关）；右下角「换景」方键一键切换 **换景（大气无遮挡氛围 + 呼吸大字歌词）/ 经典黑胶（微沟槽唱片 + 右上机械枢轴唱针 + 单行歌词）/ 流光逐字歌词（Go 共享核心逐字时间轴高亮 + 边缘渐隐）**；底部集成单行进度条、播停/下一首、队列抽屉、红心、跨端接续与更多菜单。
  - **③ 我的页**：顶部 `我的 / 听歌统计` + 扫码与设置键；单一精简三态身份卡（不显示多余「普通成员」标签）；2×2 柔彩大数字矩阵前置（我喜欢 / 最近播放[带探出封面] / 本地音乐 / 无损本地）；酷狗概念版同款 **`^ 我创建的歌单 N  +  ☰`** 折叠标题与内联管理；底部单行「音源管理」入口。
  - **④ 音乐库与全站搜索**：胶囊搜索框（支持本地 + 声明式音源联合搜索并可切换 `全部源 / 仅本地 / 声明式源`）+ 30dp 桌面分段（专辑 / 歌曲 / 歌手 / 目录）+ 2×2 专辑画廊与快捷 `+` 扫描/导入入口。
  - **⑤ 歌单详情页**：弥散头图 + 实心主题色「播放全部」/ SQLite 持久化「调序」/「导入」胶囊 + `tnum` 序号曲目行 + 歌单内筛选与 M3U8 剪贴板导出。
  - **⑥ 外观、私人云与音源设置页**：1:1 复刻桌面端单列分组卡片（外观三段、8 色+封面取色圆点行、三档材质缩略预览卡、私人云管理与扫码入口、声明式音源管理、音质偏好、默认舞台与「播放页下滑切下一首」开关），完整保留私人云全生命周期（Keystore AES-256-GCM、扫码/6位码/8位密码/一次性重置码/上限提额/审批轮询/设备管理/双向同步冲突提示）与声明式音源（Ed25519 验签/启停/卸载/严禁 LX 脚本）。
- **本轮构建与自动化测试结果（严格区分已验证与待真机实测）**：
  - **已通过**：执行 `.\scripts\mobile\build-android.ps1` 全流程零错误零 Kotlin 警告通过：`mobile/core` 与 `mobile/client` Go 单测与 `go vet` 全绿；`libcloudycore.so`（`arm64-v8a` + `x86_64`）交叉编译通过；Gradle `:cloudycore:testDebugUnitTest`（3 项）与 `:app:testDebugUnitTest`（5 项）全部通过；`:cloudycore:assembleRelease` 与 `:app:assembleDebug` 构建成功。
  - **最新归档产物（`build/mobile/android/deliverables/`）**：
    - `CloudyMusic-android-arm64-debug.apk`（`88,461,433 B`，SHA-256 `5c27b6be8aee6f0d6c411054dfe978134851bda65519865bf7ea779d6e969e42`，已含全局控件精修、独立搜索页与 SAF 本地文件夹递归导入）
    - 同步经用户授权精修 `internal/serverui/` 管理器排版并输出最新电脑端交付包 `build/release/desktop-latest-20261222-02/`（已通过载荷与 NSIS 安装包校验）。
    - `cloudycore-arm64-v8a.aar`（`6,565,091 B`，SHA-256 `f1881df35b669b7ed0c5df3aa2bc63a982b77934df427761c22d44f22c8cc94e`）
    - `SHA256SUMS.txt` 已同步刷新。
  - **待真机实测（如实标注）**：宿主机无已连接 Android 真机，真机安装冷启动、本地音频扫描与播放、通知栏/锁屏控制、耳机拔插暂停、下滑切歌与三舞台动画手感、扫码配对及与 Windows 端双向同步与撤权等 L2/L3 场景待真机实测。

## 2026-12-22 第四阶段：Android 客户端完整开发与 3 轮专项 UI 精修（本地构建与单测通过，待真机实测）

基于 `D:\AndroidEnv\` 全套 D 盘开发环境（JDK 17、Android SDK 35、Build-Tools 35.0.0、Platform-Tools、NDK `27.2.12479018`、Gradle 8.11.1），未执行 `git commit` / `git push`，未改动 `D:\Cloudy-Sources`，未修改任何 Windows 桌面端、Cloudy Server 代码与历史证据。构建与使用说明已同步更新至 [Android 客户端文档](mobile/android.md)，可复现构建脚本位于 `scripts/mobile/build-android.ps1`，归档产物位于 `build/mobile/android/deliverables/`。

- **Go 共享核心与 Android AAR 桥接（`mobile/core/`、`mobile/android/cloudycore/`）**：
  - 新建 `mobile/core/core.go` 与 `mobile/core/jni/main.go`（`c-shared` + JNI），直接复用 `internal/privatecloud`、`internal/lyrics`、`internal/sourcepack`、`internal/customsource`、`internal/playlistimport`、`internal/model`；显式拦截并排除 Windows 专属子进程 LX 脚本引擎。
  - 通过 NDK 27.2 交叉编译 `arm64-v8a` `libcloudycore.so`（`8,022,280 B`），封装为 `:cloudycore` Android Library 模块产出 `cloudycore-arm64-v8a.aar`（`3,169,412 B`，SHA-256 `149d065f0a7cfc19aa4c4b54922bd8fd235300b31560796dc46c5e8ab24c57c3`）。
- **Android 原生客户端完整功能（`mobile/android/app/`，Kotlin + Jetpack Compose + Material 3 + Media3）**：
  - **离线独立曲库与播放**：`LocalAudioScanner`（Scoped Storage `MediaStore` + SAF 多选导入）、离线 SQLite `CloudyDatabase`（曲库/收藏/歌单/最近播放/待传操作队列/冲突记录/队列进度持久化）、`CloudyPlaybackService`（Media3 `ExoPlayer` + `MediaSessionService` + 音频焦点 + 耳机拔插自动暂停 + 通知栏/锁屏控制）、`PlaybackController`（60ms 平滑时钟、队列管理、无缝切歌、进度恢复、声明式流解析与 Go 逐字歌词解析）。
  - **私人云可选接入与家庭账号体系**：`SecureCredentialStore`（Android Keystore `AES/GCM/NoPadding` 硬件加密凭据）、离线 CameraX + ZXing `QrScannerScreen` 扫码配对、6 位短期码、账号密码登录与一次性重置码、设备上限拦截与提额申请、新设备审批实时轮询与已授权设备确认、「我的账号 / 我的设备」管理、与 Windows 端双向歌单/收藏同步及冲突提示。
  - **兼容声明式音源与歌单导入**：Ed25519 验签预览、启停/卸载、声明式搜索与播放解析；M3U8/CSV/JSON/TXT 离线歌单解析预览与导入。
- **酷狗概念版参考视觉与 3 轮强制专项 UI/UX 精修**：
  - **第一轮精修**：校准深邃暗黑/纯净浅色双主题 WCAG AA 对比度（`inkMuted`/`accent`/`vinylGold`）、引入等宽数字 `tnum` 消除进度时间抖动、补齐全面屏 Edge-to-Edge 动态状态栏/导航栏图标反色（随主题与播放页/扫码页自动切换）、歌库分段胶囊升级横向滚动适配 360dp 小屏。
  - **第二轮精修**：播放页专辑氛围背景升级 `animateColorAsState` 液态切歌过渡、黑胶唱针修正为真实右上机械枢轴旋转、极简大封面呼吸缩放与柔和彩色投影、逐字歌词页增加上下边缘渐隐遮罩与平滑逐字插值高亮及手动滚动暂停自动跟随、封面/黑胶舞台增加单行歌词轻触入口、悬浮迷你播放条与毛玻璃底部导航增加高光描边与防遮挡留白。
  - **第三轮精修**：新增脉冲加载骨架屏 `TrackRowSkeleton` 替代生硬菊花、全列表补齐稳定 `key` 保障滑动流畅度、为删除歌单/卸载音源/退出私人云补齐无害二次确认弹窗清零反人类误触、为空状态居中排版并在播放/收藏核心按钮增加触觉反馈。
- **自动化验证与交付产物（严格区分已验证与待真机实测）**：
  - **已通过**：`mobile/core`（4 项）与 `mobile/client`（3 项）Go 主机单测 + `go vet` 全绿；Android `:cloudycore:testDebugUnitTest`（3 项）与 `:app:testDebugUnitTest`（3 项）全绿；Gradle `:cloudycore:assembleRelease` 与 `:app:assembleDebug` 零错误零 Kotlin 警告通过；主仓 `gofmt -l main.go cmd internal scripts` 0 差异、`git diff --check` 0 错。
  - **交付 APK**：`build/mobile/android/deliverables/CloudyMusic-android-arm64-debug.apk`（`78,409,945 B`，SHA-256 `e757594163f1c43bdb0a760a5fd1fd351a6bde87bff5085c73b6d318e37eee97`），含 `SHA256SUMS.txt`。
  - **待真机实测（如实标注）**：当前宿主机无已连接 Android 真机（`adb devices` 为空），真机安装、断网冷启动、本地播放、锁屏/通知栏控制、耳机拔出暂停、扫码配对及与 Windows 双端双向同步与撤权等 L2/L3 实机场景待真机连接后执行验证。

## 2026-12-22 第零～三阶段全局深度审查、样式交互统一与性能优化收口（本地最终验收完成，受限项已标注）

基线提交 `main @ b336f20`（P3-21～P3-34 家庭账号体系已合入主线），本轮通过 10 路并行全景审查与 10 路无冲突并发精修完成客户端、音频引擎、共享核心、私人云服务端、Windows 原生管理器、零脚本网页后台与脚本/文档的全面缺陷清零与大厂级打磨。本轮未执行 `git commit` / `git push` 或正式发布操作，未改动 `D:\Cloudy-Sources`，未修改任何 SQLite 业务表结构（客户端 v5 / 服务端 `user_version=2`），未删除任何历史候选包与验收证据。原始测试日志归档于 `build/tests/global-polish-20261221/`，独占 100 MB 内存实测归档于 `build/performance/global-polish-20261222/server.json`，最新 UI 快照已通过 `scripts/server/sync-ui-shots.ps1` 刷新至 `build/evidence/latest-ui/`，第 0～3 阶段最终隔离交付候选包位于 `build/release/phase0-3-final-20261222-01/`。

- **服务端核心、安全与 CLI（`internal/privatecloud`、`cmd/*`）**：
  - 根治 4 项 P0 缺陷：收窄 `exchange`/`exchangeOrder`/`exchangeExtras`/`accessProfile`/`handleOwnDevices` 读锁周期消除持 `dbRW.RLock` 期间递归调用 `touchDeviceSeen` 导致的并发死锁；为 `resolveApprovalTx`/`createQuotaRequestTx`/`poll` 等全部事务补齐 `defer tx.Rollback()` 防止单次错误耗尽 `MaxOpenConns(1)` 连接挂死全服；将 `touchDeviceSeen` 后移至鉴权并释放锁之后、限定仅更新合法 `devices` 记录并对 `lastSeen` 设 1024 上限消除未认证库/内存 DoS；将 6 位新成员邀请码纳入 `attempts` 5 次失败暴力破解锁定。
  - 完成 6 项 P1 与全量 P2/P3 收口：补齐 `allow_password` 在登录/改密/重置路径的严格校验；加固一次性密码重置码的 `username` 核对、重签竞态防护与校验前置；实现超时未领取已批准设备的配额与内存令牌自动回收；`/v1/order` 增加 2 MiB 字节分页上限、`/v1/extras` 消除 `playlist_import` 5× 重复解压并补齐 `maybeReleaseMem()`、`OrderUpdate.Validate` 改用零拼接 `map[OrderSong]struct{}`；`BackupWithRetention` 将全表校验移出 `dbRW.Lock()` 并在锁外只读低缓存完成；`filterRestoredAccess` 完整安全回填 `user_policies` 与 `server_defaults`；补齐单用户待审批上限（5 条）与 30 天清理、`CreateUser` 跨表重名/Bidi 检查、`CallLocalBackup` 8 KiB 缓冲与首行状态校验、`localControl.Shutdown` 优雅停机、`bridge` 栈缓冲与元数据缓存、`ValidateExtra` 控制字符（兼容单 `\x00` 歌词偏移分隔符）与 Bidi 校验、`cmd/cloudyd` 与 `cloudyd-ctl` 及 `migrate-library` 健壮性收口。
- **音频与播放引擎（`internal/player`、`automix`、`beat`、`flacframe`、`lyrics`、`cover`）**：
  - 根治 5 项 P0 缺陷：重构播客调速 `SetPodcastSpeed` 经 `playerDecoder.detach()` 同步重建 `audio.Player` 并统一源时间域判定，解决切快误报音频不完整与切慢无法 Seek/续播回零；`automix.Analyzer.ask` 拆分 `kill()->done->wait()` 并在 `proc_windows.go` 挂载 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` 防孤儿进程；`download.hand()` 错误不再被 `finish(nil)` 静默覆盖；`internal/flacframe` 拦截 16-bit `BlockSize=0xFFFF`、无符号下溢、超大 `partOrder`、`0xFF` 首字节及 `BitsPerSample` 越界，同步移除每帧刷屏日志并在帧头校验后断开冗余 CRC-8；`finish()` 删除损坏缓存前同步关闭 `out` 防并发释放 COM，补齐 `mf_windows.go` 1/2/4/5 参回调与 64 次空包上限。
  - 修复全部 P1/P2：基于 `queueIdentity` FNV-1a 哈希消除本地/自定义音源 stem 缓存碰撞；`Player.Clear()` 清理 `pre`/过渡态；`measureWave` 取消不缓存半残波形；`activeTails` 计数守护 `SetSoftClip`；`crossTo` 同步 `deck.join` 实际帧；修正 `stems.go` `fall()` 等功率 `cos` 曲线与打开失败降级；`mfStream`/`dsdStream` 补齐 `rebuffer`；修复 `lyrics` 小数溢出/KRC&TTML 排序/TTML 纯文本 `<p>` 与嵌套 `<span>`/`foldSameTime`/YRC `(` 截断及 O(1) 对齐；热路径解码切片复用、Nyquist 低采样率上限、8D 空间单滤波器去爆音、`cover` 幂等 `Sized` 与 `Stat` 预检。
- **共享核心与数据层（`internal/{atomicfile,library,local,download,history,recommend,playlistimport,model,syncclient}`）**：
  - 根治 3 项 P0：XLSX 列号 1024 上限与跨 part 64 MiB 解压预算防 OOM；DSDIFF `.dff` 负数 chunk 防死循环；下载模板全量 `clean(out)` + `filepath.Rel` 防目录穿越及 Windows 保留设备名保护。
  - 修复全部 P1/P2：新增 `atomicfile.WriteFile`（含 errno 33/1224）统一原子写 `WriteTags`/`SaveQueueFile`/`history`；`library` 清理孤儿候选、`RestoreSnapshot` 完整保留导入歌单与重复曲目、`SQLiteDSN` 转义与连接级 `_pragma`、`MigrateIdentityKeys` 追踪已删行、`ApplyTrackMutation`/`MergeRecent` 降至 $O(N+M)$、`HasTemporaryCovers` 字节预筛；统一 `model.Track` 本地/自建音源身份与 `history` 听歌账本自建音源统计；修复 FM 活跃队列脱节与内容哈希拉黑检测、`NormText` 全角顺序与 `LosslessPath` 完整格式；修复 `playlistimport` 全格式 `capEntries`、网易云 `/#/playlist` Hash 链接、连续 `#EXTINF` 与百万级 `Replacer` 分配；修复 ID3v2.4 帧级反同步/DLI/GBK 解码与 FLAC/WMA/MP4/ADTS 热路径 I/O；修复 `syncclient` `ComputeRestoredScope` 保留「我喜欢的音乐」名称与 `secret_windows` 覆盖前先验密。
- **桌面客户端（`internal/app`）主界面、账号/设置、音源导入与性能系统集成**：
  - **关键 P0 根治**：全部 6 套「我的账号」弹窗与配对二维码弹窗改用 `open` + `dialogProgress` 延迟清空，根治默认动效（`motionFull`/`motionLite`）关闭时 100% 空指针崩溃；拆分 30 秒静默自动同步轻探测与独立 `autosync-*.sqlite` 轮转，杜绝 5 分钟冲毁全部用户手动备份与 30 秒弹窗刷屏；歌单批量匹配本地库扫描降至 $O(N+M)$ 消除 UI 主线程冻结；修复重导与云同步误保自动匹配曲目导致删歌失效与跨端复活；修复桥接生命周期竞态/孤儿进程/8 KiB 有界 `Stderr` 与 Linux/macOS 权限；补齐应用退出清理（ONNX 子进程、字幕识别器、3 个 `HWINEVENTHOOK` 钩子、`WINEVENT_SKIPOWNPROCESS`、浮窗与全部定时器）以及托盘弹窗仅截取自身矩形消除 33 MB 4K 整屏 BitBlt 与左利手鼠标 Bug。
  - **视觉/交互大厂级精修与性能**：修正全站 `faint > muted` 层级倒挂；修复 `volumeButton` `onDark` 与边界钳制；歌曲行固定操作槽位彻底消除 Hover 112px 横跳；默认 `MainGlass && !TopVeil` 补顶栏无色带 `scrollEdgeFade`；恢复迷你窗本地音乐喜欢与去硬编码色；恢复吸顶 `playlistTop`（滚动驱动零拖尾帧）；修复菜单打开清除旧 `growKeep` 高度截断与 Toast/菜单 Z 序；补齐拖动进度实时时间、`Space`/`Esc` 门控与焦点管理、设置 48px 行高与三档按钮语义、提额上限统一 `1000` 消除 20/20 死锁、已授权设备审批感知与自动刷新、浅色 `warnInk`/`okInk` WCAG AA 对比度、移除硬编码版本号与 `USERPROFILE`、消除暂停空闲 CPU 唤醒、释放重型舞台/封面缓存及分数 DPI 浮窗 `OnMove` 死循环。
- **三端界面统一（Windows 原生管理器 `internal/serverui` + 零脚本网页后台 `adminweb.html`）与脚本/文档收口**：
  - **Windows 原生管理器**：重构全界面按钮语义（中性次胶囊 / 实心主 CTA / 审批翡翠绿「允许」+ 柔和危险「拒绝」/ 确认态实心红 / 禁用态中性高可读令牌）；Toast 迁至内容区底部居中彻底消除遮挡侧栏与顶栏；修复 `launch()` `StdinPipe` 写完即擦除密码并释放进程句柄；窄窗导航升级 2×4 固定等宽网格；移除顶级页「外网与部署」多余 `< 返回`；步进器上限放宽至 `1000`；`space_windows.go` 支持 6 位小数 MB 配额与昵称显示；补齐 Caddy 14 路由 4 档限流与 Nginx 加固指令。
  - **零脚本网页管理后台**：保持零 JS 与严格 CSP；主色/审批翡翠绿/靛蓝管理员徽章/克制危险态彻底分流；全线亮暗 token 达 WCAG AA（≥4.5:1）；纯 CSS 苹果 44×26 Switch 开关、自定义下拉框与一体投递条；Hero 升级 4 卡对称 KPI 网格 + 中文化运行时长；前置「邀请新成员」并折叠预建账号；桌面端吸顶导航 + 纯 CSS `:has()` 实时激活态 + `:target` 高亮 + 零 JS 可关闭 `.flash`；移动端 3×2 网格与 ≥40px 触控热区；邀请弹窗 1366×768 一屏完整呈现。
  - **脚本隐私与文档收口**：清除 `payload_verify.go` 与 `candidate.ps1` 硬编码开发机路径；修复 `manage-server.ps1` 崩溃与引号/IPv6、`windows-candidate.ps1` 幂等复跑、`sync-ui-shots.ps1` 临时目录与完整全页截屏；对齐 `Dockerfile` Go `1.27.5` 与 `cloudy-server.service` 默认目录；同步全部运维与使用手册至 14 路由与 8 位个人密码。
- **全量回归、实包验收、UI 视觉复核与 100 MB 内存预算终验**：
  - **静态与跨平台**：`gofmt -l main.go cmd internal scripts` 0 差异、`git diff --check` 0 错、Windows / Linux / macOS 三端 `go vet` 与 `go tool mygo vet .` 全部通过；Linux/macOS 四架构交叉构建与 `mobile/` 测试及 `android/arm64` 编译全部通过。
  - **单元测试全绿**：全部 **56 个非 `app` 包** `go test -count=1` 100% 通过；`internal/app` 8 分片 **974 通过、63 跳过、0 失败**（总计 **1,037** 项，净增 32 项新回归用例全绿）。
  - **UI 快照刷新与目视验收**：`sync-ui-shots.ps1` 刷新 `build/evidence/latest-ui/` 全部网页后台（14 张，6 档视口亮暗双主题 `scrollWidth <= innerWidth` 0 溢出）与 Windows 原生管理器/向导/生命周期实拍图，目视核验全屏完整、零遮挡、无「普通成员」标签。
  - **重新打包与实包联调（`go1.27.5`，`build/release/phase0-3-final-20261222-01/`）**：Windows 26/26 `SHA256SUMS.txt`、`Cloudy-Music-Setup.exe`（`42.37 MB`）、便携版与独立服务端 16/16 载荷逐字节一致；Linux `amd64`/`arm64` `.tar.gz` 通过 `tarpack -verify`；载荷校验（`buildproof -verify-candidate`、`candidate.ps1 -InventoryOnly`、`sandbox/TestReadOnlyCandidate`）3/3 PASS、`internal/serverui` 实包 65/65 PASS、`scripts/acceptance` 7 项核心实包联调 7/7 PASS（含 `TestPackagedAccounts`、`TestTunnelCurrent`、`TestPackagedWelcomeImport`、`TestWindowsUserSoak` 15s / 60 轮 / 240 同步 / 1 份校验备份），总计 **75/75 PASS（0 SKIP、0 FAIL）**。
  - **服务端 100 MB 内存硬预算复测**：独占执行 `scripts/server/measure` + `-verify`（900 采样、`SkippedTicks=0`、`Incomplete=0`、`Empty=0`、`MaxGapUS=16,220 us`），合计工作集峰值 **`81,723,392` B**（`81.72 MB`）、合计私有内存峰值 **`56,442,880` B**（`56.44 MB`），均严格 ≤ 100,000,000 B 且较前序批次进一步下降（关闭管理窗口后回落至 `31.27 MB / 25.35 MB`）。
  - **环境受限未测项（如实标注）**：双物理机实机验收（E2/E9）、真实公网/局域网反代与外部隧道联调、真实 Linux/Docker/NAS 容器运行与持久化重建、2 核 2 GiB 参考服务器实测、24 小时连续不间断长稳、Windows Sandbox 交互式装卸向导、`go test -race`（本机无 `gcc`）、商业代码签名及非开发者独立走查仍受宿主机环境限制，保持待验证状态。

## 2026-12-21 第三阶段补充专项：P3-21～P3-34 家庭账号与设备授权体系（本地验收完成，受限项已标注）

基线提交 `main @ 8d6cd4f`（P3-14～P3-20 已完成），本轮未执行 `git commit` / `git push` 或正式发布操作，未改动 `D:\Cloudy-Sources`，未删除任何历史构建包与验收证据（`build/release/phase2-candidate-20261221-01/`、`phase3-candidate-20261221-01/`、`phase3-final-20261221-01/` 与 `build/evidence/phase*` 完好保留）。本批次原始测试日志归档于 `build/tests/phase3-family-auth-20261221/`，候选交付包与性能报告位于 `build/release/phase3-family-auth-20261221-01/`，当前开发态 UI 快照已通过 `scripts/server/sync-ui-shots.ps1` 刷新至 `build/evidence/latest-ui/`。

- **服务端核心账号、配额、审批与防接管体系（`internal/privatecloud`）**：
  - 新增 `internal/privatecloud/family_auth.go`，在保留 SQLite `user_version=2` 与既有 `v0→v2` 迁移/完整性校验的基础上，新增 `server_defaults`（`public_registration=0` 数据库级约束、默认新成员设备上限 `2` 台、默认新设备审批模式 `device`「已授权设备确认」、默认允许自行移除旧设备与允许密码登录）、`user_policies`（按成员独立存储昵称、登录用户名、加入时间、设备上限、审批策略、自移除/密码开关，修改全局默认值不覆盖已有成员配置）、`device_meta`（平台、授权时间与 60s 节流 `last_seen_at` 在线窗口，独立于已授权名额与存储配额统计）与 `approval_requests`（新设备授权与提额申请持久化，已批准待领取设备令牌仅内存短时暂存并在首次轮询领取后立即销毁，绝不落盘进 SQLite 或备份）。
  - 个人账号密码最短长度统一调整为 **8 位**（`MinPasswordLength = 8`），与网页管理后台口令保持独立；管理员无法查看用户原始密码，新增一次性密码重置授权（`IssuePasswordReset` / `RST-XXXXXX` + `#reset-<token>`，15 分钟单次有效、内存态不入库、重置成功清除登录限流）。
  - 严格区分「新成员首次邀请」（`InviteMember`：支持预设昵称、设备上限、可设密码/仅配对，生成二维码 + 6 位短期码 + `#register-<token>`，支持首次加入后弹窗可选设账号密码或「暂时跳过」，日后经受信任设备凭据通过 `SetInitialPassword` 补设）与「已有成员添加设备」（普通配对 `FirstJoin=false, CanSetPassword=false`，绝不提示重新建号，服务端 `set-password` 对已设密码账号返回 `409 ErrPasswordAlreadySet` 防接管）。
  - 服务端单事务强制校验设备上限与三种审批策略（`device` 已授权设备确认、`admin` 管理员审批、`self` 成员自主管理）：密码登录（`/v1/login`）、自发配对码/链接、管理员设备邀请均不可绕过设备上限与审批策略；并发加设备防超额；管理员调低设备上限时启用**降额保护**（不自动踢出已有设备，提示超额并阻止继续新增授权，由管理员手动撤销）。
  - 新增两条 4096 B 业务路由 `POST /v1/account` 与 `POST /v1/account-recovery` 及 8 条本地控制通道端点；同步更新 `tunnel.go`、`Caddyfile.example`、`nginx.conf.example`、`WINDOWS-HTTPS.md`、`internal/serverui/logs_windows.go`、`rehearsal/proxy.py` 与 `scripts/server/reverse_proxy_test.go`（14 路由 AST 一致性校验全绿）；同步扩展 `backup.go` 备份结构校验、状态指纹与回滚过滤。
- **三端极简原生界面对齐（并行实现，零「普通成员」多余标签）**：
  - **桌面客户端（`internal/app`）**：左侧导航栏底部「音源管理」下方新增三态「我的账号」卡片（本地离线 / 已同步未设密码 / 已同步完整账号）；新增「我的账号」设置页与「我的设备」子页（单列极简分组卡片，仅管理员显示「管理员」徽章，不提供普通用户自定义空间配额入口，支持昵称编辑、补设/修改 8 位密码、设备改名、内联二次确认移除旧设备、自动同步与退出登录释放本机名额）；补齐 6 套弹窗（首次加入可选设账号密码、补设/修改密码、一次性重置码重置密码、达到设备上限拦截与提额申请、等待审批自动轮询、已授权设备确认新设备登录请求）；修复 `ui_independent.go` 圆角守卫（`.Radius(14)`）。
  - **Windows 服务端原生管理器（`internal/serverui`）**：侧栏新增带待办红点计数的「审批请求」页（`approvals_windows.go`）；成员列表采用单列卡片并支持配置上限/方式的一次性「邀请新成员」；成员详情页（`member_windows.go`）采用步进器/不限开关 + 三档行内分段胶囊（`管理员审批`/`已授权设备`/`自主管理`）+ 降额保护告警脚注 + 设备在线状态与撤销 + 空间管理 + 一次性密码重置码；设置页新增「新成员默认规则」（公开注册锁定关闭）。
  - **网页管理后台（`internal/privatecloud/adminweb.html` + `adminweb.go` + `admin_users.go`）**：保持零脚本液态玻璃风格与 CSP，与原生管理器 1:1 能力对齐（顶栏分段导航新增「审批」与「默认策略」、成员行配额徽章与降额保护提示、策略/容量/设备/同步抽屉、待审批列表、新成员默认策略表单、独立居中成员邀请与一次性重置码二维码页）。
- **自动化测试、静态检查、UI 快照与实包联调验证**：
  - **静态检查与跨平台构建**：`gofmt -l main.go cmd internal scripts` 0 差异、`git diff --check` 0 错、Windows / Linux / macOS 三端 `go vet` 与 `go tool mygo vet .` 全部通过；Linux/macOS `amd64`/`arm64` 四架构 `go build ./...`、`mobile/` 主机测试与 `mobile/client` `android/arm64` 编译全部通过。
  - **全仓单测与回归**：全仓 **58 个非 `app` 包** `go test -count=1` 全部通过（含新增 `family_auth_test.go`、`adminweb_test.go` 家庭账号用例、`member_approvals_windows_test.go` 5 项用例与 14 路由反代 AST 回归）；`internal/app` 8 分片共 **1,005 项**顶层用例全部通过（0 失败，净增 6 项桌面账号/设备/防接管测试）。
  - **UI 快照刷新与视觉复核**：执行 `scripts/server/sync-ui-shots.ps1` 刷新 `build/evidence/latest-ui/` 共 **69 张** PNG（网页管理后台 14 张全 6 档视口亮暗双主题 `scrollWidth <= innerWidth` 0 溢出 + Windows 原生管理器/向导/生命周期 55 张），目视抽检确认无溢出、无「普通成员」标签、单列卡片清晰可读。
  - **重新打包与实包联调**：在隔离目录 `build/release/phase3-family-auth-20261221-01/` 构建 Windows 候选包（26/26 `SHA256SUMS.txt`、`Cloudy-Music-Setup.exe` `40.27 MB`、便携版与独立服务端 7z 逐字节一致，通过 `buildproof -verify-candidate`、`candidate.ps1 -InventoryOnly` 与 `sandbox/TestReadOnlyCandidate`）及 Linux `amd64`/`arm64` `.tar.gz`（均通过 `tarpack -verify`）。实包验收全绿：`candidate.ps1` 13/13 PASS、`internal/serverui` + `cmd/cloudy-server` + `cmd/cloudyd` 58/58 PASS（0 SKIP、0 FAIL）、`scripts/acceptance` 21 PASS / 5 SKIP（外部夹具或 5.5m 实时队列）/ 0 FAIL（含 `TestPackagedAccounts` 真实设备确认登录+2/2 满额拦截+提额审批闭环、`TestTunnelCurrent` TLS 隧道下 `/v1/account` 与 `/v1/account-recovery` 审批闭环、`TestWindowsUserSoak` 15s / 59 轮 / 236 同步 / 1 份校验备份）。
  - **服务端多进程 100 MB 硬性预算复测**：候选包 `Windows/Server/` 三份二进制通过 `scripts/server/measure` 与离线 `-verify` 核验（892 采样、`SkippedTicks=0`、`Incomplete=0`、`Unobserved=0`、`MaxGapUS=12,599 us`），合计工作集峰值 **`82,022,400` B**、合计私有内存峰值 **`56,815,616` B**（均 ≤ 100,000,000 B；关闭管理窗口后回落至 `31.47 MB / 25.33 MB`）。
  - **环境受限未测项（如实标注）**：双物理机验收（E2/E9）、真实公网/局域网反代与隧道联调、真实 Linux/Docker/NAS 容器运行、24 小时连续长稳、2 核 2 GiB 参考服务器实测、Windows Sandbox 交互式向导与正式代码签名仍受当前宿主机环境限制，保持待验证状态。

## 2026-12-21 第三阶段收尾：P3-14～P3-20 交付缺陷修复、部署完善与最终独立验收（本地闭环完成，受限项已标注）

基线提交 `main @ 3bc6397`（含阶段三主开发提交 `261eea8`），本轮收尾未执行 `git commit` / `git push` 或正式发布操作，未改动 `D:\Cloudy-Sources`，未删除历史候选包与证据（`build/release/phase3-candidate-20261221-01/`、`build/tests/phase3-review-20261221-191723/` 完好保留），未启动第四阶段或移动端开发。完整复核记录见 [第三阶段收尾最终独立复核报告](testing/phase-3-final-review.md)、[服务端性能与资源预算实测](testing/phase-3-performance.md) 与 [第三阶段最终验收报告](testing/phase-3-report.md)；本批次原始证据归档于 `build/tests/phase3-final-20261221-01/`、`build/performance/phase3-final-20261221-01/` 与 `build/evidence/phase3-final-20261221-01/`。

- **P3-14 & P3-15（安装器缺失服务端根治与统一快照构建）**：
  - 查明原安装器（`31.5 MB`）缺失 `Server/*` 的根因为原候选包因本机仅 PowerShell 5.1 绕过了 `scripts/windows-candidate.ps1`，且构建顺序颠倒（先编 NSIS 安装器、后编服务端）并后续局部覆盖。
  - 修复 `scripts/windows-candidate.ps1`、`scripts/acceptance/candidate.ps1`、`scripts/acceptance/sandbox/prepare.ps1` 兼容 PowerShell 5.1 与 7+（含 UTF-8 读取与标准正斜杠 ZIP 写入）；新增 `-AllowWorkingTreeSnapshot` 隔离源码快照构建模式与 `scripts/buildproof/payload_verify.go`（`-verify-candidate` 自动调用 `7z.exe` 解包校验 NSIS 16/16 载荷与便携/独立包逐字节一致），并新增 6 项构建回归单测（`payload_verify_test.go` 覆盖缺组件、混旧版、摘要不符、完整通过）。
  - 最终交付包 `build/release/phase3-final-20261221-01/` 采用分层结构：`Windows/` 严格符合 `candidate.ps1` 26 项契约并通过 `-InventoryOnly` 与 `sandbox/TestReadOnlyCandidate`；`Cloudy-Music-Setup.exe`（`40.1 MB`）7z 独立解包确认 16/16 应用载荷（含全部 6 个 `Server/*` 组件）与便携版、`Player/`、`Server/` 100% 哈希一致；Windows 与 Linux `amd64`/`arm64` `cloudyd` 均逐字节内嵌最新液态玻璃 `adminweb.html`（`26,870 B`）。
- **P3-16、P3-17、P3-18 与 Linux 打包权限修复**：
  - **Docker/Compose（P3-16）**：以 `scripts/server/docker/Dockerfile.dockerignore` 替换失效的 `.dockerignore`；`Dockerfile` 对齐 `golang:1.27.3-alpine` 与 `alpine:3.21`、非 root `10001:10001`、`/run/secrets` 与 `TMPDIR=/tmp`；新增面向普通用户/NAS 的无源码预编译构建 `Dockerfile.prebuilt`、`docker-compose.example.yml`（默认 `image: cloudy-server:local`，`read_only: true`、`/tmp:64m` tmpfs）与开发者源码构建 `docker-compose.build.yml`（配合 `--project-directory .`）及 `.env.example`（`.gitignore` 放行 `!.env.example`）。
  - **反向代理一致性（P3-17）**：修复 `internal/serverui/logs_windows.go` `reverseProxyNginx` `location` 块漏配 4 条路由的高危缺陷；统一 `Caddyfile.example`、`nginx.conf.example`（移除 `C:/certs/` 硬编码、补 `http2 on;`）、`WINDOWS-HTTPS.md`、`rehearsal/proxy.py` 覆盖全部 12 个 `POST /v1/*` 路由及分级上限（4k/1k/1m/2m），绝不转发 `/healthz`/`/admin`/`/control`；新增 AST 路由一致性回归测试 `scripts/server/reverse_proxy_test.go`。
  - **NAS 与 Docker 网页管理（P3-18）**：全面重构 `docs/deployment/nas.md`、`docker.md` 与 `docs/server/web-admin.md`，消除桥接网络 `127.0.0.1:19764` 回环隔离不可达错误，确立 Bridge + 容器内 TLS + `chown 10001:10001` + `127.0.0.1:19764:19764` + SSH 隧道推荐方案及 `network_mode: host` 备选方案，覆盖普通 Linux Docker、Compose、群晖、威联通与其他兼容 NAS 11 项完整教程。
  - **Linux `tar.gz` 权限与运维脚本**：新增纯 Go POSIX 打包与校验工具 `scripts/server/linux/tarpack/`（6 项单测通过），固化目录/可执行文件 `0755`、文本 `0644` 与纯 LF 换行；增强 `manage-server.sh` 安全解析 env 文件并修复 `df` 管道 `|| true`；统一 `linux.md` 与 `README-LINUX.txt` 权限为 `chown root:cloudy` + `chmod 0640`。
- **P3-19 最终批次性能与资源预算重测**：
  - 使用最终交付包 `Windows/Server/` 三份二进制独占执行 `scripts/server/measure` 与 `-verify`：914 采样、`SkippedTicks = 0`、`Incomplete = 0`、`Unobserved = 0`、`MaxGapUS = 15,317 us`，多进程同时刻合计工作集峰值 **`81,133,568` 字节**、合计私有内存峰值 **`56,934,400` 字节**（均 ≤ 100,000,000 B），三份可执行文件 SHA-256 离线核验 100% 吻合；同步修正 `docs/testing/phase-3-performance.md` 与 `docs/architecture/platform-matrix.md` 过期数据。
- **P3-20 全量回归、实包验收与双路独立复核**：
  - `git diff --check`、`gofmt`、Windows/Linux/macOS `go vet`、`go tool mygo vet .`、Linux/macOS 四架构交叉构建、`mobile/` 主机测试与 `android/arm64` 编译、全仓 56 个非 `app` 包 `go test -count=1` 全部 100% 通过。
  - `internal/app` 8 分片回归：**936 通过、63 跳过、0 失败**（与基线完全一致）。
  - 最终交付包实包验收 **14/14 真实 PASS、0 SKIP、0 FAIL**（含 `TestHeadlessBinary`、`TestAdminBinary`、`TestBackgroundEntry`、`TestManagerLifecycle`、`TestPackagedAccounts`、`TestCloudydBackupRestoreAndOldProtocol`、`TestPackagedRestoreScope`、`TestPackagedRestoreConcurrent`、`TestPackaged`、`TestPackagedFourProfiles`、`TestPackagedWelcomeImport`、`TestPackagedServerLaunch`、`TestTunnelCurrent`、`TestWindowsUserSoak` 30.14s / 118 轮 / 472 次同步 / 2 份已校验备份）；Web 后台端到端表单验证全绿，并通过 Edge CDP 实拍 **14 张**高清液态玻璃全页截图（登录页/已登录含用户与备份的仪表板/配对码二维码，亮暗双主题，全 6 档视口 `overflow=False`）及 **53 张**最新 Windows 原生管理器/向导/生命周期实拍图（均已归档至 `build/evidence/phase3-final-20261221-01/` 与交付包 `Evidence/`，历史 `build/evidence/phase3-20261221/` 截图原样保留未删）。
  - **双路独立审计闭环**：独立审计 V1（载荷/哈希/日志/边界）结论 **PASS（0 缺陷）**；独立审计 V2（Linux/Docker/NAS/反代/文档）检出 3 项 P1（`docker-compose.build.yml` 缺 `--project-directory .`、`nas.md` `-invite` 示例缺 `CLOUDYD_BASE` 与驻留说明、交付包根 `README.md`/`KNOWN-ISSUES.md` PowerShell 反引号转义字节）与 3 项 P2，除交付包扁平文档副本外链提示外已全部修复闭环并刷新 `129/129` 外层 `SHA256SUMS.txt`（`Windows/` 严格 `26/26`）复检通过。
  - **环境受限未测项（如实标注）**：双物理机验收（E2/E9）、真实局域网及公网反代/隧道联调、真实 Linux 主机部署、Docker 容器运行与持久化重建、群晖/威联通等品牌 NAS 实测、24 小时连续长稳、2 核 2 GiB 参考服务器实测、Windows Sandbox 交互式安装与卸载向导实测、代码签名。

## 2026-12-21 第三阶段：私人云与 Cloudy Server 全面完善（本地验收完成，受限项已标注）

基线提交 `main @ 06888e0`（在完成用户明确授权的前缀规范化与 3 笔前序工作区提交之后），本阶段改动未执行 `git commit` / `git push` 或正式发布操作，未改动 `D:\Cloudy-Sources`，未变更 SQLite v0/v2 服务端与 v5 客户端业务结构，未删除任何既有测试或历史证据。完整明细见 [第三阶段问题与体检台账](testing/phase-3-audit.md)、[服务端性能与资源预算实测](testing/phase-3-performance.md)、[第三阶段最终验收报告](testing/phase-3-report.md)；原始测试、性能与实拍截图证据归档于 `build/tests/phase3-20261221/`、`build/performance/phase3-20261221/` 与 `build/evidence/phase3-20261221/`。

- **三路并行实施与全量缺陷修复（共定位并修复 31 项问题，P0: 1 / P1: 9 / P2: 15 / P3: 6，另修复 2 项前序工作区提交引入的回归）**：
  - **服务端核心、Web 后台与 CLI（子代理 A）**：解决 Docker 非回环监听硬限制（P0，新增显式 `-allow-non-loopback` + 强制 `https://` `-base` 与 `::1` 支持）；新增无认证 `GET /healthz`（`-tunnel` 严格拒绝 404）；新增 `CLOUDYD_*` 环境变量、`-admin-password-file` 与 `-log-stdout`；升级 `Server.Close()`/`adminServer.Close()` 为 3s 优雅 `Shutdown(ctx)` 并为只读 SQLite 路径补齐 `dbRW.RLock()`；修复 `backupLoop` 静默吞错、扩展 `readStateFingerprint` 覆盖 `profiles`/`accounts`、`LocalStatus` 增加 `Version`/`LastSyncAt`、`-stop` 等待 `control.json` 释放；分离登录/注册信号量消除并发误报 429；实现 `adminweb_other.go` Linux/macOS `unix.Getrusage`/`Statfs` 资源监控；优化 Web 后台消除 N+1 查询并支持 20 用户分页、共享包元数据展示、认证 `/` 跳转 `/admin`、360px 登录卡片外边距与跨平台恢复提示。
  - **客户端同步引擎、私人云 UX 与无障碍（子代理 B）**：修复 `internal/app/ui_settings.go` `plainRow` 按钮嵌套导致子控件在无障碍/自动化树中不可见的根因（彻底解决第二阶段遗留的 `TestPackagedWelcomeImport` 定位超时，未改原测试一次通过）；修复 `confirmRemoteResume` 合成 ID 冲突并委托 `trackFromCloudSong`；修复 `location.json` 跨平台盘符检查；抽取 `resetDisconnected` 保留宿主与冲突副本状态；修复「取消恢复」销毁首配预览；修复 `restore_conflict` 触发防抖自动同步；新增 `syncclient` 永久错误哨兵（`ErrCursorRollback`/`ErrScopeDamaged`/`ErrReconfirmRequired`）停止无效重试并统一三段式错误提示；补充排序同步停滞保护并将 `before-appearance-*.json` 归入 `backups/`。
  - **Windows 原生管理器与 Linux/Docker/NAS 部署（子代理 C）**：新增首次向导目录可写与剩余空间（`GetDiskFreeSpaceExW`）预检并将目录错误回退至步骤 1；升级管理器概览（版本、最近同步、监听地址与范围、数据目录、最近备份、剩余空间、后台内存、近期日志告警）；`<600px` 保留状态胶囊、对齐 `faint` 对比度、恢复键盘焦点框；加固 `service_windows.go` 启动前摘要校验/超时终止/陈旧 `control.json` 清理与反代模板；交付 `scripts/server/docker/`（`Dockerfile`、`.dockerignore`、`docker-compose.example.yml`）与 `scripts/server/linux/`（`cloudy-server.service`、`cloudy-server.env.example`、`manage-server.sh`、`build-linux-packages.ps1`）。
- **P3-12 多进程 100,000,000 字节硬性资源预算与压测实测**：
  - 基于第三阶段实包运行 `scripts/server/measure` + `-verify`（复测 891 个采样点、10 ms 间隔、`SkippedTicks = 0`、`Incomplete = 0`、`empty = 0`、最大间隙 `16.193 ms`）：多进程同时刻合计工作集峰值 **`80,785,408` 字节**（`≤ 100,000,000`，`WSWithinBudget: true`），合计私有内存峰值 **`55,468,032` 字节**（`≤ 100,000,000`，`PrivateWithinBudget: true`）；关闭管理窗口后回落至 `30.36 MB / 24.18 MB`。
  - 短时多设备压测 `TestWindowsUserSoak`：持续 `30.17s`，双用户四设备完成 `117` 轮、`468` 次同步请求、`2` 份已校验在线备份（0 错误）。
- **全量回归、实包联调与真实浏览器验证**：
  - `git diff --check`、`gofmt`、Windows/Linux/macOS `go vet`、`go tool mygo vet .`、Linux/macOS 四架构交叉构建与 `mobile/` 主机测试 + `android/arm64` 编译全部通过。
  - 全仓 56 个非 `app` 包 `go test -count=1` **100% 首轮通过**；`internal/app` 8 分片回归首轮检出 2 项前序工作区提交引入的回归并修复，复测 **936 通过、63 跳过、0 失败**（较第二阶段基线 929 通过净增 7 项）。
  - 实包验收全绿：`internal/serverui` 实包管理器测试通过（留存 46 张实拍 PNG）；`TestPackagedAccounts`、`TestPackaged`、`TestPackagedRestoreScope`、`TestPackagedRestoreConcurrent`、`TestPackagedServerLaunch`、`TestPackagedWelcomeImport`（未修改原测试）、`TestCloudydBackupRestoreAndOldProtocol`、`TestWindowsUserSoak`、`TestPackagedFourProfiles`、`TestTunnelCurrent` 全部通过。
  - 真实 Chromium 浏览器完成 Web 管理后台登录、创建隔离用户 `family-demo`、创建手动备份、认证 `/` 跳转 `/admin`、注销及 `360×800` / `390×844` / `430×932` / `768×1024` / `1366×768` / `1920×1080` 全 6 档视口无溢出实拍截图（留存 7 张 PNG）。
- **候选交付包与如实记录的受限未测项**：
  - 候选交付目录：`build/release/phase3-candidate-20261221-01/`（含 Windows 播放器、NSIS 安装器、便携版 ZIP、独立 Windows Server ZIP、Linux `amd64`/`arm64` `.tar.gz` 包、Docker/Compose 配置与全量 32 文件 `SHA256SUMS.txt`）。
  - **环境受限未测项（严禁标为已完成）**：无第二台物理机（E2/E9 双物理机实测待补）、无真实外部局域网/远程反向代理与隧道入口、宿主机无 Linux/WSL/Docker/品牌 NAS 实机环境（Linux/Docker/NAS 仅完成交叉编译/打包/配置交付，尚未实机运行容器与持久化重建）、未执行 24 小时连续长稳测试、无非开发者独立走查、无 `gcc`（`-race`）与 Windows Sandbox 交互安装向导。

## 2026-12-21 第二阶段：Windows 客户端全面完善与体验优化（已完成）

基线提交 `main @ 6033a53`，本阶段未执行 `git commit` / `git push` 或正式发布操作，未改动 `D:\Cloudy-Sources`，未变更 SQLite v5 业务结构与 v0→v5 迁移，未删除任何历史测试或证据。完整明细见 [第二阶段问题与体检台账](testing/phase-2-audit.md)、[性能基线与优化对比](testing/phase-2-performance.md)、[第二阶段最终验收报告](testing/phase-2-report.md) 与 [Windows 客户端使用指南](desktop/windows-guide.md)；原始测试、性能与截图证据归档于 `build/tests/phase2-20261221/`、`build/performance/phase2-20261221/` 与 `build/evidence/phase2-20261221/`。

- **已知遗留问题根治**：
  - **下载队列性能退化（P1）**：`internal/app/jobqueue.go` 改为直接嵌入 `download.JobQueue` 作为单一可信状态，删除 `pushCore`/`pullCore` 重复拷贝。失败任务 100 / 1,000 条时 `count()` 从 `6,629 ns/op (40,960 B/op)` / `49,370 ns/op (401,408 B/op)` 均降至 **`0.41 ns/op, 0 B/op, 0 allocs/op`**，`current()` / `pending()` 亦实现全规模零分配（新增 `TestJobQueueReadOnlyZeroAllocs` 与基准）。
  - **AAC 偶发回零丢帧（P0）**：定位根因为 `internal/player/mf_windows.go` 的 `comObject.call` 缺少 `//go:uintptrescapes` 导致栈移动时 `IMFSourceReader::ReadSample` 静默丢失 38,912 帧（`90112 - 38912 = 51200`）。修复为直接 `syscall.SyscallN` 调用，并补齐 `goStream.mu` 锁与 `dl.totalSize()` 竞态保护。修复后空闲 30/30、扩展 200/200、并发+每 2ms GC 压测 800 轮、4 进程并行 80/80 全部 **0 失败**；实包 `TestPackagedADTSRewind` 通过。
- **各专项修复（共修复 21 项代码缺陷，P0: 1 / P1: 4 / P2: 10 / P3: 6）**：
  - **播放与音频**：`Player.Restore` 负值清洗与 nil 保护、`checkedStream.Err()` 空安全与根下载锁；`internal/player` 269 通过、0 失败、1 跳过。
  - **音源、导入、本地、下载与推荐/FM**：修复 `SearchPlayableFor` 来源名回退、`playlistimport.Classify` 2000ms 分桶边界拆裂与缺失元数据合并、`BaseTitle` UTF-8 括号切片、FLAC 封面类型大端 32 位解析、0 字节元数据块与时长溢出、ID3v2 截断保护与 UTF-16BE 解码、`JobQueue.Restore` 切片别名、Windows `COM4-9`/`LPT4-9` 转义、`GroupDigits` 负数格式、推荐英文词边界误判及 `FMState.Ensure` 耗尽态重复计算与停用源/非无损回流；新增 7 份共享核心回归测试，8 个共享包保持 **0 处 `mygo` 依赖**。
  - **桌面 UI、歌词与 Windows 系统集成**：核查深浅色与窄宽窗渲染，修复深色模式 `motionOff` 下设置图标/关闭按钮/分段控件暗字问题（已留存修复后实拍截图 `ui-after/`，清理过期旧截图）、退出期显式注销全局快捷键/停止桌面歌词与目录监视/暂停播放与即时销毁托盘弹层、`marqueeLine` 遵循 `motionOff`、`lyric_sweep.go` 60 FPS `sweepFor` 缓存命中零分配。
- **性能与大曲库实测对照（同机串行）**：
  - `TestPlayerMemory`：冷/暖启动 `348.6ms` / `305.0ms`，静置 0 CPU，播放 3s CPU `156.25ms` → `62.50ms`，全生命周期峰值工作集 `102.83 MiB` → **`100.81 MiB`**（远低于历史 674 MB 峰值）。
  - `TestPackagedLargeLibrary`：5,000 路径首次索引 `819ms` → `755ms`、重连 `523ms` → `381ms`；100,000 路径首次/重启/离线/重连及 2 次实时目录监听自动刷新全部通过（0 缺样、0 共享冲突）。
- **全量回归、候选包与独立复核**：
  - `git diff --check`、`gofmt`、Windows/Linux/macOS `go vet`、`go tool mygo vet .`、Linux/macOS 四架构交叉构建、`mobile/` 主机测试与 `android/arm64` 编译全部通过。
  - 54 个非 `app` 包：53 包首轮通过（含 `internal/player` 并行 0 波动）；`cmd/bridgepack/TestConcurrentPublication` 并行首轮出现 1 次 Windows 文件共享冲突，单独复测 `0.395s` 通过（两份日志均保留）。
  - `internal/app` 8 分片回归：**929 通过、63 跳过、0 失败**（较第一阶段 924 新增 5 项通过）。
  - 候选交付包：`build/release/phase2-candidate-20261221-01/`（含播放器 `38.2 MB`、NSIS 安装器 `42.0 MB`、便携 ZIP `55.6 MB`、独立服务端 ZIP `13.9 MB`），26/26 文件 `SHA256SUMS.txt` 校验通过；便携中文空格路径与 `TestPackaged` / `ServerLaunch` / `RestoreScope` / `RestoreConcurrent` / `LX` / `signedupdate` / `cmd/cloudyd` 均通过。
  - **如实记录未掩盖项与环境限制**：`TestPackagedWelcomeImport` 在基线与候选包均于 `音源开关 1. Cloudy Lab` 控件查找超时（截图已确认开关渲染）；`TestPackagedCatalogNatural` 因缺外部回环夹具跳过；本机无 `pwsh` 7.3+、`7z.exe`、Windows Sandbox 与 `gcc` (`-race`)，未运行 24 小时不间断长测。独立代码与证据复核结论：**PASS WITH NOTES**（0 阻断项）。

## 2026-12-21 第一阶段：共享核心抽离与架构整理（已完成）

基线提交 `main @ 0323041`，本阶段未执行 `git commit` / `git push`，未改动 `D:\Cloudy-Sources`，未修改数据库业务结构（维持 SQLite v5 与 v0→v5 迁移），未删除任何历史测试或证据。完整验证与架构明细见 [第一阶段验收报告](testing/phase-1-report.md) 与 [共享核心架构](architecture/shared-core.md)，原始测试日志保存于 `build/tests/phase1-verify/`。

- **第 1 批（历史跨平台与格式修复）**：拆分 `internal/app/private_sync_round5_windows_test.go`（保留 3 项跨平台通用测试）；将 `PackageInfo` / `PackageSourceInfo` 移至 `internal/privatecloud/packages_client.go`；修复 `internal/app/icons.go` 格式差异。Linux/macOS `go vet` 与 `android/arm64` `mobile/client` 编译全部恢复通过。
- **第 2～6 批（共享核心抽离与强化）**：
  - 新建 4 个零 `mygo` 依赖共享包：`internal/library`（5 文件 1,446 行 / 13 项单测）、`internal/recommend`（2 文件 925 行 / 14 项单测 + 基准）、`internal/history`（4 文件 860 行 / 9 项单测）、`internal/syncclient`（7 文件 2,431 行 / 8 项单测，含 `SecretStore` 与 Windows DPAPI 迁移）。
  - 强化 5 个既有共享包：`internal/local/match.go`、`internal/playlistimport/match.go`（保持标准库白名单 `purity_test.go`）、`internal/customsource/{store,catalog}.go`、`internal/download/{jobqueue,cache_trim}.go`、`internal/player/session.go`。
  - 消除 `internal/app/ui_private_cloud.go` 对 `database/sql` 的直接依赖；`internal/app` 业务代码从 **71,282 行降至 67,073 行（净减少 4,209 行）**。
  - 完成 P1-19（播放引擎与 `model -> customsource` 边界评估：延至阶段 4/6 避免无收益风险）与 P1-20（4 个孤立包 `ai`、`discord`、`ocr`、`songmatch` 审查，保留未删）。
- **全量验证结果（Go 1.27.5，Windows amd64）**：`git diff --check` 0 错、`gofmt` 0 差异、8 个共享核心包 0 `mygo` 传递依赖；Windows / Linux / macOS `go vet` 与 `go tool mygo vet .` 全部通过；全部 55 个非 `app` 包 `go test` 通过（`internal/player` 在重负载并行跑时出现 1 次 WinMF `TestADTSRepeatedRewind` 波动，单独复测通过）；`internal/app` 8 分片回归 **924 通过、63 跳过、0 失败**（与基线完全一致）；Windows 客户端（`36.4 MB`）+ NSIS 安装器（`30.0 MB`）+ 服务端三程序构建通过；Linux/macOS 4 架构交叉构建通过；`mobile/` 主机 `go vet`/`go test` 与 `android/arm64` 归档编译通过；独立代码审查结论 **PASS**。

## 2026-12-21 第零阶段：项目目录规范化与架构准备（已完成）

基线提交 `main @ dab209d`（已保留并整合前序未提交的 `ROADMAP.md` 与 `desktop-first.md`），本阶段未提交/未推送 Git，未改动业务功能逻辑与数据库结构。完整验证记录见 [第零阶段验收报告](testing/phase-0-report.md)，本地原始测试日志保存在 `build/tests/phase0-verify/`。

- **文档与目录规范**：完成 `docs/` 全量分类整理（新增 [docs/README.md](README.md)、[docs/deployment/README.md](deployment/README.md) 及 4 份架构规范文档；原 15 份平铺文档归入 `architecture/`、`desktop/`、`mobile/`、`server/`、`sources/`、`testing/`；`docs/handoff/round1/` 与 `round2/` 零改动），全仓 162+ 处 Markdown 相对链接及 6 处代码/脚本引用已同步修复。
- **构建产物隔离与脚本整理**：在根 `go.mod` 添加 `ignore build`，`go list ./...` 受污染包从 12 个降至 **0**；`.github/workflows/test.yml` 收敛 `gofmt -l main.go cmd internal scripts`；`build/` 顶层 101 项无损归类至标准目录（保留 6 处脚本硬引用/恢复备份目录原位，零删除）；修正 8 份脚本的临时输出目录与硬编码本机路径。
- **协作规范与开发总计划**：新增根目录 [AGENTS.md](../AGENTS.md)（区分已确认要求与技术建议），统一 [ROADMAP.md](ROADMAP.md) 的第零～第六阶段顺序并保留全部 A～L 专项验收要求，未恢复旧工期。
- **本机验证结果（Go 1.27.5，Windows amd64）**：`go vet ./internal/... ./cmd/... ./scripts/...` 通过；`go tool mygo vet .` 通过；51 个非 `app` 包（含 `internal/player`、`internal/privatecloud`、`internal/serverui`、`internal/customsource`、`cmd/*`、`scripts/*`）全部 `go test` 通过；`internal/app` 8 分片回归 **924 通过、63 跳过、0 失败**（与基线完全一致）；Windows 客户端（含 NSIS 安装器 `30.0 MB`）与服务端三程序构建通过；Linux/macOS `amd64`/`arm64` 四架构 `go build ./...` 通过；移动端主机 `go vet` 与 `go test` 通过。
- **记录的历史问题与环境限制**：发现两项整理前已存在的历史缺陷（非本次引入）：① `GOOS=linux/darwin` `go vet` 命中 `internal/app/private_sync_round5_test.go:37` 缺少 `windows` 标签；② `android/arm64` 交叉构建命中 `internal/privatecloud/packages_client.go:33` 的 `PackageInfo` 受 `!android` 标签阻断；另 `internal/app/icons.go` 存在 1 项历史 `gofmt` 差异。本机无 `pwsh`（PowerShell 7.3+）与 `7z.exe`，故 `scripts/windows-candidate.ps1` 整套候选打包脚本未在当前终端执行（已通过 `mygo build` 与服务端分别构建验证）。

## 2026-12-20 RC16b 本地交付

体验目录 `build/windows-candidate/RC16b/`，程序提交 cce06d4，验收观察器 7e34263，私仓 6317422。未签名、未推送。全量回归 8 分片，播放器 878 通过、63 跳过、0 失败。跳过项中 1 项本版实包通过，60 项另列 RC15 实测，2 项仅 macOS。实包 13 次、管理器相关 26 项、体验 7 项均通过。两项旧版 SQLite 首次回调超时用例分别在 RC16、RC16b 各 3 轮通过。独立分支 codex/rc17-init 未进入本包。

保存索引不再退化为覆盖写入，锁定时保留旧文件，解锁后可重试。10 轮文件锁回归通过。RC16 读索引发生共享冲突，RC16b 用共享读句柄核对同一代索引，5000 和 100000 条路径均完成重启、断开、重连和两次追加。10 万行读取累计分配中位数从 236.8 MB 降至 59.2 MB，本版大库重启工作集峰值 617500672 字节，实际峰值仍有波动。服务端 1087 个样本，工作集 85098496、私有内存 54521856 字节，最大间隙 27.581 ms，跳过 21 个刻度。原始日志、复测及交付边界见候选目录。

两组长测按要求提前结束，未重启。均未满 24 小时。原始日志和停止记录在 build/windows-candidate/Tests，临时数据保留原位。

| 构建 | 完整记录时长 | 轮次 | 同步请求 | 已验证备份 |
|---|---:|---:|---:|---:|
| 19123ec | 14h17m26s | 50,479 | 201,916 | 56 |
| 985985f | 13h38m16s | 48,171 | 192,684 | 53 |

## 2026-12-20 RC15 构建与实包复验

- Windows x64 本地未签名候选 `build/windows-candidate/RC15` 的构建提交为 38dc79b。Go 1.27.5 与 NSIS 3.13。先前打包遇到控制工具无外部模块、源码检查晚于程序生成两项误拒，已分别修复。保留 Tests/build-before.log、build-order.log。正式渠道未触发。
- 构建前后比对 Git 归档。逐个核对程序内提交、依赖替换与 go.sum、版本署名、构建选项、Windows 签名状态。独立部署包在原六文件布局中附带第三方声明。清单检查 38 项负例和本轮 26 项实物摘要均通过。两份 Server 清单、ZIP 内容及 NSIS 解压核对通过。RC14b 到 RC15 的只读离线沙盒材料已准备，未运行向导。
- 临时签名演练分别在 302f259 与 51dda08 通过。后一次固定签名构建的源码、许可和工具链，校验增量、完整包、占用保护以及有无旧 Server 的失败回滚。与 38dc79b 的差异仅在沙盒测试和未签名打包顺序。签名版本取自已提交的 mygo.json，未提交版本变更会被拒绝。
- 私仓 6317422 的桥接回环验收使用 494394c 桥源码及 302f259 服务端。两台临时设备分别验签和下载，撤权、同长度同时间戳篡改、缺失与重新暂存共 11 个阶段。38dc79b 与该次 cmd、internal、模块依赖一致。旧错误见 Tests/bridge-before.log，定向复验 10 轮。未使用生产密钥。
- RC15 安装内容和独立包通过 13 次实包验收、26 项管理器相关测试与 7 项体验测试。10 万条合成路径重启、离线、重连后条目逐一核对，自动新增至 100002 条。重启时进程工作集峰值 578093056 字节，详见 Tests/library-100k.log。首次测量在每个阶段索引更新时停止采样，未覆盖两次自动刷新的内存。
- 服务端在并行负载下实测 1096 个样本，工作集 84217856 字节，私有内存 53805056 字节，最大间隔 28.680 ms，跳过 16 个刻度。两项低于各自 100000000 字节上限，仅限测到的样本。未在参考 ECS 复测。

## 2026-12-20 RC14b 交付

优先体验 `build/windows-candidate/RC14b/`，程序构建 d4ce291，私仓 494394c。资源、安装包和清单按子目录配套。版本仍为 1.0.0。未推送、发布、正式签名或修改生产配置。后续变动仅为测试与文档。

- 943cc96、d4ce291 修复顺序队尾仍预载第一首的问题。删除后续、清空、调整顺序和切换单曲循环会取消无效过渡。列表循环、手动下一首和追加曲目保留。RC14/Tests/preload-before.log、transition-before.log 原始反例分别为 2 和 5 个，Tests/coverage.log 修复后各通过两轮。
- RC13c 与 RC14b 使用相同的 100 个自制 WAV，单独运行和与另一条本地队列重叠运行。每轮解析与音频 GET 分别从 300 次降至 200 次。第 1 首从各 102 次降至各 2 次，服务端对该曲写出字节减少 8,824,400。RC14b 两轮各 100/100 核对标题、歌手、来源、ID、曲目键、进度及自然结束，每首均至少一次完整写出。详见 Evidence/F7/report.md。授权 Desmu 固定 FLAC 首帧 994 ms，完整解码 2.556 秒，实包静音自然结束；该单曲未计请求次数。冻结公开组仍为历史 F9 严格匹配 0/100。
- c31fe48、2dcfbc5 针对 Windows 裸 AAC 回零后 ReadSample 超时，保留下载和频谱并重新建立读取器。旧版单独重复 1000 次同样未复现超时，不据此排除其他系统阻塞。EOF 回零、共享读取取消及游标释放都有定向验证。806f9f0 新增实包 AAC 临时音源测试，连续三次中段→回零后确认自然结束。保留本地无损文件限制。
- 5236682、4d42ffa 隔离自动化的系统媒体会话、托盘、任务切换监听和独占输出。普通用户启动保留系统集成。隐藏配置不自动恢复桌面歌词。首轮测试误把悬停提示当作常驻文字，改用设置搜索后两种主题各点击五轮，Tests/isolated-search.log 通过。
- c59c9b5、cfcc15d 使 6 秒预算包含状态请求返回，连续队列使用两个独立采样循环。32 首自然结束，轮询和内存各 1602 次，无漏刻度。旧版 5.290 秒轮询空档及部分合成曲目进度不足的原因未定。受控服务端 921 个样本，工作集峰值 83,533,824 字节，私有内存 53,542,912 字节，最大间隙 14.036 ms，漏刻度 0。
- Tests/Full.log 全量回归完成。internal/app 八分片 937 项，874 项通过、63 项跳过、0 项失败。Evidence/rc14b-skipped.csv 核对 61 项另测通过，剩余 2 项仅 macOS 适用。547 张 PNG 通过完整性检查，仅抽看部分画面。Tests/candidate.log、Upgrade.log、admin-packaged.log 和 experience.log 分别覆盖实际包、临时签名升级回退、管理器与后台、隐藏播放器。安装向导、普通桌面媒体键和听感、浏览器、真实网络与异机操作仍待验收。

## 2026-12-20 RC12b 交付

本次体验请使用 `build/windows-candidate/RC12b/`。二进制 af21f91，私仓 804b5fb。版本字段仍为 1.0.0。RC12 是管理器补丁之前的对照包，勿混装。未推送、合并生产 main 或使用生产签名。

- 8ab3644 让首次恢复在读取个人配置后检查已选播放数据增量，有变化时重读一次。若仍有写入则保留选择、暂停绑定。只选单类数据不额外请求。四个失败场景复现后通过，扩大到 37 项两轮。b7188c0 的隐藏窗口验收在 RC11 上出现过早绑定，在 RC12b 上确认第二设备改队列后本机保持空队列且未绑定，重新勾选并确认才恢复两首。测试见 RC12b/Tests/concurrent.log 和 concurrent-negative-rc11.log。该检查不能阻止最后一次读取后远端发生变化。
- d8d59c0 和 af21f91 修复服务端管理器端口冲突时密码被清除、旧窗口误开网页管理的问题。模拟状态部分解析、用户列表错误及读取中停服，三个原始反例均被阻止。Tests/admin-packaged.log 26 项通过，包含真实管理程序后台入口和独立守护进程。系统浏览器用替身，未打开。管理器 43 张窄窗、配置与诊断截图已做文件完整性检查并抽查画面。
- 5d64541 全量检查的 internal/app 共 936 项，873 通过、63 跳过、0 失败。61 项另测通过，余 2 项限 macOS，见 Evidence/rc12-skipped.csv。af21f91 只变化了未被播放器测试依赖的 internal/serverui，已在该提交重新执行 vet 和非播放器包检查、实包安装内容核对、应用内签名升级及故障回滚。两组包的日志各自保留。
- 受控服务端 1013 个样本，工作集峰值 85,344,256 字节、私有内存 52,690,944 字节，最大间隙 20.6 ms、跳过 1 个时钟刻度。实包 32 首连续自然结束。合成 100 首首次到第 5 首未在 6 秒内观测结束，原因未定。5288a2d 增加采样延迟日志，相同门槛复测各 100/100。额外授权 Desmu FLAC 首帧探测 2.569 秒，完整解码 9.020 秒，静音自然结束。
- F9 在私仓 1b14aa3 匿名查询 409 组，另 291 组按退避未发。84/100 有候选，659 条中 629 条标题不符、30 条歌手不符，严格 0/100。私仓 81f4cc3、804b5fb 调整独立署名排序，避免受限或迟到的旧响应恢复不再允许的下载链接。10 个定向测试各 5 轮，7 个公开入口及 10 个 LX 入口完成离线矩阵。没有在新桥重新请求整组公网曲库。

## 2026-12-20 RC11 恢复修复与打包复验

- **本轮体验入口在 build/windows-candidate/RC11/**，上一级保留 RC10 及各阶段原始证据。两个候选均标 1.0.0，勿混用清单或程序。RC11 程序来自 e03a6ce，私仓 1b14aa3。后续仅调整工具、测试和文档。候选未正式签名、安装、推送或发布。
- Tests/Full.log 在独立工作树完成全量检查。internal/app 共 935 项，872 通过、63 跳过、0 失败。scripts/review/skips.ps1 核对实包、授权、渲染和流程日志，61 项在同一构建源码另测通过，余 2 项限 macOS。逐项见 Evidence/rc11-skipped.csv。507 张 PNG 完整性通过，抽查了首次切换提示。Tests/Upgrade.log 使用临时签名验证升级和两种布局的回退。
- Tests/experience.log 六组实包检查通过。收藏/歌单为 1/0 → 2/0 → 2/2 → 2/2。5000 路径重连两次自动更新，32 首曲目依次自然结束。合成 100 首探测、解码、自然播放全部通过，Evidence/F7/report.md 区分探针与实包。授权 Desmu 单曲探测 2.214 秒、完整解码 12.174 秒、实包静音自然结束。未重跑历史公开 100 首，不把单曲和合成组计入公开成功率。
- 受控服务端逐 PID 复算 917 个采样点，工作集峰值 86,896,640 字节，私有内存峰值 54,554,624 字节。采样间隔 10 ms，最大间隙 15.2 ms，无丢失刻度。前版两组长测仍在运行，不能计入 RC11。隔离装卸、真实网络、异机恢复、浏览器和人工听辨仍独立待验。

- 主仓 e03a6ce 修复恢复未绑定备份并重新打开播放器后，第一次绑定先报库不匹配的问题。首次预览即可选择「备份并切换库」。同库仍需核对范围，新装空库不要求切换。RC11/Tests/restore.log 的 31 项两轮通过，包含真实关闭数据库、重建应用和工作线程、确认只上传收藏、再重启继续同步。使用回环服务和合成设备。
- e91c22e 增补首次点击尚未发起切换的窄窗口回归。RC11/Screenshots/first-restore-switch-dark.png 与 RC11/Tests/ui.log 已复核。RC11/Tests/candidate.log 首轮提前读取了仍在写入的摘要清单。构建完成后同批产物 26 项一致，12 项不同的实包测试共通过 13 次，TestPackaged 在便携和安装解压目录各跑一次。改成同目录写完临时文件再改名，新构建首次读取即得完整 26 项，见 RC11/Tests/atomic.log。沙盒准备工具支持指定候选目录，未启动沙盒。

## 2026-12-20 RC10 交付

- 根交付目录 build/windows-candidate 的二进制来自 5bba2e2。9c17431 全量复测中，internal/app 八分片共 933 项，870 项通过、63 项跳过、0 项失败。分片首次运行有超时，旧数据库测试样本缺表也已修正。原日志与复测均保留。
- 63 项逐项核对见 Evidence/rc10-skipped.csv。61 项另测通过，剩余 2 项限 macOS。首批歌单导入超时后连续通过 3 次，原批次中 12 项跳过用例已在 Tests/walk-rc10-clean.log 同轮复验。Tests/render0-rc10.log、render1-rc10.log、render2-rc10.log 共 47 项通过。四组 PNG 共 496 张通过文件完整性检查，人工仅抽看部分画面。
- 实包跟踪两个用户四个配置、恢复范围、撤权、安装内容、临时签名升级与回退。合成 WAV 100 首重新独立验证解码和自然结束。公开曲库历史固定组 84 首返回候选，0 首达到严格匹配。额外授权单曲单列。详见交付目录的开发报告、验收矩阵与已知问题。

## 2026-12-20 RC10 集成与初测

- 播放器和服务端构建 5bba2e2，主仓 9c17431 补凭据与恢复测试、分片并发参数和高精度采样时钟，未改程序源码。交付目录切换前以 Evidence/revision.txt 为准。
- 5a86318 让收藏和歌单独立推进变更和排序游标，默认双选。未选项目不上传、不合并、不清空，后续补选可重放遗漏记录。显式切库使用本机第二条临时记录保存操作 ID，确认后清除。已验证跨 408 条变更与 205 个排序版本、导入清单隔离、暂停期间增删及等长调整、响应丢失后的重试。
- 865c41a、5bba2e2 恢复本机备份时取仍获许可的范围交集。同一事务恢复导入修订、候选项和重复记录。缺少已确认绑定时要求重新核对。新设备凭据仅在确认后保存，取消后旧授权不被覆盖。v1 暂停选择先于联网审计保存。旧服务器未提供排序时保留原顺序、操作 ID 与两个游标。附加清单超时仍保留已成功的主同步。Tests/rc10-auth-final.log 137 项、Tests/rc10-bind-restore.log 58 项两轮通过。
- 0532a42、01291a2 加入 Cloudy Server 首次配置向导、端口和配置冲突处理，后台启动只用已保存配置。8355ca2 拒绝缺少明确用户的设备邀请，网页只显示每用户同步修订与容量等摘要。测试见 Tests/setup-rc10-guard.log、web-rc10-after.log，网页未做浏览器验收。
- Tests/scope-packaged-rc10-identity.log 用实际播放器点选仅收藏，重启后继续只收收藏，补选歌单后两张全部出现。按名称和条数核对两轮，无重复上传。Tests/c3-rc10.log 旧版兼容和撤权通过。Tests/Upgrade-rc10.log 临时签名回退通过。Performance/continuous-rc10.log 连播 32 首自然结束。
- 并行初测发现旧测试样本缺少导入表结构、SQLite 和控件等待超时、截图连接超时、合成音轨第 46 条解码超时和服务端采样时间戳重复。保留全部失败记录，正常封面样本改为先执行真实迁移，另设结构不完整必须拒绝的反例。原有时限与资源预算不变。完整结果以候选报告中的复验记录为准。

## 2026-12-20 RC9 本地交付

- 实包 ab51c9b 已进入 build/windows-candidate，四个分发目录中 26 个文件全部通过 SHA256 复核，NSIS 解出、便携包及独立服务包一致。临时签名升级和两种旧安装回退通过。安装、卸载向导及真实浏览器仍待人工隔离验收。
- 旧版 RC8b 服务程序未检出损坏历史。RC9 的实际程序在核验、预览、确认阶段都拒绝恢复，现库字节不变。迁移、旧授权、四配置、管理器退出以及分发内存用例实跑通过。Tests/candidate-rc9.log 要求每个指定用例明确通过。
- 全量八个分片共 912 项，通过 849、跳过 63、失败 0。另测 12 个 UI 场景全部通过，含 90 次连续调整歌词窗口大小、千条歌单导入、账户和私人云设置。见 Tests/walk-rc9.log。9aa0730 分离了来源偏好与实际播放配置，订阅检查开关不再中断播放，关闭来源会取消过期 FM 请求。
- 首次导入真实控件静音播放、停用后重启无请求、5,000 路径断开重连、32 首连播和 100 首合成音频逐曲结束通过。授权 Desmu 单曲首帧 1,072 ms、完整解码 2,857 ms、自然结束 34,827 ms。固定公开 100 首仍无严格命中。
- 两次服务端资源复核取较大值，工作集 89,047,040 字节，私有内存 59,396,096 字节。主轮 1,193 点，最大间隙 35.637 ms，错过 18 周期；并发降低后复测 949 点，最大间隙 14.349 ms，错过 0 周期。仅单套本机部署，详见 Performance/RC9资源复核.md。
- 当前仍缺真实授权大曲库、24 小时长稳、物理断电与跨机灾备结论。生产发布未执行。后续额外渲染记录保留在 Tests/frames-rc9.log 和 Tests/ui*-rc9.log。

### RC9 交付后追加复验

- 40a7d61 修复依赖缺失图片和缓存初始化的渲染用例。八分片默认跳过的 63 项中，61 项单独执行通过。另两项仅适用 macOS。逐项日志和行号见 Evidence/rc9-skipped.csv。Tests/visual-rc9.log 记录明暗主题完整删除与撤销序列，66 张输出。测试强制软件绘制，无法代表实际 GPU 帧率。Tests/shuffle-rc9.log 的 18 项打乱顺序复验各通过 5 次。
- 0e500cd 使用独立 Windows 桌面，验证实际播放器界面启动同目录的 Cloudy Server。退出播放器后管理器仍在运行，管理器正常关闭后没有新建服务器库。NSIS 解出目录实测见 Tests/candidate-rc9-click.log。未操作系统保存对话框。第三轮 921 个采样点的工作集峰值 89,223,168 字节，私有内存峰值 59,912,192 字节，最大间隙 11.928 ms，无漏读或错过周期。
- 复测两个匿名健康入口，各一次，均在 TCP 建连时超时。没有收到上游 HTTP 状态。Evidence/F8/report.md 仅说明本次连接结果。
- 本轮追加提交只改测试、验收脚本与文档，交付程序仍为 ab51c9b。

## RC9 分支验证

- 4a4297f、2228e4e 在恢复及热备份发布前核对记录，拒绝当前库及其硬链接。补旧库序号 0、2 漏检回归。临时 20,000 条变更、8,257,536 字节样本，热备份约 102 ms，独立校验约 176 ms。Tests/backup-history-rc9.log 共 73 项通过，需实包的 3 项由候选脚本单跑。
- 468ce0c 在上传或读取导入清单遭遇 503 时提示重试，保留已同步的歌单。两端实测重启、补传、重复同步后恢复原始顺序。Tests/manifest-retry-rc9.log 两轮通过。
- 07e267c、e261ecb 拒绝网页脚本、初始化失败不启用，设置搜索跨分类导入以原始视图和查询为准。Tests/lx-gate-rc9.log、Tests/import-rc9.log 为分项结果。候选脚本要求每个指定用例明确通过，跳过与缺失的反例见 Tests/required-cases-rc9-final.log。实包复验见上方记录。

## 2026-12-20 RC8b 本地交付与后续复查

- e3af2f7 的正式候选目录已核对 26 项 SHA256。首次导入、显式开启、检索、静音自然结束、停用后重启及立即检索通过。管理器的本地端口和入口检查、已绑定配置恢复的版本与身份复核、晚到响应和冲突处理完成定向回归。
- 全量首轮两项 SQLite 回调超过 1 秒。分别单跑十次通过，保留原时限，以 GOMAXPROCS=2 复测全量通过。八分片通过 835，跳过 63。C3 首轮在标题到达后过早退出，b4b158a 增加五条服务端清单核验，旧版配对、重新匹配、自然结束及撤权通过。需追加断点补传验证。
- 服务端首次采样漏读，独立 934 次和整套 900 次重新采样均通过。后者工作集 88,559,616 字节，私有内存 58,421,248 字节。合成 100 首逐曲证据见 Evidence/F7，授权 FLAC 单首通过，公开 100 首严格命中仍为零。旧构建的两轮 24 小时长测仍在运行。
- 后续复查在隔离库发现，结构完好的 SQLite 文件仍可能包含损坏的同步记录，异常备份可能挤掉保留的好快照。RC8b 禁用于正式数据恢复，复现见 Tests/backup-rc9-before.log。安装卸载、浏览器、实体异机与生产环境未验证。

## 2026-12-20 RC7 本地交付

实际播放器和服务端来自 337d5fd。私仓适配版本 87953ee。9eb9287 和私仓 8587533 补充测试，未改变交付二进制。产物与日志在 build/windows-candidate。安装包未正式签名，未安装到用户正在使用的环境。干净工作树完整检查通过。八个分片共 889 项顶层用例，通过 826 项，跳过 63 项，失败 0 项。

- 大型曲库索引改为逐条读写。5,000 条记录读取分配中位数从 12,224,096 字节降至 3,133,753 字节，读取耗时基本持平。首次扫描及保存转到后台，写入时合并等待中的过期快照。断开文件夹后保留条目，暂时不参与播放。扫描前安装监听，恢复后手动重新扫描。实包 5,000 路径断盘、重启、重连、改名及自动新增两项通过。见 Performance/library-player-rc7.log 与 Tests/library-watch-rc7.log。
- 服务端启动与导出校验原清单，在 Windows 阻止链接或文件替换。已有空的旧版升级占位目录可重试。管理器启动或导出期间拒绝更新安装。网页管理器增加历史备份分页，21 份合成快照经 HTTP 和 HTTPS 验证，未做浏览器操作。
- 真实包 26 项摘要、旧版兼容、账户、四设备、签名更新和受控中途回滚通过。默认处理器配置下 953 轮，工作集 88,141,824 字节、私有提交 57,978,880 字节，最大间隔 40.061 ms，估计跳过 4 个周期。短测不代表生产 ECS。RC3、RC6 在不同目录进行 24 小时长测，不能算作 RC7 的时长。
- 离线合成 100 首全部搜索、匹配、完整解码及自然结束。第一次自动化请求早于音源就绪，修正后等待初次目录请求再开始计时，首次观测进度中位 152.194 ms、P95 172.027 ms。实验分支 codex/automation-ready 的 d762e08 让自动化调用等待初次配置发布，未编入 RC7。独立构建使用未加外部等待的测试，也完成 100/100。公开固定 100 首仍为零严格匹配。另测授权 Desmu 单曲，首帧探针 1,534 ms，全解码 10,521 ms，自然结束事件身份一致。
- 私仓 Openverse 解析重查许可与录音身份，过滤试听路径和无效时长。19 条异常详情误收从 15 条降到 0，见 Evidence/F5。仅合成测试，未重测真实平台。
- 仍待安装和卸载实机验收、真实第二台设备、公网资源与长稳、浏览器交互、授权曲库覆盖和听感确认。用户环境和正式渠道未动。

## 2026-12-20 RC6 本地交付

运行程序来自 985985f，私仓适配来自 7dc1987，aa46296 增加同一批离线样本的实包自然结束验收。主程序版本仍为 1.0.0。主仓候选分支为 codex/windows-candidate，未更新生产分支和线上发布渠道。

| 专项 | 已核验结果 |
|---|---|
| E8 | 首次绑定前对勾选的额外项目只读复查，云端发生变化时重置变化项，其他勾选保留。取消、断网重试和迟到响应均有测试。客户端分项读取不具备跨接口快照一致性 |
| I | 大型曲库复扫优化已进入 RC6。5,000 个文件路径的实包建库约 3.36 秒，改名后重启并核对全部路径约 1.81 秒。下载目录中同时间戳但大小已变化的文件重新识别。另在 63095e7 试验流式保存，5,000 条写入分配中位数由 8,030,083 降至 67,704 字节，实包验证与异常落盘测试通过，暂未编入 RC6 |
| F、J | 续传检查范围、长度与实体标签，拒绝 HTTPS 降级。断流、错误偏移、错误标签、未知起始总长以及跳到曲尾重复十轮通过。Archive 限流在离线双查询中从 16 个元数据请求降到 4 个 |
| F | 离线 100 首全部检索、匹配、解码和自然结束。播放端轮询首个有效进度中位 136.798 ms，P95 157.759 ms。另测一首授权 Desmu FLAC，首帧探针 1521 ms、完整解码 17091 ms，真实自然结束。公开固定 100 首仍为 0 首严格匹配 |
| J | 65 项私云和管理器测试覆盖 SQLite 写满、ENOSPC、WAL 占用、旧表缺列、管理员身份、撤权状态、替换前后强制中断。旧库或快照不完整时保留现场 |
| K | 收紧更新资源和分发文件清单。26 个摘要、真实三个分发包、签名差分、损坏回退和文件占用回滚通过。CI 仅更新手动工作流文件，未远程执行。未实跑安装及卸载向导 |
| E9 | RC6 实包两用户四配置、服务导出、C3 历史服务端、临时 TLS、三轮内置网关、32 首连续静音、15 张隐藏桌面截图通过。旧版单次 SQLite 等待超时后，原动画用例 10/10、完整第 4 分片和全套复跑通过。9199990 的产品源码与 985985f 相同，复跑八分片共 879 项顶层用例，通过 816，跳过 63，失败 0。跳过项以单独专项记录为准 |

服务端默认处理器设置下 957 轮，工作集峰值 88,539,136 字节、私有提交峰值 59,723,776 字节，最大间距 11.477 ms，无估计跳周期。初测时有两条相邻记录微秒时间相同，未计为通过，原配置重测 886 轮通过。原始报告与逐进程复核日志见 build/windows-candidate/Performance 和 Tests。未测公网或外部代理。

RC6 24 小时双用户四设备测试于 12 月 20 日 00 时 22 分启动。RC3 独立测试另计。分别查看 Tests/soak-985985f-24h.log 和 Tests/soak-19123ec-24h.log，完成前不视为长稳通过。

## 2026-12-20 RC5 交付记录

交付二进制 ab18ade，私仓 9d92889，播放器版本字段仍为 1.0.0。26 项摘要和 NSIS 解包、便携包、独立 ZIP 内容一致。真实程序完成四配置隔离、注册、断网重连、新客户端连接历史服务端、独立导出和三轮回环 HTTPS 网关验证。干净工作树 Full 的 Go vet、MyGo vet、非 app 包和 8 个播放器分片均通过，共枚举 874 项，含条件跳过。隐藏桌面完成明暗主题和静音播放复测，共 15 张截图。新输出位于 build/windows-candidate。

| 场景 | 实测范围 |
|---|---|
| 升级 | 临时签名的 1.0.0 → 1.0.1，纯播放器和带 Server 的旧安装均成功。阻止未知文件和占用。锁住 fonts 触发替换中途回退，原始播放器、服务端六文件或原本无 Server 的状态以及设置均保留。没有测试断电回退 |
| 本机服务端 | 合计工作集 85,008,384 字节、私有提交 53,014,528 字节。953 轮，10 ms 计划周期，最大间隙 27.697 ms，估计跳过 2 个周期，退出后空轮 1 次。公网与生产环境待复测 |
| 桌面 | 快速切换与检索时工作集 95,731,712 字节。另一轮连续播放 32 首自制静音 WAV，逐首确认自然结束，5 分 20.99 秒，系统记录的工作集峰值 99,434,496 字节。对应 Performance/player-rc5.log、continuous-rc5.log |
| 在线授权单曲 | 私仓独立样本 Desmu 首帧 2064 ms、全解码 14431 ms，自然结束事件的来源和曲目身份均相符。Evidence/F3/rc5。原 100 首仍为 0 首严格匹配 |
| 大曲库 | 1,000 行歌单和 5,000 条 FLAC 路径复扫通过。后续实验分支 codex/library-scan 的 27e3eaa 将复扫分配从 19,715,314 降到 14,688,029 字节，构建和两轮定向回归通过，未编入 RC5 |

安装沙盒只完成静态准备。完整安装卸载、极端故障、24 小时连续运行、第二台物理设备、网页浏览器和实际公网均不能据此判定通过。

## 2026-12-20 RC4 候选复验

RC4 二进制 b41042d，私仓 9d92889。实包验收、干净工作树 Full 八分片共枚举 868 项、独立审查 140/140、旧端 C3、四配置断网重连、导出和服务生命周期通过。首次干净包测试发现 WAV 依赖旧桌面输出，已改为临时生成并复测。实际 NSIS 安装与卸载仍待隔离系统运行。

- E5–E8 增加管理器外观设置、部署校验和首次绑定分项恢复。收藏与歌单共用游标，额外同步范围分别选择。修复关闭后台时响应未写完的问题，限制数据目录位于安装树之外。
- G 增加 LX 订阅提醒、摘要确认、隔离初始化与单版本回退。记录在 Tests/rc4-focus.log、lx-update-review.log 与 Screenshots/lx-*.png。
- F 额外授权 FLAC 在 RC4 真实播放器静音自然结束，首帧探针 2949 ms、全解码 17058 ms。另一 MP3 在 360 秒只收到 53.46%。均不并入原固定 100 首，该组严格匹配仍为 0。
- I 本机同时采集后台、管理器、控制工具及子进程，工作集 85,057,536 字节，私有提交 53,276,672 字节。10 ms 计划间隔，最大间距 26.204 ms，估计跳过 1 个周期。桌面播放器工作集 96,006,144 字节。独立 RC3 长稳于 12 月 19 日 23 时 41 分启动，进度见 Tests/soak-19123ec-24h.log，不能计入新版长稳。
- J、K 实际回环 TLS 网关通过三轮。签名更新加入完整 Server，临时签名从纯播放器升级验证六文件及设置。后续新增现有部署预检与中途回退测试，独立验证旧目录与文件占用。

## 2026-12-19 第二轮本地候选 · Windows amd64

**历史版本 19123ec。** 后续 9e14dc6 仅含测试、示例和文档。私仓 9f25e56。两个仓库都在本地 codex/windows-candidate 分支，main 未动。Go 1.27.5，后台 GOFIPS140=certified，未正式签名。以下数据覆盖前一轮同名能力的状态。

| 专项 | 新增与验证 |
|---|---|
| E3–E4、J | 管理器和网页发放一次性新用户邀请，创建独立密码账号。普通用户可登录、查看自己的设备、配对、撤权和退出。设备邀请与注册凭据隔离。原目录回滚保留当前密码及撤权状态，个人备份不含登录凭据。真实后台两轮注册、重启、再登录、偏好读回与撤权通过。见 Tests/accounts-rc3.log、Tests/account.log |
| E5–E8 | 管理器可选择数据目录，旧库只读预览、对比变化后确认。播放器换机恢复可从绑定的共享目录逐个核对缺失包、备份和补齐。发布者不匹配拒绝，已有本地停用状态保留。实际四配置断网编辑与重连通过。见 Tests/restore-profile.log、Tests/candidate-rc3.log |
| F | 二次诊断 100 项中 84 项有候选，659 条均来自单一目录。629 条标题不符，30 条标题相同但歌手不符，严格匹配 0，后续无可统计播放。修复固定源丢失编码、码率、署名及候选时长问题。见 Evidence/F2/report.md、Tests/resolve-before.log 和 resolve-after.log |
| G | Windows x64 内置独立进程 LX 运行环境，支持文件、拖入与公网 HTTPS 直链。只授权一个源，配额及事件范围见 [LX 说明](sources/lx-prototype.md)。无 Node 的打包程序使用自制曲库脚本连测三次，正确命中、完整解码和自然结束均 3/3。超限内存后新动作可继续。没有全平台脚本兼容结论 |
| H–I | 15 张隐藏窗口实拍、MyGo Tester 主题及恢复预览。服务端进程组工作集 84,463,616 字节，私有提交 86,818,816 字节。998 轮，10 ms 采样、最大间隔 30.171 ms，估算跳过 7 周期，1 轮无进程。桌面单独测得工作集 95,186,944 字节。无真实隧道或 ECS |
| K、E9 | 新包 26 项摘要与解包内容比对通过。19123ec 干净工作树 Full 完成，8 个播放器分片枚举 860 项，含条件跳过。独立 140/140、临时签名差分和回退、旧端及 C3、Linux amd64 交叉构建通过。Tests/full-rc3.log、review-rc3.log、upgrade-rc3.log、c3-rc3.log、linux-rc3.log |

第二轮 Windows 实包补测共 8 分 0.182 秒，双用户四设备完成 1,825 轮、7,300 次同步请求和 45 次备份校验。独立的 100 条合成音频回归命中、探测、完整解码均为 100，解析至首帧中位 0.625 ms、P95 0.761 ms，不计自然播放。原始日志见 Tests/soak-rc3.log 和 Tests/sources-overlay-rc3.log。

未完成全部安装向导与无管理员权限场景、极端故障、24 小时长稳、自助密码重置、部分恢复组合、全套 LX 订阅及更新、实源听感和真机公网验收。当前优先使用确有目标录音的授权目录重测，不降低严格门槛。具体证据与部署说明保存在本机 build/windows-candidate。

## 2026-12-19 首轮候选历史记录

本地 `codex/windows-candidate` 以 Music 9b86fc1 和 Sources 4a3db25 为起点。交付的二进制来自 Music a01ab30，493cf33 增加四客户端验收。私仓分支 3a17bd2。两个 main 均未变动。Windows amd64、Go 1.27.5、守护进程 GOFIPS140=certified。下方旧基线表仅作历史对照。

| 范围 | 本次结果与验收边界 |
|---|---|
| E3–E4 | 设备决定用户空间。管理员和普通用户各两台隔离客户端，链接与六位码配对，停服导入歌单后重连，另一设备只收到本用户歌单。旧表事务迁移、预备份、并发兑换、撤权后恢复、配额与独立备份已有测试。无普通用户密码登录或图形化迁移预览 |
| E5–E7 | 独立 MyGo 管理器、后台、控制工具，播放器设置入口及白名单 ZIP 导出。已在独立桌面验证管理器退出后后台继续同步。内置网页支持管理员会话、本机默认、显式 TLS、配对与存储管理。已修复慢表单退出后写入与恢复修改源备份。未用真实浏览器 |
| E8–E9 | 换机可按类别保存或恢复外观歌词偏好和签名包顺序、停用状态。仅匹配本地已装包及发布者，不自动启用。自动同步选择保留。未实现自动补齐全部私人音源或完整单项恢复。三客户端专用测试版通过 C3，独立候选程序通过四配置测试 |
| F–G | 7 个公开入口健康检查 5 成功，2 个返回 503。10 LX 路由只验证断网处理。公开冻结 100 首有 84 条返回候选，严格匹配 0，未进入播放。替代第二组的合成 100 首均可检索、首帧探测和完整解码，未计自然结束。另测 C3 自制 4 秒 WAV 自然结束。JSON 和签名包支持拖入及预览，LX 脚本仍限开发实验 |
| H–I | 首页空态提供导入、文件夹、连接与跳过。MyGo Tester 明暗与缩放帧已保存。独立窗口改软件绘制后本机全进程 WS 峰值 84,226,048 字节，Private Usage 86,728,704 字节。10 ms 采样，最大间距 29.022 ms，估算跳过 4 周期。无生产隧道。大图并发受限，未复现历史播放器 674 MB 峰值 |
| J–K | 干净归档生成 NSIS、便携和独立服务端，25 个摘要一致，中文空格目录启动通过。临时签名升级测试通过。未在系统实际安装或卸载，未使用正式签名或推送更新 |

本机证据位于 `build/windows-candidate/`。优先查阅功能验收矩阵、已知问题、Tests/candidate-final.log、Tests/four-profiles.log、Tests/render-final.log、Evidence/public-100.json、Performance/server.json。代码检查与实测分开。首次全量回归发现旧样本缺少 owner、默认桥端口已占用，修正测试夹具后复测。第二轮发现跳过按钮圆角违规，已改为 8 并重建。复现请从干净工作树用 PowerShell 7.4+ 运行 `scripts/windows-candidate.ps1`（读取 HEAD，使用新输出目录），再用 `scripts/acceptance/candidate.ps1 -SevenZip <7z.exe>` 核对内容。打包流程不依赖私仓。

原库回退必须停服，先留存当前目录，再在隔离副本验证 pre-users 迁移前快照及撤权状态。单用户独立快照恢复到空目录后重新配对。后续优先解决真实授权来源匹配、受限脚本运行能力、完整恢复、长稳与隔离安装，再做双机和生产验收。

### 候选复测

- E9 真实四份静音配置实测，服务端两次异常中断后分别导入歌单，重启自动合并，第二设备仅获得自己的内容。另有 5 分钟回环长测，1,145 轮共 4,580 次同步，28 份备份校验通过。继续保留 24 小时要求。
- H 隐藏窗口明暗交互及本地静音 WAV 通过，保存 15 张窗口截图。独立桌面上实际关闭管理器后仍可同步。未配置更新服务，更新页错误状态可见。K 安装包仅核对解出内容和运行，未触碰已安装客户端。
- I 最终播放器 32 条合成 WAV、快切和队列切换各 30 次、100 次合成搜索。34.76 秒采样期间工作集峰值 91,271,168 字节，私有提交 124,907,520 字节。服务器双指标限额不用于播放器。无外部生产隧道。独立脚本及证据见 `scripts/server/measure`、`Performance/player-rc2.log`。
- a01ab30 干净检出 Full 通过，含 go vet、MyGo vet、非 app 包及 8 个分片（枚举 853 项，含环境条件跳过）。独立审查 28 项各 5 轮通过。签名更新用临时身份并隔离生成版本，未修改正式密钥。候选之后的 493cf33 仅增加集成测试，ed45250 仅修正既有格式，干净归档 gofmt 检查为零。

## 历史记录 · 开工前

## 先处理可复现性

| 位置 | 已有内容 | 风险与下一步 |
|---|---|---|
| Music 历史基线 `7995eb8` | 真实客户端构建基线，含 C 和 D、服务端和控制工具 | 保留旧客户端兼容样本 |
| Music 主线 `06bad82` | 实测用的 `-tunnel` 内置网关、测试和构建说明 | 代码已合入，升级前先核对构建选项、协议和数据版本 |
| Sources 主线 `4a3db25` | 基于 `e8edb01` 增加十个适配入口和桥接 1.4.0 | 代码已合入私有仓库，私有产物不能进入播放器发布包 |

两个临时工作树已移除，已分别建立本机 Git bundle 并通过校验。下一步从主线干净检出复现构建，记录提交、Go 版本、构建选项、摘要和与实测程序的差异。源码合入不等于更新生产环境。

## 专项状态

| 专项 | 状态 | 当前证据与剩余差距 |
|---|---|---|
| A | 部分完成 | 旧 18 个入口中 7 个公开适配、10 个 LX 入口已有配置，含一个聚合。剩余 1 个暂缓。配置数不等于可播数。需固定能力矩阵和授权边界 |
| B | 已有基础 | `a1a4ca9`、`fad245a`、`a38142e`、`bcdee6a` 涵盖候选、歌单导入、错版拒绝和重导冲突。需固定清单重测和双机收敛 |
| C | 核心已实现 | C1 自动同步、C2 组件分发、C3 打包程序验收已有代码与测试。生产客户端尚未内置正式桥接信任身份，当前桥接为本机单独安装 |
| D | 预演通过 | `7995eb8` 的 Windows 回环 HTTPS、隔离双端、资源及恢复预演。保留为回归基线，未覆盖多用户生产迁移 |
| E1 | 已检查 | 已核主机、原网关、快照和独立隧道。真实主机使用 Windows Server 2022、2 vCPU、2 GiB、100 Mbps 峰值。变更前仍需复核还原点、接入条件和可用内存 |
| E2 | 单机通过 | 见下表。缺第二台真实设备、并发分发与备份、换机恢复、凭据轮换和异机回退 |
| E3～E4 | 待开发 | 现为个人单库、多设备、5 分钟一次性邀请。用户空间隔离、用户邀请、短码和扫码尚未交付 |
| E5～E7 | 待开发 | 已有播放器内创建入口、`cloudyd`、`cloudyd-ctl` 和本机管理页基础。缺独立 MyGo 管理窗口、随包导出和受控远程网页 |
| E8～E9 | 部分基础 | 云端可分发包，个人配置一键恢复、跨用户与多机综合验收尚未完成 |
| F | 有单曲证据 | 本轮一个中文结果自然结束。历史两组 100 首清单需分别复测，不能据此报告总体播放率 |
| G | 部分完成 | HTTP、mapped、签名包 v1/v2、私人曲库与组件管理可复用。[LX 实验](sources/lx-prototype.md)只覆盖自写样本。原生适配器不代表可直接导入任意 LX 脚本 |
| H | 部分完成 | 已有 [UI 规范](desktop/ui.md)、导入对话框和部分主题截图。缺新手全流程及跨产品视觉验收 |
| I | 已有基线 | 见资源表。缺大库、并发、长稳、管理窗口和桌面峰值归因 |
| J | 部分完成 | 受保护设备凭据、签名、撤权和快照已有基础。缺多人越权回归、异机恢复、密钥灾备与公开审计 |
| K | 部分完成 | 有打包、更新验签及回退实验，Test 工作流为手动触发。缺主包内置 Server、完整渠道和全新机升级验收 |
| L | 原型 | [Android 技术验证](mobile/android.md)已有共享包和主机测试，无可交付 APK 证据。Linux Server、Docker、NAS 与移动真机待验收 |

## E2 现场记录

- 初次配对曾连接失败，重发一次性邀请后成功。先备份本机库，预览为空，确认后开启自动同步。新增一张空验收歌单，待处理操作从 1 降为 0，服务端确认修订 1、设备 1、变更 1。重复同步无重复，恢复客户端后自动同步成功。此轮没有真实收藏歌曲。
- 经域名和独立隧道进入回环服务。未增加公网监听端口。八条匿名业务 POST 返回 401，管理路径、错误 Host、GET 和带查询请求返回 404，超长配对请求返回 413。正式远程管理网页未发布。
- 三份 v2 包完成签名、云端获取和本机安装。自制样本验证后关闭。抽查启用一个公开源和六个 LX 子源，其余有超时、空结果、解析或上游异常。主客户端中文曲目播放至约 106 秒后队列变动，另一个隔离静音配置对同一结果记录到 269746 ms 的自然结束事件。未人工听辨版本，未完成第二台电脑测试。

### 资源数据

单位为十进制 MB，同一轮分别对各进程的工作集及私有提交求和后取峰值。100 MB 限制适用于服务器。下表以原始字节判定，显示值四舍五入。

| 服务器场景 | 工作集峰值 | 私有提交峰值 | 轮数 | 结论 |
|---|---:|---:|---:|---|
| D 回环复验 | 54.56 | 82.01 | 历史摘要 | 非目标机 |
| 原独立反代、隧道、Server 和备份工具 | 62.91 | 186.25 | 450 | 超限，已停用该方案 |
| 内置网关、独立隧道与备份工具 | 55.14 | 93.30 | 450 | 同条件通过 |
| 内置网关加测，五次备份 | 44.48 | 93.72 | 2000 | 约 35 秒，余量仅 6.28 MB |
| 本机配对及自动同步 | 47.89 | 80.96 | 6507 | 约 310 秒 |
| 已绑定库在线备份 | 50.51 | 93.54 | 300 | 单独测量 |
| 音源列表、下载及播放时段 | 44.77 | 81.53 | 15989 | 约 761 秒，最大采样间隔 82 ms |

实测构建为 Windows amd64，Go 1.27.5，服务端使用 `GOFIPS140=certified`，实际模块 `v1.0.0-c2097c7c`。更换工具链需复测。各场景分开测量，短峰可能漏采。没有同时覆盖多用户、管理窗口、大库、组件分发和备份。

本机另测约 420 秒、3336 轮。播放器平均工作集 216.05 MB、峰值 674.10 MB，桥接平均 71.38 MB、峰值 72.22 MB。两进程同刻合计平均 287.43 MB、峰值 745.39 MB，私有提交峰值 755.68 MB。播放器有 7 个工作集超过 500 MB 的样本，原因待查。

### 证据位置与维护方式

本地忽略目录中的原始报告为 `build/E1/report.md`、`build/E2/report.md`、`build/E2/retest.md`、`build/E2/pairing.md`、`build/E2/sources/report.md`。这些路径只用于定位，不保证新克隆可读。历史 A 和 D 的独立复核原件尚未在本机定位，历史数字以摘要标识。公开文档仅留脱敏结论。

每次推进同步更新本表，并记录日期、专项 ID、版本和环境、输入与样本量、预期、实际、失败项、证据位置、回退结果、下一步和负责人。状态按「待开发 → 开发中 → 已实现待验收 → 验收通过」推进，受阻写原因。工作树实测、主线合入、预览发布、正式发布分开记录。
