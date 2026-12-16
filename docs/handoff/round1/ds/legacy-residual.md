# 旧平台依赖剩余清单（de959d5 快照，未清理）

数据来自 `build/ds-evidence/20261216-205116-84260-Inspect/run.log` 与 `git grep`。

- 非测试 `internal/netease` 导入文件：91（基线 149；本轮迁走 57 个文件+independent.go）。
- `go list -deps .` 仍含：internal/netease、internal/recognition。

## 符号频次（剩余 91 文件，按文件数）

Track 53, Sized 19, Playlist 17, PrivateMessage 6, MessageUser 6, Profile 5, AlbumProfile 5,
SongDetails 4, Fetch 4, PlaylistDetail 4, DiagNote 4, ArtistProfile 4, Stream 4,
UserPlaylists 3, SearchPage 3, SearchPlaylists 3, Chorus 3, SearchSongs 3, ErrUnavailable 3,
PrivateConversation 3, PrivateMessageMedia 3, PrivateStickerPage 3, PrivateStickerGroup 3,
TogetherUser 3, Comment 3, Podcast 3。

## 代表调用点

| 文件:行 | 调用 | 是否编译 | 可达/发请求 | 备注 |
| --- | --- | --- | --- | --- |
| internal/app/app.go:46 | `netease.SearchType` 字段 | 是 | 旧搜索路由被 independent 分支挡住 | 待清理 |
| internal/app/app.go:101 | `*netease.Profile` | 是 | 旧账号 UI 隔离 | 待清理 |
| internal/app/app.go:551 | `netease.IndependentCover = a.fetchIndependentCover` | 是 | 活路径（独立封面） | 通用封面钩子需先迁移 |
| internal/netease/netease.go:433 | `SongURLContext(...)` 直接返回 ErrUnavailable | 是 | 不发请求 | 残留旧取链入口 |
| internal/app/ui_recognition.go:14 | import internal/recognition | 是 | 识曲按钮 UI | 用户明确不需要旧识曲 |
| internal/app/automation.go:23 | import internal/recognition | 是 | automation 的识曲命令 | 待清理 |
| internal/app/recognition_history.go:15 | import internal/recognition | 是 | 历史 | 待清理 |

静态扫描：本轮未做最终 EXE 字符串扫描；实际网络验证未做。
