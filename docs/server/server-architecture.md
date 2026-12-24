# Cloudy Server 架构与模块边界

本文档说明 Cloudy Music 私人云服务端（Cloudy Server，`1.1.0`）的二进制组成、核心 Go 包边界、数据库与并发锁机制、生命周期控制及安全边界。

> **状态说明**：本架构所描述的服务端核心、Windows 图形管理端、本地控制通道、回环 HTTPS 预演与 Web 管理后台均**已实现并通过 Windows 自动化测试与单机隔离联调**；Linux 原生服务端已完成交叉编译与打包，Docker 与 NAS 模板已就绪，但受限于当前 Windows 宿主机无 Docker/WSL 与对应实机，**尚未在真实 Linux / Docker / NAS / 双物理机完成实机运行验证**。

---

## 1. 产品边界与核心原则

Cloudy Server 是**始终可选、独立部署**的轻量同步服务端，严格遵守以下边界：

- **播放器完全离线优先**：Cloudy Music 桌面端不依赖私人云即可完整运行本地音乐库、直连音源与播放功能；未连接或服务端停机时，本地数据与离线操作不受阻塞。
- **仅同步元数据与受控签名包**：私人云仅负责收藏、歌单、歌单排序、可选播放附加状态、外观/音源偏好及管理员放置的签名音源包/可信桥接组件分发。
- **明确禁止的能力**：服务端**不提供**音频媒体流转发、**不提供**网页在线听歌、**不提供**远程脚本执行（LX 脚本或任意代码执行）。

---

## 2. 三个核心二进制组件

| 二进制文件 | 入口源码 | 职责与运行特点 |
| --- | --- | --- |
| `cloudyd`（Windows 为 `cloudyd.exe`） | `cmd/cloudyd/main.go` | 独立无头同步守护进程。负责 SQLite 数据库读写、HTTP 同步协议（`/v1/*`）、`/healthz` 健康检查、内嵌 Web 管理页（可选）、本地控制通道及后台定时热备份。默认 Go 软内存上限 `-mem-limit 10`（10 MiB，GC 百分比 10）。 |
| `cloudyd-ctl`（Windows 为 `cloudyd-ctl.exe`） | `cmd/cloudyd-ctl/main.go` | 极轻量本机控制 CLI。**不引入** `net/http`、`crypto/rand` 或 `modernc.org/sqlite`，通过读取数据目录 `control.json` 中的回环地址与随机令牌，向运行中的 `cloudyd` 发送 `-status`、`-backup`、`-devices`、`-revoke`、`-stop` 请求，避免打开第二个 SQLite 句柄并保持极低内存占用（软上限 4 MiB）。 |
| `Cloudy Server.exe` | `cmd/cloudy-server` + `internal/serverui` | Windows 桌面图形管理程序（基于 MyGo）。封装首次配置向导、单机一键启动/停止、成员与设备管理、配对码/二维码展示、备份恢复、反向代理模板、日志诊断及离线部署包校验与导出。通过启动 `cloudyd.exe` 并调用本地控制通道协作，不直接并发写入运行中的 SQLite。 |

---

## 3. 核心 Go 包结构

| Go 包 | 职责边界 |
| --- | --- |
| `internal/privatecloud` | 私人云服务端与客户端协议核心：包含 `Server`、`Options`、SQLite schema（v0→v2 迁移）、同步路由（`/v1/sync`、`/v1/order`、`/v1/extras`、`/v1/profile`、`/v1/capabilities`）、账号、家庭设备授权与恢复（`/v1/register`、`/v1/login`、`/v1/account`、`/v1/account-recovery`、`/v1/pair`、`/v1/my-devices`，见 `family_auth.go`、`account.go`、`account_server.go`）、受控分发（`/v1/packages`、`/v1/package-info`、`/v1/bridge`）、热备份与恢复校验（`VerifyBackup`、`RestoreServerBackup`、`BackupUser`）、脱敏轮转日志（`logs/`）、本地控制通道（`control.go`）与零 JS 内嵌 Web 管理页（`admin.go`、`adminweb.go`、`adminweb.html`）。 |
| `internal/syncclient` | 客户端同步副本引擎：管理本地 SQLite `cloud_state` 中的 `Replica` 状态、同步范围裁剪（`ScopeBoth`/`ScopeLikes`/`ScopePlaylists`/`ScopeNeither`）、跨源曲目身份映射（`ShareSong`）、删除冲突副本（`ConflictCopy`）、可选附加状态与换机恢复预览（`ReadRestoreSnapshot`、`RecheckRestoreSnapshot`）以及凭据安全存储（Windows DPAPI 等）。 |
| `internal/serverui` | Windows 独立管理端界面层（`*_windows.go`）：负责首次配置向导与目录可写/磁盘空间预检（`< 100 MB` 告警）、单机服务托管、系统托盘、成员与空间操作、备份策略、诊断面板与独立 ZIP 导出。 |
| `internal/serverbundle` | 部署包完整性与目录钉住（pinning）校验模块：限定允许启动和导出的 6 个文件白名单（`Cloudy Server.exe`、`cloudyd.exe`、`cloudyd-ctl.exe`、`README.txt`、`LICENSE`、`SHA256SUMS.txt`），通过 `WithVerified` 锁定目录并在启动或导出前逐文件核对 SHA-256 摘要，防止 TOCTOU 替换。 |

