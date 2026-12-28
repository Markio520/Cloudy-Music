# Cloudy Music 文档导航

欢迎来到 Cloudy Music 文档中心。本页是项目全部文档的统一入口，按「项目定位 → 开发规划 → 架构与规范 → 专项手册 → 测试与交付 → 历史交接」组织。

**2026-12-28 · R8 审计返修与双端歌词动效**　[本轮报告](testing/lyrics-20261228.md) · [时序契约](architecture/lyric-motion.md) · [追加实测清单](testing/lyrics-live-20261228.md)。仅离线工程复核，所有平台均待实测。

**2026-12-27 · Cloudy 产品体验精修**　[九个目标与构件](testing/polish-20261227.md) · [用户流程](testing/polish-flows-20261227.md) · [三轮视觉对照](testing/polish-visual-20261227.md) · [微基准](testing/polish-performance-20261227.md) · [问题与证据](testing/polish-issues-20261227.md) · [后续实测](testing/polish-live-20261227.md)。本机选包和图集入口为 `build/release/polish-20261227-112042-r8/index.html`。当前仅供离线工程复核，所有平台均待实测。

**2026-12-26 上轮未发布候选**　[全平台离线验收与构件索引](testing/readiness-20261226.md) · [下一轮实测清单](testing/readiness-live-20261226.md)。本机入口为 `build/release/ready-20261227-053839/index.html`。本批所有目标均未实测。

**2026-12-26 上一轮 R3 与兼容补验**（报告中的 build 目录和验收附件仅在构建机器上可用）　[全平台交接与体验入口](testing/quality-20261226.md) · [Windows](testing/windows-visual-20261226.md) · [Android](testing/android-quality-20261226.md) · [Cloudy Server](testing/server-quality-20261226.md) · [桌面跨平台](architecture/platform-matrix.md)

## 1. 快速了解项目

- **项目是什么**：独立维护的本地无损音乐播放器，Windows 端基于 Go 与 MyGo，当前优先完善 Android 客户端。播放器可完全离线独立运行，私人云（Cloudy Server）始终可选。详见 [最终产品形态](product-scope.md) 与仓库根目录 [README.md](../README.md)。
- **开发规范与协作约定**：长期工程与协作红线见根目录 [AGENTS.md](../AGENTS.md)。
- **当前开发到哪里**：真实进度与验收台账见 [进度与验收台账](progress.md)。
- **下一步做什么**：正式阶段顺序（第零阶段至第六阶段）与 A～L 专项验收见 [开发总计划](ROADMAP.md)。

## 2. 架构与目录规范（`docs/architecture/`）

| 文档 | 内容说明 |
|---|---|
| [共享业务核心架构（Shared Core）](architecture/shared-core.md) | 第一阶段完成后的共享核心分层、模块职责、零 `mygo` 边界与移动端复用就绪度 |
| [项目目录与文件命名规范](architecture/directory-standard.md) | 仓库目录职责、允许/禁止放入的文件、测试与构建产物边界、Git 排除规则 |
| [项目源码结构与模块审计](architecture/project-audit.md) | Go 模块、包依赖图、`internal/app` 职责拆解、孤立包与耦合风险盘点 |
| [桌面优先与共享核心规划](architecture/desktop-first.md) | 桌面三端共用架构、共享 Go 业务规则边界与渐进式抽离原则 |
| [第一阶段共享核心抽离清单](architecture/core-extraction-plan.md) | 15 项核心能力归属、候选包评估、依赖风险与第一阶段实施顺序 |
| [歌词动效跨端时序契约](architecture/lyric-motion.md) | 六种歌词动效的参数、优先级、帧调度和绘制接口，桌面与 Android 共用一份样本 |
| [跨平台兼容性与风险矩阵](architecture/platform-matrix.md) | Windows / Linux / macOS / Android / iOS 七端能力现状、构建与实机验证矩阵 |

## 3. 桌面端手册（`docs/desktop/`）

| 文档 | 内容说明 |
|---|---|
| [Windows 客户端使用指南](desktop/windows-guide.md) | Windows 端安装/便携运行、离线无损本地曲库、音源导入、播放与快捷键说明 |
| [MyGo 界面与视觉规范](desktop/ui.md) | 桌面端布局、主题、圆角、玻璃与动效约束 |
| [旧库副本迁移指南](desktop/migration.md) | Windows 离线迁移旧版 `library.sqlite` 的方法与保护机制 |
| [签名软件更新说明](desktop/updates.md) | 签名更新、随包 Server 升级与隔离回退验证流程 |

## 4. 私人云与服务端（`docs/server/` 与 `docs/deployment/`）

| 文档 | 内容说明 |
|---|---|
| [私人云使用与验收指南](server/private-cloud.md) | 首次配对、独立 Cloudy Server、多用户与设备管理、同步范围与备份恢复 |
| [服务端架构与组件职责](server/server-architecture.md) | `cloudyd` / `cloudyd-ctl` / `Cloudy Server` 职责边界、数据存储、健康检查与离线独立约束 |
| [用户、个人空间、设备与权限管理](server/user-and-device.md) | 管理员与成员权限隔离、注册邀请与设备配对、配额与撤权机制 |
| [同步范围、冲突处理与离线恢复](server/sync-and-conflicts.md) | 默认与可选同步项、跨来源曲目标识、冲突副本、永久错误停重试与换机恢复 |
| [备份、恢复与灾难恢复流程](server/backup-and-restore.md) | 在线热备份、完整性与回放校验、整库与个人空间恢复及回退边界 |
| [网页管理后台使用说明](server/web-admin.md) | 内嵌零 JS 网页管理后台、安全访问控制、分页与桌面/手机视口适配 |
| [Windows 服务端随包说明](server/windows-server.txt) | 打包进独立 Cloudy Server ZIP 的用户纯文本说明（构建脚本直接引用） |
| [部署与运维入口](deployment/README.md) | 汇总 Windows、Linux、Docker/Compose、NAS 部署指南与回滚手册 |

