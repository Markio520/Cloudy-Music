# Cloudy Music 第三阶段：私人云与服务端全面体检与问题台账

审计日期：2026-12-21 · 起始基线：`main @ 06888e0`（继第二阶段 `9e0b4ce`、提交前缀规范化及 3 笔第三阶段前工作区功能提交之后）· 最终复核批次：`phase3-final-20261221-01`（`main @ 3bc639706f11e9e376397932a2f894a4b976d82a` + `-AllowWorkingTreeSnapshot`，`Go 1.27.3` + `MyGo 0.7.0` + `NSIS v3.13`）

配套文档：[第三阶段验收报告](phase-3-report.md) · [最终交付复核报告](phase-3-final-review.md) · [服务端性能实测](phase-3-performance.md)

本文记录第三阶段（P3-01 ～ P3-13）私人云服务端、Web 管理端、Windows 管理器、桌面同步客户端及跨平台部署全面体检中发现的全部问题、严重等级、根因分析、修复方案与复测结果，并在第 3 节补充记录最终交付批次（`phase3-final-20261221-01`）独立审计 V1 / V2 的复核与闭环台账。

---

## 1. 问题总览与分级统计

| 等级 | 发现数量 | 本阶段已修复 | 未修复 / 环境受限 | 说明 |
|---|---:|---:|---:|---|
| **P0（阻断）** | **1** | **1** | 0 | `server.go` 硬编码 `127.0.0.1` 阻断 Docker/容器网络接入，已放开 `::1` 并提供显式 `AllowNonLoopback`（需配 `https://` `-base`） |
| **P1（高）** | **9** | **9** | 0 | `/healthz` 健康检查、环境变量与密码文件、优雅关停与读锁防护、向导目录预检与步骤回退、管理器概览指标补齐、Linux/Docker/NAS 部署资产、`plainRow` 无障碍按钮嵌套修复（消除第二阶段遗留 `TestPackagedWelcomeImport` 失败）、`confirmRemoteResume` 复用 `trackFromCloudSong`、跨平台 `location.json` 目录校验 |
| **P2（中）** | **15** | **15** | 0 | 备份失败日志、`profiles`/`accounts` 状态指纹、Linux/macOS 系统指标、登录/注册信号量公平性、Web 管理端批量查询/分页/元数据/根路径重定向/360px 边距/平台无关恢复文案、`-log-stdout`、`-stop` 等待清理、`resetDisconnected`、取消恢复保留预览、`restore_conflict` 自动同步、永久错误哨兵、外观备份移入 `backups/`、三段式错误文案、排序停滞保护 |
| **P3（低）** | **6** | **6** | 0 | 二维码无障碍标签、反代模板加固、`compactNav` 状态角标、`faint` 对比度与焦点环、`service_windows.go` 启动前校验与超时清理、`windows-candidate.ps1` 临时目录清理 |
| **回归拦截（既有工作区）** | **2** | **2** | 0 | 8 分片回归首轮捕获 2 处第三阶段前工作区提交引入的回归（`TestImportFromSettingsSearch` 与 `TestSourcePackSubscription`），已同步修复并复测归零 |
| **合计（P3-01 ～ P3-13 代码缺陷）** | **33** | **33** | **0** | 全部已确认代码缺陷均已完成针对性修复与自动化回归验证；最终交付批次独立复核（V1 / V2）新增 6 项交付与部署缺陷见第 3 节 |

---

## 2. 逐项问题与处理明细

### P0（阻断级 · 1 项）

| 编号 | 位置 | 现象与影响 | 根因与修复方案 | 复测结果与证据 |
|---|---|---|---|---|
| **P3-001** | `internal/privatecloud/server.go`<br>`cmd/cloudyd/main.go` | `cloudyd` 硬编码仅允许 `127.0.0.1` 监听，导致 Docker/NAS 容器内无法对外暴露映射端口或被宿主机反代访问 | 原回环校验未区分 `::1` 与显式容器部署场景。<br>**修复**：放行 IPv6 回环 `::1`，新增显式可选参数 `AllowNonLoopback`（CLI `-allow-non-loopback` / 环境变量），且仅在显式提供 `https://` `-base` 时生效，保留默认回环安全边界 | `internal/privatecloud/phase3_test.go`、`cmd/cloudyd/main_test.go` 全部通过；默认模式继续拒绝裸非回环暴露 |

