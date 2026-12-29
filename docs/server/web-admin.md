# 独立 Web 管理后台说明

Cloudy Server 内嵌了一个轻量、零前端依赖（纯服务端 HTML + CSS，自动适配亮/暗双主题，无 JavaScript）的 Web 管理后台（`adminweb.html`），供管理员在桌面或移动浏览器中查看运行状态、管理多用户与设备、维护共享音源包以及创建/校验备份快照。

> **本轮验证范围**　成员页先回收过期预留，再读取成员和已授权设备。审批角标和正文共用本次读取，清理失败时提示刷新，避免把未知状态当成零台设备。已检查隔离回环 HTTP 响应和表单回显。`sync-ui-shots.ps1 -CheckOnly` 提示 Web 来源有变化，须在后续实测重拍。Windows 原生管理器来源摘要未变。本轮没有操作浏览器、管理器或实际服务，保留旧图和原清单。详见[下一轮实测清单](../testing/polish-live-20261227.md)。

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
| `-admin-password-hash` | — | 直接提供管理员口令摘要（`bcrypt-sha256$…`）。旧版 SHA-256 十六进制摘要（64 位）仍可用。 |
| `-unlock-admin` | — | 清除运行中服务器管理页的登录锁定后退出，不改动口令、二次验证和信任设备（`cloudyd-ctl` 同样支持）。重启服务也会清除。 |
| `-reset-admin-2fa` | — | 在服务器本机关闭二次验证、清除备用码和全部信任设备后退出。服务运行中也可用（`cloudyd-ctl` 同样支持）。 |

### 1.2 口令来源与默认生成规则

- `-admin-password-file`、`-admin-password-stdin`、`-admin-password-hash` **三者互斥**，同时指定多个会拒绝启动。
- 若启用了 `-admin-listen` 但未指定任何口令来源，`cloudyd` 会自动生成一次性高熵随机口令并写入 `<DataDir>/admin-secret.txt`（`0600` 权限，服务退出时自动删除）。
- 强烈建议在无头服务器中使用 `-admin-password-file` 配合 `chmod 600` 文件，避免口令出现在进程命令行参数中。
- 网页管理后台口令**完全独立**于家庭成员的个人登录密码（个人登录密码最低 8 位，仅用于客户端签发设备授权），建议为网页管理口令设置至少 **12 个字符**的强口令。长度只是建议，任何入口都不强制（口令仍不能为空）。
- 口令以 bcrypt 慢哈希在内存中校验。用旧版 SHA-256 摘要启动时，首次成功登录后自动升级，并把新摘要写入 `<DataDir>/admin-password.bcrypt`，可用它替换启动参数中的旧摘要。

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
  - 按来访 IP（IPv6 按 /64）计数，前 4 次错误不锁，第 5 次起锁定 1 分钟，之后每错一次时长翻倍，最长 24 小时；成功登录或锁定结束后 24 小时无新错误则清零。锁定期间返回 `429` 与 `Retry-After`；
  - 已信任的浏览器单独计数，同一地址上别人输错不会锁住它；
  - 不读取 `X-Forwarded-For`，同步端口的“可信代理”设置对管理页无效（桥接网络下，直接来访者与代理可能是同一个网关地址）。经反向代理或 SSH 隧道访问时，来访地址是代理或回环地址；
  - 计数只在内存中，最多 4096 个地址，重启清零；
  - 口令校验最多并发 2 个；管理页请求受 2 个工作槽位限制，繁忙时返回 `503`，不影响同步端口。
- **登录记录**：时间、IP、成功/失败与验证方式，口令正确而验证码错误的单独标明，保留最近 200 条（`<DataDir>/admin-logins.json`），在「安全」页查看。锁定期间被拒绝的请求不记录。
- **危险操作二次确认**：
  - 停用成员、移除设备授权、移除共享音源包各有自己的确认页（见下方路由表），在原页面上弹出目标对象与影响说明，经 `POST` 确认后才真正执行。确认页是普通 `GET` 地址，可后退、刷新，本身不改变任何数据。
- **并发修改与重复提交**：
  - 成员权限和默认策略表单带有打开页面时的原值，只写入改动的项目。同一项已在别处改过时返回 `409`，不写入并提示核对；
  - 邀请、配对、重置码和手动备份的表单带有一次性编号，刷新结果页不会再次执行，返回 `409`。
