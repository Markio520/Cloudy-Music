package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
	"github.com/egoist/mygo"
)

// The window reads these snapshots only. A write replaces one list, never
// touching an older slice that may still be playing or on screen.
type independentLibrary struct {
	scopePending           bool
	restoreDeviceAfterLoad bool
	scopeLibrary           string
	scope                  libraryScope
	revision               int
	commands               chan libraryCommand
	done                   chan struct{}
	dragSeq                uint64
	previews               map[int64]*playlistPreview
	likes, recent          model.Playlist
	lists                  []model.Playlist
	hearts                 map[string]bool
	edit                   libraryEditor
	picks                  localPicks
}

// Consecutive drags may all be displayed before the writer reports the
// first result. Only a commit or a readback advances the recovery point.
type playlistPreview struct {
	confirmed        model.Playlist
	shown            *model.Track
	latest, answered uint64
}

func (a *app) initLibrary() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		a.say("library", "无法打开本地音乐库")
		return
	}
	a.library.restoreDeviceAfterLoad = true
	a.startLibrary(filepath.Join(dir, "library.sqlite"), a.post)
}

func (a *app) startLibrary(path string, post func(func())) {
	l := &a.library
	l.commands = make(chan libraryCommand, 64)
	l.done = make(chan struct{})
	l.commands <- libraryCommand{kind: "load"}
	go runLibrary(path, l.commands, l.done, func(c libraryCommand, lists []model.Playlist, err error) {
		post(func() {
			syncing := c.kind == "sync" || c.kind == "switch_library"
			s := &a.privateCloud
			if syncing && (c.cloudGen != s.gen || (s.device.Token != "" && c.device != s.device)) {
				return
			}
			previousLibrary := l.scopeLibrary
			if c.scopeOut != 0 {
				l.scopeLibrary, l.scope, l.scopePending = c.scopeLibrary, c.scopeOut, c.scopePending
			}
			s.pendingOps = c.pendingOut
			s.conflictCopies = c.conflictsOut
			if syncing {
				// A pending bind becomes a confirmed library binding on the
				// first successful sync; a switch binds a new cloud library.
				firstBind := a.privateCloud.pendingBind || c.kind == "switch_library"
				s.busy, s.syncing = false, false
				s.rolledBack = errors.Is(err, syncclient.ErrCursorRollback)
				a.privateCloud.cancel = nil
				// A denial can arrive from the bridge while a sync is in flight,
				// or from manifest exchange after the main transaction committed.
				a.noteCloudError(err)
				if s.revoked {
					if lists != nil {
						a.library.lists = nil
						c.kind = "load"
						a.applyLibraryWrite(c, lists)
					}
					return
				}
				if err != nil {
					var blocked *syncBlockedError
					if errors.As(err, &blocked) {
						switched := c.kind == "switch_library"
						a.library.lists = nil
						c.kind = "load"
						a.privateCloud.lastSuccess = time.Now()
						a.privateCloud.lastError = blocked.Error()
						a.privateCloud.libraryMismatch = false
						a.privateCloud.pendingBind = false
						a.privateCloud.autoSyncFailures = 0
						a.rememberBoundLibrary(c.device.Library)
						if switched {
							a.privateCloud.resetExtrasState()
							a.keepCloudExtras()
							a.playlistImportInvalidate()
						}
						fresh := s.noteHeldChanges(blocked.Reason)
						if fresh || !c.silent {
							a.say("cloud", blocked.Error())
						}
						if c.noticeOut != "" {
							a.playlistImport.syncNotice = c.noticeOut
						}
						if firstBind {
							a.completeCloudBind()
						} else {
							a.syncCloudExtras(false)
						}
						a.applyLibraryWrite(c, lists)
						a.afterCloudBusy()
						return
					}
					a.privateCloud.lastError = err.Error()
					if strings.Contains(err.Error(), "本地曲库与云端不匹配") {
						s.libraryMismatch = true
						s.pendingBind = true
					}
					switch {
					case errors.Is(err, syncclient.ErrCursorRollback):
						msg := "云端恢复过旧备份，同步已停止，已保留本地数据。点「重新开始同步」合并两边内容"
						a.privateCloud.lastError = msg
						a.say("cloud", msg)
					case errors.Is(err, syncclient.ErrScopeDamaged):
						msg := "本地同步状态记录异常，已保留本地数据，请重新连接或恢复备份"
						a.privateCloud.lastError = msg
						a.say("cloud", msg)
					case errors.Is(err, syncclient.ErrReconfirmRequired):
						s.pendingBind = true
						msg := "恢复备份后尚未确认同步范围，已保留本地数据，请先预览并确认同步范围"
						a.privateCloud.lastError = msg
						a.say("cloud", msg)
					case s.libraryMismatch:
						msg := "本地曲库与云端不匹配，已保留本地数据，请先核对并切换或重新绑定曲库"
						a.privateCloud.lastError = msg
						a.say("cloud", msg)
					default:
						// Retried by itself while offline, it says so once.
						if !c.silent || s.autoSyncFailures == 0 {
							a.say("cloud", "同步失败，已保留本地数据。请检查授权、服务器和曲库是否匹配")
						}
						a.scheduleAutoSyncRetry()
					}
					return
				}
				if c.noOpOut && !firstBind {
					a.privateCloud.lastSuccess = time.Now()
					if !c.held {
						a.privateCloud.lastError = ""
						s.heldReason = ""
					}
					a.privateCloud.libraryMismatch = false
					a.privateCloud.autoSyncFailures = 0
					a.syncCloudExtras(false)
					a.afterCloudBusy()
					return
				}
				if c.kind == "switch_library" {
					a.privateCloud.resetExtrasState()
					a.keepCloudExtras()
					a.playlistImportInvalidate()
				}
				a.library.lists = nil
				c.kind = "load"
				a.privateCloud.lastSuccess = time.Now()
				a.privateCloud.lastError = ""
				if c.manifestHeld {
					s.noteHeldChanges("import manifest: " + c.noticeOut)
				} else {
					s.heldReason = ""
				}
				a.privateCloud.libraryMismatch = false
				a.privateCloud.pendingBind = false
				a.privateCloud.autoSyncFailures = 0
				a.rememberBoundLibrary(c.device.Library)
				if !c.silent || firstBind {
					if l.scope == scopeNeither {
						a.say("cloud", "已保留本机收藏和歌单")
					} else {
						a.say("cloud", "已同步："+l.scope.label())
					}
				}
				if c.noticeOut != "" && (!c.silent || c.noticeOut != a.playlistImport.syncNotice) {
					a.say("cloud-import", c.noticeOut) // not to be replaced by what binding says next
				}
				a.playlistImport.syncNotice = c.noticeOut
				if !firstBind {
					a.syncCloudExtras(false)
				}
				if firstBind {
					a.completeCloudBind()
				}
				a.afterCloudBusy()
			}
			if c.kind == "restore_backup" {
				if c.cloudGen != 0 && c.cloudGen != a.privateCloud.gen {
					return
				}
				a.privateCloud.busy = false
				if err != nil {
					a.say("cloud", err.Error())
					a.afterCloudBusy()
					return
				}
				a.library.lists = nil
				c.kind = "load"
				if l.scopePending || previousLibrary == "" || l.scopeLibrary == "" || previousLibrary != l.scopeLibrary {
					s.cancelPending()
					s.resetExtrasState()
					a.keepCloudExtras()
					s.pendingBind = s.device.Token != ""
					s.libraryMismatch = s.pendingBind && s.device.Library != l.scopeLibrary
					s.summary, s.restore = "", nil
					s.lastError = "恢复后请先重新预览和确认同步范围"
				}
				s.heldReason = "" // the restored library may upload what the old one could not
				a.say("cloud", "已从备份恢复曲库")
				a.afterCloudBusy()
			}
			if err != nil {
				if c.kind == "reorder" {
					a.rejectPlaylistReorder(c, lists, err)
					return
				}
				if c.kind == "remove" && c.rows != nil && errors.Is(err, library.ErrPlaylistChanged) {
					a.say("library", "歌单已更新，请重新选择要移除的歌曲")
					return
				}
				if c.kind == "remove" && c.rows != nil && errors.Is(err, library.ErrRowsUnidentified) {
					a.say("library", "歌单里有无法识别的歌曲，暂时不能单独移除其中一份")
					return
				}
				if c.kind == "playlist_import" && c.importCmd != nil {
					a.playlistImportWriteFailed(c.importCmd)
				}
				if c.kind == "load" || c.kind == "reload_all" {
					a.say("library", "无法读取本地音乐库")
				} else {
					if len(c.tracks) > 0 {
						a.say("library", fmt.Sprintf("保存失败 %d 首，请检查磁盘空间和权限", len(c.tracks)))
					} else {
						a.say("library", "本地音乐库保存失败，请检查磁盘空间和权限")
					}
				}
				return
			}
			origKind := c.kind
			if c.kind == "restore_conflict" {
				a.library.lists = nil
				c.kind = "load"
				a.say("cloud", "已恢复冲突副本为新歌单")
			} else if c.kind == "dismiss_conflict" {
				a.say("cloud", "已清理冲突副本")
				return
			} else if c.kind == "relink" {
				a.library.lists = nil
				c.kind = "load"
				a.say("library", "已重新关联歌曲来源")
			} else if c.kind == "reload_all" {
				a.library.lists = nil
				c.kind = "load"
			}
			a.applyLibraryWrite(c, lists)
			if c.kind == "load" && l.restoreDeviceAfterLoad {
				l.restoreDeviceAfterLoad = false
				if !a.quitting && !s.busy && s.gen == 0 && !l.scopePending && l.scopeLibrary != "" {
					a.autoRestoreCloudDevice()
				}
			}
			switch origKind {
			case "like", "create", "rename", "delete", "add", "remove", "undo_remove", "reorder", "restore_conflict":
				a.triggerAutoSyncDebounced()
			case "playlist_import":
				// Offline file import and re-import change playlists and the
				// import manifest; queue an auto sync so other devices get them.
				if c.importCmd != nil && (c.importCmd.Op == "create" || c.importCmd.Op == "reimport") {
					a.triggerAutoSyncDebounced()
				}
			}
		})
	})
}

