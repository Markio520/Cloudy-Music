# Cloudy Music · DS 第一轮独立审查

2026-12-16 · 结论为部分交付。可保留两笔提交继续开发，暂不接受为整轮完成版。建议先修复下列问题，不合并、不对外发布。

**审查范围**　D:\Cloudy-Music，分支 codex/ds-unified，基线 b971e546fb65742d7e7473870befba6d76e0981a，候选 de959d53ecd9718325076a718d8135c00c01893d，树 bf49dfaf164681561c1db838eff22c6051d70431。只读检查源码、历史和交付目录。额外测试与文件位于 Git 忽略的 build/codex-review-de959d5 下，未修改项目源代码或真实数据库。

## 一、先处理的实测问题

### P1 · 一条不被云端接受的来源键会持续阻塞后续同步

**遗留问题。** 基线和候选均复现。见 [候选测试](evidence/probes.txt) 和 [基线对照](evidence/base-probes.txt) 的 TestCodexReviewPending。

- 先在空库上收藏普通在线曲目、成功配对同步。再收藏 DS 夹具的第一首，键为 `local-a:1330348068`。第一次提交被拒。取消该收藏，再收藏一首合法曲目并重试，仍被拒。数据库保留 3 个待发操作，服务器没有收到新曲目。这里只证明该库的增量队列受阻，未观察到原收藏被擦除。
- 映射源接收键长度上限为 4096，见 [mapped.go](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/customsource/mapped.go#L265)。[协议校验](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/privatecloud/protocol.go#L59) 限制为 512 字节且拒绝冒号等字符。[入队和持久化](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/private_sync.go#L171) 早于 [发送](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/private_sync.go#L192)，[服务端](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/privatecloud/server.go#L176) 遇到一个无效操作会拒绝整批。客户端失败后把旧非法操作也带入下一次重试。
- 修复时保留服务端防止路径和凭据外传的限制。客户端入队前校验并给出具体可理解的反馈，无法同步的记录单独保留，允许用户重试或修复。迁移已经受阻的 Pending，不能只挡新请求。保留合法操作原 ID、顺序和幂等性，不得整批清队列或删库。补测冒号、超长、合法边界、重启、撤销与另一台设备实际收到新曲目。

### P1 · 同一首歌新增备选音源后，第二次点喜欢会重复收藏

**遗留问题。** 两版均复现 TestCodexReviewIdentity。两路回环 HTTP 目录返回一致录音，模拟解码成功。先在单源下收藏，再让第二个来源返回相同录音，保留同一主源及同一源内键，并让新来源的队列 ID 更小。再次点喜欢，预期取消后 0 条，实际 2 条。

- [聚合](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/customsource/search.go#L122) 使用候选的最小 ID，[可播放性筛选](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/customsource/playable.go#L81) 另选首个有效来源。[本地键](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/history.go#L45) 使用队列 ID 和节目 ID，[红心状态](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/ui_like.go#L72) 与 [入库](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/independent_store.go#L129) 都依赖它。候选集合变化使持久化身份漂移。新增的 Track.Key 尚未用于这里。
- 让同一稳定来源与源内键在收藏、历史、去重和同步中有一致的身份映射。区分本地文件、旧数字 ID、节目与在线录音。迁移旧 track_key 要有备份和回滚，不能简单修改 historyKey 就结束。测试原库重开、来源排序、增删、单候选失败、同名不同版和同步往返，不能只按曲名去重。

### P2 · 临时封面签名可留在曲库和备份中

**遗留问题。** 两版均复现 TestCodexReviewCover。给 catalogSongs 传入含合成签名参数的封面字段并收藏，查询本地 entries.track 能找到该参数。验证的是本地持久化，不代表已经外传或存在真实泄露。

- [转换](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/model/model.go#L259) 写入 Album.PicURL，[入库](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/independent_store.go#L144) 序列化整首 Track，[同步重建本地库](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/app/private_sync.go#L249) 也直接序列化。本地 Track 注释承诺与此行为不一致。
- 分开运行时资源与持久化表示。不要在播放前破坏有签名的请求地址，也不要仅按名为 token 的参数做黑名单。需要短期授权的远端封面通过稳定标识重新解析，保留本地用户封面。检查队列、历史、下载、备份与日志。测试不得处理真实令牌。

### P2 · 新转换函数遗漏指定来源

[FromSourceTrack](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/model/model.go#L248) 忽略输入的 PinnedSource。TestCodexReviewPinned 输入两个候选和指定来源 b，返回值字段为空。[音源选择](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/customsource/manager.go#L83) 依赖这个字段。调用该转换的代码若传入已锁定来源的结果，可能重新允许换源。现有界面多数路径在转换之后设置锁定，因此没有证据说明普通右键指定播放已发生回归。旧内联转换也没有复制这个字段。

建议明确内部转换契约，保留可信客户端设置的锁定值，并校验其属于允许的候选。外部目录不能替用户锁定来源。补测指定、未指定、指定来源失效和从队列重开的行为。对 Candidates 的切片所有权做出明确定义。

## 二、两笔提交的审查结果

- [Go 语法树对照](evidence/comparison.txt) 核实 Artist、Album、Track、Privilege、Playlist、ChartLine、Stream、Num 八个类型声明含字段顺序和 JSON 标签一致。旧包的 8 个 type alias 均存在。11 个原方法中 7 个实现相同。三个 URL 方法省略 apiBase，基线生产值为空；节目 Thread 将同一段格式化逻辑内联。TestCodexReviewSharePaths 在两版均通过。无须恢复外部平台地址。
- 第二笔提交 57 个文件对导入排序与 netease → model 选择器做归一化后，Go 语法树均相同。实际分布为 app 45、player 9、download、recognition、songmatch 各 1。DS 报告写成了 app 44、player 10。非测试导入数依次为 149 → 148 → 91，单独撤销第二笔恢复到 148。
- [往返测试](https://github.com/Markio520/Cloudy-Music/blob/de959d53ecd9718325076a718d8135c00c01893d/internal/model/model_test.go#L90) 是新结构重新编码后的稳定性测试。第一次反序列化就被丢弃的旧字段无法由该比较发现。建议使用冻结的旧结构或旧版产生的数据库副本独立对照全部关键字段和实际使用行为。
- 模型仍直接依赖 customsource（包含网络实现），还含旧收费判定、旧评论线程格式和全局 PlaylistCover 回调。建议将 Candidate 下沉为中立值类型，转换放在适配层，平台特有字段放到只读兼容层。先加回归再拆实现，不要把整个旧包机械更名。
- 目前 internal/netease 在 Git 中有 85 个 Go 文件（含 43 个非测试文件）及 3 个测试资源。未发现之前那项第三方逆向识曲依赖重新加入。交付 EXE 的静态筛查仍命中旧 EAPI/WEAPI 请求及加密函数。静态存在不能证明运行时已访问平台。F05 继续阻断公开发布。

## 三、测试与交付物

| 检查 | 结果 |
| --- | --- |
| 仓库状态 | HEAD、树、父提交正确。仅原有 docs/unified-architecture.md 未跟踪，内容与交接快照哈希一致。mobile、go.mod、go.sum、许可和工作流相对基线无变化 |
| 自行执行 | go build ./...、go vet ./internal/... ./scripts/... ./cmd/...、go tool mygo vet .、git diff --check 通过 |
| 自行执行 | 模型与 Num（本机 `build/codex-review-de959d5/model.log`）、音源、播放器、下载、匹配、识曲残留、私云、音源包、命令行包测试通过。24 个应用用例（本机 `build/codex-review-de959d5/app.log`）及2 个搜索用例（本机 `build/codex-review-de959d5/search.log`）各跑 5 次通过 |
| 打包版 | TestPackaged 和 TestHeadlessBinary（本机 `build/codex-review-de959d5/packaged.log`） 使用 final 目录的实际两个 EXE，在隔离环境通过。客户端三次启动，静音播放、来源直连、队列和收藏恢复通过 |
| 产物 | final/SHA256SUMS.txt 清单 14 项全部匹配；便携 ZIP 通过 CRC 检查且内含文件哈希与目录匹配。ZIP 里额外放入了安装器，建议精简。主程序内记录 de959d5，vcs.modified=true；不能据此断言代码被改过，正式发布前需干净检出重建 |
| DS 日志 | 核对五种检查日志头尾均记录最终提交。Full 显示 945 项分配至 8 个分片并均返回成功，不能据此排除环境跳过。Upgrade 显示差分 28,435 字节及完整包 38,263,583 字节。本次未独立重跑这两项耗时任务 |
| 界面 | 15 张图的缩略总览（本机 `build/codex-review-de959d5/contact.png`） 可见关于页为 1.0.1-dev，和报告里称为 1.0.0 的打包程序不同。不能把开发版截图当作安装包逐项视觉验收。未验证动画、安装向导、听感、Android 或生产服务 |

**范围判断**　DS 的 26 项记录为 3 通过、1 失败、22 未测。F03 的升级自动化只核实版本、程序摘要和音量设置，未证明升级前后收藏与扩展的完整性，宜标记部分通过。F04 的分片与进程验收日志可信。F06 中本地差异可查，不能单凭本地日志证明没有外部操作。没有按这张表验收，不等同于已有功能不存在。C 至 F 没有相应的新功能提交，不应算作整轮完成。

## 四、复现与下一轮

在 D:\Cloudy-Music 根目录用 PowerShell 7 运行。仅适用于当前工作区与这两个提交。测试文件通过 overlay 临时映射，不进入源码树。命令返回非零是当前复现结果。若模型接口已修改，须将回归迁入项目测试并保留原始业务断言。

~~~powershell
$env:Path = 'C:\Program Files\Go\bin;' + $env:Path
$env:LIVE = ''
$d = (Resolve-Path 'build/codex-review-de959d5').Path
go run "$d/compare.go"
go test "-overlay=$d\overlay.json" ./internal/app -run '^TestCodexReview' -count=1 -timeout 90s -v
go test "-overlay=$d\old.json" ./internal/app -run '^TestCodexReview' -count=1 -timeout 90s -v
~~~

old.json 用 git show 导出的基线版本覆盖本轮改动的旧 Go 文件，省略新模型专属的锁定值测试，使用同一份合成 JSON。候选版 4 项失败、1 项通过，旧版 3 项失败、1 项通过。先修四项并在独立提交上回归，再继续旧平台依赖清理和后续扩展。未开展外网探测、私钥操作、真实数据库迁移或发布。
