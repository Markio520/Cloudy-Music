# NAS 与通用 Docker 部署指南

本文档面向家用及小型办公用户，完整说明如何在 **普通 Linux Docker、Docker Compose、群晖（Synology Container Manager）、威联通（QNAP Container Station）以及其他兼容 Docker 的 NAS** 上部署 Cloudy Server，涵盖部署前提、目录权限、镜像获取、首次启动、Web 管理入口、成员与设备管理、备份恢复、升级及排障。

> **验证状态说明**：本文步骤基于 Cloudy Server 实际实现的参数与 `scripts/server/docker/` 模板编写；由于当前 Windows 开发宿主机**未安装 Docker，也没有群晖、威联通或其他品牌 NAS 实机**，本文所涉及的容器运行、持久化重建与品牌 NAS 实机部署**尚未进行真实环境与品牌设备实测**，仅完成了静态配置、模板与离线打包验证。部署时请先用空目录试跑验证，再迁移或接入正式数据。

---

## 1. 部署前提

1. **确认设备 CPU 架构**：
   - 常见 x86_64 机型（Intel / AMD 处理器的群晖、威联通、飞牛、Unraid、TrueNAS、普通 Linux 主机）选择 **`linux/amd64`**；
   - ARM64 机型（部分 ARMv8 处理器 NAS 或树莓派/ARM 服务器）选择 **`linux/arm64`**。
   - 可在 NAS SSH 执行 `uname -m` 确认（`x86_64` 对应 `amd64`，`aarch64` 对应 `arm64`）。
2. **确认 HTTPS 外部访问地址（`CLOUDYD_BASE`）**：
   - 跨设备同步需要一个纯粹的 `https://` 根地址（例如 `https://music.example.com`，**不能**带末尾斜杠、子路径、查询串或账号密码）。
   - 容器内同步端口默认走明文 HTTP（`19763`），必须由前置 HTTPS 反向代理（群晖内置反代、Caddy、Nginx、Nginx Proxy Manager 等）终结 TLS，且**仅转发 14 个 `POST /v1/*` 业务接口**（含 `/v1/account`、`/v1/account-recovery`，请求体上限 4096 B），读取超时 ≥ 120 秒。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。
3. **默认安全红线**：
   - 默认**不开启**远程 Web 管理、**不关闭**认证、**不放宽**非回环 HTTPS 校验、**不使用** `privileged: true` 特权模式，也**不擅自修改**宿主机防火墙规则。

---

## 2. 数据目录与权限准备（UID / GID `10001:10001`）

Cloudy Server 容器默认以非 root 身份 **`10001:10001`** 运行，且根文件系统为只读（`read_only: true`），仅允许写入持久化挂载目录 `/data`、可选外部备份目录 `/backups` 与内存临时目录 `/tmp`（`64m` tmpfs）。

按你的平台创建专用目录并设置属主权限：

- **普通 Linux / 通用 NAS**：`./data`（可选 `./backups`、`./secrets`）
- **群晖**：`/volume1/docker/cloudy-server/data`（可选 `/volume1/docker/cloudy-server/backups`）
- **威联通**：`/share/Container/cloudy-server/data`（可选 `/share/Container/cloudy-server/backups`）

在 SSH 中执行：

```bash
mkdir -p /你的路径/cloudy-server/data /你的路径/cloudy-server/backups
sudo chown -R 10001:10001 /你的路径/cloudy-server/data /你的路径/cloudy-server/backups
sudo chmod 0700 /你的路径/cloudy-server/data /你的路径/cloudy-server/backups
```

> **提示**：备份快照（`backup-*.sqlite`）默认生成在 `/data` 内。如果希望将备份副本拷贝到独立共享文件夹以便 NAS 冷备/同步，可额外挂载 `/backups`，并通过定时任务或手工将已校验的 `backup-*.sqlite` 归档到 `/backups`（**切勿**将 `control.json`、`admin-secret.txt`、`invite.txt` 同步到网盘）。

---

## 3. 环境变量说明

