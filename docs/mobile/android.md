# Cloudy Music Android 客户端构建与使用指南（第四阶段）

2026-12-22 更新 · Android 客户端采用 **Kotlin + Jetpack Compose（Material 3）+ AndroidX Media3（ExoPlayer / MediaSessionService）+ Go 共享核心（`libcloudycore.so` / `:cloudycore` AAR）** 原生架构，开发工具链与依赖缓存统一位于 `D:\AndroidEnv\`，构建输出归档于 `build/mobile/android/`。

## 1. 架构与共享核心边界

- **Go 共享核心（`mobile/core/` & `:cloudycore` AAR）**：
  - 直接复用主仓 `internal/privatecloud`、`internal/lyrics`、`internal/sourcepack`、`internal/customsource`、`internal/playlistimport`、`internal/model`，通过 `c-shared` + JNI 桥接（`mobile/core/jni/main.go`）编译为 `arm64-v8a` `libcloudycore.so`，打包为 `:cloudycore` AAR（`cloudycore-arm64-v8a.aar`）。
  - **明确排除 Windows 专属子进程 LX 脚本引擎**：`mobile/core` 与界面层均显式拦截 `type == "lx"` 或含脚本字段的音源，仅支持经 Ed25519 签名校验的声明式音源（HTTP / Mapped）。
- **离线独立与私人云可选**：
  - 本地音频扫描（Scoped Storage `MediaStore.Audio.Media` + SAF 文件选择器）、本地 SQLite 曲库/收藏/歌单/最近播放、歌单导入（M3U8/CSV/JSON/TXT）与 Media3 后台/锁屏/通知栏播放均**完全离线可用**。
  - 私人云连接完全可选，设备令牌由 **Android Keystore（AES-256-GCM）** 硬件加密保护，支持扫码配对（离线 CameraX + ZXing）、6 位短期码、家庭账号密码登录、设备上限拦截与提额申请、新设备审批轮询与确认、「我的账号 / 我的设备」管理及与 Windows 端双向同步与冲突提示。
- **v2.1 六屏高保真视觉与桌面端 1:1 材质体系**：
  - 主题与材质引擎 1:1 对齐桌面端：默认**经典红**（浅色 `#E14249` / 深色 `#F0585B`），支持桌面端 **8 种预设主题色** + **跟随封面动态取色** + `2.8%~3.6%` 画布呼吸轻染、**浅色（`#FFFFFF`）/ 深色（`#141416`）/ 跟随系统**、**纯色 / 柔和磨砂 / 通透玻璃** 三档材质缩略预览卡、四档圆角（`8/14/20/26/999dp`）、等宽数字 `tnum` 与官方双态 Cloudy 渐变图标。
  - **酷狗概念版全宽边到边玻璃底栏**：主页面三等分水平居中（左 `发现` — 中旋转圆形唱片带极细主题色进度环 — 右 `我的`，无多余角标），歌单详情等子页采用桌面同源悬浮迷你播放胶囊条。
  - **六大核心界面全连通**：① 发现与私人 FM（磨砂层叠双唱片、极简 `SQ/Hi-Res` 每日推荐、无框三列常听专辑）；② 恒定 `onDark` 沉浸播放页（移除遮挡无损胶囊、默认开启「下滑切下一首 / 上滑上一首」跟手手势与左上角 `⌄` 独立收起、右下角「换景」一键切换 **换景 / 经典黑胶 / 流光逐字**）；③ 我的与听歌统计（单一三态身份卡、2×2 柔彩矩阵前置、`^ 我创建的歌单 N  +  ☰` 折叠头、底部单行「音源管理」）；④ 音乐库与全站联合搜索（胶囊搜索框切源范围、30dp 桌面分段、2×2 专辑画廊）；⑤ 歌单详情页（弥散头图、播放全部 / 调序 / 导入 / M3U8 导出、`tnum` 序号曲目行）；⑥ 外观、私人云与音源设置页（单列分组卡片、含「播放页下滑切下一首」开关）。

