# 第一阶段共享核心抽离详细任务清单（已完成归档）

2026-12-21 · **本清单对应的第一阶段 6 个批次（P1-01 ～ P1-20）已全部完成**。最终共享核心架构见 [shared-core.md](shared-core.md)，实测验收结果见 [第一阶段验收报告](../testing/phase-1-report.md)。

本清单基于对 `dab209d` 源码的实测审计制定，并按「小步抽离、先锁行为测试、再切换桌面调用、每批可独立回退」的方式在第一阶段全部落地。

## 1. 候选新包与既有包复用原则

优先复用现有 `internal/model`、`internal/lyrics`、`internal/local`、`internal/download`、`internal/playlistimport`、`internal/customsource`、`internal/sourcepack`、`internal/player`、`internal/privatecloud`。仅在现有包无法自然承载且职责边界清晰时，按需创建以下候选包（**严禁预先创建空目录**）：

| 候选包 | 建议结论 | 理由 |
|---|---|---|
| `internal/library` | **建议新建（高价值）** | 承接 `library.sqlite`（v5 schema 与迁移）、收藏/歌单 CRUD、歌单排序、导入记录存储与本地曲库索引编排。当前 SQL 核心无 `mygo` 依赖，抽离后桌面与未来移动端均可直接复用 |
| `internal/syncclient` | **建议新建（高价值）** | 承接私人云客户端同步状态机、冲突副本、排序游标、分项范围、备份恢复与配置同步，通过小接口访问 `internal/library` 存储与平台凭据层，避免循环依赖 |
| `internal/recommend` | **建议新建（中价值）** | 承接 `independent_picks.go`（526 行，已零 `mygo` 依赖）与 `independent_fm.go`（575 行），统一每日推荐排序与私人 FM 候选池规则 |
| `internal/history` | **建议新建（轻量）** | 承接 `history.go`、`listen_log.go`、`listen_report.go`（约 910 行），采用独立 JSON/NDJSON 存储，无 SQLite 依赖，边界干净 |

## 2. 15 项核心能力归属与抽离矩阵

