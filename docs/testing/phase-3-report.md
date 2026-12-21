# Cloudy Music 第三阶段最终验收报告

验收日期：2026-12-21 · 最终交付批次：`phase3-final-20261221-01` · 基线提交：`main @ 3bc639706f11e9e376397932a2f894a4b976d82a` + 干净隔离工作区源码快照（`-AllowWorkingTreeSnapshot`，未执行 `git commit` / `git push`）· 工具链：`Go 1.27.3` + `MyGo 0.7.0` + `NSIS v3.13`

配套文档：[最终交付复核报告](phase-3-final-review.md) · [问题与体检台账](phase-3-audit.md) · [服务端性能实测](phase-3-performance.md) · [部署总览](../deployment/README.md) · [进度台账](../progress.md)

---

## 1. 验收结论

**第三阶段（私人云与服务端完善）全部本机可执行开发、打包、全量自动化回归、14 项实包验收、多进程内存性能复测与独立审计闭环已完成。**

- **主审计与独立复核闭环**：
  - P3-01 ～ P3-13 全面体检发现的 33 项代码缺陷（P0: 1、P1: 9、P2: 15、P3: 6 及 2 项既有工作区回归）均已修复并复测归零。
  - 针对最终交付批次 `phase3-final-20261221-01` 开展的独立审计 **V1**（载荷/哈希/日志/边界）**PASS（0 缺陷）**；独立审计 **V2**（Linux/Docker/NAS/反代/文档）检出的 3 项 P1 与 2 项代码/脚本/文档类 P2 已全部修复、重打 Linux 归档并刷新 **62/62 SHA-256** 校验通过（余 1 项 P2 为交付包扁平 `Documentation/` 副本外链提示，不影响仓库 `docs/`）。
- **批次明确区分**：历史候选批次 `build/release/phase3-candidate-20261221-01/`（32 项清单，P3-01 ～ P3-13）原样保留作为历史证据；本报告主结论以最终交付批次 **`build/release/phase3-final-20261221-01/`**（62 项顶层清单、`Windows/` 26 项契约，P3-19 / P3-20）为准。
- **环境受限项声明**：按项目「实事求是、严禁将编译通过写成平台可用」红线，涉及双物理机、真实局域网及公网反代/隧道、真实 Linux/Docker/NAS 实机运行、24 小时连续长稳、2 核 2 GiB 参考服务器、Windows Sandbox 交互式安装与卸载向导、非开发者独立走查、`-race` 与代码签名等项均未在本机实机验证，已全部列入第 5 节待补测清单。
- **协作红线核查**：未执行 `git commit` / `git push` 或任何正式发布标签/推送；未修改 `D:\Cloudy-Sources`；保持播放器完全离线独立运行能力与私人云可选边界；服务端未引入远程脚本执行、网页听歌或媒体转发能力；未删除任何历史测试或证据。

---

## 2. 阶段专项完成情况总览