- **登录过期**：过期后的提交返回登录页并说明操作没有完成，重新登录后回到原页面。
- **错误消息脱敏**：
  - 底层文件系统错误仅展示错误原因，并将数据目录路径替换为“数据目录”，不泄露宿主机目录结构。

### 2.1 二次验证与信任设备

- **二次验证默认关闭**。在「安全」页输入当前口令后扫描二维码或手动输入密钥（TOTP，SHA-1、6 位、30 秒），输入一次正确验证码才启用；同一验证码不能重复使用。服务器时间须准确。
- 启用时生成 **10 个一次性备用码**，只显示一次，服务器只保存哈希。
- **信任此设备**（默认不勾选）：30 天内该浏览器只需输入口令。「安全」页可查看和删除，最多 20 个。修改口令、关闭二次验证或本机重置后全部失效。删除信任设备或关闭二次验证时，其他浏览器上已登录的管理页会一并退出。
- 验证器丢失且没有备用码时，在服务器本机执行 `cloudyd -dir <DataDir> -reset-admin-2fa`。
- TOTP 密钥和信任记录保存在 `<DataDir>/admin-auth.json`（仅服务账号可读），**不在数据库快照中**；迁移到新目录后需重新绑定。文件损坏时拒绝登录，用上述命令修复。

### 2.2 公网开放管理后台（可选）

管理后台**可以放公网**。必须使用 HTTPS（非回环监听缺少证书即拒绝启动）。建议开启二次验证并使用强口令；这是建议，不是强制。监听公网或来访者为公网地址且未开二次验证时，后台顶部显示一条可关闭的提醒。

风险：登录页对所有人可见；按地址锁定不能阻止大量不同地址的尝试；多位访客共用一个来访地址时会互相锁定；管理员账号可撤销设备、禁用成员和上传音源包；未对连接数做限制。不需要远程管理时保持回环监听更稳妥。

步骤：

1. 域名解析到服务器公网 IP，防火墙和路由器放行所选 TCP 端口（示例 `19764`；Linux 监听 1024 以下端口需额外授权）。
2. 准备受信任的证书链与私钥 PEM；续期后重启服务。
3. 启动时加上 `-admin-listen 0.0.0.0:19764 -admin-cert <证书链> -admin-key <私钥> -admin-password-file <口令文件>`（或对应的 `CLOUDYD_ADMIN_*` 环境变量）。
4. 打开 `https://<域名>:19764/admin`，在「安全」页开启二次验证。

