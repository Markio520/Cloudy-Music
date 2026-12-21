# Cloudy Music 第三阶段最终验收报告

验收日期：2026-12-21 · 起始基线：`main @ 06888e0`（继第二阶段 `9e0b4ce`、提交前缀规范化及 3 笔第三阶段前工作区功能提交之后）· 工具链：`go1.27.5 windows/amd64` + `MyGo v0.7.0` + `NSIS v3.13`

配套文档：[问题与体检台账](phase-3-audit.md) · [服务端性能实测](phase-3-performance.md) · [部署总览](../deployment/README.md) · [进度台账](../progress.md)

---

## 1. 验收结论

**第三阶段（私人云与服务端完善，P3-01 ～ P3-13）全部本机可执行开发、打包、自动化回归与性能采样任务已完成；代码层面已发现的全部 33 项缺陷（P0: 1、P1: 9、P2: 15、P3: 6 及 2 项既有工作区回归）均已修复并复测归零，多进程内存硬性预算（≤ 100,000,000 字节）实测双项达标。**

同时，按项目「实事求是、不将编译通过写成平台可用」红线，本报告**明确区分本机已完成验证项与宿主机环境受限待验证项**：涉及双物理机真实网络、Linux/Docker/NAS 实机运行、24 小时连续长稳、非开发者独立走查、`-race` 与 Windows Sandbox 交互式安装向导等项，已全部列入第 5 节待补测清单，在对应环境就绪后补验闭环。

- **协作红线核查**：未执行 `git commit` / `git push` 或任何正式发布标签/推送；未修改 `D:\Cloudy-Sources`；保持播放器完全离线独立运行能力与私人云可选边界；服务端未引入远程脚本执行、网页听歌或媒体转发能力；未删除任何历史测试或证据。

---

## 2. 阶段专项完成情况总览（P3-01 ～ P3-13）

| 专项范围 | 状态 | 核心交付与实测证据 |
|---|---|---|
| **P3-01 全面体检与缺陷台账** | **已验证** | 盘点私人云服务端、Web 管理端、Windows 管理器、桌面同步客户端及跨平台部署，定位并修复 31 项审计缺陷（P0: 1 / P1: 9 / P2: 15 / P3: 6）+ 2 项回归捕获的既有工作区缺陷，详见 [phase-3-audit.md](phase-3-audit.md) |
| **服务端核心与安全边界（`internal/privatecloud`、`cmd/cloudyd`、`cmd/cloudyd-ctl`）** | **已自动化测试** | 放行 `::1` 并提供显式 `-allow-non-loopback`（强制配 `https://` `-base`）；新增 `/healthz`（`-tunnel` 排除）；新增 `CLOUDYD_*` 环境变量、`-admin-password-file` 与 `-log-stdout`；实现 `Shutdown(ctx)` 优雅关停与只读 `dbRW.RLock()`；`-stop` 等待 `control.json` 清除；补齐 `backupLoop` 错误日志、`profiles`/`accounts` 指纹、Linux/macOS `Getrusage`/`Statfs` 与登录/注册信号量公平性 |
| **内置 Web 管理端（`adminweb.go` / `adminweb.html`）** | **已实机浏览器验证（本机回环）** | 批量查询优化、用户分页、共享包元数据展示、`/` 自动重定向、360px 窄屏登录边距修复与平台无关恢复指引；真实 Chromium 浏览器覆盖 6 档视口（`1920x1080`、`1366x768`、`768x1024`、`430x932`、`390x844`、`360x800` 及 `login-360x800`）留存 7 张实拍截图（`build/evidence/phase3-20261221/webadmin-shots/`） |
| **Windows 独立管理器与首次向导（`internal/serverui`）** | **已自动化测试 + 截图核查** | 向导新增目录写权限/剩余空间预检与目录错误回退 Step 1；概览页补齐版本、最近同步时间、同步 URL/范围、数据目录、最新备份、可用磁盘、守护进程内存与日志告警；补齐二维码无障碍标签、反代模板禁止管理端口、`compactNav` 状态角标、`faint` 对比度/焦点环及启动前校验与超时清理；`internal/serverui` 全量打包测试 PASS（46 张 PNG：`manager-shots/` 33 张 + `setup-shots/` 13 张） |
| **桌面同步客户端与换机恢复（`internal/app`、`internal/syncclient`）** | **已自动化测试 + 实包验证** | 永久同步错误哨兵（`ErrCursorRollback`/`ErrScopeDamaged`/`ErrReconfirmRequired`）停止无效重试；新增排序停滞保护；`confirmRemoteResume` 复用 `trackFromCloudSong`；跨平台 `location.json` 检测；统一 `resetDisconnected`；「取消恢复」保留预览；`restore_conflict` 自动同步；外观备份归入 `backups/`；三段式 UX 错误文案；修复 `plainRow` 无障碍按钮嵌套，**彻底解决第二阶段遗留的 `TestPackagedWelcomeImport` 失败** |
| **Linux / Docker / NAS 部署资产与打包** | **已编译通过 / 打包完成（待目标机实测）** | 新增 `Dockerfile`、`.dockerignore`、`docker-compose.example.yml`、`cloudy-server.service`、`cloudy-server.env.example`、`manage-server.sh`、`build-linux-packages.ps1`；交叉编译打包 `cloudy-server-linux-amd64.tar.gz` 与 `cloudy-server-linux-arm64.tar.gz` 并写入 `SHA256SUMS.txt`；补齐 `windows-candidate.ps1` 临时目录清理 |
| **P3-12 服务端性能与 100 MB 硬预算** | **已在本机实测达标（24h 与参考 ECS 待补）** | `scripts/server/measure` + `-verify` 891 样本（10 ms 间隔、0 跳拍、0 缺样、0 空轮）：同轮工作集峰值 **`80,785,408 B`**（≤ 100M）、同轮私有内存峰值 **`55,468,032 B`**（≤ 100M）；`TestWindowsUserSoak` 30.17s / 2 用户 4 设备 / 117 轮 / 468 次同步 / 2 次已校验备份 PASS。详见 [phase-3-performance.md](phase-3-performance.md) |
| **P3-13 全量回归、实包验收与候选包交付** | **已通过（含受限项声明）** | 56 个非 `app` 包 100% PASS；`internal/app` 8 分片 **936 通过、63 跳过、0 失败**；全部 10 项实包验收（含 `TestPackagedWelcomeImport` 与 `TestTunnelCurrent`）PASS；生成完整候选包 `build/release/phase3-candidate-20261221-01/`（32/32 SHA-256 校验清单） |

