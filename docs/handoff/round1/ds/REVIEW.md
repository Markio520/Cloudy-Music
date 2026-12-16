# Cloudy Music · DS 交付与 Codex 独立终审

> 本文件按 `03-REVIEW.md` 模板填写。本轮是**部分交付**：阶段 A 完成，阶段 B 只完成共享模型第一步，01-WORK 的 C–F 未做。未完成项以下逐条标明，不把未做说成通过。

## 一页结论

- 基线提交为 b971e546fb65742d7e7473870befba6d76e0981a
- 实际项目绝对路径 `D:\Cloudy-Music`；分支 `codex/ds-unified`；最终完整 SHA `de959d53ecd9718325076a718d8135c00c01893d`；树哈希 `bf49dfaf164681561c1db838eff22c6051d70431`；工作区状态 `## codex/ds-unified` + `?? docs/unified-architecture.md`（用户未跟踪文件，未改未提交），无其他未提交改动
- 最终版本 1.0.0（mygo.json 未改）；无构建渠道，生产更新配置为空（没有更新地址或公钥）
- 可运行 EXE：`build/ds-evidence/final/windows-amd64/Cloudy Music.exe`；完整资源目录：同目录；安装包：`build/ds-evidence/final/windows-amd64/cloudy-music-setup-1.0.0-amd64.exe`；便携包：`build/ds-evidence/final/Cloudy-Music-1.0.0-portable.zip`；服务端工具：`build/ds-evidence/final/cloudyd.exe`；签名工具：`build/ds-evidence/final/tools/sourcepack.exe`；SHA-256 清单：`build/ds-evidence/final/SHA256SUMS.txt`（14 项）
- 已完成的最重要用户行为及对应证据：共享模型抽取（internal/model，0828efd）+ 旧格式匿名 JSON 夹具 3 项单测（stage-logs/20261216-model-tests.log）；最终提交 de959d5 上 check.ps1 五种模式全部 exit 0（Full 945 tests 0 fail、Desktop TestPackaged/TestHeadlessBinary、Upgrade TestUpgrade 116.68s）
- 仍会影响使用的三项主要限制：(1) 旧平台依赖未清理，非测试 internal/netease 导入仍有 91 文件，internal/recognition 仍在 go list -deps . 中；(2) 01-WORK 的 C/D/E/F 专项未开始，B 的清理只完成共享模型第一步；(3) 02-TESTS 的 26 项业务验收矩阵绝大多数未测
- 本轮未触及正式账号、真实数据、ECS、公开发布或其他远端（仅本机 D:\Cloudy-Music，本地 Git，无 push）
- 存在不在提交中的必要文件：`build/ds-evidence/**`（.gitignore 的 /build/ 规则忽略，全部开发证据在此）；`docs/unified-architecture.md`（用户留的未跟踪方案，原样保留不提交）

## 历史与改动归属

`git status --short --branch` → `## codex/ds-unified` / `?? docs/unified-architecture.md`
`git rev-parse HEAD 'HEAD^{tree}'` → de959d53ecd9718325076a718d8135c00c01893d / bf49dfaf164681561c1db838eff22c6051d70431

`git log --reverse --format='%h %s' b971e54..HEAD`:

- 0828efd4e32e4904510344f780849a11377998fb 抽取共享音乐模型并保留旧包临时别名
- de959d53ecd9718325076a718d8135c00c01893d 把仅用共享类型的文件迁到 internal/model

`git diff --stat b971e54..HEAD` → 65 files changed, 811 insertions(+), 556 deletions(-)

`git diff --name-status b971e54..HEAD -- mobile/ .github/ LICENSE go.mod go.sum` → 空（未改）
`git diff --stat` → 空（无未暂存）；`git diff --cached --stat` → 空（无未提交暂存）；`git ls-files --others --exclude-standard` → `docs/unified-architecture.md`

### 每笔提交

| 提交 | 目的 | 影响模块 | 回退注意 |
| --- | --- | --- | --- |
| 0828efd 抽取共享音乐模型并保留旧包临时别名 | 把 Artist/Album/Track/Playlist/Stream/Num/Privilege/ChartLine 定义移入 internal/model，netease 只留 type alias；加旧格式夹具与 model 单测；catalogSongs 用 model.FromSourceTrack | 新增 internal/model（model.go、num.go、model_test.go、testdata/legacy_tracks.json）；internal/netease/netease.go、social.go、num.go；internal/app/independent.go、own_covers.go、own_covers_test.go | 与 de959d5 同 revert；alias 与 struct 定义不能一半在；回滚后调用方仍经 netease 类型 |
| de959d5 把仅用共享类型的文件迁到 internal/model | 57 个只引用已迁类型的非测试文件改导 internal/model、去 netease 导入 | internal/app 44、internal/player 10、internal/download 1、internal/recognition 1、internal/songmatch 1（57 文件，+311/-342） | 纯 import/类型名替换，可单独 revert；revert 后回到 149 个导入 |

