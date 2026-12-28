# Cloudy 三轮离屏视觉与交互复核

[并排和滑动图集](../../build/release/polish-20261227-112042-r8/comparison.html) · [逐图来源及 SHA-256](../../build/evidence/polish-20261227-112042/main/gallery8.json) · [原图清单](../../build/evidence/polish-20261227-112042/main/gallery8.tsv) · [像素统计](../../build/evidence/polish-20261227-112042/main/gallery8-pixels.tsv) · [十条流程](polish-flows-20261227.md)

核对 262 个场景，Android 218 个，Windows 宿主 MyGo 44 个。其中 **251 对**有同状态修前和修后图，另外 11 个场景只保留修后图。逐张解码的 513 份图像均与清单的路径、尺寸和摘要一致。按原始 RGBA 通道比较，31 对完全相同，5 对最大通道差为 1，215 对有更大的像素变化。数字用于定位差异，不能单凭差异大小判定好坏。

|检查目标|Android|MyGo|可对照|新增单图|
|---|---|---|---|---|
|一　信息主次与品牌|77|12|89|0|
|二　交互与动效|80|14|94|0|
|三　边界和异常恢复|61|18|68|11|

第一轮按页面检查入口和内容主次。第二轮对同一动作分阶段截帧，另验反向、取消和返回。第三轮主动安排窄屏、大字、横屏、失败和空数据组合。表中按每个场景的主要检查目的归类。同一页在后续修订重拍或重复核对时，只保留最新的对应图。单图只表示新增检查状态。

## 一　信息主次与品牌

沿用现有 Cloudy 图标、强调色、玻璃材质与深浅色。首屏让入口图形承担识别，重心留给音乐。先读 [VisualMatrixTest](../../mobile/android/app/src/test/java/com/markio520/cloudymusic/ui/VisualMatrixTest.kt) 再看上一批原图，并以本轮开工工作树补拍。上批“我的”里的省略号原本是文案，首页是生成推荐中的加载态。四字歌词只有一行。登录表单和悬浮岛帮助截取滚动后的区域。

