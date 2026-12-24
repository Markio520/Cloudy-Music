# Cloudy Music Windows 私人云部署与回滚

适用 cloudyd 1.1.0。专项 D 已在 Windows 上运行回环 HTTPS、独立 cloudyd 和 cloudyd-ctl，未上线。专项 E 须另获授权。以下域名、端口和目录均为占位示例，正式环境应使用专用主机名的根路径。

## 1. 预检与启动

1. 先按 [专项 E 检查表](WINDOWS-HTTPS.md) 确认网络、资源、签名和备份。使用经审核的同一包内服务端与轻量控制程序，核对外部保存的摘要。两版都可能显示 1.1.0，要按提交和 SHA-256 识别。
2. 在受限目录暂存，限制数据、快照及分发目录的 ACL。以专用低权限账号运行。以下示例在服务器程序目录用 PowerShell 7 操作，数据目录示例无空格。预检脚本按同目录查找控制工具。

```powershell
$dir = 'C:\CloudyData'
$addr = '127.0.0.1:19763'
$base = 'https://music-sync.example.com'
$env:GOMAXPROCS = '2'
.\manage-server.ps1 -Action preflight -Listen $addr -DataDir $dir
```

预检只报告占用情况，还要确认没有通配地址冲突、没有程序使用同一数据库。默认 Go 软上限 10 MiB，GC 百分比 10。软上限不能约束进程总量。先关闭外部入口，再执行启动段。示例不注册服务。

```powershell
$opts = @('-dir',$dir,'-listen',$addr,'-base',$base,
          '-backup-interval','12h','-backup-keep','7','-mem-limit','10')
# 本次需配对才加下一行。常规重启不加，每次从上面重新构造参数。
$opts += '-invite'
$server = Start-Process -FilePath .\cloudyd.exe -ArgumentList $opts -PassThru -WindowStyle Hidden
$ready = $false
foreach ($i in 1..100) {
    Start-Sleep -Milliseconds 100
    if ($server.HasExited) { throw '启动失败，保持入口关闭' }
    $ctrl = Get-Content "$dir\control.json" -Raw -ErrorAction SilentlyContinue | ConvertFrom-Json
    if ($ctrl.pid -eq $server.Id -and $ctrl.addr -match '^127\.0\.0\.1:\d+$') { $ready = $true; break }
}
if (!$ready) { throw '管理通道未就绪，勿重复启动' }
.\cloudyd-ctl.exe -dir $dir -status
if ($LASTEXITCODE) { throw '状态检查失败' }
```

3. 仅通过核准的 HTTPS 网关开放业务入口。启动参数 `-invite` 生成 `invite.txt`，核对入口后通过可信私密渠道交给一台设备，五分钟内单次使用。不要打印、截图或上传。需要下一份邀请时，先按下节停服，再以同一目录和地址启动并生成新邀请。严禁对运行中的库再起一个服务。配对后核对曲库，手动确认绑定，观察自动同步。管理页保持关闭。
4. 在线只调用 `cloudyd-ctl.exe -dir $dir` 加 `-devices`、`-status`、`-backup` 或 `-revoke $deviceHash`，撤权先核对完整 64 位设备散列。命令输出限管理员在本机查看。不要用第二个 cloudyd 进程与在运行的实例并行管理。另启 PowerShell 或服务包装程序也会占用预算。

## 2. 代理、备份和停服

网关模板见 [Nginx](reverse-proxy/nginx.conf.example) 和 [Caddy](reverse-proxy/Caddyfile.example)，仅作候选。先检查独立站点、路径白名单、认证头和超时，再按检查表验证。严禁直接放行回环端口。

升级前冻结写入，停发邀请，等待未用邀请失效。在线快照后，另存 packages、bridge、`restore-guard-*.json`（如有）、当前程序和配置，保留上一版本的清单与摘要。快照含授权与私人数据，须加密异机保管。禁止归档 invite.txt、control.json、管理员口令、证书私钥及签名种子。

```powershell
$snapshot = .\cloudyd-ctl.exe -dir $dir -backup -backup-keep 7
if ($LASTEXITCODE -or !(Test-Path -LiteralPath $snapshot)) { throw '备份失败' }
# 暂停入口并等待请求结束。以下假设仍持有启动时保存的进程对象。
.\cloudyd-ctl.exe -dir $dir -stop
if ($LASTEXITCODE -or !$server.WaitForExit(60000)) { throw '停机未确认' }
.\cloudyd.exe -verify-backup $snapshot
if ($LASTEXITCODE) { throw '备份未通过完整性校验' }
```

## 3. 版本回退与数据恢复

