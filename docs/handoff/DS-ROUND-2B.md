# DS 第二轮返修任务单

你负责实现和自测，由 Codex 独立复审。请先读 [独立复审](round2/REVIEW.md)、scripts/review/round2 下两份测试，再读 [DS 交付记录](round2/ds/REVIEW.md)、[数据库兼容性](round2/ds/数据库兼容性报告.md)、[上轮改动](round2/ds/四个问题修复说明.md) 和 [验收矩阵](TESTS.md)。历史记录中的路径仅供追溯，实际操作按本任务单执行。

## 0 · 边界和基线

只在当前 Cloudy-Music 仓库工作。不得修改旧 Cloudy 仓库、mobile/、docs/unified-architecture.md、旧证据、审查探针和验收脚本。不要清理旧平台、调整生产更新、改音源包协议或引入真实音源。禁止合并、推送、发布、部署、重置、清理未跟踪文件、改 Git 全局配置。不要读取真实用户数据库、密钥、令牌或访问外网服务。使用 t.TempDir、合成数据、127.0.0.1 随机端口、临时密钥和隔离静音配置。不干扰正在运行的播放器。

~~~powershell
# 从本次完整克隆的项目根目录运行
$env:Path = 'C:\Program Files\Go\bin;' + $env:Path
$env:GOWORK='off'
$env:LIVE=$null
git status --short --branch
git rev-parse --show-toplevel HEAD 'HEAD^{tree}'
git log -8 --oneline
git config user.name
git config user.email
Get-FileHash docs/unified-architecture.md
~~~

首次运行预期分支 codex/handoff-round2b，与 origin/codex/handoff-round2b 同步，工作区干净。交接分支基于 d5863cebf73d5090c3f4a9e15a2e06392847724e，仅新增文档、证据和验收脚本。docs/unified-architecture.md 已跟踪。先核对与该基线的差异只在 docs 和 scripts/review 中。作者用 Markio520 的 GitHub noreply 身份。若基线或工作区出现意外改动，先查清，别覆盖。首次开工用下列命令，断点续做先检查自己的分支和已有提交，不要重复建分支。

~~~powershell
git switch -c codex/ds-fix-round2b HEAD
pwsh -NoProfile -File scripts/review/verify.ps1 -Count 1
~~~

建分支失败就停止写操作。第二条命令在原始提交应退出 1，原组 5 通过，新组 10 失败。看日志确认失败原因。编译错误不算复现。每个问题先新增正式回归测试，测试名避开 TestEdge、TestCodexReview 前缀。测试先红后绿，保留日志；按下列顺序做，每组独立中文提交，精确 git add 文件，检查 git diff --cached。不能通过删除测试、修改外部探针、特判测试字符串、吞错误、跳过同步或只改提示通过验收。若用多个代理，private_sync.go 和同步协议只给一个人写，其他人负责独立测试或封面。

## 1 · 先修歌单创建与重命名

文件起点为 internal/app/private_sync.go、independent_store.go、independent_playlists.go 和 internal/privatecloud/protocol.go。

1. 给创建、重命名、删除单独处理失败状态。queue 要让调用方知道是否成功入队。只有创建已确认或存在有效待确认创建时才允许发依赖它的歌曲操作。区分本机映射、待确认操作、已确认快照，不能仅凭映射存在就认定服务端有此歌单。
2. 保留旧库中本地有效、云端暂时无法表示的名字与歌曲，明确提示用户改短。已同步歌单改成长名不得被旧快照覆盖。修正后自动恢复，未成功创建的歌单应先发 create 再发歌曲，使用稳定 ID 防重。对 d5863ce 已经留下映射却缺少服务端 create 的库，设计可验证的恢复路径。可用服务端历史确认状态，严禁把真实已删除歌单盲目复活。
3. 如果限制新名字，按 UTF-8 字节数处理，边界 1024 和 1025，不能静默截断。即使入口拦截也必须用旧 SQLite 直接写入超长名来测修复。保持其他歌单的正常同步。测试设备 A 修复后 B 看到相同歌单和一首歌，第二次同步和重启不重复。模拟提交成功却丢响应。
4. 重点通过 TestEdgePlaylistRepair、TestEdgeRename。仅在新建入口拒绝长名无法满足旧数据验收。

建议提交「修复歌单创建失败后的同步误报和重命名回退」。

## 2 · 恢复旧云库历史回放

1. 对比 git show de959d5:internal/privatecloud/protocol.go 与当前 Change.Validate、Device.Exchange、server.exchange。分清新写入和已有历史回放。保持新写入校验。旧版允许的标题、歌手、专辑中普通换行或制表符可在展示元数据兼容层归一为空格，保留原操作 ID、类型、歌单 ID、来源键、顺序与游标对应。禁止把标识字段改成另一条歌曲、接受路径和凭据或整批跳过校验。
2. 不要仅手工改旧库。可用真实临时 server.sqlite 夹具覆盖既有服务，测试空客户端及已有游标客户端、100 条分页边界、正常后续记录、重启和重复同步。无法无损处理的异常要有可诊断的恢复方式，不能静默推进游标。对旧客户端或旧服务的兼容范围如实列出。
3. 保持撤销设备、错误令牌、协议限制有效。补测普通冒号键合法，完整 URL、设备路径和身份字段中的控制字符不能进入同步。别在日志打印原始请求、令牌、地址参数。
4. 重点通过 TestEdgeLegacyServer。

建议提交「兼容旧云库的曲目元数据并恢复连续同步」。

## 3 · 修复隔离记录的归属、恢复和顺序

