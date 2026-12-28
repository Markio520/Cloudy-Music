# 十条日常流程复核

[综合交接](polish-20261227.md) · [对应问题](polish-issues-20261227.md) · [逐条待验操作](polish-live-20261227.md) · [Go 原始清单](../../build/evidence/polish-20261227-112042/main/go-tests8.tsv) · [JVM 原始清单](../../build/evidence/polish-20261227-112042/main/r8-jvm-tests.tsv)

每条由若干隔离证据构成。动作与结果限于离屏交互、状态机、临时存储、合成音频及回环协议。未执行成品端到端实测。界面回调只证明发出了对应操作。涉及设备、音频、真实授权和部署的结果全部待验。

## 操作步数

从相关页面已打开开始，以点击、打开菜单或一次返回各计一步。输入、滚动、系统选择器确认和等待时间不计。依据修前分支、[操作记录](../../build/evidence/polish-20261227-112042/A/acceptance.md)及修后回调。

|操作|开工前|本轮|
|---|---|---|
|空库到选择歌曲|2|2|
|已启用失效目录进入重授权|2|1，更多菜单仍可用|
|歌单筛选至输入焦点|2|1|
|多选返回并保留筛选|不能一步保留|1|
|错误卡原地重试|需回页头按搜索|1，无需回页头|
|暂停、继续、下载重试|各 1|各 1|
|仅删下载记录 / 永久删文件|2 / 3|2 / 3，确认未减少|
|从本地备份卡到预览|1|1，整卡和按钮位置共用同一次预览|
|移除另一设备授权|2，第二次按原坐标可能误确认|2，必须点独立确认键，原坐标第二击取消|

## 01　首次打开与空库添加

- **入口与动作**　首页空曲库。先阅读条款并选择同意，再从“添加音乐”进入文件或目录选择。
- **结果**　保存成功后才启动曲库、播放和可选私人云工作。添加入口与账号分开。空库至文件选择仍为 2 次点击。
- **取消与恢复**　不同意后可返回。横屏同一位置快速第二击不会误同意或退出。写入失败保持未同意，解除失败后可重试。拒绝媒体权限时仍有文件入口，重新授权不改变停用目录。
- **未贯通环节**　授权弹窗、厂商系统设置和全新安装的进程时序待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#A-home-empty-360-light) · [PolishDailyConsentTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyConsentTest.xml) · [PolishMainStateTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainStateTest.xml) · [PolishDailyPagesTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPagesTest.xml)

桌面或服务端复核见 TestFinalEmptyPageReachable/welcome。后续关联 AN01、AN06、AN07。

## 02　大曲库中找同名歌曲

- **入口与动作**　在曲库输入混合查询、切换排序和格式。打开同名专辑中的指定录音，再返回。
- **结果**　先按实际身份去重，搜索后只索引可见行。同名专辑优先使用媒体专辑 ID。万行占位列表筛选后还原零基索引 7982，千首同名歌单返回后仍命中 sim-784。专辑归属、检索与歌单返回分别验证。见[PolishDailyPagesTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPagesTest.xml)。
- **取消与恢复**　加载占位不覆盖原位置。修改关键词后重置筛选位置。来源明确的录音不会仅按同名替换。网络搜索失败可直接重试。
- **未贯通环节**　10 万行只检查数据计算、逐行定位和缓存，不曾全量绘图。真实输入法、存储速度与滚动帧时间待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-return-412-light) · [PolishReviewScrollTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewScrollTest.xml) · [PolishMainIndexTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainIndexTest.xml) · [PolishCoreRecommendationTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishCoreRecommendationTest.xml) · [LibraryProjectionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.LibraryProjectionTest.xml) · [PolishPerfLibraryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishPerfLibraryTest.xml)

桌面或服务端复核见 TestPlayAllAndShuffleRespectActiveFilterAndSort。后续关联 AN02、AN06、AN07、WN04。

补验窄屏范围说明和搜索词，[PolishMainQueueSearchTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainQueueSearchTest.xml)。[本地检索](../../build/release/polish-20261227-112042-r8/comparison.html#M-search-text-320-light-140)保留歌词命中和范围提示，点全部不改查询，历史清空不会搜索首行。

## 03　边听边批量整理歌单

- **入口与动作**　打开歌单筛选，点多选，再切到无结果查询。核对全选、反选、退出和批量移除。
- **结果**　第一次返回只退出选择，查询仍在。再返回退出筛选，然后才离开页面。空集不提交批量动作。桌面窗口缩放后保留原歌单、当前曲和队列。
- **取消与恢复**　桌面提交队列满、无库或拖动取消均不应清空选择或留下虚假顺序。提交后两次写入和回读都失败时退到最后确认状态。
- **未贯通环节**　离屏点击和临时库分别验证。播放不中断、输入法起落和鼠标触控板混用待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-filter-320-dark-140) · [PolishDailyPagesTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPagesTest.xml) · [PolishMainMatrixTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainMatrixTest.xml) · [LibraryProjectionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.LibraryProjectionTest.xml) · [PolishReviewLibraryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishReviewLibraryTest.xml)