- 停机保全现场，包括数据库及同名 WAL、SHM（如有）。无数据损坏且兼容时，先仅切换到保留的旧版程序、控制工具和网关配置。恢复原地址与目录，不发新邀请。若回退到 B4，桥接与包元数据接口不可用。先验收后再恢复流量。曾经恢复过备份（数据目录里有 `restore-guard-*.json`）时，先看[退回旧版的限制](../../docs/server/backup-and-restore.md#35-恢复过备份后不要随意退回旧版程序)。
- 确需回退数据时，保持停机，在隔离副本先验证快照摘要、库标识、设备列表、修订号和变更数。恢复前须单独批准可丢失的变更窗口。使用副本作为恢复输入，保全归档原件。

```powershell
.\cloudyd.exe -dir $dir -restore $snapshot
if ($LASTEXITCODE) { throw '恢复预览失败' }
# 在核对预览和批准后单独执行以下确认命令
# .\cloudyd.exe -dir $dir -restore $snapshot -confirm
```

- 已有库会生成 `pre-restore-*.sqlite`。校验该保护副本与恢复库，恢复同批次分发目录，核对签名及摘要。对照最新撤权记录，在重新开放入口前再次撤销快照中已失效的设备。回退可能使已消费的邀请重新有效，确保已过期。若快照早于客户端游标，保留本机备份，停止同步并调查，勿强行覆盖或清空客户端。
- 重启后两台设备检查授权、收藏、歌单及导入明细，重测撤权、签名下载和资源峰值。失败时关闭入口，停服，按保护副本和原版本恢复，复核后再开放。

## 4. 兼容范围

旧客户端仅调用原有的配对、同步与音源包接口。新客户端会使用增量能力。正式切换前用实际客户端组合复测。

## 5. 受控分发：签名音源包与可信桥接组件（专项 C）

服务器只保存并转发管理员放入的文件，不签名、不构建、不执行，也不转发歌曲音频或逐曲搜索。两个分发目录都在 `<DataDir>` 下：

- **声明式音源包**：`<DataDir>\packages\<包ID>.cloudysource`。放入后授权设备在「私人云 → 获取列表」看到包 ID、版本、来源和所需权限（`/v1/package-info`），确认后下载原始签名文件并由客户端独立验签、核对完整公钥指纹、安装为默认停用。
- **可信桥接组件**：`<DataDir>\bridge\`。放入签名清单 `cloudy-sources-bridge-<版本>-<系统>-<架构>.cloudybridge` 与按摘要命名的可执行文件 `<sha256>.exe`（清单里的 `sha256`/`size` 必须与文件逐字节一致，否则服务端不列出也不提供下载）。`/v1/bridge` 列出签名清单并按摘要流式返回可执行文件（base64，响应约 12 MB，反向代理读取超时应不低于 120 秒）。

用播放器仓库的发布工具生成与暂存（签名种子只保存在仓库外受保护目录，禁止提交或随包分发）：

```powershell
# 数据目录与第 1 节相同；密钥目录改成仓库外、仅自己可读的目录。
$dir = 'C:\CloudyData'
$keyDir = ''   # 必填，例如 'D:\CloudyKeys'
if (!$dir -or !$keyDir -or !(Test-Path -LiteralPath $keyDir)) { throw '请先填写数据目录和已存在的密钥目录' }
# 仅首次生成。已有密钥时跳过此行。
go run ./cmd/bridgepack keygen "$keyDir\bridge.seed"
go run ./cmd/bridgepack sign "$keyDir\bridge.seed" "$keyDir\manifest.json" "$keyDir\bridge.cloudybridge"
go run ./cmd/bridgepack verify "$keyDir\bridge.cloudybridge"
go run ./cmd/bridgepack stage "$keyDir\bridge.cloudybridge" .\cloudy-sources-bridge.exe "$dir\bridge"
```

客户端以构建时内置的公钥（`-ldflags "-X github.com/Markio520/Cloudy-Music/internal/app.bridgeTrustedKey=<base64 公钥>"`）验证清单签名，再核对大小、SHA-256、架构、协议与最低客户端版本；未内置公钥的构建拒绝一切组件分发。更新失败保留已安装版本，可回滚到上一版；组件下载安装后不会自动运行，仍需用户在确认框中明确启动。桥接组件停用或缺失不影响本地文件、直连 HTTP 音源与独立私人曲库。

新增端点均为追加式：旧客户端只调用原有端点，行为不变；新客户端遇到没有 `/v1/package-info` 或 `/v1/bridge` 的旧服务端会提示服务端版本过旧并回退到原有的包 ID 列表。
