# Cloudy Music 项目源码结构与模块审计

2026-12-21 · 代码基线 `main @ dab209d` · 审计范围：`D:\Cloudy-Music`（只读核对 `D:\Cloudy-Sources` 跨仓边界，排除 `build/` 历史副本）。

## 1. Go 模块与可执行入口

| 模块 / 入口 | 路径 | 说明 |
|---|---|---|
| 根 Go 模块 | `go.mod` (`github.com/Markio520/Cloudy-Music`) | `go 1.27.3`（工具链 `.go-version` 为 `1.27.5`），已声明 `ignore build`，通过 `tool github.com/egoist/mygo/cmd/mygo` 集成 MyGo（替换为 `github.com/nya-owo/mygo`） |
| 移动端独立模块 | `mobile/go.mod` (`github.com/Markio520/Cloudy-Music/mobile`) | 通过 `replace => ..` 复用根仓协议，UI 使用 `gioui.org v0.10.3` |
| 桌面主程序入口 | `main.go` | 多模式单二进制：`--cloudy-lx-worker` 运行受限 LX JS 子进程；`automix.IsHelper` 运行过渡辅助进程；默认启动 `app.Run()` 桌面界面 |
| 服务端与工具入口 | `cmd/cloudyd`、`cmd/cloudyd-ctl`、`cmd/cloudy-server`、`cmd/migrate-library`、`cmd/sourcepack`、`cmd/bridgepack` | 分别对应无界面私人云守护进程、CLI 运维工具、Windows 原生管理窗口、离线旧库迁移工具、音源包签发工具和桥接包签发工具 |

## 2. 源码与测试规模盘点

全仓受跟踪业务代码共 **501** 个 `.go` 文件（**116,735** 行），测试代码共 **476** 个 `*_test.go` 文件（**72,372** 行），合计 **977** 个 `.go` 文件（**189,107** 行）。

| 包路径 | 业务 `.go`（行数） | `*_test.go`（行数） | 角色定位 |
|---|---:|---:|---|
| `.` (`main.go`) | 1 (25) | 0 (0) | 多模式主入口 |
| `cmd/*`（6 个子命令） | 8 (942) | 7 (449) | 独立服务端、CLI 与打包工具 |
| `icon` | 1 (120) | 0 (0) | 图标生成工具 |
| `internal/app` | **260 (71,282)** | **269 (41,656)** | **桌面端巨石包（占全部业务代码 61.1%）** |
| `internal/player` | 41 (12,721) | 59 (9,252) | 播放引擎、解码器、DSP、队列（耦合 `mygo/audio`） |
| `internal/privatecloud` | 26 (5,603) | 22 (4,402) | 私人云协议客户端与服务端（服务端以 `!android` 隔离） |
| `internal/serverui` | 15 (3,712) | 10 (1,907) | Windows 专属 Cloudy Server 原生管理界面 |
| `internal/customsource` | 20 (3,245) | 19 (2,501) | HTTP / 映射 / 私人曲库 / LX 音源适配与搜索 |
| `internal/playlistimport` | 11 (1,848) | 4 (946) | 多格式歌单解析器（CSV/JSON/M3U/TXT/XLSX/链接） |
| `internal/flacframe`（含 6 子包） | 12 (1,799) | 0 (0) | 帧级 FLAC 解码与定位 |
| `internal/local` | 5 (1,353) | 7 (552) | 本地音频标签与伴随歌词读取 |
| `internal/speech` | 9 (1,155) | 4 (383) | 语音/字幕运行时（`purego`） |
| `internal/automix` | 9 (1,142) | 4 (456) | 智能过渡辅助进程编排 |
| `internal/ai` | 9 (1,119) | 2 (441) | **孤立包（0 外部调用方）** |
| `internal/lyrics` | 6 (1,056) | 5 (488) | LRC/KRC/TTML/逐字歌词解析（零内部依赖） |
| `internal/beat` | 5 (991) | 1 (48) | 节拍分析 |
| `internal/sourcepack` | 5 (896) | 5 (524) | 签名音源包 v1/v2 获取、验签与存储 |
| `internal/download` | 3 (855) | 5 (567) | 下载拉取、目录布局与标签写入 |
| `internal/ocr` | 6 (646) | 2 (117) | **孤立包（0 外部调用方）** |
| `internal/scene` | 4 (590) | 1 (83) | 歌词驱动的舞台视觉场景 |
| `internal/songmatch` | 3 (478) | 1 (207) | **孤立包（0 外部调用方）** |
| `internal/model` | 5 (410) | 3 (244) | 核心领域模型（`Track`、`Playlist`、`SourceKey`） |
| `internal/lxhost` | 3 (406) | 4 (476) | LX 子进程宿主与 Windows Job Object 隔离 |
| `internal/onnx` | 3 (380) | 0 (0) | ONNX Runtime 动态加载（`purego`） |
| `internal/discord` | 3 (375) | 2 (250) | **孤立包（0 外部调用方）** |
| `internal/lxworker` | 2 (265) | 2 (267) | `goja` 受限 JS 执行器 |
| 其余支撑包（`bridgecomponent`、`cloudmark`、`serverbundle`、`cover`、`diag`、`buildproof`、`winsecret`、`atomicfile`、`lxwire`） | 11 (1,002) | 6 (347) | 桥接验签、品牌图形、内嵌服务校验、DPAPI、原子写与线协议 |
| `mobile` + `mobile/client` | 2 (151) | 1 (109) | 极简 Gio Android 验证壳 |
| `scripts/*`（7 个子包） | 13 (2,201) | 29 (5,539) | 验收、沙盒、签名升级、分片测试、资源采样与构建证明 |

