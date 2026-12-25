# Cloudy Music 签名更新

普通构建没有更新地址或公钥。启用独立渠道需要发布者重新构建，已有的无渠道安装需先手动安装一次带渠道的版本。此后将程序装在用户可写目录，更新器会验证并替换文件，重启后生效。软件密钥与音源包密钥分别管理。

## Windows 随包服务端

签名构建从源码生成三个 Windows 服务端程序和配套说明、许可、校验清单，随播放器一起进入签名归档和差分。独立导出的副本需另行更新。未配置更新渠道的本地体验包不会接收在线更新。

升级前停止随包后台并关闭管理窗口，将数据和备份放在安装树以外。应用内更新会检查已有 Server 目录的六个文件及内容，拒绝额外文件、校验错误和检测到的占用。纯播放器安装在更新前创建空目录以供更新器回退。意外退出后，原有空目录可继续用于重试。正在打开或导出随包服务端时暂停安装，操作完成后可重试。请勿在下载和替换过程中向安装目录写入文件或另行启动服务。这项预检仅在运行含有该保护的客户端时生效，旧版和安装向导仍需手动核对。断电前后的恢复需单独验证。

## Windows amd64

在仓库根目录运行。仅第一次用 `go tool mygo keygen -o $KeyDir` 生成 Ed25519 密钥对，$KeyDir 指向仓库外受保护的目录。妥善离线备份私钥，此后沿用同一对密钥。$Output 指向父目录已存在的新目录。

正式渠道预留给 `Markio520/Cloudy-Music` 公开后的 GitHub Releases。仓库仍为私有时，匿名客户端不能读取私有资源。不要把 GitHub 令牌写进客户端。以下命令仅构建，不创建发布、不改变仓库可见性。

```powershell
$env:MYGO_UPDATER_PRIVATE_KEY = (Get-Content -Raw (Join-Path $KeyDir 'mygo-update.key')).Trim()
try {
    go run ./scripts/signedupdate -github -pub (Join-Path $KeyDir 'mygo-update.pub') -out $Output
    if ($LASTEXITCODE) { throw '签名构建失败，勿发布' }
} finally {
    Remove-Item Env:MYGO_UPDATER_PRIVATE_KEY
}
```

如需自托管，将 `-github` 替换成 `-url $Channel`，其中 $Channel 是无凭据、查询参数和片段的 HTTPS 发布目录。两种渠道互斥。先提交根目录 mygo.json 的版本变更并核对 git show HEAD:mygo.json。工具从同一份 HEAD 归档读取版本、源码、许可和资源，忽略未提交的修改（包括暂存区），在临时副本中写入渠道和公钥，用锁定的 MyGo 构建。

### 增量发布

