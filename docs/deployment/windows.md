# Windows 独立部署指南

本文档面向普通用户与自托管管理员，说明如何在 Windows 上通过 Cloudy Music 一键启用或独立运行 `Cloudy Server.exe`、完成首次配置向导预检、导出独立 ZIP 部署包、配置开机自启与 HTTPS 反向代理，以及安全升级与回退。

> **验证状态说明**：Windows 桌面独立部署（`Cloudy Server.exe` + `cloudyd.exe` + `cloudyd-ctl.exe`）、首次向导预检、单机隔离联调、回环 HTTPS 预演与 Web 管理后台均**已实现并通过自动化测试及 Windows 本机联调验证**；双物理机跨公网实机联调待后续实机环境完成。

---

## 1. 面向普通用户的一键创建与首次配置

### 1.1 启动入口

你有两种方式在 Windows 上启动私人云服务端：

1. **在 Cloudy Music 播放器内一键进入**：打开播放器 → 进入「私人云与同步」相关入口，即可直接引导创建本机私人云或启动随附的 `Cloudy Server.exe`。
2. **直接运行独立包**：解压完整的 Windows Cloudy Server 部署包（内含 `Cloudy Server.exe`、`cloudyd.exe`、`cloudyd-ctl.exe`、`README.txt`、`LICENSE`、`SHA256SUMS.txt`），双击 `Cloudy Server.exe`。

> **完整性保护**：`Cloudy Server.exe` 在启动服务端和导出独立包前，会通过 `internal/serverbundle` 锁定程序目录并逐一核对 5 个核心文件与 `SHA256SUMS.txt` 的 SHA-256 摘要，防止缺失或篡改。

### 1.2 首次配置向导（3 步预检）

首次在空数据目录启动 `Cloudy Server.exe` 时，会进入三步首次配置向导（`setup_windows.go`）：

1. **第一步：选择保存位置与自动预检**
   - 选择独立的数据目录（建议放在程序安装目录以外、有读写权限的非系统目录，如 `D:\CloudyServerData`）。
   - 点击「下一步」时，程序自动执行**目录可写性与磁盘空间预检**：
     - 校验目标目录是否可创建/写入文件，且不在安装目录内；
     - 校验所在分区剩余空间，若可用空间**低于 100 MB**会弹出明确告警，提醒清理空间或更换目录；
     - 若检测到目录中存在旧版单用户 `server.sqlite`（v0），会先以只读方式生成迁移预览，避免误覆盖已有数据。
   - 默认勾选「每天自动备份」（24 小时热备份）。
2. **第二步：连接与备份选项（可选）**
   - 可选修改本机同步端口（默认 `19763`，仅监听 `127.0.0.1`）、备份保留份数（默认 `7`）、以及是否设置网页管理密码（留空则不开启 Web 管理页）。
   - 向导会自动预检目标端口是否被占用。