| # | 能力域 | 当前文件 / 包 | 当前职责 | 主要依赖 | 建议目标位置 | 是否抽离 | 难度 | 潜在风险 | 验收方式 | 优先级 / 顺序 |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | **本地曲库** | `internal/local/*`、`internal/app/local_library.go`、`local_match.go`、`watch_*.go`、`album_order.go` | 标签扫描（`local`）、目录统计、离线目录保留、`local-music.json` 索引、曲目匹配与目录监听 | `internal/local`、`internal/download`、`mygo.App.Path` | 扫描与标签留 `internal/local`；索引与匹配编排入 **`internal/library`**；`watch_*.go` 留平台适配层 | 是（编排层） | 中 | `local_library.go` 混有 `a.post`/UI 定时器 | 脱离窗口测试扫描统计、离线保留与 `local_match`，大库回归通过 | **P1（第 2 批）** |
| 2 | **收藏与歌单** | `internal/app/independent_store.go`、`independent_library.go`、`independent_playlists.go`、`playlist_order.go`、`library_identity.go`、`persist_track.go`、`track_identity.go` | `library.sqlite`（v5）存取、收藏（`-1`）、最近（`-2`）、自建歌单、拖拽排序、去重与串行写入队列 | `modernc.org/sqlite`、`internal/model`、`mygo.App.Path` | **`internal/library`**（路径注入，先从 `playlist_order.go` 纯函数切入） | 是 | 高 | `libraryCommand` 单通道复用 CRUD/导入/同步，拆解时须保留事务原子性 | 现有 `playlist_order_test.go` 与 `independent_*_test.go` 迁移并脱离窗口全绿 | **P0（第 1 批起点）** |
| 3 | **播放历史** | `internal/app/history.go`、`listen_log.go`、`listen_report.go` | `history.json`（500 条 LRU、10 秒门槛）、NDJSON 听歌日志与年度/周期报告聚合 | `internal/model`、`mygo.App.Path` | **`internal/history`**（注入数据目录路径，回调替代 `a.redraw()`） | 是 | 低 | 几乎无耦合，仅需剥离 `a.redraw()` 与默认路径 | 单元测试 10 秒阈值、去重、500 上限与报告统计 | **P2（第 4 批）** |
| 4 | **搜索与筛选** | `internal/app/independent.go`、`ui_search.go`、`internal/customsource/search.go` | 多源目录检索、本地/下载合并、不可播剔除、`originalFirst` 排序与搜索历史 | `internal/customsource`、`internal/model`、`a.settings` | 合并/去重/排序规则入 **`internal/customsource`**；页面与输入框留 `internal/app` | 部分 | 中 | 与 `a.catalog` 状态及 `a.pl.Err()` 反馈耦合 | 无窗口验证切源防覆盖、筛选排序与空结果不回退全库 | **P2（第 4 批）** |
| 5 | **音源选择** | `internal/customsource/*`、`sourcepack/*`、`lxhost/*`、`lxworker/*`、`internal/app/custom_source*.go`、`source_*.go`、`sourcepack*.go`、`lx_*.go`、`bridge_*.go` | 音源配置持久化（`custom-sources.json`）、运行时快照、凭据、包更新、LX 与桥接管理 | `customsource`、`sourcepack`、`lxhost`、`bridgecomponent`、`winsecret` | 适配器保留原包；配置读写校验移入 **`internal/customsource`**；抽象凭据存储接口 | 部分 | 中 | `sourceSettings` 混有 UI 表单句柄；凭据强依赖 Windows DPAPI | 配置校验、启停保持与运行时快照测试 | **P1（第 2 批）** |
| 6 | **播放队列** | `internal/player/queue.go`、`player.go`、`mode.go`、`internal/app/session.go`、`resume.go`、`offline_queue.go` | 播放模式与队列操作（`player`）、`session.json`/`resume.json` 异步保存与离线队列恢复 | `internal/player`、`internal/model`、`mygo.App.Path` | 队列保留 **`internal/player`**；会话持久化下沉至 **`internal/player`**（路径注入） | 部分 | 低-中 | `session.go` 嵌入 `app` 的 `resumeSource` 结构 | 会话序列化、合并写入与重启恢复测试 | **P2（第 4 批）** |
| 7 | **每日推荐** | `internal/app/independent_picks.go` | 确定性每日推荐打分（`rankLocalSongsWithOptions`）、日期种子、负反馈与无损筛选 | `internal/model`、`internal/customsource`、`internal/local` | **`internal/recommend`** | 是 | 低 | 已零 `mygo` 依赖，仅薄包装挂在 `*app` 上 | 固定时钟与偏好输入的纯单测 | **P1（第 1 批快赢）** |
| 8 | **私人 FM** | `internal/app/independent_fm.go` | 种子选择、未播池维护、远端补货、队列跟随与负反馈跳过 | `internal/model`、`internal/customsource`、`internal/player`（含 1 处多余 `mygo/ui` 导入） | **`internal/recommend`**（`FMController` 注入检索与队列接口） | 是 | 中 | 直接改写 `a.pl.Queue()` 与调用 `a.playList()` | 状态机单测：普通暂停不消耗候选、切回队列停止跟随、负反馈生效 | **P2（第 3 批）** |
| 9 | **下载与缓存** | `internal/download/*`、`internal/player/cache.go`、`internal/app/downloads*.go`、`independent_download.go`、`jobqueue.go`、`cache*.go`、`art_disk.go` | 音频下载、目录与标签写入（`download`）、音频缓存（`player`）、任务队列与磁盘裁剪（`app`） | `download`、`player`、`local`、`mygo.Dialog`、`mygo.App.Path` | 核心保留 **`internal/download`**；通用 `jobQueue` 与无界面下载管理下沉至 `download` | 部分 | 中 | `downloads.go` 混有文件选择对话框与列表布局状态 | 无界面任务队列、重试与缓存裁剪测试 | **P3（第 5 批）** |
| 10 | **歌词解析** | `internal/lyrics/*`、`internal/local/lyrics.go`、`internal/app/lyrics_download.go`、`own_lyrics.go`、`lyric_*.go` | LRC/KRC/TTML/逐字解析与时间定位（`lyrics`）、本地歌词（`local`）、下载缓存与桌面渲染（`app`） | `internal/lyrics` 零内部依赖 | **核心已就绪（`internal/lyrics`）**；仅可选将纯下载缓存并入 `lyrics`/`download`，渲染留 `app` | 否（核心已独立） | 低 | `lyric_sweep.go` 依赖着色器，须留桌面 UI | 现有 `internal/lyrics` 与 `mobile/client` 单测 | **P3（按需）** |
| 11 | **私人云同步** | `internal/privatecloud/*`、`internal/app/private_sync*.go`、`cloud_*.go`、`playlist_import_sync.go`、`ui_private_cloud.go`、`mobile/client/client.go` | 服务端与协议（`privatecloud`）；客户端复制 v2、冲突副本、排序游标、分项范围、恢复与凭据（`app`） | `privatecloud`、`database/sql`、`model`、`customsource`、`winsecret` | **`internal/syncclient`**（依赖 `privatecloud` + `library` 存储接口 + 凭据接口） | 是（跨端关键） | 高 | 与 `library.sqlite` 事务深度交织；`ui_private_cloud.go` 直接导入 `database/sql` | 脱离窗口对回环 `privatecloud.Server` 跑通双机冲突、分项恢复与撤权测试 | **P1（第 3 批）** |
| 12 | **数据导入与迁移** | `internal/playlistimport/*`、`cmd/migrate-library`、`internal/app/library_migrate.go`、`playlist_import*.go`、`playlist_match.go` | 离线文件解析（`playlistimport`）、SQLite v0→v5 迁移、歌单导入匹配与差异重导 | `playlistimport`、`database/sql`、`customsource`、`model` | `library_migrate.go` 与导入存储入 **`internal/library`**；`playlist_match.go` 入 **`internal/playlistimport`**（同步评估复用孤立包 `internal/songmatch`） | 是 | 中 | 涉及 v0→v5 数据库迁移与 `playlist_import_sync` 跨边界交互 | 旧库升级/回退单测 + 重导去重与手动锁定单测 | **P1（第 2 批）** |
| 13 | **播放引擎** | `internal/player/*`、`flacframe/*`、`beat/*`、`automix/*`、`onnx/*` | 流媒体缓冲、多格式解码、无缝切换、交叉淡入、DSP/音效、响度与波形 | `mygo/audio`、`mygo.NowPlayingModule`、`purego` | **保留在 `internal/player`**，后期抽象 `AudioOutput` 与 `MediaSession` 接口以解除对 `mygo/audio` 的强绑定 | 仅接口解耦 | 高 | 12 个文件直接引用 `mygo/audio`；`automix`/`onnx`/`speech` 缺少移动端编译标签 | 桌面三端直接复用；抽象后用 mock sink 验证解码、无缝与 DSP | **P2（第 5 批/阶段 4 前置）** |
| 14 | **界面与交互** | `internal/app/ui_*.go`、`backdrop*.go`、`stage_*.go`、`page_gallery*.go`、`motion_kit.go`、`app.go`（约 160 文件） | MyGo 桌面三端共用界面、着色器、舞台、手势、拖拽与弹窗 | `github.com/egoist/mygo`、`mygo/ui`、`mygo/shader` | **保留在 `internal/app`**，不强行抽象跨桌面/移动端 UI | 否 | N/A | 强行统一桌面与移动端 UI 会引入高维护成本 | 现有 `internal/app` 八分片与视觉回归测试 | **保留原位** |
| 15 | **平台相关能力** | `internal/app/*_windows.go`、`*_other.go`、`notch_darwin.go`、`internal/winsecret`、`lxhost/process_*.go`、`player/mf_windows.go`、`serverbundle/pin_*.go` | 托盘、快捷键、桌面歌词窗口、任务栏、文件关联、目录监听、DPAPI、LX 沙盒、WinMF 解码、macOS 刘海 | `golang.org/x/sys/windows`、`purego/objc`、`mygo` | 仅在调用方抽离小接口（`PathProvider`、`SecretStore`、`FolderWatcher`），各系统实现继续保留在平台文件 | 仅接口边界 | 中 | 非 Windows 端存在明文凭据、无 AAC 解码、LX 关闭与无目录监听等差距 | 跨平台交叉编译 + 目标系统实机/隔离冒烟验证 | **P2（随阶段 1/4 推进）** |

