# 备份、校验与恢复指南

本文档说明 Cloudy Server 的手动与定时热备份机制、多维度备份完整性校验、保留策略、全库恢复与个人空间独立备份恢复、安全回退过滤（`filterRestoredAccess`）以及灾难恢复流程。

---

## 1. 全库热备份机制（手动与定时）

Cloudy Server 支持在**不中断同步服务**的前提下创建一致的 SQLite 全库快照，快照命名格式为 `backup-YYYYMMDD-HHMMSS-<8位随机ID>.sqlite`，存放于数据目录中（权限 `0600`）。

### 1.1 触发方式

- **命令行在线热备份**（推荐，通过本地控制通道请求运行中的 `cloudyd` 进程内执行，绝不打开第二个 SQLite 连接）：
  ```bash
  cloudyd-ctl -dir <DataDir> -backup
  ```
  不加 `-backup-keep` 时按运行中服务器自己的保留份数清理；加上则以命令中的数字为准。
  > 注：直接执行 `cloudyd -dir <DataDir> -backup` 也会优先探测并路由至本地控制通道（含快速低内存路径 `tryFastLocalBackup`）；仅当服务未运行时才执行离线备份。
- **后台定时热备份**：通过启动参数 `-backup-interval 24h`（或环境变量 `CLOUDYD_BACKUP_INTERVAL=24h`）开启，`0` 表示关闭；保留份数由 `-backup-keep`（默认 `7`，`0` 表示不自动清理旧快照）控制。间隔从最近一份备份的时间算起，重启不会重新计时，电脑睡眠的时间也计入；启动时已经超过间隔的，约一分钟后补做一次；失败后最多 10 分钟重试。
- **桌面端 / Web 管理页**：在 Windows `Cloudy Server.exe` 界面或 Web 管理页（`POST /admin/backup`）一键触发。

### 1.2 一致性快照与发布流程

1. 短暂获取 `dbRW` 写锁，先通过 `readStateFingerprint` 读取当前在线库的全表状态指纹。
2. 尝试执行 `PRAGMA wal_checkpoint(TRUNCATE)`：
   - 若 WAL 完全刷盘（`busy == 0` 且所有帧均已回写），以 32 KiB 缓冲流式复制 `server.sqlite` 至隐藏临时文件 `.<name>.tmp`；
   - 若存在外部只读连接导致 WAL 忙，则自动回退为 `VACUUM INTO ?`，确保快照完整包含最新已提交的 WAL 事务。
3. 把临时快照转成不依赖 `-wal` 附属文件的单一文件，再在同一连接上将它 `ATTACH` 为 `bak_verify`，执行 `PRAGMA bak_verify.quick_check`、`verifySpaceSchema` 与 `readStateFingerprint` 逐项比对，确认快照与在线库完全一致。
4. 对临时文件执行 `fsync` 落盘后再原子重命名（`os.Rename`）发布为正式 `backup-*.sqlite`。
5. **保留策略边界（`pruneBackups`）**：仅在新快照校验通过并原子发布后才按修改时间清理超出 `keep` 的最旧快照；即使发生时钟回拨或时间戳相同，也**绝不会**误删刚刚生成的新快照。
6. **不会自动清理的副本**：`pre-restore-*`（恢复前）、`pre-users-*`（旧库升级前）和 `space-*`（个人空间备份）不计入 `keep`，会一直保留，每份都占一份数据的空间。确认不再需要后请手动移走或删除。升级反复失败时只保留第一份升级前副本，原库保持不变。

---

## 2. 深度备份校验（`VerifyBackup`）

无论通过命令行 `cloudyd -verify-backup <backup.sqlite>`、Web 管理页（`POST /admin/verify`）还是恢复前的强制预检，服务端都会以只读 URI（`?mode=ro`，安全转义 `#`/`?`/`%`）打开快照，执行四层校验而不修改原文件，也不在旁边生成附属文件，因此只读介质上的备份可以直接校验和恢复：

1. **物理结构校验**：验证文件为非空普通文件，执行 `PRAGMA integrity_check`（必须返回 `ok`）。
2. **表结构与约束校验**：
   - v0 单用户库：校验核心表及可选扩展表可读，且 `changes.seq` 连续无断层（从 1 到 `COUNT(*)`）；
   - v2 多用户库（`verifySpaceSchema`）：校验 `users`、`server_identity`、`attempts`、`devices`、`invite`、`changes`、`playlist_orders`、`order_ops`、`extras` 等必选表及可选表（`profiles`、`accounts`、`login_limits`、`user_storage`、`device_names`、`self_invites`），并核对管理员账号存在且未禁用、每个用户的 `changes.seq` 连续、不存在孤儿设备记录。
