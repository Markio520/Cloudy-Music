# Cloudy Android 第三轮专项任务书、审计问题台账与验收清单

创建日期：2026-12-23 · 适用工作区：`D:\Cloudy-Music`
证据归档目录：`build/tests/android-round3-20261223/`

---

## 一、不可违反的工程红线核对

- 保留 Windows Go/MyGo 与 Android Kotlin/Compose/Media3 + Go AAR 技术栈，工具链与缓存统一位于 `D:\AndroidEnv\`。
- 保留 Cloudy 品牌、现有 Logo、主题体系与用户自选图标。保持完全离线独立运行，私人云始终可选。
- 通用业务规则优先复用/抽离到 Go 共享核心（`internal/` + `mobile/core/`），不修改 `D:\Cloudy-Sources` 私有音源实现。
- 不修改已有 SQLite 业务表结构、应用标识、版本号与既有同步协议。新增持久化数据使用独立、向后兼容、可清理可回退的方案（独立辅助库/私有目录文件/`kv_state` 扩展键）。
- 全部测试使用隔离样本、合成音频、临时目录与回环服务。不操作生产私人云，不覆盖历史交付包与用户数据。不执行 Git 提交、推送、正式发布或更新分发。

---

## 证据阅读说明

- 本轮先核对上一轮 31 项，再检查 38 个审计问题的处理，并按 46 项原任务记录当前结论。三组存在交叉，不能相加作为已完成功能数。
- 本页复核至 `full-2` 交付包。仅查阅源码的项目使用“已改”或“已接入”，同包实测另列。最终 UI 场景及用户预览模拟器安装由[进度台账](../progress.md)及交付报告另记。未列出的 ARM64、实体耳机、车机、双物理机项目均未获真机验证。
- `full-2.log` 对应 `build/mobile/android/deliverables/20261223-133314-938/`。移动 Go 核心和客户端测试、vet、双架构编译及打包通过。应用模块 JVM 报告 141 项，`cloudycore` 报告 7 项，均无失败或跳过。后者本次为 `UP-TO-DATE`，复用既有测试结果。
- `stats/full-2-archive-check.log` 复核两份交付文件与 `SHA256SUMS.txt` 一致。APK 为 Android Debug 单签名，v2 及 4 字节对齐验证通过。本次 Gradle 复用了原生库处理结果。`CloudyReview35` 已安装的 APK 与归档件 SHA-256 一致。分别解包检查 ELF64 类型及机器码，APK 与 AAR 的 arm64-v8a、x86_64 库按架构逐一比对，SHA-256 均相同。AAR 按库文件校验，APK 签名结论仅适用于 APK。
- `stats/full-2-recommend-check.log` 记录只读复跑既有编译产物的 21 项推荐测试、关联 JVM 用例索引、APK 内标识检查和首页 5 个标签位置断言。`cloud/report.md` 说明双端和扫描探针边界。`audio/report.md` 及 `audio/final133314.txt` 记录同包 33 项检查，`audio/junit-final133314.txt` 另列 58 项独立 JVM 复核。专项运行与模块回归有重叠，不叠加计算。
- Kotlin 源码从 `mobile/android/app/src/main/java/com/markio520/cloudymusic/` 查找，JVM 测试从同模块 `src/test/java/` 查找。下列日志和截图位于本页开头的本地证据目录，随 `build/` 排除出 Git。
- `resume-build.log` 记录接手时 `SearchScreen` 构造 `AlbumSummary` 缺 `qualityBadge` 的编译错误。`wiring-4.log` 记录中间构建及应用模块测试成功，`stats-window-jvm.log` 记录另一次应用模块回归。`stats/` 留存该次推荐 21 项、账本 13 项结果。`go-shared.log` 含推荐、历史、私人云、同步和下载五个 Go 包的测试结果。
- 扫描、私人云与设备仪器均使用 Android 15 x86_64 隔离模拟器。文件头识别、PCM 运算、服务声明与实际硬件实听分别记录。

## 二、上一轮 31 项逐项复核（A01）

沿用[第二轮编号及原验收要求](android-round2-checklist.md)。每行依次给出可操作入口、实际逻辑和重启后保留的内容、自动化断言、剩余风险。表内的“单测”只指列出的规则。没有列出实包证据的操作尚未在本轮 APK 上逐项验证。所有 31 项的小屏、横屏、大字体、授权拒绝或撤销组合均需单列设备证据。未涉及敏感权限的操作沿用系统沙箱，不作额外授权假设。

| 编号 | 入口、逻辑及持久化 | 可查的验证 | 缺口或复测重点 |
|---|---|---|---|
| P01 | 播放页切四模式，`PlaybackController.setPlayMode` 保存模式和原队列 | `PlaybackAndQueueTest` 的四态转换，`QueueStreamsTest` 的随机插播和排列恢复 | 重启后的排列恢复需实测，见 AUD-37 |
| P02 | 播放页更多 → 定时关闭，`SleepTimerManager` 管理时长、曲数、渐弱和取消 | `PlaybackAndQueueTest` 三项定时断言 | 运行期计时。进程重建、息屏及省电模式未验证 |
| P03 | 更多 → 倍速，`setPlaybackSpeed` 更新 Media3 参数并保存速度与音调偏好 | `PlaybackAndQueueTest` 速度钳位和音调计算 | 倍速实听、歌词及系统控件跟随未测 |
| P04 | 播放错误提示和重试，`retryCurrent` 清理失效直链，连续失败限次 | `PlaybackAndQueueTest` 分类和跳过保护，`QueueStreamsTest` 并发解析 | 运行期错误状态。断网混排、损坏文件和快速切歌待测 |
| P05 | 冷启动 `restore` 恢复队列、位置、模式和偏好，重建时保持暂停 | `final/flow3.py` 强制停止后启动，`final/shots/32-resume.png` 记录恢复后的首页 | 队列、进度、模式逐项一致性与系统重启、失效 URI 恢复待测 |
| Q01 | 歌曲更多 → 立即播放、下一首、加入队尾，`insert` / `appendToQueue` 更新播放快照 | `PlaybackAndQueueTest` 插播、移动和去重，同包 `final/shots/10-actions.png` | 同号异源与随机模式的实际顺序待测 |
| Q02 | 队列 → 调序，`moveQueueItem` 更新 Media3 和队列快照 | `PlaybackAndQueueTest` 重排索引 | 超长列表手势、断连重排、恢复后进度待测 |
| Q03 | 队列 → 清空，`EnhancedQueueSheet` 二次确认。全清后保留当次撤销快照 | `PlaybackAndQueueTest` 撤销模型，AUD-07 | 清空时锁屏联动和撤销操作未实测。撤销不跨进程 |
| Q04 | 队列搜索、总时长、批量移除和存歌单，`saveTracksAsPlaylist` 创建本地歌单 | `PlaybackAndQueueTest` 移除逻辑，导航测试仅覆盖通用返回栈 | 建单和加歌分步进行，写入失败恢复、来源页回退待测 |
| D01 | 歌曲、专辑、歌单及批量下载 → `evaluateEnqueueCandidate`，来源和曲目双重许可检查，任务存盘 | `DownloadManagerTest` 许可、去重和批量计数 | 持证来源实包及实际音质供给未测 |
| D02 | 我的 → 下载 → 任务，暂停、继续、取消、重试和队列恢复 | `DownloadManagerTest` 断点范围、并发占位及中断任务转暂停 | 执行中的断流、并发取消和续传见 AUD-22 |
| D03 | 下载设置 → 目录、仅 Wi-Fi，`persistValidatedFile` 写 SAF 或 MediaStore | `DownloadManagerTest` 文件名、同名占位与目录异常 | 授权失效、低空间和蜂窝切换见 AUD-23、32 |
| D04 | 下载完成后校验长度和文件头、写入本地 URI，区分仅删记录和删文件 | `DownloadManagerTest` 音频头与错误页，`mobile/core/core_test.go` 有下载辅助用例 | 未知总长、可解码完整性、歌词封面和删除回收见 AUD-03、05、21 |
| D05 | 下载与缓存 → 用量、上限、清理，`CloudyApp.newImageLoader` 和 `CacheDirectoryPolicy` 控制范围 | `DownloadManagerTest` 缓存边界与活跃分片保护 | 大缓存重启、并发清理及上限生效待实测 |
| L01 | 音乐库 → 文件夹，`LibraryManager.buildFolderTree` 根据本机路径元数据构树 | `LibraryManagerTest` 子树和层级 | 路径不可见、跨卷同名及授权撤销待测，目录导航是运行期状态 |
| L02 | 扫描管理 → 目录、排除和最短时长，`kv_state` 保存设置及各来源扫描时间 | `LibraryManagerTest` 规则、持久化及增量决策，同包 12 项扫描仪器断言 | 外部 SAF 遍历及时间戳质量待验，见 AUD-08 |
| L03 | 曲库分类 → 排序筛选，`CategorySortFilterPrefs` 分分类保存 | `LibraryManagerTest` 八字段、格式音质和独立设置 | 缺少采样率的文件与大库滚动复核见 AUD-35 |
| L04 | 歌曲更多 → 歌曲信息，`TrackDetailSheet` 按需读取文件和当前播放流 | `ProAudioManagerTest` 文件头与伪扩展名，`audio/pcm-final133314.log` 七个合成文件 | 未能取得的技术参数按未知处理。设备解码和完整界面未逐项实测 |
| L05 | 设置 → 本地音乐管理，失效项可重定位，重复项人工选择，删除原文件需确认 | `LibraryManagerTest` 判重，`ProAudioManagerTest` 版本分组 | 文件选择器拒绝、授权撤销及删除确认中旋转待测，见 AUD-30 |
| B01 | 曲库、歌单、最近播放 → 批量，`BatchSelectionState` 仅保留可见项，选中状态不持久化 | `PlaylistBatchAndLyricsTest` 选择、过滤和可见顺序 | 各场景能力不同，批量删原文件及中途拒绝未证实 |
| B02 | 歌单详情编辑、置顶、复制、合并、移动、去重和撤销，附加信息存 `kv_state` | `PlaylistBatchAndLyricsTest` 目标有效性、置顶、去重、邻居定位 | 事务中断、跨端同时改歌单与实包交互待测，见 AUD-06、31 |
| B03 | 导入管理 → 重导、换候选、锁定、重匹配，`PlaylistImportManageScreen` 关联导入记录 | `PlaylistBatchAndLyricsTest` 保留手动项和锁定项 | 手动替换中断和跨设备重导待测，见 AUD-25 |
| B04 | 导出面板选择范围及 M3U8、CSV、JSON，`PlaylistExporter` 经系统选择器写文件 | `PlaylistBatchAndLyricsTest` 转义及跳过计数 | 取消选择器、只读目录、导出后重导待测 |
| B05 | 最近播放 → 搜索、按日期删除、重播、清空与撤销，`recent_plays` 和独立听歌账本分别管理 | `PlaylistBatchAndLyricsTest` 分组与撤销保留新增记录 | 跨午夜及与正在播放歌曲并发删除待测。清空最近记录不等于清空账本 |
| E01 | 更多 → 歌词设置，`LyricsUserPrefs` 保存偏移、字号和展示模式，绑定及重搜后刷新 | `PlaylistBatchAndLyricsTest` 偏移、序列化、复制和模式 | SAF 授权撤销、在线重搜及切歌竞争待测 |
| E02 | 更多 → 音效，`AudioEffectManager` 保存 EQ、低音及平衡参数 | `PlaybackAndQueueTest` 预设、钳位和平衡，`ProAudioManagerTest` 增益 | 实体音效器可用性、声道方向与输出切换待测 |
| E03 | 设置 → 起停淡入淡出和高级音频，`PlaybackAudioBridge` 区分专辑连续播放与交叉渐变 | 源码核对。PCM 实验只测 ReplayGain | 不同采样率切换、实听间隙和淡出抢占待测 |
| S01 | 文件管理器或分享 → `MainActivity.handleIncomingIntent`，持久授权和临时 URI 分开处理 | 源码核对，`CloudyRepositoryTest` 有 SAF 键测试 | 第三方提供方撤权、恶意文件、重建重复消费待测 |
| S02 | 系统桌面 → 三尺寸小组件，`CloudyWidgetProvider` 接收状态与媒体指令 | `audio/final133314.txt` 独立探针注册、缩放属性和 RemoteViews | 真实桌面拖放、冷进程点击、封面与进度刷新待测 |
| S03 | 媒体通知及锁屏 → `CloudyPlaybackService` 的会话、收藏命令与权限引导 | `audio/final133314.txt` 媒体服务与会话可发现性 | 系统通知拒绝、锁屏控制、会话重建和红心同步待测 |
| S04 | 设置 → 耳机重连续播，`BluetoothHeadsetMonitor` 与 ExoPlayer 协作，默认关闭恢复 | `PlaybackAndQueueTest` 断连与重连策略 | 未验证真实物理路由、来电、导航焦点及耳机按键 |

## 三、38 个审计问题的前后对照

按开工时的分级，AUD-01～09 为 P0 阻断或严重问题，AUD-10～28 为 P1 高优先级问题，AUD-29～38 为 P2 体验与结构问题。**已改**表示可定位到对应修复，**部分**表示仍有遗漏、竞态或边界未实现，**未实现**表示未找到对应行为。最后一列把已跑的验证与尚缺的证据分开，避免将源码检查计作实包通过。

| 编号 | 原问题 | 当前实现和定位 | 证据及未覆盖范围 |
|---|---|---|---|
| AUD-01 | 小组件状态广播三处不一致 | **已改**。`AndroidManifest.xml`、`CloudyPlaybackService` 与 `CloudyWidgetProvider` 使用同一 `PLAYBACK_STATE_CHANGED` | 探针验证注册，未追踪后台广播全链 |
| AUD-02 | 60 ms 播放进度导致频繁刷新整张小组件 | **已改**。`MainViewModel` 对曲目标识、播放状态、红心三元组去重，进度单独更新 | `audio/final133314.txt` 验证进度资源。未统计实际 IPC 频率 |
| AUD-03 | 下载曲目离线仍走在线解析 | **已改**。`DownloadManager.executeDownload` 清除 `rawSourceJson`，`buildMediaItem` 优先本地 URI | `QueueStreamsTest` 验证本地解析边界。授权下载后断网实播待测 |
| AUD-04 | 远端加歌命中本地已删歌单导致异常 | **已改**。`CloudyRepository.applyRemoteChange` 先确认目标歌单存在。同步入口使用 `syncLock.withLock` | 云探针覆盖删除与重命名冲突，未单独注入删除后的 add |
| AUD-05 | 截断文件凭文件头即入库 | **已改**。`executeDownload` 在落盘前比对已知总长与分片实际字节数 | `audio/download/final133314.log` 回环验证声明总长后截断、保留分片、206 恢复以及最终内容比对。未知总长仍不能证明完整性 |
| AUD-06 | 移除撤销位置错误，歌单已删时异常 | **已改**。`undoPlaylistTrackRemove` 在重新添加前读原顺序，失败提示并刷新 | 邻居定位单测。重新添加和调序之间的进程中断未测 |
| AUD-07 | 清空队列后撤销按钮消失 | **已改**。`MainActivity` 仅在无撤销快照且为空时关闭面板，`EnhancedQueueSheet` 保留撤销入口 | 队列快照单测。实包操作待验 |
| AUD-08 | 最短时长、排除目录和增量扫描只影响计数 | **已改**。`CloudyRepository.rescanManagedFolders` 对 MediaStore、SAF 分别记录成功扫描时间，按实际变更写库 | `cloud/scan/scan-20261223-133314-938.log` 通过 12 项。11 首中排除目录移出 7 首，取消排除并设 75 秒后仅余 2 首，放宽恢复至 11 首。未变增量零写入，撤销媒体访问未清空原库 |
| AUD-09 | 歌曲更多弹双层，发现及最近播放无统一入口 | **已改**。`MainActivity` 集中控制 `TrackActionBottomSheet`，发现、最近、曲库、搜索及歌单传入操作回调 | `final/shots/10-actions.png` 和 `final/shots/23-actions.png` 可见操作面板，其他入口未逐一复验 |
| AUD-10 | 在线解析失败重复计数、连跳 | **已改**。`QueueStreams` 合并请求，`PlaybackController` 按 `lastHandledFailureTrackKey` 拦重复处理 | 并发解析和错误保护单测。同首重复入队、连续真实失败待测 |
| AUD-11 | 单曲循环不扣减按曲定时器 | **已改**。`onMediaItemTransition` 对 AUTO 与 REPEAT 触发 `onTrackCompleted` | 曲数单测，单曲实际循环到期未测 |
| AUD-12 | 播完无法重播、拖动越界 | **已改**。`start` 处理 `STATE_ENDED`，`seekTo` 连接前后均按可用时长钳位 | 账本测试覆盖拖到末段不虚计。Media3 尾秒重播待测 |
| AUD-13 | 顺序尾曲回绕、上一首与队尾追加语义错误 | **已改**。`skipToNext` 顺序停尾，`skipToPrevious` 超 3 秒重播，`QueueShuffleOrder` 排除单首尾部追加 | 四模式与插播单测，通知栏映射待测 |
| AUD-14 | 非 PCM16 平衡失效却显示支持 | **已改**。`ChannelBalanceAudioProcessor` 支持立体声 PCM16 和 Float。能力回报 `updateBalanceSupported` | PCM16 增益探针不覆盖左右声道方向、浮点和多声道输出 |
| AUD-15 | 绑定、重搜、移除当前曲后歌词/时长残留 | **已改**。`reloadCurrentLyrics` 及 `removeFromQueue` / `removeQueueItems` 协调新旧曲目切换 | 歌词偏好单测。切换期间旧请求返回待测 |
| AUD-16 | 调整系统时间改变睡眠倒计时 | **已改**。`SleepTimerManager.monotonicNowMs` 用 `elapsedRealtime`，JVM 回退 `nanoTime` | 倒计时及渐弱单测，真实休眠唤醒待测 |
| AUD-17 | 小组件冷进程启动、切歌和收藏回写不可靠 | **已改**。`CloudyWidgetProvider` 使用 `goAsync`、`awaitConnected`、独立打开页面的 PendingIntent 及收藏更新 | 注册、资源和 RemoteViews 探针。系统回收后实际点击未测 |
| AUD-18 | 耳机断开重复监听，恢复竞态 | **已改**。ExoPlayer 负责 noisy 暂停，`BluetoothHeadsetMonitor` 接收原因及设备路由 | 路由策略单测。真实蓝牙时序未测 |
| AUD-19 | 播放断连命令丢失和下载回调泄漏 | **部分**。`withConnectedController` 等待部分操作，`onCleared` 解绑下载回调 | `moveQueueItem` 等仍有连接判空路径，断连期间调序和清空一致性未验证 |
| AUD-20 | 拒绝通知无提示、重建重复消费、空队列吞返回、临时 URI 入库 | **已改**。`MainActivity` 权限引导、`savedInstanceState` 守卫及空曲收起。`handleExternalAudioUris` 区分授权 | 未验证临时 URI 在收藏、最近播放及重建后的完整生命周期 |
| AUD-21 | MediaStore 下载少歌词封面、删除后幽灵条目、重复扫描 | **已改**。`saveToMediaStoreQ` 写应用私有 LRC，`cacheCoverForOffline` 缓存封面，`deleteRecordsAndFiles` 清库，扫描按 URI 排重 | 未验证外部媒体库可见性及部分写入失败。仅删记录保留音频 |
| AUD-22 | 暂停取消与分片竞争、网络恢复、重启及重试 | **已改**。`reserveDownloadJobs` 先占位后启动，取消等任务停止，断网 `waitForNetwork` 重新排队，重试清直链并复核许可 | `audio/download/final133314.log` 回环验证断流、续传、撤权、取消与 416 分支。人造网络回调不代替设备切网或重启实测 |
| AUD-23 | 持锁联网、批量重复任务和 SAF 静默回退 | **已改**。`enqueueTrack` / `enqueueTracks` 锁外解析、锁内再判重，`requireSelectedDirectory` 在选定目录写入失败时明确提示重新授权 | 目录异常及批量决策单测，回环注入 SAF 拒绝后未回退。真实提供方撤权仍待测 |
| AUD-24 | 快速收藏、歌单修改及同步先后顺序反转 | **已改**。`CloudyRepository.libraryLock` 与 SQLite 事务串行修改，应用远端前重读待提交项 | 云仪器测并发删除和改名。快速连点、双端调序及中途强杀未穷举 |
| AUD-25 | 重导覆盖手动内容，重匹配留下占位 | **已改**。`confirmPlaylistImport` 使用 `mergeReimportKeepingManual`，换候选和重匹配调用 `removeImportPlaceholderIfPresent` | 重导保留手动项单测，移除占位至追加之间中断待测 |
| AUD-26 | 下载同号异源曲目键相撞 | **已改**。`executeDownload` 用任务标识生成本地键，`sourceKey` 纳入原来源和歌曲键 | 来源作用域单测，双音源同号真实下载待测 |
| AUD-27 | 密钥失效及损坏密文未清理 | **已改**。`CredentialFailure` 区分临时错误、永久失效与已损坏数据。`deviceKey(create = false)` 读取不重建密钥，`withWriteKey` 仅在保存遇明确永久失效时重建 | `SecureCredentialStoreTest` 两项分类测试及同包 Keystore 正常读写、退出清理通过。未在硬件注入故障 |
| AUD-28 | 缓存上限、清理和主线程 SQLite | **部分**。`newImageLoader` 应用上限，`clearCoilImageCache` 先清 Coil，下载及音效初始化异步化 | 缓存边界单测。首次加载时序、界面剩余直接查库与大库主线程耗时仍待检查 |
| AUD-29 | 淡出暂停后音量回弹、后台通知红心来源不可靠 | **已改**。`pauseWithOptionalFade` 渐弱后暂停，`refreshFavoriteAndWidget` 读取并复核当前 Media3 标识 | 中断淡出、耳机键恢复及后台红心未实听实操 |
| AUD-30 | 缺失文件重定位、重复分组和系统删除清库 | **已改**。体检列表通过 `relocatePicker` 选择文件，`relocateTrackFile` 核对持久读取权限后更新 URI。`SmartDuplicates` 支持人工选择，系统删除成功后清索引 | 已编译，判重单测通过。重定位操作、系统拒绝和确认中旋转待实测 |
| AUD-31 | 合并、移动、置顶、隐藏选择和批量取消收藏 | **已改**。歌单更多 → 合并整单，批量 → 移动所选。选择其他歌单后确认，`transferPlaylist` 在同一事务内确认目标已收录再移出来源。已接置顶、筛选剔除及取消收藏 | `PlaylistBatchAndLyricsTest` 覆盖同名、已删目标、可见顺序与置顶。实际双端并发及中断回滚待测 |
| AUD-32 | 并发同名、一次流量授权和短暂无网 | **已改**。`controlMutex` 串行落盘、`reserveNewDownload` 独占创建，`setWifiOnly` 清一次授权，无网排队 | `DownloadManagerTest` 验证 12 路同名分配。已开始传输时断网见 AUD-22 |
| AUD-33 | 缺少 WAL、锁等待、孤儿清理、旧键迁移和批量事务 | **已改**。`CloudyDatabase.onConfigure`、`removeTracks`、`importSafTracks` 与仓库批量写事务 | SAF 键单测和云端 SQLite 探针。旧哈希碰撞迁移与锁超时注入待测 |
| AUD-34 | 黑胶动画重组和旧队列面板并存 | **已改**。`NowPlayingScreen` 使用 `graphicsLayer`，入口保留 `EnhancedQueueSheet` | 未用 Compose 工具测重组次数 |
| AUD-35 | 仅凭扩展名宣称音质 | **已改**。`TrackItem.isLossless` 要求技术证据，`RealAudioProbe` 和 `PlaybackAudioBridge` 分别解析文件和实际音轨 | 伪扩展名单测及七格式文件头探针。不同供应商缺失字段待测 |
| AUD-36 | 最近播放批量更新反复提示、外部歌单主线程读取 | **已改**。`batchDeleteRecentPlays` 合并调用，`handleIncomingIntent` 在 IO 读取歌单 | 多项目反馈次数和超大外部文件内存未测 |
| AUD-37 | 随机播放顺序跨进程丢失 | **已改**。`SavedShuffle` 绑定队列标识序列并校验排列，`PlaybackController` 经 `last_shuffle_order_v1` 保存和读取 | `QueueStreamsTest` 验证重复曲目、插播相对顺序、队列变动与损坏排列拒绝。真实进程重建待测 |
| AUD-38 | 巨型文件、重复标识及导出逻辑 | **部分**。`DiscoveryLibrary`、`MusicInsights`、`CloudSyncSession`、`PlaybackAudioBridge` 分出职责，`PlaylistExporter` 接 Go 导出 | `MainViewModel`、下载与音频文件仍大，跨层标识和 M3U8 路径未完全合一 |

## 四、本轮 46 项验收矩阵

本表分开记录产品行为与验证层级。相同样本的多次断言不相加为独立功能。“双端”特指 Windows Go 客户端和 Android 模拟器连接隔离服务。未覆盖项均不判通过。

| 编号 | 已实现、部分实现或审查结果 | 当前验证依据 | 尚未覆盖或限制 |
|---|---|---|---|
| A01 | 已审查。上一轮 31 项入口、逻辑、保存与异常路径见第二节 | 按行列出单测、截图及同包专项验证 | 所有入口的权限、重建、大小屏及实包操作尚未全覆盖 |
| A02 | 部分验证。`PlaybackController`、`PlaybackAudioBridge`、`SleepTimerManager` 联动 | `final/playback.log` 记录模拟器七种合成格式进入 PLAYING、后台保持播放及快速切歌。`audio/pcm-final133314.log` 记录文件头和增益 | 未测实体输出听感。混排、极长音频、频繁拖动、焦点抢占未完整覆盖 |
| A03 | 部分验证。`DownloadManager` 的入队、分片、最终写入、删除与缓存隔离 | `DownloadManagerTest` 与 `audio/download/final133314.log`，JVM 适配环境 21 个真实回环 HTTP 请求，覆盖截断、续传、同名、断网、取消和删除 | 未覆盖真实授权音源、JNI 下载链路、设备弱网、空间耗尽及异构存储提供方 |
| A04 | 部分验证。仓库写事务、远端变更保护、冲突副本、设备与成员隔离 | `CloudyRepositoryTest`、歌单单测、`cloud/instrument-20261223-133314-938.log` | 批量操作途中强杀、长期断网、故障注入和重放调序仍待验 |
| A05 | 部分验证。`MainActivity`、播放服务、悬浮服务和小组件分离生命周期 | `NavigationAndAccountTest`、`audio/final133314.txt` | `final/playback.log` 有热启动与后台播放。分屏、系统回收、预测性返回及权限撤销组合待测 |
| A06 | 部分改善。拆出推荐、发现、云会话和音频桥接，按状态去重与异步加载 | 第三节具体源码，`QueueStreamsTest` 并发与取消 | 大文件、主线程 IO、长时内存和重复任务仍需分析 |
| R01 | 已实现。`RecommendationEngine` 综合收藏、有效播放、时长、跳过、重复、歌手、专辑与历史打分 | `RecommendationEngineTest` 对比冷启动、完整播放、偏好关闭及跳过 | 纯本地规则，不上传推荐行为。大库长期推荐效果未评估 |
| R02 | 已实现。`stableDaily` 保存有序键，恢复和换批时重算理由。新入库按 7×24 小时计，满 7 天失效，旧歌回听仍按 14 天 | `isNewlyAdded` 用于评分和分组。缓存按最近到期点或午夜重算，`MainActivity.onResume` 调用 `recheckDaily`。单测覆盖到期前后 1 ms、未来与缺失时间、恢复和跨日 | `final/shots/01-home.png` 和 XML 已核对歌名右侧 5 个胶囊。时间边界采用合成时钟，未等待设备真实运行 7 天 |
| R03 | 已实现核心。`MusicInsights.playFm`、`pickFm` 与 `PrivateFmEngine` 按需补队，保留插播并处理不喜欢、少推和撤销 | 单测覆盖小曲库、插播、近期避重、红心、负反馈与无可用项 | 真实后台持续补队、跨来源失败与长时暂停恢复待测 |
| R04 | 已实现。`SimilarRoute` 使用歌手、专辑署名、流派、连续收听及收藏生成理由和漫游列表 | 单测覆盖同名专辑、用户编辑流派、空关联和漫游顺序 | 仅用本机与已持有的可播来源元数据，不额外联网扩展候选 |
| R05 | 已实现。`PreferencesRoute` 管理屏蔽、恢复、重置、个性化和账本开关 | 偏好序列化和录制开关单测 | 快速切换、异常终止及端侧隐私开关复验待补 |
| T01 | 已实现。`EffectiveListenTracker` 以单调时间统计有效播放，日历时间标记开始，`ListeningLedgerStore` 独立存档 | `ListeningLedgerTest` 覆盖暂停、缓冲、拖动、墙钟变更、重复与隐私暂停 | 播完、切换或释放时结算，强杀可能丢失当前未结算片段 |
| T02 | 已实现。`ListeningStatsScreen` 展示今日与累计时长、有效次数、不同歌曲、歌手、连续天数及音质和来源占比 | `buildOverview` 测试，历史无记录不补算 | 无损占比依赖已有技术信息。旧库需重新探测 |
| T03 | 已实现。`buildPeriodReport` 支持今日、近 7/30 天、本月、本年及自定义，展示趋势、每日次数、时段、热力图和新增收藏 | 周期与稀疏长区间单测，新增收藏读取 `favoriteTimes` | 热力图最多展示区间末端 84 天。本期新增收藏只统计仍在收藏中的曲目 |
| T04 | 已实现。按次数或时长排序，点击歌曲播放、歌手和专辑进入详情，确认后从歌曲榜建单 | 排序、合作歌手分组单测。`StatsRoute` 与 `MusicRoutes` 接线 | 原曲缺失时不可播放。跨页返回和重复点击待实包验证 |
| T05 | 已实现。暂停、按曲或日期删除、清空二次确认及系统选择器导出 JSON/CSV。推荐偏好已区分账本、最近播放和云历史开关 | 账本测试覆盖清理、损坏保护、导出转义及 5,000 条合成记录 | 文件选择器取消、外部存储失败和并发删除待测 |
| I01 | 已实现。`SmartDiscoveryEngine.resolveAutoSmartPlaylist` 按真实轨迹和曲库解析 12 类集合 | `SmartDiscoveryTest` 的 12 类集合断言 | 下载状态变更、空库和超大集合实包切换待测 |
| I02 | 已实现。`SmartPlaylistsHubScreen`、`DiscoveryLibrary` 保存条件、全部或任一、排序、上限及普通歌单转换 | `SmartDiscoveryTest` 条件、排序、上限及 JSON | 大库预览延迟、写入失败和重启恢复未实测 |
| I03 | 已实现。`buildArtistDetail` 拆分合作署名，按现有数据展示作品、专辑、收藏和播放记录 | 歌手拆分及聚合单测 | 使用现有作品封面，不生成艺人资料。混合语言和同名歌手人工复核待补 |
| I04 | 已实现。`buildAlbumDetailByTitleAndArtist` 区分同名专辑、合辑、多碟和未知项，支持整张播放、收藏和下载 | 多碟、同名和合辑单测 | 受可用标签与下载许可限制。缺失署名及实体文件顺序待核 |
| I05 | 已实现核心。`SearchScreen` 提供五类结果、拼音、歌词、排序、高亮与漏斗，`executeRemoteSearch` 在本地范围提前返回 | `SmartDiscoveryTest` 共 9 项，含搜索归一化、拼音、歌词、过滤、高亮与索引复用。同包五档搜索见 F01 | 拼音覆盖取决于映射，未穷举生僻字、多音字。仅本地无网络请求仍待抓取回环证据 |
| C01 | 已实现。`CloudSyncScopePrefs`、`CloudSyncSession` 分游标追补，排序依赖歌单，非必要类别默认关闭 | 范围单测及双端仪器验证收藏关停和重新开启 | 未穷举九类组合，音源仅限兼容签名配置 |
| C02 | 已实现。`preview` 只读统计、`confirm` 创建恢复点。确认前阻止首次写入 | 双端仪器断言预览计数、未确认被拒和库未改动 | 未使用真实家庭账号，首次接入界面尚需核对 |
| C03 | 已实现核心。前台、网络和本地修改触发合并提交，提供 Wi-Fi 限制、退避和手动重试 | 云单测覆盖退避、合并，协议探针覆盖停服后重传 | 运营商切换、后台省电及超长离线自动恢复未测 |
| C04 | 已实现核心。接续以元数据在本机查找，保留来源设备、时间、进度及队列，用户主动恢复 | 双端探针 Windows → Android 17 秒，Android → Windows 42 秒，未自动唤醒 | 为合成快照交换，尚无双端图形界面实际按键接续和听感验证 |
| C05 | 已实现核心。`saveConflict` 与 `restoreConflict` 保留和还原新歌单，按成员隔离待提交项 | 双端验证远端删除与本地改名、恢复、撤权、重绑、重发及异成员 | 并发调序和多版本旧设备组合未穷举 |
| C06 | 已实现协议内配置备份、选择恢复和回滚点。`snapshot` / `restore` / `restoreProfile` | 单测覆盖异常回退，双端仪器检查敏感字段、恢复设置和配置兼容 | 不含媒体、密钥或登录凭据。物理设备迁移未测 |
| C07 | **已双端隔离验证**。Windows 桌面共用 Go 客户端、临时 Cloudy Server、Android 15 及独立测试进程 | `cloud/report.md`、`cloud/loopback-20261223-133314-938.log`、`cloud/instrument-20261223-133314-938.log` 分别记录 15 项协议和 28 项仪器检查 | 同一交付 APK 内的 x86_64 JNI，未替换库。未测 MyGo 窗口、双物理机或公网 |
| H01 | 已实现。`RealAudioProbe`、`MediaExtractor` 与 Media3 选中音轨区分实流及偏好 | 专业音频单测及 `audio/pcm-final133314.log` 的七格式探测 | 未给所有格式补造位深或声道。文件头通过不证明硬件能解码 |
| H02 | 已实现。`ReplayGainEngine` 解析单曲与专辑标签、按输出类别设定增益和限幅 | 576,000 个 PCM16 样点。首次 -6.1157 dB 超差，舍入修复后关 0.0000、单曲 -5.9250、专辑 -3.0031 dB，容差 ±0.1 dB | 测量范围为标签和 PCM 运算。外部 DAC、蓝牙和厂商 EQ 未测 |
| H03 | 已实现受限功能。`PlaybackAudioBridge.mix` 只交叠时长足够的本机文件，同专辑可跳过交叠。控制器支持 A-B、书签及长音频记忆 | `ProAudioManagerTest` 验证循环边界、书签与恢复 | 单曲循环、定时、A-B 时不交叠。硬件衔接时间与无缝听感未测 |
| H04 | 已实现受限写回。`TrackTagEditor` 默认保存内部覆盖。`SafeTagFileWriter` 需授权、备份和音频主体校验 | 合成 MP3 写回、还原字节、拒绝已变更文件及无授权单测 | 仅可写本机兼容 MP3。content URI、不兼容标签、封面和歌词仅存应用内 |
| H05 | 已实现。`SmartDuplicateAnalyzer` 提示六类疑似重复，`SmartDuplicates` 人工确认移出曲库 | 六类判定单测 | 元数据及时长为线索，未做声学指纹鉴定，不自动删除磁盘文件 |
| N01 | 已实现车载服务及浏览树。`CloudyAutoBrowseTree` 接入 Media3 分类和搜索 | 模拟器探针验证发现服务和拒绝不受信任的浏览器 | 没有可用 DHU、完整 Android Auto 宿主或实体车机。可信浏览、语音、断开待验 |
| N02 | 已实现三尺寸小组件、状态刷新及播控 | `audio/final133314.txt` 校验私有 Provider、缩放和三套 RemoteViews，56% 为测试输入 | 桌面绑定、真实播放进度、缩放、冷态按钮及厂商桌面未测 |
| N03 | 已实现。`SystemShareAndShortcuts` 处理歌曲信息、可授权音频、歌单分享及固定歌单 | 四个静态入口的注册及分享边界源码核对 | 未向外部应用发送真实文件，启动器固定行为和接收方兼容待验 |
| N04 | 已实现媒体会话、收藏、耳机与焦点策略 | `audio/report.md` 记录 MediaSession 可发现性，耳机策略单测 | Android 13/14、实际锁屏、来电、导航、蓝牙和耳机按键未测 |
| N05 | 已实现。`FloatingLyricsService` 用户主动授权后显示，支持拖动、锁定、透明度、字号、颜色、翻译、隐藏和撤权 | 服务非导出检查及 `FloatingLyricsConfig` 默认关闭断言 | 未授权开启实窗，拖动、授权撤销与退出清理待验 |
| U01 | 已接入。`MainActivity`、`AppOverlay` 及 `MusicPage` 拆分发现、我的、详情和设置 | 导航测试，同包 `final/shots/01-home.png` 和 `final/shots/02-library.png` | 嵌套返回、迷你条遮挡、横屏及字体缩放仍需逐页检查 |
| U02 | 已接入。`DiscoverScreen` 按有效播放次数汇总常听歌手，推荐为空时隐藏，FM、专辑与跨设备接续按数据展示。最近添加及最近播放经智能歌单进入 | `final/shots/01-home.png` 及 `final/shots/01-home.xml` 显示每日、FM、智能歌单、最近专辑。`TrackTitle` 复用歌名右侧胶囊 | 主页不独立铺开最近添加和最近播放。跨设备卡片实点、所有条目被屏蔽等动态组合未逐一验证 |
| U03 | 已接入统一 `TrackActionBottomSheet`，按本地、队列、歌单与能力显示操作 | `final/shots/10-actions.png`、`final/shots/23-actions.png` 同包面板样本 | 全入口长按、禁用动作和打开次级弹层未逐项验证 |
| U04 | 已接入 `SettingsScreen` 的 12 组设置及搜索 | 已核对分组筛选和主页面回调 | 每个开关重启后生效、输入法和空查询待测 |
| U05 | 部分验证。发现页及推荐列表共用 `TrackTitle`，按实际推荐理由选择短标签 | `stats/full-2-recommend-check.log` 确认首页 5 处，`stats/full-2-other-labels.log` 另核对每日 7 处、相似 4 处、大字体 3 处和恢复后首页 5 处。所测标签与歌名同排且位于右方，无重叠 | 三轮视觉审查、字体和横屏的完整结论以同包 UI 报告为准 |
| F01 | 已测 JVM 和同包 Android 15 仪器 0、100、1,000、10,000、50,000 五档。5 万条首查含建索引 1,042.676 ms，三次中位数 225.125 ms | `perf-benchmark.txt` 记录 JVM。`cloud/perf/perf-20261223-133314-938-20261223-134232/report.md` 另列模拟器 SQLite 写入、读取、歌单、搜索、RSS 峰值及 PSS 采样 | 仪器每档一轮，数据层耗时不含页面渲染。长歌词全库、各规模冷启、首帧、滚动、CPU、缓存、电量及重组尚未完整量测 |
| F02 | 部分验证。5,000 条合成账本批量写入、重新加载、计数、指定歌曲删除及超长区间报表 | `ListeningLedgerTest`、`final/playback.log` 及回环重试记录 | 单次批量写入不代表长时稳定性。持续播放、反复拖动、主题切换、下载与播放并发及泄漏尚待压力验证 |
| F03 | 部分验证。凭据保护、退出清理、内容授权、配置脱敏及成员隔离 | `stats/privacy-review.md` 记录凭据异常、文档限长、排序脱敏、配对剪贴板标记和 CSV 保护的源码及测试边界。另见 `cloud/instrument-20261223-133314-938.log`、`audio/final133314.txt` | 已移除删除失败原始 URI 日志。系统依赖日志、临时文件过期、闲置授权释放、第三方 URI、签名音源实包及设备密钥失效待验 |