---

### P1（高优先级 · 9 项）

| 编号 | 位置 | 问题现象与风险 | 修复方案 | 复测结果与证据 |
|---|---|---|---|---|
| **P3-101** | `internal/privatecloud/server.go`<br>`internal/privatecloud/tunnel.go` | 容器编排（Docker `HEALTHCHECK` / systemd / 负载均衡）缺少轻量无鉴权健康检查端点 | 新增 `/healthz` 端点返回服务存活状态，并在 `-tunnel` 模式下显式排除 `/healthz`，避免经公网隧道泄漏内部探活路径 | `internal/privatecloud/phase3_test.go`、`TestTunnelCurrent` PASS |
| **P3-102** | `cmd/cloudyd/main.go` | 无界面 Linux / Docker 部署仅支持命令行传参，管理员密码易暴露在 `ps` 进程参数与 shell 历史中 | 新增全套 `CLOUDYD_*` 环境变量支持及 `-admin-password-file` 文件读取方式，支持容器 secrets 与只读凭据文件注入 | `cmd/cloudyd/main_test.go` PASS |
| **P3-103** | `internal/privatecloud/server.go`<br>`internal/privatecloud/server_ext.go` | 服务退出时未等待在途请求收敛，且部分只读 HTTP 处理器未持 `dbRW.RLock()`，存在关停/备份窗口读写竞争风险 | 新增优雅关停 `Shutdown(ctx)`；为只读处理器统一补齐 `dbRW.RLock()` 防护 | `internal/privatecloud` 全包 16.641s PASS；`TestWindowsUserSoak` 468 次并发同步 + 2 次在线备份 0 失败 |
| **P3-104** | `internal/serverui/setup_windows.go`<br>`internal/serverui/metrics_windows.go` | 首次配置向导未在启动前预检数据目录写权限与可用空间，目录错误发生后未能回退至第 1 步修改目录 | 新增 `CheckDirectoryWritableAndSpace` 预检；向导遇到目录类错误时自动路由回 Step 1 并保留明确提示 | `TestCheckDirectoryWritableAndSpace`、`TestSetupDirectoryErrorReturnsToStep1` PASS |
| **P3-105** | `internal/serverui/metrics_windows.go`<br>`internal/serverui/window_windows.go` | Windows 管理器「概览」页缺少服务端版本、最近同步时间、同步地址与范围、数据目录、最新备份、剩余磁盘空间、后台内存与日志告警等关键运维指标 | 新增 `metrics_windows.go` 汇总 `Version`、`LastSyncAt`、同步 URL/范围、数据目录、最新备份状态、磁盘可用空间、守护进程内存占用与近期日志告警计数并接入概览页 | `TestOverviewMetricsAndCompactNavStatusPill`、`TestCountRecentLogAlertsAndStaleControlCleanup` PASS；46 张实拍截图复核 |
| **P3-106** | `scripts/server/docker/`<br>`scripts/server/linux/` | 缺少面向 Linux / Docker / NAS 的标准化部署产物与构建脚本 | 新增 `Dockerfile`、`.dockerignore`、`docker-compose.example.yml`、`cloudy-server.service`、`cloudy-server.env.example`、`manage-server.sh` 与 `build-linux-packages.ps1`，产出 `linux/amd64` 与 `linux/arm64` 归档包 | `linux/amd64`、`linux/arm64` `go vet` & `go build` 全通过；候选包 `Linux/`、`Docker/` 产物通过 SHA-256 校验（注：未在真实 Linux/Docker 宿主机实机运行） |
| **P3-107** | `internal/app/ui_settings.go` | 第二阶段遗留 `TestPackagedWelcomeImport` 隐藏窗口控件检索超时（`missing control 音源开关 1. Cloudy Lab`） | `plainRow` 存在无障碍按钮嵌套，导致自动化 UI 树屏蔽内部开关控件。**修复**按钮嵌套结构后恢复正常无障碍层级 | `TestPackagedWelcomeImport` 在实包验收中 **PASS**（15.95s，`acceptance-packaged.log`） |
| **P3-108** | `internal/app/cloud_restore.go` | `confirmRemoteResume` 手动拼装云端歌曲结构，与 `trackFromCloudSong` 存在字段映射分叉隐患 | 将 `confirmRemoteResume` 统一委托给 `trackFromCloudSong`，消除重复映射与字段漂移 | `internal/app/cloud_phase3_fixes_test.go`、`internal/app` 8 分片回归 PASS |
| **P3-109** | `internal/app/cloud_local_detect.go` | 本地服务端检测仅假设 Windows 默认目录，未跨平台核对 `location.json` 中的自定义数据目录 | 补齐跨平台 `location.json` 自定义目录读取与校验逻辑 | `internal/app/cloud_phase3_fixes_test.go`、跨平台 `vet`/`build` PASS |