// An earlier response can update the recovery point, but must not replace
// a later drag on screen. The writer delivers responses in command order.
func (a *app) finishPlaylistDrag(c libraryCommand, lists []model.Playlist) (model.Playlist, bool) {
	p := a.library.previews[c.id]
	if p == nil || c.drag <= p.answered {
		return model.Playlist{}, false
	}
	if c.drag < p.latest {
		p.answered = c.drag
		if len(lists) == 1 && lists[0].ID == c.id {
			p.confirmed = lists[0]
		}
		return model.Playlist{}, false
	}
	delete(a.library.previews, c.id)
	return p.confirmed, true
}

func (a *app) rejectPlaylistReorder(c libraryCommand, lists []model.Playlist, err error) {
	var confirmed model.Playlist
	if c.drag != 0 {
		var latest bool
		confirmed, latest = a.finishPlaylistDrag(c, lists)
		if !latest {
			return
		}
		c.drag = 0 // this response has already settled the preview
	}
	if pl := a.localPlaylist(c.id); pl != nil {
		if len(lists) == 1 && lists[0].ID == c.id {
			a.applyLibraryWrite(c, lists)
		} else if c.original != nil && sameTrackSnapshot(pl.Tracks, c.tracks) {
			// An intermediate preview may never have reached disk.
			if confirmed.ID == c.id {
				*pl = confirmed
			} else {
				pl.Tracks = c.original
			}
			a.library.revision++
		}
		a.plView.matched = false
	}
	if errors.Is(err, library.ErrPlaylistChanged) || errors.Is(err, library.ErrRowsUnidentified) {
		a.say("library", err.Error())
	} else {
		a.say("library", "未能保存歌单顺序，请检查磁盘空间和权限")
	}
}

