# Cloudy Server 本机 R2 专项复验与 R3 同版核对 · 2026-12-26

Windows x64 本机复验通过。**修复 7 个产品问题，另做 1 项性能优化和 1 项截图工具调整。** R2 在双用户、四设备场景连续运行 65 分钟，15,552 次歌曲列表同步交换和 4 次在线备份校验全部成功。包含管理器的短测中，同轮工作集峰值 80,162,816 字节，私有提交峰值 51,064,832 字节，均低于 [I2](../ROADMAP.md) 要求的 100,000,000 字节。

这些结果适用于本次实测环境。2 核 2 GiB 参考机、跨物理设备、独立公网网关和 24 小时长稳仍待验证。

## 版本和证据归属

- 本机候选入口为 [R2 Server 目录](../../build/windows-candidate-20261226-quality-r2/Server/)，服务端 1.1.0，协议 v1，基于 `159131d` 及本地改动。使用 Windows amd64、Go 1.27.5、`GOFIPS140=certified`，见 [构建信息](../../build/windows-candidate-20261226-quality-r2/Evidence/server-build.txt)。本次未签名、未发布。
- 服务端专项先后构建了 `before`、`after`、`final`、`revised`。其中 `final` 是去除重复 GC 前的对照组，**`revised` 才是与 R2 相同的版本**。已将 R2 的 `cloudyd.exe`、`cloudyd-ctl.exe`、`Cloudy Server.exe` 与测量目录逐一核对 [SHA-256](../../build/evidence/quality-20261226/server/gc-change/r2-sha256.txt)，并直接用 R2 文件 [离线复核测量报告](../../build/evidence/quality-20261226/server/gc-change/r2-verified.log)。全部一致。
- 实测主机为 i5-13600KF、约 32 GiB 内存。使用合成账号、独立目录、系统分配的回环端口和临时身份。未改正式防火墙、生产服务、真实曲库、登录凭据或数据库业务结构。
- 本文证据链接相对于本机工作区。构建和测试产物位于 `build/`，公开源码检出后需自行复跑。过程日志、早期失败和分轮构建对应关系详见 [交接记录](../../build/evidence/quality-20261226/server/handoff.md)。

## 7 项产品问题与修复

| 编号 | 旧行为 | 修复及验证 |
| --- | --- | --- |
| 1 | 领取凭证的响应丢失后，清理事务回滚或服务重启会丢掉内存里的回收记录。一台未使用的设备可能永久占用名额。 | 使用现有审批记录保存领取后的到期时间，以首次使用记录判定是否回收。覆盖清理回滚、注入 SQLite 写入失败、重启、已使用设备重启后保留。旧样本应有 1 台却显示 2 台，现符合预期。[修前](../../build/evidence/quality-20261226/server/unused-before.log) · [修后](../../build/evidence/quality-20261226/server/unused-after.log) |
| 2 | 审批刚通过就把预留设备计为在线。 | 审批时先预留名额，认证使用后才更新最近活动时间。首次写入失败允许下次重试。断言已授权 2 台时未使用的第 2 台仍离线。[回归记录](../../build/evidence/quality-20261226/server/unused-after.log) |
| 3 | 用户取消连接后，局域网发现仍等待 UDP 读取超时。 | 取消即关闭发现套接字并停止后续试连。隔离用例从 1.202 秒降至测试日志显示的 0.00 秒。[修前](../../build/evidence/quality-20261226/server/cancel-before.log) · [修后](../../build/evidence/quality-20261226/server/gc-change/suite.log) |
| 4 | 管理器刷新状态时短暂占用 `manager.json`，Windows 拒绝原子替换。停服保存地址偶发超时。 | 对短暂共享冲突做有限重试，每次核对磁盘版本。并发修改仍会阻止覆盖。[原始超时](../../build/evidence/quality-20261226/server/before-shots.log) · [持有文件复现](../../build/evidence/quality-20261226/server/settings-lock-before.log) · [保存及冲突复验](../../build/evidence/quality-20261226/server/settings-after.log) |
| 5 | 从家庭成员的连接设置返回，会自动选中管理员，原筛选丢失。 | 重新读取原成员，恢复搜索和邀请表单上下文。切换服务或库时清除旧状态。[旧返回](../../build/evidence/quality-20261226/server/before-native-final/1-returned.png) · [新返回](../../build/evidence/quality-20261226/server/after-native-verified/1-returned.png) |
| 6 | 同网手机被提示配置外网，缺少可用网卡时仍出现直接邀请入口，回环链接缺少下一步说明。 | 区分仅本机、局域网、外部 HTTPS。提示检查网卡或重新生成邀请。绑定证书的局域网邀请要求扫码或粘贴完整链接。[原生](../../build/evidence/quality-20261226/server/final-shots/manager-shots/invite-lan.png) · [网页](../../build/evidence/quality-20261226/server/final-shots/web-admin/invite-qr-dark-360x800.png) |
| 7 | Web 概览将 Go 的 `HeapAlloc` 标为“内存”，容易误读为进程占用。 | 分列“Go 堆内存”和“累计 CPU 时间”。预算继续按操作系统进程指标核算。[旧概览](../../build/evidence/quality-20261226/server/before-shots/web-admin/dashboard-dark-360x800.png) · [新概览](../../build/evidence/quality-20261226/server/final-shots/web-admin/dashboard-dark-360x800.png) · [回归](../../build/evidence/quality-20261226/server/admin-metrics.log) |

