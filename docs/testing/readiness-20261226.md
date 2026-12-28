# Cloudy 全端离线验收与候选交接

基线 `ea3d92d173c808558d2f15250c83b08c8bc64c6e` · 最终批次 `ready-20261227-053839` · 播放器与 Android 1.0.0 · Cloudy Server 1.1.0 · 协议 v1

**本批仅完成本地工程验收。所有目标都未实测。** 没有启动候选、安装或部署，没有使用生产环境、真实凭据库或私人音源。未提交、推送、签发正式版本、使用开发者签名或公证。后续按设备与系统分开验收。构件和原始日志只存在于构建机的 `build/`，正文、修复明细与实测清单放在仓库文档目录。

[打开本机构件索引](../../build/release/ready-20261227-053839/index.html) · [32 项完整 SHA-256](../../build/release/ready-20261227-053839/candidates.md) · [机器索引](../../build/release/ready-20261227-053839/candidates.json) · [界面对照](../../build/release/ready-20261227-053839/comparison.html) · [修复明细](readiness-issues-20261226.md) · [下一轮实测清单](readiness-live-20261226.md) · [合成样本](../../build/release/ready-20261227-053839/samples.md)

## 1. 各目标现在到了哪一步

“完成”限定于本轮已授权的源码与非实测工作。自动化包括各目标能在 Windows 完成的单元、替身、离屏、交叉编译和验包，测试跳过与竞态插桩限制见第 4 节。下表平台结论不外推到设备。

| 目标 | 源码 | 本机自动化／检查 | 本地候选及验包 | 本轮实测 |
|---|---|---|---|---|
| Android arm64-v8a | 完成 | 共享 JVM、Robolectric、Go 与该 ABI ELF 检查通过 | A-APK、A-AAR、A-ARM 已产出并核对 | 未实测 |
| Android x86_64 | 完成 | 同一 JVM 集合，独立核对 x86_64 ELF | A-APK、A-AAR、A-X64 已产出并核对 | 未实测 |
| Windows x64 播放器 | 完成 | 常规分片、离屏与主机检查通过。受限子进程另列 | W-DIR、W-ZIP、W-SETUP 已产出并验包 | 未实测 |
| Go 共享业务核心 | 完成 | 单测、移动桥接、目标依赖和跨平台静态检查通过 | 编入各端，移动端另交付 AAR 与 JNI | 未实测 |
| 私人云双端同步 | 完成 | 隔离 SQLite、故障注入、回环互通通过 | 随客户端与独立 Server 交付 | 未实测 |
| Windows Server、CLI、管理器与 Web | 完成 | 单测、回环表单、采样判定与重复载荷核对通过。Web 待重拍 | WS-ZIP、WS-UI、WS-CLI、WS-DAEMON 及别名已验包，Web 内嵌 | 未实测 |
| Linux 桌面 amd64 | 完成 | 主机夹具、交叉 vet / build 和 ELF 验包通过 | LX-TAR、LX-DEB、LX-SH、LX-DESKTOP 已产出 | 未实测 |
| Linux 桌面 arm64 | 完成 | 同类主机检查，另验 AArch64 和 deb 架构 | LA-TAR、LA-DEB、LA-SH、LA-DESKTOP 已产出 | 未实测 |
| Linux Server amd64 | 完成 | 双程序、署名、权限、内容和管理脚本夹具通过 | SX-TAR 已产出并验包 | 未实测 |
| Linux Server arm64 | 完成 | 独立核对 AArch64、Go 包路径和清单 | SA-TAR 已产出并验包 | 未实测 |
| macOS Apple Silicon | 完成 | 主机替身、交叉检查与 Mach-O / plist / ICNS 验包通过 | MA-APP、MA-ZIP 已产出 | 未实测 |
| macOS Intel | 完成 | 主机替身、交叉检查及 Intel 归档验包通过 | MX-APP、MX-ZIP 已产出 | 未实测 |

## 2. 基线、冻结与回退

