# Windows 本机资源复验

在仓库根目录运行 `go run ./scripts/server/measure`。默认使用 `build/windows-candidate/Server` 内的三个程序并写入 `build/windows-candidate/Performance/server.json`。可通过 `-bin` 和 `-out` 指定不同路径。请使用本地构建产物，不在真实服务器或生产数据目录运行。

测试使用临时目录、回环端口、临时签名身份和独立 Windows Desktop。不会切换桌面。Job Object 在每个程序的主线程恢复前纳管进程。测试结束时真实发送窗口关闭消息，验证退出码及服务继续响应，再通过本机控制通道关闭服务。异常退出时 Job Object 回收剩余测试进程。

- startup、idle 记录启动和约两秒空闲。
- sync-ctl-backup 通过两名用户各两台设备提交 240 条歌单操作、下载 24 次自签样本，同时启动五次 cloudyd-ctl 在线备份。状态须达到 240 条记录、四台设备、五份备份。
- manager 在真实 MyGo 管理窗口开启时执行 40 次客户端同步拉取与 40 次音源包下载，并通过管理窗口使用的控制通道执行三次在线备份。
- after-close、shutdown 验证管理窗口退出后客户端仍能同步，随后停止服务。

目标采样周期 10 毫秒。每轮枚举 Job Object 全部 PID，依次读取 PROCESS_MEMORY_COUNTERS_EX。分别对同一轮 WorkingSetSize 及 PrivateUsage 求和，取各轮最大值，任一个超过 100,000,000 字节则复验失败。Unobserved 表示整个测试期间都没有采集到的显式启动进程，非空也会失败。Incomplete 为至少一个 PID 无法获取指标的轮数，NoProcessSamples 为作业尚无或已无进程的轮数。SkippedTicks 估算计时器漏掉的周期，MaxGapUS 为相邻采样时间最大间隔。短时尖峰仍可能漏采。报告保留每次采样的 PID 明细和三个可执行文件的 SHA-256。

负载发生器兼采样器模拟外部客户端，不属于产品进程。该流程不启动隧道、独立反代或浏览器，不覆盖真实公网、生产库、大文件分发、管理窗口复杂交互或 24 小时长稳。

## 离线复核

在主仓库根目录使用以下命令复核已保存的采样。此模式只读取报告与三个程序的摘要，不启动产品进程。

```powershell
go run ./scripts/server/measure -verify build/windows-candidate/Performance/server-rc6-default.json -bin build/windows-candidate/Server
```

复核逐轮累加进程读数，检查两个独立峰值、计时顺序、最大间隙、缺失进程、管理窗口与后台同在以及关窗后后台继续运行。任一 PID 漏读、同轮重复 PID、时间戳未递增或文件摘要不符都会使复核失败。采样程序仍先保存原始记录以便诊断。SkippedTicks 由定时器原始时刻估计，不能从采样完成时间反推。两次采样之间的短峰仍可能漏掉。

复核还要求按顺序覆盖空闲、同步与备份、管理窗口和关窗后四个阶段。各阶段每轮均须包含后台，五个控制器须在同步与备份阶段分别采到且 PID 可区分。启动和关停可能短于一个采样周期，允许没有对应采样。每个已采阶段的轮数、缺失轮数、最大进程数和两个峰值均须与原始记录一致。Windows 主机上可用 `go test ./scripts/server/measure` 仅检查计时器和合成记录，包括两项指标在不同轮次各自恰好达到上限及分别超过一字节的情形。
