package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// Choices remain local to the preview until backup and confirmation.
type firstRestore struct {
	moreOpen                                             bool
	scope                                                libraryScope
	checking                                             bool
	notice                                               string
	library                                              string
	extra                                                extrasSyncResult
	profile                                              *cloud.Profile
	extraFailed, profileFailed                           bool
	history, progress, queue, offset, preferences, packs bool
	dir                                                  string
}

// Reads only. Never pass local changes or opt-in payloads in a preview.
func firstRestorePreview(ctx context.Context, d cloud.Device) (*firstRestore, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return readRestoreSnapshot(ctx, d, nil)
}

var errRestoreChanging = syncclient.ErrRestoreChanging

// With both categories requested, bracket the profile read with playback
// reads. The two endpoints have independent clocks. Only changes to selected
// playback kinds can invalidate the pair. Never advance the original playback
// cursor past changes we haven't applied.
func readRestoreSnapshot(ctx context.Context, d cloud.Device, selected *firstRestore) (*firstRestore, error) {
	var sel *syncclient.RestoreSelection
	if selected != nil {
		sel = &syncclient.RestoreSelection{
			History:     selected.history,
			Progress:    selected.progress,
			Queue:       selected.queue,
			Offset:      selected.offset,
			Preferences: selected.preferences,
			Packs:       selected.packs,
		}
	}
	snap, err := syncclient.ReadRestoreSnapshot(ctx, d, sel)
	if err != nil {
		return nil, err
	}
	return &firstRestore{
		library:       snap.Library,
		extra:         snap.Extra,
		profile:       snap.Profile,
		extraFailed:   snap.ExtraFailed,
		profileFailed: snap.ProfileFailed,
	}, nil
}

func (a *app) firstRestoreRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	r := s.restore
	cancelBind := func() bool {
		if k.button("cancel-bind", "取消连接", nil, s.busy, true).Clicked() {
			s.resetDisconnected(1)
			return true
		}
		return false
	}
	if s.lastError != "" {
		k.rowOf(settingRow{label: "绑定提示", warn: true, desc: s.lastError}, func() {})
	}
	if s.rolledBack {
		k.helpRow("重新开始同步", "合并本机和云端的内容，两边都不会删除。", func() {
			if !cancelBind() {
				a.restartSyncButton(k, dir)
			}
		})
		return
	}
	if r == nil || s.summary == "" {
		k.helpRow("需要重新预览", "本机内容尚未上传。请检查连接后重新读取云端内容。", func() {
			if !cancelBind() {
				a.refreshRestoreButton(k)
			}
		})
		return
	}
	if r.scope == 0 {
		r.scope = a.currentScope()
	}
	a.scopeSwitches(k, &r.scope)
	more := "恢复播放记录和个人设置（可选）"
	if r.history || r.progress || r.queue || r.offset || r.preferences || r.packs {
		more = "恢复播放记录和个人设置（已选择）"
	}
	k.cloudSection("restore-more", more, &r.moreOpen, func() {
		a.restoreOptions(k, r)
		k.helpRow("更新预览", "重新预览会清除未确认的选择。", func() {
			if k.button("restore-cancel", "取消恢复", nil, s.busy, false).Clicked() {
				r.history, r.progress, r.queue, r.offset, r.preferences, r.packs = false, false, false, false, false, false
				r.moreOpen = false
				return
			}
			a.refreshRestoreButton(k)
		})
	})
	if r.notice != "" {
		k.rowOf(settingRow{label: "恢复提示", desc: r.notice, warn: true}, func() {})
	}
	if r.checking {
		k.row("正在核对所选内容", "尚未发送本地更改", func() {
			if k.button("restore-stop", "取消核对", nil, s.cancel == nil, false).Clicked() {
				s.cancel()
			}
		})
		return
	}
	if s.syncing {
		k.helpRow("正在同步", "正在备份并合并所选内容，请稍候。", func() {})
		return
	}
	help := "合并后自动同步，不上传音频。"
	if a.settings.autoSyncChoice() == "off" {
		help = "合并后自动同步保持关闭。"
	}
	if r.scope == scopeNeither {
		help = "本次跳过收藏和歌单。"
	}
	if a.restoreNeedsSwitch() {
		help = "将备份并切换音乐库，合并所选内容。"
	}
	k.helpRow("确认同步", help, func() {
		blocked := s.busy || s.revoked || s.summary == "" || r.packs && (a.sources.saving || a.sources.loading || a.sources.invalid || a.sources.packs.invalid)
		if cancelBind() {
			return
		}
		switchLibrary := a.restoreNeedsSwitch()
		bind := func() { r.dir = dir; a.startLibrarySync(dir, switchLibrary) }
		if switchLibrary {
			k.confirmSafe("restore-switch", "备份并切换库", blocked, bind)
		} else if k.cloudPrimary("restore-bind", "备份并同步", blocked) {
			bind()
		}
	})
}