3. **载荷重放校验（`verifyBackupPayloads`）**：解析并校验各业务表中的 JSON 载荷格式是否合法，排除结构完好但业务数据损坏的快照。
4. **全表状态指纹校验（`readStateFingerprint`）**：覆盖 `users`、`library`、`changes`、`devices`、`playlist_orders`、`order_ops`、`extras` 以及 `profiles` 与 `accounts` 表记录数与摘要，确保无陈旧或残缺快照。

---

## 3. 全库恢复与安全回退流程

> **前提条件**：执行恢复前**必须先优雅停止服务**（`cloudyd-ctl -dir <DataDir> -stop` 或停止 systemd/容器），禁止在服务运行时直接替换数据库文件。

### 3.1 两阶段恢复命令（先预览，后确认）

1. **只读预览（不修改任何文件）**：
   ```bash
   cloudyd -dir <DataDir> -restore <backup.sqlite>
   ```
   输出快照完整性、曲库标识、修订号、设备数与变更数（`PREVIEW integrity=ok library=...`）。若目标目录已有 `server.sqlite`，会校验两者曲库标识是否一致，并拒绝从当前库自身或其硬/软链接恢复。还会显示“当前几人、恢复后几人”；当前服务器有多位成员时，拒绝用单人备份（`space-*.sqlite`）覆盖。
   开关参数不接受空格后的值：`-confirm false` 会报错退出，不会执行恢复。
2. **确认执行替换**：
   ```bash
   cloudyd -dir <DataDir> -restore <backup.sqlite> -confirm
   ```
   执行顺序如下：
   - 获取 `.server.lock` 目录排他锁；
   - 若目标目录已有 `server.sqlite`，先对其执行 `VACUUM INTO` 与 `wal_checkpoint(TRUNCATE)` 并通过 `VerifyBackup` 校验，生成恢复前保护快照 **`pre-restore-YYYYMMDD-HHMMSS-<6位ID>.sqlite`**（若保护快照失败或存在未关闭的 `-wal`/`-shm`/`-journal` 附属文件，立即中止并保留原库）；
   - 以只读方式从源快照 `VACUUM INTO` 至临时暂存文件 `.restore-<id>.sqlite`（**原备份文件逐字节保持不变**）；
   - 执行权限交集过滤（见 3.2 节），并核对设备的同步进度（见 3.3 节）；
   - 对暂存库再次运行 `VerifyBackup` 并核对元数据未漂移；
   - `fsync` 并原子替换 `server.sqlite`。

### 3.2 回退权限交集过滤（`filterRestoredAccess`）

为防止“恢复旧备份”带来安全回退漏洞（例如重新复活已撤销的设备、重新启用已禁用的成员、使已消费的邀请再次可用或回滚已修改的密码），恢复到**已有数据库目录**时，服务端自动执行以下过滤：

- **清空所有旧邀请**：无条件删除暂存库中的 `invite` 表记录，确保过期或已消费的邀请无法再次兑换。
- **设备授权取交集**：仅保留在 `pre-restore` 当前库中**仍然有效且属于同一用户与同一曲库**的设备令牌；已被撤销的设备绝不会因回滚而复活。
- **成员禁用状态取交集**：若某成员在当前库中已被禁用或不存在，恢复后该成员在暂存库中保持 `disabled = 1`。
- **保留最新账号密码与登录限流**：将暂存库中的 `accounts` 与 `login_limits` 替换为当前库中匹配用户的最新密码验证器与限流记录，避免密码回滚与暴力破解计数清零。

> 若恢复到**全新空目录**（灾难重建，无 `pre-restore` 库），则仅清空 `invite` 表，保留快照中的用户、账号与设备记录。

### 3.3 恢复后设备的同步进度

恢复旧备份后，云端记录变短，新写入的记录会重新使用旧的序号。恢复时服务端会比较备份与当前库，记下被重复使用的序号范围，存为数据目录中的恢复保护记录 `restore-guard-*.json`。请勿删除，搬家时与数据库一起拷：

- 在备份之后同步过的设备会停止同步，并提示“云端同步版本早于本机，已保留原数据”。本机收藏和歌单都不受影响，也不会被静默漏掉改动。其他设备照常同步。
- 再恢复到 `pre-restore-*.sqlite` 可以撤销这次恢复。期间没有写入新内容时，所有设备照常同步；写入过新内容时，只有同步过这些新内容的设备，以及进度恰好落在这几条序号上的设备会停止，其余照常。
- 误选了太旧的备份时，可以直接再恢复较新的备份，结果与一开始就选较新的备份相同。
- 歌单顺序和播放状态的版本号会抬高，设备会重新读取恢复后的内容。
- 恢复到空目录时没有当前库可以比较，只能保护备份中已有的设备：它们若领先备份不超过 10000 条改动，会得到同样的提示。

