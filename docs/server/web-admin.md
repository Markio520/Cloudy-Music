# 独立 Web 管理后台说明

Cloudy Server 内嵌了一个轻量、零前端依赖（纯服务端 HTML + CSS 液态玻璃界面，自动适配亮/暗双主题，无 JavaScript）的 Web 管理后台（`adminweb.html`），供管理员在桌面或移动浏览器中查看运行状态、管理多用户与设备、维护共享音源包以及创建/校验备份快照。

> **验证状态说明**：该 Web 管理后台已完成 Go 自动化安全/功能测试，并在**真实 Chromium 浏览器**中覆盖 `360x800`（移动端竖屏）至 `1920x1080`（桌面端）多视口布局与核心操作验证通过。

---

## 1. 启用方式与启动参数

Web 管理页**默认关闭**。仅当显式指定 `-admin-listen`（或环境变量 `CLOUDYD_ADMIN_LISTEN`）时才会启动。

### 1.1 关键参数与环境变量

| 命令行参数 | 对应环境变量 | 说明 |
| --- | --- | --- |
| `-admin-listen` | `CLOUDYD_ADMIN_LISTEN` | 管理页监听地址（如 `127.0.0.1:19764`）。默认为空（关闭）。 |
| `-admin-cert` | `CLOUDYD_ADMIN_CERT` | 管理页 HTTPS 证书链 PEM 文件路径。 |
| `-admin-key` | `CLOUDYD_ADMIN_KEY` | 管理页 HTTPS 私钥 PEM 文件路径。 |
| `-admin-password-file` | `CLOUDYD_ADMIN_PASSWORD_FILE` | 从 UTF-8 文件读取管理口令（自动去掉末尾 CR/LF，最长 256 字节）。推荐用于 systemd 或容器挂载 secret。 |
| `-admin-password-stdin` | — | 从标准输入读取管理口令直到 EOF（最多 256 字节，不去掉换行）。 |
| `-admin-password-hash` | — | 直接提供管理员口令的 SHA-256 十六进制摘要（64 位）。 |

### 1.2 口令来源与默认生成规则

- `-admin-password-file`、`-admin-password-stdin`、`-admin-password-hash` **三者互斥**，同时指定多个会拒绝启动。
- 若启用了 `-admin-listen` 但未指定任何口令来源，`cloudyd` 会自动生成一次性高熵随机口令并写入 `<DataDir>/admin-secret.txt`（`0600` 权限，服务退出时自动删除）。
- 强烈建议在无头服务器中使用 `-admin-password-file` 配合 `chmod 600` 文件，避免口令出现在进程命令行参数中。
- 网页管理后台口令**完全独立**于家庭成员的个人登录密码（个人登录密码最低 8 位，仅用于客户端签发设备授权），建议为网页管理口令设置至少 **12 个字符**的强口令（Windows 图形管理端要求 ≥ 12 个字符，Docker/NAS 模板建议 ≥ 16 个字符）。

---

## 2. 安全防护机制

Web 管理后台内置了多层强制安全约束，无法通过配置绕过：

- **非回环强制 TLS 1.2+**：
  - 仅当监听地址为 `127.0.0.1` 或 `::1` 时允许明文 HTTP；
  - 监听任何非回环地址时，**必须**同时提供有效的 `-admin-cert` 与 `-admin-key`，且服务端强制启用 `MinVersion >= TLS 1.2`；
  - 运行期还会校验请求 `Host` 与 `r.TLS`：非 TLS 连接仅允许访问 `localhost` / `127.0.0.1` / `::1`，否则返回 `403`。