func (a *app) refreshRestoreButton(k *settingsKit) {
	s := &a.privateCloud
	if k.button("restore-refresh", "重新预览", nil, s.busy || s.revoked, false).Clicked() {
		a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
			summary, err := previewCloudCtx(ctx, n.device)
			if err != nil {
				return err
			}
			n.summary = summary
			n.restore, err = firstRestorePreview(ctx, n.device)
			return err
		})
	}
}

func (a *app) restoreOptions(k *settingsKit, r *firstRestore) {
	s := &a.privateCloud
	choose := func(key, label, desc string, enabled bool, value *bool) {
		k.stateRow(label, desc, func() {
			if enabled {
				settingSwitch(k.context().Key("restore-"+key), value).Label(label + "开关").Disabled(s.busy).Changed()
			}
		})
	}
	if r.extraFailed {
		k.rowOf(settingRow{label: "播放数据读取失败", desc: "可重新预览，或跳过播放数据继续绑定", warn: true}, func() {})
	} else if !r.extra.Supported {
		k.stateRow("播放数据", "当前服务器不支持", func() {})
	} else {
		e := r.extra
		var history, queue, offset int
		if e.History != nil {
			history = len(e.History.Songs)
		}
		if e.Queue != nil {
			queue = len(e.Queue.Songs)
		}
		if e.LyricOffset != nil {
			offset = len(e.LyricOffset.Offsets)
		}
		progress := "无记录"
		if e.Progress != nil {
			progress = clock(time.Duration(e.Progress.PositionMS)*time.Millisecond) + " · 续播前确认"
		}
		choose("history", "恢复并同步历史", fmt.Sprintf("%d 首 · 合并去重", history), history > 0, &r.history)
		choose("progress", "恢复并同步进度", progress, e.Progress != nil, &r.progress)
		choose("queue", "恢复并同步队列", fmt.Sprintf("%d 首 · 空闲时替换", queue), queue > 0, &r.queue)
		choose("offset", "恢复并同步歌词偏移", fmt.Sprintf("%d 项 · 同曲用云端值", offset), offset > 0, &r.offset)
	}
	if r.profileFailed {
		k.rowOf(settingRow{label: "个人配置读取失败", desc: "可重新预览，或在绑定后单独恢复", warn: true}, func() {})
	} else if p := r.profile; p != nil {
		pref := "无备份"
		if p.Preferences != nil {
			pref = "备份后替换本机对应项"
		}
		choose("preferences", "恢复外观和歌词", pref, p.Preferences != nil, &r.preferences)
		matched := matchingProfilePacks(p, a.sources.packs.entries)
		choose("packs", "恢复签名包配置", fmt.Sprintf("本机匹配 %d / %d · 缺少的逐包确认", matched, len(p.Sources)), len(p.Sources) > 0, &r.packs)
	} else {
		k.stateRow("个人配置", "当前服务器不支持", func() {})
	}
}

// A restored local-only snapshot keeps a paused replica with an empty
// library ID. Replacing it needs explicit confirmation even after restart.
func (a *app) restoreNeedsSwitch() bool {
	l, s := &a.library, &a.privateCloud
	hasReplica := l.scopeLibrary != "" || l.scopePending && l.scope == scopeNeither
	return s.libraryMismatch || hasReplica && l.scopeLibrary != s.device.Library
}

func matchingProfilePacks(p *cloud.Profile, entries []sourcepack.Entry) int {
	return syncclient.MatchingProfilePacks(p, entries)
}

// History is already in the SQLite snapshot. Queue and lyric preferences
// need a separate device-local copy; these bytes never enter a cloud payload.
func (a *app) beforeFirstRestore() ([]byte, error) {
	r := a.privateCloud.restore
	if r == nil || r.dir == "" || !r.queue && !r.offset {
		return nil, nil
	}
	data := map[string]any{}
	if r.queue {
		if q, ok := a.pl.Session(); ok {
			q.Queue = persistentTracks(q.Queue)
			data["session"] = q
		}
	}
	if r.offset {
		data["shift"] = a.settings.LyricShift
		data["offsets"] = a.settings.CloudLyricOffsets
	}
	return json.Marshal(data)
}

