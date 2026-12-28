# Cloudy 修复明细与复核入口

[综合交接](readiness-20261226.md) · [实测清单](readiness-live-20261226.md) · [初始基线与动态记录](../../build/evidence/ready-20261226-141056/status.md) · [最终证据](../../build/evidence/ready-20261227-053839/status.md)

按可单独描述的行为或工程缺口登记 **99 组**。其中 80 组影响用户操作、状态或运行路径，19 组涉及构建、验包与测试可靠性。均已修改源码或相应工具。证据可能是修前失败、离屏对照或可定位的旧分支。没有把每组都标为实机复现或修后实机通过。测试断言和预期结果适用各自夹具，平台风险按实测清单另验。

同一行为的多个尺寸、重试、负例和多轮修正只算一次。两个平台独立实现、独立故障的队列映射分别列明。跨组共同修复只保留一个编号。既有 W23 补丁、旧长稳、纯重排代码、每条 Lint 提示与环境阻塞都不单独计数。当前表的 G08–G11、F08–F11 及 M 编号用于本次汇总。

## A · 音乐库与滚动

产品 7 组，工程 0 组。Android JVM、合成万行及离屏。[专项记录](../../build/evidence/ready-20261226-141056/A/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/A/acceptance.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| A01 | 产品 | 分类、筛选和批量模式相互覆盖列表位置 | LibraryScreen、LibraryProjection | LibraryPagesTest / LibraryProjectionTest | AN02、06、07 |
| A02 | 产品 | 同名专辑及重复身份触发冲突键，可能误开另一专辑 | LibraryScreen、MusicRoutes、SearchScreen | 同名不同媒体 ID 列表、网格和搜索跳转 | AN02、06、07 |
| A03 | 产品 | 检索、分类或智能歌单输入更新后旧行仍可点选 | SearchScreen、LibraryScreen、SmartDiscoveryScreens | LibraryPagesTest、SmartDiscoveryTest | AN02、06、07 |
| A04 | 产品 | 重复历史条目按首个命中定位，时间戳相同会撞键 | RecentPlaysScreen | 万行历史重复与偏移回归 | AN02、06、07 |
| A05 | 产品 | 唱片、艺人标签与收藏改变后分类索引未及时更新 | DiscoveryLibrary | LibraryDiscoveryTest | AN02、06、07 |
| A06 | 产品 | 歌手收藏一次性组合万行，进入详情产生主线程峰值 | MusicRoutes、LibraryProjection | 一万首列表首屏语义行检查 | AN02、06、07 |
| A07 | 产品 | 曲库末项的更多入口无法完整滚出定位键遮挡 | LibraryScreen | 两种窗口的 lastSongMenuClearsLocateButton 回归 | AN02、06、07 |

## B · 封面、动画与重排

产品 11 组，工程 1 组。图像夹具、受控并发及离屏。[专项记录](../../build/evidence/ready-20261226-141056/B/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/B/acceptance.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| B01 | 产品 | 同一地址换图或目录图删除后仍复用旧封面 | LocalAudioScanner、LibraryScan、LocalArtwork | ArtworkRequestTest / ArtworkDecodeTest | AN02、06、07 |
| B02 | 产品 | 缩放未约束完整目标，重复并发解码累积临时位图 | LocalArtwork、LocalAudioScanner | 目标尺寸、32 个同图、16 个异图请求 | AN02、06、07 |
| B03 | 产品 | 读取中断与真实错误误入无图缓存，取消后仍可能写回 | LocalArtwork | 错误、修订号变化、移出视口和取消 | AN02、06、07 |
| B04 | 产品 | SAF 探测失败时媒体元数据读取器未可靠释放 | LocalAudioScanner | 无媒体、探测中断及资源清理 | AN02、06、07 |
| B05 | 产品 | 组件长期记住加载失败，恢复权限或网络后仍不重试 | CloudyComponents、DetailHeader | 失效与缺图占位回归 | AN02、06、07 |
| B06 | 产品 | 静止行仍启动动画，侧滑订阅扩散且连按可能重复提交 | SwipeActions、Motion | SwipeArtworkTest、万行决策次数 | AN02、06、07 |
| B07 | 产品 | 取色按原位图分配数组，折叠阈值未及时更新 | DetailHeader | 最大 32×32 采样、阈值代码复核 | AN02、06、07 |
| B08 | 产品 | 淡出层用错模糊规则，加载失败仍启动动态背景 | SceneBackground | 画面切换、尺寸与动效偏好复核 | AN02、06、07 |
| B09 | 产品 | 软件遮罩清空首页场景图，歌词背景出现断层 | SceneBackground、Glass | SceneMaskTest 及早期对照图 | AN02、06、07 |
| B10 | 工程 | 重排初始化在组合阶段产生写入，Lint 拒绝返回 Unit | ReorderableList | 初始化、SideEffect 及 Lint 复验 | AN02、06、07 |
| B11 | 产品 | 取消或被新顺序打断的拖动仍会提交 | ReorderableList | ReorderStateTest | AN02、06、07 |
| B12 | 产品 | 顺序回写后不能再拖，旧延时任务可覆盖新预览 | ReorderableList | 回写、二次拖动和迟到撤销 | AN02、06、07 |

## C · 会话、车机与控制

产品 11 组，工程 0 组。模拟事件与控制器替身。[专项记录](../../build/evidence/ready-20261226-141056/C/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/C/acceptance.md) · [车机入口](../../build/evidence/ready-20261226-141056/C/auto-lint.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| C01 | 产品 | 暂停与销毁保存了过时轮询位置，旧长音频断点残留 | PlaybackController | PlaybackLifecycleTest | AN01、04、05 |
| C02 | 产品 | 错误或网络恢复可能在暂停、焦点抑制期间跳歌 | PlaybackController、PlaybackLifecycle | 暂停、抑制与恢复状态机 | AN01、04、05 |
| C03 | 产品 | 过期流请求在文件删除后仍发布旧文件或错误 | QueueStreams | QueueStreamsTest | AN01、04、05 |
| C04 | 产品 | 双播放器交接中的缓冲和暂停未及时中断副播放器 | PlaybackAudioBridge | 交接暂停及过期事件 | AN01、04、05 |
| C05 | 产品 | 耳机单击延时可越过显式暂停或停止 | HeadsetClicks、CloudyPlaybackService | 可控时钟与耳机键事件 | AN01、04、05 |
| C06 | 产品 | 移除任务后绑定未释放，失败空闲状态仍保留服务 | BackgroundKill、CloudyPlaybackService | 后台状态和任务移除条件 | AN01、04、05 |
| C07 | 产品 | 重连时改模式可能写空队列，系统模式变化未回读 | PlaybackController | 恢复、顺序与随机状态 | AN01、04、05 |
| C08 | 产品 | 车机追加、重排、删除可能替换或错配手机队列 | CloudyAutoLibraryCallback、CloudyPlaybackService | 车机请求及实际时间线映射 | AN05 |
| C09 | 产品 | 过滤不可播项后车机选择错位，搜索遗漏后段可播项 | CloudyAutoLibraryCallback、ExternalOpener | 车机选择、语音意图与路由 | AN05 |
| C10 | 产品 | 首次同意前外部绑定即可初始化播放器与设备监听 | CloudyPlaybackService、PlaybackLifecycle | 门控、重入和销毁后的迟到请求 | AN05 |
| C11 | 产品 | 慢语音结果可能撤销淡出中的新暂停 | PlaybackController、ExternalOpener | controlRevision 先于连接、定位及淡出推进 | AN05 |

## D · 页面、播放器与手势

产品 9 组，工程 0 组。布局、语义、离屏与回调。[专项记录](../../build/evidence/ready-20261226-141056/D/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/D/acceptance.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| D01 | 产品 | 长进度、窄屏和横屏控制挤压，切歌目标偏小 | NowPlayingScreen | VisualMatrixTest、横竖屏时间标签 | AN06、07、08 |
| D02 | 产品 | 黑胶区域挤占歌词高度，真实离屏图裁切歌词 | NowPlayingScreen | 320dp 130% 深色图与逐行边界 | AN06、07、08 |
| D03 | 产品 | 跟句动画误触发手动浏览延时，快速定位停在旧句 | NowPlayingScreen | PlayerScreensTest 连续第 15、37、2 句 | AN06、07、08 |
| D04 | 产品 | 黑胶封面地址非空但不可解码时缺少回退 | NowPlayingScreen | 黑胶失败态及音符回退 | AN06、07、08 |
| D05 | 产品 | 窄屏首页入口标签截断或孤字换行 | DiscoverScreen | 320dp 130% 四项单行与副标题对齐 | AN06、07、08 |
| D06 | 产品 | 我的页面五位曲数挤压标题或裁切 | MineScreen | 12,345 首合成库 | AN06、07、08 |
| D07 | 产品 | 重建后丢失仅本地搜索范围 | SavedNavigation | SavedNavigationTest | AN06、07、08 |
| D08 | 产品 | 六格配对码缺少实际编辑内容，焦点与输入不同步 | PrivateCloudScreen | CloudPagesTest 输入和焦点回归 | AN06、07、08 |
| D09 | 产品 | 已配对页面缺少用户确认续播入口 | PrivateCloudScreen、CloudSyncHost | 确认、忽略、更换提示和失配搜索 | AN06、07、08 |

## E · 桌面播放、曲库与缓存

产品 13 组，工程 0 组。Windows 宿主、临时文件与离屏。[专项记录](../../build/evidence/ready-20261226-141056/E/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/E/acceptance.md) · [下载测试复核](../../build/evidence/ready-20261226-141056/E/race-followup.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| E01 | 产品 | 主动重扫仍引用已退役的旧下载封面 | downloads.go | W23 重扫与重启 | WN03 |
| E02 | 产品 | 旧嵌入图文件已损坏仍报告恢复成功 | downloads.go、own_covers.go | W23 损坏、只读和不可写目录 | WN03 |
| E03 | 产品 | 重置共享图后歌曲可能仍指向旧副本 | own_covers.go、local_library.go | 共享引用和双索引 | WN03 |
| E04 | 产品 | 旧监听回调可取消同路径新监听，退出漏收迟到注册 | local_library.go | 监听代次及退出期间完成注册 | WN03 |
| E05 | 产品 | 首次注册失败未重试，失效监听可能重复循环 | local_library.go、watch_windows.go | 重试、丢失通知和补扫 | WN03 |
| E06 | 产品 | 亚秒短歌拖动中点落到零 | ui_player.go | 800 ms 合成位置 | WN02、03、04 |
| E07 | 产品 | 在末秒暂停后继续可能误回起点 | internal/player/player.go | TestResumeSubsecondTrack | WN02、03、04 |
| E08 | 产品 | 图片池清理可能波及无关文档或音频 | art_disk.go | TestArtwork 系列缓存归属 | WN02、03、04 |
| E09 | 产品 | 歌曲缓存清理可能误删同后缀普通文件 | internal/player/cache.go | cache_ownership_test.go | WN02、03、04 |
| E10 | 产品 | 损坏的图片池条目反复失败且无法恢复 | artwork.go、art_disk.go | 损坏读取、完整解码与原子替换 | WN02、03、04 |
| E11 | 产品 | 损坏会话的超大毫秒值溢出为负数 | internal/player/player.go | 会话位置边界及合法队列保留 | WN02、03、04 |
| E12 | 产品 | 重复曲目导致行键崩溃，删除可能操作另一实例 | ui_queue.go、app.go | 重复实例、菜单与删除回归 | WN02、03、04 |
| E13 | 产品 | 200% 极窄窗口播放队列入口消失 | ui_player.go、ui_queue.go | 880×580 双主题及定位回归 | WN02、03、04 |

## F · 私人云、服务端与同步

产品 8 组，工程 3 组。临时库、回环和故障注入。[专项记录](../../build/evidence/ready-20261226-141056/F/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/F/acceptance.md) · [归档](../../build/evidence/ready-20261226-141056/F/tarpack.md) · [测试线程](../../build/evidence/ready-20261226-141056/F/race-followup.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| F01 | 产品 | 桌面按错误顺序或原下标上传，超长队列可能错位 | ui_private_cloud.go、extras_profile.go | 随机、过滤、当前项窗口 | CL01–03、SV01–03 |
| F02 | 产品 | 自己的回执重装了精简队列或暂停位置 | ui_private_cloud.go、protocol_ext.go | 回显及显式恢复区别 | CL01–03、SV01–03 |
| F03 | 产品 | 丢回执后的离线新编辑被误清 | ui_private_cloud.go、replica.go | TestCloudQueueLostReply 等 | CL01–03、SV01–03 |
| F04 | 产品 | 确认从头时旧曲仍保留非零进度 | ui_private_cloud.go | TestCloudQueueConfirmationIncludesZero | CL01–03、SV01–03 |
| F05 | 产品 | 审批后撤销或停用，领取仍误报成功 | family_auth.go | TestWithdrawnReservationIsNotReportedAsApproved | CL01–03、SV01–03 |
| F06 | 产品 | 过期预留在管理端首次刷新仍占名额 | adminpages.go | TestAdminMemberPageReclaimsBeforeFirstRender | CL01–03、SV01–03 |
| F07 | 产品 | 展示字段误带本机路径或临时地址进入可同步内容 | protocol.go、protocol_ext.go | 可移植字段及回环传输断言 | CL01–03、SV01–03 |
| F08 | 产品 | 桌面在线同曲换队列时暂停位清零，旧续播提示残留 | ui_private_cloud.go | 4200 → 6800、0、4200 与旧服务回显 | CL01–03、SV01–03 |
| F09 | 工程 | 资源校验器接受缺阶段、漏进程或不符摘要 | scripts/server/measure | 原 8 个误收样本与双阈值边界 | SV02 |
| F10 | 工程 | 代理用例依赖外部 DNS 失败 | internal/privatecloud/proxy_test.go | 只走回环及直连选择断言 | CL03 |
| F11 | 工程 | Linux Server 归档通用校验漏判路径、缺件和损坏尾部 | scripts/server/linux/tarpack | 21 个异常样本 | LS01 |

## G · Linux 与构建工具

产品 5 组，工程 6 组。主机夹具及静态验包。[专项记录](../../build/evidence/ready-20261226-141056/G/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/G/acceptance.md) · [Windows 验包器](../../build/evidence/ready-20261226-141056/G/windows-review.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| G01 | 产品 | 相对 XDG 变量使菜单、配置和缓存根目录错位 | linux_desktop.go、install.sh.tmpl | 相对与绝对路径夹具 | LX01–03、LS01、WN01 |
| G02 | 产品 | 远程 file URI 可能被当成本机同路径文件 | linux_desktop.go | 本地、远程、片段和特殊字符 | LX01–03、LS01、WN01 |
| G03 | 产品 | 缺全局快捷键门户被误报为按键冲突 | keys.go、ui_shortcuts.go | 不支持、已占用和恢复回归 | LX01–03、LS01、WN01 |
| G04 | 产品 | 用户安装器未核对指定归档内容与目标架构 | install.sh.tmpl、main.go | 主机、架构与摘要前置检查 | LX01–03、LS01、WN01 |
| G05 | 产品 | 菜单替换失败可能丢失旧安装或覆盖他人入口 | install.sh.tmpl | 失败、恢复失败及已提交三组替身 | LX01–03、LS01、WN01 |
| G06 | 工程 | 新增源文件或打包器、原始输出变化未被检测 | candidate-inputs.ps1、build-candidates.ps1 | 13 项漂移回归 | LX01–03、LS01、WN01 |
| G07 | 工程 | Linux 归档别名、追加内容和权限异常未完整拒绝 | archive.go、main.go | ELF、ar、tar、deb 与 MIME 回归 | LX01–03、LS01、WN01 |
| G08 | 工程 | Windows 根清单与 Server 内清单可能缺漏 | scripts/buildproof/payload_verify.go | 固定 26 项及两份各五项回归 | WN01 |
| G09 | 工程 | 双 ZIP 重复名与路径别名会掩盖真实载荷 | scripts/buildproof/payload_verify.go | 逐项读取与哈希阴性夹具 | WN01 |
| G10 | 工程 | NSIS 插件和安装载荷集合未精确约束 | scripts/buildproof/payload_verify.go | 固定四个辅助文件及十六个载荷 | WN01 |
| G11 | 工程 | Linux Server 缺少组合署名及目标程序身份核验 | build-linux-packages.ps1、tarpack/server.go | 固定九项、两架构、错入口及许可校验 | LS01 |

## H · macOS 与归档

产品 2 组，工程 3 组。主机替身与静态验包。[专项记录](../../build/evidence/ready-20261226-141056/H/brief.md) · [交叉复核](../../build/evidence/ready-20261226-141056/H/acceptance.md)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| H01 | 产品 | 刘海浮窗关闭后仍有问候、轮询和屏幕回调 | ui_notch.go | 迟到事件回归及释放检查 | MC01、02 |
| H02 | 产品 | 跟踪区持有计数与部分监听注册失败清理不完整 | notch_darwin.go | 生命周期审阅、主机替身与交叉检查 | MC01、02 |
| H03 | 工程 | plist 嵌套或重复字段可掩盖必需顶层键 | scripts/desktop/mac.go | 文档声明与元数据异常样本 | MC01 |
| H04 | 工程 | Mach-O 部署版本和临时签名元数据检查不完整 | scripts/desktop/mac.go | 最低版本、CPU 与签名头截断 | MC01 |
| H05 | 工程 | ICNS 仅核对图片头，尾部损坏可能漏检 | scripts/desktop/mac.go | 八图层解码与损坏负例 | MC01 |

## M · 主代理集成

产品 14 组，工程 6 组。隔离回归与归档检查。[程序输入](../../build/evidence/ready-20261227-053839/main/freeze2-build.sha256) · [最终文件审查](../../build/evidence/ready-20261227-053839/main/artifact-review.log)。

| 编号 | 类型 | 旧行为或源码依据 | 修复位置 | 复核线索 | 后续实测编号 |
|---|---|---|---|---|---|
| M01 | 产品 | 下载列表逐项线性查找、空标识或旧点击可能错选文件 | DownloadLibrary、MainViewModel、DownloadsScreen | DownloadLibraryTest、LoadedStateTest | AN07 |
| M02 | 产品 | 文件 URI 的加号、混合大小写和字面路径可能被误归类 | LibraryManager | folderNamesDistinguishLiteralPathsFromUriEncoding | AN07 |
| M03 | 产品 | 分次读取保存的队列、选择和进度会混用不同快照 | CloudyDatabase、CloudyRepository | queueAndPositionAreOneReadAndMissingSelectionCannotBeShared | CL02 |
| M04 | 产品 | Android 过滤当前项时进度移给邻曲，长消息超限 | CloudPlaybackSync | aRejectedCurrentTrackNeverLendsItsTimeToANeighbour、窗口双上限 | CL02 |
| M05 | 产品 | 持久文件别名可误读复用的 URI 或陷入循环 | CloudyDatabase | borrowedFileLinksRejectReusedUrisAndCycles | CL02 |
| M06 | 产品 | 独立的进度和队列响应可将不同歌曲合并 | CloudPlaybackSync、CloudSyncCoordinator | independentRepliesCannotCombineTwoSongs | CL02 |
| M07 | 产品 | Android 回执丢失后本机新编辑被误确认 | CloudPlaybackSync | ownReplyAfterTimeoutDoesNotAcknowledgeNewEdits | CL03 |
| M08 | 产品 | 可选同步中断丢失已提交摘要，或导入掩盖撤权 | CloudyRepository | committedRowsSurviveOptionalFailureAndRevocationWins、importedRowsCannotHideDeviceRevocation | CL03 |
| M09 | 产品 | 自动任务排队或容量失败补拉期间账号、范围或状态已变 | CloudyRepository、CloudSyncHost | changingMemberDuringStorageFailureStopsReadOnlyRetry | CL03 |
| M10 | 产品 | 同曲不同队列实例或暂停微调未触发同步标记 | CloudSyncHost | pausedSeekAndRepeatedSongChangeTheSyncMarkWithoutTickNoise | CL02 |
| M11 | 产品 | Windows 异步监听缓冲区在可移动栈上，通知超时 | watch_windows.go | 两原例三轮及 TestLibraryWatchPendingAcrossGC | WN03 |
| M12 | 产品 | 退出后仍可能交付打开或拖入的文件批次 | drop.go、open_files.go、internal/local | 迟到投递、取消、完整排序及 2000 首上限 | WN03、MC01 |
| M13 | 产品 | Linux 运维脚本将控制失联的存活或未知进程误报为已停止 | manage-server.sh | 4 个原失败，修正后 15 个分支全部通过 | LS01 |
| M14 | 工程 | 单看对齐不能证明 APK、AAR 与独立 JNI 同源且架构正确 | mobile/tools/elfalign、build-android.ps1 | 错架构、旧库、缺件、重复与导出断言 | AN01 |
| M15 | 工程 | 不同批次可能覆盖已有归档，Windows 快照缺逐件输入摘要 | windows-candidate.ps1、build-android.ps1、build-linux-packages.ps1 | 批次独占、暂存归属、独立输入逐项复算 | WN01、LS01 |
| M16 | 工程 | 自动同步测试未串行安装计时器与回调 | private_auto_sync_test.go、repair_group2_test.go | 重启与静默拉取的原竞态及修后复跑 | CL03 |
| M17 | 工程 | 并行下载任务可能读到已恢复的全局测试替身 | downloads.go、app_state.go、jobqueue_test.go、ui_playlist_batch_test.go | 双实例派发、取消、队列和 UI 原断言 | AN08、WN03 |
| M18 | 产品 | 桌面空页面在短工作区不能滚出播放栏，欢迎页和返回入口受阻 | ui_empty_state.go、ui_independent.go、ui_downloads.go、ui_local.go | TestEmptyActionsClearPlayerBar，八个页面各三档缩放 | WN04、LX02、MC02 |
| M19 | 工程 | 只同步喜欢时，两次响应可能跨秒，清单比较误判动态年龄 | cloud_scope_integration_test.go | TestScopeIntegrationManifestIsolation，跨秒对照与六项负例 | CL03 |
| M20 | 工程 | 封面优先级用例把零耗时替身的完成次序当作实际派发次序 | audit_deskui_test.go | TestCoversLoadNewestFirst，精确出队与八个读取器分批完成，常规和竞态各 200 次 | WN03、LX02、MC02 |

## 证据使用说明

- M20 在普通第 4 片出现后，[原用例独立复跑](../../build/evidence/ready-20261227-034241/main/cover-timing.log)100 次中有 24 次失败。将生产队列在加载器全部等待时逐项复制，用相同的出队函数检查 10 个可见项的精确顺序，另让 8 个读取器在同一批次内并发完成后再进入下一批。原数量、淘汰、重试、完成顺序界限和十秒上限保留。两档并发下[400 轮复验](../../build/evidence/ready-20261227-034241/main/cover-fixed-summary.log)全部通过，包含 200 轮竞态检测。未修改生产调度器。

- M19 属于测试误报。隔离回环的两次[跨秒复现](../../build/evidence/ready-20261227-012740/main/scope-repro.log)均没有发出附加同步请求，未创建本机导入列表，游标、版本、更新时间、来源和内容不变。修复后先校验服务端返回的年龄落在每次请求的有效时间内，再以同一时刻对比两个快照。保留原有断言，另用[负例](../../build/evidence/ready-20261227-012740/main/scope-guard-summary.log)核对错误年龄、游标、版本、更新时间、来源和内容都能被拒绝。

- M18 由主代理复看第二次试包的 200% 离屏图后独立复现。[原测试](../../build/evidence/ready-20261227-012740/main/empty-baseline.log)的 24 个子例中有 11 个失败，[修后](../../build/evidence/ready-20261227-012740/main/empty-final.log)三档缩放共 24 个通过。另有[修前图](../../build/evidence/ready-20261226-223009/main/offline-empty-old/)与[最终图](../../build/evidence/ready-20261227-053839/main/offline-viewport/)。只有 Windows 测试器中的边界与点击结论，目标系统的 DPI 与输入仍待验证。

- A07 的 400dp 和 320dp 130% 触控断言由专项交接之后追加。两张结果均在最终 Android 离屏目录。B10 是组合阶段写入问题，计入工程。D09 计用户入口，M06 计两种不同步响应的匹配。计时器与下载替身的测试问题各合并一次。
- E 交叉复核中的虚拟时钟方案在扩大复验时会等待 MyGo 常驻绘制线程。最终实现按下载实例保存读取函数并在派发时捕获。原超时栈保存在[测试器日志](../../build/evidence/ready-20261226-141056/main/fixture-timeout.txt)，修正后的[联合复跑](../../build/evidence/ready-20261226-141056/main/fixtures-v2-race.log)和[双实例用例](../../build/evidence/ready-20261226-141056/main/queue-race-final.log)独立留存。
- F 的首次过期预留显示问题仅以 HTTP 响应验证，Web 实拍待更新。H 的主机替身没有调用 Keychain 或原生事件系统。旧服务只在回显内容可识别时才能区分本机回执，跨设备唯一性和相同元数据的极端情形仍要实测。
- 当前 Android、桌面与 Server 的原始自动化和限制分别见综合报告。测试器内存上限导致的 LX 子进程竞态插桩失败单列为环境阻塞，不计为已修产品缺陷。
