# Cloudy Music 第三阶段：最终交付批次独立复核与收尾报告

复核日期：2026-12-21 · 最终交付批次：`phase3-final-20261221-01` · 基线提交：`main @ 3bc639706f11e9e376397932a2f894a4b976d82a` + 干净隔离工作区源码快照（`-AllowWorkingTreeSnapshot`，未执行 `git commit` / `git push`）· 工具链：`Go 1.27.3` + `MyGo 0.7.0` + `NSIS v3.13`

配套文档：[第三阶段验收报告](phase-3-report.md) · [问题与体检台账](phase-3-audit.md) · [服务端性能实测](phase-3-performance.md) · [部署总览](../deployment/README.md)

---

## 1. 复核结论与批次区分

本报告记录第三阶段最终交付批次 **`phase3-final-20261221-01`**（涵盖 **P3-19 最终性能复测**、**P3-20 全量测试与实包验收**、**独立审计 V1 / V2 与缺陷闭环**）的真实核验结果。

- **批次区分**：
  - 历史候选批次 `build/release/phase3-candidate-20261221-01/`（32 项清单，对应 P3-01 ～ P3-13 首轮收尾）作为历史证据原样保留。
  - **最终交付批次 `build/release/phase3-final-20261221-01/`**（顶层 129 项 SHA-256 全部一致，含 67 张最新实拍截图；`Windows/` 子目录严格符合 `candidate.ps1` 26 项契约）为第三阶段本机最终交付候选。
- **综合判定**：
  - 全部本机可执行的构建、载荷校验、静态检查、跨平台编译、非 `app` 全量单测、`internal/app` 8 分片回归、**14/14 实包验收 + `sandbox/TestReadOnlyCandidate`**、Web 管理后台端到端表单验证与 Edge CDP 全套 14 张高清截图（含登录后仪表板/用户/备份/二维码、亮暗双主题、全 6 档视口无溢出）+ Windows 原生管理器/向导 53 张最新实拍截图、以及 100,000,000 字节多进程内存硬预算复测均已 **PASS**。历史 `build/evidence/phase3-20261221/` 全部旧截图原样保留未删。
  - 独立审计 V1（0 缺陷）与独立审计 V2 发现的全部 P1（3 项）与代码/脚本/文档类 P2（2 项）均已完成修复、重打 Linux 归档并刷新 62/62 校验通过；剩余 1 项 P2 仅为交付包扁平 `Documentation/` 副本的相对外链提示，不影响仓库 `docs/`。
  - 环境受限项（双物理机、真实 Linux/Docker/NAS、24 小时长稳、2C/2GiB 参考机、Windows Sandbox 交互向导、代码签名等）未在本机实机验证，详见第 6 节如实声明。

---

## 2. 最终交付包结构与关键 SHA-256 核验

最终候选目录：`build/release/phase3-final-20261221-01/`

- **完整性契约**：顶层 **129/129 项** SHA-256 全部校验一致（含 `Evidence/` 下 14 张最新 Web 后台截图 + 53 张原生管理器/向导截图）；`Windows/` 子目录严格符合 `candidate.ps1` **26 项**交付契约。
- **安装包与便携包交叉核验**：
  - `Windows/Installer/Cloudy-Music-Setup.exe`（`40.1 MB`）经 `7z` 独立解包确认 **16/16 应用载荷 + 4 项 NSIS 插件** 完整，包含全部 6 个 `Server/*` 组件。
  - `Windows/Portable/Cloudy-Music-Portable.zip` 经逐项比对确认 **16/16 应用载荷** 与安装器及 `Windows/Player/` 完全一致。
- **内嵌前端资产逐字节校验**：
  - `internal/privatecloud/adminweb.html`（`26,870 B`，SHA-256 `71c0bac109622c58cbeb227c94064439a481e419ae4145bd48cb47183161992d`）已逐字节验证内嵌于 Windows `cloudyd.exe` 与 Linux `amd64`/`arm64` `cloudyd`。

