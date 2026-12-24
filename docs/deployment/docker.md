# Docker 与 Compose 部署指南

本文档说明如何获取/构建 Cloudy Server 容器镜像，并使用 Docker Compose 或 `docker run` 部署运行，涵盖非 root、只读根文件系统、数据持久化、健康检查、Web 管理页安全访问以及升级与回退流程。

> **验证状态说明**：`scripts/server/docker/` 下的 `Dockerfile`、`Dockerfile.dockerignore`、`Dockerfile.prebuilt`、`docker-compose.example.yml`、`docker-compose.build.yml` 与 `.env.example` 已按最小权限与可复现构建规范完成编写并与 `cloudyd`/`cloudyd-ctl` 参数逐项对齐；但**当前 Windows 开发宿主机未安装 Docker，容器实际构建、运行、持久化重建与健康检查流程尚未在真实 Docker 环境中实测验证**，仅完成了静态配置、模板与离线打包验证。请在具备 Docker 环境的 Linux 主机或 NAS 上按本文步骤实测后再投入长期使用。

---

## 1. 镜像设计与安全默认值

仓库提供的容器配置文件位于 `scripts/server/docker/`：

- **固定非 root 身份**：运行阶段基于 `alpine:3.21`，仅包含 `ca-certificates`、`tzdata`、`cloudyd`、`cloudyd-ctl` 与 `LICENSE`。内置专用系统用户 `cloudy`（`UID 10001`、`GID 10001`，`/sbin/nologin`），默认以 `USER 10001:10001` 运行；容器内 `/data` 权限 `0700`，`/run/secrets` 权限 `0755`。
- **只读根文件系统与受限临时目录**：Compose 模板默认启用 `read_only: true`、`cap_drop: [ALL]`、`security_opt: [no-new-privileges:true]`、`stop_grace_period: 15s`，并挂载 `/tmp:size=64m,noexec,nosuid,nodev`（配合 `TMPDIR=/tmp`）供 SQLite 临时文件与运行期缓冲使用。
- **默认环境变量**：
  - `TMPDIR=/tmp`
  - `CLOUDYD_DIR=/data`
  - `CLOUDYD_LISTEN=0.0.0.0:19763`
  - `CLOUDYD_ALLOW_NON_LOOPBACK=1`
  - `CLOUDYD_LOG_STDOUT=1`
  - `CLOUDYD_BACKUP_KEEP=7`
  - `CLOUDYD_MEM_LIMIT=10`
- **仅暴露同步端口**：`EXPOSE 19763`（默认不启用管理端口 `19764`），停止信号 `STOPSIGNAL SIGTERM`。
- **内置健康检查（`HEALTHCHECK`）**：每 30 秒执行 `wget -q -T 3 -O /dev/null http://127.0.0.1:19763/healthz || exit 1`（超时 5 秒，启动宽限期 10 秒，连续失败 3 次标记为 unhealthy）。
  - > **注意（Tunnel 模式）**：如果启用了 `CLOUDYD_TUNNEL=1`，`/healthz` 会按设计返回 `404`；请在 `docker-compose.yml` 中将 `healthcheck.test` 切换为 `["CMD", "/usr/local/bin/cloudyd-ctl", "-dir", "/data", "-status"]`。
- **安全底线**：默认不开启远程管理、不关闭口令认证、不放宽非回环 HTTPS 校验、不使用 `privileged: true` 特权模式，且不擅自修改宿主机防火墙。

---

## 2. 获取或构建本地镜像（两种方式）

当前项目**尚未发布公开镜像仓库中的预置镜像**，请勿拉取未经验证的第三方镜像。请根据你的场景选择以下两种方式之一本地生成 `cloudy-server:local`：

### 2.1 普通用户 / NAS 独立部署（推荐，无需 Go 或完整源码）

如果你下载的是 Cloudy Server 交付包，只需将对应 CPU 架构的 Linux 压缩包（`Linux/cloudy-server-linux-amd64.tar.gz` 或 `Linux/cloudy-server-linux-arm64.tar.gz`）与 `Docker/Dockerfile.prebuilt` 放在同一目录即可本地构建镜像：

```bash
# 构建机与运行的机器架构相同（自动识别 amd64 / arm64）：
DOCKER_BUILDKIT=1 docker build -f Dockerfile.prebuilt -t cloudy-server:local .

# 在 x86_64 电脑上给 ARM64 的 NAS 构建（反过来用 linux/amd64）：
docker buildx build --platform linux/arm64 --load -f Dockerfile.prebuilt -t cloudy-server:local .
```