1. 比较 Pending、Blocked、已确认快照、本地当前意图。按歌单、操作及来源身份判断，不得把最近播放视为同步目标。元数据修正、取消收藏、移出歌单、删歌单、重新提交成功后，清掉对应过时错误。仍不合规的另一歌单记录保留提示。
2. 合并时按歌单保留本地隔离项的相对位置及原始数据，正常项保持服务端排序。喜欢列表反序展示要单独测试。验证连续两次同步不变、同曲在多个歌单互不串数据、移除后不复活、正常记录不被阻塞。网络失败不能当作记录校验失败。
3. 重点通过 TestEdgeRecent、TestEdgeMetadataRepair、TestEdgeOrder。

建议提交「按歌单恢复隔离记录并保留本地顺序」。

## 4 · 统一双端收藏身份

1. 用两台独立临时数据库和真实回环服务。A 收藏主源 A 候选 A/B，B 离线收藏主源 B 候选 B/A。两边以不同顺序同步，均只显示一条。保留原有候选、可用的用户锁源和本地特有元数据。不要仅按标题、相似名称、临时数字 ID 判断，不要把未提供候选关联的两个不同版本强行合并。
2. 同步层必须记得已确认的各来源身份，确保点取消后两个已知别名都不会在下一轮又出现。验证两边重启、A 取消 B 收到、B 重新收藏 A 收到，空闲连续同步不会循环新增删除。检查第三台新设备能否收敛，说明无候选关联可用时的限制。不要把设备路径、封面 URL、凭据、整个 Track 或所有候选无条件上传。优先复用现有协议，变动跨端线格式前先说明必要性和兼容计划。
3. 重点通过 TestEdgeTwoPrimaries。补测不同歌单互不影响，同源不同键且无关联时不合并。

建议提交「按已知候选身份合并跨设备收藏并同步取消操作」。

## 5 · 修正封面存储和跨源恢复

1. 读 internal/app/persist_track.go。带未经正确解析的查询参数一律不要原样存储，检查 url.ParseQuery 的错误，继续支持普通公开尺寸参数和本地封面。测试分号、损坏的百分号转义、重复参数和敏感字段。不要在错误中输出请求 URL。避免用字符串替换测试标记。
2. 旧数据含签名时，升级后活动记录和新建普通备份都不能再包含原签名。覆盖 user_version=0、已经是 2 的数据库、重复启动和空库。需要迁移时明确新版本号、未知未来版保护、事务回滚及备份失败行为。保留可恢复的迁移前私有回滚副本，说明它可能含旧数据，禁止混入可分享备份或交付物。不得删除用户旧备份。保留未知 JSON 字段、主键、顺序、曲目身份、歌词、播放状态及 cloud_state。用失败注入真测回滚，再从备份恢复到独立临时目录核验。
3. internal/customsource/search.go 合并封面时记录实际供图来源及其曲目键，保留到转换及持久化环节。可用内部字段和现有 CoverRef，不接受远端 JSON 伪造宿主选择。考虑 playable.go 更换主源。刷新时仅向启用且已知有权供图的来源请求，验证其同源约束。B 停用时不向其他源广播搜索，封面缺失不阻断播放。保留旧 CoverRef 读取。固定测试覆盖音频 A、封面 B、不同键、重启、源停用、过期刷新及图片请求成功。
4. 重点通过 TestEdgeLegacyCover、TestEdgeCoverQuery、TestEdgeBorrowedCover。普通备份要检查真实文件，不能只测内存副本。

建议分两笔提交「清理旧曲库和普通备份中的临时封面签名」「保留聚合曲目的实际封面来源」。

## 6 · 最终验收和交付

每组先跑受影响包和行为测试，在同一最终 HEAD 上再执行下面命令，每步检查退出码。PowerShell 中外部程序失败可能仍继续，必须记录失败并查明原因。第一次失败日志不能覆盖。不要靠反复重试把偶发失败写成通过，尤其是上轮私信测试。最终检查发现需再提交的改动时，重跑受影响验收并标清对应 SHA。

~~~powershell
git diff --check d5863ce..HEAD
git status --short --branch
git rev-parse HEAD 'HEAD^{tree}'
pwsh -NoProfile -File scripts/review/verify.ps1 -Count 5
go test ./internal/model ./internal/customsource ./internal/privatecloud ./cmd/migrate-library -count=1 -timeout 5m
go test ./internal/app -run '^Test(StableIdentity|LibraryIdentity|LegacyFixture|Round2|TemporaryCover|PersistentTrack|CoverReference|CoverSignature|ListenLedgerKeeps)' -count=5 -timeout 5m
go build ./...
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Inspect
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Quick
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Full
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Desktop
pwsh -NoProfile -File scripts/review/check.ps1 -Mode Upgrade
~~~

新正式测试额外指定真实名称各跑 5 次，检查没有零匹配或整组跳过。Full 含 vet 和 8 分片。Desktop 与 Upgrade 顺序执行，用隔离配置和临时签名，勿改真实个人设置。若改 UI，先读 docs/ui.md，检查浅色和深色的错误及恢复流程，保存实际截图。若本轮不涉及视觉改动，无需重做设计。

交付到 build/ds-round2b/。提供 REVIEW.md、progress.md、同步兼容性与回滚.md、日志和最终产物的 SHA256SUMS.txt。核对打包二进制的 go version -m、最终 SHA、树、测试和跳过项。必须逐一列出 10 个探针及对应正式回归测试、5 组根因、旧数据修复路径、仍有限制、人工未测项。清楚标注哪些命令由本次实际执行。原始日志若在 build/ds-evidence，写出完整路径。不要把临时密钥、用户数据库、回滚库、音源包、测试签名 URL 或私人凭据装进交付目录。

通过条件为原组 25/25、新组 50/50，正式测试覆盖旧库损坏状态和纠正路径，关键验收通过，有证据可复核。未完成写部分交付并指出阻碍。完成后停止，等待 Codex 独立复审。
