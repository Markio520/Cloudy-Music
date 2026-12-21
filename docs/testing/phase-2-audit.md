# Cloudy Music 第二阶段：Windows 客户端全面体检与问题台账

审计日期：2026-12-21 · 起始基线：`main @ 6033a53` · 工具链：`go1.27.5 windows/amd64` + `MyGo v0.7.0` + `NSIS v3.13`

本文记录第二阶段（P2-01 ～ P2-12）全面体检与专项排查中发现的全部问题、严重等级、根因分析、修复方案、修改前后证据及复测结果。

---

## 1. 问题总览与分级统计

| 等级 | 发现数量 | 本阶段已修复 | 未修复 / 既有受限项 | 说明 |
|---|---:|---:|---:|---|
| **P0（阻断）** | **1** | **1** | 0 | Windows Media Foundation COM 调用缺 `//go:uintptrescapes` 导致 AAC 静默丢帧 38,912 帧（已知遗留问题二根治） |
| **P1（高）** | **4** | **4** | 0 | 下载队列 `jobQueue` 重复拷贝退化（已知遗留问题一）；`goStream` 并发竞态；Windows 退出资源未显式清理；深色模式设置面板 `motionOff` 对比度异常 |
| **P2（中）** | **10** | **10** | 0 | 含 `Player.Restore` 负值清洗、`checkedStream.Err` 空安全、`SearchPlayableFor` 来源名回退、歌单导入分桶拆裂、FLAC 封面字节序误读、ID3v2 截断/UTF-16BE 解码、推荐词边界误判、FM 耗尽重复计算与停用源泄漏、托盘弹层退出释放、跑马灯 `motionOff` 遵循 |
| **P3（低）** | **6** | **6** | 0 | `BaseTitle` UTF-8 括号切片、`JobQueue.Restore` 切片别名、Windows 保留设备名 `COM4-9`/`LPT4-9`、`GroupDigits` 负数格式、拖放冗余提示、`MRUList` 清理 |
| **既有环境/自动化受限项** | **3** | 0 | 3 | 独立记录：`TestPackagedWelcomeImport` 隐藏窗口控件检索超时（基线既有）、`cmd/bridgepack/TestConcurrentPublication` 并行文件共享冲突（单跑通过）、本机无 Windows Sandbox / `pwsh` 7.3+ / `7z.exe` |
| **合计（代码缺陷）** | **21** | **21** | **0** | 全部已确认代码缺陷均已完成针对性修复与回归验证 |

---

## 2. 逐项问题与处理明细

### P0（阻断级）

| 编号 | 专项 / 位置 | 现象与复现 | 根因与修复方案 | 复测结果与证据 |
|---|---|---|---|---|
| **P2-A01** | P2-02 / 已知遗留问题二<br>`internal/player/mf_windows.go` | `TestADTSRepeatedRewind` 偶发 `rewind decoded 51200 frames`（预期 80,000～95,000 帧），修复前空闲 `-count=30` 即复现 1/30 失败 | `comObject.call(method int, args ...uintptr)` 缺少 `//go:uintptrescapes`，`append` 或栈扩容/GC 缩栈后出参指针指向旧栈，导致 `IMFSourceReader::ReadSample` 静默丢失 38,912 帧并泄漏 `IMFSample`。<br>**修复**：移除 `comObject.call`，全部 15 处 COM vtable 调用改为直接 `syscall.SyscallN(...)` | 空闲 30/30、扩展 200/200、并发+每 2ms GC 压测 800 轮、4 进程并行 80/80 全部 **0 失败**；实包 `TestPackagedADTSRewind` 通过。证据：`build/tests/phase2-20261221/subagent-a-player.log` |

### P1（高优先级）

