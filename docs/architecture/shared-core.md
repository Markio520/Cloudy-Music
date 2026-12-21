# Cloudy Music 共享业务核心架构（Shared Core）

2026-12-21 · 第一阶段交付 · 适用于桌面三端（Windows / Linux / macOS）与未来移动端（Android / iOS / iPadOS）。

## 1. 架构分层与依赖方向

Cloudy Music 坚持 **Go 共享业务核心 + 平台原生/MyGo 界面壳** 架构：

```mermaid
flowchart TD
  App["internal/app (MyGo 桌面三端 UI 壳)"]
  Mobile["mobile/client (移动端薄层，当前暂缓)"]
  Server["cmd/cloudyd + internal/serverui (独立服务端)"]

  Library["internal/library (曲库 SQLite v5 / 歌单排序 / 迁移 / 备份)"]
  Recommend["internal/recommend (每日推荐 / 私人 FM 状态机)"]
  History["internal/history (播放历史 / 听歌账本 / 报告)"]
  SyncClient["internal/syncclient (私人云客户端同步 / SecretStore)"]
  CustomSource["internal/customsource (音源配置 / 搜索合并 / 隔离)"]
  PlaylistImport["internal/playlistimport (歌单解析 / 导入匹配)"]
  Download["internal/download (下载器 / 通用任务队列 / 缓存裁剪)"]
  Local["internal/local (本地标签 / 本地曲目匹配)"]
  Lyrics["internal/lyrics (歌词解析与时间定位)"]
  Player["internal/player (播放引擎 / 会话持久化)"]
  PrivateCloud["internal/privatecloud (私人云协议与服务端)"]
  Model["internal/model (核心领域模型)"]

  App --> Library
  App --> Recommend
  App --> History
  App --> SyncClient
  App --> CustomSource
  App --> PlaylistImport
  App --> Download
  App --> Local
  App --> Lyrics
  App --> Player
  App --> PrivateCloud

  Mobile --> Lyrics
  Mobile --> PrivateCloud
  Mobile --> Library
  Mobile --> Recommend
  Mobile --> History
  Mobile --> SyncClient

  Server --> PrivateCloud
  Library --> Model
  Recommend --> Model
  Recommend --> CustomSource
  History --> Model
  SyncClient --> Model
  SyncClient --> PrivateCloud
  SyncClient --> CustomSource
  Player --> Model
  Player --> CustomSource
  Model --> CustomSource
```

### 核心硬约束

1. **零界面依赖**：`internal/library`、`internal/recommend`、`internal/history`、`internal/syncclient`、`internal/local`、`internal/playlistimport`、`internal/customsource`、`internal/download`、`internal/lyrics`、`internal/model` 均不得直接或传递导入 `github.com/egoist/mygo`。
2. **零循环依赖**：所有共享包仅向更底层模型或协议包单向依赖；`internal/app` 作为最上层桌面装配壳调用共享核心。
3. **显式路径注入**：共享业务包不得调用 `mygo.App.Path` 或硬编码 `USERPROFILE` 等单一平台环境变量，必须通过显式目录/文件路径参数接收存储位置。
4. **UI 不直连 SQL**：桌面界面文件（如 `ui_private_cloud.go`）不得直接导入 `database/sql`，所有数据库读写通过 `internal/library` 与 `internal/syncclient` 统一承载。

## 2. 第一阶段新增与强化共享模块职责

