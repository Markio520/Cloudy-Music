package app

func (a *app) currentScope() libraryScope {
	l := &a.library
	if l.scopeLibrary == a.privateCloud.device.Library && l.scope != 0 {
		return l.scope
	}
	return scopeBoth
}

func (a *app) scopeSwitches(k *settingsKit, choice *libraryScope) {
	likes, lists := choice.allows(true), choice.allows(false)
	row := func(key, label, desc string, b *bool) {
		k.row(label, desc, func() {
			if settingSwitch(k.context().Key("scope-"+key), b).Label(label + "开关").Disabled(a.privateCloud.busy).Changed() {
				*choice = selectedScope(likes, lists)
			}
		})
	}
	row("likes", "同步收藏", "合并本机和云端的收藏", &likes)
	row("playlists", "同步歌单", "保留歌曲顺序和导入记录", &lists)
}

func (a *app) boundScopeRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	if s.libraryMismatch || s.revoked {
		return
	}
	choice := s.scopeDraft
	if choice == 0 {
		choice = a.currentScope()
	}
	a.scopeSwitches(k, &choice)
	base := syncOptions{a.settings.CloudAutoSync, a.settings.CloudSyncHistory, a.settings.CloudSyncProgress, a.settings.CloudSyncQueue, a.settings.CloudSyncLyricOffset}
	draft := base
	if s.extraDraft != nil {
		draft = *s.extraDraft
	}
	option := func(key, label, desc string, v *bool) {
		k.row(label, desc, func() {
			if settingSwitch(k.context().Key("cloud-"+key), v).Label(label + "开关").Disabled(s.busy).Changed() {
				s.extraDraft = &draft
			}
		})
	}
	option("auto-sync", "自动同步", "自动更新所选内容，不上传音频文件", &draft.auto)
	option("sync-history", "同步播放历史", "合并各设备的最近播放记录", &draft.history)
	option("sync-progress", "同步播放进度", "暂停或切歌后，可在另一台设备上确认续播", &draft.progress)
	option("sync-queue", "同步播放队列", "在其他设备上接着听当前队列", &draft.queue)
	option("sync-lyric-offset", "同步歌词偏移", "同步每首歌的歌词时间调整", &draft.offset)
	libraryChanged := choice != a.currentScope()
	if !libraryChanged && draft == base {
		s.scopeDraft = 0
		s.extraDraft = nil
		return
	}
	s.scopeDraft = choice
	label, desc := "应用更改", "确认后所有同步选项一起生效。"
	if libraryChanged {
		label, desc = "备份并应用", "先备份，再同步所选内容。已保存的曲目不会删除。"
	}
	k.helpRow("保存同步范围", desc, func() {
		if k.button("cancel-scope", "取消调整", nil, s.busy, false).Clicked() {
			s.scopeDraft = 0
			s.extraDraft = nil
			return
		}
		if k.button("apply-scope", label, nil, s.busy, false).Clicked() {
			s.scopeDraft = 0
			s.extraDraft = nil
			if draft != base {
				if draft.auto != base.auto {
					a.settings.setAutoSyncChoice(draft.auto)
					if !draft.auto {
						s.stopAutoTimers()
					} else {
						a.scheduleAutoSyncPoll()
					}
				}
				anyEnabled := false
				for _, o := range []struct {
					key     string
					setting *bool
					value   bool
				}{
					{"history", &a.settings.CloudSyncHistory, draft.history},
					{"progress", &a.settings.CloudSyncProgress, draft.progress},
					{"queue", &a.settings.CloudSyncQueue, draft.queue},
					{"lyric_offset", &a.settings.CloudSyncLyricOffset, draft.offset},
				} {
					if *o.setting != o.value {
						*o.setting = o.value
						a.resetCloudExtraKind(o.key)
						if o.value {
							anyEnabled = true
						}
					}
				}
				a.changed()
				if anyEnabled && s.canUpload() {
					a.syncCloudExtras(false)
				}
			}
			if libraryChanged {
				a.startSyncChoice(dir, false, &choice)
			}
		}
	})
}

type syncOptions struct{ auto, history, progress, queue, offset bool }