## 3. 推荐实施顺序（第一阶段起手路径）

为降低风险并快速见到工程收益，推荐按以下顺序与第二阶段 Windows 收尾交叉推进：

1. **第 1 批（低风险起手与地基准备）**：
   - **1a. 歌单排序纯规则抽离**（按 [desktop-first.md](desktop-first.md) 示例，从 `internal/app/playlist_order.go` 的 `moveIDs` / `reorderTracks` 入手，建立 `internal/library` 并保留全部拖拽与歧义回归测试）。
   - **1b. 每日推荐排序抽离**（`internal/app/independent_picks.go` 已零 `mygo` 依赖，低风险迁入 `internal/recommend`）。
   - **1c. 路径提供者注入**（为新抽离包统一注入 `DataDir` / `CacheDir`，不再直接调用 `mygo.App.Path`）。
2. **第 2 批（曲库、迁移与音源配置）**：
   - 抽离 `library.sqlite` 核心存储与 v0→v5 迁移（`independent_store.go`、`library_migrate.go`、`library_identity.go`、`independent_playlists.go`）至 `internal/library`，将 `ui_private_cloud.go` 中的 `database/sql` 依赖彻底移出 UI 层。
   - 抽离本地曲库索引编排（`local_library.go`、`local_match.go`）、歌单导入匹配（`playlist_match.go`）及音源配置持久化（`custom_source.go` 非 UI 部分）。
3. **第 3 批（私人云客户端同步与私人 FM）**：
   - 在 `internal/library` 提供清晰事务接口后，抽离 `private_sync*.go`、`cloud_scope.go`、`cloud_restore.go`、`cloud_profile*.go`、`playlist_import_sync.go` 至 `internal/syncclient`，并抽离 `SecretStore` 凭据接口。
   - 抽离 `independent_fm.go` 状态机至 `internal/recommend`。
4. **第 4 批（播放历史、搜索规则与会话持久化）**：
   - 抽离 `history.go`、`listen_log.go`、`listen_report.go` 至 `internal/history`。
   - 整理 `independent.go` 搜索合并规则至 `internal/customsource`，将 `session.go` / `resume.go` 持久化下沉至 `internal/player`。
5. **第 5 批（下载任务队列与播放引擎解耦评估）**：
   - 抽离通用 `jobQueue` 与无界面下载管理至 `internal/download`。
   - 评估 `internal/model -> internal/customsource` 反向依赖解耦，以及 `internal/player` 的 `AudioOutput`/`MediaSession` 接口抽象（为阶段 4 与未来阶段 6 铺路）。
   - 同步处置 4 个孤立包（`internal/ai`、`internal/discord`、`internal/ocr`、`internal/songmatch`）的去留。