---

### P2（中优先级 · 15 项）

| 编号 | 位置 | 问题与修复方案 | 复测结果 |
|---|---|---|---|
| **P3-201** | `internal/privatecloud/backup.go` | `backupLoop` 定时自动备份失败时静默吞错 → 改为写入结构化错误日志便于排障与告警计数 | `internal/privatecloud` PASS |
| **P3-202** | `internal/privatecloud/admin.go` | `readStateFingerprint` 未覆盖 `profiles` 与 `accounts` 表变更导致管理快照指纹滞后 → 纳入两张表状态 | `internal/privatecloud/phase3_test.go` PASS |
| **P3-203** | `internal/privatecloud/adminweb_other.go` | 非 Windows 平台缺少进程内存与磁盘空间采集实现 → 接入 `unix.Getrusage` 与 `unix.Statfs` | `linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64` 编译与 vet PASS |
| **P3-204** | `internal/privatecloud/account_server.go` | 账号登录/注册限流信号量存在竞争不公平风险 → 优化信号量获取与释放公平性 | `internal/privatecloud/phase3_test.go`、`TestPackagedAccounts` PASS |
| **P3-205** | `internal/privatecloud/admin_users.go`<br>`internal/privatecloud/adminweb.go`<br>`internal/privatecloud/adminweb.html` | Web 管理端存在 N+1 查询、用户列表无分页、缺少共享包元数据展示、根路径 `/` 未自动重定向、360px 窄屏登录页边距局促及恢复引导文案绑定 Windows 路径 → 合并批量查询、增加用户分页、补齐包元数据、添加 `/` 重定向、修正 360px 登录边距并改为平台无关恢复文案 | `internal/privatecloud` PASS；真实 Chromium 6 档视口 7 张截图通过 |
| **P3-206** | `cmd/cloudyd/main.go`<br>`internal/privatecloud/logger.go` | 容器/systemd 场景下日志仅落文件不输出到标准输出 → 新增 `-log-stdout` 开关支持 `docker logs` / `journald` | `cmd/cloudyd/main_test.go` PASS |
| **P3-207** | `cmd/cloudyd-ctl/main.go`<br>`internal/privatecloud/control.go` | `-stop` 发送停止指令后立即返回，未等待 `control.json` 清理完成导致紧接着重启或备份竞态 → `-stop` 轮询等待 `control.json` 移除后再退出 | `cmd/cloudyd-ctl`、`TestManagerLifecycle` PASS |
| **P3-208** | `internal/app/cloud_account.go`<br>`internal/app/ui_private_cloud.go` | 断开私人云连接时多处散落状态重置逻辑易遗漏字段 → 抽离统一 `resetDisconnected` 辅助函数 | `internal/app/cloud_phase3_fixes_test.go` PASS |
| **P3-209** | `internal/app/cloud_restore.go` | 换机恢复点击「取消恢复」时误清预览状态，导致用户重新查看需再次拉取 → 「取消恢复」保留已拉取预览 | `internal/app/cloud_restore_test.go`、`cloud_phase3_fixes_test.go` PASS |
| **P3-210** | `internal/app/cloud_restore.go` | `restore_conflict` 解决后未自动触发增量同步 → 冲突确认后自动调度同步 | `TestPackagedRestoreConcurrent`、`cloud_restore_test.go` PASS |
| **P3-211** | `internal/syncclient/replica.go`<br>`internal/syncclient/scope.go` | 游标回退、同步范围损坏或需重新确认等永久性错误仍被无限退避重试 → 定义永久错误哨兵 `ErrCursorRollback`、`ErrScopeDamaged`、`ErrReconfirmRequired` 并在客户端停止无效重试 | `internal/syncclient/syncclient_test.go` PASS |
| **P3-212** | `internal/app/cloud_profile.go` | 外观恢复前生成的 `before-appearance-*.json` 散落在配置根目录 → 统一归入 `backups/` 子目录 | `internal/app/cloud_profile_test.go`、`cloud_profile_check_test.go` PASS |
| **P3-213** | `internal/app/ui_private_cloud.go`<br>`internal/serverui/` | 部分同步与服务端错误提示过于简略，未告知原因与下一步 → 统一为「发生了什么 + 原因 + 下一步操作」三段式 UX 错误文案 | `internal/app`、`internal/serverui` 全量测试 PASS |
| **P3-214** | `internal/syncclient/replica.go` | 异常服务端返回停滞排序游标时可能触发循环重排 → 新增排序停滞保护（order stagnation guard） | `internal/syncclient/syncclient_test.go` PASS |
| **P3-215** | `internal/privatecloud/bridge.go`<br>`internal/privatecloud/packages.go`<br>`internal/privatecloud/profile_server.go`<br>`internal/privatecloud/user_storage.go`<br>`internal/privatecloud/users.go` | 配合读锁、批量统计与多用户空间边界加固相关查询与写入路径，确保跨用户隔离与包元数据一致性 | `internal/privatecloud`、`TestPackagedAccounts`、`TestCloudydBackupRestoreAndOldProtocol` PASS |