3. **第三步：确认并启动**
   - 核对数据目录与启动参数，确认启动后即可在概览页查看服务状态、生成一次性配对链接或二维码。手机扫码需要开启[局域网访问](#3-局域网访问)或配置[外部 HTTPS 地址](#4-跨网络访问配置-https-反向代理)，否则只能在本机使用。

---

## 2. 导出独立部署 ZIP 与开机自启

- **导出独立 ZIP**：在 `Cloudy Server.exe` 的部署界面可将当前经 `SHA256SUMS.txt` 校验通过的 6 个白名单文件（`Cloudy Server.exe`、`cloudyd.exe`、`cloudyd-ctl.exe`、`README.txt`、`LICENSE`、`SHA256SUMS.txt`）一键打包导出为独立 ZIP，方便拷贝到另一台长期开机的 Windows 主机上离线运行。
- **开机自启与托盘驻留**：`Cloudy Server.exe` 支持最小化至 Windows 系统托盘后台运行；若需开机自动启动，可在图形界面开启对应选项或使用 Windows 任务计划程序在登录时以低权限账号启动，避免使用管理员权限常驻。
- **先限制数据目录的权限**：C 盘根目录下新建的目录，默认允许本机其他账号读写，而数据目录里有数据库、备份和管理令牌。使用 `C:\CloudyData` 这类位置时，在首次启动前执行：
  ```powershell
  New-Item -ItemType Directory -Force C:\CloudyData | Out-Null
  icacls C:\CloudyData /inheritance:r /grant:r "$($env:USERNAME):(OI)(CI)F" "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F"
  ```
  三项依次是运行服务的账号、系统账号和管理员组。`manage-server.ps1` 新建目录时会自动这样设置；已有的目录需手动执行一次，并在末尾加 `/T`。
- **纯命令行无头运行**：若在 Windows 服务器上以无头方式运行，可参考 [Windows HTTPS 部署与回滚手册](../../scripts/server/DEPLOY-AND-ROLLBACK.md) 与 `scripts/server/manage-server.ps1`：
  ```powershell
  .\manage-server.ps1 -Action preflight -Listen 127.0.0.1:19763 -DataDir C:\CloudyData
  .\cloudyd.exe -dir C:\CloudyData -listen 127.0.0.1:19763 -base https://music.example.com -backup-interval 24h -backup-keep 7
  ```

---

## 3. 局域网访问

手机和电脑在同一网络时，不需要域名和反向代理：

1. 在 `Cloudy Server.exe` →「部署」→「访问入口」打开「局域网访问」（默认关闭）。Windows 会弹出管理员授权，用于添加防火墙规则；取消授权则保持关闭。服务运行中切换会自动重启，网页管理密码需重新填写。
2. 规则名为 `Cloudy Server LAN`，只放行同目录的 `cloudyd.exe`（TCP 与 UDP），限「专用」网络、本地子网。当前网络被 Windows 标为「公用」时手机连不上，请在系统设置中改为「专用」。关闭开关时删除规则；移动程序目录后请关闭再打开一次。
3. 「网卡」默认取有默认网关的有线或无线物理网卡，虚拟网卡和 VPN 不列出。所选网卡没有私有 IPv4 地址时不生成邀请。
4. 生成的邀请链接和二维码形如 `https://192.168.1.5:19763/pin/<证书指纹>#<配对码>`。手机 App 和电脑端只接受指纹一致的证书。局域网模式不提供六位配对码：手输的地址不带指纹。
5. 电脑的局域网地址变化后，客户端在本地网络广播查找（UDP，端口同同步端口），只凭证书指纹认回；查找不到时提示重新扫码。端口改动后需要重新扫码。

同步端口开启局域网访问后监听 `0.0.0.0`：局域网连接只走 HTTPS，本机仍可用 `http://127.0.0.1`（反向代理配置不变）；来自公网地址的连接直接断开。开启期间邀请一律使用局域网地址，即使同时填写了外部地址。

证书和私钥保存在数据目录的 `lan-identity.pem`，仅当前账户、系统和管理员组可读，不含在数据库备份里。换数据目录或删除该文件后指纹改变，已连接的设备需要重新扫码。

命令行运行时用 `-lan`（环境变量 `CLOUDYD_LAN`），可加 `-lan-interface 以太网`（`CLOUDYD_LAN_INTERFACE`）；此时防火墙规则需自行添加。`-lan` 不能与 `-tunnel` 同用。Docker 容器内没有物理网卡，请继续使用反向代理。

---

## 4. 跨网络访问：配置 HTTPS 反向代理

默认配置下，`cloudyd.exe` 仅监听 `127.0.0.1:19763`，仅供本机使用。要让不在同一网络的设备同步，需在前端配置 HTTPS 反向代理：

1. 在 `Cloudy Server.exe` →「部署」页面填写你的外部 HTTPS 根地址（例如 `https://music.example.com`，不含路径、查询串或账号信息），保存并重启服务。
2. 在同机部署 **Caddy** 或 **Nginx**（图形界面内置一键复制模板，仓库模板见 `scripts/server/reverse-proxy/Caddyfile.example` 与 `nginx.conf.example`），**仅将 14 个客户端业务接口（`POST /v1/login`、`/v1/register`、`/v1/account`、`/v1/account-recovery`、`/v1/my-devices`、`/v1/pair`、`/v1/capabilities`、`/v1/packages`、`/v1/package-info`、`/v1/bridge`、`/v1/profile`、`/v1/extras`、`/v1/order`、`/v1/sync`，其中 `/v1/login`、`/v1/register`、`/v1/account`、`/v1/account-recovery` 请求体上限为 4096 B）转发至 `127.0.0.1:19763`**。邀请链接说明页另需且仅需放行根路径的 `GET /`（不带查询串；仓库与管理器模板已包含）。
   登录失败按来访地址计数，需要服务端信任这个代理，否则知道用户名的陌生人可以把该账号锁住 5 分钟。命令行启动时加 `-trusted-proxies 127.0.0.1`；用 `Cloudy Server.exe` 启动时，可在「外网与部署 → 可信代理」（或概览停止状态 / 首次配置「更多选项」）中填写 `127.0.0.1` 并保存/重启服务（对应 `manager.json` 中的 `TrustedProxies` 字段）。以前复制过 Nginx 模板的，请重新复制（新增了 `X-Forwarded-For` 一行）。详见[来访地址说明](../server/user-and-device.md#51-来访地址从哪里来)。
3. 若使用可信桥接组件分发（`/v1/bridge`，响应约 12 MB），反向代理读取超时应不低于 **120 秒**。
4. **入口边界**：同步端口的反向代理**不转发 `/healthz`、`/admin`、`/control`**，回环同步端口与本机控制通道不直接映射到公网。网页管理后台可以单独放到公网，见下节。详细核对项见 [Windows HTTPS 验收检查表](../../scripts/server/WINDOWS-HTTPS.md)。

### 4.1 可选：让网页管理后台可从公网访问

网页管理后台**可以放公网**。它由 `cloudyd.exe` 自己提供 HTTPS，不经过同步端口的反向代理。建议同时开启二次验证并使用强口令；这是建议，不是强制。

> 图形管理器 `Cloudy Server.exe` 启动的网页管理固定只监听 `127.0.0.1:19764`。要对外开放，需按下面的步骤用命令行启动（先在图形界面停止服务，并关闭它的开机启动，避免下次登录时以回环方式启动）。

1. **域名**：给管理后台准备一个域名（如 `admin.example.com`），DNS 记录指向本机公网 IP；路由器和云防火墙放行并转发 TCP `19764`。
2. **证书**：准备受信任 CA 签发、SAN 包含该域名的证书链与私钥 PEM 文件（如 win-acme 的 PEM 导出）。证书只在启动时读取，**续期后须重启服务**。
3. **口令文件**（UTF-8 无 BOM；建议至少 12 个字符，并限制文件访问权限）：
   ```powershell
   [IO.File]::WriteAllText('C:\CloudyData\admin.pass', (Read-Host '管理口令'))
   icacls C:\CloudyData\admin.pass /inheritance:r /grant:r "$($env:USERNAME):(R,W)"
   ```
4. **防火墙**（管理员 PowerShell）：
   ```powershell
   New-NetFirewallRule -DisplayName 'Cloudy Server Admin' -Direction Inbound -Protocol TCP -LocalPort 19764 -Action Allow
   ```
5. **启动**（监听地址 `0.0.0.0:19764` 表示所有网卡；非回环地址缺少证书或私钥会拒绝启动）：
   ```powershell
   .\cloudyd.exe -dir C:\CloudyData -listen 127.0.0.1:19763 -base https://music.example.com -backup-interval 24h -backup-keep 7 -admin-listen 0.0.0.0:19764 -admin-cert C:\certs\fullchain.pem -admin-key C:\certs\privkey.pem -admin-password-file C:\CloudyData\admin.pass
   ```
   或用管理脚本后台运行：
   ```powershell
   .\manage-server.ps1 -Action start -DataDir C:\CloudyData -PublicBase https://music.example.com -AdminListen 0.0.0.0:19764 -AdminCert C:\certs\fullchain.pem -AdminKey C:\certs\privkey.pem -AdminPasswordFile C:\CloudyData\admin.pass
   ```
   需要开机启动时，在管理员 PowerShell 用同样的参数注册计划任务。任务以当前账号、普通权限运行，不需要登录，也不保存密码：
   ```powershell
   .\manage-server.ps1 -Action install-autostart -DataDir C:\CloudyData -PublicBase https://music.example.com -AdminListen 0.0.0.0:19764 -AdminCert C:\certs\fullchain.pem -AdminKey C:\certs\privkey.pem -AdminPasswordFile C:\CloudyData\admin.pass
   ```
   旧版文档让用户设置过系统级的 `CLOUDYD_ADMIN_*` 环境变量，请删除：它们会影响这台机器上所有方式启动的 `cloudyd`。更新前注册过计划任务的，也请重新执行一次上面的命令。
6. **访问**：打开 `https://admin.example.com:19764/admin`，登录后在「安全」页绑定验证器并保存备用码。
7. **验证器丢失**：在服务器本机执行 `.\cloudyd.exe -dir C:\CloudyData -reset-admin-2fa`（服务运行中或停止时都可以）。只是输错太多被锁定时，执行 `.\cloudyd.exe -dir C:\CloudyData -unlock-admin`，不会关闭二次验证。

风险与保护范围见 [Web 管理后台说明](../server/web-admin.md#22-公网开放管理后台可选)。

---

## 5. 升级与安全回退

### 5.1 标准升级步骤

1. **在线热备份**：在 `Cloudy Server.exe` 点击立即备份，或执行：
   ```powershell
   $snap = .\cloudyd-ctl.exe -dir C:\CloudyData -backup -backup-keep 7
   ```
2. **停止服务**：在界面点击「停止服务」，或执行 `.\cloudyd-ctl.exe -dir C:\CloudyData -stop` 并等待进程完全退出。
3. **校验备份**：`.\cloudyd.exe -verify-backup $snap` 确认返回 `integrity=ok`。
4. **保留旧版并替换程序**：将旧版程序目录备份一份，再解压新版部署包并核对 `SHA256SUMS.txt`；数据目录（`server.sqlite`、`packages/`、`bridge/`）保持原位不动。
5. **重启并验证**：启动新版服务，核对 `cloudyd-ctl.exe -dir C:\CloudyData -status` 与客户端同步状态。

### 5.2 版本回退与数据恢复

- **仅回退程序（无数据损坏）**：停服后切回保留的旧版二进制文件，以原数据目录启动即可。曾经恢复过备份（数据目录里有 `restore-guard-*.json`）时，先看[退回旧版的限制](../server/backup-and-restore.md#35-恢复过备份后不要随意退回旧版程序)。
- **回退数据库快照**：保持停服状态，先预览再确认：
  ```powershell
  .\cloudyd.exe -dir C:\CloudyData -restore $snap
  # 核对库标识、修订号、设备数无误后再执行确认：
  .\cloudyd.exe -dir C:\CloudyData -restore $snap -confirm
  ```
  恢复确认时会自动生成 `pre-restore-*.sqlite` 保护副本，并通过 `filterRestoredAccess` 过滤掉当前已撤销的设备与旧邀请，详见 [备份、校验与恢复指南](../server/backup-and-restore.md)。