## 3. `internal/app` 内部职责拆解

`internal/app` 当前包含 260 个业务文件，其中 **176 个导入 `mygo`/`mygo/ui`**，**84 个完全不依赖 `mygo`**（属于可逐步下沉的纯逻辑与存储层）。按职责可分为：

1. **界面视图、布局与控件（67 文件）**：`ui_*.go`、`nav_keep.go`、`sidebar_size.go` 等。
2. **视觉背景、舞台场景与动效（29 文件）**：`backdrop*.go`、`stage_*.go`、`page_gallery*.go`、`motion_kit.go` 等。
3. **窗口、托盘、迷你窗、快捷键与系统钩子（36 文件）**：`tray*.go`、`ui_mini.go`、`mini_*.go`、`ui_notch.go`、`notch_darwin.go`、`keys*.go`、`thumbbar.go`、`thumbswitch*.go`、`assoc_*.go`、`osversion_*.go`、`cputime_*.go` 等。
4. **歌词渲染与桌面歌词（21 文件）**：`desk_*.go`、`lyric_*.go`、`lyrics_*.go`、`own_lyrics.go`、`ui_float.go`。
5. **播放会话、队列、音效与恢复（14 文件）**：`session.go`、`resume.go`、`offline_queue.go`、`outputs.go`、`crossfade.go`、`auto_effects.go`、`automix.go`、`chorus.go`、`captions.go` 等。
6. **核心状态、设置与生命周期（14 文件）**：`app.go`、`app_state.go`、`settings*.go`、`fonts.go`、`theme_reveal.go`、`power_saver.go`、`mem_release.go` 等。
7. **音源选择、音源包、桥接与 LX（13 文件）**：`custom_source*.go`、`source_*.go`、`sourcepack*.go`、`lx_*.go`、`bridge_*.go`、`server_bundle.go`。
8. **私人云同步、账号、范围与恢复（12 文件）**：`private_sync*.go`、`cloud_*.go`。
9. **更新、反馈与自动化调试（16 文件）**：`updates.go`、`update_server.go`、`automation*.go`、`debug_*.go` 等。
10. **收藏、歌单、SQLite 存储与迁移（8 文件）**：`independent_store.go`、`independent_library.go`、`independent_playlists.go`、`playlist_order.go`、`library_identity.go`、`library_migrate.go`、`persist_track.go`、`track_identity.go`。
11. **封面与磁盘缓存（8 文件）**：`artwork*.go`、`art_disk.go`、`cover_*.go`、`own_covers.go`、`cache*.go`。
12. **本地曲库与监听（5 文件）**：`local_library.go`、`local_match.go`、`watch_*.go`、`album_order.go`。
13. **歌单导入与匹配（5 文件）**：`playlist_import*.go`、`playlist_match.go`。
14. **下载与离线任务队列（4 文件）**：`downloads*.go`、`independent_download.go`、`jobqueue.go`。
15. **播放历史与听歌报告（3 文件）**：`history.go`、`listen_log.go`、`listen_report.go`。
16. **搜索目录与推荐/私人 FM（4 文件）**：`independent.go`、`ui_search.go`、`independent_picks.go`、`independent_fm.go`。

## 4. 核心依赖关系与架构风险