第 1 项覆盖 R4-SRV-10 的事务失败和重启路径。使用临时触发器模拟写入失败，未让物理磁盘真的写满。旧版已记录为使用过的设备不会被追溯撤销。

## 家庭授权、局域网和同步

- [受影响包回归](../../build/evidence/quality-20261226/server/gc-change/suite.log) 覆盖成员邀请、首次加入、三种设备审批模式、默认 2 台、并发达到上限、调整上限、撤销、密码重置、空间配额、跨用户隔离、恢复撤销及旧备份。计数依据已授权设备，在线数与存储空间分别计算。曾报告偶发失败的并发登录和注册用例在 [基线连续 12 次](../../build/evidence/quality-20261226/server/fairness-before.log) 与修复后均通过，未归入已修问题。
- 在 Windows 使用回环地址 `127.0.0.1` 至 `127.0.0.4` 模拟换址、原地址由不同证书的服务占用和停服。已确认错误证书下未发送业务请求，换址后能通过原指纹重新连接。还覆盖无可用网卡、证书持久化及二维码不能降级为纯手输码。见 [换址复验](../../build/evidence/quality-20261226/server/connection-second.log)。
- [单用户中断测试](../../build/evidence/quality-20261226/server/restart.log) 在去除重复 GC 前的本地实包完成。30 条写入后，仅终止本次隔离服务，离线请求正确失败。同一目录和端口重启后重复提交最后一次操作 20 次，完整历史仍为 30 条。[224 轮采样](../../build/evidence/quality-20261226/server/restart.json) 未漏读 PID，进程切换中有 4 个空轮，定时器漏 4 个周期。此场景与下文 R2 连续长测分开记录。

## 管理器与网页实图

本轮全部重新实拍。原生实包在独立 Windows Desktop 启动，向本次管理器的窗口控件发送点击消息并采集客户区。MyGo UI 测试器另验证小窗口、深浅色及 2 倍缩放。Web 在隔离 Chrome 中完成登录、创建成员、备份和邀请表单操作，检查 360 至 1920 像素视口。实图在去除重复 GC 前完成，后续未修改界面源码，11:45 [两组源码摘要复核](../../build/evidence/quality-20261226/server/gc-change/current-shots.log) 均与 [本轮快照清单](../../build/evidence/quality-20261226/server/final-shots/manifest.json) 匹配。