|页面|原图对照与人工判断|
|---|---|
|首页、迷你播放条和导航|[320 dp 浅色 130%](../../build/release/polish-20261227-112042-r8/comparison.html#D-home-320-light-130) 中三块相同音符改为波形、时钟和唱片，保留喜欢的心形。次要说明更清楚，当前导航项仍用品牌红，迷你条与导航各有边界。[320 dp 深色 140%](../../build/release/polish-20261227-112042-r8/comparison.html#A-home-320-dark-140) 的两处孤字回到首行，每格可用宽 74 dp。|
|空曲库和账号|[空库添加](../../build/release/polish-20261227-112042-r8/comparison.html#A-home-empty-360-light) 保留本地路径和可选云入口。[我的浅色](../../build/release/polish-20261227-112042-r8/comparison.html#A-mine-320-light-140) 中连接私人云回到一行，[我的深色](../../build/release/polish-20261227-112042-r8/comparison.html#D-mine-320-dark-130) 保留 12,345 首计数，分组行标题与值按实测宽度换行。|
|黑胶与封面|[合成日落封面](../../build/release/polish-20261227-112042-r8/comparison.html#M-art-vinyl-412-dark-100) 取色和画面一致，针头停在边缘。[无图、断网与超长音频](../../build/release/polish-20261227-112042-r8/comparison.html#D-player-320-dark-130) 音符避开轴心，针臂不再穿过封面。底部两端时码保留到秒。|
|歌词与背景|[单行歌词](../../build/release/polish-20261227-112042-r8/comparison.html#D-player-412-light) 不再出现独立硬圆边和四字基线高低跳变。[晴空场景](../../build/release/polish-20261227-112042-r8/comparison.html#M-art-scene-412-dark-100) 保持白字和天空层次。[多行双语](../../build/release/polish-20261227-112042-r8/comparison.html#M-art-expanded-412-dark-100) 当前行与次行字重有区分。|
|推荐与搜索|[推荐理由](../../build/release/polish-20261227-112042-r8/comparison.html#B-reason-320-light-140) 位于歌名右侧，Hi-Res 留在歌手行。[满七天](../../build/release/polish-20261227-112042-r8/comparison.html#B-reason-expired-320-light-140) 显示其他有效理由。[搜索失败](../../build/release/polish-20261227-112042-r8/comparison.html#A-search-error-320-light-140) 保留关键词并能原位重试。|
|当前歌曲和导航|[浅色播放行](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-badge-320-light-140)和[深色播放行](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-badge-320-dark-140)中的歌名与“新入库”分开识别。Hi-Res 位于歌手右侧。底部导航区保留图标颜色，当前页标签单独校正字色。|
|私人云身份与账号|[长昵称](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-identity-320-light-140)不再挤掉管理员标识。[账号与冲突卡](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-account-320-dark-140)的操作随可用空间换行，[常规宽度](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-account-412-dark-100)的四个账号操作仍分两列。离屏容器把两张独立卡片放在一起，未调整产品页顺序。|
|备份入口|[本地与云端](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-320-light-140)各成一组。同步、预览和立即备份都保留图标与完整名称。|
|桌面导航、曲库与队列|[常规宽度](../../build/release/polish-20261227-112042-r8/comparison.html#desk-list-1440x900-100) 与 [中等宽度](../../build/release/polish-20261227-112042-r8/comparison.html#desk-list-1180x780-150) 保留操作区。[极窄窗口](../../build/release/polish-20261227-112042-r8/comparison.html#desk-list-880x580-200) 收短搜索提示，长标题仍可省略。冷态和暖态的封面主色分别配对。|

**对比度**　主题颜色计算中，次要字最低 4.645，带底色动作文字最低 4.503。截图选区的 P98/P02 亮度比中，首页 FM 缺图标识 1.84 → 9.20，浅色连接入口中途 4.05，调色后 5.44。前两者为已测试颜色组合，后者为受控图像局部抽样，均未覆盖任意用户图片和全部系统显示器。[截图抽样](../../build/evidence/polish-20261227-112042/A/contrast.txt) · [主题遍历](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishMainStateTest.xml)

## 二　交互反馈、中间帧与取消

Robolectric 的 Compose 测试使用手动时钟，推进量相对上一动作或相位。以 360×720 的合成录音路由、同一输入姿态和同一歌词位置对比。针对异步场景图，等解码后的第一变化帧再连续取样。点击图片可回看原始帧，方向键在场景列表内切换。

|序列|关键帧及结果|
|---|---|
|迷你条到全屏|[初始](../../build/release/polish-20261227-112042-r8/comparison.html#B-expand-0)、[80 ms](../../build/release/polish-20261227-112042-r8/comparison.html#B-expand-1)、[反向](../../build/release/polish-20261227-112042-r8/comparison.html#B-expand-reverse)、[再展开](../../build/release/polish-20261227-112042-r8/comparison.html#B-expand-2)、[返回](../../build/release/polish-20261227-112042-r8/comparison.html#B-expand-return)。中间帧有意保留视窗裁剪，终态检查拖移已清零。|
|唱针、收藏与切歌|[落针](../../build/release/polish-20261227-112042-r8/comparison.html#B-needle-1)、[停放](../../build/release/polish-20261227-112042-r8/comparison.html#B-needle-parked)、[连续收藏](../../build/release/polish-20261227-112042-r8/comparison.html#B-heart-reverse)、[切换后反向](../../build/release/polish-20261227-112042-r8/comparison.html#B-track-reverse)。切歌即撤下旧菜单、歌词和可点击区域，进度随新曲重置。|
|歌词切句|[切句 128 ms](../../build/release/polish-20261227-112042-r8/comparison.html#B-lyric-next) 原图正文和译文各叠两层。现在同一段只保留一组，[反向定位](../../build/release/polish-20261227-112042-r8/comparison.html#B-lyric-reverse) 恢复对应文本。[返回黑胶](../../build/release/polish-20261227-112042-r8/comparison.html#M-art-return-412-dark-100) 与展开前图相同。无时间文本可复制，不提供错误的从头定位。|
|定位|[拖动预览](../../build/release/polish-20261227-112042-r8/comparison.html#B-scrub-1)、[取消](../../build/release/polish-20261227-112042-r8/comparison.html#B-scrub-cancel)、[完成](../../build/release/polish-20261227-112042-r8/comparison.html#B-scrub-2)。原取消动作回调提交了 30,000 ms，修后取消回到 0:00，再完成才提交一次。|
|队列|[入场中](../../build/release/polish-20261227-112042-r8/comparison.html#B-queue-1)、[重排](../../build/release/polish-20261227-112042-r8/comparison.html#B-reorder-1)、[取消](../../build/release/polish-20261227-112042-r8/comparison.html#B-reorder-cancel)、[提交](../../build/release/polish-20261227-112042-r8/comparison.html#B-reorder-2)。未入场的第零帧允许空白。取消保持行序，确认移动后才更新。读屏移动被拒有回撤。|
|亮图退出|[暗图首变帧](../../build/release/polish-20261227-112042-r8/comparison.html#B-shade-black-1)、[坏图首变帧](../../build/release/polish-20261227-112042-r8/comparison.html#B-shade-failed-1)、[减少动效](../../build/release/polish-20261227-112042-r8/comparison.html#B-shade-reduced-1)。初始红通道为 106，旧版三条路径均先升至 204，新版首个变化依次为 101、103、0。最后一种连续 28 帧均为 0。|
|设备审批与撤权|从[等待审批](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-approval-320-dark-140)到[处理中](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-approval-busy-320-dark-140)，同一行两键一起禁用，其他请求可操作。移除操作的第二击现在落在[取消](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-devices-320-light-140)上。确认移除独立成行。首点与[忙碌](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-device-busy-320-light-140)同帧也能使原确认失效。|
|预览错误|[写入出错](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-error-320-light-140)时，原本在遮罩背后的提示移入当前弹层。操作第 15 项后若版本变动，[结果](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-scroll-result-320-light-140)会回到可见区域。两图的不同滚动位置是同一操作后的结果。|
|桌面删除与撤销|[退场中段](../../build/release/polish-20261227-112042-r8/comparison.html#desk-leave-mid-dark)、[撤销中段](../../build/release/polish-20261227-112042-r8/comparison.html#desk-undo-mid-dark) 和 [撤销结束](../../build/release/polish-20261227-112042-r8/comparison.html#desk-undo-end-dark) 用相同素材、固定时钟和预置缩略图。原图未覆盖，轻微尾差另见下文。|

[手势用例](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerMotionTest.xml) · [亮度修前](../../build/evidence/polish-20261227-112042/main/pre-revision3-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerShadeTest.xml) · [亮度修后](../../build/evidence/polish-20261227-112042/main/polish-20261227-112042-r8-xml/app/TEST-com.markio520.cloudymusic.ui.PolishPlayerShadeTest.xml) · [B 组再复核](../../build/evidence/polish-20261227-112042/B/revision3.md)

## 三　窄屏、大字、横屏与异常

Android 使用 280、320、360、412 dp，另有 640×320、740×360、800×360 横屏。字体按 100%、130%、140% 选择容易拥挤的组合，覆盖两种主题、键盘留白、无图、空集合、长标题与失败状态。Windows 使用 880×580 的 100%、150%、200%，1180×780 的 150%、200% 和 1440×900 的 100%，另有 1440 宽歌词和 900 宽托盘设置。应用内部缩放无法替代实际多屏 DPI。

|页面|对照与判断|
|---|---|
|曲库与歌单|[五分段](../../build/release/polish-20261227-112042-r8/comparison.html#A-library-320-light-140) 的文件夹完整单行，排序移到独立行。[零命中多选](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-filter-320-dark-140) 的退出保留，空集动作置灰。[大数量](../../build/release/polish-20261227-112042-r8/comparison.html#M-batch-320-dark-140) 中选中 99,999 / 100,000 使用两行，全选、反选、退出仍可触达。下方可横向滚动。|
|专辑和歌手|[专辑详情](../../build/release/polish-20261227-112042-r8/comparison.html#A-album-320-light-140) 的分钟单位不再拆行。[横屏无图歌手](../../build/release/polish-20261227-112042-r8/comparison.html#A-artist-640x320-dark-130) 从首屏仅有页头和分段变为能看到第一首及第二首的开头。|
|下载和存储|[长标题](../../build/release/polish-20261227-112042-r8/comparison.html#A-download-320-light-140) 音质徽标移到封面下，标题可用两行。第三行需要滚动。[横屏流量提示](../../build/release/polish-20261227-112042-r8/comparison.html#A-download-prompt-640x320-light-130) 的两键不再被裁切。[滚动后](../../build/release/polish-20261227-112042-r8/comparison.html#A-download-actions-640x320-light-130) 可见暂停和继续。|
|删除与重试|[删除被拒](../../build/release/polish-20261227-112042-r8/comparison.html#H-delete-error-320-light-130) 保留记录和可播放行。[文件已删](../../build/release/polish-20261227-112042-r8/comparison.html#M-cleanup-320-light-140) 显示库未更新，[清理确认](../../build/release/polish-20261227-112042-r8/comparison.html#M-cleanup-confirm-320-light-140) 只给记录相关操作。早期只捕获到 Activity，最终夹具包含真实离屏对话框窗口。|
|首启和设置|[首页同意](../../build/release/polish-20261227-112042-r8/comparison.html#M-welcome-640x320-light-140) 与 [拒绝后](../../build/release/polish-20261227-112042-r8/comparison.html#M-declined-640x320-light-140) 右侧按钮在 y=220–233 附近相交。实际测试点击 (430,227) 与 (210,227)，切步后立即重复不触发新动作。键盘及语义点击另行保留。[主题色](../../build/release/polish-20261227-112042-r8/comparison.html#A-settings-320-dark-140) 调整为 5×2。|
|私人云和错误|[配对](../../build/release/polish-20261227-112042-r8/comparison.html#A-pair-320-dark-140)、[登录](../../build/release/polish-20261227-112042-r8/comparison.html#A-login-320-dark-140) 的输入目标分开。[接续](../../build/release/polish-20261227-112042-r8/comparison.html#D-continue-320-dark-130) 显式确认并解释缺歌会保留原队列。备份预览、失效目录和无结果队列保留下一步。|
|横屏播放|[断网提示](../../build/release/polish-20261227-112042-r8/comparison.html#D-player-640x320-light-130) 两区显示，跳过、重试和关闭独立。[13 小时双语样本](../../build/release/polish-20261227-112042-r8/comparison.html#M-player-740x360-light-140) 保留两端时间与操作。当前行按字高亮，前后歌词在视窗边沿渐隐。|
|备份与同步|[仅含偏好](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-prefs-320-light-140)和[无可用项](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-empty-320-dark-140)分别处理。[预览](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-local-320-light-140)以中文显示主题和材质，确认按钮从 7/9 字改为完整单行，取消另起一行。[横屏](../../build/release/polish-20261227-112042-r8/comparison.html#M-backup-landscape-640-dark-140)的同步选项与音源均可滚动访问。[重新开始同步](../../build/release/polish-20261227-112042-r8/comparison.html#M-sync-retry-320-dark-140)恢复完整的六个字，长[合并前副本](../../build/release/polish-20261227-112042-r8/comparison.html#M-merge-copy-320-light-140)保留能区分同名项的末尾。|
|最近播放|[深色未选行](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-choice-320-dark-140)保留材质透明度，标题与歌手对比度由 3.61、2.38 升至 14.26、6.82。[浅色](../../build/release/polish-20261227-112042-r8/comparison.html#M-track-choice-320-light-140)保留已选背景，移除不可用音源后能读到具体提示。整行向读屏报告复选状态。|
|桌面长菜单与窄屏|[菜单末项](../../build/release/polish-20261227-112042-r8/comparison.html#desk-menu-end-880x580-200) 从只看到第 14 项改为能点击第 17 项。[批量操作栏](../../build/release/polish-20261227-112042-r8/comparison.html#desk-batch-880x580-200) 的取消和队列入口恢复。[最后一首](../../build/release/polish-20261227-112042-r8/comparison.html#desk-playlist-last) 完整显示歌名、歌手和时长。|
|桌面播放、设置和键盘|[歌词](../../build/release/polish-20261227-112042-r8/comparison.html#desk-lyrics-880-200) 与 [队列](../../build/release/polish-20261227-112042-r8/comparison.html#desk-queue-pane-880-200) 将原先越界操作放回视窗。长歌词仍需滚动。[短屏设置](../../build/release/polish-20261227-112042-r8/comparison.html#desk-settings-880x580-200) 末项可达。有悬浮提示时第一次 Esc 收提示，再次退出，空白区一次退出。[无托盘](../../build/release/polish-20261227-112042-r8/comparison.html#tray-light) 提示关闭行为和保留的原偏好。|

重点检查的 48 dp 触区包括首页点播、主题色、播放错误按键、重排握柄、批量选择以及主要下载操作。通过语义节点核对可访问名称、回调、逐行文字边界和完整末字。动态字号下不依赖全局缩小字号或隐藏必要操作。长曲目、长标题允许在有限宽度下省略，须通过原详情或提示查看全名。模拟输入法留白与系统口播、实际键盘、触控预测返回仍有差异。

## R8 补查的 18 组前后图

在播放队列、搜索、定时与私人云通知中发现普通列表之外的独立文字和布局分支。R8 追加 18 对图，分入前三轮的相应目的。[与 R7 的同名核对](../../build/evidence/polish-20261227-112042/main/r8-images.tsv)有 170 张不变、30 张变化。扩大复验的 168 张同名图均与本次打包测试逐字节相同。主代理复读了变化的原图，检查动态中间帧和最终状态。原图不带裁切或补画。

|场景|观察与结论|
|---|---|
|队列与搜索|[浅色队列](../../build/release/polish-20261227-112042-r8/comparison.html#M-queue-text-320-light-140)和[深色队列](../../build/release/polish-20261227-112042-r8/comparison.html#M-queue-text-320-dark-140)分别核对标题与撤销。[搜索范围](../../build/release/polish-20261227-112042-r8/comparison.html#M-search-text-320-light-140)左侧只显示范围，右侧两行说明完整。[历史清空](../../build/release/polish-20261227-112042-r8/comparison.html#M-search-history-320-light-140)与第一条删除入口分离。|
|歌单标头|[排序与创建](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-header-320-light-140)保留原小图，两枚按钮在同一行独立响应。[退出调整](../../build/release/polish-20261227-112042-r8/comparison.html#A-playlist-order-320-dark-140)保留返回路径，长计数在旧版已能完整显示。|
|定时和速度|[320 dp 大字](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-timer-320-light-140)下倒计时由四行回到一行，操作单排在下一行。[横屏](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-timer-640x320-dark-140)同时容纳摘要和操作。[速度](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-speed-320-light-140)右侧重置没有挤掉数值，最末预设需滚动。|
|歌词选择|[卡片竖屏](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-card-320-light-140)保留上预览、下选行。[横屏](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-card-640x320-light-140)改为左右分栏。[版本](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-versions-320-light-140)保留勾选，[原文和色点](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-lyrics-320-light-140)使用独立选项。[从底部返回](../../build/release/polish-20261227-112042-r8/comparison.html#B-sheet-lyrics-bottom-320-light-140)时同一滚动容器可找到原文。|
|冲突通知|[280 dp](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-conflict-280-light-140)可把标题拆为均衡的两行。[浅色](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-conflict-320-light-140)与[深色](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-conflict-320-dark-140)的操作靠右，[常规字级](../../build/release/polish-20261227-112042-r8/comparison.html#A-connected-conflict-412-light-100)也保留 48 dp 触区。两张卡片的关闭动作按通知标识分开。|

[专项失败记录与读数](../../build/evidence/polish-20261227-112042/main/sheet-results8.md) · [逐例 XML 索引](../../build/evidence/polish-20261227-112042/main/sheet-results8.tsv)。R8 另给封面和自选模式各注入 4 种合成颜色，按 2 种明暗、3 种材质和 3 种面板背景计算，共 144 个值，最低 4.624。此项修前即已达到阈值，只记为防回退。手机字体、手势与任意用户照片仍须实测。

## 最终补图与独立复看

- [头像与逐字高亮](../../build/release/polish-20261227-112042-r8/comparison.html#M-glyphs-360-light-130) 使用实际组件和相同的无图样本。原先的替代字符与丢失重音已消失。扩展汉字、分解重音和复合表情保留。离屏字体仍将宇航员显示成两个图形。单词内它们共用同一段时间，系统字体覆盖与跨有独立时间的词仍需另验。
- [起点](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-start) · [重叠词中段](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-mid) · [全部着色](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-end) · [回退](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-back) · [窄行重新排版](../../build/release/polish-20261227-112042-r8/comparison.html#M-sweep-narrow)。合成样本包含空词、乱序和重叠的词级时间，以及从右向左的文本。五个状态分别与修前像素一致。回退到 520 ms 恢复起初同一时刻的色段。没有把这五对算成界面改版。
- [最近播放选中 499 首](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-499-320-dark-140) 的标题从三行回到一行，反选与全选在窄屏整体换行。[一首](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-part-320-light-140)、[重复身份的四行](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-all-320-light-140) 与 [完成回调晚到](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-late-320-light-140) 分开检查按行显示、按身份选择与按原对象完成。重复行是故意构造的界面输入，实际最近播放库按身份保存。
- [清空确认](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-confirm-320-light-140) 和 [撤销](../../build/release/polish-20261227-112042-r8/comparison.html#M-recent-undo-320-light-140) 的修前图来自 restore-green1 的首次修订。1,000 项全都暂不可用时仍明确清空范围，取消和确认各高至少 48 dp，清空计数不再孤字换行。预设配色中实心危险按钮文字最低对比度为 6.174∶1。次按钮在两种承载面、两种主题和三种材质的 12 个样本上最低值由 2.965∶1 提至 4.538∶1。操作区在文字放不下时整键换行。另查导入三种输入状态、歌单排序与曲库筛选的按钮和内容。
- [R4、专项与 R5 的原图核对](../../build/evidence/polish-20261227-112042/main/r5-images.tsv)。组合字样本用 glyph-red，最近播放与逐词着色用 late-red，499 首用 restore-red。以上均为同一轮较早修订的隔离对照，未把 R4 作为所有场景的开工基线。

- [R5 至 R6](../../build/evidence/polish-20261227-112042/main/r6-images.tsv)保留 165 张未变、11 张变化和 20 张新增。备份与同步使用 R5 原生产副本复现。已连接卡片用保留旧布局和动作的[独立组件](../../build/evidence/polish-20261227-112042/A/round6-review.md)取图，再投递同一组虚构账号、设备和请求。[首轮失败与补验记录](../../build/evidence/polish-20261227-112042/main/restore-r6.md)区分段落溢出标记和实际末字被裁两种情况。
- [R6 至 R7](../../build/evidence/polish-20261227-112042/main/r7-images.tsv)有 179 张未变、17 张变化、4 张新增。补看 499 首批选场景时发现深色背景异常，独立复核后采用主题原生卡片色。普通列表当前曲目、推荐标签、音质与选中衬底的 240 个计算值中，低于 4.5 的组合由 111 个降至 0。其中 60 个值按选中背景推算。封面与自选色当时使用回退值。四个导航逐一切换，八组实绘底色样本最低 5.270∶1。[前后测试与读数](../../build/evidence/polish-20261227-112042/main/track-contrast7.md)

## 配对依据和未验项目

- 首页两版测试副本将两处时间读取固定在 2026-12-27 10:15。[修前记录](../../build/evidence/polish-20261227-112042/main/pre-art05-fixed-clock.log) 与 [修后记录](../../build/evidence/polish-20261227-112042/main/home-clock8-fixed-clock.log) 分别注明原始摘要。打包不含固定时钟。图集中 3 张首页修后图取自固定时刻的副本，其余 215 张 Android 修后图直接来自 [R8 打包测试输出](../../build/evidence/polish-20261227-112042/main/offscreen-polish-20261227-112042-r8/)。旧版使用 [开工前快照](../../build/evidence/polish-20261227-112042/main/before-public.sha256) 叠加断言和拍摄夹具、[上一批同名离屏图](../../build/evidence/ready-20261227-053839/main/offscreen-ready-20261227-053839/) 或已标注的亮度修订前图。
- 桌面修前图库在 300 秒限制下中断，保留首次记录并只补遗留子组。最终全套 12 个子场景、39 图来自 [d-after03](../../build/evidence/polish-20261227-112042/D/d-after03/)。另加三对窄歌单和两对托盘图。批量图直接建立选择状态，另看[按钮进入后首行](../../build/evidence/polish-20261227-112042/D/NarrowFinal/playlist-first-batch.png)及[设置末项](../../build/evidence/polish-20261227-112042/D/NarrowFinal/settings-last.png)。
- 最终对照里，两种主题删除中间帧、浅色撤销中间帧、封面墙查找及 1440 宽歌词五组单通道差至多为 1。再与上一次修后图比较，39 个桌面重绘场景中有 5 张发生变化，每张仅 1 或 2 像素，最大通道差均为 1。[逐项回读](../../build/evidence/polish-20261227-112042/main/gallery-post-rerender.tsv)。尚不能确定精确的舍入路径。固定时相下加载骨架、墙的空态与稳定态、删除与撤销终态逐像素一致。暖态封面主色有独立断言，主题文字改变和加载阶段分开判断。
- [桌面普通与竞态对照](../../build/evidence/polish-20261227-112042/main/render-variance.md)按同名比较 594 对 PNG。507 对字节相同，35 对最大通道差为 1，52 对有更大变化。其中固定矩阵 39 对完全相同。图库 66 对中 34 对一致、32 对仅通道差 1，共 110 个变化像素。这两组都已计入 594 对。另以同一测试程序分别固定时钟、平移 7 秒并恢复初始时钟，第一组与第三组的 50 对字节一致，中间组改变 44 对。间奏圆点、骨架和封面墙仍须结合时钟及缓存到达阶段判断。没有将这些额外图像重复计入图集。
- [后台只读检查](../../build/evidence/polish-20261227-112042/main/checks3/shots-preflight.log) 显示 Web 管理模块须重拍，原生管理器来源摘要一致。旧参考图未改。本轮未启动浏览器、管理器、播放器或真实服务。未在 Linux 或 macOS 重绘系统窗口，未采集实际设备画面、帧率或功耗。[后续清单](polish-live-20261227.md) 保留这些项目。