- 开工时 main、HEAD 和本地 origin/main 同为 `ea3d92d`，工作树与暂存区为空。当前包是基于这个提交的 **working-tree-snapshot**。上一轮报告中的 `159131d` 是当时开发前的提交，不能据此把旧包称作从 `ea3d92d` 干净检出构建。
- [上一轮候选复核](../../build/evidence/ready-20261226-141056/main/previous-candidates.log) 共 112 项。R3 后变更的 `internal/app/downloads.go`、`local_library.go`、`own_covers.go` 已包含在 Windows compat 和本轮起点。此次五个桌面目标的实际 Go 输入均含这三份文件。原 W23 修补不重计，只记录新发现的恢复边界和回归。
- Android 上轮宽清单与交接起点相差五份源文件，涉及服务入口与桌面凭据。用两种目标、NDK 编译器及 `-buildmode=c-shared` 核对[起点的实际 Go 选择](../../build/evidence/ready-20261226-141056/main/deps-before/summary.txt)和[最终各端依赖](../../build/evidence/ready-20261227-053839/main/deps-freeze/summary.txt)，这五份文件均不在 JNI 编译单元内。两版各 99 项 Go 输入，实际变化为 local 文件读取、私人云协议两文件和 syncclient 两文件。两种最终 JNI 均与上轮旧版不同。本次整包前，移动宽清单仅变动一份封面优先级测试。[10 份实际编译依赖清单](../../build/evidence/ready-20261227-053839/main/program-sources.log)与前一次冻结完全相同，两份 JNI、AAR、APK、桌面主程序和 Windows 服务端程序均[逐字节一致](../../build/evidence/ready-20261227-053839/main/repack.tsv)。安装器和若干压缩文件的摘要有变化，选包时请始终按当前批次的编号与哈希核对。
- 第一节点完成共同接口和主要自动化。旧工作批次 [ready-20261226-141056](../../build/evidence/ready-20261226-141056/status.md) 保留修改前、各次试包、复核失败和诊断。第二节点复核发现 Linux 服务控制误报与下载测试并发读取，完成[第二次试包](../../build/evidence/ready-20261226-223009/status.md)。最后复看离屏图时发现桌面八种空页面的操作被播放栏遮挡，加入回归并修复，再完成[桌面复核批次](../../build/evidence/ready-20261227-012740/status.md)。扩大竞态检测又发现按秒计算的响应年龄影响测试判定。在[清单复核批次](../../build/evidence/ready-20261227-034241/status.md)修正后，继续发现封面测试用零耗时替身的完成次序推断派发次序。最后两次调整只涉及测试和说明，已按最后工作树构建所有目标。以后以 [ready-20261227-053839](../../build/evidence/ready-20261227-053839/status.md) 为准。早期包仅用于定位历史问题。本机 [1,719 项公开输入](../../build/evidence/ready-20261227-053839/main/freeze2-public.sha256) 的清单摘要为 `e545808069c101285f61c3cbae274476594fd864b3ea4a16e5353d90ab6d413f`。全仓记录涵盖已有七个受控测试媒体文件，不含机器签名配置、私有适配器或用户资料。
- [1,634 项程序与工程输入](../../build/evidence/ready-20261227-053839/main/freeze2-build.sha256) 保留嵌入许可、隐私条款、变更记录及 Windows Server 随包说明。各目标使用的较小输入集合和完整摘要另见候选表。[程序清单摘要](../../build/evidence/ready-20261227-053839/main/freeze2-summary.log)为 `6d98111759826a31e6edcc6d1269f67c8fab49a07ca28788aad8a225bdff89be`。冻结时[212 项修改](../../build/evidence/ready-20261227-053839/main/reconciled.tsv)包含 41 份新增文件。最后追加的综合报告、问题清单与实测清单三份文档不参与二进制构建。
- 回退材料包括开工前 [1,674 份公开文件清单](../../build/evidence/ready-20261226-141056/main/before-public.sha256) 和 [备份](../../build/temp/ready-20261226-141056/main/before-public.zip)，初始备份排除了三个 MP3／FLAC 工程样本和一个示例环境文件。最终[源码快照](../../build/temp/ready-20261227-053839/main/freeze2-public.zip)已逐项复读。需要回查时先校验对应清单，再在新隔离目录展开并按文件比较，不覆盖当前改动、历史包或数据库。

## 3. 实际分工和修复口径

