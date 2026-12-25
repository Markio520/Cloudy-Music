package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func portablePreferences(s settings) *cloud.Preferences {
	return &cloud.Preferences{Appearance: s.Appearance, Motion: s.Motion, LiquidGlass: s.LiquidGlass, GlobalGlass: s.GlobalGlass, SidebarGlass: s.SidebarGlass, MainGlass: s.MainGlass, GlassPanels: s.GlassPanels, LyricTrans: s.LyricTrans, LyricBlur: s.LyricBlur, LyricDisplayMode: lyricDisplayMode(s)}
}

func lyricDisplayMode(s settings) string {
	switch {
	case s.LyricTrans:
		return "bilingual"
	case s.LyricRoman:
		return "roman"
	}
	return "original"
}

// preferencesFor is what this device saves over prior. Showing only the
// translation exists on phones alone: here it looks the same as bilingual, so
// saving from here must not turn it into that.
func preferencesFor(s settings, prior *cloud.Preferences) *cloud.Preferences {
	p := portablePreferences(s)
	if prior != nil && prior.LyricDisplayMode == "translation" && p.LyricDisplayMode == "bilingual" {
		p.LyricDisplayMode = prior.LyricDisplayMode
	}
	return p
}
func portablePacks(entries []sourcepack.Entry) []cloud.ProfileSource {
	return syncclient.PortablePacks(entries)
}

func restorePreferences(s *settings, dir string, p *cloud.Preferences) error {
	if err := syncclient.ValidatePreferences(p); err != nil {
		return err
	}
	b, err := json.Marshal(portablePreferences(*s))
	if err != nil {
		return err
	}
	backupPath := filepath.Join(dir, "backups", "before-appearance-"+cloud.ID()+".json")
	if err := syncclient.WriteFileAtomic(backupPath, b, 0600); err != nil {
		return err
	}
	next := *s
	next.Appearance, next.Motion = p.Appearance, p.Motion
	next.LiquidGlass, next.GlobalGlass, next.SidebarGlass, next.MainGlass, next.GlassPanels = p.LiquidGlass, p.GlobalGlass, p.SidebarGlass, p.MainGlass, p.GlassPanels
	next.LyricTrans, next.LyricBlur = p.LyricTrans, p.LyricBlur
	if p.LyricDisplayMode != "" {
		next.LyricRoman = p.LyricDisplayMode == "roman"
	}
	if err = next.saveNow(); err != nil {
		return err
	}
	*s = next
	return nil
}

func (a *app) profileSettings(k *settingsKit, dir string) {
	s := &a.privateCloud

	if check := s.profileCheck; check != nil {
		k.row("正在核对云端版本", "仅检查所选预览是否仍然有效", func() {
			if k.button("profile-cancel-check", "取消核对", nil, false, false).Clicked() {
				check.cancel()
			}
		})
	} else if s.profileNotice != "" {
		k.rowOf(settingRow{label: "恢复提示", desc: s.profileNotice, warn: true}, func() {})
	}
	k.row("个人配置", "只在确认后保存所选项目，不上传账号、地址、路径或播放链接", func() {
		if k.button("profile-fetch", "读取预览", nil, s.busy, false).Clicked() {
			a.loadProfilePreview()
		}
	})
	if s.profile == nil {
		return
	}
	preview := s.profile
	p := *preview
	save := func(next cloud.Profile) {
		s.profileNotice = ""
		a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
			result, err := n.device.SaveProfile(ctx, next)
			if err == nil {
				n.profile = &result
			}
			return err
		})
	}
	k.stateRow("云端版本", fmt.Sprintf("%d · %d 个音源包", p.Version, len(p.Sources)), func() {})
	k.row("外观和歌词", "保存本机主题、玻璃、动效、歌词翻译与模糊设置，将替换云端对应项", func() {
		k.confirmSafe("save-prefs", "保存到云端", s.busy, func() { p.Preferences = preferencesFor(a.settings, p.Preferences); save(p) })
	})
	if prefs := p.Preferences; prefs != nil {
		theme := map[string]string{"dark": "深色", "light": "浅色"}[prefs.Appearance]
		if theme == "" {
			theme = "跟随系统"
		}
		motion := map[string]string{"off": "关闭", "lite": "精简"}[prefs.Motion]
		if motion == "" {
			motion = "完整"
		}
		k.row("恢复外观和歌词", fmt.Sprintf("%s · 动效%s。先备份本机偏好，再替换对应项", theme, motion), func() {
			k.confirmSafe("restore-prefs", "备份并恢复", s.busy, func() {
				before := *portablePreferences(a.settings)
				a.confirmBoundProfile(preview, nil, func() {
					if before != *portablePreferences(a.settings) {
						s.profileNotice = "核对期间本机偏好已变化。已保留本机修改，请重新确认。"
						return
					}
					if restorePreferences(&a.settings, dir, prefs) != nil {
						a.say("cloud", "无法备份或保存偏好，已取消恢复")
						return
					}
					a.changed()
					a.say("cloud", "已恢复外观和歌词偏好")
				})
			})
		})
	}
	entries := a.sources.packs.entries
	blocked := s.busy || a.sources.saving || a.sources.loading || a.sources.packs.invalid || a.sources.invalid
	k.row("音源包顺序与启停", "仅保存已签名包的标识、发布者指纹和开关，不上传包文件", func() {
		k.confirmSafe("save-layout", "保存到云端", blocked || len(entries) == 0, func() { p.Sources = portablePacks(entries); save(p) })
	})
	if len(p.Sources) > 0 {
		a.profileSourceRows(k, s.profile, blocked || !s.canUpload() || a.sources.open)
	}
	k.row("关闭预览", "已保存或恢复的项目会保留", func() {
		if k.secondary("close-profile", "关闭", nil, s.busy).Clicked() {
			s.profile = nil
			s.profileNotice = ""
			a.settingsView.confirming = ""
		}
	})
}

func (a *app) loadProfilePreview() {
	s := &a.privateCloud
	s.profile = nil
	s.profileNotice = ""
	a.settingsView.confirming = ""
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		p, err := n.device.LoadProfile(ctx)
		if err == nil {
			n.profile = &p
		}
		return err
	})
}
