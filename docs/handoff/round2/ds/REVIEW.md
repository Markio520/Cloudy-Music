# Cloudy Music · DS 第二轮交付与 Codex 独立复审

日期：2026-12-16
工作区：`D:\Cloudy-Music`　分支：`codex/ds-fix-round2`

## 一页结论

- 起点：`de959d53ecd9718325076a718d8135c00c01893d`（上一轮审查对象，保留原两笔提交）
- 最终 HEAD：`d5863cebf73d5090c3f4a9e15a2e06392847724e`　树：`0f8f0a182eebb3345fe5d2958105d2370e41918a`
- 改动：`git diff --stat de959d5..HEAD` → 30 files changed, 1705 insertions(+), 64 deletions(-)（A 12 / M 18）；全部为本轮修复与测试
- 工作区未提交：只有 `?? docs/unified-architecture.md`（用户文件，原样保留）；无未提交源码
- 四个 Codex 确认问题：**逐项已修复**，原始五项测试在最终提交 `-count=5` 全通过（25/25 PASS，0 FAIL）
- 最终验证（全部在 d5863ce 上）：Inspect 0、Quick 0、Full 0（重试后；第一次失败已记录）、Desktop 0、Upgrade 0
- 跳过：成功 Full 摘要不打印逐测试；第一次失败日志展开的 shard 4 有 13 个 `--- SKIP:`（未设 NM_FRAMES 的帧测试）；不声称无跳过
- 未解决：无阻塞。剩余 91 个 `internal/netease` 平台依赖按任务要求未动（只列清单）

## 提交列表（de959d5..d5863ce，8 笔，全中文）

| 提交 | 目的 | 主要影响 |
| --- | --- | --- |
| fa3a92ccc1535daea1f303607d83dedaaaa3deed | 修复共享模型转换丢失用户指定音源的问题 | internal/model/model.go、model_test.go |
| d06f90c7a02a0b888038de565ab120b278ea92f8 | 统一歌曲持久化身份并修复多音源重复收藏 | internal/model/identity.go、app/history.go、independent_store.go、library_identity.go、library_migrate.go、track_identity.go 等 |
| 4d2e2f748500887bed42e80bfccb21f2e834370c | 隔离临时资源凭据并完善音乐库持久化脱敏 | model/coverref.go、app/persist_track.go、customsource/cover.go、session.go、history.go 等 |
| 6dc9ed4c2fc8335ed510a6b845732169528f9af1 | 修复私人云异常同步记录阻塞后续操作的问题 | privatecloud/protocol.go、server.go、app/private_sync.go、independent_library.go |
| 747aadb02e944086b7199a6ace89a8d14338c4c7 | 补强共享模型旧格式兼容性测试与夹具 | model_test.go、legacy_tracks.json、compat_round2_test.go、identity_round2_test.go |
| 5a71f30f6b67fe707e3b75de76eb3b6b2fb6a47d | 补漏听歌账本封面签名持久化（独立审查反馈） | listen_log.go、round2_cover_test.go |
| 9e6d7a461d8c2ae4b68202863be8f6f6cc74e4fe | 修复隔离记录永久滞留并补齐同步边界回归 | private_sync.go、private_sync_round2_test.go |
| d5863cebf73d5090c3f4a9e15a2e06392847724e | 避免空曲库首次迁移产生空备份 | internal/app/library_migrate.go |

