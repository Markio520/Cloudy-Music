# Android 客户端质量复验 · 2026-12-26

**结论**　7 项产品问题已修复并经模拟器或 JVM 验证，另修正 2 项测试工程问题。搜索队列从打开面板后 3 次点击减为 1 次。后台播放通过一次 30 分钟模拟器检查。滑动期间重复读取无封面音频的次数下降，长尾帧耗时和卡顿率仍不稳定。当前仅交付调试体验包，未做正式签名、发布或 24 小时验收。

## 复核入口

- [本地调试 APK](../../build/evidence/quality-20261226/android/final-candidate/CloudyMusic-android-debug.apk) 版本 1.0.0、versionCode 1，74,526,300 字节，SHA-256 为 `ec99d3460e5fe2db084c2744c977af6326c60353a6cd67b60ec245bee37a6f80`。下文简称 **C**。
- [AAR](../../build/evidence/quality-20261226/android/final-candidate/cloudycore-arm64-v8a.aar) 为 7,320,006 字节，SHA-256 为 `a7bfafc77bbd73b20e162b0682e3073dd952b9346e59ac4875f5fd90006a0243`。文件名沿用 arm64-v8a，包内另有 x86_64。见[摘要清单](../../build/evidence/quality-20261226/android/final-candidate/SHA256SUMS.txt)、[实装摘要](../../build/evidence/quality-20261226/android/last-installed.log)、[调试证书检查](../../build/evidence/quality-20261226/android/final-apksigner.log)及[两种架构 APK、AAR、原生库对照](../../build/evidence/quality-20261226/android/final-verify.log)。
- **A** 为改动前 20261225-195100-996 调试包，设备实测 SHA-256 为 `93f5e377c46bff75296d73446acc65b65ee51aa8f183756afb9188a7308b2a9e`。**B** 为本轮首次完整通过的调试包，SHA-256 为 `0bd542efe11835033b2dd99631f56f8784922b8183dbf9456e1eecac8c8b6733`。B 已修复队列、进度、字体与封面读取，C 在此基础上补上专辑缺图图标并重编共享核心。见[A 升级前](../../build/evidence/quality-20261226/android/upgrade-old.log)、[B 升级后](../../build/evidence/quality-20261226/android/upgrade-new.log)和[C 后台测试包](../../build/evidence/quality-20261226/android/playback-104916/apk.log)。
- 全部图均为本轮新拍。见[截图清单](../../build/evidence/quality-20261226/android/screenshots.csv)，每图列出时间、文件摘要与包摘要前缀。before 对应 A，after 对应 B，final 对应 C。diagnose 是一次 Robolectric 诊断图。所有证据链接均指本地忽略目录，公开仓库不分发测试音频、产物、调试数据和截图。

## 实测条件

从公开主仓 159131d 的工作树出发，隔离复制构建输入，未读取正式签名配置内容。使用 D 盘 AndroidEnv 中的 Go 1.27.5、NDK 27.2、Gradle 8.11.1、JDK、SDK 35 和缓存。GOMAXPROCS=3，Gradle 离线且最多 2 workers。独立模拟器 CloudyQuality2612，Android 15 API 35 x86_64，2 核、1536 MiB，1080×2400、420 dpi，另测 840×1680（320dp 宽）、系统字号 130% 与夜间模式。未覆盖日常模拟器或真实设备。未连接实体声卡，播放结论基于 Media3 会话、时间戳与应用反馈。

[合成脚本](../../build/evidence/quality-20261226/android/sample.py)生成 128 首各 40 秒的 8 kHz、16 位、单声道正弦信号，含中文长文件名。A 实测[首次启动](../../build/evidence/quality-20261226/android/before-01.png)、[空库](../../build/evidence/quality-20261226/android/before-02.png)、[添加音乐](../../build/evidence/quality-20261226/android/before-03.png)、[系统授权](../../build/evidence/quality-20261226/android/before-permission.png)、[扫描后首页](../../build/evidence/quality-20261226/android/before-home.png)和[播放](../../build/evidence/quality-20261226/android/before-play.png)。A 升 B 后原队列 128 首、暂停曲目与 32 秒位置保留，见[升级后](../../build/evidence/quality-20261226/android/after-upgrade.png)。C 复核同一合成库及 128 首队列，未将 A、B 独有验证记为 C 全量回归。

## 逐项确认与修复