桌面或服务端复核见 TestPolishDesktopRejectedRemoval、TestPolishDesktopBatchLikeRetry、TestPolishDesktopQueuedReorderFailures。后续关联 AN06、AN07、AN13、WN04。

Android 加歌单后退出再重新选中同一首。旧成功回调不结束新选择。目标删除或中间一行写入失败时，不提交其他新行。重复身份的收藏操作只排一次同步。[PolishMainBatchActionsTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainBatchActionsTest.xml) · [PolishMainBatchUiTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainBatchUiTest.xml) · [PolishMainSelectionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainSelectionTest.xml) · [PolishMainAddFailureTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainAddFailureTest.xml) · [重入](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-late-320-light-140)

最近播放的批选行按可用音源显示标记。与普通列表保持一致的[音质和缺源信息](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-choice-320-light-140)不受批选影响。对[深色列表](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-choice-320-dark-140)使用语义点击和模拟手指点按，整行勾选一次只切换一次。输入法与真实读屏仍待验。

另验相邻的排序和新建入口。调序时点完成或系统返回，未拖动时不写顺序。见[PolishDailyPlaylistHeaderTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPlaylistHeaderTest.xml)和[歌单分组](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-header-320-light-140)。

## 04　插播、追加、随机与清空撤销

- **入口与动作**　从歌曲菜单插播或加入下一首，追加列表，在队列拖动或改变随机模式，再清空和撤销。
- **结果**　插播保留原队列。随机和播放全部遵循当前范围。含两次相同录音时，移除后切到第二次出现再撤销，撤销后仍指向该行。此处只断言行索引。FM 恢复后另验当前行符合续填条件，暂停意图见流程 09。
- **取消与恢复**　拖动或侧滑取消不提交，重排被拒恢复。提示只消费显示时的队列编号。新编辑使旧撤销失效。同名异曲的推荐反馈与歌手动作互不串用。
- **未贯通环节**　播放器回调、Media3 模型和桌面列表分开验证。实车编排、实际插播及随机听感待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#B-reorder-cancel) · [PolishPlayerMotionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerMotionTest.xml) · [PolishPlayerRegressionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerRegressionTest.xml) · [PolishReviewQueueTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.playback.PolishReviewQueueTest.xml) · [PolishCoreFmRevisionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishCoreFmRevisionTest.xml) · [PolishReviewUndoTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewUndoTest.xml)

桌面或服务端复核见 TestShuffleStartsAnywhere、TestPlayAllAndShuffleRespectActiveFilterAndSort。后续关联 AN04、AN05、AN07、WN02。

## 05　下载暂停、继续与离线优先

- **入口与动作**　下载中分别点击暂停、继续、重试。横屏滚动查看流量提示和任务行。完成后再次解析同一首歌。
- **结果**　暂停、继续和重试按不同任务 ID 回调。完成时仅撤下该曲旧网络预取和坏件标记，后续解析优先本地副本。已打开的连接不强制中断。
- **取消与恢复**　拒绝本次流量保持等待。截断清单回退完整副本，合法空数组保持空，两份都坏保留可读记录。目录设置写满后保留原名称与地址。
- **未贯通环节**　测试使用合成地址、离线替身和临时文件。真实网络掉线、SAF、后台限速、通知和播放输出待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#A-download-prompt-640x320-light-130) · [PolishDailyPagesTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPagesTest.xml) · [PolishPerfDownloadTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishPerfDownloadTest.xml) · [PolishReviewRestoreTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishReviewRestoreTest.xml) · [PolishReviewQueueTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.playback.PolishReviewQueueTest.xml) · [PolishMainStorageTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishMainStorageTest.xml)

桌面文件与下载回归见 go-tests8.tsv。后续关联 AN03、AN08、WN03。

## 06　文件移走、重扫和重新定位

- **入口与动作**　在扫描页查看失效目录，点目录重授权。桌面移走文件后通过原有重新定位入口选择匹配文件。
- **结果**　不完整目录、缺失标识和加载中游标不会推进水位或移除关联。完整空目录仍按原规则处理。重定位保留导入重复行、顺序和逐行歌词覆盖。
- **取消与恢复**　恢复失败仍提示重新选择。重新授权后原本停用的目录保持停用。目标损坏、不可播放或同名异版不应直接覆盖已有收藏和原绑定。
- **未贯通环节**　临时 SQLite 验证失败事务和关联保留。物理移动、目录监控、可移除盘与系统媒体库重新编号待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#A-scan-expired-320-light-140) · [PolishPerfRecoveryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishPerfRecoveryTest.xml) · [PolishDailyPagesTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishDailyPagesTest.xml) · [PolishMainCopyTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishMainCopyTest.xml)

