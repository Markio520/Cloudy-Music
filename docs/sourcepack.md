# Cloudy Music 声明式音源包 v1

[多子源 v2 和自动更新](sourcepack-v2.md) 与本页 v1 共用制作工具和安装入口。

v1 每个 `.cloudysource` 文件包含一个签名的 HTTP 或 mapped 音源。声明式音源包不接受脚本，不解压文件。Windows 的[独立 LX 导入流程](lx-prototype.md)另行确认权限。只安装自己有权访问且信任的服务。

## 发布者操作

下面的命令从仓库根目录运行。先在仓库外创建仅发布者能读取的目录，保管密钥并限制 Windows ACL。例中的环境变量 `$env:PACK_DIR` 指向该目录。不要将签名种子、订阅地址、带凭据的参数或私人包提交到仓库。密钥只生成一次，后续版本复用同一密钥。

```powershell
go run ./cmd/sourcepack keygen "$env:PACK_DIR/publisher.seed"
```

保存输出的 SHA-256 公钥指纹，使用独立可信渠道告知用户。将以下 UTF-8 JSON 保存到该目录的 `manifest.json`。回环地址仅演示声明格式，使用时需要自行启动授权曲库服务。

```json
{
  "format": 1,
  "id": "demo-library",
  "version": "1.0.0",
  "minClient": "1.0.0",
  "origin": "http://127.0.0.1:8080",
  "permissions": ["network"],
  "source": {
    "name": "示例曲库",
    "type": "http",
    "enabled": false,
    "endpoint": "http://127.0.0.1:8080/resolve",
    "searchEndpoint": "http://127.0.0.1:8080/search"
  }
}
```

```powershell
go run ./cmd/sourcepack sign "$env:PACK_DIR/publisher.seed" "$env:PACK_DIR/manifest.json" "$env:PACK_DIR/demo.cloudysource"
go run ./cmd/sourcepack verify "$env:PACK_DIR/demo.cloudysource"
```

工具拒绝覆盖已有输出。发布新版本时提高版本号、写新文件，验签后仅向获授权用户提供签名包，可手工分发或放在固定 HTTPS 直链。私钥文件是 32 字节的 Ed25519 种子，和软件更新密钥分开保管。

## 安装、订阅和恢复

- 首次安装须从独立渠道核对发布者公钥指纹的全部 64 位小写十六进制字符，并检查来源和网络权限。签名只证明包由对应密钥签发。初次安装默认停用，启用后参与搜索、解析和播放。
- `network` 允许向声明的来源发送搜索词和曲目资料、检查连通性、读取内联歌词、封面和音频。下载还需曲库明确允许。包不支持图标、Bearer 凭据或额外权限。mapped 固定参数与请求头以明文保存在清单中，切勿填写秘密。
- 订阅地址由用户指定，独立于清单。手动刷新使用 GET，限时 15 秒，要求 200，拒绝重定向。自动检查默认关闭，开启后由独立定时器访问分发服务，搜索和播放不依赖分发服务。可用同一签名包为此前的本机安装补上订阅地址。
- 更新保持启停状态并锁定 ID、公钥指纹、来源和已有订阅地址。只接受更高版本，完全相同的最高版本可重复安装。安装失败保留旧包。回滚可切回上次使用的版本，保留最高版本记录，重新刷新可恢复完全一致的最高版本或升级至更新版本。
- 配置根目录的 `sourcepacks.json` 存放签名包、上一个版本、启停状态和订阅，合计上限 32 MiB。写入前同步同目录临时文件，再重命名替换。该文件含私人地址，须保护本机配置目录且避免多个进程同时修改。卸载移除该包的信任记录、订阅和回滚副本，重新安装要重新核对指纹。

## 协议细节

- ID 匹配 `^[a-z][a-z0-9-]{0,62}$`，不用于生成文件名。版本为三段无前导零的十进制数，每段最多九位。当前客户端版本 1.0.0。格式版本固定为 1。
- 订阅和接口仅接受 HTTPS 或本机回环 HTTP，主机名使用 ASCII，禁止 URL 凭据、查询、片段、越界路径。来源由协议、主机及显式端口组成，不能带尾斜线。解析、搜索、健康检查、封面和音频必须同源。搜索默认使用同源的 `/search`。
- `source` 遵循 `internal/customsource.SourceConfig`。映射只允许 `mapping.search` 和 `mapping.resolve` 中的声明式字段，详见 `internal/customsource/mapped.go`。未知字段拒绝。
- 外层为 Go `encoding/json.Marshal` 紧凑编码的 JSON 对象，按顺序包含 `payload`、`publicKey`、`signature` 三个标准带填充 Base64 字符串。清单使用 `Manifest` 结构的同一编码。签名输入依次拼接 ASCII 字符串 `cloudymusic.source.v1`、单个零字节和解码后的清单原始字节。公钥 32 字节，Ed25519 签名 64 字节，指纹对公钥原始字节计算 SHA-256。整个文件最多 1 MiB。

## 本机验证

执行 `go test -v ./internal/sourcepack ./cmd/sourcepack`。双服务测试关闭分发端、使刷新失败、从磁盘重新加载后，验证直连曲库返回的搜索、歌词、封面和音频字节。该测试使用占位媒体字节，不检验音频解码和听感。其余测试覆盖错误签名、换钥、换源、换包、回滚、降级、路径、权限、大小、重定向和发布工具。测试密钥只在内存或测试临时目录中生成。