| 编号 | 原表现、修复方式 | 本轮复核 |
|---|---|---|
| AND-01 | 暂停超过 3 秒后按系统上一首，同一首已回到开头，暂停时停止的进度计时器仍让界面和重启恢复旧位置。监听 Media3 同曲位置跳转并同步快照、长音频位置和小组件 | A [会话为 0](../../build/evidence/quality-20261226/android/before-previous-late-session.txt)，[界面仍 32 秒](../../build/evidence/quality-20261226/android/before-previous-late.png)，[强停重开仍 32 秒](../../build/evidence/quality-20261226/android/before-restart.png)。B [强停重开为 0](../../build/evidence/quality-20261226/android/after-restart.png)。C [暂停](../../build/evidence/quality-20261226/android/final-paused.png) → [系统上一首](../../build/evidence/quality-20261226/android/final-previous.png)与[会话](../../build/evidence/quality-20261226/android/final-previous-session.txt)同为 0，保持暂停 |
| AND-02 | 搜队列选 099 再筛选 098，原批量移除只处理当前可见行，已选 1 却移除 0。按完整队列行键提交，显示筛选外已选数并保留撤销 | A [选中](../../build/evidence/quality-20261226/android/before-hidden.png) → [仍有 128 首](../../build/evidence/quality-20261226/android/before-remove.png)。B [标明筛选外 1 首](../../build/evidence/quality-20261226/android/after-hidden.png) → [127 首](../../build/evidence/quality-20261226/android/after-remove.png) → [撤销恢复](../../build/evidence/quality-20261226/android/after-undo.png)。C JVM 跨筛选选两首断言通过 |
| AND-03 | 320dp、130% 字号下五个等宽分类裁成单字。收窄固定内边距，使文字使用整栏并允许两行 | [A](../../build/evidence/quality-20261226/android/before-library-dark.png) → [C](../../build/evidence/quality-20261226/android/final-library-dark.png)，五项完整。JVM 逐项检查实际布局无溢出 |
| AND-04 | 窄屏队列标题和操作争用空间，总时长被截。小屏和大字模式拆分操作行 | 同宽默认字号 [A](../../build/evidence/quality-20261226/android/before-compact.png) → [B](../../build/evidence/quality-20261226/android/after-compact.png)，时长可读；[B 大字深色](../../build/evidence/quality-20261226/android/after-dark.png) |
| AND-05 | 无封面曲目离屏后重新出现，重复请求系统缩略图和内嵌图。只对读完仍无图且无外部备选的 URI 记录缺图，最多 512 条、30 秒过期，扫描时失效。文件夹封面改为流式读取 | 同条件 8 次滑动，系统与应用合计提取失败日志从 68 条降至 18 条。缓存过期、淘汰、扫描清空由 JVM 断言；未单独量化超大封面峰值 |
| AND-06 | 占位图颜色索引先取绝对值再取余，Java 字符串哈希为 Int.MIN_VALUE 时得到负下标。改为先取余再取绝对值 | 字符串 polygenelubricants 对应此哈希，JVM 断言索引为 2。未在 A 实包触发崩溃 |
| AND-07 | 专辑封面 URI 非空但没有可读图片时，专辑卡只剩空色块。与歌曲行共用缺图状态和加载失败回退，保留原唱片图标 | 同一无封面专辑、320dp 深色大字 [B](../../build/evidence/quality-20261226/android/after-album.png) → [C](../../build/evidence/quality-20261226/android/final-album.png) |
| AND-T01 | 字体导入用例仅搜索 Linux 字体，在 Windows 跳过。补查 Windows 与 macOS 系统字体，确认 Windows 原生字体映射通过后重命名失败，增加同目录备用文件再替换的处理，避免覆盖有效字体 | [诊断](../../build/evidence/quality-20261226/android/diagnose.xml)显示有效字体 ok=true、moved=false。保留无效字体、有效导入及坏文件不替换旧字体等断言。Windows JVM 已过，未推断真实手机存在同类锁定 |
| AND-T02 | 外观设置测试使用完 SQLite 后未关闭。补 finally 关闭数据库 | [原告警](../../build/evidence/quality-20261226/android/focus.err)、[复测日志](../../build/evidence/quality-20261226/android/polish.err)。这是测试资源问题 |

**交互优化另记，不重复计缺陷。** A 队列内“更多 → 搜索队列 → 点输入框”共 3 次，[原菜单](../../build/evidence/quality-20261226/android/before-menu.png)进入后[未聚焦](../../build/evidence/quality-20261226/android/before-no-focus.png)。C 点[页眉放大镜](../../build/evidence/quality-20261226/android/final-current.png)1 次即可输入，显示[匹配数量和键盘](../../build/evidence/quality-20261226/android/final-query.png)。搜索结果使用单独滚动状态，原菜单、停止清空确认和撤销仍保留。B [横屏](../../build/evidence/quality-20261226/android/after-landscape.png)、[歌手](../../build/evidence/quality-20261226/android/after-artist.png)、[歌单](../../build/evidence/quality-20261226/android/after-playlists.png)和[文件夹](../../build/evidence/quality-20261226/android/after-folders.png)均另有实拍。

## 可比性能与长测

