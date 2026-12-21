# Docker 与 Compose 部署指南

本文档说明如何基于仓库内置的多阶段 `Dockerfile` 与 `docker-compose.example.yml` 构建和运行 Cloudy Server 容器，并落实非 root、只读根文件系统、数据持久化、健康检查以及安全升级与回退。

> **验证状态说明**：`scripts/server/docker/Dockerfile`、`.dockerignore` 与 `docker-compose.example.yml` 已按最小权限与可复现构建规范完成编写并与 `cloudyd`/`cloudyd-ctl` 参数逐项对齐；但**当前开发宿主机未安装 Docker，容器实际构建、运行与重建保留数据流程尚未在真实 Docker 环境中实测验证**，请在具备 Docker 环境的机器上按本文步骤完成验证。

---

## 1. 镜像设计与安全默认值

仓库提供的容器配置文件位于 `scripts/server/docker/`：

- **`Dockerfile`**：
  - **多阶段构建**：构建阶段使用 `golang:1.27-alpine`（支持 `TARGETOS=linux`、`TARGETARCH=amd64/arm64`），以 `CGO_ENABLED=0` 与 `-trimpath -ldflags="-s -w"` 编译 `cloudyd` 与 `cloudyd-ctl`；运行阶段基于 `alpine:3.21`，仅包含 `ca-certificates`、`tzdata` 与两个二进制文件。
  - **固定非 root 身份**：内置专用用户 `cloudy`（`UID 10001`、`GID 10001`，`/sbin/nologin`），容器以 `USER 10001:10001` 运行，`/data` 权限为 `0700`。
  - **默认环境变量**：
    - `CLOUDYD_DIR=/data`
    - `CLOUDYD_LISTEN=0.0.0.0:19763`
    - `CLOUDYD_ALLOW_NON_LOOPBACK=1`
    - `CLOUDYD_LOG_STDOUT=1`
    - `CLOUDYD_BACKUP_KEEP=7`
    - `CLOUDYD_MEM_LIMIT=10`
  - **仅暴露同步端口**：`EXPOSE 19763`（严禁公开暴露管理端口 `19764`），停止信号 `STOPSIGNAL SIGTERM`。
  - **内置健康检查（`HEALTHCHECK`）**：每 30 秒执行 `/usr/local/bin/cloudyd-ctl -dir /data -status`（超时 5 秒，启动宽限期 10 秒，连续失败 3 次标记为 unhealthy）。
- **`.dockerignore`**：排除 `.git/`、`build/`、`docs/`、`mobile/`、`scripts/`、本地 `.sqlite`/`.log`/`.env`/证书私钥、`control.json`、`admin-secret.txt`、`invite.txt` 等文件，避免敏感数据进入构建上下文。

---

## 2. 使用 Docker Compose 快速部署

### 2.1 准备持久化数据目录与配置

在宿主机准备 `/data` 对应的持久化目录，并赋予 `10001:10001` 属主与 `700` 权限：

```bash
mkdir -p ./data
sudo chown 10001:10001 ./data
sudo chmod 700 ./data
```

复制模板 `scripts/server/docker/docker-compose.example.yml` 为 `docker-compose.yml`，并将 `CLOUDYD_BASE` 修改为你实际的外部 HTTPS 根地址（**必填**，因为容器内启用了 `CLOUDYD_ALLOW_NON_LOOPBACK=1`，服务端要求必须提供 `https://` 根地址才会启动）：

```yaml
services:
  cloudy-server:
    build:
      context: ../../..
      dockerfile: scripts/server/docker/Dockerfile
    image: cloudy-server:local
    container_name: cloudy-server
    restart: unless-stopped
    user: "10001:10001"
    read_only: true
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
    tmpfs:
      - /tmp:size=16m,noexec,nosuid,nodev
    ports:
      - "127.0.0.1:19763:19763"
    volumes:
      - ./data:/data
    environment:
      CLOUDYD_DIR: /data
      CLOUDYD_LISTEN: 0.0.0.0:19763
      CLOUDYD_ALLOW_NON_LOOPBACK: "1"
      CLOUDYD_BASE: https://music.example.com
      CLOUDYD_LOG_STDOUT: "1"
      CLOUDYD_BACKUP_INTERVAL: 24h
      CLOUDYD_BACKUP_KEEP: "7"
      CLOUDYD_MEM_LIMIT: "10"
```

### 2.2 构建并启动

```bash
# 从仓库根目录或对应 compose 目录启动
docker compose up -d --build

# 查看容器健康状态与脱敏日志
docker compose ps
docker compose logs -f cloudy-server
```

### 2.3 安全加固与网络边界

- **禁止特权模式**：绝不启用 `privileged: true`；保持 `read_only: true`、`cap_drop: [ALL]`、`no-new-privileges:true` 与受限 `tmpfs`。
- **前置 HTTPS 反向代理**：默认仅将同步端口绑定到宿主机回环 `127.0.0.1:19763:19763`，由同机 Caddy / Nginx（模板见 `scripts/server/reverse-proxy/`）终结 TLS 并转发。
- **Web 管理页隔离**：默认关闭。若确需启用，可通过只读挂载的口令文件设置 `CLOUDYD_ADMIN_PASSWORD_FILE` 与 `CLOUDYD_ADMIN_LISTEN=127.0.0.1:19764`，仅通过本机或 SSH 端口转发访问，**严禁映射 `19764` 到公网**。

---

## 3. 容器内常用管理操作

由于容器内已内置 `cloudyd-ctl`，可直接通过 `docker exec` 安全操作运行中的实例：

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

## 4. 容器重建保留数据、升级与回退

### 4.1 升级与容器重建

所有业务数据（`server.sqlite`、备份快照、`packages/`、`bridge/`、`logs/`）均保存在宿主机挂载卷 `./data`（容器内 `/data`）中，删除或重建容器不会丢失数据：

1. **升级前热备份并校验**：
   ```bash
   SNAP=$(docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -backup -backup-keep 7)
   docker exec cloudy-server /usr/local/bin/cloudyd -verify-backup "$SNAP"
   ```
2. **构建新镜像并重建容器**（Docker 会发送 `SIGTERM` 触发 `cloudyd` 优雅退出并释放 `.server.lock`）：
   ```bash
   docker compose up -d --build
   ```
3. **验证数据保留与健康状态**：
   ```bash
   docker compose ps
   docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -status
   ```

### 4.2 版本回退与数据恢复

- **仅回退镜像版本**：将 `docker-compose.yml` 中的 `image` 切回已保留的旧版标签，执行 `docker compose up -d` 即可。
- **恢复数据库快照**：先停止运行中的容器，再用一次性临时容器执行预览与确认恢复：
  ```bash
  docker compose stop cloudy-server

  # 1. 只读预览
  docker compose run --rm --entrypoint /usr/local/bin/cloudyd cloudy-server \
    -dir /data -restore /data/backup-XXXX.sqlite

  # 2. 核对无误后确认恢复
  docker compose run --rm --entrypoint /usr/local/bin/cloudyd cloudy-server \
    -dir /data -restore /data/backup-XXXX.sqlite -confirm

  docker compose start cloudy-server
  ```
  恢复确认时会在 `/data` 下自动生成 `pre-restore-*.sqlite` 保护副本，并自动过滤已撤销设备与旧邀请。
