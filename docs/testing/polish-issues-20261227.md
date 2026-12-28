# Cloudy 产品精修问题台账

[综合交接](polish-20261227.md) · [按流程复验](polish-flows-20261227.md) · [图集](../../build/release/polish-20261227-112042-r8/comparison.html) · [逐文件差异清单](../../build/evidence/polish-20261227-112042/main/integrated8.tsv) · [JVM 自动化明细](../../build/evidence/polish-20261227-112042/main/r8-jvm-tests.tsv)

本轮登记 **145 组**，其中 141 组直接涉及使用体验、运行路径或数据状态，4 组涉及构建和组件规范。以上一批已包含未提交改动的工作树为起点。旧 99 组、同一问题的多端复核、尺寸、断言和反复修订不重复累计。编号沿用各组原始记录，A13、A14 已并入工程项。H 独立反例按实际修复归属登记。

每行列出修前入口、改动位置和复核线索。部分项目依据旧分支阅读及回归保护，有明确修前失败时保留失败证据。所有项目的设备和实际运行状态均待验。应用测试对应 XML 位于 [本轮打包测试](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/)，Go 按包和顶层名称查 [普通与竞态清单](../../build/evidence/polish-20261227-112042/main/go-tests8.tsv)。

## A · Android 日常界面

17 组。[已连接账号的最终复核](../../build/evidence/polish-20261227-112042/A/round6-review.md) · [专项记录](../../build/evidence/polish-20261227-112042/A/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/A/final-readback.md) · [修订与反例](../../build/evidence/polish-20261227-112042/A/revision3.md)。实测关联 AN02、AN06、AN07、AN08。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|A01|首页缺图入口图形重复，140% 字体下四字标题掉行|DiscoverScreen 分用心形、波形、时钟和唱片，窄屏等宽排布|A-home-320-dark-140|
|A02|首页小按钮难点，首页历史入口的同键记录可冲突|头像和操作扩到 48 dp，补场景长按语义，历史按出现位置区分|PolishDailyPagesTest|
|A03|我的页面自带省略号，较长身份说明被限制|MineScreen 完整显示连接入口，允许状态换行|D-mine-320-dark-130|
|A04|空库添加触区小，过期目录要先开菜单|AddMusic 扩大触区，失效的启用目录可直接重新授权|A-scan-expired-320-light-140|
|A05|搜索失败需返回页头，输入和重试不易定位|SearchScreen 就地重试并补名称，未启用来源不发请求|A-search-error-320-light-140|
|A06|筛选中退出多选会先丢查询，文件夹分段挤字|LibraryScreen 处理返回次序、输入法和窄屏宽度|A-library-320-light-140|
|A07|歌单筛选零命中丢退出键，返回路径不同|PlaylistDetailScreen 保留操作条，筛选即聚焦|A-playlist-filter-320-dark-140|
|A08|十个主题色在大字窄屏互挤|SettingsScreen 分两行，保留色样及各自的 48 dp 区域|A-settings-320-dark-140|
|A09|更正配对码后仍显示旧错误|PrivateCloudScreen 编辑时清理错误，等待提交时限制重复操作|A-pair、A-login|
|A10|下载标题与失败提示挤在一行，横屏确认被裁|DownloadsScreen 调整标识、换行和提示的滚动范围|A-download、A-download-prompt|
|A11|删除被拒后，已完成行看不到失败原因|保留原记录和重试，行内可读提示区分失败|PolishReviewDownloadTest|
|A12|专辑时长断行，横屏歌手页头挤走歌曲|DetailHeader 收紧封面，无图歌手按内容确定高度|A-artist、A-album|
|A15|横屏原坐标二次触摸会误同意或退出|ConsentDialogs 只拦截跨步骤重复触摸，保留键盘与语义激活|PolishDailyConsentTest，修前 2 例失败|
|A16|已连接账号长昵称挤掉管理员标识，密码、邀请和冲突按钮截字|PrivateCloudScreen 按剩余宽度排布身份、账号和冲突卡，操作高度至少 48 dp|[身份](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-identity-320-light-140)、[账号](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-account-320-dark-140)|
|A17|同位置双击直接移除设备，取消键被挤空，旧确认在解除忙碌后重现|危险确认移至独立行。标识、授权记录、成员或同帧忙碌变化均使确认失效|[最终旧版](../../build/evidence/polish-20261227-112042/main/connected-confirm-red.log)、[PolishDailyConnectedCloudTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyConnectedCloudTest.xml)|
|A18|相邻通知操作触区小，50 ms 连点派发两次|PrivateCloudScreen 分离两个通知的操作，按长整型标识报告按钮、处理中和失败后重试|[卡片](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-conflict-320-light-140)、[PolishDailyConflictActionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyConflictActionTest.xml)|
|A19|歌单排序与新建相邻且仅 28 dp，完成调序高 41 dp|LibraryPlaylists 保留 18 dp 图形，给操作分别留出 48 dp，标题按剩余宽度排版|[十万条歌单](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-header-320-light-140)、[PolishDailyPlaylistHeaderTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPlaylistHeaderTest.xml)|

