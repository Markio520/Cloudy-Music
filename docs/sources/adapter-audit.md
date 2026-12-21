# 音源适配器迁移审查

> 本文保留当时的测试范围和结果。后续部署、适配进展和未验收项见[进度台账](../progress.md)。

2026-12-16，在 Windows 上只读核对旧版 fea60e9。未连接外部曲库。下列名称仅用于标识旧实现，不含地址、密钥、脚本或可直接安装的配置。

## 注册边界

旧版由 `internal/app/custom_source.go` 调用 `WithPublic`。在 `internal/customsource` 下，`registry.go` 将 public 类型的标识与 `public.go` 返回的实例匹配。共 15 项，其中 9 个 LX 子源默认启用。另有 8 个配置型工厂。导出的 JSON 只记录选择与配置，运行仍依赖已编译的工厂和方法。

新库 `internal/customsource/registry.go` 只保留 http 和 mapped。前者使用约定的搜索和解析 JSON，后者允许声明字段路径与请求参数。旧配置仅这两类有对应工厂，仍须通过配置校验。手动映射可引用本机凭据，签名包 v1 不接受 Bearer 映射。包内来源须默认停用，由用户启用。签名只验证包内容和签名者，授权范围须另行确认。

## 15 个内置实例均未迁移

以下源码名均相对旧库 `internal/customsource`。第三方目录、地址和配套的专用测试均无需随客户端分发。

| 旧实例 | 依赖及迁移判断 |
| --- | --- |
| Audius | `public_audius.go` 分别核验播放与下载权限、媒体签名链接及重定向。普通字段映射无法代替权限判断。 |
| Funkwhale（3 个实例） | `public_funkwhale.go` 共享逻辑，逐实例限定来源，检查可播放状态、许可、署名及跳转。获授权且自行保持上述约束的单一服务可另评估映射。 |
| Commons | `public_commons.go` 联合搜索、文件元数据、许可与署名检查，另有 `commons_windows.go` 通过 Windows 注册表读取代理。涉及多来源和平台依赖。 |
| LX 聚合（默认关闭） | `public_lxmusic.go` 依赖多服务路由、请求认证、匹配去重、备选解析与媒体校验。无法通过单来源映射复现。 |
| GD | 曲目、图片标识与解析响应需要不同转换。 |
| oiapi 网易云 | 解析需在响应列表中重新匹配曲目。 |
| oiapi 酷我 | 依赖曲目转换和音质选择。 |
| 酷我直连 | 搜索自定义文本结构，解析又依赖另一提供方。 |
| 咪咕 | 解析时重新查找记录并选择可用音质。 |
| 网易云直连 | 专用搜索结果转换、媒体地址解析和有效性检查。 |
| 小尘 bdyy | 专用曲目转换与二次解析。 |
| QQ 音乐 | 专用请求签名与凭据依赖。 |
| 酷狗 | 依赖设备状态、注册及请求签名。 |

末九项的入口在 `public_lxmusic_providers.go`，末两项还依赖 `public_lxmusic_qq_kugou.go`。歌词另见 `public_lxmusic_lyrics.go`。这些逻辑没有作为包导入，也未验证任何 LX 脚本。若将来有明确授权，优先采用来源方提供的标准接口。需要执行代码的扩展应先完成隔离和权限设计。

## 另六种配置工厂未迁移

| 类型 | 对应依赖与限制 |
| --- | --- |
| lxserver | `adapter_lx_meting.go` 依赖多个专用搜索器、可选令牌和音质路由。仅配置解析服务不足以完成搜索。 |
| meting | 同文件，多平台搜索、令牌与多种响应结构。若自有服务直接提供统一的搜索和解析结果，可单独配置 http。 |
| navidrome | `mapped_private.go` 依赖 Subsonic 认证、专用响应结构和流式请求。 |
| jellyfin | 同文件，使用用户上下文及专用鉴权头。 |
| webdav | 同文件，依赖目录枚举、XML、路径校验和认证。 |
| openlist | 同文件，需鉴权、列目录、解析文件地址和检查来源。 |

后四项涉及个人服务和账户。没有读取用户配置或迁入私人实现。若另行开发，应在客户端仓库外进行，凭据留在设备，分发服务不代理音乐请求。

## 可复现验收

在新库根目录用 Go 1.27.5 执行以下命令，三项测试各通过 5 次，两个包的 vet 通过。

~~~powershell
go test ./internal/player ./internal/sourcepack -run '^(TestSourcePackPlaybackWithoutDistributor|TestCheckFullSource|TestDirectAfterRestart)$' -count=5 -v
go vet ./internal/player ./internal/sourcepack
~~~

- `internal/player/sourcepack_playback_test.go` 用仓库的 wavFile 生成 1 kHz 双声道测试音。启动两个独立的回环 HTTP 服务，生成临时 Ed25519 密钥，签名、下载、安装并启用包。关闭分发服务，确认刷新失败后，从临时目录重新加载并创建来源管理器。搜索取得一首歌和同步歌词，CheckFullSource 经解析服务取得 WAV，检查传输并解码至 EOF。实测输出为 `Tone · WAV 16 bit / 48000 Hz · 1000 ms`。
- `TestDirectAfterRestart` 补充检查封面和媒体请求。原有 `TestCheckFullSource` 用完整与截断 FLAC 证明仅能打开文件不足以通过完整解码。
- 此处重建了存储与管理器，未重启桌面进程。曲库服务仍可达，只关闭包分发服务。测试未打开声卡，未验证扬声器、本机界面、真实账户、外部曲库或 Android。
