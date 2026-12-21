# Cloudy Music

基于 Cloudy / Cloudy Independent（Markio520/Cloudy，fea60e9）独立维护的本地音乐播放器。保留原作和各贡献者版权，沿用 GNU AGPL 第三版，见 LICENSE。Markio520 于 2026 年 12 月修改了客户端身份、音源管理与更新机制。本仓库不分发音源。

## Windows 本地验收

新安装不带在线音源。可直接添加本机 WAV 或 FLAC 文件。设置中的「音源管理」支持手动添加 HTTP 接口、导入兼容 JSON 或核对签名后安装声明式音源包。Windows x64 候选版还可以[导入受限 LX 脚本](docs/sources/lx-prototype.md)。脚本和音源包默认停用。软件更新、音源包更新和私人云分别控制。

- [文档总导航](docs/README.md) · [用户指南与验收记录](docs/testing/acceptance.md)
- [最终产品形态](docs/product-scope.md) · [开发总计划](docs/ROADMAP.md) · [当前进度与验收记录](docs/progress.md)
- [项目目录规范](docs/architecture/directory-standard.md) · [桌面优先与共享核心架构](docs/architecture/desktop-first.md)
- [私人云、设备配对和备份](docs/server/private-cloud.md)
- [音源包格式和签发工具](docs/sources/sourcepack.md)
- [可信桥接组件分发](docs/sources/bridge-component.md)
- [迁移旧库副本](docs/desktop/migration.md)
- [签名软件更新](docs/desktop/updates.md)
- [开发交接与测试环境](docs/handoff/README.md) · [Android 验证](docs/mobile/android.md)
- [来源和许可](docs/credits.md) · [适配器审查](docs/sources/adapter-audit.md)

使用 Go 1.27.5，在本仓库根目录执行。内嵌服务默认为关闭，常规构建不内置更新渠道。

~~~powershell
go vet ./internal/... ./cmd/... ./scripts/...
go tool mygo vet .
go test ./cmd/... ./scripts/... ./internal/customsource ./internal/sourcepack ./internal/privatecloud
go run ./scripts/testshard
go tool mygo build -platform windows/amd64 -o build/review
~~~

客户端默认数据目录为 %APPDATA%\Cloudy Music。安装和启动不会读取旧播放器的曲库或音源配置。使用迁移工具前请先看迁移说明，已有目标曲库不会被覆盖。可从播放器打开或导出[独立 Cloudy Server](docs/server/private-cloud.md)。后台命令在 cmd/cloudyd，移动端在 mobile 独立模块。GitHub 的 Test 仅允许手动运行。