桌面或服务端复核见 TestRelinkRefusesFilesThatCannotPlay、TestRepairGroup2RelinkPreservesOverridesWithDuplicateTarget、TestPolishReviewRelinkAndUndo。后续关联 AN07、WN03、LX01、MC02。

移出曲库后以同一标识重新导入新地址，再按旧操作撤销。只放回仍缺失的曲目。半途失败回滚，新地址、歌词和名称保持不变。[PolishMainLibraryRestoreTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainLibraryRestoreTest.xml)

把 3 首本地曲目同时放入收藏与歌单，临时移走中间一首。界面可见收藏 2 首。备份与恢复点保存 3 条关联，重新导入后顺序不变。完整快照保存时仅在本机临时库中读写，不尝试读取失效文件。见[临时库用例](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishMainRestoreTransactionTest.xml)、[故障明细](../../build/evidence/polish-20261227-112042/main/restore-r6.md)。

## 07　Windows 与 Android 双向接续

- **入口与动作**　在发起侧暂停。另一端看到提示后核对歌曲、位置和来源，Android 可确认或关闭提示，Windows 可确认续播或保留提示。两方向分别核对。
- **结果**　Windows 核对本机文件、下载和可用来源。Android 有明确在线键时按来源和键，本机条目核对歌手、时长。跳转到对端位置并续播需要匹配和确认。
- **取消与恢复**　Android 不确认不替换队列。Windows 已单独启用队列同步时，闲置可接收队列，播放中延后。当前曲失配时保留原队列，不静默换同名曲。撤权、同设备重绑、关闭同步范围都不能让旧接续覆盖当前播放。
- **未贯通环节**　仅分别验证编码、匹配、回调和状态保护。两台实体机在线互传、真实确认后的声音及跨端时差未验证。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#D-continue-320-dark-130) · [PolishReviewContinuationTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishReviewContinuationTest.xml) · [PolishCloudRecoveryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishCloudRecoveryTest.xml) · [PolishCloudCommitTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishCloudCommitTest.xml)

桌面或服务端复核见 TestPolishCloudUnmatchedLocalIdentityKeepsPause、TestPolishCloudUnavailableSourceKeepsQueue、TestPolishCloudRevocationDropsQueuedContinuation。后续关联 CL01、CL02、CL03、CL04。

## 08　退出私人云与切换成员

- **入口与动作**　退出后查看本地歌单，再以另一个虚构成员登录。回放旧审批、邀请、表单和冲突通知的迟到结果。
- **结果**　本地库和播放器不依赖私人云。已知归属的通知按成员与编号区间筛选。设备和绑定代次共同保护旧请求，诊断信息从当前绑定读取。
- **取消与恢复**　本地提交失败不提前发布退出结果。损坏范围要求重新确认，冲突副本缺歌时保留原件。数据库写入失败保留恢复点，不重放整个旧库。单独测试非事务回调的恢复及补偿都失败时不会误报。
- **未贯通环节**　旧库无成员字段的历史通知无法还原所有归属，查询仍限最近 20 条。真实凭据后端、双机切换、审批时序和备份还原待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#D-cloud-320-light-130) · [PolishCloudRecoveryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishCloudRecoveryTest.xml) · [PolishCloudCommitTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishCloudCommitTest.xml) · [PolishMainStateTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainStateTest.xml)

桌面或服务端复核见 F/CloudApprovalAfter、F/CloudFinal 与私人云包回归。后续关联 CL01、CL03、CL04、SV01、SV03。

后续实测时，Android 退出后核对远端是否释放名额，离线退出可在本机继续使用。Windows 分开检查仅断开与退出并释放。切换成员须重新确认范围，同一绑定的自动同步关闭偏好应保留。原有无归属记录和当前成员可见的冲突通知分别检查。