八名子代理均为 `gpt-6.3-astra`、`medium`、`fork_turns=none`，主代理另计。按原有目录分工和共享入口移交开展。每组均有独立证据，交叉审查发现的问题已纳入最终集成。按独立行为或检查缺口合并，共确认并修复 **80 组产品问题、19 组工程问题**，详见[99 组逐项归因](readiness-issues-20261226.md)。源码明确可判定的故障也计入，未将每次观察、每张图、每个断言、29 条 Lint 错误或环境阻塞计作新产品故障。

| 负责人 | 重点 | 产品 | 工程 | 证据 |
|---|---|---:|---:|---|
| A · a_lists | 音乐库与滚动 | 7 | 0 | [原始记录](../../build/evidence/ready-20261226-141056/A/brief.md) · [补验](../../build/evidence/ready-20261226-141056/A/acceptance.md) |
| B · b_artwork | 封面、动画与重排 | 11 | 1 | [原始记录](../../build/evidence/ready-20261226-141056/B/brief.md) · [补验](../../build/evidence/ready-20261226-141056/B/acceptance.md) |
| C · c_playback | 会话、车机与控制 | 11 | 0 | [原始记录](../../build/evidence/ready-20261226-141056/C/brief.md) · [补验](../../build/evidence/ready-20261226-141056/C/acceptance.md) |
| D · d_visual | 页面、播放器与手势 | 9 | 0 | [原始记录](../../build/evidence/ready-20261226-141056/D/brief.md) · [补验](../../build/evidence/ready-20261226-141056/D/acceptance.md) |
| E · e_windows | 桌面播放、曲库与缓存 | 13 | 0 | [原始记录](../../build/evidence/ready-20261226-141056/E/brief.md) · [补验](../../build/evidence/ready-20261226-141056/E/acceptance.md) |
| F · f_server | 私人云、服务端与同步 | 8 | 3 | [原始记录](../../build/evidence/ready-20261226-141056/F/brief.md) · [补验](../../build/evidence/ready-20261226-141056/F/acceptance.md) |
| G · g_linux | Linux 与构建工具 | 5 | 6 | [原始记录](../../build/evidence/ready-20261226-141056/G/brief.md) · [补验](../../build/evidence/ready-20261226-141056/G/acceptance.md) |
| H · h_macos | macOS 与归档 | 2 | 3 | [原始记录](../../build/evidence/ready-20261226-141056/H/brief.md) · [补验](../../build/evidence/ready-20261226-141056/H/acceptance.md) |
| M · 主代理 | 主代理集成 | 14 | 6 | [按项索引](../../build/evidence/ready-20261227-053839/main/issues.tsv) |
| 合计 | 已按原因去重 | 80 | 19 | 源码及相应离线检查 |

### 影响最大的改动

1. Android 曲库独立保存分类与筛选位置，专辑 ID 贯穿列表、搜索与详情。后台准备聚合、投影和统计，过时查询和点播请求失效。限制封面并发、按目标尺寸解码，合并重叠请求，区分真正无图、损坏、取消和权限错误。
2. 处理耳机键、焦点、后台服务和异步控制的先后关系。车机被动绑定在同意前不创建播放器。语音结果不能越过新的暂停意图。短屏和横屏保留主要控制、完整进度与错误操作。全屏歌词、首页、个人页、悬浮岛、六格输入、拖动取消和列表末项多轮复核。
3. Windows 处理旧索引、共享封面、损坏图与只读目录，保护不属于缓存的普通文件。短曲、重复项、文件通知、拖入退出与超窄窗口均有专项回归。标题栏和播放栏之间保留独立滚动区域，空白列表和欢迎页在空间不足时仍能操作最后一项。设备文件只按可移植身份对应，同名不直接命中。跨端队列保留重复实例和当前窗口，暂停位与是否接续分开处理。
4. 服务端在审批领取前复核成员和设备，首刷回收过期预留，普通成员默认两台授权设备。容量不足或部分失败不抹去已提交结果，撤权优先。Linux 管理脚本在控制不可达且进程存活或身份不明时拒绝报告已停止。进程树的两项内存指标各自按同一轮累加再取峰。
5. Linux 处理 XDG、file URI、快捷键门户、密钥环降级及用户安装回滚。macOS 处理关闭后的刘海回调、跟踪区释放、订阅与钥匙串状态。没有引入新业务表、改写原标识或加入网页听歌、远程执行、媒体转发。播放器离线独立，Server 自选。

