# NAS 部署指南（群晖 / 威联通 / 通用 Docker NAS）

本文档用通俗步骤说明如何在家用或小型办公 NAS（群晖 Synology Container Manager、威联通 QNAP Container Station 及支持 Docker Compose 的通用 NAS）上部署 Cloudy Server，实现家里与外出设备共享私人云曲库。

> **验证状态说明**：本文步骤基于 Cloudy Server 实际实现的参数与 `scripts/server/docker/` 模板编写；由于当前开发环境中**没有群晖、威联通或其他品牌 NAS 实机，也未安装 Docker**，本文**不宣称已完成特定品牌 NAS 的实机验收**。部署时请先用空目录试跑，再导入正式数据。

---

## 1. 部署前先确认这 4 件事

1. **NAS 的 CPU 架构**：
   - 常见 x86_64 机型（如 Intel/AMD 处理器的群晖、威联通、飞牛/Unraid/TrueNAS 等）使用 **`linux/amd64`**；
   - ARM 机型（如部分入门级 ARM64 NAS）使用 **`linux/arm64`**。
   - 镜像构建方法见 [Docker 与 Compose 部署指南](docker.md)（支持通过 `TARGETARCH=amd64` 或 `arm64` 构建）。
2. **数据与备份文件夹**：
   - 建议在 NAS 上新建专用共享目录，例如：
     - 群晖：`/volume1/docker/cloudy-server/data`
     - 威联通：`/share/Container/cloudy-server/data`
   - 备份快照（`backup-*.sqlite`）默认保存在该 `data` 目录内，后续建议通过 NAS 自带同步/冷备工具定期将 `backup-*.sqlite` 异地备份到网盘或移动硬盘（**不要**同步 `control.json`、`admin-secret.txt`、`invite.txt`）。
3. **文件夹权限（UID / GID `10001`）**：
   - Cloudy Server 容器默认以非 root 身份 **`10001:10001`** 运行。
   - 如果 NAS 的 `data` 目录权限不正确，容器会因无法写入 `server.sqlite` 而启动失败。可通过 NAS SSH 执行：
     ```bash
     sudo chown -R 10001:10001 /你的路径/cloudy-server/data
     sudo chmod 700 /你的路径/cloudy-server/data
     ```
   - 若不想在命令行改权限，也可在 Compose 中将 `user` 改为你 NAS 上对 `data` 目录有读写权限的专用普通用户 `PUID:PGID`（切勿使用 `root` / `0:0`）。
4. **HTTPS 外部访问地址（`CLOUDYD_BASE`）**：
   - 跨设备同步需要一个 `https://` 根地址（例如 `https://music.你的域名.com`，不能带子路径）。
   - 群晖可在「控制面板 → 登录门户 → 高级 → 反向代理服务器」中配置 HTTPS 转发到 NAS 本机的 `19763` 端口；威联通或通用 NAS 可使用 Nginx Proxy Manager / Caddy / 路由器反代。

---

## 2. 群晖（Synology Container Manager）部署步骤

1. 在 File Station 中创建文件夹 `/docker/cloudy-server/data`，并确保运行 UID（默认 `10001`）有读写权限。
2. 打开 **Container Manager → 项目（Project）→ 新增**：
   - 项目名称填 `cloudy-server`；
   - 路径选择 `/docker/cloudy-server`；
   - 来源选择「创建 docker-compose.yml」，参考以下精简模板粘贴并修改 `CLOUDYD_BASE` 与卷路径：
     ```yaml
     services:
       cloudy-server:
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
           - /volume1/docker/cloudy-server/data:/data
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
   - > **端口映射说明**：如果反向代理与容器在**同一台群晖**上，端口写 `127.0.0.1:19763:19763` 最安全；如果反向代理在局域网另一台设备（如软路由），可将前缀改为群晖的局域网内网 IP（如 `192.168.1.10:19763:19763`），不要直接把 `19763` 端口映射到公网路由器。
3. 点击「下一步」启动项目，在容器日志中看到 `私人云已启动` 且健康检查变为绿色即表示启动成功。

---

## 3. 威联通（QNAP Container Station）与通用 Docker NAS

- **威联通 Container Station**：
  1. 在 File Station 创建 `/Container/cloudy-server/data` 并设置写权限。
  2. 打开 **Container Station → 应用程序（Applications）→ 创建**，粘贴与第 2 节相同的 Compose YAML（将宿主机卷路径改为 `/share/Container/cloudy-server/data:/data`），点击「创建」即可。
- **通用支持 Docker / Compose 的 NAS（如 TrueNAS、Unraid、飞牛、OpenMediaVault 等）**：
  - 在对应 Compose / Stack 管理页面直接使用仓库 `scripts/server/docker/docker-compose.example.yml` 模板，只需替换 `volumes` 宿主机路径与 `CLOUDYD_BASE`。

---

## 4. 首次管理员设置与浏览器管理入口

1. **安全启用 Web 管理页（可选）**：
   - 默认不开启 Web 管理页。若想用浏览器管理家庭成员、配对码和备份，可在宿主机创建只读口令文件（例如 `admin.pass`，内容为你自定义的强口令，权限 `600`），挂载到容器 `/run/secrets/admin.pass:ro`，并增加两个环境变量：
     - `CLOUDYD_ADMIN_LISTEN=127.0.0.1:19764`
     - `CLOUDYD_ADMIN_PASSWORD_FILE=/run/secrets/admin.pass`
   - **安全红线**：**绝对不要**把 `19764` 端口映射到公网或挂到公网反向代理上。如需在电脑浏览器打开管理页，可在电脑终端通过 SSH 隧道转发：
     ```bash
     ssh -L 19764:127.0.0.1:19764 你的NAS用户名@NAS内网IP
     ```
     然后在电脑浏览器打开 `http://127.0.0.1:19764/admin` 登录（该管理页零 JS，手机与电脑浏览器均可正常操作）。