被停止的设备可以点「重新开始同步」：桌面在「当前连接」和首次绑定页，安卓在同步页的错误提示里。确认后设备从头读取云端内容，再合并两边：只在一边有的歌和歌单都会保留，本机多出的补传到云端，停止期间在本机移出的歌不会回来。备份之后才在云端删除的内容，如果本机或云端还有，也会保留，需要的话再删一次。没有开启同步的类别留到开启后再合并。

被停止的设备会在运行日志中留下 `WARN device stopped`，同一设备每分钟最多一条。

### 3.4 恢复保护记录丢失或损坏

- **提示“已损坏”**：服务和恢复都会中止。停止服务，用备份归档或原数据目录里的同名文件替换它，再启动。找不回时把它移出数据目录后启动，按“丢失”处理。
- **丢失**（例如搬家时只拷了 `server.sqlite`）：服务照常启动，但已经分不清哪些设备领先过，因此所有同步过的设备都会停止，新配对的设备正常。启动时和日志中会写出缺少的文件名。停止服务，把原文件放回数据目录再启动，设备即可恢复；期间新配对的设备可能需要在全新的本机数据目录中重新配对。
- 恢复预览也会提示缺少的文件。请先找回再确认恢复。

### 3.5 恢复过备份后，不要随意退回旧版程序

早于本功能的服务端不认识恢复保护记录，既不拦截也不登记：

- 退回旧版期间，本应停止的设备会被放行，可能悄悄漏掉改动，之后换回新版也无法查出。
- 在旧版上正常同步过的设备，换回新版后若进度仍在重复的序号范围内，会被停止。服务端分不清它们与漏掉改动的设备，因此宁可停止。处理方法与 3.3 节相同。

数据目录里有 `restore-guard-*.json` 时，尽量不退回旧版。必须退回时：保留这些文件，先让已停止的设备退出私人云，不在旧版上执行 `-restore`，并尽快换回新版。

---

## 4. 个人空间独立备份与恢复（`space-*.sqlite`）

管理员可针对单个成员执行个人空间导出（桌面端、Web 管理页 `POST /admin/space` 或本地控制通道 `/control/backup-user`）：

- **安全隔离导出机制（`BackupUser`）**：
  - 生成文件名为 `space-YYYYMMDD-HHMMSS-<12位ID>.sqlite`（权限 `0600`）。
  - **绝不采用“复制整库再删除其他用户”的方式**（避免 SQLite 空闲页残留其他成员数据），而是新建空白单用户 v0 库，仅按 `WHERE owner=?` 精确写入该成员的 `profiles`、`changes`、`playlist_orders`、`order_ops`、`extras` 记录。
  - 导出不含任何设备令牌（校验要求 `info.Devices == 0`），且导出后立即通过 `VerifyBackup` 核对库标识与完整性。
- **恢复方式**：
  - `space-*.sqlite` 为独立单曲库快照，不直接覆盖原多用户库，也不显示在 Web 管理页的常规全库备份列表中；
  - 恢复时应准备一个**全新空数据目录**，使用 `cloudyd -dir <新空目录> -restore <space-*.sqlite> -confirm` 导入，启动服务后自动升级为独立库，再重新配对设备即可。

---

## 5. 灾难恢复与版本回退清单

1. **异地归档建议**：定期将校验通过的 `backup-*.sqlite`、分发目录 `packages/` 与 `bridge/`、恢复保护记录 `restore-guard-*.json`（如有）以及程序版本清单加密备份至异机或离线介质。**严禁归档** `invite.txt`、`control.json`、`admin-secret.txt`、`admin-auth.json`（二次验证密钥）、`admin-password.bcrypt`、TLS 私钥与签名种子。
2. **仅程序升级失败（无数据损坏）**：停服后直接换回上一版本的 `cloudyd` 与 `cloudyd-ctl` 二进制并启动，无需回退数据库。曾经恢复过备份的，先看 3.5 节。
3. **数据损坏或误操作回退**：
   - 先停服并完整保全现场（含 `server.sqlite` 及可能存在的 `-wal`/`-shm`）；
   - 使用备份副本（保留归档原件）执行 `-restore` 预览与 `-restore -confirm` 恢复；
   - 若恢复后云端版本早于客户端游标，客户端会触发 `ErrCursorRollback` 并停止同步以保护本地数据，处理方法见 3.3 节。