跨架构构建需要 QEMU 模拟：Docker Desktop 自带，Linux 可安装 `qemu-user-static`。不要只传 `--build-arg TARGETARCH`，那样基础系统和服务程序的架构会不一致。构建最后会运行一次 `cloudyd -version`，架构不符会直接失败；导出前可再用 `docker image inspect -f '{{.Architecture}}' cloudy-server:local` 核对。

**跨机离线导入（适合不想在 NAS 上执行构建的场景）**：
在另一台已安装 Docker 的 Linux 主机上按目标架构构建后导出镜像包，再拷贝至目标机器导入：

```bash
# 在构建机导出：
docker save -o cloudy-server-local.tar cloudy-server:local

# 拷贝到目标 Linux 主机或 NAS 后导入：
docker load -i cloudy-server-local.tar
```

### 2.2 开发者源码构建（多阶段编译）

在仓库根目录直接通过 `scripts/server/docker/Dockerfile` 构建（内置 `golang:1.27.5-alpine` 多阶段交叉编译，BuildKit 会自动读取同目录下的 `Dockerfile.dockerignore`，排除 `.git/`、`build/`、`docs/`、`mobile/`、`*Cloudy-Sources*` 以及本地数据库、密钥与凭据）：

```bash
# 从仓库根目录构建与本机架构相同的镜像：
DOCKER_BUILDKIT=1 docker build -f scripts/server/docker/Dockerfile -t cloudy-server:local .

# 或显式指定 arm64：
docker buildx build --platform linux/arm64 --load -f scripts/server/docker/Dockerfile -t cloudy-server:local .

# 或直接使用开发者 Compose 模板一键构建并启动：
docker compose --project-directory . -f scripts/server/docker/docker-compose.build.yml up -d --build
```

---

## 3. 使用 Docker Compose 部署

### 3.1 准备持久化数据目录与 `.env`

宿主机数据目录 `/data`（以及可选的外部备份目录 `/backups`）必须允许容器内 `UID/GID 10001:10001` 读写：

```bash
mkdir -p ./data
sudo chown 10001:10001 ./data
sudo chmod 700 ./data

# 可选：若需要挂载独立外部备份目录
mkdir -p ./backups
sudo chown 10001:10001 ./backups
sudo chmod 700 ./backups
```

复制模板 `scripts/server/docker/.env.example` 为 `.env`，并复制 `scripts/server/docker/docker-compose.example.yml` 为 `docker-compose.yml`。在 `.env` 中将 `CLOUDYD_BASE` 修改为你实际的外部 HTTPS 根地址（**必填**，因为容器内启用了 `CLOUDYD_ALLOW_NON_LOOPBACK=1`，服务端要求必须提供不含路径与查询串的 `https://` 根地址才会启动；没有填写时 Compose 会报错，不会启动容器）：

```dotenv
CLOUDYD_BASE=https://music.example.com
CLOUDYD_BACKUP_INTERVAL=24h
CLOUDYD_BACKUP_KEEP=7
CLOUDYD_MEM_LIMIT=10
CLOUDYD_LOG_STDOUT=1
CLOUDYD_TUNNEL=0
CLOUDYD_TRUSTED_PROXIES=
```

### 3.2 启动与验证

```bash
docker compose up -d
docker compose ps
docker compose logs -f cloudy-server
```

确认日志中出现服务启动提示且 `docker compose ps` 状态变为 `healthy` 后，配置同机 HTTPS 反向代理（参见 `scripts/server/reverse-proxy/Caddyfile.example` 或 `nginx.conf.example`），**仅转发 14 个 `POST /v1/*` 业务接口**（包含 `/v1/account`、`/v1/account-recovery` 4096 B 上限）至 `127.0.0.1:19763`，**绝不转发 `/healthz`、`/admin`、`/control`**。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。

### 3.3 设置可信代理

登录失败按来访地址计数。容器看到的来访者都是网桥网关，不设置时，知道用户名的陌生人可以把该账号锁住 5 分钟。代理配好后查出网关地址：

```bash
docker inspect -f '{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}' cloudy-server
```

写入 `.env`（例如 `CLOUDYD_TRUSTED_PROXIES=172.18.0.1`），再执行 `docker compose up -d`。