---

### P3（低优先级与细节打磨 · 6 项）

| 编号 | 位置 | 问题与修复方案 | 复测结果 |
|---|---|---|---|
| **P3-301** | `internal/serverui/window_windows.go` | 配对二维码缺少无障碍语义标签 → 补充可读无障碍标签 | `internal/serverui` 全包 PASS |
| **P3-302** | `internal/serverui/window_windows.go`<br>`internal/serverui/logs_windows_test.go` | 反向代理配置模板需明确禁止暴露控制/管理端口 → 加固反代模板并新增 `TestReverseProxyTemplatesForbidAdminPort` | `TestReverseProxyTemplatesForbidAdminPort` PASS |
| **P3-303** | `internal/serverui/window_windows.go` | 窄窗 `compactNav` 缺少服务运行状态视觉反馈 → 补充状态角标（status badge） | `TestOverviewMetricsAndCompactNavStatusPill` PASS |
| **P3-304** | `internal/serverui/appearance_windows.go`<br>`internal/serverui/kit_windows.go` | 次要文案 `faint` 对比度偏低且键盘导航焦点环不够清晰 → 提升 `faint` 对比度并统一焦点环样式 | `TestServerAppearanceAndHelp`、`TestNativeViews` PASS |
| **P3-305** | `internal/serverui/service_windows.go` | 启动守护进程前未校验残留控制文件，超时失败时未彻底清理 → 补充启动前预校验与超时清理机制 | `TestManagerLifecycle`、`TestCountRecentLogAlertsAndStaleControlCleanup` PASS |
| **P3-306** | `scripts/windows-candidate.ps1` | 候选构建脚本异常退出时可能遗留临时暂存目录 → 补齐临时暂存目录清理逻辑 | 脚本静态检查与候选包构建验证通过 |

