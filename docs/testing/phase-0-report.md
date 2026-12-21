# Cloudy Music 第零阶段最终验收报告

验收日期：2026-12-21 · 代码基线：`main @ dab209d` · 工具链：`go1.27.5 windows/amd64` + `MyGo v0.7.0` + `NSIS v3.13`

## 1. 验收结论

**第零阶段（项目目录规范化与架构准备）已完成，具备进入第一阶段（共享核心抽离与架构整理）的全部条件。**

- 本阶段未执行 `git commit` / `git push` 或任何正式发布操作；未修改 `D:\Cloudy-Sources`；未改动产品功能、界面行为或数据库业务结构；未删除任何历史证据、交付包或备份。
- 已完整保留并整合前序对话未提交的 `docs/ROADMAP.md` 与 `docs/desktop-first.md`（现归类至 `docs/architecture/desktop-first.md`），并在整理前于独立暂存区保存了基线备份。
- 所有本次整理引入的路径变更均已同步更新代码、脚本与文档引用，全量回归验证无任何新增回归。

## 2. 20 项最终验收检查明细（P0-10）

| # | 验收项 | 结果 | 实测证据与说明 |
|---:|---|---|---|
| 1 | Git 工作区变化检查 | **通过** | 所有改动限定于 `docs/`、`scripts/`、`go.mod`、`.github/workflows/test.yml`、`.gitignore`、`README.md`、`AGENTS.md` 及 2 处测试文件文档路径引用；`docs/handoff/round1/` 与 `round2/` 零变更 |
| 2 | 目录规范检查 | **通过** | 已建立 [directory-standard.md](../architecture/directory-standard.md)，无空占位 Go 包，顶层结构清晰 |
| 3 | 文档链接及引用检查 | **通过** | 自动化扫描 `README.md`、`AGENTS.md` 与 `docs/`（排除历史冻结的 `handoff/round1,round2`）全部相对 Markdown 链接，**0 处断链** |
| 4 | Go 模块和依赖检查 | **通过** | 根 `go.mod` 新增 `ignore build`；`go list ./...` 共枚举 53 个合法包，**0 个 `build/` 污染包**（整理前为 12 个） |
| 5 | `go vet` | **通过** | `go vet ./internal/... ./cmd/... ./scripts/...` 退出码 `0` |
| 6 | `MyGo vet` | **通过** | `go tool mygo vet .` 退出码 `0` |
| 7 | 核心模块测试 | **通过** | 全部 51 个非 `app` 包（`internal/*`、`cmd/*`、`scripts/*`，含 `internal/customsource` 读取新路径 `docs/sources/mapped.example.json` 与 `scripts/signedupdate` 读取 `docs/server/windows-server.txt`）全部通过，耗时 37s，日志见 `build/tests/phase0-verify/non-app-test.log` |
| 8 | 播放器完整 8 分片测试 | **通过** | `go run ./scripts/testshard -n 8 -j 4` 全部 8 分片通过：**924 通过、63 跳过、0 失败**（与历史 `v1.0.1-opt-server` 基线完全一致），耗时 6m37s，日志见 `build/tests/phase0-verify/app-testshard.log` |
| 9 | 服务端与管理端测试 | **通过** | `internal/privatecloud`（14.15s）、`internal/serverui`（2.76s）、`cmd/cloudyd`、`cmd/cloudyd-ctl`、`cmd/cloudy-server` 全部通过 |
| 10 | Windows 客户端构建 | **通过** | `go tool mygo build -platform windows/amd64 -o build/desktop/windows/phase0-verify` 通过（41.0s），产出 `Cloudy Music.exe`（36.3 MB）与 NSIS 安装器 `cloudy-music-setup-1.0.0-amd64.exe`（30.0 MB） |
| 11 | Windows 服务端构建 | **通过** | `cmd/cloudyd`、`cmd/cloudyd-ctl`、`cmd/cloudy-server`（`-H=windowsgui`）全部构建通过，输出至 `build/server/phase0-verify/` |
| 12 | Windows 候选包及打包流程验证 | **部分受限（如实记录）** | `mygo build` NSIS 打包与 `scripts/signedupdate` 测试、`scripts/buildproof` 测试均通过；完整 `scripts/windows-candidate.ps1` 与 `scripts/acceptance/candidate.ps1` 依赖 PowerShell 7.3+ (`pwsh`) 及 `7z.exe`，当前终端环境未安装 `pwsh`/`7z`，未伪造执行结果 |
| 13 | Linux x64 / ARM64 交叉构建 | **构建通过 / `vet` 见历史问题** | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64/arm64 go build ./...` 均退出码 `0`；`GOOS=linux go vet` 命中整理前已存在的历史测试标签问题（见第 3 节） |
| 14 | macOS Intel / Apple Silicon 交叉构建 | **构建通过 / `vet` 见历史问题** | `CGO_ENABLED=0 GOOS=darwin GOARCH=amd64/arm64 go build ./...` 均退出码 `0`；`GOOS=darwin go vet` 命中同一历史测试标签问题 |
| 15 | 移动端共享模块检查 | **主机通过 / Android 交叉见历史问题** | `mobile/` 下 `go vet ./...` 与 `go test -count=1 ./...`（`mobile/client` 0.171s）均通过；`GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build ./client` 命中整理前已存在的历史 `!android` 标签问题（见第 3 节） |
| 16 | 新路径错误检查 | **通过** | 所有已移动的 `docs/sources/mapped.example.json`、`docs/server/windows-server.txt`、`docs/testing/acceptance.md`、`docs/desktop/ui.md` 均已同步更新调用方并通过对应测试 |
| 17 | 误改功能逻辑检查 | **通过** | 除 `internal/customsource/mapped_test.go:61` 路径更新、`internal/app/playlist_import_frames_test.go:16` 注释更新与 `scripts/signedupdate` 路径更新外，零业务源码改动 |
| 18 | 文件、测试与历史证据完整性 | **通过** | `build/` 顶层 101 项无损归类至 14 个清晰目录（保留 6 个硬引用/恢复备份目录原位），零文件删除；`docs/handoff/round1,round2` 零改动 |
| 19 | 临时构建目录防污染检查 | **通过** | 根 `go.mod` 的 `ignore build` + 脚本临时目录收敛至 `build/temp/` + `gofmt -l main.go cmd internal scripts` 三重隔离生效 |
| 20 | 主代理最终独立复核 | **通过** | 主代理亲自复核了 `git status`、全部链接检查、Go/MyGo 检查日志与跨平台输出 |

## 3. 历史问题与本次整理的明确区分

以下 3 项均为**整理前 `dab209d` 基线已存在的历史问题**，非第零阶段引入；按本阶段禁止擅改业务/既有逻辑的要求如实登记，留待第一阶段或专项修复：

1. **Linux / macOS `go vet` 失败（历史测试标签遗漏）**：`internal/app/private_sync_round5_test.go:37` 引用了仅定义在 `cloud_cred_windows.go` 中的 `protectBytesHook`，因缺少 `//go:build windows` 导致跨平台 `go vet` 失败（主包 `go build ./...` 正常）。
2. **`android/arm64` 交叉构建失败（历史构建标签错位）**：`internal/privatecloud/packages_client.go:33` 引用了定义在 `//go:build !android` 服务端文件中的 `PackageInfo`，导致 `mobile/client` 针对 `android/arm64` 编译报错（Windows 主机测试正常）。
3. **`gofmt` 历史格式差异（1 处）**：`internal/app/icons.go` 在整理前即存在 1 处未 `gofmt` 格式差异；未做无关修改。另 `internal/automix/beats.go:3` 注释中引用了不存在的 `docs/automix-models.md`（历史遗留注释）。