- 只适用于端口映射为 `127.0.0.1:19763:19763`、代理在同一台主机上的情况。代理也在容器里时，填那个容器在共用网络中的地址；代理在另一台设备上时，多数环境填那台设备的地址。
- 网关地址会代表所有经端口映射进来的连接，因此 `19763` 不能同时对外开放，否则来访者可以伪造地址。
- 重建网络后网关可能变化，届时日志会提示 `X-Forwarded-For ignored`，按上面的命令重新核对。
- 代理须写入 `X-Forwarded-For`。仓库的 Caddy、Nginx 模板都会写；NAS 自带的反向代理请按[核对方法](../server/user-and-device.md#51-来访地址从哪里来)确认。

---

## 4. 容器内安全启用 Web 管理页（重要：避免桥接回环陷阱）

Web 管理页**默认关闭**。如果需要在容器内启用 Web 管理页，必须理解 Docker 网络命名空间隔离：

> **为什么不能在默认 Bridge 网络下设置 `CLOUDYD_ADMIN_LISTEN=127.0.0.1:19764`？**
> 在 Docker 默认的 Bridge（桥接）网络中，容器拥有独立的网络栈。如果容器内监听 `127.0.0.1:19764`，它只绑定在容器自身的回环网卡上，宿主机 `127.0.0.1:19764:19764` 端口映射**无法转发到容器回环地址**，因此宿主机本地访问或 `ssh -L 19764:127.0.0.1:19764` 都会连接失败。同时，`cloudyd` 在源码层强制规定：**监听非回环地址（如 `0.0.0.0:19764`）时必须启用 TLS 1.2+ 证书与口令认证**，否则拒绝启动。

因此，请按以下两种安全方案二选一：

### 4.1 推荐方案：Bridge 网络 + 容器内 TLS + 仅绑宿主机回环

1. **在宿主机准备口令文件与自签/内网 CA 证书**（证书 SAN 必须包含 `IP:127.0.0.1` 与 `DNS:localhost`）：
   ```bash
   mkdir -p ./secrets
   printf '%s\n' '请替换为至少16位的强口令' > ./secrets/admin.pass

   # 生成自签 TLS 证书（示例有效期 365 天，也可使用你的内网 CA 签发）
   openssl req -x509 -newkey rsa:2048 -sha256 -days 365 -nodes \
     -keyout ./secrets/admin.key -out ./secrets/admin.crt \
     -subj "/CN=cloudy-admin" \
     -addext "subjectAltName=IP:127.0.0.1,DNS:localhost"

   # 严格设置属主为容器运行 UID 10001:10001 与最小只读权限
   sudo chown 10001:10001 ./secrets/admin.pass ./secrets/admin.crt ./secrets/admin.key
   sudo chmod 0400 ./secrets/admin.pass ./secrets/admin.key
   sudo chmod 0444 ./secrets/admin.crt
   ```
2. **在 `docker-compose.yml` 中启用端口映射、只读密钥挂载与环境变量**：
   - `ports` 默认仅绑定宿主机回环。如需放公网，改为 `19764:19764`，证书换成域名的受信证书，并建议开启二次验证与强口令（风险见 [Web 管理后台说明](../server/web-admin.md#22-公网开放管理后台可选)）：
     ```yaml
     ports:
       - "127.0.0.1:19763:19763"
       - "127.0.0.1:19764:19764"
     ```
   - `volumes` 以 `:ro` 只读挂载至 `/run/secrets/`：
     ```yaml
     volumes:
       - ./data:/data
       - ./secrets/admin.pass:/run/secrets/admin.pass:ro
       - ./secrets/admin.crt:/run/secrets/admin.crt:ro
       - ./secrets/admin.key:/run/secrets/admin.key:ro
     ```
   - `environment` 中取消这四行的注释（只写在 `.env` 里不会传进容器）：
     ```yaml
     CLOUDYD_ADMIN_LISTEN: "0.0.0.0:19764"
     CLOUDYD_ADMIN_PASSWORD_FILE: "/run/secrets/admin.pass"
     CLOUDYD_ADMIN_CERT: "/run/secrets/admin.crt"
     CLOUDYD_ADMIN_KEY: "/run/secrets/admin.key"
     ```
3. **重新启动并通过 SSH 隧道访问**：
   ```bash
   docker compose up -d
   ```
   在你的电脑终端建立 SSH 端口转发：
   ```bash
   ssh -L 19764:127.0.0.1:19764 你的用户名@宿主机IP
   ```
   随后在电脑浏览器打开 **`https://127.0.0.1:19764/admin`**（注意是 `https://`；首次使用自签证书时在浏览器中核对指纹后继续访问）。

> **放公网前先核对登录记录里的地址**：登录失败按来访 IP 锁定。部分环境（如 Docker Desktop、IPv6 映射、某些 NAS）会把所有访客变成同一个网关地址，陌生人连续输错就会把你一起锁在外面。请从两个不同的外网地址各登录失败一次，看「安全」页登录记录的 IP 是否不同。相同时不建议直接放公网，或先在常用浏览器勾选「信任此设备」（信任的浏览器单独计数）。被锁时在宿主机执行 `docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -unlock-admin`。

### 4.2 备选方案：`network_mode: host`（仅当明确需要宿主机网络栈时）

仅当你明确在 `docker-compose.yml` 中使用 `network_mode: host`（且删除 `ports:` 字段）时，容器共享宿主机网络命名空间，容器内 `127.0.0.1:19764` 才直接对应宿主机回环：

- 必须同时将同步监听改回回环：`CLOUDYD_LISTEN=127.0.0.1:19763`、`CLOUDYD_ALLOW_NON_LOOPBACK=0`，避免同步端口直接暴露到宿主机全部网卡；
- 此时可只挂载 `/run/secrets/admin.pass:ro` 并设置 `CLOUDYD_ADMIN_LISTEN=127.0.0.1:19764`、`CLOUDYD_ADMIN_PASSWORD_FILE=/run/secrets/admin.pass`（无需自签证书）；
- 通过 `ssh -L 19764:127.0.0.1:19764 你的用户名@宿主机IP` 在电脑浏览器打开 `http://127.0.0.1:19764/admin`。

---

## 5. 容器内常用管理操作

由于镜像内已内置 `cloudyd-ctl`，可直接通过 `docker exec` 安全操作运行中的实例（不打开第二个 SQLite 连接）：

```bash
# 查询运行状态
docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -status

# 触发一次在线热备份（输出 /data/backup-*.sqlite 路径）
docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -backup -backup-keep 7

# 列出已授权设备指纹 / 撤销指定设备
docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -devices
docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -revoke <64位设备指纹>

# 校验宿主机映射目录中的备份文件
docker exec cloudy-server /usr/local/bin/cloudyd -verify-backup /data/backup-XXXX.sqlite
```

---

## 6. 容器重建保留数据、升级与回退

### 6.1 升级与容器重建

所有业务数据（`server.sqlite`、备份快照、`packages/`、`bridge/`、`logs/`）均保存在宿主机挂载卷 `./data`（容器内 `/data`）中，删除或重建容器不会丢失数据：

1. **升级前热备份并校验**：
   ```bash
   SNAP=$(docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -backup -backup-keep 7)
   docker exec cloudy-server /usr/local/bin/cloudyd -verify-backup "$SNAP"
   ```
2. **给当前镜像留一个回退标签，再重新构建或导入新版**（参见第 2 节）。新版会占用 `cloudy-server:local` 这个标签，不先留标签就无法回退：
   ```bash
   docker tag cloudy-server:local cloudy-server:rollback
   ```
3. **重建容器**（Docker 会发送 `SIGTERM` 触发 `cloudyd` 在 `stop_grace_period: 15s` 内优雅退出并释放 `.server.lock`）：
   ```bash
   docker compose up -d
   ```
4. **验证数据保留与健康状态**：
   ```bash
   docker compose ps
   docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -status
   ```

### 6.2 版本回退与数据恢复

- **仅回退镜像版本**：曾经恢复过备份（数据目录里有 `restore-guard-*.json`）时，先看[退回旧版的限制](../server/backup-and-restore.md#35-恢复过备份后不要随意退回旧版程序)。用升级前留下的标签恢复旧镜像，再重建容器：
  ```bash
  docker tag cloudy-server:rollback cloudy-server:local
  docker compose up -d --force-recreate
  ```
- **恢复数据库快照**：先停止运行中的容器，再用一次性临时容器执行只读预览与确认恢复：
  ```bash
  docker compose stop cloudy-server

  # 1. 只读预览
  docker compose run --rm --entrypoint /usr/local/bin/cloudyd cloudy-server \
    -dir /data -restore /data/backup-XXXX.sqlite

  # 2. 核对库标识、修订号、设备数无误后再确认恢复
  docker compose run --rm --entrypoint /usr/local/bin/cloudyd cloudy-server \
    -dir /data -restore /data/backup-XXXX.sqlite -confirm

  docker compose start cloudy-server
  ```
  恢复确认时会在 `/data` 下自动生成 `pre-restore-*.sqlite` 保护副本，并自动过滤已撤销设备与旧邀请。
