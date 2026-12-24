# 可信桥接组件分发（cloudy-sources-bridge）

本机桥接组件 `cloudy-sources-bridge`（见 `Cloudy-Sources` 仓库，`docs/bridge-component-distribution.md`）与声明式音源包是**两条独立的分发路径**。音源包只声明 HTTP / mapped 来源，永远不能指定程序、命令或执行参数；桥接组件只由管理员放入私人云的签名清单与可执行文件分发，客户端用构建时预先信任的公钥验真。

## 清单与信任

- 清单是 Ed25519 签名的信封（`payload`、`publicKey`、`signature` 三个标准 Base64 字段），签名输入为 ASCII `cloudymusic.bridge.v1`、一个零字节和清单的 Go `json.Marshal` 紧凑字节。未知字段拒绝。实现见 `internal/bridgecomponent`。
- 清单字段：`schema`（固定 1）、`component`（固定 `cloudy-sources-bridge`）、`version`（三段数字）、`os`、`arch`、`protocol`（固定 `http-v1`）、`size`、`sha256`（可执行文件摘要）、可选 `minClient` 与 `notes`。
- 客户端只信任**构建时内置**的发布者公钥：`-ldflags "-X github.com/Markio520/Cloudy-Music/internal/app.bridgeTrustedKey=<base64 Ed25519 公钥>"`。没有内置公钥的普通构建拒绝一切组件分发；换钥必须重新构建客户端。清单签名者与内置公钥不一致、清单被改动、大小或摘要与下载文件不符、平台/架构/协议不兼容或 `minClient` 高于当前客户端，一律拒绝。
- 签名种子由发布者单独保管，只放在仓库外的受保护目录；测试只用临时目录中的测试种子，不入库、不随包分发。

## 发布者操作

在 Cloudy-Music 仓库根目录执行，`$env:KEY_DIR` 指向仓库外受保护目录：

```powershell
go run ./cmd/bridgepack keygen "$env:KEY_DIR\bridge.seed"
go run ./cmd/bridgepack sign "$env:KEY_DIR\bridge.seed" "$env:KEY_DIR\manifest.json" "$env:KEY_DIR\bridge.cloudybridge"
go run ./cmd/bridgepack verify "$env:KEY_DIR\bridge.cloudybridge"
go run ./cmd/bridgepack stage "$env:KEY_DIR\bridge.cloudybridge" .\cloudy-sources-bridge.exe "$env:DataDir\bridge"
```

`manifest.json` 示例：

```json
{
  "schema": 1,
  "component": "cloudy-sources-bridge",
  "version": "1.3.0",
  "os": "windows",
  "arch": "amd64",
  "protocol": "http-v1",
  "size": 8542720,
  "sha256": "<可执行文件完整小写十六进制摘要>",
  "minClient": "1.0.0",
  "notes": "Cloudy-Sources 1.3.0"
}
```

`stage` 会再次核对大小与摘要，把可执行文件复制为 `<sha256>.exe`、把签名清单复制为 `cloudy-sources-bridge-<版本>-<系统>-<架构>.cloudybridge` 到服务器的 `bridge` 目录。服务器只校验清单自洽和文件摘要后转发，不签名、不执行。

重复暂存时只接受逐字节相同的普通文件。若同名清单或程序已损坏或属于另一批发布，工具保留原文件并报错。请先备份和核对冲突文件；不同版本的程序应使用不同版本号。工具先写完程序，再发布清单，不覆盖并发写入的目标。

服务端每次列出组件和开始传输前都会从磁盘复核签名清单及相应程序。修改、移除或修复文件后无需手工清理缓存。传输期间请勿直接修改文件，客户端仍需用可信发布者身份和程序摘要做最终核验。

## 客户端流程

1. 配对私人云后，在「设置 → 私人云与同步 → 可信桥接组件」点击「获取组件列表」。服务器返回的每个签名清单都在本机用内置公钥验证，未受信或损坏的清单被拒绝并计数提示；不兼容的版本只展示原因，不能安装。
2. 点击安装/更新打开确认框，显示版本、平台架构、协议、大小、完整 SHA-256、签名者指纹与说明。确认后下载并再次核对大小与 SHA-256，写入 `<用户数据目录>\bridge\components\<组件>-<版本>-<系统>-<架构>.exe`，保留上一版文件用于回滚。下载取消、断网、校验失败或写入失败时，已安装的可用版本与设置保持不变；不允许降级，同版本不同摘要拒绝。
3. 安装后不会自动运行。点击「启动…」并在确认框中核对路径与完整 SHA-256 后，才由本程序按需启动；启动参数由客户端固定生成（监听地址、样本目录、索引文件、可选 `-lrclib`），不来自音源包或清单。只有「已授权组件按需自动启动」打开且文件摘要与已确认值一致时才会自动启动。
4. 只管理本实例启动的子进程；外部同名实例只显示为「运行中（外部实例）」，停止按钮不会结束它。托管进程异常退出且自动启动已开启时自动重试恢复（最多两次；稳定运行满 1 分钟后重新计次），否则回到未运行状态等待用户操作。
5. 组件更新失败或停用不影响本地文件、直连 HTTP 音源和独立私人曲库；平台授权文件与私人曲库凭据只保存在本机，从不上传到私人云。

## 测试

`go test ./internal/bridgecomponent ./cmd/bridgepack ./internal/privatecloud ./internal/app -run 'Bridge|PackageInfo'`。测试使用临时密钥、回环服务与合成二进制，不启动真实组件执行。
