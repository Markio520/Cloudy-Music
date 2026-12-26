# Windows 超大封面与内存峰值复核

2026-12-26，Windows amd64。本轮复核[开发总计划 I1](../ROADMAP.md)中的历史播放器峰值。**在没有音源桥接进程的离线实包上，连续展示、切换六张 5120 × 5120 PNG，足以让播放器工作集超过 700 MB。** 将超大图完整解码并发从两张限制到一张后，同源码预览的工作集峰值从 754.49 MB 降到 507.06 MB。包含该改动的 R2 和 R3 实包分别测得 510.88 MB 和 504.46 MB。

## 历史记录能说明什么

[进度台账](../progress.md)记录约 420 秒、3336 轮测量。播放器工作集平均 216.05 MB、峰值 674.10 MB，7 次超过 500 MB。桥接进程工作集平均 71.38 MB、峰值 72.22 MB。两进程**同刻合计**工作集峰值 745.39 MB，私有提交峰值 755.68 MB。

本机未找到台账所指的 `build/E2/sources/report.md` 及匹配这 3336 轮的原始序列，无法核对当时的队列、网络、窗口和逐次操作。历史 7 个高点的直接原因仍待核实。本轮没有启动音源桥接，表中只计播放器进程，也没有把不同时间的两项峰值相加。[第二阶段基线](phase-2-performance.md)的短音频及硬链接曲库与此次多张独立高分辨率封面的负载不同。

## Windows 候选实包

程序均为本地未发布候选。下表给出 `build/` 下的目录和 `Player/Cloudy Music.exe` 的 SHA-256 前缀。R1 是本报告对 12 月 26 日首份候选的简称。完整摘要见本机 `runs.csv` 和 `r3-runs.csv`。

| 代号 | 候选目录 | 摘要前 12 位 | 证据目录前缀 |
|---|---|---|---|
| 旧版 | `windows-candidate-20261225-v3` | `1D90A0429D27` | `old` |
| R1 | `windows-candidate-20261226-quality` | `006A5F0F9702` | `new` |
| R2 | `windows-candidate-20261226-quality-r2` | `6B4613D7F1A1` | `r2-` |
| R3 | `windows-candidate-20261226-quality-r3` | `89B1A67B245C` | `r3-` |

每格依次为 **Windows 工作集峰值 / 采样私有提交峰值**，单位 MB，按 1,000,000 字节计算。两项可能出现在不同时间。

| 正方形 PNG 边长 | 旧版 | R1 | R2 | R3 |
|---|---:|---:|---:|---:|
| 256 px | 325.04 / 367.31 | 309.33 / 361.56 | 未测 | 未测 |
| 4096 px | 548.09 / 594.02 | 581.84 / 629.97 | 441.10 / 486.67 | 未测 |
| 5120 px | 721.25 / 771.44 | 825.24 / 874.39 | 510.88 / 559.53 | 504.46 / 551.30 |

R2 对比 R1，4096 组工作集峰值下降 24.2%，私有提交峰值下降 22.7%。5120 组分别下降 38.1% 和 36.0%。R2 也包含播放切换后释放历史输出的改动，不能把整包差额全部归给单个补丁。各条件各跑一轮，百分比描述本机本次结果。

| R2 项目 | 4096 px | 5120 px |
|---|---:|---:|
| 采样点数 / 最大间隔 | 5665 / 34 ms | 5429 / 34 ms |
| 采样工作集最高阶段 | 本地列表 | 首页绘制 |
| 连续切歌期间采样工作集峰值 | 391.09 MB | 477.40 MB |
| 工作集超过 500 MB | 0 次 | 10 次，约 185 ms |
| GC 后存活堆最大值 | 93 MiB | 138 MiB |
| 约第 90 秒应用主动 GC 前 → 后 | 109 → 15 MiB | 157 → 15 MiB |
| 静置末工作集 / 私有提交 | 118.84 / 165.04 MB | 116.51 / 166.34 MB |

两轮 R2 各约 98 秒，合计 10 次切歌均进入目标曲目，状态就绪、播放进度非零，退出码均为 0。旧版和 R1 的 4096 / 5120 组分别仅约 44 / 78 秒，不能把各自末值当成等长静置对照。峰后回落说明存在可回收的暂态分配，仍不能单凭这两次短测排除长时间泄漏。桌面端不套用服务端 100 MB 的预算。

