# 手动连接私人音乐库

只连接自己获准使用的服务。客户端没有预填地址，也不会为这些协议订阅音源包。连接直接从本机发往指定服务。私人云同步设置无需改动。

## 配置

可在「音源管理」→「私人曲库」→「选择协议」填写名称和服务地址，按第 2 步配置本机凭据，再启用该来源。也可批量导入。

1. 将下方第一个 JSON 保存为 UTF-8 文件，保留需要的条目，将示例域名和路径换成真实服务地址。WebDAV 填音乐目录，其余填服务根地址，支持反向代理路径前缀。只接受 HTTPS 或回环 HTTP。不要写账号、查询串、片段、额外接口或映射。不要把配置文件发给他人，导出会保留服务地址和目录。
2. 通过本机可信启动器为 Cloudy Music 进程注入环境变量 `CLOUDY_MUSIC_SOURCE_CREDENTIALS`，值是第二个 JSON 数组。仅在本机替换占位符。已有 mapped 凭据时保留原数组条目。类型和地址须逐字匹配，含末尾斜线，不设 searchEndpoint。单个地址使用一个账号。环境变量为明文，进程及其子进程可能读取。避免写进命令历史、全局环境、共享目录或截图。更换凭据后退出并重新启动程序。
3. 在首次使用页点击「导入音源」，或在设置的音源管理页点击「导入…」。选择「选择本地文件」并打开第一个文件。新条目默认停用。展开「全部音源」，检查地址，使用「测试连接」，再手动打开所需来源和手动音源总开关。测试连接会访问指定服务。源名称可改，改变类型或地址会改变来源标识。

```json
{
  "version": 1,
  "enabled": false,
  "sources": [
    {"name":"家庭目录","type":"webdav","endpoint":"https://dav.example.invalid/music/","enabled":false},
    {"name":"家庭音乐","type":"navidrome","endpoint":"https://songs.example.invalid","enabled":false},
    {"name":"媒体库","type":"jellyfin","endpoint":"https://media.example.invalid","enabled":false},
    {"name":"文件库","type":"openlist","endpoint":"https://files.example.invalid","enabled":false}
  ]
}
```

以下为设备凭据示意，仅供本机启动器使用，不导入应用或写入音源包。

```json
[
  {"type":"webdav","endpoint":"https://dav.example.invalid/music/","username":"USER","password":"APP_PASSWORD"},
  {"type":"navidrome","endpoint":"https://songs.example.invalid","username":"USER","password":"PASSWORD"},
  {"type":"jellyfin","endpoint":"https://media.example.invalid","token":"USER_ACCESS_TOKEN"},
  {"type":"openlist","endpoint":"https://files.example.invalid","token":"API_TOKEN","root":"/Music"}
]
```

## 协议与权限

| 类型 | 连接和搜索 | 读取原文件 | 下载 |
| --- | --- | --- | --- |
| WebDAV | Basic，PROPFIND Depth 1 逐目录读取 207 多状态，按文件名搜索。标准没有页码参数 | 只接受同源目录内直接子项，以 GET 读取 | 仅播放 |
| Navidrome | Subsonic 1.16.1 的盐和令牌，ping 和 search3，以 songOffset 分页 | stream 指定 format=raw。请保护服务端访问日志，查询中含账号与临时认证参数 | 仅播放 |
| Jellyfin | MediaBrowser 用户令牌，Users/Me 确认身份，Items 按用户和 SearchTerm 搜索，以 StartIndex 分页 | 复查用户单曲详情，再请求 Audio 静态流 | 仅在列表及单曲详情均明确返回 CanDownload=true 时放行。缺字段则禁止 |
| OpenList | Authorization 令牌，POST api/fs/list 从第 1 页枚举，以文件名搜索。root 默认 / | api/fs/get 返回的同源 raw_url，不向媒体地址转发令牌 | 仅播放 |

可读取不代表服务授权下载。三种仅播放协议没有在当前适配中验证逐曲下载许可。所有协议禁止跳转，不跟随第三方直链。支持请求 Range，实际拖动依赖服务端支持及播放器。未接入在线歌词、封面或转码。音频由播放器按内容和质量设置独立检测。

每次搜索最多 200 条。Navidrome 和 Jellyfin 最多请求 4 页，每页请求 50 条。文件型服务广度优先枚举，每次最多 64 次目录或分页请求，单次目录响应上限 4 MiB。子目录无权限、不存在或服务报错时跳过并提示，根目录出错、登录失效或断网仍算失败。OpenList 每页请求 50 条。超大目录建议缩小根路径。WebDAV 和 OpenList 只保留文件路径摘要作为曲目键，重启后重新枚举定位，移动或改名会改变键。含百分号、反斜杠、歧义转义的路径不支持。第三方直链、需要跨域跳转、二次目录密码或自签且不受系统信任的 HTTPS 服务可能无法使用。

## 本机验证

运行 `go test ./internal/customsource ./internal/player ./internal/sourcepack -run "^TestPrivate(ManualConfig|SearchCancel|LibraryPlayback|LibraryPackRejected)$" -count=5 -v`。四种协议分别使用回环模拟、临时账号与合成 WAV 检查搜索、逐目录或分页、身份隔离、取消、权限、过期、截断、重定向、Range 字节、重建管理器、真实首帧和解码到 EOF。签名拒绝用例覆盖 v1 制作入口。未连接真实服务器，未在此测试中操作界面、驱动音频设备或验证自然播放结束。
