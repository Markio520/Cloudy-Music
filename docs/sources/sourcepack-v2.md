# 声明式音源包 v2

[旧协议](sourcepack.md)的 v1 HTTP、mapped、签名输入、大小限制和订阅规则继续适用。v2 不执行代码，不接收凭据或私人曲库适配器。旧客户端拒绝 v2。私人云仍分发签名原件，客户端分别验签和授权。

## 制作和身份

以下清单可以直接用原来的 sourcepack sign 和 verify 命令测试。外层保持 v1 三字段和 1 MiB 限额。签名输入为 ASCII cloudymusic.source.v2、一个零字节和清单的 Go json.Marshal 紧凑字节。字段顺序见 ManifestV2、Child 和 SourceConfig。禁止未知字段。

~~~json
{
  "format":2, "id":"demo", "version":"2.0.0", "minClient":"1.0.0",
  "sources":[
    {"id":"main","origin":"http://127.0.0.1:8080","permissions":["network","search","resolve","check","lyrics","cover","download"],"codecs":["FLAC","WAV"],
     "source":{"name":"主曲库","type":"http","endpoint":"http://127.0.0.1:8080/resolve","timeoutMs":5000}},
    {"id":"extra","origin":"http://127.0.0.1:8081","permissions":["network","search","resolve"],"codecs":["WAV"],
     "source":{"name":"第二曲库","type":"http","endpoint":"http://127.0.0.1:8081/resolve"}}
  ]
}
~~~

- minClient 至可选的 maxClient（含两端）遵循 v1 三段版本号。每包 1 至 32 个子源，各自遵循 v1 同源、禁重定向和超时规则。子源 ID 遵循包 ID 规则且包内唯一。运行时按 pack- 加包 ID 与子源 ID（以点分隔）定位，版本、显示名、URL 和顺序不参与。保留 legacy 给 v1 迁移，使用原适配器和原解析地址生成旧 ID，升级时不可更换该地址或类型。
- 音源包只是声明式来源描述，不能携带程序路径、命令、参数或桥接组件版本；本机桥接组件由独立的可信组件分发路径管理，见 [可信桥接组件分发](bridge-component.md)。
- network 必选，search、resolve、check 分别控制搜索、解析和连接测试。lyrics、cover 允许搜索返回内联歌词及同源封面。download 需要同时支持搜索和解析，并在目录及资源均授权后才允许下载。mapped 只能声明字段映射可提供的能力。codecs 非空，仅声明 FLAC、WAV、MP3、AAC 的支持范围，供展示，实际质量和格式以播放器检测为准。
- 首装逐项审查权限并核对完整指纹。初始停用，更新保留已有子源设置和用户排序，新子源保持停用。新增子源、来源主机变化及新增操作须核对差异并明确同意，拒绝保留原包。v1 按原规则拒绝换主机。同一 ID 不允许换钥或换订阅，禁止降级、同版换包和 v2 降为 v1。回滚保留最高签名版本。
- 每个订阅可独立开启自动检查，默认关闭。上次成功时间写入本机存储。每 24 小时检查，失败后从 15 分钟开始指数退避，最长 24 小时。后台检查不跨越用户回滚。暂停授权或卸载取消在途任务。权限变化等待用户处理，关闭客户端后可重新检查。