| 模块 | 状态 | 核心职责 | 可脱离窗口独立测试 | 未来移动端复用就绪度 |
|---|---|---|---|---|
| `internal/library` | **第一阶段新建** | 歌单纯排序（`MoveIDs`/`ReorderTracks`）、`library.sqlite` v5 schema 与 v0→v5 迁移、曲目标识与跨源去重、收藏/歌单 CRUD、快照备份与恢复 | 是（13 项单测） | **就绪**（纯 Go + `modernc.org/sqlite`；iOS 需在阶段 6 评估 SQLite 驱动） |
| `internal/recommend` | **第一阶段新建** | 确定性每日推荐打分引擎（日期种子、收藏/历史加权、歌手多样性、同歌异版去重、冷启动、负反馈、无损优先）与私人 FM 状态机（候选池、已播、轮换、跟随与取消） | 是（14 项单测 + 基准） | **完全就绪**（纯 Go、无平台依赖） |
| `internal/history` | **第一阶段新建** | 路径注入的 `history.json`（500 条 LRU、10 秒门槛）、NDJSON 听歌账本与周/周期听歌报告统计 | 是（9 项单测） | **完全就绪**（纯 Go、无平台依赖） |
| `internal/syncclient` | **第一阶段新建** | 私人云客户端三阶段同步、分项同步范围与游标、冲突副本与恢复、歌单导入清单同步、换机恢复预检与 `SecretStore` 凭据保护接口（Windows DPAPI + 非 Windows 降级桩） | 是（8 项单测，含回环服务端与 DPAPI 迁移） | **就绪**（需在移动端接入 Android Keystore / iOS Keychain 实现 `SecretStore`） |
| `internal/local` | **第一阶段强化** | 新增纯本地曲目匹配索引（`MatchIndex`、`Fold`、`MatchKey`、2 秒时长容差） | 是 | **完全就绪** |
| `internal/playlistimport` | **第一阶段强化** | 新增纯歌单导入匹配、版本区分（原唱/翻唱/现场/纯音乐）、去重与候选分类（保持严格标准库白名单 `purity_test.go`） | 是 | **完全就绪** |
| `internal/customsource` | **第一阶段强化** | 新增路径注入的音源配置持久化（`ReadConfig`/`WriteConfig`）、草稿校验、导入过滤、搜索结果跨源去重与防过期覆盖（`SearchGuard`、`MergeTracksWithDedup`、`BuildFilteredQueue`） | 是 | **完全就绪**（LX 脚本执行按平台受控关闭） |
| `internal/download` | **第一阶段强化** | 新增泛型任务队列（`JobQueue[T, K]` 状态/取消/重试/持久化）与磁盘缓存 LRU 裁剪（`TrimDir`、`TrimHistory`、`TrimMap`） | 是 | **完全就绪** |
| `internal/player` | **第一阶段强化** | 新增路径注入的 `session.go`（播放会话与断点恢复序列化、异步合并写入与退出刷盘）；播放引擎主体（12 个文件）暂保留 `mygo/audio` 耦合，延至阶段 4 评估解耦 | 会话层独立可测 | 会话层就绪；引擎层待阶段 4/6 按需抽象 `AudioOutput` |
| `internal/privatecloud` | **第一阶段修复** | `PackageInfo` / `PackageSourceInfo` 移出 `!android` 服务端文件至跨平台 `packages_client.go`，恢复 `android/arm64` 交叉编译 | 是 | **完全就绪** |

## 3. 暂缓拆解项与技术依据

1. **`internal/player` 的 `mygo/audio` 与 `mygo.NowPlayingModule` 解耦（P1-19）**：当前 12 个音频解码/无缝/DSP 文件直接调用 `mygo/audio`。阶段 1～3 全部桌面端（Windows / Linux / macOS）共用 MyGo 与 `mygo/audio`，提前插入抽象适配层会增加无缝切歌与 `automix` 时序回归风险且无阶段 1～3 收益，故保留原状、延至阶段 4 实机适配或阶段 6 移动端立项时按真实需求抽象。
2. **`internal/model` 对 `internal/customsource` 的单向依赖（P1-19）**：仅 `model.go` 中 2 处引用（`Track.Candidates` 与 `FromSourceTrack`），`customsource` 不反向导入 `model`，当前无循环依赖，保持简洁不过度拆分。
3. **四个孤立包处置（P1-20）**：`internal/songmatch`、`internal/discord`、`internal/ocr`、`internal/ai` 当前均零外部调用且独立单测全部通过。按规范不擅自删除：建议后续优先评估将 `internal/songmatch` 与 `internal/playlistimport` 整合；其余三个保持休眠待产品决策。

## 4. 后续开发约束

- 新增不依赖窗口的业务规则时，必须直接编写在对应的共享包（`internal/library`、`recommend`、`history`、`syncclient` 等）中并补充无窗口单测，`internal/app` 仅保留界面交互、状态展示与轻量胶水。
- 任何新增共享包合入前，必须验证 `go list -f '{{.Deps}}' ./internal/<pkg>` 不包含 `mygo`。
