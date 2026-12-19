package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func portablePreferences(s settings) *cloud.Preferences {
	return &cloud.Preferences{Appearance: s.Appearance, Motion: s.Motion, LiquidGlass: s.LiquidGlass, GlobalGlass: s.GlobalGlass, SidebarGlass: s.SidebarGlass, MainGlass: s.MainGlass, GlassPanels: s.GlassPanels, LyricTrans: s.LyricTrans, LyricBlur: s.LyricBlur}
}
func portablePacks(entries []sourcepack.Entry) []cloud.ProfileSource {
	out := make([]cloud.ProfileSource, 0, len(entries))
	for _, e := range entries {
		item := cloud.ProfileSource{ID: e.ID, Fingerprint: e.Fingerprint, Enabled: e.Enabled}
		for _, c := range e.Sources {
			item.Children = append(item.Children, cloud.ProfileChild{ID: c.ID, Enabled: c.Source.Enabled})
		}
		out = append(out, item)
	}
	return out
}

func restorePreferences(s *settings, dir string, p *cloud.Preferences) error {
	if p == nil {
		return errors.New("未找到个人偏好")
	}
	if err := (cloud.Profile{Preferences: p}).Validate(); err != nil {
		return err
	}
	b, err := json.Marshal(portablePreferences(*s))
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "before-appearance-*.json")
	if err != nil {
		return err
	}
	_, err = file.Write(b)
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	next := *s
	next.Appearance, next.Motion = p.Appearance, p.Motion
	next.LiquidGlass, next.GlobalGlass, next.SidebarGlass, next.MainGlass, next.GlassPanels = p.LiquidGlass, p.GlobalGlass, p.SidebarGlass, p.MainGlass, p.GlassPanels
	next.LyricTrans, next.LyricBlur = p.LyricTrans, p.LyricBlur
	if err = next.save(); err != nil {
		return err
	}
	*s = next
	return nil
}

func (a *app) profileSettings(k *settingsKit, dir string) {
	s := &a.privateCloud
	k.group("换机恢复", func() {
		k.row("个人配置", "只在确认后保存所选项目，不上传账号、地址、路径或播放链接", func() {
			if k.button("profile-fetch", "读取预览", nil, s.busy, false).Clicked() {
				s.profile = nil
				a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
					p, err := n.device.LoadProfile(ctx)
					if err == nil {
						n.profile = &p
					}
					return err
				})
			}
		})
		if s.profile == nil {
			return
		}
		p := *s.profile
		save := func(next cloud.Profile) {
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
			k.confirm("save-prefs", "保存到云端", s.busy, func() { p.Preferences = portablePreferences(a.settings); save(p) })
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
				k.confirm("restore-prefs", "备份并恢复", s.busy, func() {
					if restorePreferences(&a.settings, dir, prefs) != nil {
						a.say("cloud", "无法备份或保存偏好，已取消恢复")
						return
					}
					a.changed()
					a.say("cloud", "已恢复外观和歌词偏好")
				})
			})
		}
		entries := a.sources.packs.entries
		blocked := s.busy || a.sources.saving || a.sources.loading || a.sources.packs.invalid || a.sources.invalid
		k.row("音源包顺序与启停", "仅保存已签名包的标识、发布者指纹和开关，不上传包文件", func() {
			k.confirm("save-layout", "保存到云端", blocked || len(entries) == 0, func() { p.Sources = portablePacks(entries); save(p) })
		})
		if len(p.Sources) > 0 {
			var layout []sourcepack.Layout
			for _, src := range p.Sources {
				for _, local := range entries {
					if src.ID != local.ID || src.Fingerprint != local.Fingerprint {
						continue
					}
					l := sourcepack.Layout{ID: src.ID, Fingerprint: src.Fingerprint}
					for _, c := range src.Children {
						l.Children = append(l.Children, sourcepack.Switch{ID: c.ID, Enabled: src.Enabled && c.Enabled})
					}
					layout = append(layout, l)
				}
			}
			k.rowOf(settingRow{label: "恢复音源配置", keep: true, desc: fmt.Sprintf("匹配 %d / %d 个包。跳过缺失或发布者不同的包。保留本机停用，恢复后请手动启用需要的音源", len(layout), len(p.Sources))}, func() {
				k.confirm("restore-layout", "备份并合并", blocked || len(layout) == 0, func() {
					a.changePack(func(store sourcepack.Store) error { return store.RestoreLayout(layout) }, "已合并音源顺序和停用状态")
				})
			})
		}
		k.row("关闭预览", "已保存或恢复的项目会保留", func() {
			if k.button("close-profile", "关闭", nil, s.busy, false).Clicked() {
				s.profile = nil
			}
		})
	})
}