---

## 4. 存储、锁与并发控制

### 4.1 SQLite 数据库与版本演进（v0 → v2）

- **纯 Go SQLite 驱动**：使用 `modernc.org/sqlite`（无 CGO 依赖），单连接写入（`MaxOpenConns=1`），启用 `WAL` 日志模式、`busy_timeout=5000`、`cache_size=-64`、`mmap_size=0`、`temp_store=FILE`、`wal_autocheckpoint=100`、`journal_size_limit=1048576`、`synchronous=NORMAL`。
- **v0（单用户旧库）自动迁移至 v2（多用户隔离库）**：
  - 启动检测 `PRAGMA user_version`：新库或旧版 v0 库在迁移前若已存在表，会先使用 `VACUUM INTO` 生成 `pre-users-<id>.sqlite` 并执行 `VerifyBackup` 校验，确保可无损回退。
  - v2 结构引入 `users`、`server_identity`、`attempts`、`accounts`、`login_limits`、`user_storage`、`device_names`、`self_invites`、`profiles` 以及家庭账号与设备审批表（`server_defaults`、`user_policies`、`device_meta`、`approval_requests`），并将 `changes`、`playlist_orders`、`order_ops`、`extras`、`devices`、`invite` 全部按 `owner` 字段隔离，同时将 `devices.hash` 重命名为 `token_hash`，防止旧版二进制误读多用户库。
  - 启动前可使用 `PreviewMigration(dir)` 在不以 SQLite 打开原库的前提下安全预览 v0 库迁移指纹。

### 4.2 数据目录排他锁（`.server.lock`）

- 服务启动与执行 `-restore -confirm` 恢复前，都会在数据目录打开独立空 SQLite 文件 `.server.lock` 并持有 `BEGIN EXCLUSIVE` 事务锁。
- 该设计确保同一数据目录同一时刻只有一个 `cloudyd` 或恢复任务持有写权限；进程异常崩溃时由操作系统自动回收文件锁，且不影响对 `server.sqlite` 的只读校验。

### 4.3 并发信号量与内存回收

- 服务端内置三类工作信号量：`syncSem`（默认 4，控制 `/v1/sync`、`/v1/order`、`/v1/extras`、`/v1/profile` 并发）、`pkgSem`（默认 1，控制音源包与桥接组件的下载）和 `listSem`（1，控制这三个接口的列表请求）。等待超过 5 秒返回 `503` 与 `Retry-After`；客户端下载遇到 `503` 时每 3 秒重试，最多约 40 秒（安装或预览有更短时限的除外），仍排不上再提示“服务器正忙，请稍后重试”。
- 同步类接口先核对设备授权、收完请求体，再占用工作名额，因此未授权请求和传得很慢的请求不会挡住其他设备。
- 同步类接口返回 `500` 时记录脱敏原因（接口、数据库错误文字，不含歌单内容），同一接口每分钟最多一条。同步进度与服务端历史不符时返回 `409`。
- 同步或备份结束后在后台通过 `PRAGMA shrink_memory` 与 `debug.FreeOSMemory()` 及时归还空闲内存，适配低内存 Windows 主机与轻量容器。

---

## 5. 本地控制通道、健康检查与优雅退出

### 5.1 本地控制通道（`control.json`）

