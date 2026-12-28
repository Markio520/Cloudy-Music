# Linux 原生服务端部署指南

本文档说明如何在 Linux（`amd64` / `arm64`）服务器上部署无头版 Cloudy Server（`cloudyd` + `cloudyd-ctl`），并通过 `systemd`、`CLOUDYD_*` 环境变量与 `manage-server.sh` 进行日常运维、升级与回退。

> **验证状态说明**：Linux `amd64` 与 `arm64` 无头部署包（`cloudy-server-linux-amd64.tar.gz`、`cloudy-server-linux-arm64.tar.gz`）**已在 Windows 宿主机完成交叉编译（`CGO_ENABLED=0`）与打包验证**，`systemd` 单元、环境变量模板及管理脚本已随包交付；但当前宿主机无真实 Linux 环境与 WSL，**尚未在真实 Linux 主机上完成实机运行与 `systemd` 实测验证**，请按本文预检步骤在目标 Linux 主机先行验证。

---

## 1. 部署包构成与获取

本地未发布候选位于 `build/server/linux/polish-20261227-112042/`。从仓库根使用 `scripts/server/linux/build-linux-packages.ps1 -Batch <新批次>`，生成两个独立归档。脚本先比对目标架构、程序身份、固定文件集合和组合许可，通过后才移入交付目录。后续可在同版源码根目录复验。

~~~powershell
go run ./scripts/server/linux/tarpack -verify build/server/linux/polish-20261227-112042/cloudy-server-linux-amd64.tar.gz -arch amd64
go run ./scripts/server/linux/tarpack -verify build/server/linux/polish-20261227-112042/cloudy-server-linux-arm64.tar.gz -arch arm64
~~~

严格检查读取两份 ELF 与 Go 构建信息、归档根目录、权限、九个载荷和一份清单，组合 LICENSE 保留 AGPL 与署名。省略 `-arch` 只执行通用归档检查。以下实际安装与服务命令属于后续独立验收，本轮未执行。

在开发机上可通过 `scripts/server/linux/build-linux-packages.ps1` 构建 Linux `amd64` / `arm64` 压缩包（默认输出至 `build/linux-server/cloudy-server-linux-<arch>.tar.gz`）。压缩包由纯 Go 打包工具（`scripts/server/linux/tarpack`）生成，已固化规范 POSIX 权限（`cloudyd`、`cloudyd-ctl`、`manage-server.sh` 为 `0755`，其余文本与配置为 `0644`）和纯 LF 换行，在 Linux 主机解压后无需额外 `chmod +x` 或 `dos2unix` 即可直接执行。每个压缩包包含：

- `cloudyd`：无头私人云同步守护进程（纯 Go 静态编译，无 CGO 依赖）
- `cloudyd-ctl`：极轻量本机控制 CLI
- `cloudy-server.service`：加固版 `systemd` 服务单元模板
- `cloudy-server.env.example`：环境变量配置模板（默认回环监听）
- `manage-server.sh`：预检、状态查询、在线热备份、校验、恢复预览与升级检查脚本
- `Caddyfile.example`、`nginx.conf.example`：HTTPS 反向代理模板
- `README-LINUX.txt`、`LICENSE`、`SHA256SUMS.txt`

---

## 2. 安装与 `systemd` 部署步骤

### 2.1 解压并校验完整性

```bash
tar -xzf cloudy-server-linux-amd64.tar.gz   # ARM64 主机请替换为 arm64
cd cloudy-server-linux-amd64
sha256sum -c SHA256SUMS.txt
```

### 2.2 安装二进制与创建专用低权限账号

```bash
sudo install -m 0755 cloudyd cloudyd-ctl /usr/local/bin/
sudo install -m 0755 manage-server.sh /usr/local/bin/cloudy-server-manage

sudo useradd --system --no-create-home --shell /usr/sbin/nologin cloudy
sudo mkdir -p /etc/cloudy-server /var/lib/cloudy-server
sudo chown cloudy:cloudy /var/lib/cloudy-server
sudo chmod 0700 /var/lib/cloudy-server
```

### 2.3 配置环境变量（`/etc/cloudy-server/cloudy-server.env`）

复制模板并设置严格权限（`chown root:cloudy`、`chmod 0640`，确保 `cloudy` 服务账号只读、其他本地用户不可读）：

```bash
sudo cp cloudy-server.env.example /etc/cloudy-server/cloudy-server.env
sudo chown root:cloudy /etc/cloudy-server/cloudy-server.env
sudo chmod 0640 /etc/cloudy-server/cloudy-server.env
```

