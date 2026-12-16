# Cloudy Music 换机交接 · 2026-12-16

**当前停在第二轮复审，下一步是 [第二轮返修任务单](DS-ROUND-2B.md)。** 交接分支 `codex/handoff-round2b` 包含全部开发历史、审查记录和可重复运行的测试。默认分支 `main` 只保留初始化提交。不要从 main 开始返修。未合并、未发布、未部署。

## Windows 新电脑

准备可访问 Markio520 私有仓库的 Git、PowerShell 7.2 以上及 Go 1.27.3 以上，上一台电脑用 Go 1.27.5。在空的父目录运行，保留完整历史供验收脚本核对提交。已克隆时在干净的工作区执行 `git fetch origin` 和 `git switch codex/handoff-round2b` 即可。

~~~powershell
git clone --branch codex/handoff-round2b https://github.com/Markio520/Cloudy-Music.git
Set-Location -LiteralPath Cloudy-Music
git status --short --branch
git log -6 --oneline
$env:GOWORK='off'
go version
go mod download
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Inspect
pwsh -NoProfile -File scripts/review/verify.ps1 -Count 1
~~~

首次下载依赖需要网络。应用测试只用临时目录、虚构数据和本机回环。最后一条在交接版本预期**退出 1**，原组通过 5 项，新增组失败 10 项。查看 `build/ds-round2b/probes` 下刚生成的日志，对照 [原始失败证据](round2/evidence/edges.txt)。编译报错和测试跳过不算复现。新电脑没有旧打包文件，Inspect 可跳过本地历史文件的哈希核验。

### 可直接交给 DS 的指令

> 先读 docs/handoff/README.md 和 docs/handoff/DS-ROUND-2B.md。以当前交接分支为基础创建 codex/ds-fix-round2b，完成任务单的五组修复与测试。允许多开中等推理强度子代理，按文件分工。保留两轮审查证据和外部测试，用中文分组提交。完成后交付证据等待 Codex 复审。不要合并、推送、发布、部署或开始第三轮。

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

| 里程碑 | 保留分支 | 提交 | 对应记录 |
| --- | --- | --- | --- |
| 初始基线 | main | f344ed1 | 说明和许可证 |
| 独立客户端 | codex/clean-client | b971e54 | [统一架构](../unified-architecture.md) · [完整实施计划](ROADMAP.md) |
| 第一轮 | codex/ds-unified | de959d5 | [DS 报告](round1/ds/REVIEW.md) · [独立审查](round1/REVIEW.md) · [失败用例](round1/evidence/probes.txt) |
| 第二轮 | codex/ds-fix-round2 | d5863ce | [DS 报告](round2/ds/REVIEW.md) · [独立复审](round2/REVIEW.md) · [失败用例](round2/evidence/edges.txt) |

历史报告保留原机路径和当时的使用说明。以本页及当前返修任务单为准。两轮 DS 交付记录在各自的 ds 目录，独立测试摘要在 evidence 目录，两个外部测试集在 [scripts/review](../../scripts/review)。旧版 overlay 包含旧机器绝对路径，现在每次按克隆目录重新生成。原始二进制、截图、完整构建目录、私人音源包、用户数据库、登录信息和私钥均不随本次交接上传。

本轮先解决歌单同步误报、旧云库回放、异常记录恢复、双端重复收藏和封面持久化。复审通过后再依次推进旧平台清理、音源包独立更新、脚本兼容、私人云、界面和发布准备。Android 保留现状。当前尚有 91 个非测试文件直接导入旧平台包。
