# Linux 与 macOS 本地候选构建

在 Windows 仓库根目录使用 PowerShell 7.2 及以上版本、项目指定的 Go 工具链和可用的 Go 模块缓存。脚本只生成本地候选，不上传、不公证、不使用发布身份。在不含正式签名配置的进程中调用。

```powershell
pwsh -NoProfile -File scripts/desktop/build-candidates.ps1 -Batch desktop-local-01
pwsh -NoProfile -File scripts/desktop/build-candidates.ps1 -Batch desktop-local-01 -Mode Verify
```

默认顺序编译 Linux 和 macOS 的 amd64、arm64，限制为两个逻辑处理器、单包并发。单个目标可追加 `-Targets linux-amd64`。使用当前工作树中的 Go 源码、嵌入资源、项目元数据和 `scripts/signedupdate/resources.txt` 资源清单。新构建应更换批次名，避免覆盖已有候选。原始文件及快照在 `build/temp/<批次>/platform/`，输入摘要、构建日志和验包记录在 `build/evidence/<批次>/platform/`。

如需分步操作，`-Mode Stage` 建立快照并运行 MyGo，`-Mode Resume` 使用原快照重试指定目标的 MyGo 构建，`-Mode Assemble` 从已有原始输出打包并校验，`-Mode Verify` 对现有候选重新验包。源码有修改时重新建批次。验包时保留同版本 `mygo.json` 和资源清单、字体、许可、图标。

## 可重复复验的物料

新批次在 `build/evidence/<批次>/platform/` 中保留 `snapshot.sha256`（源码、嵌入资源、品牌原图）、`tools.sha256`（打包器与模板）、每个目标的 `raw-<目标>.sha256` 及 `candidate-<目标>.sha256`。最后一份核对候选自身 `SHA256SUMS.txt`。`-Mode Verify` 需要同版工作树、Git 文件列表、前两份摘要、目标清单摘要及完整候选，按内容识别新增、移除或修改的输入。重新组包还需原始目录和暂存快照。任一输入变化请用新批次。

Linux 的 `install.sh` 绑定同批同架构 tar.gz 的摘要。后续在目标系统以普通用户运行，检查 Linux 主机、架构、绝对 HOME 和菜单归属。先复制并验证归档，再暂存并替换程序和菜单，失败尝试回退。保留用户数据。不要混装 deb 与用户级版本。macOS 校验还检查 plist 唯一字段、ICNS 各图层、最低系统版本、处理器类型和 ZIP 内权限。

## 体验入口（需要后续实测）

- Linux 位于 `build/desktop/linux/<批次>/linux-<架构>/`。将对应 `.tar.gz` 与同目录 `install.sh` 一起复制到 Linux，在该目录运行 `sh install.sh` 进行用户级安装。也可解压后直接运行 `./cloudy-music`。Debian 系发行版另有 `.deb`。安装方式二选一。Windows 交叉构建的原始包会丢失执行位，脚本已统一将包内程序设为 `0755`，资源设为 `0644`，并逐件核对归档内容。
- macOS 位于 `build/desktop/macos/<批次>/darwin-<架构>/`。优先传输 ZIP，在目标机用归档工具解压 `Cloudy Music.app`，保留可执行权限。Windows 主机无 Xcode 图标编译工具，MyGo 使用原版 PNG 生成 ICNS。未使用 Developer ID 签名或公证，系统安全策略可能阻止启动。
- 每个候选目录的 `SHA256SUMS.txt` 覆盖该目录的文件。完整复制目录时可在 Linux 用 `sha256sum -c SHA256SUMS.txt`，在 macOS 用 `shasum -a 256 -c SHA256SUMS.txt`。单独复制安装文件时只比对相应行。

macOS 验包会读取 Mach-O 的 `LC_CODE_SIGNATURE`。记录为 `unsigned` 时未发现该命令，记录为 `ad hoc (Go linker, no identity)` 时只有 Go 链接器的临时签名元数据。两者都没有开发者身份证书。这项检查不验证代码签名有效性，也不能代替目标机的 Gatekeeper 检查。

构建与验包不启动目标系统应用。安装、实际播放、文件关联、媒体键和桌面集成需在对应系统另验。补充 AAC/M4A/WMA 解码取决于系统已安装的 FFmpeg 和 FFprobe，候选包不分发这些组件。
