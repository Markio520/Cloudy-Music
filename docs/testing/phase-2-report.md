# Cloudy Music 第二阶段最终验收报告

验收日期：2026-12-21 · 起始基线：`main @ 6033a53` · 工具链：`go1.27.5 windows/amd64` + `MyGo v0.7.0` + `NSIS v3.13`

配套文档：[问题与体检台账](phase-2-audit.md) · [性能基线与优化对比](phase-2-performance.md) · [Windows 使用指南](../desktop/windows-guide.md) · [进度台账](../progress.md)

---

## 1. 验收结论

**第二阶段（Windows 客户端全面完善与体验优化，P2-01 ～ P2-12）全部可执行任务已完成，交付可独立运行的 Windows x64 候选版本，无已知阻断级缺陷，具备进入第三阶段（私人云与服务端完善）的条件。**

- 本阶段严格遵守协作红线：未执行 `git commit` / `git push` 或任何正式发布/签名操作；未修改 `D:\Cloudy-Sources`（`git status` 完全干净）；未变更 SQLite v5 业务结构与 v0→v5 迁移；未删除任何既有测试或历史证据；未在共享核心包引入 `mygo` 依赖。
- 独立代码与证据复核子代理（Subagent F）已完成全量 diff、架构纯度、数据兼容性、测试完整性与候选包 26/26 SHA-256 核验，结论 **PASS WITH NOTES**（0 阻断项；明确标注 2 项未修改区域的既有测试波动/失败与 1 项缺夹具跳过项，均在本报告中如实披露）。

---

## 2. 十二个专项逐项验收结果（P2-01 ～ P2-12）

| 专项 | 状态 | 核心交付与实测证据 |
|---|---|---|
| **P2-01 全面体检与第一阶段遗留问题** | **通过** | 修复两项已知遗留问题（下载队列 `jobQueue` 零分配重构 + AAC `TestADTSRepeatedRewind` P0 根因彻底修复）；共发现并修复 21 处代码缺陷（P0: 1, P1: 4, P2: 10, P3: 6） |
| **P2-02 播放与音频稳定性** | **通过** | 根治 `mf_windows.go` COM 调用 `//go:uintptrescapes` 栈逃逸丢帧（P0）；修复 `goStream` 并发互斥锁、`dl.totalSize()` 竞态、`Player.Restore` 负值清洗与 `checkedStream.Err()` 空安全。AAC 压测（空闲 30 + 扩展 200 + 并发 GC 800 轮 + 4 进程 80 轮）全部 **0 失败**；`internal/player` 269 通过、0 失败；实包 `TestPackagedADTSRewind` 通过 |
| **P2-03 音源、搜索与播放解析** | **通过** | 修复 `SearchPlayableFor` 来源名回退、`playlistimport.Classify` 2000ms 分桶边界拆裂与缺失元数据合并、`BaseTitle` UTF-8 括号切片；保持 `purity_test.go` 纯标准库白名单；实包 `TestPackagedLX`（无 Node 环境）通过 |
| **P2-04 本地音乐与曲库管理** | **通过** | 修复 FLAC 图片类型大端 32 位解析（恢复主封面识别）、0 字节元数据块、时长 `int64` 溢出、截断 ID3v2 越界保护与 UTF-16BE 解码；5,000 与 100,000 路径建库/重启/断盘保护/重连/自动刷新全绿 |
| **P2-05 收藏、歌单、历史与下载** | **通过** | 重构 `internal/app/jobqueue.go` 直接嵌入 `download.JobQueue`（1,000 失败任务只读查询从 `401,408 B/op` 降至 **`0 B/op`**）；修复 `JobQueue.Restore` 切片别名、`COM4-9`/`LPT4-9` 设备名转义与 `GroupDigits` 负数格式 |
| **P2-06 每日推荐与私人 FM** | **通过** | 修复推荐英文词边界误判（`Alive`/`Deliver`/`Discover`/`Adjust` 不再误判为翻唱/现场）；修复 `FMState.Ensure` 耗尽态重复计算与停用音源/非无损回流；保留既有权重与确定性测试 |
| **P2-07 歌词、封面与正在播放** | **通过** | 优化 `lyric_sweep.go` 60 FPS 逐字歌词 `sweepFor` 缓存命中至 **0 allocs/op**；`TestNowPlayingFrameBudget` 及歌词/正在播放渲染测试全部通过 |
| **P2-08 Windows 系统集成** | **通过** | 修复退出流程显式注销全局快捷键、停止桌面歌词与本地目录监视、暂停播放释放音频设备及立即销毁托盘弹层；清理空 `MRUList`；实包 `TestPackagedServerLaunch` 验证不误杀独立 Cloudy Server |
| **P2-09 全局 UI 与实际交互** | **通过** | 核查深浅色与窄宽窗渲染，修复深色模式 `motionOff` 下设置分类图标/关闭按钮/分段控件暗字问题（已留存修复后实拍截图 `ui-after/`，旧截图已清理）；修复跑马灯 `motionOff` 遵循与死提示；`TestCornersKeepToFour` / `TestMenusHaveIconsOrNone` / `TestHoversTakeTheSet` 全部通过 |
| **P2-10 性能实测与优化** | **通过** | 完成修改前后同机串行对照：下载队列只读查询提速最高 120,000× 且零分配；桌面客户端全生命周期工作集峰值 `102.83 MiB` → **`100.81 MiB`**（远低于历史 674 MB 峰值）；播放 3s CPU `156.25ms` → `62.50ms`。详见 [phase-2-performance.md](phase-2-performance.md) |
| **P2-11 大型曲库与稳定性** | **通过** | 实包验证 5,000 与 100,000 合成 FLAC 路径（首次/重启/断盘/重连/2 次实时目录监听自动刷新全绿，0 缺样、0 共享冲突）；未运行 24 小时不间断长测（如实标明未测） |
| **P2-12 Windows 构建与安装验收** | **通过（含沙盒受限说明）** | 基于第二阶段最新工作区构建完整候选交付包（播放器、NSIS v3.13 安装器、便携 ZIP、独立服务端与 26/26 SHA-256 清单）；便携版中文+空格路径解压运行通过；实包 `TestPackaged` / `ServerLaunch` / `RestoreScope` / `RestoreConcurrent` / `LX` / `ADTSRewind` 及 `scripts/signedupdate`、`cmd/cloudyd` 全部通过。宿主未启用 Windows Sandbox，交互安装/卸载向导留待独立沙盒复验 |

