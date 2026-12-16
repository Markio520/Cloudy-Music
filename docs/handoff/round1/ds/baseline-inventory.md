# 基线包与文件归属记录（阶段 A-3，2026-12-16）

基线：b971e546fb65742d7e7473870befba6d76e0981a（codex/ds-unified 从它建立）。
以下数字为改动前（20:30 Inspect 时）数据。

## 一、包依赖（go list ./... 38 个包）

| 包 | 文件数 | 行数 | 被谁导入（内部） |
| --- | ---: | ---: | --- |
| internal/app | 520 | 114876 | main |
| internal/netease | 86 | 9824 | app, player, download, together |
| internal/player | 92 | 20586 | app |
| internal/local | 13 | 1968 | app, customsource-example, player |
| internal/lyrics | 11 | 1544 | app, netease, player, scene, speech |
| internal/speech | 13 | 1538 | app, automix |
| internal/customsource | 17 | 2378 | app, customsource-example, model, player, sourcepack |
| internal/sourcepack | 3 | 654 | app, privatecloud |
| internal/privatecloud | 5 | 490 | app, cloudyd |
| internal/download | 6 | 1045 | app |
| internal/recognition | 5 | 562 | app |
| internal/songmatch | 4 | 716 | app |
| internal/together | 2 | 1018 | app |
| internal/automix | 13 | 1598 | app, player |
| internal/beat | 6 | 1039 | player |
| internal/flacframe | 2 | 1149 | player |
| internal/scene | 5 | 673 | app |
| internal/ocr | 7 | 717 | app |
| internal/onnx | 3 | 380 | automix |
| internal/cloudmark | 2 | 232 | app |
| internal/discord | 5 | 625 | app |
| internal/ai | 11 | 1560 | app |
| internal/wordlyrics | 0 | 0 | —（空目录，无 Go 文件） |

## 二、仍需共享的类型（阶段 B 的迁移清单）

- 已在第一组迁到 internal/model（0828efd）：Artist、Album、Track、Playlist、Stream、Num、Privilege、ChartLine。
- 仍在 internal/netease、但被大量非平台调用使用的符号（剩余 91 个非测试文件）：
  - Sized 19 个文件：只是图片 URL 尺寸后缀，不是平台业务；应迁到通用封面工具。
  - Fetch/FetchLimited/LocalSize 4+1：通用图片读取，含 IndependentCover 钩子。
  - SongDetails 4、PlaylistDetail 4、ArtistProfile 4、SearchSongs 3、SearchPlaylists 3 等：是旧平台目录接口。
  - PrivateMessage/MessageUser/Profile 等：旧平台账号与私信，应随登录模块整体清理。
- 截至 20:40 的非测试 internal/netease 导入：149 → 91（57 个文件在 de959d5 改导 model；independent.go 在 0828efd 已加 model）。

## 三、已停用功能（旧平台专用，待按调用路径清理）

按 netease 包文件名和文档核对（01-WORK B5/B6），候选清理组：

- 账号/登录/会员：auth.go、vip.go、logout_test.go、cookie_test.go、session_*。
- EAPI/WEAPI 请求签名：eapi.go、weapi.go（+ *_test.go）。
- 个人云盘/上传：cloud.go、cloud_upload.go、cloud_lyrics.go、cloud_delete_test.go。
- 私信/动态：private_messages.go、private_message_content.go、private_message_media.go、private_stickers.go、private_small_emoji.go、artist_events.go、artist_intro.go、songwiki.go、songwiki_info.go。
- 一起听：listen_together.go（+ live test）、together/session.go。
- 播客/电台：podcast.go、radio.go、discovery.go、style_daily.go、daily_dislike.go。
- 其它：scrobble*.go、songtags.go、subscriptions.go、footprint.go、history*.go、comment_post.go、chorus.go、record.go、red_count.go、search_suggest.go、playlist*.go、catalog.go。
- 旧反向识曲：internal/recognition 整个包 + app 的 ui_recognition.go、recognition_history.go、automation.go 引用；用户已明确不需要网易云识曲。
- internal/together、internal/songmatch 为旧平台配套模块。

（以上为盘点到组，不代表已删除；删除前必须先确认调用者与测试归属。）

## 四、只有测试在用的实现 / 无入口辅助

- `internal/recognition/match.go`、listen.go 与 ui_recognition.go 目前仍有 app 引用（ui_recognition + automation），非纯测试。
- `internal/wordlyrics`：空目录（0 文件）——不能当已实现模块。
- internal/netease 有 60+ 个 *_test.go 与实现 1:1；清理旧实现时这些专属测试一并处理，须在交付文档列“原名/失效原因/替代覆盖”。

## 五、基线依赖对照（go list -deps . 的前后变化）

- 基线：go list -deps . 包含 internal/netease、internal/recognition、internal/customsource、internal/sourcepack、internal/privatecloud。
- 基线 vendor 无旧平台外部依赖（go.mod 已移除 Audio-Recognize-Reverse 参考——但 internal/recognition 源文件仍在）。
- `go mod tidy -diff`：基线时无改动（见 build/tidy.diff 旧记录——不算本轮）。

## 六、归属记录的使用

本表只作本轮 A 阶段盘点。清理任何条目前重新用 git grep 与 go list 验证调用者，不得仅凭本表直接删除。