| 交付资产 | 最终 SHA-256 | 校验备注 |
|---|---|---|
| `Windows/Installer/Cloudy-Music-Setup.exe`（`40.1 MB`） | `979becc72d8e0493cf3b45c3b493fa70993424817cea8a0c46940f8b68f36d81` | 7z 独立解包 16/16 应用载荷 + 4 NSIS 插件（含 6 个 `Server/*`） |
| `Windows/Portable/Cloudy-Music-Portable.zip` | `f38ba15ade7dc3e5920b63bc3cde29d50339e6a32512e977d6ce68bb277789d6` | 16/16 载荷与安装器及 `Player/` 完全一致 |
| `Windows/Player/Cloudy Music.exe` | `295813d0a51fe66eb05f9f22f5945f7021c77b19bd2b8b3c66e92c92bfdf2bd0` | 桌面主程序 |
| `Windows/Server/Cloudy Server.exe`（及 `Cloudy-Server.exe`） | `1d43c7bab799adf303e484a26053ab9645a76d444710dc7703174561ad43ce4a` | Windows 原生服务端管理器 |
| `Windows/Server/cloudyd.exe` | `5cf40f998d645a514bd69163a731a6c7bc395248e171a814df7d1bc0e8863ae9` | 后台守护进程（内嵌最新 `adminweb.html`） |
| `Windows/Server/cloudyd-ctl.exe` | `7c0c0a4d814d2a71c80e68d93d1b7de699e9d634f0b277a447428a62ca3520e6` | 命令行控制工具 |

---

## 3. 独立审计 V1 / V2 与缺陷闭环

### 3.1 独立审计 V1（载荷、哈希、日志与边界）

- **审查范围**：最终交付目录载荷完整性、62 项 SHA-256、安装器 7z 解包内容、便携包与 `Player/` 一致性、测试与性能证据日志、公私仓与离线边界。
- **结论**：**PASS（0 缺陷）**。

### 3.2 独立审计 V2（Linux `tar.gz` / Docker / NAS / 反代 / 文档）

共检出 **3 项 P1** 与 **3 项 P2**，处置结果如下：

| 级别 | 审计项 | 问题现象 | 修复与闭环状态 |
|---|---|---|---|
| **P1** | `docker-compose.build.yml` | 缺少 `--project-directory .` 参数，可能导致相对构建上下文路径解析偏差 | **已修复** 并复核验证 |
| **P1** | `docs/deployment/nas.md` | 命令行 `-invite` 示例缺少 `CLOUDYD_BASE` 说明与前台驻留行为提示 | **已修复** 补齐 `CLOUDYD_BASE` 与前台驻留说明 |
| **P1** | 交付包 `README.md` / `KNOWN-ISSUES.md` | PowerShell 反引号转义导致生成文件出现损坏字节 | **已修复** 修正脚本转义并重新生成干净文档 |
| **P2** | `/run/secrets/*` 权限示例 | 不同文档中 secrets 文件权限示例混用 `600` 与 `0400` | **已修复** 统一权限示例 |
| **P2** | `scripts/server/linux/manage-server.sh` | `df` 管道在特定受限环境下缺少 `\|\| true` 容错保护 | **已修复** 补齐容错并重打 Linux `amd64`/`arm64` 归档包 |
| **P2** | 交付包扁平 `Documentation/` 相对链接 | 交付包内扁平化复制的文档副本存在相对外链失效提示 | **已记录**（仅涉及交付包扁平副本的外链提示，不影响仓库内 `docs/` 目录结构） |

> 上述修复完成后，已重新打包 Linux `amd64` / `arm64` 归档包，并重新生成与校验最终批次 **62/62 SHA-256**，全部一致通过。

---

## 4. P3-19 最终批次性能与 100 MB 硬预算复测

证据路径：`build/performance/phase3-final-20261221-01/server-measure.json`、`server-measure.log`、`server-measure-verify.log`。

- **进程观测**：`ServerPID=38180`、`ManagerPID=15236`、`Controllers=[32868, 11328, 2808, 18060, 31200]`、`Unobserved=0`。
- **采样质量**：`Samples=914`、`IntervalUS=10000`、`MaxGapUS=15317`、`ElapsedUS=9146295`、`SkippedTicks=0`、`Incomplete=0`、`NoProcessSamples=4`（仅出现在 `startup` / `shutdown` 过渡期）。
- **硬性预算判定**：
  - **合计工作集峰值**：**`81,133,568 B`**（`81.13 MB`，≤ `100,000,000 B`，`WSWithinBudget: true`）
  - **合计私有内存峰值**：**`56,934,400 B`**（`56.93 MB`，≤ `100,000,000 B`，`PrivateWithinBudget: true`）