---

## 3. 全量自动化测试与跨平台复测汇总

| 验证项目 | 结果 | 证据日志 |
|---|---|---|
| `git diff --check` & `gofmt -l main.go cmd internal scripts` | **PASS**（0 错、0 差异） | `build/tests/phase2-20261221/cross-platform-and-vet.log` |
| 8 个共享核心包零 `mygo` 传递依赖 | **PASS**（`0` 处依赖） | `build/tests/phase2-20261221/cross-platform-and-vet.log` |
| Windows / Linux / macOS `go vet` & `go tool mygo vet .` | **PASS**（4/4 通过） | `build/tests/phase2-20261221/cross-platform-and-vet.log` |
| 全部 54 个非 `app` 包 `go test -count=1` | **53 首轮通过 + 1 单跑复测通过**（`cmd/bridgepack/TestConcurrentPublication` 并行首轮遇 Windows 共享冲突，单跑 `0.395s` 通过；`internal/player` 并行 0 波动通过） | `build/tests/phase2-20261221/full-nonapp.log`、`bridgepack-recheck.log` |
| Windows `internal/app` 8 分片全量回归（`testshard -n 8 -j 4`） | **PASS：929 通过、63 跳过、0 失败**（较第一阶段基线 924 新增 5 项通过，0 删测、0 新增跳过） | `build/tests/phase2-20261221/full-app-8shard.log` |
| 播放引擎专项 + AAC 并发/并行压测 | **PASS**（`internal/player` 269 通过、0 失败、1 跳过；AAC 压测合计 1,110 轮 0 失败） | `build/tests/phase2-20261221/subagent-a-player.log` |
| 下载队列零分配回归与基准 | **PASS**（0/100/1000 失败任务均 `0 B/op, 0 allocs/op`） | `build/performance/phase2-20261221/jobqueue-after-bench.log` |
| 实包隔离验收（候选包二进制） | **7 项 PASS / 1 项 FAIL / 1 项 SKIP**（`TestPackagedWelcomeImport` 在基线与候选包均于 `音源开关 1. Cloudy Lab` 控件查找超时，实拍截图已确认开关渲染；`TestPackagedCatalogNatural` 因缺外部回环夹具跳过） | `build/tests/phase2-20261221/subagent-e-acceptance.log`、`after-catalog-100.log` |
| Linux `amd64` / `arm64` & macOS `amd64` / `arm64` 交叉编译 | **PASS**（4/4 `CGO_ENABLED=0 go build ./...` 通过） | `build/tests/phase2-20261221/cross-platform-and-vet.log` |
| `mobile/` 主机 `go vet`/`go test` + `android/arm64` 编译 | **PASS** | `build/tests/phase2-20261221/cross-platform-and-vet.log` |
| 独立代码与证据复核（Subagent F） | **PASS WITH NOTES**（0 阻断项，26/26 SHA-256 核验通过） | 见第 1、4 节 |

---

## 4. 候选交付物路径（可直接体验）

候选目录：`build/release/phase2-candidate-20261221-01/`（基于 `6033a53+phase2-working-tree`，未商业签名，26/26 文件通过 `SHA256SUMS.txt` 校验）：
- **可直接运行的 Windows 播放器**：`build/release/phase2-candidate-20261221-01/Player/Cloudy Music.exe`（`38.2 MB`）
- **Windows NSIS 安装器**：`build/release/phase2-candidate-20261221-01/Installer/Cloudy-Music-Setup.exe`（`42.0 MB`）
- **Windows 便携版压缩包**：`build/release/phase2-candidate-20261221-01/Portable/Cloudy-Music-Portable.zip`（`55.6 MB`）
- **独立 Cloudy Server 压缩包**：`build/release/phase2-candidate-20261221-01/Server/Cloudy-Server-Windows.zip`（`13.9 MB`）
- **完整校验清单与说明**：`build/release/phase2-candidate-20261221-01/SHA256SUMS.txt`、`Evidence/packaging.json`、`Evidence/USAGE.md`、`Evidence/KNOWN-ISSUES.md`

---

## 5. 已知限制与后续建议

1. **隔离安装向导实机验证**：宿主未启用 Windows Sandbox，NSIS 交互安装/覆盖升级/卸载向导待在独立沙盒或虚拟机中人工复验。
2. **24 小时连续长稳与独立显卡实机听感/帧率**：本阶段未运行 24 小时不间断长测，未采集独立显卡 GPU 显存与真机音频外放听感。
3. **竞态检测（`-race`）**：本机 `CGO_ENABLED=0` 且无 `gcc`，未运行 `-race`。
4. **既有自动化小项**：`TestPackagedWelcomeImport` 隐藏窗口控件检索超时（`音源开关 1. Cloudy Lab`）与 `TestPackagedCatalogNatural` 外部回环夹具环境需在后续验收中补充排查；`app.go` 退出时 `a.pl.TogglePlay()` 后续可改为同步静默停止方法避免退出期触发 `Changed()` 回调。