| 专项范围 | 状态 | 核心交付与实测证据 |
|---|---|---|
| **P3-01 全面体检与缺陷台账** | **已验证** | 盘点私人云服务端、Web 管理端、Windows 管理器、桌面同步客户端及跨平台部署，修复 33 项代码缺陷（P0: 1 / P1: 9 / P2: 15 / P3: 6 + 2 回归），详见 [phase-3-audit.md](phase-3-audit.md) |
| **服务端核心与安全边界（`internal/privatecloud`、`cmd/cloudyd`、`cmd/cloudyd-ctl`）** | **已自动化测试** | 放行 `::1` 并提供显式 `-allow-non-loopback`（强制配 `https://` `-base`）；新增 `/healthz`（`-tunnel` 排除）；新增 `CLOUDYD_*` 环境变量、`-admin-password-file` 与 `-log-stdout`；实现 `Shutdown(ctx)` 优雅关停与只读 `dbRW.RLock()`；`-stop` 等待 `control.json` 清除；补齐 `backupLoop` 错误日志、`profiles`/`accounts` 指纹、Linux/macOS `Getrusage`/`Statfs` 与登录/注册信号量公平性 |
| **内置 Web 管理端（`adminweb.go` / `adminweb.html`）** | **已实机浏览器验证（本机回环）** | 批量查询优化、用户分页、共享包元数据展示、`/` 自动重定向、360px 窄屏登录边距修复与平台无关恢复指引；最终 `adminweb.html`（`26,870 B`）已逐字节验证内嵌于 Windows `cloudyd.exe` 与 Linux `amd64`/`arm64` `cloudyd`；最终 `cloudyd.exe` 真实 Web 管理后台端到端表单验证全绿，并由无头 Edge 截取最新液态玻璃桌面（`1366x768`）与手机（`390x844`）截图（`build/evidence/phase3-final-20261221-01/web-admin/`） |
| **Windows 独立管理器与首次向导（`internal/serverui`）** | **已自动化测试 + 截图核查** | 向导新增目录写权限/剩余空间预检与目录错误回退 Step 1；概览页补齐版本、最近同步时间、同步 URL/范围、数据目录、最新备份、可用磁盘、守护进程内存与日志告警；补齐二维码无障碍标签、反代模板禁止管理端口、`compactNav` 状态角标、`faint` 对比度/焦点环及启动前校验与超时清理；历史批次留存 46 张 PNG 截图核查 |
| **桌面同步客户端与换机恢复（`internal/app`、`internal/syncclient`）** | **已自动化测试 + 实包验证** | 永久同步错误哨兵（`ErrCursorRollback`/`ErrScopeDamaged`/`ErrReconfirmRequired`）停止无效重试；新增排序停滞保护；`confirmRemoteResume` 复用 `trackFromCloudSong`；跨平台 `location.json` 检测；统一 `resetDisconnected`；「取消恢复」保留预览；`restore_conflict` 自动同步；外观备份归入 `backups/`；三段式 UX 错误文案；修复 `plainRow` 无障碍按钮嵌套，彻底解决第二阶段遗留的 `TestPackagedWelcomeImport` 失败 |
| **Linux / Docker / NAS 部署资产与打包** | **已编译通过 / 打包完成（待目标机实测）** | 交付 `Dockerfile`、`.dockerignore`、`docker-compose.example.yml`、`docker-compose.build.yml`、`cloudy-server.service`、`cloudy-server.env.example`、`manage-server.sh`、`build-linux-packages.ps1` 与 `linux/amd64`、`linux/arm64` 归档包；完成独立审计 V2 修复并重打 Linux 包、刷新 62/62 SHA-256 校验 |
| **P3-19 最终批次性能与 100 MB 硬预算** | **已在本机实测达标（24h 与参考机待补）** | `scripts/server/measure` + `-verify` 914 样本（10 ms 间隔、0 跳拍、0 缺样、`Unobserved=0`）：同轮工作集峰值 **`81,133,568 B`**（≤ 100M）、同轮私有内存峰值 **`56,934,400 B`**（≤ 100M）；`TestWindowsUserSoak` 30.14s / 双用户四设备 / 118 轮 / 472 次同步 / 2 份已校验备份 PASS。详见 [phase-3-performance.md](phase-3-performance.md) |
| **P3-20 最终批次全量回归、实包验收与独立复核** | **已通过（含受限项声明）** | 全仓 56 个非 `app` 包 100% PASS；`internal/app` 8 分片 **936 通过、63 跳过、0 失败**；**14/14 实包验收 + `sandbox/TestReadOnlyCandidate`** 全部真实 PASS（0 SKIP / 0 FAIL）；独立审计 V1 PASS、V2 闭环，详见 [phase-3-final-review.md](phase-3-final-review.md) |

---

## 3. 最终批次全量自动化测试与实包验收汇总（P3-20）

证据目录：`build/tests/phase3-final-20261221-01/`、`build/performance/phase3-final-20261221-01/`、`build/evidence/phase3-final-20261221-01/web-admin/`（历史批次 `build/tests/phase3-20261221/` 与 `build/evidence/phase3-20261221/` 均原样保留）。