---

## 3. 全量自动化测试与实包验收汇总

| 验证项目 | 结果 | 关键统计 | 证据日志 |
|---|---|---|---|
| `git diff --check` & `gofmt -l main.go cmd internal scripts` | **PASS** | `GOFMT_CLEAN`，0 格式差异 | `build/tests/phase3-20261221/static-and-cross.log` |
| Windows `go vet` & `go tool mygo vet .` | **PASS** | `VET_WIN=0`、`MYGO_VET=0` | `build/tests/phase3-20261221/static-and-cross.log` |
| 跨平台 `go vet` & `go build`（`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`） | **PASS** | 4/4 `vet=0 build=0` | `build/tests/phase3-20261221/static-and-cross.log` |
| `mobile/` 主机 `vet`/`test` + `android/arm64` 编译 | **PASS** | `vet=0 test=0 android_arm64_build=0` | `build/tests/phase3-20261221/static-and-cross.log` |
| 全部 56 个非 `app` 包 `go test` | **PASS** | **56/56 100% 通过**（含 `internal/privatecloud` 16.641s、`internal/player` 22.904s、`internal/serverui` 2.005s、`internal/syncclient` 0.471s） | `build/tests/phase3-20261221/full-nonapp.log` |
| Windows `internal/app` 8 分片全量回归（修复 2 项既有工作区回归后复测） | **PASS** | **936 通过、63 跳过、0 失败**（合计 999 项，较第二阶段基线 929 新增 7 项通过，0 删测） | `build/tests/phase3-20261221/full-app-8shard-recheck.log` |
| `internal/serverui` 打包管理器测试与截图 | **PASS** | 全量 3.799s 通过；产出 **46 张 PNG**（`manager-shots/` 33 张 + `setup-shots/` 13 张） | `build/tests/phase3-20261221/manager-packaged.log` |
| 实包客户端与向导验收（`scripts/acceptance` 第 1 组） | **PASS（6/6）** | `TestPackagedAccounts`（0.30s）、`TestPackaged`（4.85s）、`TestPackagedRestoreScope`（6.44s）、`TestPackagedRestoreConcurrent`（7.49s）、`TestPackagedServerLaunch`（5.66s）、**`TestPackagedWelcomeImport`（15.95s）** 全部通过（合计 40.795s） | `build/tests/phase3-20261221/acceptance-packaged.log` |
| 实包服务端、并发长稳与隧道安全验收（`scripts/acceptance` 第 2 组） | **PASS（4/4）** | `TestCloudydBackupRestoreAndOldProtocol`（0.39s）、`TestWindowsUserSoak`（30.25s，117 轮/468 请求/2 校验备份）、`TestPackagedFourProfiles`（5.20s）、`TestTunnelCurrent`（0.26s，TLS/错 Host/越权/撤权验证）全部通过（合计 36.196s） | `build/tests/phase3-20261221/acceptance-server-soak.log` |
| 真实 Chromium 浏览器 Web 管理端 6 档视口核查 | **PASS** | 覆盖 `1920x1080`～`360x800` 及登录页，产出 **7 张 PNG** | `build/evidence/phase3-20261221/webadmin-shots/` |
| 服务端多进程内存预算采样与离线校验 | **PASS** | WS 峰值 `80,785,408 B`、Private 峰值 `55,468,032 B`，891 样本、0 跳拍、0 空轮、3 份可执行文件 SHA-256 校验通过 | `build/performance/phase3-20261221/server-measure.log`、`server-measure-verify.log` |

