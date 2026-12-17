# Cloudy Music 开发交接 · 2026-12-17

从 `main` 开始开发。第二轮返修和复审修复均已纳入主线，代码基线为 `f75cc82`。旧分支的提交可按下表追溯。历史任务单中的分支名和失败预期只用于复现当时的问题。当前版本尚未发布或部署。

## Windows 新电脑

准备可访问 Markio520 私有仓库的 Git、PowerShell 7.2 以上及 Go 1.27.3 以上。在空的父目录完整克隆，保留历史供验收脚本核对提交。已有仓库时，先确认工作区干净，执行 `git fetch origin --prune`、`git switch main`、`git pull --ff-only`，再从下方的状态检查开始。

~~~powershell
git clone --branch main https://github.com/Markio520/Cloudy-Music.git
Set-Location -LiteralPath Cloudy-Music
git status --short --branch
git log -6 --oneline
$env:GOWORK='off'
go version
go mod download
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Inspect
pwsh -NoProfile -File scripts/review/verify.ps1 -Count 1
~~~

首次下载依赖需要网络。探针使用临时目录、虚构数据和本机回环。最后一条命令应退出 0，三组分别通过 5、10、13 项，共 28 项，无跳过。日志位于 `build/ds-round2-final/probes`。新电脑没有旧打包文件，Inspect 可跳过本地历史文件的哈希核验。

## 接下来的工作

1. 独立复核 `f75cc82`。按[验收矩阵](TESTS.md)检查旧库迁移、两台设备的离线编辑、丢响应后重试、跨源封面恢复及备份脱敏。上一轮追加的 13 项独立探针已整理到 [scripts/review/review](../../scripts/review/review)，与原有 15 项一起由 [scripts/review/verify.ps1](../../scripts/review/verify.ps1) 统一运行（28 项，`-Count 5` 为 140/140）。
2. 复核通过后，按[实施计划 B](ROADMAP.md)拆除旧平台依赖。当前有 91 个非测试 Go 文件直接导入旧包，其中 app 84、player 5、download 1、together 1。先区分共享模型和平台调用，逐组迁移播放、下载并验证本地播放、歌词、收藏和队列恢复。
3. 随后按[统一架构](../unified-architecture.md)完善播放和音源验证、签名音源包独立更新、受控脚本兼容和私人云同步。Windows 界面与升级验收通过后再评估发布。Android 暂时保留现状。

## 仅 Desktop 验收额外需要

安装 Node.js，准备旧项目 Cloudy 的 cloudy-dev 0.3.0 模块。已有兼容的 mcp 目录可直接传 `-Mcp`。否则从 Cloudy-Music 根目录执行以下命令，仅在没有同名目录时创建独立的稀疏检出。所用模块的 Git 树为 `c0df1a702c6d2b8fc95f8118da3e00a903dafaee`，仅供本地隔离验收。避免将旧项目源码复制到播放器中。

~~~powershell
git clone --filter=blob:none --sparse --no-checkout https://github.com/Markio520/Cloudy.git ../Cloudy
git -C ../Cloudy sparse-checkout set mcp
git -C ../Cloudy switch --detach f18d55ac087dd332e8893ec3def09dec1384b40a
git -C ../Cloudy rev-parse HEAD:mcp
go -C ../Cloudy/mcp mod download
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Desktop -Mcp ../Cloudy/mcp
~~~

默认会查找同级 Cloudy/mcp。其他模式和独立复现脚本不需要旧仓库。详细说明见 [桌面验收](../acceptance.md) 和 [验收矩阵](TESTS.md)。

## 提交和记录索引

| 里程碑 | 提交 | 对应记录 |
| --- | --- | --- |
| 初始基线 | f344ed1 | 说明和许可证 |
| 独立客户端 | b971e54 | [统一架构](../unified-architecture.md) · [完整实施计划](ROADMAP.md) |
| 第一轮 | de959d5 | [DS 报告](round1/ds/REVIEW.md) · [独立审查](round1/REVIEW.md) · [失败用例](round1/evidence/probes.txt) |
| 第二轮 | d5863ce | [DS 报告](round2/ds/REVIEW.md) · [独立复审](round2/REVIEW.md) · [失败用例](round2/evidence/edges.txt) |
| 换机交接 | e20c2ca | [第二轮返修任务单](DS-ROUND-2B.md) |
| 第二轮返修 | b4fb99f | 歌单与收藏同步、旧库兼容、跨源封面 |
| 复审修复 | f75cc82 | 历史回放、同键冲突、路径保护、备份脱敏与播放封面 |

历史报告保留原机路径和当时的使用说明。当前操作以本页为准。两轮 DS 交付记录在各自的 ds 目录，独立测试摘要在 evidence 目录，三组独立测试集在 [scripts/review](../../scripts/review)。旧版 overlay 包含旧机器绝对路径，现在每次按克隆目录重新生成。原始二进制、截图、完整构建目录、私人音源包、用户数据库、登录信息和私钥均不随本次交接上传。