核心环境变量可在 `.env` 文件或 NAS 图形界面的「环境」栏配置（模板见 `scripts/server/docker/.env.example`）：

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TMPDIR` | `/tmp` | SQLite 临时文件目录，配合 `tmpfs: /tmp:size=64m,noexec,nosuid,nodev` 使用。 |
| `CLOUDYD_DIR` | `/data` | 容器内持久化数据目录。 |
| `CLOUDYD_LISTEN` | `0.0.0.0:19763` | 同步服务监听地址（`network_mode: host` 备选模式下须改为 `127.0.0.1:19763`）。 |
| `CLOUDYD_ALLOW_NON_LOOPBACK` | `1` | Bridge 模式下允许容器内监听 `0.0.0.0:19763`（启用时必须设置 `https://` 的 `CLOUDYD_BASE`）。 |
| `CLOUDYD_BASE` | **必填** | 外部 HTTPS 根地址（如 `https://music.example.com`）。 |
| `CLOUDYD_TUNNEL` | `0` | 仅当部署在严格 Tunnel 网关后时设为 `1`（此时需将健康检查改为 `cloudyd-ctl -dir /data -status`）。 |
| `CLOUDYD_TRUSTED_PROXIES` | （空，都不信任） | 反向代理的地址，Bridge 模式下是容器看到的网关地址。设置后陌生人不能把成员的账号锁在外面，见 [Docker 部署指南](docker.md#33-设置可信代理)。 |
| `CLOUDYD_LOG_STDOUT` | `1` | 输出脱敏日志至容器标准输出，便于 NAS 日志界面查看。 |
| `CLOUDYD_BACKUP_INTERVAL` | `24h` | 自动热备份间隔（`0` 表示关闭定时备份）。 |
| `CLOUDYD_BACKUP_KEEP` | `7` | 自动保留最近备份份数。 |
| `CLOUDYD_MEM_LIMIT` | `10` | Go 运行时软内存上限（MiB）。 |
| `CLOUDYD_ADMIN_LISTEN` | （默认关闭） | 可选 Web 管理监听地址；Bridge 模式下必须配合 TLS 设为 `0.0.0.0:19764`。 |
| `CLOUDYD_ADMIN_PASSWORD_FILE` | （默认关闭） | 只读挂载的口令文件路径（`/run/secrets/admin.pass`）。 |
| `CLOUDYD_ADMIN_CERT` / `CLOUDYD_ADMIN_KEY` | （默认关闭） | 只读挂载的管理页 TLS 1.2+ 证书与私钥路径（`/run/secrets/admin.crt`、`/run/secrets/admin.key`）。 |

---

## 4. 网络与访问范围

- **同步端口（`19763`）**：
  - 反向代理与容器在**同一台主机/NAS**上：端口映射写 **`127.0.0.1:19763:19763`**，仅对本机回环开放。
  - 反向代理在局域网**另一台设备**（如软路由/独立网关）上：将绑定前缀改为 NAS 的局域网内网 IP（如 `192.168.1.10:19763:19763`），**严禁**在公网路由器直接映射 `19763`。
  - 反向代理规则仅放行 14 个 `POST /v1/*` 业务接口（含 `/v1/account`、`/v1/account-recovery`，见 `scripts/server/reverse-proxy/`），**绝不转发 `/healthz`、`/admin`、`/control`**。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。
- **可选 Web 管理端口（`19764`）**：
  - 默认关闭；默认做法是**仅映射 `127.0.0.1:19764:19764`** 并通过 SSH 隧道访问（详见第 7 节）。需要时也可以放公网：映射 `19764:19764`，使用域名的受信证书（容器内 `CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764` 加证书、私钥、口令文件），建议开启二次验证与强口令，风险见 [Web 管理后台说明](../server/web-admin.md#22-公网开放管理后台可选)。

---

## 5. 镜像获取或导入

当前项目**尚未在公开 Docker Hub / GHCR 发布预置镜像**，请按以下两种方式之一获取本地镜像 `cloudy-server:local`：

1. **普通用户 / NAS 独立部署（推荐，无需源码与 Go 环境）**：
   - 从交付包取出对应架构的 `Linux/cloudy-server-linux-<arch>.tar.gz` 与 `Docker/Dockerfile.prebuilt`，放到同一目录后执行：
     ```bash
     # 直接在 NAS 上构建（自动识别 amd64 / arm64）：
     DOCKER_BUILDKIT=1 docker build -f Dockerfile.prebuilt -t cloudy-server:local .
     # 在 x86_64 电脑上给 ARM64 的 NAS 构建：
     docker buildx build --platform linux/arm64 --load -f Dockerfile.prebuilt -t cloudy-server:local .
     ```
     跨架构构建的条件和核对方法见 [Docker 部署指南](docker.md#2-获取或构建本地镜像两种方式)。
   - **离线导入方式（无需在 NAS 上执行构建）**：在另一台已安装 Docker 的电脑/Linux 机上按目标架构构建后导出 `docker save -o cloudy-server-local.tar cloudy-server:local`，拷贝到 NAS 后执行 `docker load -i cloudy-server-local.tar`（或在群晖 Container Manager → 映像 → 新增 → 从文件添加 / 威联通 Container Station → 映像 → 导入）。
2. **开发者源码构建**：
   - 在仓库根目录执行：
     ```bash
     DOCKER_BUILDKIT=1 docker build -f scripts/server/docker/Dockerfile -t cloudy-server:local .
     # 或一键构建并启动：
     docker compose --project-directory . -f scripts/server/docker/docker-compose.build.yml up -d --build
     ```
   - BuildKit 会自动应用 `scripts/server/docker/Dockerfile.dockerignore` 排除无关与敏感文件。

---

## 6. 首次启动（按平台分步说明）

### 6.1 普通 Linux Docker（`docker run`）

```bash
docker run -d \
  --name cloudy-server \
  --restart unless-stopped \
  --stop-timeout 15 \
  --user 10001:10001 \
  --read-only \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --tmpfs /tmp:size=64m,noexec,nosuid,nodev \
  -p 127.0.0.1:19763:19763 \
  -v /你的路径/cloudy-server/data:/data \
  -e TMPDIR=/tmp \
  -e CLOUDYD_DIR=/data \
  -e CLOUDYD_LISTEN=0.0.0.0:19763 \
  -e CLOUDYD_ALLOW_NON_LOOPBACK=1 \
  -e CLOUDYD_BASE=https://music.example.com \
  -e CLOUDYD_LOG_STDOUT=1 \
  -e CLOUDYD_BACKUP_INTERVAL=24h \
  -e CLOUDYD_BACKUP_KEEP=7 \
  -e CLOUDYD_MEM_LIMIT=10 \
  cloudy-server:local
```

### 6.2 Docker Compose（推荐用于 Linux 与支持 Compose 的主机）

1. 将 `scripts/server/docker/docker-compose.example.yml` 复制为 `docker-compose.yml`，将 `.env.example` 复制为 `.env`。
2. 编辑 `.env` 填入真实的 `CLOUDYD_BASE=https://你的域名`。
3. 执行：
   ```bash
   docker compose up -d
   docker compose ps
   docker compose logs -f cloudy-server
   ```

### 6.3 群晖（Synology Container Manager）

1. 按第 5 节先通过 SSH 构建或通过「映像 → 从文件添加」导入 `cloudy-server:local`。
2. 在 File Station 创建 `/docker/cloudy-server/data`，并按第 2 节在 SSH 中将属主设为 `10001:10001`、权限 `0700`。
3. 打开 **Container Manager → 项目（Project）→ 新增**：
   - 项目名称填 `cloudy-server`，路径选 `/docker/cloudy-server`；
   - 来源选「创建 docker-compose.yml」，粘贴以下模板并修改 `CLOUDYD_BASE` 与卷路径：
     ```yaml
     services:
       cloudy-server:
         image: cloudy-server:local
         container_name: cloudy-server
         restart: unless-stopped
         stop_grace_period: 15s
         user: "10001:10001"
         read_only: true
         cap_drop:
           - ALL
         security_opt:
           - no-new-privileges:true
         tmpfs:
           - /tmp:size=64m,noexec,nosuid,nodev
         ports:
           - "127.0.0.1:19763:19763"
         volumes:
           - /volume1/docker/cloudy-server/data:/data
         environment:
           TMPDIR: /tmp
           CLOUDYD_DIR: /data
           CLOUDYD_LISTEN: 0.0.0.0:19763
           CLOUDYD_ALLOW_NON_LOOPBACK: "1"
           CLOUDYD_BASE: https://music.example.com
           CLOUDYD_LOG_STDOUT: "1"
           CLOUDYD_BACKUP_INTERVAL: 24h
           CLOUDYD_BACKUP_KEEP: "7"
           CLOUDYD_MEM_LIMIT: "10"
     ```
4. 启动后在日志中确认服务启动成功，并在「控制面板 → 登录门户 → 高级 → 反向代理服务器」将 HTTPS 域名转发到 `127.0.0.1:19763`（同时在高级设置/自定义规则中限制仅放行 `/v1/*` 同步路径，读取超时 ≥ 120s）。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。

### 6.4 威联通（QNAP Container Station）

1. 按第 5 节通过 SSH 构建或在「映像」页导入 `cloudy-server:local`。
2. 在 File Station 创建 `/Container/cloudy-server/data`，并在 SSH 中执行 `sudo chown -R 10001:10001 /share/Container/cloudy-server/data && sudo chmod 0700 /share/Container/cloudy-server/data`。
3. 打开 **Container Station → 应用程序（Applications）→ 创建**，粘贴第 6.3 节的 Compose YAML，仅将卷路径替换为 `/share/Container/cloudy-server/data:/data` 并修改 `CLOUDYD_BASE`，点击「创建」启动。

### 6.5 其他兼容 Docker 的 NAS（TrueNAS / Unraid / 飞牛 / OpenMediaVault 等）

在对应系统的 Compose / Stack / Apps 管理页面中，先按第 5 节导入或构建 `cloudy-server:local`，再直接使用 `scripts/server/docker/docker-compose.example.yml` 模板，只需替换宿主机卷路径（确保属主 `10001:10001`、`0700`）与 `CLOUDYD_BASE`。

---

## 7. 安全访问 Web 管理入口

Web 管理页**默认关闭**。**切勿**在默认 Bridge 网络下将 `CLOUDYD_ADMIN_LISTEN` 设为 `127.0.0.1:19764`——容器内的 `127.0.0.1` 与宿主机隔离，端口映射与 SSH 转发均无法连入。

### 7.1 推荐方案：Bridge 网络 + 容器内 TLS + 仅绑宿主机回环

1. **在 NAS 上生成口令文件与自签/内网 CA TLS 证书**（证书 SAN 必须包含 `127.0.0.1` 与 `localhost`）：
   ```bash
   mkdir -p /你的路径/cloudy-server/secrets
   printf '%s\n' '请替换为至少16位的强口令' > /你的路径/cloudy-server/secrets/admin.pass

   openssl req -x509 -newkey rsa:2048 -sha256 -days 365 -nodes \
     -keyout /你的路径/cloudy-server/secrets/admin.key \
     -out /你的路径/cloudy-server/secrets/admin.crt \
     -subj "/CN=cloudy-admin" \
     -addext "subjectAltName=IP:127.0.0.1,DNS:localhost"

   sudo chown 10001:10001 \
     /你的路径/cloudy-server/secrets/admin.pass \
     /你的路径/cloudy-server/secrets/admin.crt \
     /你的路径/cloudy-server/secrets/admin.key
   sudo chmod 0400 \
     /你的路径/cloudy-server/secrets/admin.pass \
     /你的路径/cloudy-server/secrets/admin.key
   sudo chmod 0444 /你的路径/cloudy-server/secrets/admin.crt
   ```
2. **在 Compose 中取消注释以下三处配置并重建容器**：
   - `ports` 仅增加宿主机回环映射：`- "127.0.0.1:19764:19764"`（放公网的做法见第 4 节）；
   - `volumes` 只读挂载到 `/run/secrets/`：
     - `/你的路径/cloudy-server/secrets/admin.pass:/run/secrets/admin.pass:ro`
     - `/你的路径/cloudy-server/secrets/admin.crt:/run/secrets/admin.crt:ro`
     - `/你的路径/cloudy-server/secrets/admin.key:/run/secrets/admin.key:ro`
   - `environment` 增加：
     - `CLOUDYD_ADMIN_LISTEN: "0.0.0.0:19764"`
     - `CLOUDYD_ADMIN_PASSWORD_FILE: "/run/secrets/admin.pass"`
     - `CLOUDYD_ADMIN_CERT: "/run/secrets/admin.crt"`
     - `CLOUDYD_ADMIN_KEY: "/run/secrets/admin.key"`
3. **通过 SSH 隧道打开管理页**：
   在电脑终端执行：
   ```bash
   ssh -L 19764:127.0.0.1:19764 你的NAS用户名@NAS内网IP
   ```
   然后在电脑浏览器打开 **`https://127.0.0.1:19764/admin`**（零 JS 纯服务端界面，桌面与手机浏览器均可正常操作；首次使用自签证书时确认继续访问）。

### 7.2 备选方案：`network_mode: host`

仅当你明确决定让容器使用宿主机网络栈（在 Compose 中设置 `network_mode: host` 并移除 `ports:`）时：
- 容器内 `127.0.0.1:19764` 与宿主机回环直接互通，可无需自签 TLS 证书，设置 `CLOUDYD_ADMIN_LISTEN=127.0.0.1:19764`、`CLOUDYD_ADMIN_PASSWORD_FILE=/run/secrets/admin.pass`，再经 `ssh -L 19764:127.0.0.1:19764 你的NAS用户名@NAS内网IP` 打开 `http://127.0.0.1:19764/admin`；
- **必须同时将同步监听改回回环**：`CLOUDYD_LISTEN=127.0.0.1:19763`、`CLOUDYD_ALLOW_NON_LOOPBACK=0`，避免同步端口直接暴露到 NAS 所有网卡。

---

## 8. 添加用户与连接设备

1. **绑定管理员设备**：登录 Web 管理页 → 用户列表 → 点击「添加设备」，获得 **5 分钟内单次有效**的配对链接、6 位配对码或二维码。
2. **在 Windows 版 Cloudy Music 接入**：打开 **Cloudy Music** → 「设置 → 私人云与同步」：
   - 粘贴一次性配对链接，或填写服务器地址（即 `CLOUDYD_BASE`，如 `https://music.example.com`）与 6 位配对码；
   - 填写本机设备备注名（如“书房台式机”），预览后确认绑定并核对同步范围（默认同步收藏与歌单）。
3. **邀请家庭成员**：在 Web 管理页点击「邀请新成员」生成 `#register-` 邀请链接与 6 位短期邀请码发给对方，对方在客户端自行设置用户名与至少 8 位个人登录密码（该密码与网页管理后台独立口令分开，网页管理口令建议至少 12 位），即可拥有完全隔离的私人云曲库。
4. **不启用 Web 管理页时的命令行方式**：可在停服状态下临时前台启动带 `-invite` 的容器生成首次配对链接（需显式传入 `CLOUDYD_BASE`，例如 `docker run --rm -u 10001:10001 -v /你的路径/data:/data -e CLOUDYD_BASE=https://你的域名 --entrypoint /usr/local/bin/cloudyd cloudy-server:local -dir /data -invite`）；该命令会在运行期间将一次性配对链接写入 `/data/invite.txt` 并保持前台等待，请在另一终端读取 `/data/invite.txt` 后再按 `Ctrl+C` 停止（退出时会自动删除 `invite.txt`）。日常多成员管理仍推荐按第 7 节通过受限 SSH 隧道使用 Web 管理页。

---

## 9. 备份与恢复

### 9.1 备份

- **自动备份**：默认每 `24h` 执行一次在线热备份，保留最近 `7` 份 `backup-*.sqlite`。
- **手动触发在线热备份并校验**：
  ```bash
  SNAP=$(docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -backup -backup-keep 7)
  docker exec cloudy-server /usr/local/bin/cloudyd -verify-backup "$SNAP"
  ```
- **异地冷备**：定期将已通过校验的 `backup-*.sqlite` 复制到 `/backups` 或外部存储；**不要**复制 `control.json`、`admin-secret.txt`、`invite.txt`。

### 9.2 恢复

1. 先在 NAS 界面或命令行**停止** `cloudy-server` 容器。
2. 运行只读预览，核对库标识、修订号与设备数：
   ```bash
   docker run --rm -u 10001:10001 -v /你的路径/cloudy-server/data:/data \
     --entrypoint /usr/local/bin/cloudyd cloudy-server:local \
     -dir /data -restore /data/backup-XXXX.sqlite
   ```
3. 核对无误后加 `-confirm` 执行恢复（自动生成 `pre-restore-*.sqlite` 保护副本并过滤已撤销设备）：
   ```bash
   docker run --rm -u 10001:10001 -v /你的路径/cloudy-server/data:/data \
     --entrypoint /usr/local/bin/cloudyd cloudy-server:local \
     -dir /data -restore /data/backup-XXXX.sqlite -confirm
   ```
4. 重新启动 `cloudy-server` 容器。

---

## 10. 重启与升级

1. **升级前备份并校验**：执行第 9.1 节的在线热备份与校验命令。
2. **获取新版镜像**：先执行 `docker tag cloudy-server:local cloudy-server:rollback` 给旧版留一个回退标签，再按第 5 节用新版 `cloudy-server-linux-<arch>.tar.gz` 重新构建 `cloudy-server:local`，或导入新版 `.tar` 镜像。
3. **平滑重建容器**：
   - Docker Compose：`docker compose up -d`
   - 群晖 Container Manager / 威联通 Container Station：在项目/应用中点击重新构建或重新部署容器。
   - 只要 `/data` 映射路径不变，曲库、成员、设备授权与共享音源包均会完整保留。
4. **重启后复核**：检查容器健康状态及 `docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -status`。
5. **回退**：新版有问题时执行 `docker tag cloudy-server:rollback cloudy-server:local`，再按第 3 步重建容器（命令行用 `docker compose up -d --force-recreate`）。曾经恢复过备份（数据目录里有 `restore-guard-*.json`）时，先看[退回旧版的限制](../server/backup-and-restore.md#35-恢复过备份后不要随意退回旧版程序)。数据本身需要回退时按第 9.2 节恢复备份。

---

## 11. 常见错误及排查方法

| 现象 | 常见原因 | 排查与解决方法 |
| --- | --- | --- |
| 通过 SSH 隧道访问 `19764` 提示连接被拒绝或重置 | 在默认 Bridge 网络下把 `CLOUDYD_ADMIN_LISTEN` 误设成了 `127.0.0.1:19764` | 改按第 7.1 节配置 `CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764` + TLS 证书 + `127.0.0.1:19764:19764` 映射，并通过 `https://127.0.0.1:19764/admin` 访问（或明确切到 `network_mode: host`）。 |
| 容器启动立即退出，日志提示「非本机管理页必须启用 HTTPS」 | 设置了 `CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764` 但未挂载/配置 `CLOUDYD_ADMIN_CERT` 与 `CLOUDYD_ADMIN_KEY` | 生成自签/内网 CA 证书并只读挂载到 `/run/secrets/admin.crt` 与 `/run/secrets/admin.key`，检查权限为 `10001:10001`（`0444`/`0400`）。 |
| 日志提示无法读取 `/run/secrets/admin.pass` 或证书文件 | 宿主机文件属主不是 `10001:10001`，导致非 root 容器无权读取 | 执行 `sudo chown 10001:10001 admin.pass admin.crt admin.key && sudo chmod 0400 admin.pass admin.key && sudo chmod 0444 admin.crt`。 |
| 容器反复重启，提示“服务器目录正被占用或无法写入” | 宿主机 `data` 目录属主不是 `10001:10001`，或另有容器/进程占用 `.server.lock` | 检查 `ls -ld /你的路径/data`，执行 `sudo chown -R 10001:10001` 并确保没有第二个容器挂载同一目录。 |
| 容器启动退出，提示“非回环监听必须显式指定 HTTPS 外部地址” | 未填写 `CLOUDYD_BASE`，或填成了 `http://` / 带路径的地址 | 将 `CLOUDYD_BASE` 改为纯粹的 `https://域名`（无末尾斜杠、无子路径）。 |
| 启用 `CLOUDYD_TUNNEL=1` 后容器健康检查一直 unhealthy | Tunnel 模式下 `/healthz` 按设计返回 `404` | 将 Compose 中的 `healthcheck.test` 切换为 `["CMD", "/usr/local/bin/cloudyd-ctl", "-dir", "/data", "-status"]`。 |
| 客户端提示连接失败或证书错误 | 反向代理未正确转发 `/v1/*` 到 `19763`，或 HTTPS 证书无效/过期 | 先在 NAS 本机执行 `curl http://127.0.0.1:19763/healthz` 确认容器正常，再核对反向代理目标与超时（≥ 120s）。 |
| 登录管理页时提示尝试过于频繁 | 来访地址被合并成同一个网关地址，或本人连续输错 | 执行 `docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -unlock-admin` 清除锁定；核对方法见 [Docker 部署指南](docker.md#4-容器内安全启用-web-管理页重要避免桥接回环陷阱)。 |
| 6 位配对码提示无效 | 超过 5 分钟有效期、已被使用，或连续输错 5 次触发 5 分钟全局冷却 | 重新生成一次配对邀请；冷却期间可直接使用高熵一次性配对链接。 |
| 同步提示空间不足（`507`） | 管理员为该成员设置了存储配额且已用满 | 登录 Web 管理页调高该成员容量上限（或设为 `0` 不限制）；调低配额不会删除已有数据。 |