回退注意：各提交可独立 `git revert <sha>`。d06f90c 的 DB 迁移一旦执行，请先用 `library.sqlite.v1-backup-<timestamp>.sqlite` 备份还原原库再 revert（旧代码不认识 v2 track_key）；其余无 DB 影响。d5863ce 是行为优化（空库）；可 revert 回旧 migrate。5a71f30/9e6d7a4 属对应问题的补漏。
被删除/修改测试：无删除；修改 `internal/app/own_covers_test.go`（先前已改）、本轮新增 5 个测试文件与 model_test 扩充（见 回归测试结果.md）。没有削弱既有断言。
未计划行为变化：privatecloud 401/400 状态码分类、非法源入 Blocked 提示、historyKey 改格式（有迁移）、封面 ref。无依赖升级（go.mod/go.sum 无 diff）。
未提交必要文件：build/ds-round2/** 与 build/ds-evidence/**、build/codex-review-de959d5/** 均为 gitignored /build 下的本地证据，不提交。

## 四个问题逐项（详见 四个问题修复说明.md）

| 编号 | 问题 | 原失败测试 | 修复提交 | 正式回归测试 | 状态 |
| --- | --- | --- | --- | --- | --- |
| P1-1 | 私人云异常同步记录阻塞后续操作 | TestCodexReviewPending | 6dc9ed4 + 9e6d7a4 | private_sync_round2_test.go 10 项 + protocol_round2_test.go | 已修复（原测试 5/5 pass） |
| P1-2 | 多音源重复收藏身份 | TestCodexReviewIdentity | d06f90c + d5863ce | identity_round2_test.go 5 项 | 已修复（5/5 pass） |
| P2-1 | 临时封面签名落盘 | TestCodexReviewCover | 4d2e2f7 + 5a71f30 | round2_cover_test.go 6 项 | 已修复（5/5 pass） |
| P2-2 | 指定音源字段丢失 | TestCodexReviewPinned | fa3a92c | model_test.go 2 项新增 | 已修复（5/5 pass） |
| 补强 | 共享模型旧格式兼容性 | —（覆盖缺口） | 747aadb | compat_round2_test.go 3 项 + fixture 7 条 | 已完成 |

## 验证与证据（build/ds-round2、build/ds-evidence）

- 修复前：build/ds-round2/logs/01-repro-before-fix.log → 4 FAIL（Identity/Pending/Pinned/Cover）+ 1 PASS（SharePaths）
- 修复后 Codex 五项：build/ds-round2/logs/03-codex-final-d5863ce-count5.log → 25/25 PASS
- check.ps1 最终：Inspect `20261216-214903-90356-Inspect` exit0；Quick `20261216-214912-50220-Quick` exit0；Full 首跑 `20261216-214934-52524-Full` exit1（仅 TestPrivateInboxSameMsTargetCoverage 时序断言，见下）；Full 重试 `20261216-220327-47244-Full` exit0（8 分片 966 tests）；Desktop `20261216-221249-62868-Desktop` exit0；Upgrade `20261216-221515-18936-Upgrade` exit0（TestUpgrade 136.60s）
- 第一次 Full 失败：已记录在 回归测试结果.md 第二节及 logs/04-full-first-failure-and-retry.txt；隔离 `-count=10` 10/10 PASS（logs/04-private-inbox-isolated-count10.log）、shard4 重跑 ok；同提交重试 Full 全过 → 判为高负载时序偶发，未删改测试。
- `go vet ./internal/... ./cmd/... ./scripts/...` 0；`go tool mygo vet .` 0；`go build ./...` 0；`go vet ./...` 见 Full。
- 数据库：见 数据库兼容性报告.md（未改 schema，user_version 0→2 迁移，VACUUM 备份，幂等/冲突/回滚）
- 剩余平台：见 剩余平台依赖清单.md（91 个非测试 internal/netease 导入未变，未清）
- 全部文件：build/ds-round2/（本目录）

## 给 Codex 的复核重点

- `git diff de959d5..HEAD` 的 30 文件：重点 `internal/model/identity.go` 的 SameRecording/IdentityKeys、`internal/app/library_migrate.go` 的迁移边界、`internal/app/private_sync.go` 的 Blocked 生命周期与同步合并、`internal/app/persist_track.go` 的临时封面判定、`internal/customsource/cover.go` 的重新解析、`internal/privatecloud/protocol.go` 的 Validate。
- 确认 4 个原始测试的原始断言未被弱化，正式测试名未与 overlay 重名（新文件/名称见 回归测试结果.md）。
- 复核上面记录的第一次 Full 例外是否接受；复核 skip 说明。
- 未验证：真实双设备网络、真实旧库副本、界面视觉；本轮未大规模改 91 个剩余平台依赖。