| 操作 | 体验变化 | 对照 |
| --- | --- | --- |
| 从成员详情进入连接设置再返回 | 原先进入、返回、重选共 3 次点击。现在 2 次，保留原成员和搜索词。 | [实包原成员](../../build/evidence/quality-20261226/server/before-native-final/1-family.png) · [原返回](../../build/evidence/quality-20261226/server/before-native-final/1-returned.png) · [新返回](../../build/evidence/quality-20261226/server/after-native-verified/1-returned.png) · [新深色](../../build/evidence/quality-20261226/server/after-native-verified/2-returned.png) |
| 仅本机的邀请弹窗进入设置 | 原先先完成再进入设置，现直接点击“设置连接方式”，2 次变 1 次。仍可用本机配对码。 | [测试器旧](../../build/evidence/quality-20261226/server/before-shots/manager-shots/invite-local.png) · [测试器新](../../build/evidence/quality-20261226/server/final-shots/manager-shots/invite-local.png) |
| 手机宽度下查看网页邀请 | 回环地址不出二维码，补充如何开启访问并重新生成邀请。文件名沿用了旧脚本的 `invite-qr`。 | [Chrome 旧](../../build/evidence/quality-20261226/server/before-shots/web-admin/invite-qr-dark-360x800.png) · [Chrome 新](../../build/evidence/quality-20261226/server/final-shots/web-admin/invite-qr-dark-360x800.png) |
| 浏览资源指标 | 桌面和窄屏均可分辨堆内存与累计 CPU 时间。 | [浅色桌面](../../build/evidence/quality-20261226/server/final-shots/web-admin/dashboard-light-1366x768.png) · [深色窄屏](../../build/evidence/quality-20261226/server/final-shots/web-admin/dashboard-dark-360x800.png) |

**工具调整单列 1 项。** 原系统 Edge 启动器提前退出，快照脚本优先选用本机可用的 Chrome，保留 Edge 备选，移除禁用沙箱的参数，增加登录、创建成员和邀请弹窗断言。重新运行 [同步脚本](../../scripts/server/sync-ui-shots.ps1) 后保留 57 张原生测试器画面和 16 张浏览器截图，见 [执行日志](../../build/evidence/quality-20261226/server/final-shots.log)。调试中曾遗漏原来的本机访问提示，原有测试发现后已恢复，保留 [失败日志](../../build/evidence/quality-20261226/server/after-shots.log) 与 [复验记录](../../build/evidence/quality-20261226/server/after-shots-2.log)。

## 性能优化 1 项与内存预算

[Go 1.27.5 源码核对](../../build/evidence/quality-20261226/server/gc-change/source-proof.log) 显示 `debug.FreeOSMemory()` 本身会先执行完整 GC。仅移除 [重复的 runtime.GC 调用](../../build/evidence/quality-20261226/server/gc-change/change.patch)，保留原有触发条件、SQLite 内存回收、页面归还及节流策略。

两个 120 秒样本顺序执行。每版均完成 474 轮、1,896 次交换和 11 次在线备份校验，均采到 481 轮。强制回收减半，CPU 均值变化约 0.026 个百分点，本次不推断显著 CPU 收益或内存下降。

| 指标 | [优化前](../../build/evidence/quality-20261226/server/gc-change/short-final/summary.json) | [R2](../../build/evidence/quality-20261226/server/gc-change/short-revised/summary.json) |
| --- | ---: | ---: |
| 强制 GC 次数 | 992 | 496 |
| CPU 均值，单逻辑核为 100% | 1.32804% | 1.30201% |
| 进程工作集峰值（字节） | 19,607,552 | 19,443,712 |
| 私有提交峰值（字节） | 17,932,288 | 18,046,976 |

### I2 独立进程组测量

另用 [Windows 测量器](../../scripts/server/measure/README.md) 在独立 Job Object 按 10 ms 目标间隔采集所有成员进程。每轮分别相加工作集和私有提交，再各取峰值。包含核心、控制器、管理窗口和附属进程。外部负载发生器与另一份隔离长测不属于产品进程组。本次未启动独立网关、隧道或反向代理。

| 版本 | 工作集峰值（字节） | 私有提交峰值（字节） | 采样轮数 | 最大间隙 | 漏周期 / PID 漏读 |
| --- | ---: | ---: | ---: | ---: | ---: |
| [优化前](../../build/evidence/quality-20261226/server/gc-change/final.json) | 79,769,600 | 50,561,024 | 879 | 40.997 ms | 2 / 0 |
| [R2](../../build/evidence/quality-20261226/server/gc-change/revised.json) | 80,162,816 | 51,064,832 | 873 | 14.497 ms | 0 / 0 |

R2 核心空闲工作集峰值为 17,592,320 字节。双用户四设备写入 240 条操作、24 次分发和 5 次控制器备份期间，进程组工作集峰值为 43,716,608 字节。管理器打开后又执行 40 次拉取、40 次分发和 3 次在线备份。两个合计峰值都出现在此阶段，分别位于 5.419719 秒和 5.609647 秒。关闭管理器后服务仍能同步，随后停止。

## R2 连续 65 分钟