## 4. 自动化与失败转归

主机为 Windows 11 x64、i5-13600KF、32 GiB，Go 1.27.5、仓库固定 MyGo，Android SDK 35、NDK 27.2、Gradle 8.11.1，Android 缓存位于 D 盘。Go 测试使用[隔离规则与替身说明](../../build/evidence/ready-20261226-141056/H/test-boundary.md)，含独立临时用户、临时 SQLite、合成信号、空音频输出、内存凭据及回环限制。构建、正式模块 vet、交叉编译均未加载这些测试替身。

| 套件 | 通过 | 失败 | 跳过 | 计数与范围 |
|---|---:|---:|---:|---|
| [Go 非 app](../../build/evidence/ready-20261226-141056/main/common3.log) | 1,128 | 0 | 37 | 原 1,126 通过、39 跳过，另以 [FLAC](../../build/evidence/ready-20261226-141056/main/flac3.log) 和[静态候选检查](../../build/evidence/ready-20261227-053839/main/inventory-local.log)覆盖两个跳过。平台脚本变更另做[包级复验](../../build/evidence/ready-20261226-141056/main/control-go.log) |
| [Go app 八片](../../build/evidence/ready-20261227-034241/main/shards4.log)与[第 4 片重跑](../../build/evidence/ready-20261227-053839/main/shards4.log) | 1,230 | 0 | 5 | 原 1,167 通过、1 失败、67 跳过。按原名单重跑完整第 4 片，替换对应结果后为 1,168 通过、67 跳过。[同生产源码的离屏补验](../../build/evidence/ready-20261227-012740/main/frames-final.log) 63 项通过，含 62 个原跳过和一个重复极窄回归。另有 1 个正式空页面用例进入本次八分片，内含 24 个子例 |
| [移动 Go](../../build/evidence/ready-20261227-053839/main/verify3/mobile-core.log) | 32 | 0 | 1 | core、client、elfalign。桥接测试器无独立 Go 测试 |
| **Go 常规去重** | **2,390** | **0** | **43** | 同包顶层名称去重，子用例和重复运行不另加。另有 4 项执行前排除 |
| [Android JVM 与 Robolectric](../../build/evidence/ready-20261227-053839/main/ready-20261227-053839-xml/) | **637** | **0** | **0** | 应用 625、共享库 12，含受控回环桥接 |
| **常规合计** | **3,027** | **0** | **43** | 不叠加竞态复跑、夹具单独重复、打包脚本自检或微基准 |

[Go 逐项结果](../../build/evidence/ready-20261227-053839/main/go-tests.tsv) · [分包统计](../../build/evidence/ready-20261227-053839/main/go-totals.json) · [逐项跳过、排除与竞态受限原因](../../build/evidence/ready-20261227-053839/main/constraints.tsv) · [JVM 逐项结果](../../build/evidence/ready-20261227-053839/main/jvm-tests.tsv) · [静态与交叉检查](../../build/evidence/ready-20261227-053839/main/verify3/report.txt)