- **设备与审批**　[连接后](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-identity-320-light-140)打开[账号和冲突副本](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-account-320-dark-140)。同一审批等待时同时禁用[允许与拒绝](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-approval-busy-320-dark-140)，失败后重试。[撤销授权](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-devices-320-light-140)需独立确认，取消、授权被替换和成员变化使旧确认失效。状态流测试不代替服务端权限核验。
- **备份与恢复**　[同步设置](../../build/release/polish-20261227-112042-r8/comparison.html#M-sync-retry-320-dark-140)的重新开始需确认。打开[备份](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-320-light-140)，[无配置](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-empty-320-dark-140)时停用恢复，只有偏好时不能选择不存在的分组。本地配置确认前可以取消。写入时不再提供假取消，失败后保留选项并在[当前弹层](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-error-320-light-140)提示。恢复点未保存即停止。已提交后仅刷新失败会说明重新打开查看。详见[反例和 XML 入口](../../build/evidence/polish-20261227-112042/main/restore-r6.md)。

两条冲突通知的操作按连接和标识归属。关闭一条无需刷新整库，失败保留原条目。同步连接已重置、清除登录信息另行失败时，保留本机退出入口并清空旧邀请与摘要。见[PolishMainConflictTransactionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainConflictTransactionTest.xml)、[PolishMainConflictActionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainConflictActionTest.xml)和[修前失败、修订与复验](../../build/evidence/polish-20261227-112042/main/sheet-results8.md)。真实凭据和设备重登仍待验。

## 09　中断、重建、断网与暂停优先

- **入口与动作**　模拟网络断开、音频焦点变化、耳机和车机暂停或停止，再发出恢复、旧搜索和延迟评分。
- **结果**　显式暂停撤销等待，即使当时播放器已暂停。分别核对车机会话释放后拒绝旧查询、旧 FM 评分晚到作废，以及耳机事件的回调路径。播放页分别提供跳过、重试和关闭。
- **取消与恢复**　切歌后丢弃旧拖动和歌词菜单。断网等待不等同于用户暂停。队列恢复遇到缺文件按保留下来的出现位置处理，损坏超长位置不提供错误续播。
- **未贯通环节**　仅控制器、受控时钟、合成音频、焦点事件和状态机验证。锁屏、车机总线、厂商省电、系统杀进程及实际间断时长待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#D-player-320-dark-130) · [PolishPerfRecoveryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishPerfRecoveryTest.xml) · [PolishCoreFmRaceTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishCoreFmRaceTest.xml) · [PolishCoreFmRevisionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishCoreFmRevisionTest.xml) · [PolishPlayerRegressionTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerRegressionTest.xml) · [PolishReviewLibraryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishReviewLibraryTest.xml)

桌面或服务端复核见 TestOfflineResume、TestPlaylistResumesWhereLeft、TestPolishPlatformSleepReplacedBeforeDispatch。后续关联 AN03、AN04、AN05、AN10、WN02、LX03、MC02。

歌词插值单独验证 0.25 倍至 4 倍、进度停报、小幅回调、暂停、快进、回退及再排版。系统音频和设备时钟待验。[PolishReviewLyricsTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewLyricsTest.xml) · [PolishMainSweepTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainSweepTest.xml)

## 10　区分移除、删除记录、删除文件与删除歌单

- **入口与动作**　从歌单移除仅变更成员。下载页可仅删记录，也可进入文件永久删除的二次确认。删除歌单按独立票据计时。
- **结果**　重复移除只按实际影响行同步。线上行与下载行并存时只移动指定一行。撤销把成员和位置一起恢复。文件删除拒绝集合、目录、类型不明或不能证明归属的歌词。
- **取消与恢复**　取消文件确认不做物理删除。删除被拒仍保留记录，文件已删但库写失败时重试仅更新记录。旧提示不能撤销新行，过期或已提交的歌单删除不可再撤销。永久文件删除不提供撤销。
- **未贯通环节**　临时文档提供方和写入故障不能覆盖所有厂商行为。若创建删除标记后即中断，原文件可能还在。真实权限、同名替换和系统删除授权待验。

[场景图](../../build/release/polish-20261227-112042-r8/comparison.html#M-cleanup-confirm-320-light-140) · [PolishReviewLibraryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.data.local.PolishReviewLibraryTest.xml) · [PolishReviewUndoCardTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewUndoCardTest.xml) · [PolishPerfSafetyTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishPerfSafetyTest.xml) · [PolishMainStorageTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.PolishMainStorageTest.xml) · [PolishMainCleanupTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainCleanupTest.xml) · [PolishReviewDownloadTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishReviewDownloadTest.xml)

桌面或服务端复核见 TestPolishReviewPlaylistEdits、TestPolishMainReorderKeepsRecentMetadata、TestPolishDesktopQueuedReorderFailures。后续关联 AN07、AN08、AN13、AN14、WN04、CL03。

清空最近播放按完整存储范围确认，保留独立听歌账本。故障注入检查清空、批量删除及恢复各自的事务回滚。1,000 条记录内有一条暂不可见，清空后又播放两首旧歌和一首新歌，撤销后保留 1,001 个标识及较新的时间。下一次实际记录仍执行既有保留上限。[PolishMainHistoryTest](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainHistoryTest.xml) · [确认](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-confirm-320-light-140) · [撤销](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-undo-320-light-140)