- **零 JS 与严格安全响应头**：
  - 全部页面由服务端直接渲染，无任何内联或外链脚本；
  - 统一返回 `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'`；
  - 统一返回 `X-Frame-Options: DENY`、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`、`Cache-Control: no-store`。
- **CSRF、同源与无查询串路由防护**：
  - 启用 Go 标准库 `http.CrossOriginProtection` 校验跨源请求；
  - 全部路由**禁止 URL 查询字符串**（携带 `?` 直接返回 `403`），避免敏感参数泄露至日志或浏览器历史；
  - 所有登录态下的 `POST` 操作均校验隐藏表单中的一次性会话 `csrf` 令牌（常量时间比较）；
  - 会话 Cookie `cloudy_admin` 强制设置 `HttpOnly`、`SameSite=Strict`，HTTPS 下自动启用 `Secure`，服务端最多保留 8 个并发会话并按过期时间淘汰。
- **登录暴力破解保护与并发限流**：
  - 口令连续错误 **5 次**后锁定 **60 秒**（返回 `429`）；
  - 管理页请求受 2 个工作槽位（`workers`）限制，繁忙时返回 `503`，不影响同步端口正常服务。
- **危险操作二次确认页（`/admin/review`）**：
  - 禁用用户、撤销设备授权、移除共享音源包均先提交至 `/admin/review` 展示目标对象与影响说明，经二次 `POST` 确认后才真正执行。
- **错误消息脱敏**：
  - 底层文件系统错误仅展示错误原因，并将数据目录路径替换为“数据目录”，不泄露宿主机目录结构。

> **运维红线**：严禁将 Web 管理端口（如 `19764`）直接映射到公网或挂在公网反向代理下。
> - **本机 / Linux 原生 / Docker `network_mode: host`**：仅监听 `127.0.0.1:19764`，需要管理时通过 SSH 端口转发（`ssh -L 19764:127.0.0.1:19764 user@host`）在本机浏览器访问 `http://127.0.0.1:19764/admin`。
> - **Docker / NAS 默认 Bridge 网络（推荐）**：容器内 `127.0.0.1:19764` 与宿主机回环隔离，无法通过端口映射直达；须在宿主机准备 `admin.pass` 与自签/内网 CA 证书（SAN 含 `127.0.0.1`/`localhost`，属主 `10001:10001`，权限 `0400`/`0444`，只读挂载至 `/run/secrets/`），设置 `CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764`、`CLOUDYD_ADMIN_CERT`、`CLOUDYD_ADMIN_KEY`、`CLOUDYD_ADMIN_PASSWORD_FILE`，端口仅绑定 `127.0.0.1:19764:19764`，再经 SSH 隧道在电脑浏览器访问 `https://127.0.0.1:19764/admin`（详见 [Docker 部署指南](../deployment/docker.md#4-容器内安全启用-web-管理页重要避免桥接回环陷阱) 与 [NAS 部署指南](../deployment/nas.md#7-安全访问-web-管理入口)）。

---

## 3. 主要功能、导航分区与路由一览

登录后的 `/admin` 主仪表盘顶部提供 **6 个导航分区**：

1. **概览**（`#status`）：服务版本、协议版本、运行时长、Go 堆内存、系统资源摘要与待审批计数；
2. **用户**（`#users`）：创建用户、生成家庭成员邀请、查看成员已授权/在线设备、按成员调整设备上限与审批策略、签发一次性密码重置码、设置存储空间配额与个人空间备份；
3. **审批**（`#approvals`，有待处理请求时显示待审数量）：集中处理新设备授权审批（`device_auth`）与成员提交的设备上限提升申请（`quota_increase`）；
4. **默认策略**（`#defaults`）：管理新成员全局默认策略（公开注册强制关闭、默认设备上限、默认审批方式、默认允许自行移除旧设备与默认允许设密码；修改仅影响后续新成员）；
5. **音源**（`#packages`）：上传与移除已签名声明式共享音源包（`.cloudysource`）；
6. **备份**（`#backups`）：触发全库在线热备份、分页查看与校验历史快照。

| 路由 | 方法 | 功能说明 |
| --- | --- | --- |
| `/` | `GET` | 已登录态自动 `303` 重定向至 `/admin`；未登录态返回 `401` 登录页。 |
| `/admin` | `GET` | 主仪表盘：汇总概览、用户、审批、默认策略、共享音源与备份快照 **6 个管理分区**。 |
| `/admin/login` / `/admin/logout` | `POST` | 管理员登录与登出（清除会话并作废 Cookie）。 |
| `/admin/status` | `GET` | 返回服务端运行状态与指标摘要（JSON）。 |
| `/admin/review` | `POST` | 危险操作二次确认页（用于拦截并确认禁用用户、撤销设备、移除共享音源包）。 |
| `/admin/users/<页码>` | `GET` | **用户列表分页**（每页 **20** 名用户，纯路径分页，无查询串）。展示用户名/昵称、状态、已授权/上限与在线设备数、审批策略、存储空间配额与同步修订元数据（不展示用户歌单/曲目内容）。 |
| `/admin/users` | `POST` | 创建新成员账号（1～48 字）。 |
| `/admin/invite-member` | `POST` | 生成家庭新成员邀请（支持预设昵称、设备上限、`password`/`pairOnly` 加入方式与审批模式，输出一次性 `#register-` 邀请链接、6 位短期邀请码与二维码，5 分钟有效）。 |
| `/admin/register-invite` | `POST` | 生成新用户一次性注册邀请链接（`#register-`）与二维码（5 分钟有效，兼容入口）。 |
| `/admin/invite` | `POST` | 为指定启用用户生成一次性设备配对链接、6 位配对码与二维码（5 分钟有效）。 |
| `/admin/user-policy` | `POST` | 按成员保存设备上限（`0` 不限～`1000`，调低上限保留现有设备且阻止新增授权）、新设备审批方式（`device`/`admin`/`self`）、允许自行移除旧设备与允许设置/补设登录密码开关。 |
| `/admin/defaults` | `POST` | 保存新成员全局默认策略（强制关闭公开注册，配置默认设备上限、默认审批方式、默认自助移除与默认允许设密码；仅影响后续新成员）。 |
| `/admin/approval/approve` | `POST` | 批准指定待处理审批请求（`device_auth` 新设备授权或 `quota_increase` 设备上限提升）。 |
| `/admin/approval/reject` | `POST` | 拒绝指定待处理审批请求。 |
| `/admin/reset-password` | `POST` | 为指定启用成员签发一次性密码重置码（`RST-XXXXXX`）、一次性重置链接（`#reset-<token>`）与二维码（15 分钟有效，仅内存保存，单次使用）。 |
| `/admin/disable` / `/admin/enable` | `POST` | 禁用（需经 `/admin/review` 确认）或恢复启用普通成员。 |
| `/admin/revoke` | `POST` | 撤销指定 64 位指纹设备的授权（需经 `/admin/review` 确认）。 |
| `/admin/quota` | `POST` | 更新指定用户的存储空间上限（MB，支持非负值及最多 6 位小数，`0` 表示不限制）。 |
| `/admin/space` | `POST` | 为指定用户生成并校验独立的个人空间备份（`space-*.sqlite`）。 |
| `/admin/packages/upload` | `POST` | 上传已签名声明式音源包（`.cloudysource`，大小上限 **1 MiB**），仪表盘仅展示包元数据（包 ID、版本、来源与权限声明等）。 |
| `/admin/packages/delete` | `POST` | 移除指定共享音源包（需经 `/admin/review` 确认）。 |
| `/admin/backup` | `POST` | 立即触发一次全库热备份并应用当前保留策略。 |
| `/admin/backups/<页码>` | `GET` | **备份快照分页**（每页 **10** 份，仅列出常规 `backup-*.sqlite`，不列出个人空间导出、恢复前副本或符号链接）。 |
| `/admin/verify` | `POST` | 对指定全库快照执行 `VerifyBackup` 完整性与曲库归属校验。 |

> **关于恢复操作**：出于安全考虑，Web 管理页**不提供在线一键恢复覆盖数据库**功能。需要恢复快照时，请先停止服务，再通过 Windows 桌面管理端或命令行 `cloudyd -dir <DataDir> -restore <backup.sqlite>` 预览并确认恢复。

---

## 4. 桌面端与移动端浏览器适配

- `adminweb.html` 采用液态玻璃视觉风格与响应式纯 CSS 布局，支持跟随系统自动切换亮色/暗色主题，适配桌面端宽屏与移动端窄屏访问：
  - 在真实 Chromium 浏览器中已覆盖 **`360x800`（手机竖屏）至 `1920x1080`（桌面端）** 视口验证；
  - 表单操作、二维码展示、二次确认页、用户与备份分页均无需启用 JavaScript 即可完整操作，且无横向溢出。