- 20 步检查含主仓与移动端 gofmt、go vet、MyGo vet、PowerShell 解析、Git 差异、只读截图来源比对、13 项桌面输入漂移、七个共享包的 GUI 依赖检查、四个 Linux / Darwin 目标的 go vet 与 go build。Android Debug 完整执行移动核心及 JVM 入口，移动 Go 的描述符用例按平台条件跳过。[Lint](../../build/evidence/ready-20261227-053839/main/lint-final/app/lint-results-debug.txt) 从首次 29 个错误修到 0 个错误，保留 23 条警告，没有设置新基线或抑制。涉及 10 项高版本 XML 属性、6 项 Compose 接口惯例、2 项空间估算，以及同步记录同意、旧资源目录、图标加载、Media3 导出服务和正式版 ChromeOS 架构提示各 1 项。当前调试包实含 x86_64。Media3 绑定仍校验同 UID 或可信控制器。
- [首次扩大竞态检查](../../build/evidence/ready-20261226-141056/main/race-wide1.log) 有 8 个子进程用例失败，[首轮竞态分片](../../build/evidence/ready-20261226-141056/main/race-shards1.log) 有 7 个失败。后者中 4 个涉及自动同步回调和下载替身两类测试竞态，已修复并按原断言复验。剩余 11 个失败均需要独立 LX 测试子进程。原 Windows Job 限制为 96 MiB，[诊断](../../build/evidence/ready-20261226-141056/main/race-limit-worker.txt)记录 ThreadSanitizer 启动申请 72,220,672 字节失败，错误 1455。去掉调试符号复验仍失败。保留限额和所有断言。将父进程、IPC、回调保持在竞态检测下，子进程改用同源普通测试程序。[桌面八分片](../../build/evidence/ready-20261227-012740/main/race-shards2.log)、[第 4 片重跑](../../build/evidence/ready-20261227-053839/main/race4.log)、[第 6 片重跑](../../build/evidence/ready-20261227-034241/main/race6.log)、[第 7 片重跑](../../build/evidence/ready-20261227-034241/main/race7.log)与[同步和下载定向回归](../../build/evidence/ready-20261226-141056/main/fixtures-v2-race.log)保留原例。桌面汇总采用相同编译单元的五个未改分片和重新验证的完整第 4、6、7 片。逐项对照分片名单，原始失败另列。最后对[63 项离屏和回环补验](../../build/evidence/ready-20261227-053839/main/race-extra.log)也做了竞态检查。严格按能完整插桩的项目统计，2,379 通过、0 失败、43 跳过，另有 11 项受限。加入仅父进程插桩的 11 项后，覆盖集为 2,390 通过、0 失败、43 跳过。两种口径均不计入常规总数，不据此宣称所有进程均通过竞态检测。
- [桌面补验批次第 7 片](../../build/evidence/ready-20261227-012740/main/race-shards2.log)曾出现 1 项跨秒误报，未发现同一例的数据竞态提示。只同步喜欢时没有请求附加接口，也没有导入歌单。两次[延时复现](../../build/evidence/ready-20261227-012740/main/scope-repro.log)只有响应的 `Age` 不同。新测试先在每次请求的起止秒数内核对年龄，再按相同时间点比较完整快照，保留播放列表未导入、接口未访问和恢复后重复条目顺序的检查。[跨秒 3 次](../../build/evidence/ready-20261227-012740/main/scope-crossed.log)、[常规 12 次](../../build/evidence/ready-20261227-012740/main/scope-reset.log)、[定向竞态 10 次](../../build/evidence/ready-20261227-012740/main/scope-reset-race.log)均通过。[对照夹具](../../build/evidence/ready-20261227-012740/main/scope-guard-summary.log)验证自然跨秒成功，并拒绝错误年龄、游标、版本、写入时间、来源和内容六类偏差。该修补只触及测试文件，未改变产品协议。
- 同次第 6 片另有 4 个超时，三例 SQLite 首个加载回调超过 1 秒，关闭时均有 1 个已到达的待处理回复。另一例同步请求未在原定时条件内进入 extras 夹具。没有检测器给出的数据竞态报告。保留原超时值及断言，[4 项各 3 次单独复验](../../build/evidence/ready-20261227-034241/main/sqlite-repeat.log)全部通过。不能仅据重跑将原超时归为某个确定的环境原因，后续仍要在繁忙主机核查延迟。
- 上述竞态分片之后的普通回归在第 4 片出现封面测试失败。[原例重复 100 次](../../build/evidence/ready-20261227-034241/main/cover-timing.log)时有 24 次排序超出期望。一个零耗时加载器可能在其他线程记录结果前处理大量后续项。主代理保留了原先的 8 个并发读取器，按批同步前几组，并新增对真实队列副本的检查，逐一断言最新 10 个条目的出队顺序。原来的等待数、淘汰、重取、完成次序上限和 10 秒门槛均保留，没有修改生产调度器。[两档并发各 100 轮常规和 100 轮竞态](../../build/evidence/ready-20261227-034241/main/cover-fixed-summary.log)合计 400 轮通过，不计入去重总数。
- 追加竞态组首次并发记录资源时，其中一个启动器出现[日志文件占用](../../build/evidence/ready-20261227-053839/main/race-other-controller.log)，尚未调用 Go。原先的组控命令因此返回非零。其余用例换独立输出重启，[图库 1 项](../../build/evidence/ready-20261227-053839/main/race-gallery.log)与[另一组 62 项](../../build/evidence/ready-20261227-053839/main/race-rest.log)各自返回 0，按原 63 个名称核对无缺漏、重复或跳过。耗时来自重型离屏测试器，没有跑真实负载。
- 不进入常规计数的四项为 HKCU 注册表修改、两项真实 DPAPI 和会在临时仓库执行 Git 提交的快照用例。43 个运行时跳过包括 31 项成品或外部程序／负载依赖、7 项系统或权限限制、5 项模型与素材未具备。Linux 运维原单测在 Windows 跳过；另以 Git Bash 和严格本机替身复现 4 个误报，[修后 15 项均通过](../../build/evidence/ready-20261226-141056/main/control-fixed.log)。早期试包初次暂存缺少一份控制替身脚本，补齐后独立复验通过。最后再次以[同源脚本](../../build/evidence/ready-20261227-053839/main/control-confirmed.log)验证 15 项，全部通过。Linux 服务仍未实测。额外用[离线导出夹具](../../build/evidence/ready-20261227-053839/main/viewport.log)调用桌面设置页实际导出逻辑，从本批 Player/Server 生成临时 ZIP，逐字节核对独立目录与随包的六个文件及拒绝覆盖路径。原先会启动 cloudyd 的成品用例仍保留跳过。
- 修复过程中保留 UI 初版溢出、软件遮罩、控制器空会话时钟、Windows 目录监听竞态和下载夹具超时等原始记录。Windows 目录先前同两例各连续失败三次，异步地址固定至取消排空后各三次通过。下载以实例内依赖替换全局替身，双实例用例单独通过十次竞态检查。初轮绘图测试器总时限耗尽，按完整绘图成本复验，未缩小样本或原断言。
- [旧包与中途包的静态配对尝试](../../build/evidence/ready-20261226-141056/main/inventory-final.log)按原门槛拒绝 `vcs.modified=true`。单独验包已通过。此拒绝保留为升级前置条件未满足，正式升级、安装回滚及签名未通过实机验收。

