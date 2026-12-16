# Cloudy Music DS 下一轮开发进度（build/ds-evidence/progress.md）

更新时间：2026-12-16 20:58 +08:00

## 状态速览

- 工作目录：D:\Cloudy-Music
- 分支：codex/ds-unified（从 b971e546fb65742d7e7473870befba6d76e0981a 建立）
- 基线 HEAD：b971e546fb65742d7e7473870befba6d76e0981a
- 基线树：e3ab3b317c04df53df4b9605cdee6378325cf91b
- 当前 HEAD：de959d53ecd9718325076a718d8135c00c01893d
- 工作区：只有 `?? docs/unified-architecture.md`（用户方案，原地保留，不提交）

## 已提交

| 提交 | 说明 |
| --- | --- |
| 0828efd4e32e4904510344f780849a11377998fb | 抽取共享音乐模型并保留旧包临时别名 |
| de959d53ecd9718325076a718d8135c00c01893d | 把仅用共享类型的文件迁到 internal/model |

### 0828efd 抽取共享音乐模型并保留旧包临时别名

- 新增 `internal/model/`：Artist、Album（含 Explicit）、Track（含 Explicit/ArtistNames/Playable/Length/URL/Thread）、Privilege、Playlist（含 Cover/URL）、ChartLine、Stream、Num、SourceKey、FromSourceTrack。
- `internal/netease` 保留 `type X = model.X` 的临时类型别名；删掉原 struct 定义和已迁方法，`num.go` 移入 model（git 显示 rename 66%）。
- `internal/app/independent.go` 的 catalogSongs 改走 `model.FromSourceTrack`；`model.PlaylistCover` 钩子取代 `netease.PlaylistCover`（app/own_covers.go）。
- 新增 `internal/model/testdata/legacy_tracks.json` 旧格式匿名夹具（手写固定字段）：中文、多歌手、空专辑、同歌两来源、9007199254740993 超大 ID、缺失来源、已停用来源、无下载权限、本地路径。
- 新增 `internal/model/model_test.go`：legacy JSON 读取、逐字段断言、JSON 往返、FromSourceTrack。
- 测试：`go test ./internal/model -count=1 -v` 3 项通过（`build/ds-evidence/stage-logs/20261216-model-tests.log`）。
- `go build ./...`、`go vet ./...` 通过；`go test ./internal/netease ./internal/player` 通过。

### de959d5 把仅用共享类型的文件迁到 internal/model

- 57 个只引用已迁类型（Artist/Album/Track/Playlist/Stream/Num/Privilege/ChartLine）的非测试文件改为直接导入 internal/model，去掉 internal/netease 导入。
- 非测试 netease 导入文件：149 → 91（-58，含前一笔 independent.go 已加 model）。
- 回归：`go test ./internal/model ./internal/player -count=1` 通过（21.4s）；app 7 个关键测试 -count=1 通过；`go vet ./...` 通过。
- 日志：`build/ds-evidence/stage-logs/20261216-model-player-tests.log`

## 基线核对（阶段 A-1）

- git status --short --branch：`## codex/ds-unified`，唯一未跟踪文件 `docs/unified-architecture.md`（用户方案，原地保留，不提交）。
- git branch -vv：codex/clean-client 在 b971e54；main 为 f344ed1（仅初始化文件），未从 main 开始。
- git merge-base --is-ancestor b971e54 HEAD → 0；git worktree list → D:/Cloudy-Music。
- go version go1.27.5 windows/amd64；GOOS=windows GOARCH=amd64 CGO_ENABLED=0。
- Inspect（20:30:06）：退出 0，`build/ds-evidence/20261216-203006-59488-Inspect/run.log`
  - Tracked non-test imports of internal/netease: 149
  - REVIEW internal/netease, internal/recognition（仍在桌面依赖图中）
  - 原 build/review/SHA256SUMS.txt 14 项核对通过
- Quick（20:30:11）：退出 0，`build/ds-evidence/20261216-203011-67016-Quick/run.log`
  - customsource/sourcepack/privatecloud/cmd 全部 ok；app 7 个关键测试 -count=5 通过
- 交接前基线证据：`build/ds-evidence/20261216-201715-85552-Inspect/`、`build/ds-evidence/20261216-201723-82636-Quick/`（codex/clean-client 上，同 HEAD）