func (a *app) applyFirstRestore() {
	s := &a.privateCloud
	r := s.restore
	s.restore = nil
	if r == nil || r.dir == "" || r.library != s.device.Library {
		return
	}
	a.settings.CloudSyncHistory, a.settings.CloudSyncProgress = r.history, r.progress
	a.settings.CloudSyncQueue, a.settings.CloudSyncLyricOffset = r.queue, r.offset
	if err := a.settings.saveNow(); err != nil {
		a.settings.CloudSyncHistory, a.settings.CloudSyncProgress = false, false
		a.settings.CloudSyncQueue, a.settings.CloudSyncLyricOffset = false, false
		s.lastError = "绑定已完成，未能保存同步范围。请检查写入权限并重新选择"
		return
	}
	if r.history || r.progress || r.queue || r.offset {
		s.extrasLoaded, s.extraLibrary = true, s.device.Library
		s.extrasAfter = r.extra.After
		if r.offset && len(a.localLyricOffsets()) > 0 {
			if s.extraDirty == nil {
				s.extraDirty = map[string]bool{}
			}
			s.extraDirty["lyric_offset"] = true // offsets only set here stay
		}
		a.applyCloudExtrasResult(r.extra)
	}
	if r.preferences || r.packs {
		s.profile = r.profile
	}
	if r.preferences && r.profile != nil {
		if err := restorePreferences(&a.settings, r.dir, r.profile.Preferences); err != nil {
			a.say("cloud", "外观未恢复，可在换机恢复中重试")
		} else {
			a.changed()
		}
	}
	if r.packs && r.profile != nil {
		if matchingProfilePacks(r.profile, a.sources.packs.entries) > 0 {
			layout := profileLayout(r.profile)
			a.changePack(func(store sourcepack.Store) error { return store.RestoreLayout(layout) }, "已恢复音源顺序和停用状态，缺失的包需逐个确认")
		} else {
			a.say("cloud", "请在换机恢复中核对并补齐缺少的签名包")
		}
	}
}

func backupFirstRestore(dir string, data []byte) error {
	return syncclient.BackupFirstRestore(dir, data)
}

// Verify only opted-in categories. A change to a different category must
// neither discard choices nor require another round of confirmation.
func (r firstRestore) recheck(ctx context.Context, dev cloud.Device) (*firstRestore, error) {
	snap, sel, notice, err := syncclient.RecheckRestoreSnapshot(ctx, dev, syncclient.RestoreSnapshot{
		Library:       r.library,
		Extra:         r.extra,
		Profile:       r.profile,
		ExtraFailed:   r.extraFailed,
		ProfileFailed: r.profileFailed,
	}, syncclient.RestoreSelection{
		History:     r.history,
		Progress:    r.progress,
		Queue:       r.queue,
		Offset:      r.offset,
		Preferences: r.preferences,
		Packs:       r.packs,
	})
	if err != nil {
		return nil, err
	}
	r.extra = snap.Extra
	r.profile = snap.Profile
	r.history, r.progress, r.queue, r.offset = sel.History, sel.Progress, sel.Queue, sel.Offset
	r.preferences, r.packs = sel.Preferences, sel.Packs
	r.checking = false
	r.notice = notice
	if notice != "" {
		r.dir = ""
	}
	return &r, nil
}

func (a *app) startLibrarySync(dir string, switchLib bool) {
	s := &a.privateCloud
	r := s.restore
	if !s.pendingBind || r == nil || r.dir == "" || !(r.history || r.progress || r.queue || r.offset || r.preferences || r.packs) {
		a.startVerifiedLibrarySync(dir, switchLib)
		return
	}
	if s.busy || s.revoked || s.device.Token == "" || a.library.commands == nil {
		return
	}
	dev, gen, original := s.device, s.gen, *r
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.busy, s.cancel = true, cancel
	r.checking, r.notice = true, ""
	go func() {
		next, err := original.recheck(ctx, dev)
		a.cloudPost(func() {
			defer cancel()
			if !s.owns(dev, gen) {
				return
			}
			s.busy, s.cancel = false, nil
			r.checking = false
			if s.restore != r || !s.pendingBind || s.revoked {
				return
			}
			switch {
			case ctx.Err() == context.Canceled:
				r.notice = "已取消核对，选择已保留，尚未绑定。"
			case errors.Is(err, cloud.ErrUnauthorized):
				a.noteCloudError(err)
			case errors.Is(err, errRestoreChanging):
				r.notice = errRestoreChanging.Error()
			case err != nil || ctx.Err() != nil:
				r.notice = "暂时无法核对云端内容，选择已保留。请检查连接后再次确认，或取消勾选后继续。"
			default:
				s.restore = next
				if next.notice == "" {
					a.startVerifiedLibrarySync(dir, switchLib)
				}
			}
		})
	}()
}