北京时间 10:36:25 至 11:41:26，运行 [TestWindowsUserSoak](../../scripts/acceptance/soak_windows_test.go)，以两名合成用户、每人两台设备轮流写入和拉取。共 3,888 轮、15,552 次同步交换，195 轮跨设备偏好核验、390 次偏好写入，4 次在线备份通过完整性及记录数量校验，全程未报告错误。服务 PID 20428 随测试结束退出。

| 观察项 | 结果 |
| --- | --- |
| 采样范围 | 仅本次服务作业，只有核心 PID 20428。250 ms 目标间隔，15,604 轮，缺失 0，最大间隙 264.652 ms |
| 工作集 / 私有提交峰值 | 21,012,480 / 19,161,088 字节，均在第 3,611 秒附近 |
| CPU 占一个逻辑核 | 平均 0.29802%，单次采样区间峰值 18.75203% |
| 首尾完整 5 分钟工作集中位数 | 18,421,760 → 19,677,184 字节 |
| 首尾完整 5 分钟私有提交中位数 | 17,555,456 → 17,817,600 字节 |
| 句柄 | 首尾 5 分钟中位数 143 → 143，峰值 145 |

工作集中位数上升约 1.26 MB。私有提交在后半程约 17.82 至 17.84 MB 间波动，句柄中位数稳定。仅凭此次时长无法判断 24 小时趋势。GC 日志以整数 MB 显示，小于一个显示单位的存活堆不能解读为零占用。未开启调试端口，未采集 Go 协程数量。

[同步日志](../../build/evidence/quality-20261226/server/soak-revised/test.log) · [进程原始采样](../../build/evidence/quality-20261226/server/soak-revised/process.csv) · [GC 日志](../../build/evidence/quality-20261226/server/soak-revised/gc.log) · [5 分钟分窗](../../build/evidence/quality-20261226/server/soak-revised/windows-5min.csv) · [汇总](../../build/evidence/quality-20261226/server/soak-revised/summary.json) · [退出码与摘要](../../build/evidence/quality-20261226/server/soak-revised/run.log)

09:40 开始的旧版测试在环境中断时停止，只留下约 255 秒的 [旧记录](../../build/evidence/quality-20261226/server/soak/test.log)，未与修复版拼接。长测使用临时 Go overlay 加入 Job Object 只读采样和子进程 `GODEBUG=gctrace=1` 日志，保留原始负载与断言。临时工具和复验命令见 [本机交接](../../build/evidence/quality-20261226/server/handoff.md)。

## 测试范围和剩余验证

- [R2 对应 6 包回归](../../build/evidence/quality-20261226/server/gc-change/suite.log) 共 330 个顶层用例通过，1 个 Unix 文件权限用例因 Windows 跳过，0 失败。[go vet](../../build/evidence/quality-20261226/server/gc-change/vet.log)、格式及差异检查通过。主控另配环境完成 [竞态测试](../../build/evidence/quality-20261226/windows/race-final.log)，其中 privatecloud、syncclient、serverui 包通过。竞态套件中需额外指定实包的用例另由普通套件覆盖。
- 首轮 [9 包回归](../../build/evidence/quality-20261226/server/test-full.log) 加 [实包入口](../../build/evidence/quality-20261226/server/cmd-binaries.log) 和 [合成分发](../../build/evidence/quality-20261226/server/distribution-memory.log) 共 338 个顶层用例通过、2 个平台限制跳过。两轮有重叠，不合并计数。
- 下轮优先在两台真实设备上验证网卡切换、首次扫码、离线恢复与撤权，然后按实际部署拓扑在 2 核 2 GiB 参考机上纳入网关及隧道并连续测量 24 小时。未在本专项中执行生产迁移、真实公网切换或正式发布。

## R3 同版复核与补充测试

12:32–12:37 复核 [R3 独立服务端](../../build/windows-candidate-20261226-quality-r3/Server/) 与 R2。**服务端可执行文件相同，R2 的实测数据适用于 R3。** 本节没有新增 65 分钟长测或另算一次资源验收。