- 原有未跟踪：`docs/unified-architecture.md`（用户方案，保持不动，未提交）。
- 被删除或修改的测试：无删除。修改 `internal/app/own_covers_test.go` 2 处（`netease.PlaylistCover`→`model.PlaylistCover` 及 import，断言 `TestOwnCoverForPlaylist` 不变）；`internal/netease/num_test.go` 未改，经 alias 仍通过；新增 `internal/model/model_test.go` 3 个测试。等价覆盖说明：`TestOwnCoverForPlaylist` 原样保留且通过；`Num.UnmarshalJSON` 的 `num_test.go` 断言不变。
- 未经事先计划的行为变化：无。唯一细节：`Track.URL()/Playlist.URL()/Album.URL()` 移到 model 后用相对路径，原实现拼接 apiBase（生产恒为 ""，行为等价；无测试覆盖该差异）。
- 依赖升级：无（go.mod/go.sum 无 diff）。

## 用户验收证据

状态只取 通过 / 失败 / 未测 / 暂缓。本轮只做了模型层单测与五模式自动检查，不把「有代码」「已编译」记成业务项通过。

| 编号 | 通过/失败/未测/暂缓 | 版本或提交 | 执行命令与输入 | 实际观察 | 日志/截图/测试路径 | 未测范围 |
| --- | --- | --- | --- | --- | --- | --- |
| B01 | 未测 | de959d5 | 未执行 | 未执行 | — | 新配置首次运行、重启、离线搜索全未测 |
| B02 | 未测 | de959d5 | `go test ./internal/model -count=1 -v`（仅模型层） | 旧格式 JSON 夹具 3 项 PASS；非端到端 | internal/model/model_test.go, stage-logs/20261216-model-tests.log | 重启、导出再读、损坏库不覆盖未测 |
| B03 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| B04 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| C01 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| C02 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| C03 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| C04 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| D01 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| D02 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| D03 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| D04 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| D05 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| D06 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| E01 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| E02 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| E03 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| E04 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| E05 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| E06 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| F01 | 未测 | de959d5 | Desktop 自动截图 15 张（未人工检查） | 截图实际 1748×1158；light/dark，motion off | 20261216-204657-57936-Desktop/screenshots | 未逐张人工看，动效未观 |
| F02 | 未测 | de959d5 | 未执行 | 未执行 | — | 全未测 |
| F03 | 通过 | de959d5 | `$env:CLOUDY_UPGRADE_TEST=1; go test ./scripts/signedupdate -count=1 -v -timeout=15m` | TestUpgrade PASS 116.68s；Delta 28435 B vs full 38263583 B（99.93%）；SHA 65afc…→a984…；settings unchanged | 20261216-204912-60212-Upgrade/run.log | UI 重启按钮、安装向导、断电未测 |
| F04 | 通过 | de959d5 | `check.ps1 -Mode Full`；`check.ps1 -Mode Desktop` | go vet/mygo vet 0；945 tests 0 FAIL；8 分片全 ok；TestPackaged PASS 4.95s；TestHeadlessBinary PASS 0.22s | 20261216-203801-83980-Full/run.log、20261216-204657-57936-Desktop/run.log | 逐测试 SKIP 未确认（testshard 不打印）；未 -race |
| F05 | 失败 | de959d5 | Inspect + git diff 复核 | 旧平台专用实现仍在：非测试 netease 导入 91、internal/recognition 在 deps；未做 EXE 静态扫描 | 20261216-205116-84260-Inspect/run.log；baseline-inventory.md | 未做最终 EXE/安装包扫描 |
| F06 | 通过 | de959d5 | `git diff --exit-code b971e54 HEAD -- mobile/`→0；Inspect 基线 SHA 14 项通过；未 push | mobile 未改；原 build/review 14 项哈希仍通过 | 20261216-205116-84260-Inspect/run.log | 无远端动作可查 |

补充（F01 注）：本轮 Desktop 截图位于 `build/ds-evidence/20261216-204657-57936-Desktop/screenshots/`，15 张（light-* 7、dark-* 7、local.png），像素 1748×1158，动效设 `motion: off`（隔离配置），build 1.0.0；与旧 build/review 截图不是同一批。未做人工逐张检查。

### 运行记录（均在最后一次功能提交 de959d5 之后）