Windows 的完整命令见 [Windows 部署指南](../deployment/windows.md#41-可选让网页管理后台可从公网访问)。

### 2.3 仅限本机或隧道访问的部署方式

不开放公网时可按以下方式使用：

> - **本机 / Linux 原生 / Docker `network_mode: host`**：仅监听 `127.0.0.1:19764`，需要管理时通过 SSH 端口转发（`ssh -L 19764:127.0.0.1:19764 user@host`）在本机浏览器访问 `http://127.0.0.1:19764/admin`。
> - **Docker / NAS 默认 Bridge 网络（推荐）**：容器内 `127.0.0.1:19764` 与宿主机回环隔离，无法通过端口映射直达；须在宿主机准备 `admin.pass` 与自签/内网 CA 证书（SAN 含 `127.0.0.1`/`localhost`，属主 `10001:10001`，权限 `0400`/`0444`，只读挂载至 `/run/secrets/`），设置 `CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764`、`CLOUDYD_ADMIN_CERT`、`CLOUDYD_ADMIN_KEY`、`CLOUDYD_ADMIN_PASSWORD_FILE`，端口仅绑定 `127.0.0.1:19764:19764`，再经 SSH 隧道在电脑浏览器访问 `https://127.0.0.1:19764/admin`（详见 [Docker 部署指南](../deployment/docker.md#4-容器内安全启用-web-管理页重要避免桥接回环陷阱) 与 [NAS 部署指南](../deployment/nas.md#7-安全访问-web-管理入口)）。

---

## 3. 主要功能、导航分区与路由一览

桌面端为左侧栏，手机端为固定底栏（概览、成员、审批、音源、备份、安全；默认策略与退出登录从概览底部进入）。桌面端侧栏可收起为图标栏再展开，选择存在 `cloudy_admin_rail` 偏好 cookie（`HttpOnly`、`SameSite=Strict`、路径 `/admin`，保存一年，退出登录后仍保留），由服务端按它渲染；切换是 `POST /admin/sidebar`，同样经过会话、来源与 CSRF 校验。各分区是独立页面：

1. **概览**（`/admin`）：成员数、在线设备、同步数据量、上次备份、待处理审批（可直接处理）与服务信息（版本、协议、磁盘、内存与 CPU 时间、运行时长）；
2. **成员**（`/admin/members`）：桌面端为「列表 + 详情」两栏，手机端为列表进详情。邀请成员、只创建账号、按昵称、名称或登录名搜索（手机端同样可用，最多显示 100 位）、添加与移除设备、存储上限与个人空间备份、设备上限与审批策略、重置密码、停用与恢复；
3. **审批**（`/admin/approvals`，导航上带待审数量）：处理新设备授权（`device_auth`）与设备上限提升（`quota_increase`）申请；
4. **默认策略**（`/admin/defaults`）：新成员的默认设备上限、审批方式、自行移除旧设备与设密码开关（公开注册强制关闭，修改只影响后续新成员）；
5. **音源**（`/admin/sources`）：上传与移除已签名声明式共享音源包（`.cloudysource`）；
6. **备份**（`/admin/backups`）：在线热备份、分页查看与校验历史快照；
7. **安全**（`/admin/security`）：二次验证、备用码、信任设备与登录记录。

邀请码、确认框、校验结果和错误提示都叠加在发起操作的页面上。页面版式组件集中在 `adminlayout.go`（外壳 `adminShell`、居中卡片 `adminSoloPage`、弹窗 `adminDialog`、轻提示 `adminToast`、表单 `adminPostForm` / `adminAction`），样式在 `adminweb.html`。

| 路由 | 方法 | 功能说明 |
| --- | --- | --- |
| `/` | `GET` | 已登录态自动 `303` 重定向至 `/admin`；未登录态返回 `401` 登录页。 |
| `/admin` | `GET` | 概览。 |
| `/admin/members`、`/admin/members/<成员 ID>` | `GET` | 成员列表与单个成员详情。 |
| `/admin/approvals`、`/admin/defaults`、`/admin/sources`、`/admin/backups` | `GET` | 审批、默认策略、共享音源、备份快照页面。 |
| `/admin/sidebar` | `POST` | 收起或展开桌面侧栏（`rail=1` 收起）。 |
| `/admin/search` | `POST` / `GET` | `POST` 提交搜索词（路由禁止查询串，词保存在会话中）后 `303` 到同一地址的 `GET` 结果页。 |
| `/admin/login` / `/admin/logout` | `POST` | 管理员登录与登出（清除会话并作废 Cookie）。 |
| `/admin/security` | `GET` | 「安全」页：二次验证、信任设备、登录记录。 |
| `/admin/security/totp/begin`、`confirm`、`disable` | `POST` | 开始绑定（需口令）、验证并启用、关闭（需口令和验证码或备用码）。 |
| `/admin/security/trusted/delete`、`clear` | `POST` | 删除单个或全部信任设备。 |
| `/admin/security/warning/dismiss` | `POST` | 关闭公网未开二次验证提醒。 |
| `/admin/status` | `GET` | 返回服务端运行状态与指标摘要（JSON）。 |
| `/admin/members/<成员 ID>/disable`、`/admin/members/<成员 ID>/remove/<设备指纹>`、`/admin/sources/<包 ID>/remove` | `GET` | 停用成员、移除设备、移除音源包的确认页。 |
| `/admin/review` | `POST` | 上述确认页的旧入口，仍可用。 |
| `/admin/users/<页码>` | `GET` | **成员列表分页**（每页 **20** 名，纯路径分页，无查询串），不展示歌单与曲目内容。 |
| `/admin/users` | `POST` | 创建新成员账号（1～48 字）。 |
| `/admin/invite-member` | `POST` | 生成家庭新成员邀请（支持预设昵称、设备上限、`password`/`pairOnly` 加入方式与审批模式，输出一次性 `#register-` 邀请链接、6 位短期邀请码与二维码，5 分钟有效）。 |
| `/admin/register-invite` | `POST` | 生成新用户一次性注册邀请链接（`#register-`）与二维码（5 分钟有效，兼容入口）。 |
| `/admin/delete-member` | `POST` | 仅普通成员，提交成员 ID 和当前昵称确认。删除该成员授权及云端数据，保留历史备份。 |
| `/admin/invite` | `POST` | 为指定启用用户生成一次性设备配对链接、6 位配对码与二维码（5 分钟有效）。 |
| `/admin/user-policy` | `POST` | 按成员保存设备上限（`0` 不限～`1000`，调低上限保留现有设备且阻止新增授权）、新设备审批方式（`device`/`admin`/`self`）、允许自行移除旧设备与允许设置/补设登录密码开关。 |
| `/admin/defaults` | `POST` | 保存新成员全局默认策略（强制关闭公开注册，配置默认设备上限、默认审批方式、默认自助移除与默认允许设密码；仅影响后续新成员）。 |
| `/admin/approval/approve` | `POST` | 批准指定待处理审批请求（`device_auth` 新设备授权或 `quota_increase` 设备上限提升）。 |
| `/admin/approval/reject` | `POST` | 拒绝指定待处理审批请求。 |
| `/admin/reset-password` | `POST` | 为指定启用成员签发一次性密码重置码（`RST-XXXXXX`）、一次性重置链接（`#reset-<token>`）与二维码（15 分钟有效，仅内存保存，单次使用）。 |
| `/admin/disable` / `/admin/enable` | `POST` | 禁用（需先确认）或恢复启用普通成员。 |
| `/admin/revoke` | `POST` | 撤销指定 64 位指纹设备的授权（需先确认）。 |
| `/admin/quota` | `POST` | 更新指定用户的存储空间上限（MB，支持非负值及最多 6 位小数，`0` 表示不限制）。 |
| `/admin/space` | `POST` | 为指定用户生成并校验独立的个人空间备份（`space-*.sqlite`）。 |
| `/admin/packages/upload` | `POST` | 上传已签名声明式音源包（`.cloudysource`，大小上限 **1 MiB**），页面仅展示包元数据（包 ID、版本、来源与权限声明等）。 |
| `/admin/packages/delete` | `POST` | 移除指定共享音源包（需先确认）。 |
| `/admin/backup` | `POST` | 立即触发一次全库热备份并应用当前保留策略。 |
| `/admin/backups/<页码>` | `GET` | **备份快照分页**（每页 **10** 份，仅列出常规 `backup-*.sqlite`，不列出个人空间导出、恢复前副本或符号链接）。 |
| `/admin/verify` | `POST` | 对指定全库快照执行 `VerifyBackup` 完整性与曲库归属校验。 |

> **关于恢复操作**：出于安全考虑，Web 管理页**不提供在线一键恢复覆盖数据库**功能。需要恢复快照时，请先停止服务，再通过 Windows 桌面管理端或命令行 `cloudyd -dir <DataDir> -restore <backup.sqlite>` 预览并确认恢复。

---

## 4. 桌面端与移动端浏览器适配

- 跟随系统切换亮色/暗色；宽度 860px 以下改为底栏与底部抽屉式弹窗。
- 2026-12-24 改版后在 Linux 无头 Chromium（Noto 字体）中按 `1280x800`、`390x844`、`360x740` 检查过各页面，无横向溢出、无 CSP 报错。Safari、Firefox、Windows 字体与真机触控尚未验证。

## 5. 邀请链接说明页

邀请链接与重置链接（`<BaseURL>#…`）是给播放器粘贴用的。用浏览器打开时，**同步端口**（不是管理端口）的 `GET /` 返回一页固定的说明：打开 Cloudy，把地址栏链接粘贴到邀请或重置密码的位置；没有安装时先安装，链接过期时找管理员重新生成。

- 令牌位于 `#` 之后，浏览器不会发送给服务器；页面无脚本，也读不到它。页面内容对所有访问者相同。
- 只有不带查询串的 `GET /` 会得到该页面，同步端口的其他请求行为不变。Tunnel 模式的网关同样只额外放行这一个请求。
- 仓库与管理器里的 Nginx / Caddy 反向代理模板只额外放行这一个请求。按旧模板部署的实例需更新配置，否则浏览器打开链接仍是 `404`。