| 核对范围 | 结果与本地证据 |
| --- | --- |
| 独立版和随播放器附带的版本 | 独立目录内核心、控制工具、管理器和连字符别名全部同 SHA-256。播放器附带的三个程序也逐项匹配 R2 及 R3 独立目录。[独立文件对照](../../build/evidence/quality-20261226/server/r3/r2-r3.csv) · [随包对照](../../build/evidence/quality-20261226/server/r3/embedded.csv) |
| ZIP 文件 | 压缩包整体摘要不同。六个解压条目逐一比对一致，只将本地文件头及中央目录的 DOS 时间和日期字段置零后，两个归档的字节完全相同。校验在内存完成，归档未改写。[条目与时间](../../build/evidence/quality-20261226/server/r3/zip-proof.log) |
| 双预算 | 直接指定 R3 的 Server 目录，重新核对旧报告中的三个程序摘要和 873 轮 PID 数据。工作集 80,162,816 字节、私有提交 51,064,832 字节，漏采周期和空轮都是 0。[离线复核](../../build/evidence/quality-20261226/server/r3/budget-verified.log) |
| 管理界面 | `sync-ui-shots.ps1 -CheckOnly` 显示 Web 和原生管理器源码摘要均匹配。当前 16 张 Web 和 57 张 MyGo 测试器快照与本次定稿逐一同 SHA-256，未重复拍摄。[源码检查](../../build/evidence/quality-20261226/server/r3/ui-check.log) · [图像摘要检查](../../build/evidence/quality-20261226/server/r3/images.csv) |

### 操作与邀请凭证的验证边界

- 原生管理器实包可直接查看 [概览](../../build/evidence/quality-20261226/server/after-native-verified/1-overview.png)、[家庭成员](../../build/evidence/quality-20261226/server/after-native-verified/2-returned.png)、[外网与部署](../../build/evidence/quality-20261226/server/after-native-verified/1-deployment.png)。浏览器可查看 [桌面概览](../../build/evidence/quality-20261226/server/final-shots/web-admin/dashboard-light-1366x768.png)、[窄屏深色概览](../../build/evidence/quality-20261226/server/final-shots/web-admin/dashboard-dark-360x800.png)、[安全设置](../../build/evidence/quality-20261226/server/final-shots/web-admin/security-light-1366x768.png)。
- [原生局域网二维码](../../build/evidence/quality-20261226/server/final-shots/manager-shots/invite-lan.png) 使用 MyGo 测试器和合成指纹链接渲染。网页局域网邀请用例检查了服务生成的 HTML 含二维码图片与当前地址，不出现无法携带指纹的六位手输码。另有服务测试实际经固定指纹的 HTTPS 回环配对。未用实体手机扫描该测试图。
- [网页邀请实图](../../build/evidence/quality-20261226/server/final-shots/web-admin/invite-qr-light-1366x768.png) 展示仅本机访问时的提示，页面没有为回环地址生成二维码。[无可用网卡测试](../../internal/privatecloud/lan_test.go) 在自动选择模式下提供无默认网关的模拟网卡，验证 LAN 地址为空，设备邀请和成员邀请均返回 `ErrNoLANAddress`。未禁用或更改宿主机真实网卡。[有关用例结果](../../build/evidence/quality-20261226/server/r3/invitation.log)

### R3 通用包补测

从 `go list ./...` 排除 `internal/app`、`internal/player`、`internal/privatecloud`、`internal/serverui`、`internal/syncclient`、`scripts/acceptance` 及其子包。使用隔离用户目录、临时目录、本地依赖缓存和 R3 服务端入口，关闭 Go 模块网络获取，清除外部样本及可选模型环境变量。设置 `GOMAXPROCS=2`，运行 `go test -p 1 -count=1 -timeout 9m -v`。

56 包中 42 包测试通过，14 包无测试文件。484 个顶层用例中 **474 通过、10 跳过、0 失败**。6 项自动混音及 1 项语音转写未提供外部模型、辅助程序或音频样本，另有 1 项符号链接权限不足、1 项 Linux Bash 脚本受宿主平台限制、1 项 Windows 签名升级测试未启用。这批通用包与前文有交集，不直接加总。

[命令与退出码](../../build/evidence/quality-20261226/server/r3/command.log) · [包清单](../../build/evidence/quality-20261226/server/r3/packages.txt) · [逐包计数](../../build/evidence/quality-20261226/server/r3/common-counts.csv) · [跳过记录](../../build/evidence/quality-20261226/server/r3/common-summary.log) · [原始日志](../../build/evidence/quality-20261226/server/r3/common-tests.log)