| 验证项目 | 结果 | 关键统计与核验内容 | 证据位置 |
|---|---|---|---|
| `git diff --check` & `gofmt` | **PASS** | 0 格式与空白问题 | `build/tests/phase3-final-20261221-01/` |
| Windows / Linux / macOS `go vet` & `go tool mygo vet .` | **PASS** | 全部目标平台 `vet` 通过 | `build/tests/phase3-final-20261221-01/` |
| 跨平台四架构构建（`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`） | **PASS** | 4/4 构建通过 | `build/tests/phase3-final-20261221-01/` |
| `mobile/` 主机测试 + `android/arm64` 编译 | **PASS** | 主机单测与 `android/arm64` 编译全部通过 | `build/tests/phase3-final-20261221-01/` |
| 全仓 56 个非 `app` 包 `go test -count=1` | **PASS** | **56/56 100% 通过**（含新增 `scripts/buildproof/payload_verify_test.go`、`scripts/server/reverse_proxy_test.go`、`scripts/server/linux/tarpack/main_test.go`） | `build/tests/phase3-final-20261221-01/` |
| Windows `internal/app` 8 分片全量回归 | **PASS** | **936 通过、63 跳过、0 失败**（与基线完全一致，0 删测） | `build/tests/phase3-final-20261221-01/` |
| 实包验收（14 项全量） | **PASS（14/14）** | **14 项全部真实 PASS、0 SKIP、0 FAIL**：`TestHeadlessBinary`、`TestAdminBinary`、`TestBackgroundEntry`、`TestManagerLifecycle`、`TestPackagedAccounts`、`TestCloudydBackupRestoreAndOldProtocol`、`TestPackagedRestoreScope`、`TestPackagedRestoreConcurrent`、`TestPackaged`、`TestPackagedFourProfiles`、`TestPackagedWelcomeImport`、`TestPackagedServerLaunch`、`TestTunnelCurrent`、`TestWindowsUserSoak`（30.14s，双用户四设备，118 轮、472 次同步、2 份已校验备份） | `build/tests/phase3-final-20261221-01/` |
| 只读候选包沙盒校验 | **PASS** | `sandbox/TestReadOnlyCandidate` 通过 | `build/tests/phase3-final-20261221-01/` |
| 最终 `cloudyd.exe` Web 管理后台端到端与视觉核查 | **PASS** | 真实 Web 管理后台端到端表单验证全绿 + Edge CDP 实拍 **14 张**完整高清图（登录页/已登录含用户与备份的仪表板/一次性配对码与二维码，亮/暗双主题，`1920×1080` / `1366×768` / `768×1024` / `430×932` / `390×844` / `360×800` 全 6 档视口 `overflow=False`） | `build/evidence/phase3-final-20261221-01/web-admin/` |
| Windows 原生管理器与首次向导最新实拍 | **PASS** | 基于最终 `cloudyd.exe` 导出 **53 张**原生界面截图（`manager-shots` 33 张、`setup-shots` 13 张、`admin-lifecycle-shots` 7 张）；历史 `build/evidence/phase3-20261221/` 全部 53 张旧截图原样保留未删 | `build/evidence/phase3-final-20261221-01/` |
| P3-19 服务端多进程内存预算采样与离线校验 | **PASS** | WS 峰值 **`81,133,568 B`**、Private 峰值 **`56,934,400 B`**，914 样本、0 跳拍、0 缺样、`Unobserved=0`，`-verify` 与三份最终可执行文件 SHA-256 校验通过 | `build/performance/phase3-final-20261221-01/server-measure.{json,log}`、`server-measure-verify.log` |

---

## 4. 最终候选交付物清单

### 4.1 最终交付批次：`build/release/phase3-final-20261221-01/`