1. 修改版本号，沿用原签名密钥。默认 `-deltas 3` 尝试从最近三个已发布版本分别生成直达新版的签名补丁。构建机会拉取先前清单和归档，并校验归档签名。首发、离线测试可显式用 `-deltas 0` 跳过历史查询。
2. 检查 `windows-amd64/update-windows-amd64.json` 的版本、归档地址、`deltas` 中的来源版本、大小和文件名，并核对 SHA256SUMS。没有历史、历史下载失败或补丁不比完整包小时，MyGo 可只生成完整包。构建成功不代表一定生成了补丁。
3. 获得发布授权后，按 `v<版本号>` 创建 GitHub Release 草稿，将安装程序、版本化 `.tar.gz`、所有 `.delta` 文件和 `update-windows-amd64.json` 作为独立附件一起发布。不要改名。客户端通过 [latest 下载入口](https://docs.github.com/en/repositories/releasing-projects-on-github/linking-to-releases)读取清单，按版本标签下载具体文件。保留旧版本附件供后续构建使用。自托管时先放置所有归档与补丁，最后更新清单。
4. 客户端优先下载匹配当前版本的单个补丁，校验签名，复用本机未改动资源并在临时目录合成新文件，逐个校验后再替换。无匹配补丁、基线文件改变或补丁损坏时回退到已签名完整包。完整包也损坏时不安装。更新内容在重启后生效。

软件更新不携带用户音源包、个人数据库或私有订阅配置。每个扩展的版本、签名与更新来源独立管理。

MyGo 对归档的 SHA-256 摘要验 Ed25519 签名。清单本身及其版本、说明和 URL 依赖发布站与 TLS，站点失守时不能保证防止重放旧签名包。保持目录和跳转目标受控，独立保护发布权限。更新签名不包含 Windows Authenticode，首次安装程序需要另行确认来源。安装后若发现功能回归，用更高版本号重新签发修复版。

## 隔离验证

```powershell
$env:CLOUDY_UPGRADE_TEST = '1'
try {
    go test ./scripts/signedupdate -count=1 -v -timeout=10m
} finally {
    Remove-Item Env:CLOUDY_UPGRADE_TEST
}
```

测试在内存中生成临时密钥，按顺序构建 1.0.0 与 1.0.1。构建器从本机回环 HTTP 读取旧签名归档。测试客户端只通过回环 HTTPS 拉取更新，使用进程内测试证书和隔离配置。测试分别验证两个包同时损坏时原 exe 不变、正常升级只请求一次补丁、补丁损坏后从完整包恢复，检查升级后 exe 摘要、版本和音量设置。日志分别统计两种升级文件的字节数，不计清单与传输开销。此测试不访问 GitHub，不验证 UI、自动重启按钮、安装向导、断电恢复或全部用户数据。

## Android 预留协议

未来与 Windows 共用 GitHub Release，另发 Android 清单、已签名完整 APK 和差分附件。差分条目需包含旧版 versionCode、旧 APK 摘要、ABI、补丁算法、下载地址、大小和补丁摘要。先针对单 APK 安装验证。仅对匹配的原始安装文件应用差分，在临时目录重建完整的已签名 APK。校验结果后再交给系统安装器。分包安装、原文件不可读、基线不匹配或重建校验失败时改用完整 APK。设备存储不足时先提示清理空间。

另设独立的 HTTPS 清单与密钥。拟使用 schemaVersion、applicationId、versionCode、versionName、minSdk、abi、url、size、sha256、signingCertSha256 字段，对原始清单字节附加独立 Ed25519 签名。先验清单与版本递增，再检查设备兼容性、APK 大小、摘要、包名和签名证书，交由系统安装器确认，取消时保留现有版本。客户端已实现清单检查和完整包的下载、校验、安装，差分合成尚未实现。

### Android 清单格式（客户端已按此解析）

清单文件名 `update-android.json`，签名文件 `update-android.json.sig`，作为同一个 GitHub Release 的附件发布；客户端读取 `https://github.com/Markio520/Cloudy-Music/releases/latest/download/` 下的这两个文件。`.sig` 内容是对清单原始字节做 Ed25519 签名得到的 64 字节，按标准 Base64 写成一行。

```json
{
  "schemaVersion": 1,
  "applicationId": "com.markio520.cloudymusic",
  "versionCode": 2,
  "versionName": "1.0.1",
  "minSdk": 28,
  "abi": "arm64-v8a",
  "url": "https://github.com/Markio520/Cloudy-Music/releases/download/v1.0.1/cloudy-music-1.0.1.apk",
  "size": 40474214,
  "sha256": "<64 位十六进制>",
  "signingCertSha256": "<64 位十六进制>",
  "notes": ["播放页新增换场景动效", "设置页精简"],
  "deltas": [
    {
      "fromVersionCode": 1,
      "fromApkSha256": "<旧 APK 的 64 位十六进制>",
      "algorithm": "bsdiff",
      "url": "https://github.com/Markio520/Cloudy-Music/releases/download/v1.0.1/cloudy-music-1-to-2.bsdiff",
      "size": 2516582,
      "sha256": "<补丁的 64 位十六进制>"
    }
  ]
}
```

- 地址必须是 HTTPS；摘要为 SHA-256 十六进制（大小写均可，证书摘要可带冒号）；`abi` 为 `universal` 或具体 ABI；`notes` 可为字符串数组或多行字符串。
- 只按 `versionCode` 判断新旧；`applicationId` 不符时视为检查失败；`minSdk`、`abi` 不满足时视为已是最新。
- 差分条目客户端会解析，但目前一律下载完整包。以后差分只在 `fromVersionCode` 与 `fromApkSha256` 都和本机基础 APK 一致、算法受支持且小于完整包时使用；分包安装或读不到 APK 时只用完整包。
- 公钥通过 `CLOUDY_UPDATE_PUBLIC_KEY`（32 字节公钥的 Base64，环境变量或 `mobile/android/release.properties`）写入 `BuildConfig.UPDATE_PUBLIC_KEY`。未配置公钥时清单视为未验证：仍显示「发现新版本」和说明，按钮为「前往下载」，只打开 GitHub Release 页面，说明不并入更新日志。配置公钥后签名缺失或无效即判为检查失败。
- 用户点按时请求一次，同意协议前不联网，没有后台轮询。已验证的更新点「立即更新」后下载完整包，依次核对大小、SHA-256、包名、版本和签名证书，全部一致才交给系统安装器；任何一项不符都会删掉安装包并说明原因。
- 正式包只含 arm64，清单 `abi` 写 `arm64-v8a`。
