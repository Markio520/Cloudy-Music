# Windows 隔离验收

## 本批未提交快照的离线复核

`polish-20261227-112042` 的候选位于 `build/release/polish-20261227-112042-r8/windows-x64/`。主仓基线为 `ea3d92d`，包含本地未提交修改。`Evidence/source-inputs.sha256` 保存快照输入，`revision.txt` 和 `build-info.json` 标记 `working-tree-snapshot`。核对 26 个载荷、内外两份 Server 清单、两份 ZIP 和安装器解包内容。只检查安装器字节。复核流程保留正式升级门槛。见[综合交接](polish-20261227.md)。

~~~powershell
$batch = "local-$(Get-Date -Format yyyyMMdd-HHmmss)"
$dest = "build/release/$batch/windows"
$sevenZip = (Get-Command 7z.exe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
pwsh -NoProfile -File scripts/windows-candidate.ps1 -Batch $batch -AllowWorkingTreeSnapshot -Output $dest -SevenZip $sevenZip
if ($LASTEXITCODE) { throw '保留当前批次并检查构建日志' }
go run ./scripts/buildproof -verify-candidate $dest -sevenzip $sevenZip
if ($LASTEXITCODE) { throw '保留现场并检查归档' }
pwsh -NoProfile -File scripts/acceptance/candidate.ps1 -Batch $batch -Candidate $dest -SevenZip $sevenZip -InventoryOnly
~~~

验包进程必须保留 `-InventoryOnly`，去掉后会运行实包。测试器使用的网络、音频和凭据替身仅用于隔离测试，所有构建和普通静态检查均使用原始模块。以下保留原有干净提交与实包验收流程。

## 构建与来源核对

从干净的 Git 检出执行。使用临时输出目录，保留已有候选及证据。构建脚本在子进程中隔离 Go 工作区、编译覆盖和签名环境。

```powershell
$dest = "build/windows-candidate/check-$([guid]::NewGuid())"
pwsh -NoProfile -File scripts/windows-candidate.ps1 -Output $dest
if ($LASTEXITCODE -ne 0) { throw '构建失败，保留现场并检查日志' }
$sevenZip = (Get-Command 7z.exe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
pwsh -NoProfile -File scripts/acceptance/candidate.ps1 -Candidate $dest -SevenZip $sevenZip -InventoryOnly
```

- 构建读取 HEAD 的归档和 `.go-version`，编译前逐项比对输入，打包后仅允许增加六份 Server 文件。Go 会从外层 Git 检出获取修订信息，脏工作树或期间切换分支可能导致失败。建议另建干净的独立工作树。
- `Evidence/build-info.json` 保存归档与程序 SHA-256、Go 版本、提交、构建选项、许可文件摘要和实际链接模块。检查替换后的依赖是否有 go.sum 和对应版本的署名。控制工具目前只有标准库和项目内代码。服务端独立 LICENSE 同时保留 AGPL 与第三方声明。
- `Evidence/packaging.json` 记录应用版本、NSIS 版本、编译器摘要和 Windows 可执行文件签名状态。版本随源码固定，安装器编译器按 MyGo 的查找顺序确认。工作流仅手动触发，升级演练使用一次性签名身份。摘要能核对本地文件的一致性，不能证明外部发布者的身份。
- 仅在顶层 SHA256SUMS.txt 出现且核验通过后使用候选。两份 Server 内部清单须各列五个不同文件，两个 ZIP 对应的六个 Server 成员逐项核对。实际安装、覆盖、卸载另见[隔离沙盒指南](../../scripts/acceptance/sandbox/README.md)。

## 复验本机 Windows 候选包

以下命令只用于自己从可信源码构建的候选。请从主仓库根目录执行，传入本机 7-Zip 命令行工具的实际路径。建议使用独立的 PowerShell 进程。验收前请先等待候选构建和摘要生成结束。

```powershell
$sevenZip = (Get-Command 7z.exe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
pwsh -NoProfile -File scripts/acceptance/candidate.ps1 -SevenZip $sevenZip -InventoryOnly
pwsh -NoProfile -File scripts/acceptance/experience.ps1 -SevenZip $sevenZip -Continuous
```

第一条验收命令只核对清单、压缩包和安装包解出的内容，不执行安装器。第二条先做同样校验，再开启使用临时配置的隐藏静音播放器和临时回环服务。各测试分别核对实际 PASS 行，跳过不算通过。输出写入候选目录下 Tests/experience-随机编号，包括本次程序摘要、日志及窗口截图。可另传 `-Candidate` 指定其他候选目录。

- 首次导入测试用本地回环 HTTP 夹具，检查权限预览、确认前后的请求、手动开关、输入搜索词、点击歌曲、播放状态与自然结束事件。
- 大曲库测试用 5,000 个临时 FLAC 路径，要求所在文件系统支持硬链接。可在独立验收进程内设定 `$env:CLOUDY_TEST_LIBRARY_PATHS='100000'`，使用 400 个目录、每目录 250 个路径。所有路径都来自同一个短样本，不能代表十万份不同音频和封面。重启、改名、模拟断盘和再次接入后还会连续验证两次自动刷新。
- 网关只使用临时证书和回环转发，不改系统证书或公网服务。
- 播放器的切换、搜索和内存单独计量。可选的 `-Continuous` 增加约五分半钟，验证 32 条不同的静音 WAV 顺序自然结束。
- 测试端每 200 ms 轮询状态，另用独立协程每 200 ms 读取进程内存。以收到响应的时间标记结束事件。分别检查 `queue_summary` 的 poll、memory、skipped_ticks、missing 和 max_call。旧日志里的 max_gap 同时受内存读取与状态请求影响，不能直接解释成音频中断时长。
- AAC 用例先验证本地拒绝有损文件，再在临时配置中通过回环音源播放已知码率的裸 AAC。连续三次先跳到中段再回零，每次要求观察到超过目标的实际进度，最后核对自然结束 ID。
- 同步恢复用例在确认阶段通过另一台模拟设备修改播放队列。首次确认应停留在预览，重新勾选后才恢复两首，且不自动播放。

隔离配置不注册系统媒体命令，不发布系统曲目信息，不申请独占音频，不创建托盘图标，也不安装任务切换监听。隐藏启动不会自动弹出先前开启的桌面歌词。普通启动仍需独立检查这些桌面功能。使用已编译的候选时，先核对 `Evidence/revision.txt` 与 `SHA256SUMS.txt`，不要仅依赖窗口显示的版本号。

在资源紧张或有其他长测的机器上，使用 `pwsh -NoProfile -File scripts/review/check.ps1 -Mode Full -ShardJobs 2` 限制同时启动的界面测试进程。仍划分为八个分片，运行相同用例，保持每个分片原有时限。默认最多八个进程。整包桌面截图、音源时延与进程资源测试应尽量分开运行，避免把并行负载当作日常使用性能。

实包体验脚本还以临时双设备验证分项恢复。第一次只恢复收藏，播放器重启后同步新的收藏，暂停的歌单保持不变。随后在界面中补选歌单，检查双方名称、数量及重复同步后的服务端操作总数。

完整候选验收还会用安装包解出的播放器打开随包管理器。测试子进程被放入独立的 Windows 作业对象，使用不切换到前台的专用桌面、临时用户目录和静音配置。核对窗口对应的程序路径，退出播放器后确认管理器仍在运行，再关闭管理器，检查未创建服务数据库。若只需运行该步骤，可在 PowerShell 子进程指定已经核对过的本地播放器路径。

~~~powershell
$env:CLOUDY_LAUNCH_PLAYER=(Resolve-Path 'build/windows-candidate/Player/Cloudy Music.exe').Path
go test ./scripts/acceptance -run '^TestPackagedServerLaunch$' -count=1 -v -timeout 3m
~~~

此项只覆盖「打开 Cloudy Server」，不点击操作系统文件保存对话框。「导出独立服务端」另由 TestInstalledServerExport 调用实际导出函数，在临时路径解压、启动和关闭。备份用例会在临时库中损坏一个快照副本，要求校验、预览、确认全部拒绝且原库逐字节不变。脚本指定的用例全部需要明确通过，不能缺失或跳过。

完整服务端生命周期和资源验证使用不带 `-InventoryOnly` 的 candidate.ps1。它会写入 Performance/server.json，复验时要保留每轮原始文件。需要重新运行时使用独立的候选副本。完整安装、覆盖、卸载和真实用户操作另在安全的独立系统验收。

## 早期 MCP 验收记录

> 本文保留当时的测试范围和结果。后续部署、适配进展和未验收项见[进度台账](../progress.md)。

在客户端仓库根目录打开 PowerShell。需要已下载本项目和 cloudy-dev 模块依赖的 Go、Node.js，以及包含旧版 cloudy-dev 0.3.0 源码的本地 mcp 目录。路径按本机位置填写。

```powershell
$env:Path = "C:\Program Files\Go\bin;$env:Path"
go test ./internal/app -run '^TestIndependent(NetworkBoundary|CatalogSearch|AutoEffects)$' -count=1
.\scripts\acceptance\run.ps1 -Mcp 'D:\Cloudy\mcp'
```

脚本临时编译 MCP，通过 Go overlay 复用本机 Go 缓存，在新建的隔离配置中关闭动效、设定零音量。它将客户端根目录设为当前仓库，使用隐藏的 isolated 会话，结束时停止实例。无需安装 MCP 或修改旧项目。生成物仅供本地检查，位于 build/acceptance。请勿分发整个目录，其中含构建缓存、临时源码和隔离配置。

## 逐项核对

- 检查 light- 和 dark- 开头的 PNG。sources 应显示空的手动音源和音源包入口，subscribe 应显示空白订阅输入框。脚本不提交订阅地址。
- sync 应显示本地模式和备份入口。未测试真实私人云登录与多设备同步。
- about 应显示独立维护者、原项目、许可证、版本与更新选项。自动安装是自动检查开启后的子项。MCP 使用加一的开发补丁版本号，与正式打包版本有别。
- update 应显示未配置更新提示。仅在没有配置发布服务的开发版本运行本脚本。
- local.png 为静音播放时的主窗口。脚本生成 10 秒、44.1 kHz、16 位双声道无声 WAV，检查播放状态、时长、进度与音量。声音输出质量仍需手动试听。
- 网络边界测试以本机回环服务检查允许的请求路径和凭据隔离。另两项检查无在线音源时的本地检索和音效分析。上述测试不覆盖操作系统层的全部网络流量。

2026-12-16 真机验收时，隐藏窗口开启动效可能让截图停在切换中间帧。关闭动效后再检查静态画面。此流程没有覆盖动效观感、其他显卡、触屏或多显示器。

## 打包版与无界面进程复测

先运行上面的隔离脚本生成测试 WAV。再在仓库根目录运行下列命令。每项都使用临时目录和专用监听，不能用真实曲库替代临时数据。

~~~powershell
go tool mygo build -platform windows/amd64 -o build/review
go build -o build/tools/cloudyd.exe ./cmd/cloudyd
$env:CLOUDY_MUSIC_TEST_EXE = (Resolve-Path 'build/review/windows-amd64/Cloudy Music.exe').Path
$env:CLOUDY_MUSIC_TEST_SERVER = (Resolve-Path 'build/tools/cloudyd.exe').Path
try {
    go test ./scripts/acceptance ./cmd/cloudyd -count=1 -timeout 3m -v
} finally {
    Remove-Item Env:CLOUDY_MUSIC_TEST_EXE,Env:CLOUDY_MUSIC_TEST_SERVER
}
~~~

打包测试三次启动同一个隔离配置。先测本地文件，再用临时密钥签发回环服务包，关闭分发服务后验证设备搜索、重新解析、播放进度和添加收藏，最后重启确认队列和收藏。无界面测试另起服务进程，对配对、同步、管理命令、撤销和备份进行检查。签名更新另见 [隔离升级测试](../desktop/updates.md)。

## 2026 年 12 月 16 日运行记录

- Go 1.27.5，Windows amd64。gofmt、go vet、MyGo vet 通过。应用包以外的根模块测试通过。独立窗口的音源、更新、模式切换等相关测试运行五次。旧设置工具原先在结构中保留构建上下文，现仅在当前构建期间访问并在返回时释放。
- 应用包执行八分片。第一轮暴露旧托盘标签与已移除赞助墙的测试依赖。第二轮 945 项中三项仍断言旧分享域名，按现有内部路径修正后，三项分别通过五次定向测试及最终独立复核。最终修正后未再整套跑完八分片。具体跳过项依照原测试的环境开关。
- 真实窗口切换两种主题，检查关于、更新提示、音源列表、订阅面板和三种云模式，启动并停止本机服务。截图为开发构建 1.0.1-dev，每种主题七张，另有一张本地播放。未逐帧验收全套动效、玻璃组合、DPI 和多屏。
- 软件安装包已生成，未运行安装向导。隔离签名验签使用临时密钥、测试证书和启动探针，验证失败保护、差分升级、回退完整包、版本与音量设置。交付的 1.0.0 不含生产更新地址或公钥，也未作 Windows Authenticode 签名。
- 云端测试在本机回环完成，未部署公网。双曲库验证收藏和歌单合并、删除冲突、撤销及备份。移动端见 [Android 验证](../mobile/android.md)。