| 编号 | 专项 / 位置 | 现象与复现 | 根因与修复方案 | 复测结果与证据 |
|---|---|---|---|---|
| **P2-Q01** | P2-01 / 已知遗留问题一<br>`internal/app/jobqueue.go` | 下载队列存在 100 / 1,000 条失败任务时，只读查询 `count()` 每次分配 `40,960 B` / `401,408 B` | 桌面 `jobQueue` 与核心 `download.JobQueue` 双份维护状态，每次调用 `pushCore()`/`pullCore()` 整片复制 `failed`。<br>**修复**：直接嵌入 `download.JobQueue` 作为单一可信状态，删除 `pushCore()`/`pullCore()` 与影子字段 | `count()` / `current()` / `pending()` 在 0/100/1000 失败任务下全部 **0 B/op、0 allocs/op**；新增 `TestJobQueueReadOnlyZeroAllocs` 与基准全部通过。证据：`build/performance/phase2-20261221/jobqueue-after-bench.log` |
| **P2-A02** | P2-02<br>`internal/player/mf_windows.go` | Media Foundation 工作队列异步回调 `IStream::Read`/`Seek`/`Stat` 时无锁访问 `goStream.pos` 与 `dl.size` | `goStream` 缺少互斥锁且直接读取 `s.dl.size`。<br>**修复**：为 `goStream` 增加 `mu sync.Mutex`，`size()` 改用线程安全的 `s.dl.totalSize()`，`Stat` 增加 `st == nil` 保护，`SetPosition` 增加负数钳位与 `mfReaderTypeChanged` 处理 | `internal/player` 全包 269 通过、0 失败；`TestADTSRepeatedRewindConcurrent` 通过。证据：`build/tests/phase2-20261221/subagent-a-player.log` |
| **P2-U01** | P2-08<br>`internal/app/app.go`、`keys.go` | 退出客户端时未显式注销全局快捷键、停止桌面歌词监视、停止本地目录 `ReadDirectoryChangesW` 监视或暂停音频释放设备 | `keep()` 未调用对应清理函数。<br>**修复**：新增 `releaseGlobalKeys()`，在 `keep()` 中显式调用 `releaseGlobalKeys()`、`stopDeskWatch()`、`stopLibraryWatchers()`，并在 `flushSession()` 后暂停播放 | 新增 `TestReleaseGlobalKeysUnregistersHeld` 通过；独立审查确认退出不误杀独立 Cloudy Server |
| **P2-U02** | P2-09<br>`internal/app/motion_kit.go`、`ui_settings.go`、`ui_kit.go` | `motionOff` / `ReduceMotion` 下切换至深色模式时，设置页未选中分类图标、关闭 `×` 按钮和分段控件文字呈现深底暗字 | `AnimateColor` 在 `ui.Animation{}` 下仍沿用默认时长插值，残留浅色帧颜色。<br>**修复**：新增 `a.animColor()`，当 `a.motion == motionOff` 时直接返回目标色不走插值 | 新增 `TestAnimColorSnapsWhenMotionOff` 通过；实拍修复后截图确认清晰可读（`build/evidence/phase2-20261221/ui-after/settings-1180-0.png`、`settings-search.png`） |

### P2（中优先级）

| 编号 | 专项 / 位置 | 问题与修复方案 | 复测结果 |
|---|---|---|---|
| **P2-A03** | P2-02 / `internal/player/player.go` | `Restore` 对负数 `Repeat`/`Position` 未归一化，`Levels()`/`stop()` 缺少 nil 保护 → 归一化负值并补齐 nil 保护 | `TestRestoreSanitizesNegativeRepeatAndPosition` PASS |
| **P2-A04** | P2-02 / `internal/player/stream.go` | `checkedStream.Err()` 缺少 `dl == nil` / `errContext()` 检查且未锁 `dl.root()` → 补齐空检查与根下载锁 | `TestCheckedStreamErrNilAndSharedView` PASS |
| **P2-B01** | P2-03 / `internal/customsource/playable.go` | `SearchPlayableFor` 对标准 HTTP 解析器遗留空 `SourceName` → 回退为 `s.Name()` | `internal/customsource/phase2_regression_test.go` PASS |
| **P2-B02** | P2-03 / `internal/playlistimport/match.go` | `Classify` 按 2000ms 整除分桶导致边界拆分（239999ms vs 240001ms）且缺失专辑/时长未合并 → 改为兼容性分组（±2000ms 容差 + 缺失字段兼容） | `internal/playlistimport/phase2_regression_test.go` PASS（纯标准库白名单保持通过） |
| **P2-B03** | P2-04 / `internal/local/local.go` | `readFLACPicture` 误读大端 32 位图片类型首字节 `b[0]` 导致主封面（类型 3）从未识别 → 改为 `binary.BigEndian.Uint32(b[:4])` | `internal/local/phase2_regression_test.go` PASS |
| **P2-B04** | P2-04 / `internal/local/local.go` | 0 字节 FLAC 元数据块中断读取、`readStreamInfo` 时长乘法 `int64` 溢出、截断 ID3v2 越界 panic、ID3v2.4 无 BOM UTF-16BE 误按 LE 解码 → 全部修复 | `internal/local/phase2_regression_test.go` PASS |
| **P2-B05** | P2-06 / `internal/recommend/daily.go` | 英文版本词（`live`/`cover`/`dj` 等）子串误判 `Alive`/`Deliver`/`Discover`/`Adjust` → 英文改为 ASCII 词边界匹配，保留中文子串匹配与原有权重 | `internal/recommend/phase2_regression_test.go` PASS |
| **P2-B06** | P2-06 / `internal/recommend/fm.go` | `FMState.Ensure` 候选耗尽时每次调用仍重算每日推荐；`keepCurrent` 未校验 `IsPlayableCandidate` 导致停用音源或非无损曲目回流 → 耗尽短路返回 + `keepCurrent` 可播校验 | `internal/recommend/phase2_regression_test.go` PASS |
| **P2-U03** | P2-08 / `internal/app/ui_tray.go` | `OnWillQuit` 时 `finishTrayPopup` 仍通过 `w.Update` 延迟销毁托盘窗口 → `a.quitting` 时直接 `w.Destroy()` | 全量回归通过 |
| **P2-U04** | P2-09 / `internal/app/ui_marquee.go` | `marqueeLine` 在 `motionOff` 下仍滚动并请求动画帧，且使用墙钟 `time.Now()` → 遵循 `motionOff` 静止展示并改用 `c.Now()` | `TestMarqueeLineRespectsMotionOff` PASS |