func (a *app) flushLibrary() {
	if a.lib.writes != nil {
		a.lib.writes.pending.Wait()
	}

	l := &a.library
	if l.commands != nil {
		close(l.commands)
		l.commands = nil
		<-l.done
	}
}

func (a *app) tryChangeLibrary(c libraryCommand) bool {
	l := &a.library
	switch c.kind {
	case "like", "add", "create", "play":
		c.tracks = a.onlineSongs(c.tracks)
	case "remove":
		if c.rows != nil {
			break // by row: each is named as it is stored
		}
		// A row relinked to the file itself goes too.
		for _, t := range c.tracks {
			if online := a.onlineSong(t); online.LocalPath != t.LocalPath {
				c.tracks = append(slices.Clip(c.tracks), online)
			}
		}
	}
	if l.commands == nil {
		a.say("library", "本地音乐库不可用")
		return false
	}
	if l.done != nil {
		select {
		case <-l.done:
			a.say("library", "本地音乐库不可用")
			return false
		default:
		}
	}
	select {
	case l.commands <- c:
		return true
	default:
		a.say("library", "音乐库正忙，请稍后重试")
		return false
	}
}

func (a *app) changeLibrary(c libraryCommand) {
	_ = a.tryChangeLibrary(c)
}

func (a *app) localPlaylist(id int64) *model.Playlist {
	switch id {
	case likedCollection:
		return &a.library.likes
	case recentCollection:
		return &a.library.recent
	}
	for i := range a.library.lists {
		if a.library.lists[i].ID == id {
			return &a.library.lists[i]
		}
	}
	return nil
}

func (a *app) localLikes() []model.Track        { return a.library.likes.Tracks }
func (a *app) localPlaylists() []model.Playlist { return a.library.lists }
func (a *app) localRecent() []model.Track       { return a.library.recent.Tracks }