---

### 回归阶段拦截的既有工作区缺陷（2 项）

在第三阶段全量 8 分片回归首轮（`build/tests/phase3-20261221/full-app-8shard.log`）中，自动捕获了 2 处由第三阶段开始前的近期工作区提交（`7266f71`、`06888e0`）引入的回归，均在本阶段一并修复并复测归零：

| 编号 | 位置 | 现象与根因 | 修复与复测 |
|---|---|---|---|
| **P3-R01** | `internal/app/source_import_search_test.go` | `TestImportFromSettingsSearch` 断言仍检索旧文案（文案已在 `7266f71` 统一为「脚本」）导致设置搜索测试失败 | 同步测试查询断言至规范化后的「脚本」文案；复测 8 分片全绿（`full-app-8shard-recheck.log`） |
| **P3-R02** | `internal/app/ui_settings.go` | `06888e0` 将设置项说明改为整行悬浮提示后，标签 tooltip 绑定异常导致 `TestSourcePackSubscription` 失败 | 修复 `ui_settings.go` 中标签悬浮提示绑定；复测 `TestSourcePackSubscription` 及 8 分片 936 通过、0 失败 |

---

## 3. 最终交付批次独立复核补充台账（V1 / V2，2026-12-21）

针对最终交付候选批次 **`build/release/phase3-final-20261221-01/`**（基于 `main @ 3bc639706f11e9e376397932a2f894a4b976d82a` + 干净隔离工作区快照 `-AllowWorkingTreeSnapshot`），开展了两组独立审计：

- **独立审计 V1**（载荷完整性、62 项 SHA-256、`Windows/` 26 项契约、7z 解包 16/16 + 4 插件、日志证据与公私仓边界）：**PASS（0 缺陷）**。
- **独立审计 V2**（Linux `tar.gz` 归档、Docker / Compose、NAS 文档、反代模板与交付说明文档）：检出 **3 项 P1 + 3 项 P2**，处置闭环如下：

| 编号 | 等级 | 位置 | 问题现象 | 修复与闭环结果 |
|---|---|---|---|---|
| **P3-V2-101** | **P1** | `scripts/server/docker/docker-compose.build.yml` | 缺少 `--project-directory .` 参数，易在非仓库根目录调用时产生构建上下文偏差 | **已修复** 并复核验证 |
| **P3-V2-102** | **P1** | `docs/deployment/nas.md` | 命令行 `-invite` 示例缺少 `CLOUDYD_BASE` 说明与前台驻留说明 | **已修复** 补齐 `CLOUDYD_BASE` 与前台驻留行为提示 |
| **P3-V2-103** | **P1** | 交付包 `README.md` / `KNOWN-ISSUES.md` | PowerShell 反引号转义导致交付包文档生成损坏字节 | **已修复** 修正脚本转义并重新生成干净文件 |
| **P3-V2-201** | **P2** | 部署文档 `/run/secrets/*` 示例 | secrets 文件权限示例混用 `600` 与 `0400` | **已修复** 统一权限示例 |
| **P3-V2-202** | **P2** | `scripts/server/linux/manage-server.sh` | `df` 管道缺少 `\|\| true` 保护，受限环境下可能意外中断脚本 | **已修复** 补齐 `\|\| true` 并重打 Linux `amd64`/`arm64` 归档包 |
| **P3-V2-203** | **P2** | 交付包扁平 `Documentation/` 副本 | 扁平化复制进交付包的文档副本存在相对外链失效提示 | **已记录说明**（仅影响交付包扁平副本的外链提示，不影响仓库内 `docs/` 链接有效性） |

> V2 全部修复项完成后，已重新打包 Linux 归档并刷新最终交付批次 **62/62 SHA-256** 校验全部通过；详见 [phase-3-final-review.md](phase-3-final-review.md)。