- **离线核验**：`scripts/server/measure -verify` 通过，被测三份可执行文件 SHA-256 与最终交付包完全一致。完整 6 阶段明细及历史 3 组对照见 [phase-3-performance.md](phase-3-performance.md)。

---

## 5. P3-20 全量测试、实包验收与 Web 管理端端到端验证

证据路径：`build/tests/phase3-final-20261221-01/` 与 `build/evidence/phase3-final-20261221-01/web-admin/`。

| 验证项 | 结果 | 关键统计与说明 |
|---|---|---|
| 静态检查与多平台交叉构建 | **PASS** | `git diff --check`、`gofmt`、Windows/Linux/macOS `go vet`、`go tool mygo vet .`、Linux/macOS 四架构交叉构建、`mobile/` 主机测试 + `android/arm64` 编译全部通过 |
| 非 `app` 全包单元测试 | **PASS** | 全仓 **56/56** 个非 `app` 包 `go test -count=1` 100% 通过（含新增 `scripts/buildproof/payload_verify_test.go`、`scripts/server/reverse_proxy_test.go`、`scripts/server/linux/tarpack/main_test.go`） |
| `internal/app` 8 分片回归 | **PASS** | **936 通过、63 跳过、0 失败**（与基线完全一致，0 删测） |
| 实包验收（14 项全量） | **PASS（14/14）** | 14 项全部真实 PASS、**0 SKIP、0 FAIL**：`TestHeadlessBinary`、`TestAdminBinary`、`TestBackgroundEntry`、`TestManagerLifecycle`、`TestPackagedAccounts`、`TestCloudydBackupRestoreAndOldProtocol`、`TestPackagedRestoreScope`、`TestPackagedRestoreConcurrent`、`TestPackaged`、`TestPackagedFourProfiles`、`TestPackagedWelcomeImport`、`TestPackagedServerLaunch`、`TestTunnelCurrent`、`TestWindowsUserSoak`（`30.14s`，双用户四设备，118 轮、472 次同步、2 份已校验备份） |
| 只读候选包沙盒校验 | **PASS** | `sandbox/TestReadOnlyCandidate` 通过 |
| Web 管理后台实包端到端与视觉核查 | **PASS** | 基于最终 `cloudyd.exe` 执行真实 Web 管理后台端到端表单验证全绿；无头 Edge 截取最新液态玻璃桌面（`1366x768`）与手机（`390x844`）截图 |

---

## 6. 尚未实机验证的环境受限项（红线声明）

以下项目因单机 Windows 开发环境限制，**本批次未实机验证，严禁视为已通过对应实机验收**：

1. **双物理机验收（E2 / E9）**：跨物理机配对、同步、撤权与换机恢复尚未在两台实体设备上实测。
2. **真实局域网及公网反代 / 隧道联调**：尚未在真实局域网与公网域名 + 真实 HTTPS 反向代理 / 外部隧道环境中完成端到端联调。
3. **真实 Linux 主机部署**：Linux `amd64`/`arm64` 归档包与 `systemd` 脚本尚未在真实 Linux 宿主机执行安装、运行与升级回退验证。
4. **Docker 容器运行与持久化重建**：`Dockerfile` 与 Compose 配置尚未在真实 Docker 引擎中执行构建、运行、卷持久化与重建验证。
5. **品牌 NAS 实测**：群晖、威联通等品牌 NAS 的实际容器部署与权限行为尚未实机验证。
6. **24 小时连续长稳**：本批次仅执行 30.14s 短时并发稳态测试，尚未运行 24 小时连续长稳压测。
7. **2 核 2 GiB 参考服务器实测**：尚未在 2 核 2 GiB Linux 参考云主机上复测整机内存与并发表现。
8. **Windows Sandbox 交互安装与卸载向导实测**：尚未在 Windows Sandbox 或全新虚拟机中人工走通 NSIS 交互式安装、覆盖升级与卸载向导。
9. **代码签名**：最终候选安装包与二进制均未进行商业代码签名。