## 5. 可复查的性能和界面变化

| 条件 | 对照结果 | 可以得出的结论 |
|---|---|---|
| 一万首各有不同的封面键，取 4 个预览 | 单次读取 10,000 → 4。各预热 3 次后同线程重复 10 次，累计分配 8,204,968 → 6,128 B | 该段投影避免构建完整中间集合。10 次相同输入命中没有再读源列表 |
| 一万条唯一历史和逆序下载任务 | 原顺序查找各需 50,005,000 次比较，改后分别 10,000 次偏移访问或读取 | 只比较访问次数。与时间、帧率和功耗没有线性换算关系 |
| 歌手收藏一万首 | 首屏 11 个语义行；取消样本在第 257 次源访问停止 | 只为可见区域准备行，取消生效。没有测量真实滑动 |
| 32 个相同尺寸、媒体修订和 URI 的重叠请求 | 1 次读取、1 份像素对象；16 个不同请求中 2 个开始、14 个在进入读取前取消 | 并发和合并只在受控夹具成立。单张超大图仍有峰值 |
| 3,072 × 2,048 合成 PNG，目标 128 | 192 × 128，98,304 字节 | 等比采样，未测硬件图层与整机 PSS |
| Windows 合成 5 万首，i5-13600KF、两逻辑处理器、每项 3 次 | 定位末曲逐项扫描 137,967 ns，同一列表复用 233.3 ns，均 0 次分配 | 对比冷路径与复用路径。全量命中的搜索仍分配 16,577,616 B/op，不能折算 UI 响应 |
| 两段五秒 FLAC，仅一段带尾部标签 | 各解码 220,500 帧，以 EOF 正常结束 | 校验解码器读完，不代表已实际出声 |

[列表与分配](../../build/evidence/ready-20261227-053839/main/ready-20261227-053839-xml/app/TEST-com.markio520.cloudymusic.ui.LibraryProjectionTest.xml) · [下载队列](../../build/evidence/ready-20261227-053839/main/ready-20261227-053839-xml/app/TEST-com.markio520.cloudymusic.DownloadLibraryTest.xml) · [封面并发](../../build/evidence/ready-20261227-053839/main/ready-20261227-053839-xml/app/TEST-com.markio520.cloudymusic.ArtworkRequestTest.xml) · [Windows 微基准](../../build/evidence/ready-20261226-141056/E/bench.log)