## 基线依赖盘点（阶段 A-1，2026-12-16）

- `git grep -l 'internal/netease' -- '*.go'`：351 个文件，其中非测试 149 个：app 130、player 14、download 2、recognition 1、songmatch 1、together 1。
- `go list -deps .` 包含 `internal/netease`、`internal/recognition`（见 Inspect 的 desktop-dependencies.txt）。
- 旧包 `internal/netease`：86 个文件、约 9.8k 行；含 eapi.go、weapi.go、auth.go 等平台专用实现。
- 目标结构目录 internal/model、internal/library、internal/scripthost、internal/syncclient、internal/recommend 当前不存在。
- 无内部 model 层：app/player 普遍直接使用 netease.Track（1220 处）、netease.Playlist（247 处）等类型。

## 阶段 A：固定基线与兼容性测试

- [x] A-1 基线核对（Inspect/Quick 日志见上）
- [x] A-2 旧格式匿名夹具与兼容测试（internal/model/testdata/legacy_tracks.json + model_test.go）
- [x] A-3 包/文件归属记录 → 见 `build/ds-evidence/baseline-inventory.md`

## 当前剩余（下一步）

- 剩余 91 个非测试文件仍导入 internal/netease，主要符号：Track 53、Sized 19、Playlist 17、PrivateMessage/MessageUser 6、Profile 5、AlbumProfile 5、SongDetails 4、Fetch 4、PlaylistDetail 4、DiagNote 4、ArtistProfile 4…
- 这些多为平台专用入口/消息/账号模块，需按调用路径逐组迁移或清理，不能一次性改名。

## 已知问题

- 上一轮（基线之前）的日志中存在旧测试失败记录，不能当作本轮结果；本轮所有结果以 build/ds-evidence 下新日志为准。
- 本机默认 shell 是 Windows PowerShell 5.1；check.ps1 需要 PowerShell 7.2，实际调用：`%USERPROFILE%\.cache\codex-runtimes\codex-primary-runtime\dependencies\native\powershell\pwsh.exe -NoProfile -File check.ps1 ...`（7.6.9）。

## 20:47–20:58 最终验证（de959d5 上）

- Full：`build/ds-evidence/20261216-203801-83980-Full/run.log`，exit 0：go vet 0、mygo vet 0、非 app 全部 ok、8 分片 945 tests 0 FAIL（shard 1 118/257s, 2 109/436s, 3 120/397s, 4 119/377s, 5 121/475s, 6 118/316s, 7 120/399s, 8 120/332s）。
- Desktop：`build/ds-evidence/20261216-204657-57936-Desktop/run.log`，exit 0：15 张新截图 1748×1158，package（Cloudy Music.exe + setup + fonts/licenses），cloudyd.exe，TestPackaged PASS 4.95s，TestHeadlessBinary PASS 0.22s。
- Upgrade：`build/ds-evidence/20261216-204912-60212-Upgrade/run.log`，exit 0：TestUpgrade PASS 116.68s，Delta 28435 B vs 完整 38263583 B，99.93% saved，settings unchanged。
- Inspect 复验：`build/ds-evidence/20261216-205116-84260-Inspect/run.log`，exit 0，非测试 internal/netease 导入 91（从 149 降），14 项基准哈希通过。
- 整理 final 交付：build/ds-evidence/final/（Cloudy Music.exe 等完整资源目录、setup、portable.zip、cloudyd.exe、tools/sourcepack.exe、tools/migrate-library.exe、SHA256SUMS.txt 14 项）。
- 写：REVIEW.md（按 03-REVIEW 模板）、最终测试结果.md、baseline-inventory.md、新增依赖清单.md、已清理的历史功能清单.md、已知问题及未完成事项.md、README.md。
- 此时最终 HEAD = de959d53ecd9718325076a718d8135c00c01893d，无未提交源码改动（仅 docs/unified-architecture.md 未跟踪）。

## 结束状态

- 阶段 A 全部完成；阶段 B 只完成共享模型抽离 + 57 文件 import 迁移（部分）。
- 阶段 C/D/E/F 未开始。见 已知问题及未完成事项.md 与 REVIEW.md 的 26 项矩阵。