- **校验状态**：顶层 **129/129 项** SHA-256 全部一致（含全部 67 张最新实拍截图与证据）；`Windows/` 子目录严格符合 `candidate.ps1` **26 项**契约（均未商业代码签名）。
- **关键资产最终 SHA-256**：
  - `Windows/Installer/Cloudy-Music-Setup.exe`（`40.1 MB`）：`979becc72d8e0493cf3b45c3b493fa70993424817cea8a0c46940f8b68f36d81`（`7z` 独立解包确认 16/16 应用载荷 + 4 NSIS 插件完整，含全部 6 个 `Server/*` 组件）
  - `Windows/Portable/Cloudy-Music-Portable.zip`：`f38ba15ade7dc3e5920b63bc3cde29d50339e6a32512e977d6ce68bb277789d6`（16/16 载荷与安装器及 `Player/` 一致）
  - `Windows/Player/Cloudy Music.exe`：`295813d0a51fe66eb05f9f22f5945f7021c77b19bd2b8b3c66e92c92bfdf2bd0`
  - `Windows/Server/Cloudy Server.exe`（及 `Cloudy-Server.exe`）：`1d43c7bab799adf303e484a26053ab9645a76d444710dc7703174561ad43ce4a`
  - `Windows/Server/cloudyd.exe`：`5cf40f998d645a514bd69163a731a6c7bc395248e171a814df7d1bc0e8863ae9`
  - `Windows/Server/cloudyd-ctl.exe`：`7c0c0a4d814d2a71c80e68d93d1b7de699e9d634f0b277a447428a62ca3520e6`
  - 内嵌前端：`internal/privatecloud/adminweb.html`（`26,870 B`，`71c0bac109622c58cbeb227c94064439a481e419ae4145bd48cb47183161992d`）已逐字节验证内嵌于 Windows `cloudyd.exe` 与 Linux `amd64`/`arm64` `cloudyd`。
- 配套交付 Linux `amd64`/`arm64` 归档包、Docker / Compose 模板、全部 67 张最新实拍截图与部署/校验文档，均经独立审计 V1/V2 复核与 129/129 SHA-256 校验通过。

### 4.2 历史候选批次对照（原样保留）

- `build/release/phase3-candidate-20261221-01/`（32/32 SHA-256 校验清单）为 P3-01 ～ P3-13 首轮收尾候选，作为历史证据完整保留，不作篡改。

---

## 5. 尚未实机验证的环境受限项（待外部环境补测）

以下项目因当前单台 Windows 开发机环境限制，**本轮未实机验证，不得宣称已闭环**：

1. **双物理机验收（E2 / E9）**：当前仅有一台开发机，多设备与双用户测试通过隔离配置与回环网络完成，尚未在两台真实物理机上完成跨机同步、撤权与换机恢复。
2. **真实局域网及公网反代 / 隧道联调**：尚未在真实局域网或公网域名 + 真实 HTTPS 反代 / 外部隧道下执行端到端配对与同步测试。
3. **真实 Linux 主机部署**：宿主机无 Linux 运行环境；Linux `amd64`/`arm64` 归档包与 `systemd` 脚本仅完成交叉编译、`go vet` 与产物打包，尚未在真实 Linux 宿主机实机部署、重启与升级回退验证。
4. **Docker 容器运行与持久化重建**：宿主机无 Docker 运行环境；`Dockerfile` 与 Compose 配置尚未在真实容器中验证构建、持久化挂载、健康检查与重建恢复。
5. **群晖 / 威联通等品牌 NAS 实测**：尚未在群晖、威联通等品牌 NAS 上实机验证容器部署与目录权限行为。
6. **24 小时连续长稳压测（I3）**：本轮仅执行 `30.14 s` 短时并发稳态压测，未运行 24 小时不间断长测。
7. **2 核 2 GiB 参考服务器实测（I2）**：尚未在 2 核 2 GiB 参考云主机规格上（含叠加真实代理进程场景）复测内存与并发表现。
8. **Windows Sandbox 交互安装与卸载向导实测**：宿主机未启用 Windows Sandbox，交互式 NSIS 安装、覆盖升级与卸载界面待在独立沙盒或干净虚拟机中人工复验。
9. **代码签名**：最终候选安装包与二进制均未进行商业代码签名。
10. **非开发者独立走查（H3 / E9）与 `-race` 竞态检测**：尚未由未参与开发的用户独立走通完整流程；本机为 `CGO_ENABLED=0` 且无 `gcc`，未执行 `go test -race`。