### R3 复验与旧索引兼容边界

R3 仅复验 5120 组。首轮在第 83.6 秒静置期间，宿主可用提交降到 4,287,115,264 字节，低于 4 GiB，测量器提前退出并报错，播放器正常退出。该轮的 508.31 MB 工作集峰值保留在 `r3-5120/`，未计入上表。

资源回升后重跑完整流程约 104.5 秒，采得 3547 点，最大间隔 69 ms。首页绘制时出现最高采样点，工作集有 7 点超过 500 MB，估算合计约 217 ms。切歌阶段最高采样工作集 467.71 MB，5 次均切换成功，6 首均有非零播放进度。GC 后最大存活堆 138 MiB，第 90.454 秒主动回收从 157 降至 15 MiB。静置末工作集 115.68 MB，私有提交 164.93 MB，正常退出。宿主负载和采样间隔与 R2 不同，不能据此认定两个版本之间有显著改善。

另用 R3 阶段源码和合成 WAV 验证原图恢复。此项是隔离的 Go 测试，模拟在自选封面记录已移除、旧副本已删除、曲库和下载索引尚未再次写入时中断。随后新建应用实例，重新加载原先的索引并复用未修改的音频条目。

| 中断前磁盘上的索引 | 重新加载结果 |
|---|---|
| 新版生成 | 曲库和下载索引均能找到原图 |
| 旧版把自选副本路径写入两个索引，升级后尚未重写 | **两项均失败**，仍指向已删除的副本 |
| 同样的旧索引，先由新版成功重写 | 两项均能找到原图 |

已有 `TestOwnCoverIndexSurvivesInterruptedReset` 通过。临时追加的 `TestCoverIndexRecoveryMatrix` 有 2 组通过、1 组失败，测试进程退出 1。三组都能在不复用旧索引的完整扫描中重新读出内嵌封面，WAV 字节均未改变。旧索引的风险限于上述复用和中断组合，普通增量扫描可能继续复用失效路径。无需删除用户索引来复现该测试。

## 同源码对照与原因

用同一份工作树、资源和编译参数构建两份预览。对照组 `control`（`8042F0C9E3E0`）采用共享双路大图解码，实验组 `limited`（`771D42EE1520`）用 Go overlay 只替换共享封面限流及两个调用点。5120 先运行对照组，4096 先运行实验组。每行从对照组指向实验组。

| 边长 | OS 工作集峰值 MB | 采样私有提交峰值 MB | GC 后最大存活 MiB | 静置末工作集 MB |
|---|---:|---:|---:|---:|
| 4096 px | 559.98 → 464.62 | 611.74 → 518.52 | 156 → 99 | 331.56 → 338.82 |
| 5120 px | 754.49 → 507.06 | 807.35 → 558.31 | 237 → 141 | 117.42 → 120.92 |

工作集峰值分别降低 17.0% 和 32.8%，静置末值未降低。4096 组仅约 44 秒。5120 两组都观察到约第 90 秒的主动回收，存活堆均回落到 18 MiB。5120 连续切歌的工作集采样峰值从 724.73 降到 492.62 MB，进程累计 CPU 时间为 30.328 / 30.296 秒。封面缓存均为 12 个文件，合计 1,574,252 字节。

- 一张 5120 px 合成 PNG 压缩后约 131 KB，完整的 8 位 RGBA 缓冲区需要 100 MiB，后续缩小还需要中间图。两份预览首页加载初期的连续 GC 日志分别显示约 206 和 106 MiB 存活堆。两张大图同时解码会明显抬高峰值。
- [共享限流](../../internal/cover/cover.go)按已校验的像素总数控制[桌面缩略图](../../internal/app/artwork.go)与[系统媒体封面](../../internal/player/independent.go)。不超过 2,097,152 像素直接通过，以上共用两个名额，其中至少 16,777,216 像素的图至多同时解码一张。先等待超大图名额，取消时归还已占名额。未改变原图、缩放画质或音频。
- R1 的 5120 组采样最高点约在 25.916 秒切至第 3 首，26.088 秒 GC 记录 505 → 235 MiB。相同命令关闭截图调用后，OS 工作集峰值为 396.05 MB，约第 30 秒主动 GC 后存活堆为 7 MiB。截图会主动触发隐藏窗口绘制、缩略图请求及 PNG 编码，同时改变操作间隔，不能把差额全部算到绘制、显存或编码中的一项。
- 旧版同组最高采样点落在搜索阶段。异步图片请求可以跨阶段完成，进程 I/O 只记录总量，没有 SQLite 调用栈、GPU 或显存跟踪。阶段重合不足以确认数据库或搜索本身导致峰值。

