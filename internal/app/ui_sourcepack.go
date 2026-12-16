package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func (a *app) packRows(k *settingsKit) {
	s := &a.sources
	k.group("音源包", func() {
		if s.packs.invalid {
			k.rowOf(settingRow{label: "无法读取音源包", desc: "请检查 sourcepacks.json 的内容和权限", warn: true}, func() {
				if k.button("pack-reload", "重新读取", nil, s.saving, false).Clicked() {
					a.reloadSources()
				}
			})
			return
		}
		k.row("本机音源包", "选择已签名的 .cloudysource 文件安装或更新", func() {
			if k.button("pack-file", "导入音源包…", nil, s.saving, false).Clicked() {
				a.previewPack(true, "", "")
			}
		})
		k.row("订阅音源包", "通过直链安装，之后仅手动检查更新", func() {
			if k.button("pack-url", "添加订阅…", nil, s.saving, false).Clicked() {
				s.openPack("subscribe", sourcepack.Preview{})
			}
		})
		for _, e := range s.packs.entries {
			action, state := "启用", "已停用"
			if e.Enabled {
				action, state = "停用", "已启用"
			}
			conflict := manualConflict(s.config, e.Source)
			if conflict {
				state = "与手动音源冲突"
			}
			actions := []string{"查看权限…"}
			if !conflict || e.Enabled {
				actions = append(actions, action)
			}
			if e.Subscription != "" {
				actions = append(actions, "检查更新…")
			}
			if e.CanRollback && !manualConflict(s.config, e.PreviousSource) {
				actions = append(actions, "回滚到上一版")
			}
			actions = append(actions, "卸载…")
			k.row(e.Source.Name+" · "+e.Version, e.ID+"\n"+e.Origin, func() {
				k.menu("pack-"+e.ID, "管理音源包 "+e.ID, state, actions, func(i int) {
					if s.saving {
						return
					}
					switch actions[i] {
					case "查看权限…":
						s.openPack("details", e.Preview)
					case "卸载…":
						s.openPack("remove", e.Preview)
					case "检查更新…":
						a.previewPack(false, e.Subscription, e.ID)
					case "回滚到上一版":
						a.changePack(func(store sourcepack.Store) error { return store.Rollback(e.ID) }, "已回滚音源包")
					default:
						a.changePack(func(store sourcepack.Store) error { return store.SetEnabled(e.ID, !e.Enabled) }, "已"+action+"音源包")
					}
				})
			})
		}
	})
}

func (a *app) packPanel(c *ui.Context, panel ui.Element, ink paneInk, w, h float32) {
	s := &a.sources
	d := &s.packs.dialog
	p := d.preview
	title, sub, button := "音源包权限", "请通过独立渠道核对发布者的完整公钥指纹。", ""
	switch d.mode {
	case "subscribe":
		title, sub, button = "订阅音源包", "填写 HTTPS 直链，本机可用 HTTP。安装后仅在手动检查更新时访问。", "预览"
	case "remove":
		title, sub, button = "卸载音源包？", "将移除订阅、信任记录和回滚副本，保留已下载的歌曲。", "确认卸载"
	case "install":
		title, button = "安装音源包", "已核对指纹，安装"
		for _, e := range s.packs.entries {
			if e.ID == p.ID {
				title, button = "更新音源包", "已核对指纹，更新"
			}
		}
	}
	panel.Width(min(528, w-40)).TextColor(ink.text).Label(title)
	a.dialogPane(panel, 26, false)
	closeDialog := func() {
		if !s.saving || d.mode == "subscribe" {
			s.open = false
		}
	}
	panel.Children(func() {
		dialogHeader(c, ink, title, sub, closeDialog)
		if d.mode == "subscribe" {
			ui.Column(c).Padding(4, 28).Children(func() { a.sourceField(c, ink, 0, "订阅直链", "订阅地址", "https://…", &d.address) })
		} else {
			ui.Scroll(c.Key("pack-info")).Height(min(268, max(96, h-218))).Padding(4, 28).Gap(8).Children(func() {
				ui.Text(c, p.Source.Name+" · "+p.Version).FontSize(14).FontWeight(600)
				ui.Text(c, "标识  "+p.ID+"\n来源  "+p.Origin).FontSize(13).LineHeight(1.5)
				ui.Text(c, "网络权限  启用后向此来源发送搜索词和曲目信息，获取歌词、封面与音频。").FontSize(13).LineHeight(1.5)
				ui.Text(c, "公钥指纹 · SHA-256").FontSize(12.5).TextColor(ink.muted)
				ui.Text(c, p.Fingerprint[:32]+"\n"+p.Fingerprint[32:]).FontSize(14).LineHeight(1.5)
				if p.Subscription != "" {
					ui.Text(c, "订阅  "+p.Subscription).FontSize(13)
				}
				if d.mode == "install" {
					ui.Text(c, "新安装默认停用，更新保留启停状态。").FontSize(12.5).TextColor(ink.muted)
				}
			})
		}
		if s.saving {
			ui.Text(c, "正在处理…").Margin(4, 28).FontSize(12.5)
		} else if s.message != "" {
			ui.Text(c, s.message).Margin(4, 28).FontSize(12.5).TextColor(dangerColor)
		}
		dialogFooter(c, func() {
			cancelLabel := "取消"
			if button == "" {
				cancelLabel = "关闭详情"
			}
			if settingButton(c.Key("pack-cancel"), ink, cancelLabel, nil, s.saving && d.mode != "subscribe", false).Clicked() {
				closeDialog()
			}
			if button == "" {
				return
			}
			if d.mode == "remove" {
				if dangerButton(c.Key("pack-remove"), button, nil, s.saving).Clicked() {
					a.changePack(func(store sourcepack.Store) error { return store.Uninstall(p.ID) }, "已卸载音源包")
				}
			} else if primaryButton(c.Key("pack-"+d.mode), button, nil, a.pal, s.saving).Clicked() {
				if d.mode == "subscribe" {
					a.previewPack(false, d.address, "")
				} else {
					a.changePack(func(store sourcepack.Store) error { return store.Install(p, p.Fingerprint) }, "音源包已保存")
				}
			}
		})
	})
}