func (a *app) recordLocalPlay(t model.Track) {
	a.markCloudExtraDirty("history")
	a.changeLibrary(libraryCommand{kind: "play", id: recentCollection, tracks: []model.Track{t}})
}

func (a *app) applyLibraryWrite(c libraryCommand, lists []model.Playlist) {
	if c.drag != 0 {
		if _, latest := a.finishPlaylistDrag(c, lists); !latest {
			return
		}
	}
	a.library.revision++
	if c.noticeOut != "" {
		a.playlistImport.syncNotice = c.noticeOut
	}
	l := &a.library
	l.picks = localPicks{}
	var added int
	for _, pl := range lists {
		switch pl.ID {
		case likedCollection:
			a.invalidateWindows(redrawMini | redrawNotch | redrawTray)
			added = len(pl.Tracks) - len(l.likes.Tracks)
			l.likes = pl
			l.hearts = make(map[string]bool, len(pl.Tracks))
			for i := range pl.Tracks {
				for _, key := range pl.Tracks[i].IdentityKeys() {
					l.hearts[key] = true
				}
			}
		case recentCollection:
			l.recent = pl
		default:
			if c.kind == "load" {
				l.lists = append(l.lists, pl)
			} else if prev := a.localPlaylist(pl.ID); prev != nil {
				added = len(pl.Tracks) - len(prev.Tracks)
				*prev = pl
			} else {
				l.lists = append([]model.Playlist{pl}, l.lists...)
			}
		}
	}
	if c.kind == "playlist_import" && c.importCmd != nil && c.importCmd.Out != nil {
		out := c.importCmd.Out
		switch c.importCmd.Op {
		case "create":
			a.playlistImportAfterConfirm(out)
		case "reimport":
			a.playlistImportAfterReimport(out)
		case "read":
			a.playlistImportAfterLoad(out)
		default:
			if a.playlistImport.playlistID == out.Playlist {
				a.playlistImport.rows, a.playlistImport.removed = out.Rows, out.Removed
				a.playlistImport.candidates = out.Candidates
			}
		}
	}
	switch c.kind {
	case "play":
		t := c.tracks[0]
		recent := make([]model.Track, 1, min(historyLimit, len(l.recent.Tracks)+1))
		recent[0] = t
		for i := range l.recent.Tracks {
			if len(recent) == historyLimit {
				break
			}
			if !l.recent.Tracks[i].SameRecording(&t) {
				recent = append(recent, l.recent.Tracks[i])
			}
		}
		l.recent.Tracks, l.recent.TrackCount = recent, len(recent)
		l.recent.CoverURL = t.Album.PicURL
	case "create":
		a.open(route{page: pagePlaylist, id: lists[0].ID})
		a.say("library", "已创建歌单")
	case "rename":
		a.say("library", "已重命名歌单")
	case "delete":
		l.lists = slices.DeleteFunc(l.lists, func(pl model.Playlist) bool { return pl.ID == c.id })
		gone := func(r route) bool { return r.page == pagePlaylist && r.id == c.id }
		a.history = slices.DeleteFunc(a.history, gone)
		a.forward = slices.DeleteFunc(a.forward, gone)
		if gone(a.route) {
			a.show(route{page: pageHome})
		}
		a.say("library", "已删除歌单")
	case "like":
		if a.isLiked(&c.tracks[0]) {
			a.say("like", "已添加到我喜欢的音乐")
		} else {
			a.say("like", "已取消喜欢")
		}
	case "clear_recent":
		if c.original != nil {
			a.offerUndo("已清空最近播放", func() {
				a.changeLibrary(libraryCommand{kind: "undo_recent", id: recentCollection, tracks: c.original})
			})
		}
	case "add", "remove", "undo_remove":
		if c.kind == "remove" && added == -1 && len(c.tracks) == 1 && c.original != nil && (c.rows == nil || c.gone != nil) {
			a.offerUndo("已从歌单移除："+c.tracks[0].Name, func() {
				a.changeLibrary(libraryCommand{kind: "undo_remove", id: c.id, tracks: c.tracks, original: c.original, rows: c.rows, gone: c.gone})
			})
			return
		}
		verb, rest := "已添加到歌单", "已存在"
		if c.id == likedCollection {
			verb = "已喜欢"
		}
		if c.kind == "remove" {
			added = -added
			verb, rest = "已从歌单移除", "未移除"
			if c.id == likedCollection {
				verb = "已取消喜欢"
			}
		}
		if c.kind == "undo_remove" {
			verb = "已恢复"
		}
		msg := fmt.Sprintf("%s %d 首", verb, added)
		if n := len(c.tracks) - added; n > 0 {
			msg += fmt.Sprintf("，%s %d 首", rest, n)
		}
		a.say("library", msg)
	}
}
