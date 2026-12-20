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
		k.stateRow(label, desc, func() {
			if settingSwitch(k.context().Key("scope-"+key), b).Label(label + "开关").Disabled(a.privateCloud.busy).Changed() {
				*choice = selectedScope(likes, lists)
			}
		})
	}
	row("likes", "同步收藏", "合并两端的喜欢，保留本机播放来源", &likes)
	row("playlists", "同步歌单", "包含歌曲顺序和原始导入清单", &lists)
}

func (a *app) boundScopeRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	if s.libraryMismatch || s.revoked {
		return
	}
	k.stateRow("音乐库同步范围", a.currentScope().label(), func() {
		if k.button("edit-scope", "调整范围…", nil, s.busy || s.scopeDraft != 0, false).Clicked() {
			s.scopeDraft = a.currentScope()
		}
	})
	if s.scopeDraft == 0 {
		return
	}
	a.scopeSwitches(k, &s.scopeDraft)
	k.stateRow("暂停的项目", "保留两端内容，重新开启后合并", func() {})
	k.row("保存同步范围", "先备份，再同步所选内容。关闭后两端已保存的内容不会删除，重新开启时合并后续更改。网络失败时保留选择。", func() {
		if k.button("cancel-scope", "取消调整", nil, s.busy, false).Clicked() {
			s.scopeDraft = 0
			return
		}
		if k.button("apply-scope", "备份并应用", nil, s.busy || s.scopeDraft == a.currentScope(), false).Clicked() {
			choice := s.scopeDraft
			s.scopeDraft = 0
			a.startSyncChoice(dir, false, &choice)
		}
	})
}