## 5. 音源与扩展体系（`docs/sources/`）

| 文档 | 内容说明 |
|---|---|
| [声明式音源包规范 v1](sources/sourcepack.md) | 音源包格式、签名工具与安装权限校验 |
| [声明式音源包规范 v2](sources/sourcepack-v2.md) | 多子源、聚合清单与自动更新规范 |
| [受限 LX 脚本兼容说明](sources/lx-prototype.md) | Windows x64 独立进程隔离范围、事件矩阵与安全边界 |
| [可信桥接组件分发规范](sources/bridge-component.md) | Ed25519 签名清单与本地桥接二进制分发校验 |
| [私人音乐服务器接入指南](sources/private-libraries.md) | 手动连接自建曲库的配置说明 |
| [自定义映射音源示例](sources/mapped.example.json) | 映射接口 JSON 配置示例（供用户参考与 `internal/customsource` 单元测试使用） |
| [历史内置适配器审查](sources/adapter-audit.md) | 早期内置适配器的清理与不迁移记录 |

## 6. 移动端（`docs/mobile/`）

| 文档 | 内容说明 |
|---|---|
| [Android 构建与使用指南](mobile/android.md) | Kotlin、Compose、Media3 与 Go AAR，离线使用、私人云、打包和实测范围 |
| [Android 更新日志](mobile/android-changelog.md) | 随 APK 附带，关于 → 更新日志 显示的版本说明 |
| [第二轮功能清单](testing/android-round2-checklist.md) | 播放、队列、下载、曲库、歌单、音效与系统集成 |
| [第三轮审计与验收矩阵](testing/android-round3-checklist.md) | 上轮 31 项、38 个问题、本轮 46 项结论及尚未验证项 |

## 7. 测试、验收与构建（`docs/testing/`）

| 文档 | 内容说明 |
|---|---|
| [Windows 隔离验收指南](testing/acceptance.md) | 干净检出构建、清单核对、实包体验、沙盒验收与早期 MCP 记录 |
| [Cloudy 双端体验整改执行指令](testing/desktop-android-ux-remediation.md) | 两轮审查发现、修复范围、对照用例及交付要求，实际完成情况以进度台账为准 |
| [第零阶段验收报告](testing/phase-0-report.md) | 目录规范化、构建隔离、跨平台检查与第零阶段完整验证结果 |
| [第一阶段验收报告](testing/phase-1-report.md) | 共享核心抽离、跨平台历史修复、全量回归与第一阶段完整验证结果 |
| [第二阶段问题与体检台账](testing/phase-2-audit.md) | 第二阶段 Windows 客户端全面体检发现的 21 项缺陷分级、根因、修复与复测记录 |
| [第二阶段性能基线与优化对比](testing/phase-2-performance.md) | 下载队列零分配、逐字歌词热路径、客户端内存与 5k/100k 大曲库前后对照实测 |
| [第二阶段最终验收报告](testing/phase-2-report.md) | 第二阶段 12 个专项验收结论、全量回归统计、候选包摘要与跨平台复测汇总 |
| [第三阶段问题与体检台账](testing/phase-3-audit.md) | 第三阶段私人云与服务端全面体检发现的 31 项问题分级、根因、修复与复测记录 |
| [第三阶段服务端性能与资源预算实测](testing/phase-3-performance.md) | 多进程合计 100,000,000 字节硬性预算实测（最终批次工作集 81,133,568 B / 私有 56,934,400 B）与压测记录 |
| [第三阶段最终验收报告](testing/phase-3-report.md) | 第三阶段 13 个专项验收结论、实包与浏览器验收证据、受限未测项与第四阶段就绪评估 |
| [第三阶段收尾最终独立复核报告](testing/phase-3-final-review.md) | P3-14～P3-20 交付缺陷修复（安装器载荷、统一快照构建、Docker/NAS/反代、Linux 权限）、双路独立审计与最终交付摘要 |

### 常用本地检查与构建命令（仓库根目录）

```powershell
# 代码格式与静态检查（不扫描 build/）
gofmt -l main.go cmd internal scripts
go vet ./internal/... ./cmd/... ./scripts/...
go tool mygo vet .

# 非 app 核心包与服务端测试
go test ./cmd/... ./scripts/... ./internal/customsource ./internal/sourcepack ./internal/privatecloud

# 播放器 8 分片回归测试
go run ./scripts/testshard

# Windows 桌面端本地构建（输出至 build/desktop/windows/）
go tool mygo build -platform windows/amd64 -o build/desktop/windows/dev
```

## 8. 开源署名与历史交接

- [来源与第三方许可](credits.md)：保留原作及各贡献者版权说明与第三方依赖许可（与 `resources/licenses/credits.md` 一致）。
- [隐私政策](legal/隐私政策.md) · [用户协议](legal/用户协议.md)：Android 首次启动同意与 关于 页显示的文本；与根目录 `LICENSE`、`credits.md`、Android 更新日志一起由构建任务 `bundleDocs` 复制进 APK，仓库内不另存副本。
- [历史交接与证据索引](handoff/README.md) · [验收行为矩阵](handoff/TESTS.md)：保留历史审查轮次（`handoff/round1/`、`handoff/round2/`）原始证据，不得改写历史结论与校验摘要。