## 4. 环境限制说明

- **PowerShell 7 (`pwsh`) 与 `7z.exe` 缺失**：当前 Windows 终端仅提供 Windows PowerShell 5.1，未检测到 `pwsh.exe` 与 `7z.exe`，因此未直接运行要求 `#requires -Version 7.3` 的 `scripts/windows-candidate.ps1` 与 `scripts/acceptance/candidate.ps1`。已通过 `go tool mygo build -platform windows/amd64` 实测生成桌面程序与 NSIS 安装器，并跑通 `scripts/buildproof`、`scripts/signedupdate` 与 `scripts/acceptance` 的 Go 单测。
- **Linux / macOS / Android 实机未测**：本机为 Windows amd64，Linux/macOS 仅验证了 `CGO_ENABLED=0` 交叉构建，未执行实机播放与系统集成测试；Android 缺 SDK/NDK/Gradle，未构建 APK。
- **Andrej Karpathy Skills 说明**：当前 Antigravity 环境中未安装 `andrej-karpathy-skills:karpathy-guidelines` 技能文件，已按其核心原则（先读后改、保持简洁、最小必要改动、实测验证）直接执行，未虚报已调用技能文件。

## 5. 完成标准逐项核对

- [x] 项目目录职责明确
- [x] 目录规范已经正式记录（[directory-standard.md](../architecture/directory-standard.md)）
- [x] `docs` 文档分类和导航完成（[docs/README.md](../README.md)）
- [x] 所有受影响的有效文档引用已修复（0 断链）
- [x] `build` 新产物输出规范已经落实
- [x] 历史产物完成安全归类或明确保留位置（零删除）
- [x] 构建临时文件不会污染主模块（`go.mod` `ignore build`，0 污染包）
- [x] 源码依赖及共享模块审计完成（[project-audit.md](../architecture/project-audit.md)）
- [x] 跨平台兼容性矩阵完成（[platform-matrix.md](../architecture/platform-matrix.md)）
- [x] 第一阶段详细任务清单完成（[core-extraction-plan.md](../architecture/core-extraction-plan.md)）
- [x] 项目级 `AGENTS.md` 已更新（[AGENTS.md](../../AGENTS.md)）
- [x] 开发总计划和进度记录已更新（[ROADMAP.md](../ROADMAP.md)、[progress.md](../progress.md)）
- [x] 现有功能未因目录整理而发生回归（核心包全绿 + `internal/app` 924/63/0）
- [x] 当前环境可以完成的测试和构建均已执行
- [x] 未完成事项、风险及环境限制已明确记录
- [x] 没有丢失用户数据与已有工作
- [x] 主代理完成最终独立复核