- 当 `EnableLocalControl` 启用时（守护进程默认开启，一次性 CLI 命令关闭），`cloudyd` 监听 `127.0.0.1:0` 随机回环端口，并将 `{"addr","token","pid"}` 以 `0600` 权限原子写入 `<DataDir>/control.json`。
- 所有管理请求须为 `POST` 且携带请求头 `X-Cloudy-Control-Token`，支持 `/control/status`、`/control/unlock-admin`、`/control/backup`、`/control/devices`、`/control/revoke`、`/control/shutdown` 及多用户/配额/个人空间备份接口。
- 进程退出时仅在 `control.json` 中的 `pid` 与 `token` 仍属于本实例时才清理该文件。

### 5.2 健康检查（`GET /healthz`）

- 同步监听端口暴露免鉴权的 `GET /healthz` 探针，实时执行 `db.PingContext(ctx)`：
  - 正常返回 `200 OK`：`{"status":"ok","version":"1.1.0"}`（附带 `Cache-Control: no-store`）。
  - 数据库关闭或不可用时返回 `503 Service Unavailable`：`{"status":"unavailable"}`。
- 容器 `HEALTHCHECK` 默认每 30 秒通过 `wget -q -T 3 -O /dev/null http://127.0.0.1:19763/healthz || exit 1` 探活；当启用 `CLOUDYD_TUNNEL=1` 时 `/healthz` 会按设计返回 `404`，此时应切换为 `cloudyd-ctl -dir /data -status`。本地运维脚本（`manage-server.sh`）则优先通过 `cloudyd-ctl` 检查进程与本地控制通道状态。

### 5.3 优雅退出（`Shutdown(ctx)`）

- `cloudyd` 监听 `SIGINT`、`SIGTERM` 以及来自 `/control/shutdown` 的 `ShutdownCh()` 信号。
- 退出时 `Server.Close()` 按序执行：关闭本地控制通道监听 → 以 3 秒超时 `Shutdown(ctx)` 优雅排空 Web 管理页和同步 HTTP 服务 → 等待进行中的后台备份完成（`backupWg.Wait()`）→ 获取 `backupMu` 与 `dbRW` 写锁后关闭 SQLite 与脱敏日志 → 释放 `.server.lock` 并移除 `control.json`。

---

## 6. 网络监听与访问安全边界

- **默认仅回环监听**：`-listen` 默认 `127.0.0.1:19763`；非回环监听必须同时显式开启 `-allow-non-loopback` 并提供 `https://` 根地址 `-base`（不得含路径、查询串或认证信息），否则拒绝启动。
- **Tunnel 网关模式**：开启 `-tunnel` 时，启用严格主机名、路径与请求体上限校验，防止直连暴露非预期入口。
- **可信代理**：`-trusted-proxies` 默认为空，不采信任何转发头；设置后只用于账号登录按来访地址限流，见[来访地址从哪里来](user-and-device.md#51-来访地址从哪里来)。
- **协议版本与 14 个 `/v1/*` 客户端业务接口**：
  - 协议摘要为 `v1 (/v1/pair,/v1/sync,/v1/packages) + order-v1 + extras-v1 + profile-v1`，已认证响应统一携带 `X-Cloudy-Capabilities: order-v1,extras-v1,profile-v1`。
  - 同步端口仅对外提供 14 个 `POST /v1/*` 业务接口（禁止查询字符串），反代模板分级限制请求体上限：
    - **4 KiB（4096 B）**：`/v1/login`、`/v1/register`、`/v1/account`、`/v1/account-recovery`
    - **1 KiB（1024 B）**：`/v1/my-devices`、`/v1/pair`、`/v1/capabilities`、`/v1/packages`、`/v1/package-info`、`/v1/bridge`
    - **1 MiB**：`/v1/profile`、`/v1/extras`
    - **2 MiB**：`/v1/order`、`/v1/sync`
- **反向代理前置 TLS**：生产跨设备访问应由 Caddy / Nginx 等反向代理终结 TLS，且**仅转发上述 14 个 `POST /v1/*` 业务接口**（绝不转发 `/healthz`、`/admin`、`/control`）；Web 管理端口（如 `19764`）不经该反向代理；默认仅本机访问，也可由 `cloudyd` 直接提供 HTTPS 后放公网（见 [Web 管理后台说明](web-admin.md#22-公网开放管理后台可选)）。Docker/NAS 桥接模式下须启用容器内 TLS。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。