```mermaid
flowchart LR
  Main["main.go"] --> App["internal/app (260 files)"]
  App --> Player["internal/player"]
  App --> PC["internal/privatecloud"]
  App --> CS["internal/customsource"]
  App --> SP["internal/sourcepack"]
  App --> PI["internal/playlistimport"]
  App --> DL["internal/download"]
  App --> Local["internal/local"]
  App --> Lyrics["internal/lyrics"]
  App --> Model["internal/model"]
  Player --> Model
  Player --> CS
  Model --> CS
  CS --> LX["internal/lxhost + lxwire"]
  SP --> CS
  PC --> SP
  Mobile["mobile/client"] --> Lyrics
  Mobile --> PC
  Mobile --> SP
```

### 已识别的关键架构问题

1. **巨石对象与界面耦合**：`internal/app/app.go` 中的 `type app struct` 聚合约 180 个字段，将窗口句柄、滚动状态、着色器缓存与曲库、同步、推荐、搜索等业务状态绑定在一起；多数业务方法直接调用 `a.post(...)`、`a.redraw()`、`a.say(...)` 与 `mygo.App.Path(...)`。
2. **SQLite 事务高度集中且渗透至 UI**：`internal/app` 中有 9 个文件直接使用 `database/sql`，所有读写复用单一 `runLibrary` 串行队列（`chan libraryCommand`），且界面文件 `ui_private_cloud.go` 直接导入 `database/sql`。
3. **包级全局状态**：存在 `var independent bool`、`http.DefaultTransport = offlineTransport{}` 全局改写、`var isolatedProfile bool`、`var automationDriving atomic.Int32` 以及十余个测试替换钩子，不利于多实例测试与核心复用。
4. **`internal/model` 反向依赖 `internal/customsource`**：导致任何只引用基础模型的共享包都会传递依赖音源与 LX 宿主层；第一阶段抽离 `internal/library` 时需防止形成循环依赖。
5. **`internal/player` 耦合 `mygo/audio`**：12 个文件直接依赖 `mygo/audio` 与 `mygo.NowPlayingModule`，桌面三端可共用，但未来移动端接入需先抽象音频输出与媒体会话接口。
6. **四个零外部调用孤立包**：`internal/ai`、`internal/discord`、`internal/ocr`、`internal/songmatch` 当前无任何业务调用方。本阶段仅登记记录，不擅自删除，后续在第一阶段按需评估接入（如 `songmatch`）或清理。
7. **跨仓边界清晰**：只读核对 `D:\Cloudy-Sources` 确认两仓之间零 Go 模块导入耦合，完全通过运行时 HTTP JSON 契约与签名清单交互，符合仓库边界要求。

## 5. 文档与构建目录盘点摘要

- **文档体系**：整理前 `docs/` 共 50 个文件（根级 19 个平铺文件 + `docs/handoff/` 31 个历史交接文件），`scripts/` 下另有 5 份专项 `.md` 运维/验收说明。第零阶段已完成分类整理、入口导航与全部引用修复，历史交接证据保持零修改。
- **构建产物（`build/`）**：整理前顶层散落 101 项（54 个目录、47 个文件，合计 58,331 文件、约 19.56 GB），其中包含 21,502 个历史克隆 `.go` 文件与 16 个未受嵌套 `go.mod` 保护的裸 `.go` 文件，导致本地 `go list ./...` 被 12 个 `build/` 路径污染、`gofmt -l .` 扫描 35+ 误报。第零阶段已通过 `go.mod` 增加 `ignore build`、收敛 `gofmt` 范围及无损归类彻底消除污染。

## 6. 第一阶段抽离后结构变化（2026-12-21 更新）

第一阶段完成后，共享核心落地情况（详见 [shared-core.md](shared-core.md)）：
- **`internal/app` 业务代码规模**：从 71,282 行下降至 **67,073 行**（净减少 **4,209 行**，通用算法、SQLite 存储/迁移、同步状态机、历史账本、推荐/FM 状态机与任务队列已下沉至独立共享包）。
- **新增 4 个零 `mygo` 共享核心包**：`internal/library`（5 业务文件 1,446 行 / 3 测试文件 708 行）、`internal/recommend`（2 业务文件 925 行 / 2 测试文件 604 行）、`internal/history`（4 业务文件 860 行 / 3 测试文件 314 行）、`internal/syncclient`（7 业务文件 2,431 行 / 2 测试文件 511 行）。
- **强化 5 个既有共享包**：`internal/local/match.go`、`internal/playlistimport/match.go`、`internal/customsource/{store,catalog}.go`、`internal/download/{jobqueue,cache_trim}.go`、`internal/player/session.go`。
- **界面解耦与孤立包结论**：`internal/app/ui_private_cloud.go` 已完全移除 `database/sql` 直接依赖；4 个孤立包（`ai`、`discord`、`ocr`、`songmatch`）已完成审查并确认零外部调用、单测全绿，保留待后续产品/集成决策。