同次开机、相同队列、暂停、列表首屏就绪后运行[配对脚本](../../build/evidence/quality-20261226/android/pair.ps1)和[滚动脚本](../../build/evidence/quality-20261226/android/scroll.ps1)。每包上滑和下滑各 4 次，每次 400 ms，间隔 350 ms，末尾停 2 秒。早期 last-a 截屏时列表仍在加载，保留[原图](../../build/evidence/quality-20261226/android/last-a-screen.png)，正式比较统一延长进库等待至 12 秒。两组[首屏 A](../../build/evidence/quality-20261226/android/settled-a-screen.png)、[首屏 C](../../build/evidence/quality-20261226/android/settled-b-screen.png)内容一致。下表 settled-b 为最终包 C，后缀仅表示该配对的第二轮。

| 指标 | [A 原始帧记录](../../build/evidence/quality-20261226/android/settled-a-gfx.log) | [C 原始帧记录](../../build/evidence/quality-20261226/android/settled-b-gfx.log) |
|---|---:|---:|
| 宿主 CPU 操作前 / 后 | 96% / 80% | 93% / 76% |
| 渲染帧、卡顿帧 | 103、93（90.29%） | 160、152（95.00%） |
| P50 / P95 / P99 | 81 / 200 / 550 ms | 77 / 150 / 700 ms |
| 操作前 / 后 PSS | 134606 / 152897 KiB | 134106 / 155765 KiB |
| 系统与应用提取失败合计 | [68 条](../../build/evidence/quality-20261226/android/settled-a-art.log) | [18 条](../../build/evidence/quality-20261226/android/settled-b-art.log) |
| 单次冷启动 am start -W | [4434 ms](../../build/evidence/quality-20261226/android/settled-a-summary.log) | [3788 ms](../../build/evidence/quality-20261226/android/settled-b-summary.log) |

缺图读取失败日志减少 73.5%，并不代表减少同等数量的文件。P95 下降，P99 和卡顿率变差，操作后 PSS 略高。另一次 A/B 跨负载对照 P95 从 81 增至 200 ms，见[早期原始记录](../../build/evidence/quality-20261226/android/report.md)。共享主机高负载、模拟器和调试构建限制结论，不能认定整体更流畅、冷启动变快或内存下降。

隔离模拟器运行服务曾中断；此前数据未计入长测。重启后核对实装摘要，2026-12-26 北京时间 10:49:19–11:19:19 按 Home 留在后台，用[采样脚本](../../build/evidence/quality-20261226/android/background.ps1)每分钟记录一次。[31 条记录](../../build/evidence/quality-20261226/android/playback-104916/summary.csv)均为 PLAYING，PID 1483 不变，文件描述符均为 142，队列从 098 自然推进到 015。PSS 从 138685 到 159144 KiB，峰值 160855 KiB，[暂停后](../../build/evidence/quality-20261226/android/playback-104916/paused.log)为 154540 KiB。RSS 峰值 277956 KiB。设备 CLK_TCK 为 100，按进程用户态和内核态 CPU tick 增量换算，单核口径每分钟平均 16.64%，最高一分钟 27.33%。[通知栏](../../build/evidence/quality-20261226/android/final-notification.png)、[回到前台](../../build/evidence/quality-20261226/android/final-back-home.png)及[崩溃缓冲区计数](../../build/evidence/quality-20261226/android/last-crash-count.log)另附。采样不能排除分钟之间的短暂停顿，当前不能确认长期无泄漏。

## 构建与限制

- [整包日志](../../build/evidence/quality-20261226/android/polish.log)、[JVM 汇总](../../build/evidence/quality-20261226/android/polish-totals.log)、[输入摘要](../../build/evidence/quality-20261226/android/polish-inputs.sha256)、[JNI 依赖](../../build/evidence/quality-20261226/android/aar-deps.txt)。Go 共享核心、client、elfalign 测试和相关 vet 通过。Gradle 应用 531 项、共享库 12 项全部通过，无跳过；共享库复用同轮测试。6 条[回环服务互通](../../build/evidence/quality-20261226/android/polish-app/TEST-com.markio520.cloudymusic.data.local.CloudServerInteropTest.xml)覆盖双客户端、偏好、暂停进度、导入项与备份回退等。此项不替代两台物理机。
- 11:39 对照[变更文件](../../build/evidence/quality-20261226/android/source-drift-final.txt)，5 个差异文件均不在 Android JNI 的编译文件列表，包括仅服务端使用的 server.go 与桌面凭据实现、测试。无移动源码差异。各轮失败和修复路径见[交接](../../build/evidence/quality-20261226/android/report.md)，包含首次全量 2 项失败和中间一次测试编译错误，未降低断言。
- 实体 ARM64、蓝牙与有线耳机、来电抢占和音频焦点、实体锁屏与省电、蜂窝切换、音效听感、厂商组件、扫码配对和跨物理机、24 小时长稳仍未验收。C 未复测全部格式、海量实际封面与歌词、文件选择器和全部异常权限组合。上架、生产签名和推送均未进行。