2. **仅命令行生成首次配对链接（不启用 Web 管理页时）**：
   - 可在停服状态下临时以 `-invite` 启动一次或启用本地管理页生成配对码；日常更推荐通过受限 SSH 隧道访问 Web 管理页统一发码与管理成员。

---

## 5. 将 Windows 版 Cloudy Music 客户端连接到 NAS

1. 在 Web 管理页（用户列表）为管理员或家庭成员点击「添加设备」，获得 **5 分钟内单次有效**的配对链接、6 位配对码或二维码。
2. 打开 Windows 上的 **Cloudy Music** → 进入「私人云与同步」：
   - 粘贴配对链接，或填写服务器地址（即 `CLOUDYD_BASE`，如 `https://music.example.com`）与 6 位配对码；
   - 填写本机设备备注名（如“书房台式机”），确认绑定并核对同步范围（默认同步收藏与歌单）。
3. 若是邀请家庭成员注册独立个人空间，在 Web 管理页点击「邀请新用户」生成 `#register-` 链接发给对方，对方在客户端自行设置用户名与至少 12 位密码即可拥有完全隔离的私人曲库。

---

## 6. 备份、升级、恢复与常见排障

### 6.1 备份与升级

- **自动备份**：模板已默认开启每 `24h` 热备份一次，自动保留最近 `7` 份 `backup-*.sqlite`。
- **手动备份**：在 Web 管理页点击「立即备份」，或在 NAS SSH 执行：
  ```bash
  docker exec cloudy-server /usr/local/bin/cloudyd-ctl -dir /data -backup -backup-keep 7
  ```
- **升级镜像**：先执行一次手动备份并校验 → 拉取或重新构建新版镜像 → 在 Container Manager / Container Station 中重新部署容器。只要 `/data` 映射路径不变，曲库、成员与设备授权都会完整保留。

### 6.2 恢复备份

1. 先在 NAS 界面**停止** `cloudy-server` 容器。
2. 通过 NAS SSH 运行预览与确认命令（参考 [Docker 部署指南](docker.md#42-版本回退与数据恢复)）：
   ```bash
   docker run --rm -u 10001:10001 -v /你的路径/cloudy-server/data:/data \
     --entrypoint /usr/local/bin/cloudyd cloudy-server:local \
     -dir /data -restore /data/backup-XXXX.sqlite
   # 核对无误后加 -confirm 执行恢复
   ```
3. 重新启动 `cloudy-server` 容器。

### 6.3 常见排障

| 现象 | 常见原因 | 排查与解决方法 |
| --- | --- | --- |
| 容器反复重启，日志提示“服务器目录正被占用或无法写入” | 宿主机 `data` 目录属主不是 `10001:10001`，或权限不足；或另有进程占用 `.server.lock` | 检查 `ls -ld /你的路径/data`，执行 `chown -R 10001:10001` 并确保没有第二个容器挂载同一目录。 |
| 容器启动立即退出，提示“非回环监听必须显式指定 HTTPS 外部地址” | 未填写 `CLOUDYD_BASE`，或填成了 `http://` / 带路径的地址 | 将 `CLOUDYD_BASE` 改为纯粹的 `https://域名`（不带末尾斜杠或子路径）。 |
| 客户端提示连接失败或证书错误 | 反向代理未正确转发到 `19763`，或 HTTPS 证书无效/过期 | 先在 NAS 本机执行 `curl http://127.0.0.1:19763/healthz` 确认容器正常，再检查反向代理证书与转发目标。 |
| 6 位配对码提示无效 | 超过 5 分钟有效期、已被使用，或连续输错 5 次触发 5 分钟全局冷却 | 重新生成一次配对邀请；冷却期间可直接使用高熵一次性配对链接。 |
| 同步提示空间不足（`507`） | 管理员为该成员设置了存储配额且已用满 | 登录 Web 管理页调高该成员的容量上限（或设为 `0` 不限制）；调低配额不会删除已有数据。 |
