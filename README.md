<div align="center">

<br />

<img src="resources/icon.png" width="96" alt="Cloudy Music Logo" />

# Cloudy Music

**把音乐交回给你自己。**  
原生、轻量的离线无损音乐播放器，配以可选自建的私人云空间。

<br />

[![Releases](https://img.shields.io/github/v/release/Markio520/Cloudy-Music?style=flat-square&label=Release&labelColor=18181B&color=E14249)](https://github.com/Markio520/Cloudy-Music/releases)
[![Stars](https://img.shields.io/github/stars/Markio520/Cloudy-Music?style=flat-square&label=Stars&labelColor=18181B&color=F59E0B)](https://github.com/Markio520/Cloudy-Music/stargazers)
[![License](https://img.shields.io/badge/License-AGPL--3.0-E14249?style=flat-square&labelColor=18181B)](LICENSE)
[![Windows](https://img.shields.io/badge/Windows-x64-0078D4?style=flat-square&labelColor=18181B)](#下载与安装)
[![Android](https://img.shields.io/badge/Android-Compose%20%2B%20Media3-3DDC84?style=flat-square&labelColor=18181B)](#下载与安装)
[![Go](https://img.shields.io/badge/Go-1.27.5-00ADD8?style=flat-square&labelColor=18181B)](go.mod)

<br />

[下载与安装](#下载与安装) &nbsp;·&nbsp; [功能特性](#功能特性) &nbsp;·&nbsp; [双端体验](#双端体验) &nbsp;·&nbsp; [私人云](#可选私人云--cloudy-server) &nbsp;·&nbsp; [常见问题](#常见问题) &nbsp;·&nbsp; [构建与文档](#开发者快速开始) &nbsp;·&nbsp; [致谢与许可](#致谢与开源许可)

<br />

</div>

---

Cloudy Music 是一款专注本地无损听歌、可完全离线独立运行的原生音乐播放器，并配套提供可选、可独立部署的私人云服务端 **Cloudy Server**。无强制账号，无强制联网——无论是安静地听本机无损曲库，还是在多台设备间同步歌单与播放进度，一切都由你自己决定。

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/Markio520/Cloudy-Music/releases)** 下载对应平台的安装包（均附 `SHA256SUMS.txt` 校验清单）：

| 平台 | 支持等级 | 安装包与方式 |
| :--- | :--- | :--- |
| **Windows（x64）** | 主力正式版 | `Cloudy-Music-Setup.exe`（安装版）或 `Cloudy-Music-Portable.zip`（便携版） |
| **Android（ARM64，API 28+）** | 主力正式版 | `CloudyMusic-android-release.apk`（已完成正式签名与 16 KB 对齐，约 17 MB） |
| **Cloudy Server（可选）** | 主力正式版 | Windows `.zip`（含图形管理窗）/ Linux `amd64` & `arm64` `.tar.gz` |
| **Linux（x64 / ARM64）** | 实验性构建 | `.deb` 或 `.tar.gz` + `install.sh`（依赖 GTK 3，作者暂缺真机实测，欢迎反馈） |
| **macOS（Apple Silicon / Intel）** | 实验性构建 | `.zip` 解压后拖入「应用程序」（macOS 13.0+，作者暂缺真机实测，欢迎反馈） |

> **关于系统安全提示**：个人开源项目暂未购买 Windows 商业代码签名与 Apple 公证。Windows 首次运行如遇 SmartScreen 提示，点 **「更多信息」→「仍要运行」** 即可；macOS 如提示无法验证开发者，执行 `xattr -cr "/Applications/Cloudy Music.app"` 或在「系统设置 → 隐私与安全性」点击「仍要打开」。

---

## 功能特性

### 🎵 播放与听感
- **无损直出与流畅过渡**：支持 FLAC、WAV、MP3、AAC / M4A 等常见与无损音频，提供无间隙播放、淡入淡出、倍速保音调、睡眠定时与均衡器 / 音效调节。
- **逐字与多语歌词**：逐字跟唱高亮，支持原文、意译、音译与双语自由切换，支持毫秒级时间偏移微调与本地 `.lrc` 匹配。
- **完整队列管理**：插播、拖拽调序、队列内搜索、清空二次确认与撤销，重启后自动恢复队列与进度。

### 📚 本地曲库与发现
- **多目录扫描与保护**：支持多目录增量扫描、内嵌与外挂封面识别，按文件夹、格式、无损 / Hi-Res 多维筛选排序；外接硬盘断开时自动保留曲库记录，不误清空列表。
- **歌单与批量管理**：自建歌单、拖拽排序、批量操作、去重与失效曲目维护，支持 M3U8 / CSV / JSON / 文本离线导入导出，严格区分「移出记录」与「删除本地文件」。
- **离线推荐与听歌账本**：基于本机收藏与播放历史生成每日推荐、私人 FM 与周期听歌统计，断网也能常听常新。
- **开放的音源扩展**：支持在设置中按需导入自定义 HTTP 接口、兼容 JSON、验签声明式音源包及自定义脚本（均默认停用，按需开启）。

---

## 双端体验

<table>
<tr>
<td width="50%" valign="top">

### 🖥️ Windows 原生桌面端
基于 **Go + [MyGo](https://github.com/egoist/mygo)** 原生自绘，无需 WebView，轻量跟手。

- **视觉与动效**：8 套预设主题色 + 封面动态取色，支持深浅色、玻璃 / 磨砂 / 纯色材质、自选图标，以及精简/关闭动效省电模式。
- **桌面伴侣**：置顶迷你窗口、可锁定桌面悬浮歌词、系统托盘、SMTC 媒体控制、任务栏缩略图按钮与可自定义全局快捷键。
- **音频与系统**：支持 WASAPI 输出与音频设备切换；独立数据目录（`%APPDATA%\Cloudy Music`），内置一键导出独立 Cloudy Server 部署包。

</td>
<td width="50%" valign="top">

### 📱 Android 原生客户端
基于 **Kotlin + Jetpack Compose + Media3 + Go 共享核心（AAR）** 打造。

- **三舞台沉浸播放**：一键切换**氛围换景**、**经典黑胶**（旋转唱针）与**流光逐字歌词**，配合默认开启的上下跟手滑切歌与边到边玻璃底栏。
- **完整移动生态**：本地推荐、私人 FM、听歌账本、智能发现与遵循来源许可的断点续传下载管理。
- **系统集成**：3 种尺寸桌面小组件、悬浮歌词、通知栏控制、蓝牙/耳机断开自动暂停、系统文件打开/分享，以及扫码接入私人云。

</td>
</tr>
</table>

---

## 可选私人云 · Cloudy Server

> 未开启时，本机不会驻留任何后台进程或监听端口；需要跨设备同步或与家人共享时再按需部署。

```mermaid
flowchart LR
    W["🖥️ Windows 桌面端<br/>本地无损直放"]
    A["📱 Android 客户端<br/>本地无损直放"]
    S["☁️ Cloudy Server（可选）<br/>原生管理窗 · 零脚本网页后台"]

    W <-->|"收藏 / 歌单 / 跨端续播进度"| S
    A <-->|"扫码或 6 位码配对 · 音频永不上传"| S
```

| 特性 | 说明 |
| :--- | :--- |
| **🏠 独立运行与管理** | 独立进程运行（`cmd/cloudyd` / `cmd/cloudyd-ctl`），配套同源风格原生管理窗口与内嵌零脚本网页后台；关闭播放器不影响服务。 |
| **👨‍👩‍👧 家庭成员与设备授权** | 默认关闭开放注册，新成员须经管理员邀请同意；普通成员默认最多授权 **2 台**设备，管理员可按人调整上限或随时撤权。 |
| **🔒 默认回环与热备份** | 首次启动默认仅监听本机回环，远程访问需显式开启；每人拥有独立隔离空间，支持在线热备份与恢复。 |
| **💾 音频永远留在本地** | 仅同步曲库元数据、歌单、可选播放进度与获准共享配置，**不提供**网页听歌或媒体转发；音频文件与本地凭据永不上传。 |

详细部署、配对、安全接入与备份方案见 **[私人云、设备配对和备份指南](docs/server/private-cloud.md)**。

---

## 常见问题

<details>
<summary><b>不联网、不搭服务器能正常使用吗？</b></summary>
<br />
完全可以。Cloudy Music 默认就是一台纯离线本地音乐播放器，添加本机音乐目录即可听歌、建歌单、看歌词，无需登录或配置私人云。
</details>

<details>
<summary><b>为什么新安装后里面没有在线歌曲或默认音源？</b></summary>
<br />
本公开仓库不内置、不分发任何第三方在线音源或私有适配器。如有需要，你可以在设置 →「音源管理」中自行导入兼容配置、验签声明式音源包或脚本，所有来源默认停用。
</details>

<details>
<summary><b>安装后会覆盖我原来旧播放器的曲库吗？</b></summary>
<br />
不会。Windows 端使用独立的 <code>%APPDATA%\Cloudy Music</code> 数据目录，不会自动读取或改动旧播放器数据。如需迁移旧库副本，请参考 <a href="docs/desktop/migration.md">迁移旧库副本指南</a>。
</details>

<details>
<summary><b>开启私人云后，我的无损音乐文件会被上传吗？</b></summary>
<br />
不会。私人云只同步收藏、歌单、可选播放状态与获准共享配置，不包含网页听歌或音频转发；音乐文件始终保留在你自己的设备上。
</details>

---

## 开发者快速开始

<details>
<summary><b>展开查看：环境要求、构建测试命令与仓库目录结构</b></summary>

### Windows 桌面端与 Go 模块

需要 **Go 1.27.5**（见 [go.mod](go.mod)），在仓库根目录执行：

```powershell
# 代码格式与静态检查（跳过 build/）
gofmt -l main.go cmd internal scripts
go vet ./internal/... ./cmd/... ./scripts/...
go tool mygo vet .

# 核心包测试与桌面端 8 分片回归测试
go test ./cmd/... ./scripts/... ./internal/customsource ./internal/sourcepack ./internal/privatecloud
go run ./scripts/testshard

# 构建 Windows amd64 产物
go tool mygo build -platform windows/amd64 -o build/review
```

### Android 客户端

工具链配置与一键构建脚本（`scripts/mobile/build-android.ps1`）见 [Android 构建与使用指南](docs/mobile/android.md)。

### 仓库目录结构

```text
Cloudy-Music/
├── main.go               # Windows 桌面端入口
├── internal/             # 桌面界面 (internal/app)、播放引擎、本地曲库、私人云客户端与共享核心
├── cmd/
│   ├── cloudyd/          # 独立私人云服务端（Cloudy Server）后台核心
│   └── cloudyd-ctl/      # Cloudy Server 运维控制命令行工具
├── mobile/
│   ├── core/             # Go 共享核心移动桥接层
│   └── android/          # Android 原生客户端工程（Kotlin + Compose + Media3 + Go AAR）
├── scripts/              # 测试分片、桌面/安卓构建、验收与 UI 快照辅助脚本
├── resources/            # 随源码保留的图标、字体与内置许可声明
└── docs/                 # 使用指南、架构设计、私人云与音源规范、验收与进度台账
```

</details>

### 文档索引

| 分类 | 文档入口 |
| :--- | :--- |
| **使用指南** | [Windows 使用指南](docs/desktop/windows-guide.md) · [Android 构建与使用](docs/mobile/android.md) · [迁移旧库副本](docs/desktop/migration.md) · [签名软件更新](docs/desktop/updates.md) |
| **私人云与音源** | [私人云与备份](docs/server/private-cloud.md) · [声明式音源包](docs/sources/sourcepack.md) · [可信桥接组件](docs/sources/bridge-component.md) |
| **架构与文档** | [文档总导航](docs/README.md) · [共享核心架构](docs/architecture/shared-core.md) · [目录规范](docs/architecture/directory-standard.md) · [开发路线](docs/ROADMAP.md) · [进度台账](docs/progress.md) |
| **测试与许可** | [验收指南](docs/testing/acceptance.md) · [开发交接](docs/handoff/README.md) · [来源与第三方许可](docs/credits.md) |

---

## Star History

<div align="center">
  <a href="https://www.star-history.com/#Markio520/Cloudy-Music&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=Markio520/Cloudy-Music&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=Markio520/Cloudy-Music&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=Markio520/Cloudy-Music&type=Date" width="92%" />
    </picture>
  </a>
</div>

---

## 致谢与开源许可

感谢以下开源项目与作者的卓越工作，Cloudy Music 的基础离不开他们的贡献：

- **[nya-owo/cloudy](https://github.com/nya-owo/cloudy)** — 本项目的核心上游，由 nya-owo 及各贡献者开发维护；
- **[egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)** — 原始桌面端项目基础（作者现维护 [egoist/mygo-music](https://github.com/egoist/mygo-music)）；
- **[nya-owo/mygo](https://github.com/nya-owo/mygo)** — 桌面端界面与原生应用框架分支（基于 [egoist/mygo](https://github.com/egoist/mygo)）；
- 以及项目所使用的图标、字体、音频解码与其他第三方开源依赖，完整署名与许可文本见 [来源与许可](docs/credits.md) 与 [内置许可文档](resources/licenses/credits.md)。

本项目为非官方独立衍生维护版本，与上述上游作者无隶属或背书关系。项目完整保留原作者及各贡献者的版权声明，并沿用 **[GNU Affero General Public License v3.0](LICENSE)** 许可协议。自 2026 年 12 月起，本项目在原代码基础上移除了内置在线目录与私有适配器，重构了跨端共享核心，并新增可选独立私人云（Cloudy Server）、桌面端交互精修与 Android 原生客户端。如遇本项目衍生改动相关问题，欢迎先在本仓库提交 [Issue](https://github.com/Markio520/Cloudy-Music/issues)，避免误报至上游仓库。

> 按 GNU AGPL v3 条款，本项目按「现状」提供，**不提供任何担保**；若你基于本仓库修改并分发二进制包或通过网络提供修改版服务端（如 `cmd/cloudyd`）交互，请保留原版权与本说明，并同步提供对应源码。本软件仅用于管理与播放个人合法拥有或获授权的音频与数据，用户自行导入的音源配置、脚本及相关内容的合法性与版权合规由用户自行负责。

<div align="center">
  <sub>Crafted for lossless local listening · Cloudy Music</sub>
</div>