常用 `CLOUDYD_*` 环境变量一览（均与 `cloudyd` 命令行参数一一对应）：

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `CLOUDYD_DIR` | `/var/lib/cloudy-server` | 专用数据目录（`systemd` 单元已配置 `StateDirectory=cloudy-server`）。 |
| `CLOUDYD_LISTEN` | `127.0.0.1:19763` | 同步监听地址，默认仅回环。 |
| `CLOUDYD_BASE` | （空） | 外部 HTTPS 根地址（如 `https://music.example.com`，不含路径与查询串）。 |
| `CLOUDYD_ALLOW_NON_LOOPBACK` | `0` | 是否允许监听非回环地址（设为 `1` 时必须同时设置 `https://` 的 `CLOUDYD_BASE`）。 |
| `CLOUDYD_TUNNEL` | `0` | 设为 `1` 启用 Tunnel 严格网关校验模式。 |
| `CLOUDYD_TRUSTED_PROXIES` | （空，都不信任） | 反向代理或 cloudflared 的地址，同机填 `127.0.0.1`。设置后登录失败按真实来访地址计数，陌生人不能把成员锁在外面，见[说明](../server/user-and-device.md#51-来访地址从哪里来)。 |
| `CLOUDYD_BACKUP_INTERVAL` | `24h`（代码默认 `0`） | 后台定时热备份间隔（如 `12h`、`24h`，`0` 关闭）。 |
| `CLOUDYD_BACKUP_KEEP` | `7` | 自动保留最近备份份数（`0` 表示不自动清理）。 |
| `CLOUDYD_MEM_LIMIT` | `10` | Go 运行时软内存上限（MiB）。 |
| `CLOUDYD_LOG_STDOUT` | `0` | 设为 `1` 将脱敏日志同时输出到 stderr，便于 `journald` 收集。 |
| `CLOUDYD_ADMIN_LISTEN` | （空，关闭） | 可选 Web 管理页监听地址（`127.0.0.1:19764` 配合 SSH 隧道；放公网时填 `0.0.0.0:19764` 并配置证书）。 |
| `CLOUDYD_ADMIN_PASSWORD_FILE` | （空） | Web 管理口令文件路径（UTF-8，`chmod 600`，自动去掉末尾换行，避免口令出现在进程列表中）。 |
| `CLOUDYD_ADMIN_CERT` / `CLOUDYD_ADMIN_KEY` | （空） | 非回环启用 Web 管理页时必需的 TLS 1.2+ 证书链与私钥 PEM 路径。 |

> **安全提示**：若需启用 Web 管理页，请将口令写入 `/etc/cloudy-server/admin.pass`（`chown cloudy:cloudy`、`chmod 600`），在 `.env` 中配置 `CLOUDYD_ADMIN_LISTEN=127.0.0.1:19764` 与 `CLOUDYD_ADMIN_PASSWORD_FILE=/etc/cloudy-server/admin.pass`。
>
> **放公网（可选）**：管理后台可以放公网。把域名解析到本机并放行 TCP `19764`，在 `.env` 中设置 `CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764`、`CLOUDYD_ADMIN_CERT`、`CLOUDYD_ADMIN_KEY`（`cloudy` 用户可读的 PEM，续期后重启服务）和口令文件。建议开启二次验证并使用强口令，风险见 [Web 管理后台说明](../server/web-admin.md#22-公网开放管理后台可选)。验证器丢失时执行 `sudo -u cloudy cloudyd -dir /var/lib/cloudy-server -reset-admin-2fa`；只是登录被锁定时改用 `-unlock-admin`。

### 2.4 安装并启动 `systemd` 服务

`scripts/server/linux/cloudy-server.service` 已内置多项安全加固（`NoNewPrivileges=true`、`ProtectSystem=strict`、`ProtectHome=true`、`PrivateTmp=true`、`PrivateDevices=true`、`RestrictSUIDSGID=true`、`ReadWritePaths=/var/lib/cloudy-server`、`KillSignal=SIGTERM`、`TimeoutStopSec=15`）：

```bash
sudo cp cloudy-server.service /etc/systemd/system/cloudy-server.service
sudo systemctl daemon-reload

# 运行预检（检查二进制、目录可写、磁盘空间 >= 100 MiB、端口占用）
sudo -u cloudy CLOUDYD_DIR=/var/lib/cloudy-server /usr/local/bin/cloudy-server-manage preflight

# 启动并设置开机自启
sudo systemctl enable --now cloudy-server
sudo systemctl status cloudy-server
```

### 2.5 健康检查与反向代理

- **健康检查**：
  - 进程与控制通道：`sudo -u cloudy /usr/local/bin/cloudyd-ctl -dir /var/lib/cloudy-server -status`
  - HTTP 探针：`curl -fsS http://127.0.0.1:19763/healthz`（返回 `{"status":"ok","version":"1.1.0"}`）
- **HTTPS 反向代理**：参考随包附带的 `Caddyfile.example` 或 `nginx.conf.example`（仓库位置 `scripts/server/reverse-proxy/`），将公网 HTTPS 域名转发至 `127.0.0.1:19763`（**仅放行 14 个 `POST /v1/*` 业务接口**，包含 `/v1/account`、`/v1/account-recovery` 4096 B 上限，绝不转发 `/healthz`、`/admin`、`/control`，读取超时 ≥ 120s）。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。

  配好代理后在环境文件中设置 `CLOUDYD_TRUSTED_PROXIES=127.0.0.1` 并重启服务。Nginx 须有 `proxy_set_header X-Forwarded-For $remote_addr;`（模板已包含，旧配置请补上）。

  Nginx 模板里的 `http2 on;` 需要 1.25.1 或更高版本；Debian 12、Ubuntu 24.04 自带的版本较旧，按模板内注释改成旧写法。

### 2.6 首次配对

`systemd` 单元不带 `-invite`。先在 `cloudy-server.env` 中设好 `CLOUDYD_BASE`，再停服并临时在前台启动一次：

```bash
sudo systemctl stop cloudy-server
sudo -u cloudy cloudyd -dir /var/lib/cloudy-server -base https://music.example.com -invite
```

保持它运行，在另一个终端读取链接，粘贴到 Cloudy Music 的「设置 → 私人云与同步」。链接五分钟内有效，只能用一次：

```bash
sudo -u cloudy cat /var/lib/cloudy-server/invite.txt
```

配对完成后按 `Ctrl+C`（`invite.txt` 会自动删除），再执行 `sudo systemctl start cloudy-server`。之后可在已配对的设备或网页管理后台添加更多设备。

---

## 3. 使用 `manage-server.sh` 进行日常运维

`cloudy-server-manage`（即 `manage-server.sh`）启动时会自动安全读取 `/etc/cloudy-server/cloudy-server.env` 中的 `CLOUDYD_*` 键值（不执行任意 shell 代码，可通过 `CLOUDYD_ENV_FILE` 指定其他路径，且命令行显式传入的环境变量优先级更高）；服务在线时自动通过 `cloudyd-ctl` 与运行中实例通信，不会打开第二个 SQLite 连接。数据目录只有服务账号能读，请始终加 `sudo -u cloudy`，否则脚本会报权限不足并退出：

```bash
# 查看运行状态（在线走 cloudyd-ctl，离线读库）
sudo -u cloudy /usr/local/bin/cloudy-server-manage status

# 执行一次在线热备份（按服务端设置的保留份数清理旧快照，可用 CLOUDYD_BACKUP_KEEP 指定）
sudo -u cloudy /usr/local/bin/cloudy-server-manage backup

# 校验指定备份文件完整性
sudo -u cloudy /usr/local/bin/cloudy-server-manage verify /var/lib/cloudy-server/backup-XXXX.sqlite

# 只读预览恢复内容（不修改现有数据）
sudo -u cloudy /usr/local/bin/cloudy-server-manage restore-preview /var/lib/cloudy-server/backup-XXXX.sqlite

# 升级前核对清单、版本与建议步骤
sudo -u cloudy /usr/local/bin/cloudy-server-manage upgrade-check
```

---

## 4. 升级与回退

如控制文件仍在、控制工具失去响应且 PID 存活或无法明确辨认，`status`、`backup` 和 `upgrade-check` 会报错退出。请先核对服务状态、进程归属及目录权限。不要据此判定已停服、删除控制文件或替换二进制。已确认进程消失的崩溃遗留文件不阻挡离线检查。

### 4.1 安全升级

1. 执行在线热备份并校验：
   ```bash
   SNAP=$(sudo -u cloudy /usr/local/bin/cloudy-server-manage backup)
   sudo -u cloudy /usr/local/bin/cloudy-server-manage verify "$SNAP"
   ```
2. 优雅停服：
   ```bash
   sudo systemctl stop cloudy-server
   ```
3. 备份旧版 `/usr/local/bin/cloudyd` 与 `/usr/local/bin/cloudyd-ctl`，校验新版 `SHA256SUMS.txt` 后替换二进制文件。
4. 启动并复核：
   ```bash
   sudo systemctl start cloudy-server
   sudo -u cloudy /usr/local/bin/cloudy-server-manage status
   journalctl -u cloudy-server -n 50 --no-pager
   ```

### 4.2 回退与数据恢复

- **仅回退程序**：`sudo systemctl stop cloudy-server` → 恢复旧版二进制 → `sudo systemctl start cloudy-server`。曾经恢复过备份（数据目录里有 `restore-guard-*.json`）时，先看[退回旧版的限制](../server/backup-and-restore.md#35-恢复过备份后不要随意退回旧版程序)。
- **回退数据库快照**：保持服务已停止，先预览后确认：
  ```bash
  sudo -u cloudy /usr/local/bin/cloudyd -dir /var/lib/cloudy-server -restore "$SNAP"
  sudo -u cloudy /usr/local/bin/cloudyd -dir /var/lib/cloudy-server -restore "$SNAP" -confirm
  sudo systemctl start cloudy-server
  ```
  恢复过程会自动生成 `pre-restore-*.sqlite` 保护快照并执行权限交集过滤，详见 [备份、校验与恢复指南](../server/backup-and-restore.md)。
