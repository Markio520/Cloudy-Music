# Cloudy Music 第二轮独立复审

**结论为需要返修。** 建议保留 8 笔提交，再做一轮针对性修复。暂缓合并、分发和平台清理。10 个边界用例各跑 3 次均失败，按根因归成 5 组。它们代表当前版本可复现的行为，未逐项回溯首次引入的提交。

2026-12-16，D:/Cloudy-Music，codex/ds-fix-round2，从 de959d53ecd9718325076a718d8135c00c01893d 到 d5863cebf73d5090c3f4a9e15a2e06392847724e，树 0f8f0a182eebb3345fe5d2958105d2370e41918a。30 文件，+1705 / −64。工作区只有原有未跟踪 docs/unified-architecture.md，哈希符合上次记录。

## 发现与影响

### P1 · 创建和重命名会误报同步成功

- TestEdgePlaylistRepair。新建含 1 首歌的歌单，名字为 342 个汉字，共 1026 字节。第一次同步返回 nil，改短再同步也返回 nil。服务器实际只收到 add 和 rename，缺少 create，第二台设备看不到歌单和歌曲。
- TestEdgeRename。已有歌单改为同样长度后，同步显示成功，本地名字却被还原。
- internal/privatecloud/protocol.go 第 58 行限制 1024 字节。internal/app/private_sync.go 第 96、152–159 行无法区分入队失败与成功，未确认创建就登记映射。第 185–198 行用曲目键清理隔离项，歌单操作没有曲目键，提示被清掉。第 312 行回写旧名称。入口 independent_playlists.go 第 89–98 行只防空名。

### P1 · 升级后可能卡住整段云端历史

- TestEdgeLegacyServer 用旧版允许的带换行标题及其后一条正常记录，写入临时 server.sqlite。升级后两次同步均失败，游标均为 0，两首都没收到。
- 对比 de959d5 的 Change.valid 与 internal/privatecloud/protocol.go 第 85、169 行。新写入规则也用于回放旧记录，任一不兼容值使整批不可读。未测试真实服务器。

### P1 · 同一录音在双端产生重复收藏

- TestEdgeTwoPrimaries。两台设备离线收藏同一录音，都知道 A 和 B 两个候选，主源相反。按 A → B → A 同步，双方均有 2 条。两个输入的 SameRecording 返回 true。
- internal/model/identity.go 的候选交集规则只在本地部分入口生效。internal/app/private_sync.go 第 45–56、285–328 行按主来源和键处理，写回时绕过候选身份匹配。单端双击已修好，跨端仍有缺口。

### P2 · 隔离状态不准确，可能改变顺序

- TestEdgeRecent。已播放的异常曲目取消喜欢后，因为仍在最近播放，后续同步仍提示失败。
- TestEdgeMetadataRepair。超长标题改为正常标题并重新收藏，服务器已收到，客户端却还报告失败。
- TestEdgeOrder。自建歌单中间的隔离曲目被挪到末尾。
- internal/app/private_sync.go 第 185–198、292–295、332–354 行以全库来源键保留错误，未区分歌单、操作与当前有效性。重建时先写正常项，最后追加异常项。

### P2 · 封面持久化与重新解析

- TestEdgeLegacyCover。旧库签名在迁移后仍存在于活动行和新建的普通备份。回滚副本也有原始值，这部分符合完整回滚的预期，不能用删除回滚副本来解决。internal/app/library_migrate.go 第 27、42、101–114 行只更新键，ui_private_cloud.go 第 44 行再复制整个库。
- TestEdgeCoverQuery。signature=FAKE_QUERY_SIG;v=1 被原样持久化。internal/app/persist_track.go 第 24–50 行调用 URL.Query，解析错误被静默忽略。
- TestEdgeBorrowedCover。音频主源 A 无图，B 补图，保存前成功，保存后报封面不可用。internal/customsource/search.go 第 131–132 行只借用 URL，internal/app/persist_track.go 第 74 行保存 A 的身份，internal/customsource/cover.go 只查 A。
- 全部使用合成标记和本地服务，未发现或推断真实用户凭据外泄。

## 已通过及审查边界

- 独立执行 go build ./...、go vet ./internal/... ./cmd/... ./scripts/...、go tool mygo vet . 均退出 0。model、privatecloud、customsource 三包通过。第一轮探针 25/25，本轮选定 app 顶层用例 105/105。详见 original.log、core.log、app.log。
- 独立运行交付物的 TestPackaged 和 TestHeadlessBinary，均通过，见 packaged.log。14 项 SHA-256 均匹配本地清单，桌面程序版本信息指向该提交，vcs.modified=true，不能据此证明无额外构建输入。
- 核对 DS 已有 Inspect、Quick、Full、Desktop、Upgrade 日志。第一次 Full 的 TestPrivateInboxSameMsTargetCoverage 失败，后续同提交 8 分片汇总 966 项成功。缺少首次失败根因证据，记录为待查。未独立重跑全部分片和升级，也未连接真实账号、真实云端、用户数据库或检查真实设备视觉效果。
- 额外关注 internal/app/library_identity.go 的全表查找。independent_store.go 对批量添加的每首歌重复读取并解码整张歌单，规模扩大后可能变慢。属于代码观察，未实测耗时，不作为本次阻断依据。

## 复现

在 D:/Cloudy-Music 用 PowerShell 7 执行下列命令。两个 overlay 仅临时注入测试，均不改仓库源文件。默认日志写入 build/ds-round2b/probes 的新子目录。

~~~powershell
pwsh -NoProfile -File build/codex-review-d5863ce/verify.ps1 -Count 5
~~~

当前版本预期退出 1。修复后应退出 0，原组 25/25 和新组 50/50。复审时原组跑了 5 轮，新组跑了 3 轮，另用脚本单轮核验退出码。详见 edges.log、edge_test.go.txt、more_test.go.txt、overlay.json 和 check/。