[界面对照页](../../build/release/ready-20261227-053839/comparison.html)收录 19 个重点场景，可按名称浏览原图。Android 初版来自开工时的公开工作树，最终版来自重建时的 Robolectric API 35 离屏测试。77 对同名图尺寸一致，42 对字节变化、35 对不变。另有 14 张新增场景，合计 91 张。本批重建后，91 张 PNG 与清单复核批次[逐件一致](../../build/evidence/ready-20261227-053839/main/rebuilt-android-images.tsv)。首页另以第一次集成的黑色遮罩图对照。桌面复核批次到清单复核批次只有首页问候语随时间变化，[差异位置](../../build/evidence/ready-20261227-034241/main/home-changes.tsv)都在 x=11–52、y=9–52 的区域，不计作布局收益。

- 先定位黑胶歌词裁切、软件遮罩清空、横屏长时钟冲突，继而复核 320dp、130% 字号、五位曲数、配对输入和手势，再检查定位键让末项菜单完整滚出遮挡。覆盖 320 / 360 / 412dp、横屏、深浅色、空态、错误和长文本的选定组合。焦点、回调、滚动与部分布局只做语义或边界断言，详见 [D 专项记录](../../build/evidence/ready-20261226-141056/D/acceptance.md)。
- Windows 完整图库沿用生产源码相同的桌面复核批次，共 [555 张 MyGo 离屏 PNG](../../build/evidence/ready-20261227-012740/main/offscreen-frames-final/)、2 份操作记录，另有最后一次冻结后的[16 张空页面专项图](../../build/evidence/ready-20261227-053839/main/offline-viewport/)，共 571 张最终图。880×580、200% 的两幅图分别展示旧入口缺失和新入口打开队列，状态不同。空页面的 8 个场景各留滚动前后两图，[修前](../../build/evidence/ready-20261226-223009/main/empty-old.log)“去音乐库”点击无效。正式回归覆盖 100%、150%、200% 三档，[修前 11 个子例失败](../../build/evidence/ready-20261227-012740/main/empty-baseline.log)，[修后 24 个全过](../../build/evidence/ready-20261227-012740/main/empty-final.log)。同一根因只计一次。桌面图库与 Android 图像的哈希均有[原图清单](../../build/evidence/ready-20261227-053839/main/screens.sha256)；[图像完整性](../../build/evidence/ready-20261227-053839/main/gallery-integrity-ready-20261227-053839.tsv)逐一检查 757 张不同路径的图像，核对签名、数据块 CRC、IDAT、扫描行和尺寸。[两次桌面绘图的逐组说明](../../build/evidence/ready-20261227-053839/main/render-variance.md)另列加载状态、测试端口和动画相位。图库删除与撤销的 66 对中，34 对完全相同，另 32 对共差 110 个像素，通道最大差 1，确认与两种末帧均相同。补验图未覆盖原图。
- 管理端仅执行 [CheckOnly](../../build/evidence/ready-20261227-053839/main/verify3/shots-preflight.log)。Web 为 UPDATE_REQUIRED，原生管理器为 UP_TO_DATE。旧 manifest 摘要仍为 `439E37A1AB269302F4594EB75976E44E3B4B16E403D82CA70BC2C17167F0BF4B`。Web 待获准实测重拍，原生摘要相同也没有新的窗口实拍。

### 仅作历史对照

[上一轮 Android](android-quality-20261226.md) 的同机配对样本 P95 从 200 降到 150 ms，但 P99 从 550 升到 700 ms，卡顿率从 90.29% 升到 95.00%。30 分钟模拟器记录与这些帧数据都不能转给本批。下一轮需按同机、同手势、同缓存条件重复 ABBA，测尾帧、卡顿率、功耗和后台行为。

[Windows 长测](playback-soak-20261226.md) 的 R1、R2 各约 70 分钟，R3 约 38 分钟，W23 后 compat 仅短测。[服务端 65 分钟记录](server-quality-20261226.md)归上一轮 R2。本轮只[回放旧 873 轮](../../build/evidence/ready-20261226-141056/F/r3-offline.log)并核对当时文件，工作集峰值 80,162,816 B、私有提交峰值 51,064,832 B。不能据此判定新包、2 核 2 GiB 参考机、网关拓扑或 24 小时通过。