## 复测条件与步骤

Windows amd64、Go 1.27.5、PowerShell 7。固定 `GOMAXPROCS=2`，Go 构建 `-p=1`，单个被测进程串行运行。机器有其他项目负载，R2 在可用提交一度降至约 4.24 GiB 时推迟启动，实际测量期间最低可用提交 8,837,091,328 字节。测量使用隐藏窗口、浅色、默认动效、1040 × 760，媒体静音。测试只接入隔离的本地自动化套接字，不使用真实曲库、凭据、私人云或外部音源。

1. 每种尺寸生成 6 个不同文件 `Signal-1.wav` 至 `Signal-6.wav`，各含 24 秒 44,100 Hz、16 位单声道零值 PCM。RIFF 数据块后放 `id3 ` 块，以 ID3v2.3 APIC 前封面嵌入 PNG。曲目序号为 i，画布颜色为 RGB(20 + 30i, 80, 195 − 16i)，左上角绘制直径为边长一半的金色圆。相同尺寸在不同版本间重用同一批 WAV。
2. 每次使用新的个人配置与会话，重定向 `LOCALAPPDATA`、`APPDATA`、`USERPROFILE`、`TEMP`、`TMP` 和 `CLOUDY_MCP_PROFILE`。启用 `GODEBUG=gctrace=1,scavtrace=1`。核对隔离标记、进程 PID 和音量 0 后再发命令。
3. 绘制首页，搜索 `Signal`，进入本地列表，返回首页等待 6.5 秒。按序打开 6 首，1.2 秒后确认播放，打开队列。连续 5 次发送下一首，每次等待 280 ms 后绘制并检查状态。等待 4 秒再绘制，依次改宽至 1180、960、1040，保持高度 760。暂停、关闭播放页、回首页，等待 0.5 秒绘制，再等待 9 秒和各轮指定的附加静置时间，读状态并退出。
4. 独立采样线程每轮休眠 10 ms，采集工作集、私有提交、Windows 记录的累计工作集峰值、CPU 时间、句柄、读写字节和宿主可用提交。R2 及以前各轮最大实际间隔 44 ms，R3 完整轮为 69 ms。OS 峰值取退出前的 `PeakWorkingSet64`，私有提交和阶段峰值取逐点最大值，可能漏掉短峰。超限时长按相邻采样间隔估算。Go 堆以 MiB 计，GC 时间从运行时启动计，进程采样从启动调用前计，两轴近似对齐。

### 在保有本机脚本和构建的工作区复跑

脚本及原始产物位于 Git 忽略的 `build/`，新克隆可能缺失。以下命令从仓库根目录运行，复制脚本到新目录后重新生成样本，避免改写历史样本。每组 Tag 唯一，结果落到新的同名证据目录。候选目录名和程序摘要需先与上表核对。

```powershell
$ErrorActionPreference = 'Stop'
$tools = 'build/temp/quality-20261226/memory'
$evidence = 'build/performance/quality-20261226/memory'
$id = Get-Date -Format 'yyyyMMdd-HHmmss-fff'
$work = New-Item -ItemType Directory -Path "$tools/replay-$id"
foreach ($name in 'fixtures.ps1','extended.ps1','meter.cs') {
    Copy-Item -LiteralPath "$tools/$name" -Destination $work.FullName
}
foreach ($size in 256,4096,5120) {
    & "$work/fixtures.ps1" $size
}
foreach ($line in Get-Content "$evidence/signals.sha256") {
    $hash, $file = $line -split '  ', 2
    if ((Get-FileHash -LiteralPath "$work/$file").Hash -ne $hash) {
        throw "样本摘要不符 $file"
    }
}
foreach ($size in 5120,4096) {
    $tag = "replay-$id-$size"
    & "$work/extended.ps1" 20261226-quality-r2 $size $tag -IdleSeconds 55
    $rows = Import-Csv "$evidence/$tag/series.csv"
    $rows | Measure-Object os_peak_ws,private -Maximum
    Get-Content "$evidence/$tag/gc.log" | Select-String 'forced'
}
```