### P3（低优先级与性能热路径清理）

| 编号 | 专项 / 位置 | 问题与修复方案 | 复测结果 |
|---|---|---|---|
| **P2-B07** | P2-03 / `internal/playlistimport/version.go` | `BaseTitle` 切片 `t[i+1:j]` 截断 3 字节中文括号 `（`/`【` → 改为 `t[i+len(pair[0]):j]` | `playlistimport` 回归通过 |
| **P2-B08** | P2-05 / `internal/download/jobqueue.go` | `JobQueue.Restore` 直接复用调用方 `failed` 切片并跳过失败键去重 → 改为逐项 `q.Fail` 克隆去重 | `download` 回归通过 |
| **P2-B09** | P2-05 / `internal/download/layout.go` | Windows 保留设备名转义遗漏 `COM4`–`COM9`、`LPT4`–`LPT9` → 补齐 | `download` 回归通过 |
| **P2-B10** | P2-05 / `internal/history/listen_report.go` | `GroupDigits` 格式化负数产出 `-,100` → 正确保留负号 | `history` 回归通过 |
| **P2-U05** | P2-09 / `internal/app/drop.go`、`assoc_windows.go` | 移除拖放不支持格式时被覆盖的死提示；`removeOpenWith` 清空最后一项时删除空 `MRUList` | 全量回归通过 |
| **P2-P01** | P2-07 / P2-10 / `internal/app/lyric_sweep.go`、`local_library.go` | 逐字歌词 `sweepFor` 60 FPS 热路径每帧 O(n²) 字符串拼接 → 改为零分配 `sweepTextMatches`（缓存命中 0 allocs/op）+ `strings.Builder`；`scanLibraryWithStats` 预分配大曲库切片/映射并提前释放临时引用 | `TestSweepForZeroAllocsOnCacheHit` PASS；大曲库实测通过 |

---

## 3. 既有受限项与未掩盖失败记录

1. **`TestPackagedWelcomeImport`（既有自动化控件定位超时）**：在基线构建（`6033a53`）与第二阶段候选包中均于 `scripts/acceptance/welcome_windows_test.go:120` 报 `missing control 音源开关 1. Cloudy Lab`。实拍截图 `build/evidence/phase2-20261221/welcome-shots/disabled.png` 确认 `Cloudy Lab` 音源行及开关已正确渲染，且 `internal/app` 内 `TestCustomSourceImport` 与 `TestCustomSourceSwitches` 均通过。
2. **`cmd/bridgepack/TestConcurrentPublication`（Windows 并发文件共享冲突）**：在 54 包并行跑 `full-nonapp.log` 时出现 1 次 `The process cannot access the file because it is being used by another process`，单独复测 `0.395s` 通过（`bridgepack-recheck.log`）。`cmd/bridgepack` 本阶段未修改。
3. **本机工具链/环境限制**：本机无 PowerShell 7.3+ (`pwsh`)、无 `7z.exe`、未启用 Windows Sandbox（`WindowsSandbox.exe` 不存在），故未执行 `scripts/windows-candidate.ps1` 与沙盒交互式安装卸载向导，改由等价隔离源码副本 + `go tool mygo build`（含 NSIS v3.13）+ 便携中文空格路径解压运行 + `scripts/signedupdate` 自动化升级回退完成验收。
