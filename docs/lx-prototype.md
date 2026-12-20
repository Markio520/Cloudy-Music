# LX 脚本兼容范围与隔离验收

## Windows x64 候选版

首次使用时点「导入音源」，可直接选择本地 .js 文件或「LX 脚本链接」。确认后默认停用。核对来源后，在音源行右侧打开开关。若手动音源总开关已暂停，还需明确恢复总开关。

在设置的「音源管理 → 接口与脚本 → LX 脚本」中选择「导入脚本…」或「脚本链接…」，也可以拖入单个 .js 文件。脚本链接仅接受无凭据、无参数、不重定向的公网 HTTPS 直链。预览时仅解析开头的注释与摘要，不执行脚本。来源名可由 `@name` 提供，唯一许可地址可用 `@cloudy-origin https://music.example` 声明。未声明地址时需要自己填写。请核对发布者、摘要和授权范围，确认后默认停用。

从 HTTPS 导入时可选择「订阅更新提醒」。启用后每天检查一次，失败会退避。检查只下载和比较内容，更新前核对新旧摘要和许可地址。确认后由隔离进程验证初始化，再替换已保存版本。也可手动选择更新文件。更新保留启停状态，失败继续使用旧版。回退到上一版本后暂停自动检查。脚本来源范围变化时请重新导入并审核。

启用时请展开「全部音源」。每个脚本的身份由内容和许可地址决定。同一脚本改名仍保留身份；替换脚本须重新确认权限，新内容可能需要重新匹配歌单。脚本可能向许可地址发送关键词和曲目标识，切勿导入含凭据或来源不明的脚本。脚本正文只保存在本机音源配置，不随 JSON 导出、签名包或个人配置恢复分发。单个脚本最多 256 KiB，整个手动配置编码后上限 1 MiB。

| 能力 | 当前 Windows 播放器行为 |
|---|---|
| 初始化 | 内置 Goja，无需 Node.js。提供 lx、window.lx、EVENT_NAMES、on(request)、send(inited)。初始化不允许联网 |
| 目录 | 选择第一个同时声明 search 和 musicUrl 的目录，所有动作固定到同一目录。只支持解析的单独脚本不能作为可搜索来源 |
| 搜索 | search 接收 info.keyword，返回含 id 或 key、title 或 name、artist 或 artists 的数组。支持 durationMs、codec、bitrate、同源 coverUrl 和歌词。过滤标记为 preview 的结果 |
| 播放 | musicUrl 接收 info.musicInfo.id、info.type。返回同源 URL 或含 url 的结果。支持 wav、flac、flac24bit 及允许有损时的 320k、192k、128k 请求，实际解码仍受播放器音质规则约束。脚本没有下载授权 |
| 其他 | lyric 返回文本或含 lyric 的对象，pic 返回同源地址。lx.request 支持 GET 回调、JSON 或普通文本和队列内取消。脚本层不允许自定义请求头、外部代码加载和任意系统 API |
| 暂未支持 | 真实发行版全部扩展、任意跨域 CDN、登录凭据、脚本静默升级、脚本包升级及任意 Node.js 模块。移动样本只做独立协议验证 |

每次调用使用当前播放器自身的独立辅助进程，Windows Job Object 在进程创建时绑定。最多一个进程、96 MiB 提交、4 秒进程用户态 CPU 和 8 秒墙钟，JS 引擎另有 2 秒执行预算。进程继承空环境、限定管道和独立临时目录。Job Object 负责进程和资源限制，脚本系统能力由 Goja 暴露面控制。脚本不直接收发网络，父进程最多代理 8 次同源 GET，每次响应最多 1 MiB。音频与封面用独立的同源传输策略。公网地址使用 HTTPS，显式本机数字回环 HTTP 地址的端口须至少 1024。不要向脚本授权本机敏感服务。

### 自建曲库示例

[下载或查看自建曲库示例](../scripts/lxprobe/authorized-library.js)。该脚本没有默认域名，需配合自己的同源曲库服务。GET /search?q=关键词 返回曲目数组，GET /resolve?id=曲目标识 返回同源媒体 URL 和音频信息。示例使用 WAV 或 FLAC，不依赖账号和密钥。下列打包测试用同一份脚本读取临时曲库。

### 复测

```powershell
go test ./internal/lxhost ./internal/lxworker -count=1
go test ./internal/app -run '^TestLXImport' -count=1
$env:CLOUDY_TEST_LX_PLAYER = (Resolve-Path 'build/windows-candidate/Player/Cloudy Music.exe').Path
go test ./scripts/acceptance -run '^TestPackagedLX$' -v -count=1
```

测试使用自制脚本、合成 WAV、回环服务与临时静音配置。打包测试将 PATH 指向空目录，验证故障脚本不妨碍其他来源，分别核对中文搜索、首帧观测、完整解码和自然结束。结果不代表第三方目录的授权状态和覆盖率。

## 早期 Node 实验（仅保留历史对照）

仅运行仓库内自写的桌面与移动样本。这套旧实验不参与桌面程序分发。实验不接受输入脚本、路径、账号或订阅。用 Node 24 运行 `node --test scripts/lxprobe/host.test.mjs`。

| 能力 | 桌面样本 | 移动样本 |
| --- | --- | --- |
| lx.env、EVENT_NAMES、on、send(inited) | desktop | mobile |
| request 回调与取消 | GET、JSON | GET、JSON |
| musicUrl 与质量选择 | 128k、flac | 320k |
| lyric、pic | 歌词文本和同源封面 | 未声明，拒绝调用 |
| search | 实验扩展，仅配套样本 | 未声明，不作为搜索目录 |

宿主只接受预定义动作，在独立进程中启动内置样本，用父进程代理唯一获准的回环端口。拒绝额外目标、凭据、重定向、大响应和超额并发，关闭文件写入、其他文件读取、子进程、原生扩展和动态代码生成。子进程仅继承空环境，设置 V8 堆限制和外部终止时限。

Node 权限模式无法证明禁止所有直接套接字，也不能保证进程总内存上限。尚缺操作系统级网络、内存和异常退出隔离的完整验证。不能向该原型添加外部代码。尚未验证真实 LX 发行版、签名脚本、加密工具、更新事件或其他厂商的接口。搜索是自定义动作，不能假设 LX 脚本都能检索。