---

## 4. 候选交付物清单

候选包根目录：`build/release/phase3-candidate-20261221-01/`（未商业签名，32/32 文件已写入 `SHA256SUMS.txt`）：

- **Windows 播放器与安装包**：
  - `Player/Cloudy Music.exe`（`38,212,608 B`，含随附 `Player/server/`、`fonts/`、`licenses/`）
  - `Installer/Cloudy-Music-Setup.exe`（`31,503,879 B`，NSIS v3.13）
  - `Portable/Cloudy-Music-Portable.zip`（`55,654,326 B`）
- **独立 Cloudy Server（Windows）**：
  - `Server/Cloudy-Server-Windows.zip`（`13,950,716 B`）
  - 解压目录内含 `Cloudy Server.exe`（`17,571,328 B`）、`cloudyd.exe`（`12,955,136 B`）、`cloudyd-ctl.exe`（`2,420,736 B`）、`LICENSE`、`README.txt`、`SHA256SUMS.txt`
- **独立 Cloudy Server（Linux 无界面归档包）**：
  - `Linux/cloudy-server-linux-amd64.tar.gz`（`6,428,074 B`）
  - `Linux/cloudy-server-linux-arm64.tar.gz`（`5,934,698 B`）
- **Docker / Compose 部署模板**：
  - `Docker/Dockerfile`、`Docker/.dockerignore`、`Docker/docker-compose.example.yml`
- **校验与说明文档**：
  - `SHA256SUMS.txt`、`Evidence/USAGE.md`、`Evidence/KNOWN-ISSUES.md`

---

## 5. 未验证项与环境受限说明（待外部环境补测）

以下项目因当前单台 Windows 开发机环境限制，**本轮未实机验证，不得宣称已闭环**：

1. **双物理机实机验收（E2 / E9）**：当前仅有一台开发机，多设备与双用户测试通过隔离配置与回环网络完成，尚未在两台真实物理机上完成跨机同步、撤权与换机恢复。
2. **真实局域网与外部公网入口**：未在真实局域网或公网域名 + 真实 HTTPS 反代 / 外部隧道（含非 Cloudflare 路径）下执行端到端配对与同步测试。
3. **Linux / Docker / WSL / NAS 实机运行（L1 实机项）**：宿主机无 Linux、Docker、WSL 或 NAS 运行环境；Linux `amd64`/`arm64` 归档包与 Docker/systemd 模板仅完成交叉编译、`go vet` 与产物打包，尚未在真实 Linux/容器/NAS 上验证安装、持久化重启、容器重建、更新与回退。
4. **24 小时连续长稳压测（I3）与 2C/2GiB 参考机内存复测（I2）**：本轮仅执行 30.17s 短时并发压测与开发机 10 ms 采样，未运行 24 小时不间断长测，也未在 2 核 2 GiB ECS 规格上叠加真实代理进程复测。
5. **非开发者独立走查（H3 / E9）**：尚未由未参与开发的用户独立走通下载安装、首配、服务端导出与老用户迁移。
6. **竞态检测（`-race`）**：本机为 `CGO_ENABLED=0` 且未安装 `gcc`，未执行 `go test -race`。
7. **Windows Sandbox NSIS GUI 安装/覆盖升级/卸载向导**：宿主机未启用 Windows Sandbox，交互式 NSIS 安装/卸载界面待在独立沙盒或干净虚拟机中人工复验。