| 模式 | run.log 路径 | 退出 |
| --- | --- | --- |
| Inspect | build/ds-evidence/20261216-205116-84260-Inspect/run.log | 0（非测试 netease 导入 91） |
| Quick | build/ds-evidence/20261216-203743-72032-Quick/run.log | 0 |
| Full | build/ds-evidence/20261216-203801-83980-Full/run.log | 0 |
| Desktop | build/ds-evidence/20261216-204657-57936-Desktop/run.log | 0 |
| Upgrade | build/ds-evidence/20261216-204912-60212-Upgrade/run.log | 0 |

8 分片结论：shard 1 118 tests 257s ok；2 109 436s ok；3 120 397s ok；4 119 377s ok；5 121 475s ok；6 118 316s ok；7 120 399s ok；8 120 332s ok。0 失败。testshard 只在失败时打印逐测试明细，跳过项未逐项确认。
未实测：安装向导、真实听感、Android、外网/ECS、Windows 安装包签名、全量网络流量。

## 重点交代

1. **旧平台接口与类型剩余清单**：非测试 import internal/netease 从 149 降到 91（Inspect 日志 149→91，改后仍 91）。91 文件里仍常见 Symbol：Track 53、Sized 19、Playlist 17、PrivateMessage/MessageUser 6、Profile 5、AlbumProfile 5、SongDetails 4、Fetch 4、PlaylistDetail 4、DiagNote 4、ArtistProfile 4。编译上均在 `go list -deps .` 内（编译进 EXE 的依赖图）。例子：internal/app/app.go:46 `netease.SearchType`、:101 `*netease.Profile`（大量字段，仍编译）；internal/app/app.go:551 `netease.IndependentCover = a.fetchIndependentCover` 是活路径；internal/netease/netease.go:433 `SongURLContext` 直接返回 ErrUnavailable（不发请求）。internal/recognition 仍被 app/ui_recognition.go:14、app/automation.go:23、app/recognition_history.go:15 引用；`go list -deps .` 含 internal/netease、internal/recognition。是否可达：独立模式 `independent=true` 在 app.Run() 设，很多旧入口被 `if independent` 挡住（158 处），但静态依赖与代码都还在，不能叫清零。本轮未做最终 EXE 静态检查与网络验证。
2. **数据兼容与同步一致性**：未改 SQLite schema；internal/app/independent_store.go 只做 import 级 model 改动（行为不变）。旧格式 JSON 夹具见 internal/model/testdata/legacy_tracks.json（中文/多歌手/空专辑/同歌两来源/9007199254740993/缺来源/停用来源/无下载权限）；model_test.go 的读取与 JSON 往返通过。数据库版本化迁移、回滚路径本轮未做；同步一致性未测。
3. **扩展兼容表**：本轮无扩展兼容变更，也未曾实测。现状（docs/sourcepack.md 基线）：v1 签名包支持 http 与 mapped 两类声明式来源（搜索/解析/歌词/封面/下载能力按清单），无 v2、无脚本运行时、无 WebDAV/Navidrome/Jellyfin/OpenList 实现。不能宣称脚本兼容。
4. **增量更新**：TestUpgrade 实测 (de959d5) PASS：1.0.0→1.0.1，delta 28435 B vs 完整 38263583 B，99.93% saved，settings unchanged，无签名更新被拒。正式发布仍依赖未来用户批准的 GitHub Release 渠道与真实签名密钥——本轮未配置、未发布。
5. **公共分发前人工核对**：本轮无新增第三方素材/依赖；LICENSE、credits、字体、图标、测试音频的原状仍同基线，未做新核对，不作法律保证。
6. **未完成工作**：环境类：无（本机 Go 1.27.5 / PowerShell 7.6.9 可用）。技术类：B–F 全部（见 已知问题及未完成事项.md）。需用户授权：公开 Release、正式签名、ECS。主动暂缓：B 剩余清理因范围大未做。最小继续步骤：先按 baseline-inventory.md 的 91 文件清单，逐个确认调用者后清 internal/netease；再按 01-WORK 顺序。

## 留给 Codex 的请求

请对上述实际提交和未提交变更做独立代码审查。先核查分支与证据对应，再审查数据丢失、网络和脚本权限、更新链、数据库与同步、播放回归、打包与分发风险。按严重程度首先给出可复现的问题、文件行号和建议修复，指出测试及验收缺口。只读开始，不自动合并、推送或上线。特别请复核：internal/model 的字段/JSON 与旧 netease 定义是否逐字段等价（type alias 迁移是否漏方法）、57 文件 import 搬迁是否只改类型不改行为、`Track.URL()` 相对路径变化是否可接受、以及本报告承认的未完成为何未达 01 的通过条件。