## 6. 交付、验包与剩余风险

六份合成包[从压缩包逐项核对](../../build/evidence/ready-20261227-053839/main/check-signals.log)，涵盖 20,158 个 WAV、10,025 张内嵌图、30 个 LRC 和 2 个 FLAC。万首有图与无图组逐项比较相对路径、标题、歌手、专辑、PCM 格式和采样数据摘要，均相同。首组 6 个 WAV 另经[本地曲库读取器](../../build/evidence/ready-20261227-053839/main/sample-reader.log)核对标题、时长、封面与同名样本。所有样本均未播放。

[本机总清单](../../build/release/ready-20261227-053839/candidates.sha256)覆盖 101 个实际文件，9 组平台构件、32 个主要文件或目录入口。每项带版本、架构、输入摘要、产物摘要、签名及待测范围。目录取有序相对路径与文件散列清单的 SHA-256，程序只作为字节读入。另有[核对日志](../../build/evidence/ready-20261227-053839/main/artifact-review.log)及[完整工具检查](../../build/evidence/ready-20261227-053839/main/recheck-public.log)。在仓库根用 `node build/release/ready-20261227-053839/tools/verify.cjs --source` 可复查当前工作树与构件。摘要用于辨认文件，不能代替发布签名。

| 交付面 | 已核对 | 仍需实测或另行授权 |
|---|---|---|
| [Android](../../build/mobile/android/deliverables/ready-20261227-053839/) | APK v2 调试签名、两个 ABI、10 个原生库的 16 KB 对齐、JNI 导出与三处内容、包名和五份内置声明 | ARM64、x86_64、16 KB 页真机，系统回收、来电、耳机、蓝牙、车机、锁屏、读屏与音效听感 |
| [Windows](../../build/release/ready-20261227-053839/windows-x64/) | 26 个主载荷，Player 16 件、Server 8 件及两个归档入口，两个内部清单各五项。九个 EXE 均为 NotSigned。便携包、独立包、NSIS 载荷和四项辅助文件一致 | 系统阻止、真实安装升级卸载、听音、旧缓存、权限与网络盘、中断恢复、200% 和大图库长稳 |
| [Linux 桌面](../../build/desktop/linux/ready-20261227-053839/) | 每架构 15 项摘要，ELF64、tar、deb、入口与绑定同架构包的安装脚本，保留 0755 / 0644 权限 | X11、Wayland、托盘宿主、快捷键门户、登录、Secret Service、音频与附加解码。MPRIS 的 Stop、OpenUri 当前没有提供 |
| [macOS](../../build/desktop/macos/ready-20261227-053839/) | 每架构 14 项，13.0 最低版本、原图生成的 ICNS、plist、Mach-O 和 ZIP 执行位。Apple Silicon 只有 Go 链接器 ad hoc 元数据，Intel 未签名 | 均无 Developer ID 与公证，系统可能拦截。Finder、Keychain、Core Audio 输出、休眠、多屏、菜单栏、FSEvents 与 Retina 均需分机验证 |
| [独立服务端](../../build/server/linux/ready-20261227-053839/) | Windows 随包与独立六个文件逐一一致。Linux 两份归档各含 9 份载荷及 1 份清单，控制程序与守护进程 Go 路径、ELF、架构、权限、组合许可及模板一致 | 真实家庭审批与双端、旧服务无来源的异内容回执、证书、Web 重拍、systemd、网关及参考机。全进程树同轮累加后的两项峰值均须 ≤100,000,000 字节，缺样不能判通过 |

清理与恢复仍须在副本验证。缓存目录内与应用内部命名完全相同的自有文件较难区分；归属不明的旧部分文件可能保留。已提交的磁盘读取与正在执行的排序须先返回。相同文件字段不能证明音频内容逐字节相同。未做用户媒体改写、数据库业务结构变更、生产操作或 iOS / iPadOS 开发。

下一步仅在独立的[24 项实测清单](readiness-live-20261226.md)中安排。[24 份空白模板](../../build/release/ready-20261227-053839/records/README.md)保留预期摘要与操作步骤，实际结果全部留空。清单用编号绑定完整 SHA-256，覆盖设备、样本、准备、操作、通过条件、排障、存证和清理。真实运行与正式发布资格仍需按各自条件确认。