## B · Android 播放与动效

15 组。[专项记录](../../build/evidence/polish-20261227-112042/B/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/B/final-readback.md) · [修订与反例](../../build/evidence/polish-20261227-112042/B/revision3.md)。实测关联 AN02、AN04、AN06、AN08。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|B01|迷你条和导航阴影混在一起，进度跨曲复用|CloudyComponents 减轻阴影，切歌时重置转盘和进度|D-home、B-expand|
|B02|唱针压住封面，音符碰轴心，背景有硬圆边|NowPlayingScreen 调整针头轨迹和缺图图案，光晕铺满画面|D-player、M-art-vinyl|
|B03|标题、错误操作与输入框命中范围不足|合并同一标题动作，重试、跳过、关闭和输入区域各自可达|PolishPlayerRegressionTest|
|B04|拖动取消仍提交了 30 秒定位|CloudyScrubBar 分离取消与完成，定位使用同一精度|B-scrub-cancel|
|B05|切歌或快速返回复用旧歌词、旧回调和拖移量|按曲目标识重建交互层，恢复拖移并读取当前回调|B-track、B-expand、B-heart|
|B06|双语切句叠字，单行无逐字时间时大小不齐|原译文共用过渡，保留末句、音译和减少动效偏好|B-lyric-next|
|B07|无时间轴歌词可误跳到开头|纯文本取消定位和跟随，保留复制与分享|PolishPlayerRegressionTest|
|B08|侧滑取消可能误删，重排被拒后预览滞留|QueueSheet 区分取消和松手，重排等确认，连按只提交一次|B-queue、B-reorder|
|B09|快速两次返回可能让旧回调关闭新弹层|CloudySheet 关闭期间消重，取消旧完成回调|PolishPlayerRegressionTest|
|B10|推荐理由落到副标题，和音质标识混排|TrackRow 将理由放回歌名右侧，保留满七天即失效规则|PolishPlayerLabelTest|
|B11|切向暗图或坏图时，旧场景补暗提前消失|SceneBackground 让每张图携带自己的遮罩退场|PolishPlayerShadeTest，修前 3 例失败|
|B12|定时生效时剩余时间只剩窄列，十二小时摘要被拆为四行|PlayerMorePanels 用实际宽度排时间和按钮，速度与重置也可自然换行|[大字定时](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-timer-320-light-140)、[横屏](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-timer-640x320-dark-140)|
|B13|从歌词管理页底返回原文不易定位，颜色和模式选项彼此拥挤|PlayerMorePanels、PlayerExtraPanels 让显示选项换行，颜色支持单选和 48 dp 触区|[歌词选项](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-lyrics-320-light-140)、[末端](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-lyrics-bottom-320-light-140)|
|B14|横屏歌词卡片只剩预览，看不到可选行|LyricCard 在短横屏并列预览与列表，其他尺寸按剩余高度限制预览|[横屏选行](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-card-640x320-light-140)、[PolishPlayerSheetReadabilityTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerSheetReadabilityTest.xml)|
|B15|队列当前标题与撤销、歌词版本与计时区操作对比不足，撤销节点高 46 dp|QueueSheet 与播放器面板使用文字专用色，撤销、预设、导出和选择入口校验触区|[队列](../../build/release/polish-20261227-112042-r8/comparison.html#M-queue-text-320-light-140)、[修前失败、修订与复验](../../build/evidence/polish-20261227-112042/main/sheet-results8.md)|

## C · Android 曲库、后台与下载

15 组。[专项记录](../../build/evidence/polish-20261227-112042/C/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/C/final-readback.md) · [修订与反例](../../build/evidence/polish-20261227-112042/C/revision3.md)。实测关联 AN03、AN04、AN05、AN07、AN08。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|C01|加载中或不完整的目录可能被当成空目录|LocalAudioScanner 在源不完整时保留曲目及扫描水位|PolishPerfRecoveryTest|
|C02|重复歌曲撤销后回到第一个同名位置|按移除位置反推原行，同时复核标识|PolishReviewQueueTest|
|C03|播放器已停时外部暂停未撤销网络恢复|CloudyPlaybackService 清理外部暂停及停止后的等待，销毁后拒绝迟到命令|PolishPerfRecoveryTest|
|C04|排序与筛选重复规范格式和创建列表|LibraryManager 每次规范化一次，排序独占缓冲区|PolishPerfLibraryTest|
|C05|同图等待者各自创建多余的 Deferred|LocalArtwork 仅请求所有者创建共享对象|PolishPerfArtworkTest|
|C06|下载完成后已预取的网络地址继续优先|按下载键撤下旧地址、坏件和来源标记，下一次解析可用本地副本|PolishPerfDownloadTest|
|C07|筛选后打开详情再返回丢位置|LibraryProjection 按分段和查询分别保存，加载时不覆盖|PolishReviewScrollTest|
|C08|旧车机检索晚到后替换当前队列|应用前核对控制序号和服务状态，暂停或释放优先|PolishPerfRecoveryTest|
|C09|车机整队替换后沿用原私人 FM 来源|整队重置来源和旧撤销，单项编辑保留来源|PolishPerfRecoveryTest，另见 E11|
|C10|删除影响零行或提供方拒绝时误清任务|DownloadManager 仅在成功或确证文件消失时清理|PolishPerfDownloadTest|
|C11|物理删除后曲库写满，失败状态无法区分|保留待处理记录，区分文件已经移除与文件未删成|PolishPerfDownloadTest|
|C12|损坏的任务副本可能被解释为空队列|DownloadStateCodec 优先完整副本，双坏保留可读行且不清孤立封面|PolishReviewRestoreTest|
|C13|集合、树下目录及无关歌词存在误删风险|校验单项、编号、文件属性、MIME 和同树歌词归属|PolishPerfSafetyTest、PolishMainStorageTest|
|C14|删除重试可能再次删除同路径新文件|预留任务标记，重放旧清单后仍只处理记录，排除播放和容量计数|PolishPerfSafetyTest、PolishMainCleanupTest|
|C15|外部临时音频零导入或部分成功仍提示全部成功|ExternalOpener 核对可保留副本和实际导入数|PolishPerfSafetyTest|

## D · Windows 与共享桌面界面

9 组。[专项记录](../../build/evidence/polish-20261227-112042/D/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/D/final-readback.md) · [修订与反例](../../build/evidence/polish-20261227-112042/D/revision3.md)。实测关联 WN03、WN04、LX02、MC02。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|D01|窄侧栏搜索提示断在半句|ui_independent.go 依可用宽度选取提示|list-880x580-150|
|D02|极窄批量栏的取消、加入队列越界|让栏跨过侧栏并为它保留空间|BoundsBefore、BoundsFirst|
|D03|长菜单最后三项滚不到|ui_pane.go 同时计入返回、分隔和搜索行|menu-end-880x580-200|
|D04|窄播放页封面遮标签，歌词与清空按钮越界|ui_nowplaying.go 上下分区并裁剪歌词窗格|PaneBefore、PaneSecond|
|D05|未入队的重排也先改变界面|ui_song_drag.go 成功入队后再展示顺序|H/playlist-before、BoundsFirst|
|D06|移除或批量喜欢被拒仍清空选择|ui_playlist_batch.go 保留可重试的选择集|BatchLikeBefore、BatchLikeAfter|
|D07|设置末项和所选分类局部不可见|ui_settings.go 压缩短屏间距，选中分类滚入可见范围|NarrowFinal、FinalShort|
|D08|极窄歌单首尾和操作被播放器或浮钮遮住|侧栏临时限宽，分配时长与浮动按钮区域|NarrowBefore、NarrowFinal|
|D09|两次排队拖动均失败且回读失败时退到中间顺序|按歌单保留最后确认状态，过滤旧结果|revision3-Before、revision3-Final|

## E · 共享核心、音频和推荐

13 组。[专项记录](../../build/evidence/polish-20261227-112042/E/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/E/final-readback.md) · [修订与反例](../../build/evidence/polish-20261227-112042/E/revision3.md)。实测关联 AN04、AN05、AN07、WN02、CL02。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|E01|不同歌手同名专辑互相加分|Go 使用专辑艺人或主唱，Android 优先媒体专辑 ID|EInitial、PolishCoreRecommendationTest|
|E02|FM 刷新可选回同一录音或已排除项|合并会话与外部排除，保留现场版本，使用传入日期|EGoFinal、PolishCoreRecommendationTest|
|E03|浮点 WAV 的非有限采样传播到分析与输出|按采样静音异常值，保留其他通道和合法余量，严格验源仍拒绝坏件|EStrictBefore、EStrictAfter|
|E04|换源将导入清单多条重复录音压成一行|store.go 逐行更新，保留行号和歌词覆盖|EStorageBefore、EStorageAfter|
|E05|目标记录损坏时可能丢原收藏|解码或身份不符即报错，由事务保留原记录|EStorageBefore、EGoFinal|
|E06|旧听歌周报迁移可覆盖损坏目标并删旧件|listen_log.go 暂缓迁移并保留两份原件|EStorageAfter|
|E07|音频分析末块超出时间窗|transition.go 按剩余帧读取，20 秒 8 kHz 恰为 160,000 帧|EEdgeBefore、EEdgeAfter|
|E08|异常续播毫秒值显示为零秒可续播|session.go 拒绝负值和溢出，保留合法超长位置|EResumeBefore、EResumeAfter|
|E09|日推排序重复拷贝整条记录|daily.go 排序引用和理由，选中后才复制|EQualityBench|
|E10|歌单候选重复生成标识并扩容|复用身份并按需分配，保留输入顺序|EQualityBench|
|E11|旧 FM 评分完成后覆盖新队列或忽略新屏蔽|MusicInsights 在应用前核对控制、当前歌曲和偏好|PolishCoreFmRaceTest，修前 4 例失败|
|E12|撤销普通列表后只恢复 FM 来源，未恢复续填|来源随整队提交，按实际来源和当前行续填|PolishCoreFmRevisionTest|
|E13|同名异曲负反馈共用一句提示，旧按钮可作用于新曲|将撤销和少推歌手绑定同一反馈对象|PolishReviewUndoTest、PolishCoreFmRevisionTest|

## F · 私人云、独立服务端与恢复

13 组。[专项记录](../../build/evidence/polish-20261227-112042/F/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/F/final-readback.md) · [修订与反例](../../build/evidence/polish-20261227-112042/F/revision3.md)。实测关联 CL01、CL02、CL03、SV01、SV03。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|F01|桌面把手机本地占位当成在线来源|ui_private_cloud.go 核对本地文件或本机匹配，失败保留原队列|CloudBefore、CloudFinal|
|F02|目标来源已卸载仍可覆盖队列|复核当前来源、可用下载和目标索引|CloudRevokedBefore、CloudFinal|
|F03|撤权后仍有迟到的待接续队列|markCloudRevoked 清除未确认接续及待应用队列|CloudRevokedBefore|
|F04|审批过期清理失败仍展示可用名额|family_auth.go、users.go 传播错误，Web 角标与正文共享读取|CloudApprovalBefore、CloudApprovalAfter|
|F05|Android 远端键缺失后可能按同名误匹配|在线按来源和键，本机复核歌手与时长|PolishCloudRecoveryTest、PolishReviewContinuationTest|
|F06|授权后同步范围损坏会重新启用默认自动同步|范围无效时停止沿用确认，恢复同样核对|PolishCloudRecoveryTest|
|F07|成员绑定、游标、同步时间和导入提示分步清理|CloudSyncSession 同一事务重置本地数据库状态|PolishCloudRecoveryTest|
|F08|缺少曲目或旧卡片仍可恢复及删除副本|校验完整性和当前副本，缺项保留原件|PolishCloudRecoveryTest|
|F09|同毫秒备份相互覆盖，预览后内容可变化|同目录暂存、刷盘和原子写入，确认时复查快照|PolishCloudRecoveryTest|
|F10|冲突通知缺少成员隔离|用自增编号划分退出前后的所属区间，损坏时不展示|PolishCloudRecoveryTest|
|F11|重绑前的确认、恢复和播放附加同步可晚到|按连接代次复核历史、接续、游标及恢复操作|CloudPlaybackSync、CloudSyncHost|
|F12|最后一次 SQL 成功但 COMMIT 失败仍丢待接续提示|提交成功后再发布连接代次、范围和内存状态|PolishCloudCommitTest|
|F13|非事务回调的补偿也失败时仍声称已回滚|按实际结果展示并保留恢复点|PolishCloudCommitTest|

## G · 平台行为

7 组。[专项记录](../../build/evidence/polish-20261227-112042/G/acceptance.md) · [冻结复读](../../build/evidence/polish-20261227-112042/G/final-readback.md) · [额外补验](../../build/evidence/polish-20261227-112042/G/supplement-results.md)。实测关联 WN01、WN04、LX01、LX02、LX03、MC01、MC02。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|G01|鼠标在上方另一块显示器也会触发展开|ui_notch.go 对热区增加屏幕上界|Before、After|
|G02|迟到快捷键在录制或解绑后仍执行|keys.go 分派时复核绑定和录制状态|Before、After|
|G03|倒计时不足一分钟时显示零分钟|末分钟按秒显示并更新|Before、After|
|G04|旧定时关闭回调可能取消新计划|窗口线程核对预约时间和状态|After|
|G05|托盘不可用仍提示隐藏到托盘|保留偏好并按平台解释实际关闭行为和恢复入口|TrayBefore、TrayFinal|
|G06|跨平台描述误称暂停进度都会变黄|ui_settings.go 按 Windows、Linux 启动器和 Dock 区分说明|CompactFinal|
|G07|输出设备重名可冒充系统默认或未连接占位|outputs.go 预留系统标签，按设备 ID 选取|OutputBefore、OutputAfter|

## M · 主代理集成与补漏

52 组。[播放行对比度](../../build/evidence/polish-20261227-112042/main/track-contrast7.md) · [备份、恢复和设备授权](../../build/evidence/polish-20261227-112042/main/restore-r6.md) · [主代理施工记录](../../build/evidence/polish-20261227-112042/status.md) · [独立审查](../../build/evidence/polish-20261227-112042/H/acceptance.md) · [撤销复核](../../build/evidence/polish-20261227-112042/H/revision3.md)。实测关联 AN01、AN02、AN06、AN07、AN08、AN10、AN13、AN14、WN04、CL01、CL03、CL04。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|M01|旧歌单排序可覆盖刚增加或移除的行|internal/library/reorder.go 事务核对原成员并保留最新元数据和重复行|H/playlist-before、playlist-after|
|M02|登录自启且托盘创建同步失败时找不到窗口|app.go、login.go 恢复主窗，保留显式隐藏例外|登录组合分支与 G/final-readback|
|M03|同一歌单的旧计时器可能提交后一次删除|PendingPlaylistDeletes 独立票据，撤销过期反馈|PolishMainStateTest|
|M04|重复移除同一行会重复排同步|CloudyDatabase 按实际删除行认领，空集不重复提交|PolishReviewLibraryTest|
|M05|只移动线上曲时可能一并移除本地下载行|CloudyRepository 以实际成员键移动，保留另一份|PolishReviewLibraryTest|
|M06|撤销批量移除可能只恢复成员或错位|成员和顺序同一事务，按存活邻居分组|PolishMainStorageTest、400 组顺序对照|
|M07|旧单曲卡片或队列提示可能消费新操作|按原对象、提示动作和队列编号认领，关闭与撤销分别验证|PolishReviewUndoCardTest、PolishMainIndexTest|
|M08|同意写入失败仍可能启动后续任务|ConsentGate 后台写入并检查成功状态，失败允许重试|PolishMainStateTest|
|M09|主题配对值或手动歌单排列写入一半|两组设置分别事务保存，失败回读且不覆盖更新的选择|PolishReviewLibraryTest|
|M10|目录重新授权会改变停用偏好或误报成功|恢复权限时保留原目录状态，写入失败明确提示|MainViewModel、ScanManageScreen|
|M11|并行登录和旧审批结果可抢写新身份|配对、审批与退出使用设备及绑定版本，连接时清空旧界面状态|PolishMainStateTest、F/closure|
|M12|旧邀请、设备与账号表单可能作用于新账号|表单提交锁定原设备，切换后旧操作不再写界面|Binding、submitCloudChange|
|M13|手动和自动同步的回执或时间可能归给旧账号|取锁后复核归属，更新诊断时后台读取当前时间|syncWithCloud、diagnostics|
|M14|公共设置行长值和标题相互挤压|CloudyGroupedList 按文字实际宽度换行|D-mine、A-settings|
|M15|十万条批选计数挤成三行，触区重叠|TrackActionAndBatchSheets 重新分配可用宽度，空选择禁用操作|M-batch、PolishMainMatrixTest|
|M16|浅色次要字和带底色按钮对比不足|CloudyTheme 分离动作文字色并记忆主题结果|PolishMainStateTest、A/contrast|
|M17|内置晴空高亮区白字缺少亮度保护|SceneBackground 为内置图应用亮度分区，复用资源尺寸|M-art-scene、D-home|
|M18|双层模糊和亮度采样生成大量临时对象|SceneBlurMath 复用工作缓冲，分区亮度移除装箱|PolishMainSceneTest|
|M19|透明边框污染取色，失效图片无法安全取样|CoverPalette 按透明度加权，无像素时回退|PolishMainArtworkTest|
|M20|下载目录名称与地址可能只保存一半|目录信息成对写入，成功后再发布，失败保留原设置|PolishMainStorageTest|
|M21|空外部音频或中断暂存可被当成可用副本|ExternalFiles 拒绝空副本，中断后重新复制|PolishMainCopyTest|
|M22|无筛选大曲库先去重再建第二份完整索引|LibraryProjection 和 LibraryScreen 复用身份表，过滤后重建可见索引|PolishMainIndexTest、第二组 ABBA|
|M23|个人与歌手头像截断扩展汉字、组合重音和表情|首页、我的、歌手列表、听歌统计按完整显示字符取首字，避免大写展开撑破圆框|[同输入图](../../build/release/polish-20261227-112042-r8/comparison.html#M-glyphs-360-light-130)、PolishMainGlyphTest|
|M24|肤色、旗帜和连接符被拆成多个歌词节拍|KaraokeTiming 按显示字符分割，保留英文整词和原词级时间边界|[修前](../../build/evidence/polish-20261227-112042/main/glyph-clock-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewLyricsTest.xml)、PolishReviewLyricsTest|
|M25|歌词时钟吸收小幅回退后可前冲超过 400 ms，停报仍请求帧|插值扣除当前领先量，封顶后退出，纯文本和无词不创建时钟。暂停和跳转仍优先|[PolishReviewLyricsTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewLyricsTest.xml)、PolishMainSweepTest|
|M26|逐词着色每帧重复建立已唱过的文字选区|SweptLine 按当前排版惰性缓存选区，重排即失效。重叠时段仍分词着色|[回退帧](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-back)、[重排](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-narrow)|
|M27|少量勾选、范围操作和筛选裁剪仍扫描整张曲库|按当前唯一行号表定位，密集选择预留容量。重复行仍按展示顺序返回，记忆喜欢判定，复用歌单导出结果|[59 组样本](../../build/evidence/polish-20261227-112042/main/selection-r5b/tables.md)、PolishMainSelectionTest|
|M28|旧加歌单请求执行完成后退出了新一轮选择，回调与曲目可错配|RootSheets 按对象一次性认领，四页共用 BatchActions。动作只提交当前选择，完成时按原对象退出|[相同歌曲重入](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-late-320-light-140)、PolishMainBatchActionsTest|
|M29|目标已删时提示已存在，三首遗漏一行仍可提交另外两行|CloudyRepository 核对目标和新增行数。失败回滚，刷新可选歌单，不提前结束选择|[修前](../../build/evidence/polish-20261227-112042/main/late-red-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainAddFailureTest.xml)、PolishMainAddFailureTest|
|M30|保存当前队列时先建歌单再写曲目，写满可能留下空歌单和云端创建操作|队列保存和新建并加入复用单次导入事务，按首次出现保序。去重和添加后曲库检查移出主线程|[PolishMainAddFailureTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainAddFailureTest.xml)|
|M31|收藏批选传入同一首三次，新增、待同步和取消均计三次|按完整身份只写入一次，合并写入曲目，异常时显示失败|[原始反例](../../build/evidence/polish-20261227-112042/main/history-red2-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainHistoryTest.xml)、PolishMainHistoryTest|
|M32|最近播放 499 首计数挤成三行，全选按钮仅 39 dp|操作组自适应换行，分开可见行数与全部记录，按钮及撤销可触区域至少 48 dp|[499 首](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-499-320-dark-140)、PolishMainRecentLayoutTest|
|M33|清空 1000 条最近播放的撤销仅保留当前页，恢复与新播放可能交错|同一事务提取完整标识和时间，恢复时采用较新时间。批量删除失败回滚，旧撤销按对象认领，失败保留重试|[PolishMainHistoryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainHistoryTest.xml)、[总数确认](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-confirm-320-light-140)|
|M34|移出曲库后重新导入，再撤销会把新地址和标题覆盖成旧数据|同一事务仅快照实际移出的原始行，恢复跳过已有行，写入失败可重试。保留收藏和歌单|[修前](../../build/evidence/polish-20261227-112042/main/restore-red-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainLibraryRestoreTest.xml)、PolishMainLibraryRestoreTest|
|M35|确认弹层主次操作视觉高度 36 dp，危险操作白字与红底对比不足|CloudyDialog 保持 48 dp 操作高度。实心危险按钮按底色配对文字，次按钮按实际承载面和半透明底色校色|[PolishMainStateTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainStateTest.xml)、PolishMainRecentLayoutTest|
|M36|窄屏下同步、预览和确认缺字，长副本名无法辨别|CloudSyncAdvancedScreens 按卡片内宽和实际字体排列，CloudyDialog 在操作组放不下时换行。副本名与恢复动作分开|[3/7 字的原输入](../../build/evidence/polish-20261227-112042/main/cloud-checked-red.log)、[副本](../../build/release/polish-20261227-112042-r8/comparison.html#M-merge-copy-320-light-140)|
|M37|云端没有可恢复项仍能提交，断开后按钮仍亮|按读取状态、连接和本次预览中的偏好、非空音源决定选项。未选中不提交|[空配置](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-empty-320-dark-140)、[只有偏好](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-prefs-320-light-140)|
|M38|仅设置备份的隐藏收藏和零音源使全关后仍可提交|BackupRestoreScope 过滤无内容的项目，保留用户创建的空歌单。预览按设置页显示主题与材质|[PolishMainRestoreScopeTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishMainRestoreScopeTest.xml)、[预览](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-local-320-light-140)|
|M39|备份预览和开关有重复焦点，失败提示在弹层后或屏幕外|备份卡只接收一次预览，整行开关有读屏状态，弹层显示恢复失败。末项操作结果回到可见位置|[列表末端](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-scroll-result-320-light-140)、[PolishMainRestoreScreenTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainRestoreScreenTest.xml)|
|M40|提交后仍能点击没有实际效果的取消键，恢复后的刷新失败可能提示再次恢复|写入时保护预览和返回，保留失败重试选项。提交后刷新失败提示重新打开查看|[错误](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-error-320-light-140)、[PolishMainDeviceActionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainDeviceActionTest.xml)|
|M41|文件暂失导致便携备份与恢复点漏掉收藏|完整快照在一笔 SQLite 事务中读取。收藏、冲突与合并前清单按完整关联和原顺序取值，空缺文件不标为可播放|[缺失文件反例](../../build/evidence/polish-20261227-112042/main/cloud-checked-red-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishMainRestoreTransactionTest.xml)|
|M42|无匹配音源也报告恢复成功，通用回滚可能涉及未选项目|协调器按包标识和发布者指纹取交集。来源不匹配时反馈跳过数，补偿只涉及可应用的分组和匹配包|[PolishMainRestoreScopeTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishMainRestoreScopeTest.xml)、[数据复核](../../build/evidence/polish-20261227-112042/F/round6-review.md)|
|M43|事务失败后再次合并旧快照，歌词界面收到未提交状态|数据库路径依靠 SQLite 事务回滚，不二次回放旧库。提交之后才通知歌词状态，完整磁盘恢复点保留|[失败通知](../../build/evidence/polish-20261227-112042/main/cloud-transaction-red.log)、[PolishMainRestoreTransactionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishMainRestoreTransactionTest.xml)|
|M44|更新音源时包消失或写入被忽略，开关与子项可能只更新一半|事务内重新检查发布者。父开关、子项顺序和启用状态按对应 ID 与指纹一并更新，核对恰好一行|[PolishMainRestoreTransactionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishMainRestoreTransactionTest.xml)、[独立复核](../../build/evidence/polish-20261227-112042/H/round6-review.md)|
|M45|同一行可能同时允许、拒绝或重复撤权|DeviceAction 按连接代次及当前请求认领，审批与撤权分别处理。同一行等待中禁用，其他行独立，失败可重试|[PolishMainDeviceActionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainDeviceActionTest.xml)、[等待状态](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-approval-busy-320-dark-140)|
|M46|深色未选行被覆盖为 45% 白底，复选状态缺失，音源被移除仍显示内部标识|RecentPlaysScreen 保留主题卡片底色，整行使用复选语义，按普通列表的音源和音质规则标注|[深色](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-choice-320-dark-140)、[浅色](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-choice-320-light-140)|
|M47|播放中标题、徽标及底部导航选中标签直接使用强调色，浅色背景对比不足|CloudyComponents 改用文字专用色，保留图标、边框和标签位置。按播放行、已选行与四个导航入口分别核对|[原始读数](../../build/evidence/polish-20261227-112042/main/track-final-red-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainTrackContrastTest.xml)、[复验](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainTrackContrastTest.xml)|
|M48|本地搜索说明被截断，建议词、展开与历史清空仅 31 至 35 dp 高|SearchScreen 保留完整范围说明，平衡换行，分别给出 48 dp 触区和按钮角色|[说明](../../build/release/polish-20261227-112042-r8/comparison.html#M-search-text-320-light-140)、[历史](../../build/release/polish-20261227-112042-r8/comparison.html#M-search-history-320-light-140)|
|M49|命中词与歌词摘要颜色过浅，筛选和操作文字仍沿用图标色|SearchScreen 分离匹配文字与图标色，曲库、下载、歌单、推荐、统计与增益等小字复用主题文字色|[PolishMainQueueSearchTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainQueueSearchTest.xml)、[曲库筛选](../../build/release/polish-20261227-112042-r8/comparison.html#A-library-320-light-140)|
|M50|同代次但成员不匹配仍能关闭通知，删除未生效时不报告错误|CloudyRepository、CloudyDatabase 复核成员、代次和当前范围，事务核对实际行数并补回下一条|[PolishMainConflictTransactionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainConflictTransactionTest.xml)|
|M51|通知关闭缺少在途归属和失败回收，每次触发全库读取|MainActivity、MainViewModel 携带展示代次，按通知认领，取消和失败释放，串行更新通知页|[PolishMainConflictActionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainConflictActionTest.xml)、[修前失败、修订与复验](../../build/evidence/polish-20261227-112042/main/sheet-results8.md)|
|M52|本地连接已重置后，若清理凭据失败，旧邀请和同步摘要可能滞留|MainViewModel 区分代次是否变化，重置时清理旧展示，保留本机重试退出的入口|[PolishMainConflictActionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainConflictActionTest.xml)。实际凭据清理仍待验|

## T · 工程复核

4 组。[Lint 变化](../../build/evidence/polish-20261227-112042/main/r8-lint-delta.tsv) · [并发发布反例](../../build/evidence/polish-20261227-112042/main/publication-red.log) · [复测](../../build/evidence/polish-20261227-112042/main/publication-green.log)。实测关联 WN01、AN01。

|编号|修前表现或风险|处理与位置|复核线索|
|---|---|---|---|
|T01|Windows 并行发布同名文件遇短暂共享冲突|bridgepack 只对共享冲突限时重试，仍验证字节并拒绝覆盖|publication-red、publication-green|
|T02|五处 Compose 组件参数不符合 Modifier 约定|统一可选参数次序，保持已有命名调用|两轮 Lint 明细，含 A13|
|T03|图标加载触发兼容性告警|AppearanceRows 使用 ContextCompat 加载原有图标|两轮 Lint 明细，含 A14|
|T04|移动 Go 模块按 Darwin 宿主离线解析时找不到间接依赖|mobile/go.mod 和 go.sum 采用主模块已锁定的 purego 版本和校验值，未调整 Gio 或应用版本|[差异](../../build/evidence/polish-20261227-112042/main/mobile-host-integrated.diff)、[交叉链接回执](../../build/evidence/polish-20261227-112042/main/cross-tests5.tsv)|

## 仍需实测或有条件的部分

- 最近播放的撤销快照保存在内存。恢复后按既有规则在下一次实际记录时执行 1,000 条保留上限。系统回收后的撤销、系统字体和真实时钟延迟要在设备上另验。
- 退出与重绑后只能隔离可归属的冲突通知。升级前没有历史归属字段，无法重建更早的成员关系。页面仍只筛选全库最近 20 条。
- 物理删除前预留的标记遇进程中断时，无法仅由旧路径确定文件身份。后续操作只清理记录，原文件可能留在设备中。若提供方不能证明歌词归属，也会保留歌词。
- 重排失败的隔离夹具按现有单写入者顺序回送。真实断电、系统权限、任意外部进程并发写入的表现仍待验证。
- 托盘回退限于创建时同步失败。外壳延迟注册或无面板宿主需另验。个性化跨日重合度和微基准小档回退详见[性能报告](polish-performance-20261227.md)。
