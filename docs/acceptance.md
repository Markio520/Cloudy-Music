# Windows 隔离验收

> 本文保留当时的测试范围和结果。后续部署、适配进展和未验收项见[进度台账](progress.md)。

在客户端仓库根目录打开 PowerShell。需要已下载本项目和 cloudy-dev 模块依赖的 Go、Node.js，以及包含旧版 cloudy-dev 0.3.0 源码的本地 mcp 目录。路径按本机位置填写。

```powershell
$env:Path = "C:\Program Files\Go\bin;$env:Path"
go test ./internal/app -run '^TestIndependent(NetworkBoundary|CatalogSearch|AutoEffects)$' -count=1
.\scripts\acceptance\run.ps1 -Mcp 'D:\Cloudy\mcp'
```

脚本临时编译 MCP，通过 Go overlay 复用本机 Go 缓存，在新建的隔离配置中关闭动效、设定零音量。它将客户端根目录设为当前仓库，使用隐藏的 isolated 会话，结束时停止实例。无需安装 MCP 或修改旧项目。生成物仅供本地检查，位于 build/acceptance。请勿分发整个目录，其中含构建缓存、临时源码和隔离配置。

## 逐项核对

- 检查 light- 和 dark- 开头的 PNG。sources 应显示空的手动音源和音源包入口，subscribe 应显示空白订阅输入框。脚本不提交订阅地址。
- sync 应显示本地模式和备份入口。未测试真实私人云登录与多设备同步。
- about 应显示独立维护者、原项目、许可证、版本与更新选项。自动安装是自动检查开启后的子项。MCP 使用加一的开发补丁版本号，与正式打包版本有别。
- update 应显示未配置更新提示。仅在没有配置发布服务的开发版本运行本脚本。
- local.png 为静音播放时的主窗口。脚本生成 10 秒、44.1 kHz、16 位双声道无声 WAV，检查播放状态、时长、进度与音量。声音输出质量仍需手动试听。
- 网络边界测试以本机回环服务检查允许的请求路径和凭据隔离。另两项检查无在线音源时的本地检索和音效分析。上述测试不覆盖操作系统层的全部网络流量。

2026-12-16 真机验收时，隐藏窗口开启动效可能让截图停在切换中间帧。关闭动效后再检查静态画面。此流程没有覆盖动效观感、其他显卡、触屏或多显示器。

## 打包版与无界面进程复测

先运行上面的隔离脚本生成测试 WAV。再在仓库根目录运行下列命令。每项都使用临时目录和专用监听，不能用真实曲库替代临时数据。

~~~powershell
go tool mygo build -platform windows/amd64 -o build/review
go build -o build/tools/cloudyd.exe ./cmd/cloudyd
$env:CLOUDY_MUSIC_TEST_EXE = (Resolve-Path 'build/review/windows-amd64/Cloudy Music.exe').Path
$env:CLOUDY_MUSIC_TEST_SERVER = (Resolve-Path 'build/tools/cloudyd.exe').Path
try {
    go test ./scripts/acceptance ./cmd/cloudyd -count=1 -timeout 3m -v
} finally {
    Remove-Item Env:CLOUDY_MUSIC_TEST_EXE,Env:CLOUDY_MUSIC_TEST_SERVER
}
~~~

打包测试三次启动同一个隔离配置。先测本地文件，再用临时密钥签发回环服务包，关闭分发服务后验证设备搜索、重新解析、播放进度和添加收藏，最后重启确认队列和收藏。无界面测试另起服务进程，对配对、同步、管理命令、撤销和备份进行检查。签名更新另见 [隔离升级测试](updates.md)。

## 2026 年 12 月 16 日运行记录

- Go 1.27.5，Windows amd64。gofmt、go vet、MyGo vet 通过。应用包以外的根模块测试通过。独立窗口的音源、更新、模式切换等相关测试运行五次。旧设置工具原先在结构中保留构建上下文，现仅在当前构建期间访问并在返回时释放。
- 应用包执行八分片。第一轮暴露旧托盘标签与已移除赞助墙的测试依赖。第二轮 945 项中三项仍断言旧分享域名，按现有内部路径修正后，三项分别通过五次定向测试及最终独立复核。最终修正后未再整套跑完八分片。具体跳过项依照原测试的环境开关。
- 真实窗口切换两种主题，检查关于、更新提示、音源列表、订阅面板和三种云模式，启动并停止本机服务。截图为开发构建 1.0.1-dev，每种主题七张，另有一张本地播放。未逐帧验收全套动效、玻璃组合、DPI 和多屏。
- 软件安装包已生成，未运行安装向导。隔离签名验签使用临时密钥、测试证书和启动探针，验证失败保护、差分升级、回退完整包、版本与音量设置。交付的 1.0.0 不含生产更新地址或公钥，也未作 Windows Authenticode 签名。
- 云端测试在本机回环完成，未部署公网。双曲库验证收藏和歌单合并、删除冲突、撤销及备份。移动端见 [Android 验证](android.md)。