## 2. 当前验证状态（实事求是）

| 项目 | 状态 | 说明 |
|---|---|---|
| Go 共享核心（`mobile/core`、`mobile/client`） | **已实现 + 已自动化测试** | 7 项主机单测（逐字歌词、歌单导入、曲目标识、私人云配对/同步/账号设备、声明式音源验签/搜索与 LX 拦截）与 `go vet` 全部通过 |
| Android 原生共享库（`libcloudycore.so`） | **已编译通过** | NDK 27.2 交叉编译 `arm64-v8a` 与 `x86_64` 双架构通过（stripped） |
| `:cloudycore` AAR & `:app` Debug APK | **已编译通过 + 已自动化测试** | Gradle 8.11.1 + JDK 17 + SDK 35 构建通过，`:cloudycore:testDebugUnitTest`（3 项）与 `:app:testDebugUnitTest`（5 项，含桌面同源主题/材质与舞台迁移测试）全部通过，零 Kotlin 编译警告 |
| v2.1 六屏 UI/UX 重构与功能精修 | **已代码落地 + 已编译通过** | 完成 8 色+封面取色与三档材质引擎、全宽边到边玻璃底栏、发现/沉浸播放/我的/音乐库/歌单详情/设置六屏重构、歌单调序与 M3U8 导出及开箱空状态引导 |
| 真机安装与 L2/L3 实机场景 | **待真机实测** | 当前宿主机 `adb devices` 无已连接 Android 真机；需在 `arm64-v8a` 真机实测断网冷启动、本地播放、锁屏与通知栏控制、耳机拔出暂停、扫码配对及与 Windows 双向同步/撤权 |

## 3. 一键复现构建（零 C 盘占用）

在仓库根目录 PowerShell 执行：

```powershell
.\scripts\mobile\build-android.ps1
```

脚本会自动强制将 `JAVA_HOME`、`ANDROID_HOME`、`ANDROID_NDK_ROOT`、`GRADLE_USER_HOME`、`ANDROID_USER_HOME`、`TEMP`/`TMP` 与 `GOCACHE` 指向 `D:\AndroidEnv\` 和 `build\temp\go-cache`，并依次完成：

1. `mobile/core` 与 `mobile/client` 的 `go test` 与 `go vet`
2. 交叉编译 `build/mobile/android/jniLibs/arm64-v8a/libcloudycore.so`
3. Gradle 执行 `:cloudycore:testDebugUnitTest`、`:app:testDebugUnitTest`、`:cloudycore:assembleRelease`、`:app:assembleDebug`
4. 归档交付物并生成 `SHA256SUMS.txt` 至 `build/mobile/android/deliverables/`：
   - `CloudyMusic-android-arm64-debug.apk`
   - `cloudycore-arm64-v8a.aar`
   - `SHA256SUMS.txt`

## 4. 真机安装与 L2/L3 验收清单

```powershell
D:\AndroidEnv\sdk\platform-tools\adb.exe devices
D:\AndroidEnv\sdk\platform-tools\adb.exe install -r .\build\mobile\android\deliverables\CloudyMusic-android-arm64-debug.apk
```

1. **离线冷启动与本地播放**：断网打开应用，在「曲库」授权扫描本地音频或通过 SAF 选择 FLAC/WAV/MP3，验证播放/暂停、拖动进度、通知栏与锁屏控制、拔出耳机自动暂停、切换黑胶/极简封面与逐字歌词、杀进程重进后队列与进度恢复。
2. **私人云配对与双向同步**：在「私人云」使用扫码、6 位短期码或账号密码登录测试服务端（局域网或 `adb reverse`），验证设备上限拦截/提额申请、新设备确认审批、「我的账号 / 我的设备」改名与移除、与 Windows 端双向增删收藏/歌单及撤权保护。
3. **声明式音源与边界**：在「我的」导入合法签名 `.cloudysource` 包或订阅链接，核对 Ed25519 指纹后启用并搜索播放；确认不含任何 Windows 专属 LX 脚本执行能力。
