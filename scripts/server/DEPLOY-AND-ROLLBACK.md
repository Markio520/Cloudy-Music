# Cloudy Music Windows 私人云服务器部署与回滚指南

适用版本：`cloudyd` 1.1.0（兼容客户端 >= 1.0.0，`v1` 协议向后兼容）
目标环境：Windows Server / Windows 10+（低内存预算：新增进程合计峰值 <= 100 MB）

> **在线低内存管理建议**：服务运行期间执行热备份或管理命令时，请优先使用 `manage-server.ps1 -Action backup`（直连本机 `control.json`，单进程峰值约 50–60 MB）或超轻量在线控制命令行 `cloudyd-ctl.exe -dir <数据目录> -backup`（服务端 + `cloudyd-ctl` 合计私有提交约 68 MB，远低于 100 MB 上限），或启用服务端内置 `-backup-interval 12h` 定时热备份。服务停止后的离线维护继续使用 `cloudyd.exe -dir <数据目录> -backup`、`-verify-backup`、`-restore`。

## 1. 部署前检查（Preflight）

在服务器目录解压本部署包后，先运行预检（不注册服务、不改防火墙、不写入数据）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\manage-server.ps1 -Action preflight -Listen 127.0.0.1:19763
```

核对以下事项：
- `127.0.0.1:19763` 未被其他程序占用（若占用，改用 `-Listen 127.0.0.1:<空闲端口>`）。
- 仅监听回环地址 `127.0.0.1`，切勿直接对公网放行 `19763` 端口。
- 若需在 2 核 2 GB 服务器上进一步收敛调度与内存，可在启动环境变量中设置 `GOMAXPROCS=2`（默认 `-mem-limit 56` 已内置 `GOGC=25`）。

## 2. 启动与日常管理

```powershell
# 启动私人云服务器（含每 12 小时自动备份、保留最近 7 份、logs/ 脱敏轮转日志）
powershell -NoProfile -ExecutionPolicy Bypass -File .\manage-server.ps1 -Action start -PublicBase https://music-sync.example.com

# 生成 5 分钟单次配对邀请（写入 DataDir\invite.txt，切勿截图或泄露给他人）
.\cloudyd.exe -dir "$env:LOCALAPPDATA\Cloudy Music Server" -listen 127.0.0.1:19763 -base https://music-sync.example.com -invite

# 查看状态与已授权设备指纹
powershell -NoProfile -ExecutionPolicy Bypass -File .\manage-server.ps1 -Action status
.\cloudyd.exe -dir "$env:LOCALAPPDATA\Cloudy Music Server" -devices

# 撤销指定设备（传入 64 位设备散列）
.\cloudyd.exe -dir "$env:LOCALAPPDATA\Cloudy Music Server" -revoke <64位设备散列>
```

> 可选本机管理页默认关闭。仅在需要本机浏览器管理时显式追加 `-admin-listen 127.0.0.1:19764`，口令将写入 `<DataDir>\admin-secret.txt`（仅限本机访问，切勿反代到公网）。

## 3. 与现有网站共存（HTTPS 反向代理）

请参考 `reverse-proxy/Caddyfile.example` 或 `reverse-proxy/nginx.conf.example`：
- 只转发 `/v1/pair`、`/v1/sync`、`/v1/packages`、`/v1/capabilities`、`/v1/order`、`/v1/extras`；
- 保留 `POST` 与 `Authorization` 请求头；
- 禁止在访问日志中记录 `Authorization`、请求体或配对邀请链接；
- 若挂在子路径下（如 `/cloudy`），反代转发前务必剥离前缀，并在启动时把 `-PublicBase` 设为 `https://music-sync.example.com/cloudy`。

## 4. 备份校验、服务端升级与回滚

1. **升级前备份与校验**：
   ```powershell
   powershell -NoProfile -ExecutionPolicy Bypass -File .\manage-server.ps1 -Action backup
   .\cloudyd.exe -verify-backup "<DataDir>\backup-xxxxxxxx.sqlite"
   ```
2. **停机替换可执行文件**：
   - 先运行 `.\manage-server.ps1 -Action stop` 停止旧进程；
   - 保留旧版 `cloudyd.exe` 为 `cloudyd.exe.bak`；
   - 替换为新版 `cloudyd.exe` 后执行 `-Action start` 与 `-Action status`。
3. **版本回滚与数据恢复**：
   - 若新版出现异常，先停止 `cloudyd.exe`；
   - 用 `cloudyd.exe.bak` 覆盖回旧版二进制；
   - 如需回退数据库快照，**先执行恢复预览，再确认恢复**（确认后会自动先为当前库创建 `pre-restore-*.sqlite` 保护备份）：
     ```powershell
     .\cloudyd.exe -dir "$env:LOCALAPPDATA\Cloudy Music Server" -restore "<备份文件路径>"
     .\cloudyd.exe -dir "$env:LOCALAPPDATA\Cloudy Music Server" -restore "<备份文件路径>" -confirm
     ```
   - 注意：若服务端回退到早于某台客户端游标的快照，新版/旧版客户端在同步时均会检测到版本不匹配并保护本地库不被损坏（提示重新绑定或切换库）。
4. **v1 协议兼容**：`cloudyd` 1.1.0 完全兼容第四轮 `a75e82f` 客户端的 `/v1/pair`、`/v1/sync`、`/v1/packages`；旧客户端不请求 `/v1/order` 与 `/v1/extras`，不会收到不认识的变更类型。