旧版、R1 切换为 `20261225-v3`、`20261226-quality`，更换 Tag，256 和 4096 的附加静置为 2 秒，5120 为 35 秒。R1 无截图组使用 `-NoCapture -IdleSeconds 68`。同源码预览用留存的 `control`、`limited` 目录和 `compare.ps1`，4096 附加 2 秒，5120 附加 55 秒。原 `preview.ps1` 使用 `CGO_ENABLED=0`、`-trimpath`、`mygo_noinspector` 和相同 Windows GUI 链接参数。分级代码已写入工作树，直接重编当前源码不会复原旧对照组。

R3 使用 `20261226-quality-r3`，仅跑 5120，追加静置 55 秒。旧索引验证在临时脚本目录以 `r3-index-overlay.json` 添加 `r3_index_probe_test.go`。该映射含本机路径，迁移工作区时须重建映射，且保持 `internal/app` 中实际产品文件不变。测试环境指向独立临时用户目录，`COVER_PROBE_WAV` 指向合成的 `tracks256/Signal-1.wav`。以 `go test -p=1 -overlay=<映射文件> ./internal/app -run '^Test(OwnCoverIndexSurvivesInterruptedReset|CoverIndexRecoveryMatrix)$' -count=1 -v` 执行。

## 证据索引

本机证据根目录为 `build/performance/quality-20261226/memory/`。脚本目录为 `build/temp/quality-20261226/memory/`。

| 文件或目录 | 用途 |
|---|---|
| `runs.csv`、`stages.csv` | 每轮程序摘要、缓存、GC、CPU、静置末值及分阶段高点，由 `analyze.ps1`、`report.ps1` 汇总 |
| `old5120/`、`new5120/`、`r2-5120/` 等 | `events.log` 为动作与状态，`series.csv` 为逐点指标，`gc.log` 为运行时日志，`gc-stages.csv` 为阶段近似对齐，各阶段截图单列 |
| `control4096/`、`limited4096/`、`control5120/`、`limited5120/` | 同源码预览配对测量 |
| `new5120nocapture/`、`settled5120/again6.png` | 无截图对照和单独连续补绘后的大封面核对。补绘组动作不同，不纳入配对数据 |
| `signals.sha256`、`r2-status.log`、`r2-evidence.sha256` | 18 份 WAV 摘要、R2 延后启动与隔离运行记录、14 份 R2 原始文件摘要 |
| `r3-status.log`、`r3-5120-complete/`、`r3-runs.csv`、`r3-stages.csv` | R3 资源等待、首轮中断及补测记录，汇总只含完整轮 |
| `r3-index.log`、`r3-evidence.sha256` | 中断恢复测试及 R3 证据摘要 |
| `checks.log`、`race.log` | 格式、差异检查、三包 vet、MyGo vet、封面测试 94 项通过，4 项因未开帧导出跳过，定向竞态测试 4 项通过 |

### R3 冻结后的兼容修补

上表保留 R3 构建时的失败记录。工作树现已在旧索引复用时检查已退役的自选副本，按所属曲目的原始嵌图重建显示缓存，保留原始曲目与音频。继续使用 r3-index-overlay.json 和相同的合成 WAV，三组均回报 localOriginal、downloadsOriginal 为 true，staleLocal、staleDownload 为 false，原音频未变。见[追加复验](../../build/evidence/quality-20261226/windows/legacy-repair.log)。R3 体验包没有此后加补丁。

**Windows 旧缓存兼容补验包**　[便携版](../../build/windows-candidate-20261226-compat/Portable/Cloudy-Music-Portable.zip) · [摘要](../../build/windows-candidate-20261226-compat/SHA256SUMS.txt)。播放器 SHA-256 为 8F6DE78618741FF204A7766B7928AFD08AC05C95875C9B182AD33D85E3D31228。此包在 R3 上纳入 W23 修补，26 个文件与安装器负载校验一致。[便携实包短测](../../build/evidence/quality-20261226/windows/compat-check.log)的 TestPackaged 和 TestPlayerMemory 通过。38 分钟长测和四架构桌面包均对应 R3，不能转记到此包。
