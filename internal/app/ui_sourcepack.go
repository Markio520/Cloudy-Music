package app

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func (a *app) packRows(k *settingsKit) {
	k.group("音源包", func() {
		a.packListRows(k)
	})
}

func (a *app) packListRows(k *settingsKit) {
	s := &a.sources
	if s.packs.invalid {
		k.rowOf(settingRow{label: "无法读取音源包", desc: "请检查 sourcepacks.json 的内容和权限", warn: true}, func() {
			if k.button("pack-reload", "重新读取", nil, s.saving, false).Clicked() {
				a.reloadSources()
			}
		})
		return
	}
	for _, e := range s.packs.entries {
		action, state := "启用", "已停用"
		if e.Enabled {
			action, state = "停用", "已启用"
		}
		conflict := manualPackConflict(s.config, e.Sources)
		if conflict {
			state = "与手动音源冲突"
		}
		actions := []string{"查看权限…"}
		if !conflict || e.Enabled {
			actions = append(actions, action)
		}
		check := s.packs.checks[e.ID]
		if e.Subscription != "" {
			if check != nil && check.cancel != nil {
				state = "正在检查"
				actions = append(actions, "取消检查")
			} else if check != nil && check.pending.ID != "" {
				state = "等待授权"
				actions = append(actions, "审核更新…")
			} else {
				if check != nil && check.failures > 0 {
					state = "检查失败"
				}
				actions = append(actions, "检查更新…")
			}
		}
		if e.CanRollback && !manualPackConflict(s.config, e.Alternate) {
			actions = append(actions, "回滚到上一版")
		}
		actions = append(actions, "卸载…")
		name := e.Source.Name
		if e.Format == 2 {
			name = e.ID
		}
		entry := e
		label := packLabel(name) + " · " + e.Version
		// Only surface non-trivial status text inline; the switch already communicates on/off.
		desc := ""
		if state != "已启用" && state != "已停用" {
			desc = state
		}
		tip := e.ID + "\n" + state + "\n右键点击可查看子源、权限或卸载"
		hasChildren := e.Format == 2 && !conflict && len(e.Sources) > 0
		open := hasChildren && (s.packOpen[e.ID] || k.searching)
		meta := "v" + e.Version
		var toggleChildren func()
		if hasChildren {
			toggleChildren = func() {
				if s.packOpen == nil {
					s.packOpen = make(map[string]bool)
				}
				s.packOpen[entry.ID] = !s.packOpen[entry.ID]
			}
			count := 0
			for _, child := range e.Sources {
				if child.Source.Enabled {
					count++
				}
			}
			if desc == "" {
				desc = fmt.Sprintf("已选 %d / %d", count, len(e.Sources))
			}
		}
		packMenu := func() [][]menuAction {
			var mainActions []menuAction
			if hasChildren {
				childLabel := fmt.Sprintf("查看子源（%d）", len(entry.Sources))
				if open {
					childLabel = fmt.Sprintf("收起子源（%d）", len(entry.Sources))
				}
				title := "展开来源"
				if open {
					title = "收起来源"
				}
				mainActions = append(mainActions, menuAction{label: childLabel, title: title, note: fmt.Sprint(len(entry.Sources)), icon: iconQueue, do: toggleChildren})
			}
			for _, act := range actions {
				act := act
				if act == "卸载…" {
					continue
				}
				mainActions = append(mainActions, menuAction{
					label: act, icon: sourceActionIcon(act),
					do: func() {
						if s.saving {
							return
						}
						switch act {
						case "查看权限…":
							s.openPack("details", entry.Preview)
						case "取消检查":
							check.stop()
							check.retry = time.Now().Add(24 * time.Hour)
						case "审核更新…":
							s.openPack("install", check.pending)
						case "检查更新…":
							a.previewPack(false, entry.Subscription, entry.ID)
						case "回滚到上一版":
							a.changePack(func(store sourcepack.Store) error { return store.Rollback(entry.ID) }, "已回滚音源包")
						default:
							a.changePack(func(store sourcepack.Store) error { return store.SetEnabled(entry.ID, !entry.Enabled) }, "已"+action+"音源包")
						}
					},
				})
			}
			mainActions = append(mainActions, menuAction{
				label: "卸载…", icon: iconTrash,
				danger: true,
				do: func() {
					if !s.saving {
						s.openPack("remove", entry.Preview)
					}
				},
			})
			return [][]menuAction{mainActions}
		}
		k.rowOf(settingRow{label: label, desc: desc, keep: desc != "", tip: tip, menu: packMenu, title: packLabel(name), meta: meta, expanded: open, activate: toggleChildren}, func() {
			on := entry.Enabled
			switchDisabled := s.saving || (conflict && !entry.Enabled)
			if settingSwitch(k.context().Key("pack-on-"+entry.ID), &on).Label("音源包开关 " + entry.ID).Disabled(switchDisabled).Changed() {
				nextAction := "启用"
				if !on {
					nextAction = "停用"
				}
				a.changePack(func(store sourcepack.Store) error { return store.SetEnabled(entry.ID, on) }, "已"+nextAction+"音源包")
			}
		})
		if e.Subscription != "" {
			tip := "每天检查一次，新增来源或权限需再次确认"
			if e.LastSuccess > 0 {
				tip += "。上次成功 " + time.Unix(e.LastSuccess, 0).Format("2006-01-02 15:04")
			}
			if e.RolledBack {
				tip = "已回滚，暂停自动检查。手动更新后恢复"
			}
			on := e.Auto
			k.sub("自动检查 · "+packLabel(name), tip, true, func() {
				if settingSwitch(k.context().Key("auto-"+entry.ID), &on).Label("自动检查 " + entry.ID).Disabled(s.saving).Changed() {
					a.changePack(func(store sourcepack.Store) error { return store.SetAuto(entry.ID, on) }, "已保存检查设置")
				}
			})
		}
		if open {
			for i, child := range e.Sources {
				a.packChild(k, e, i, child)
			}
		}
	}
}

func (a *app) packPanel(c *ui.Context, panel ui.Element, ink paneInk, w, h float32) {
	s := &a.sources
	d := &s.packs.dialog
	p := d.preview
	title, sub, button := "音源包权限", "请通过独立渠道核对发布者的完整公钥指纹。", ""
	var diff []string
	switch d.mode {
	case "profile-fetch":
		title, sub, button = "核对云端音源包", "从已绑定的私人云读取签名包，未确认前不会安装。", "重试"
	case "profile-install":
		title, sub, button = "补齐音源包", "发布者匹配。请核对完整指纹、来源和权限。", "备份并安装"
	case "json-url":
		title, sub, button = "从链接导入音源", "填写 JSON 配置的 HTTPS 直链。本机可用 HTTP。", "预览"
	case "json-review":
		title, sub, button = "导入音源", fmt.Sprintf("将添加 %d 个手动音源，默认停用。重复或无效的项目会跳过。", len(d.manual)), "确认导入"
	case "subscribe":
		title, sub, button = "订阅音源包", "填写 HTTPS 直链，本机可用 HTTP。自动检查默认关闭。", "预览"
	case "remove":
		title, sub, button = "卸载音源包？", "", "确认卸载"
	case "install":
		title, button = "安装音源包", "已核对指纹，安装"
		for _, e := range s.packs.entries {
			if e.ID == p.ID {
				title, button = "更新音源包", "已核对指纹，更新"
				diff = p.Changes(e.Preview)
				if len(diff) > 0 {
					title, button = "音源包需要新权限", "同意权限并更新"
				}
			}
		}
	}
	width := float32(528)
	if d.mode == "remove" {
		width = 432
	}
	panel.Width(min(width, w-40)).TextColor(ink.text).Label(title)
	a.dialogPane(panel, 26, false)
	checkingProfile := d.mode == "profile-install" && a.privateCloud.profileCheck != nil
	canCancel := !s.saving || d.mode == "subscribe" || d.mode == "json-url" || d.mode == "profile-fetch"
	closeDialog := func() {
		if canCancel {
			if checkingProfile {
				a.privateCloud.profileCheck.cancel()
			}
			if s.packs.cancelPreview != nil {
				s.packs.cancelPreview()
			}
			if check := s.packs.checks[p.ID]; d.mode == "install" && check != nil {
				check.pending = sourcepack.Preview{}
				check.retry = time.Now().Add(24 * time.Hour)
			}
			s.open = false
		}
	}
	panel.Children(func() {
		dialogHeader(c, ink, title, sub, closeDialog)
		if d.mode == "remove" {
			ui.Column(c).Padding(0, 28).Gap(13).Children(func() {
				a.packIdentity(c, ink, p)
				ui.Text(c, "将移除包内来源、订阅、信任记录和回滚副本。\n已下载的歌曲会保留。").FontSize(13).TextColor(ink.muted).LineHeight(1.55)
			})
		} else if d.mode == "profile-fetch" {
			ui.Text(c, d.restore.item.ID).Margin(4, 28).FontSize(14)
		} else if d.mode == "json-url" {
			ui.Column(c).Padding(4, 28).Children(func() { a.sourceField(c, ink, 0, "JSON 直链", "音源链接", "https://…", &d.address) })
		} else if d.mode == "json-review" {
			ui.Scroll(c.Key("json-info")).Height(min(max(96, float32(len(d.manual))*72), 280, max(96, h-218))).Padding(4, 28).Gap(8).Children(func() {
				for _, source := range d.manual {
					u, err := url.Parse(source.Endpoint)
					host := ""
					if err == nil {
						host = u.Scheme + "://" + u.Host
					}
					ui.Text(c, source.Name+" · "+source.Type).FontSize(14).FontWeight(600)
					ui.Text(c, host).FontSize(13).TextColor(ink.muted)
				}
			})
		} else if d.mode == "subscribe" {
			ui.Column(c).Padding(4, 28).Children(func() { a.sourceField(c, ink, 0, "订阅直链", "订阅地址", "https://…", &d.address) })
		} else {
			ui.Scroll(c.Key("pack-info")).Height(min(434, max(115, h-218))).Padding(2, 28, 6, 28).Gap(10).Children(func() {
				a.packIdentity(c, ink, p)
				for _, line := range diff {
					ui.Text(c, line).FontSize(13).LineHeight(1.5).TextColor(dangerColor)
				}
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "发布者指纹 · SHA-256").FontSize(12.5).FontWeight(600).TextColor(ink.muted).Grow(1)
					if textLink(c.Key("copy-fingerprint"), "复制指纹", a.pal.accent).Clicked() {
						if copyText(p.Fingerprint) == nil {
							a.say("sources", "已复制发布者指纹")
						} else {
							a.say("sources", "无法复制指纹")
						}
					}
				})
				fingerprintBlock(c, ink, p.Fingerprint)
				if p.Subscription != "" {
					ui.Text(c, "订阅地址  "+p.Subscription).FontSize(12.5).LineHeight(1.5).TextColor(ink.muted)
				}
				ui.Text(c, "来源与权限").FontSize(12.5).FontWeight(600).TextColor(ink.muted).Margin(4, 0, 0, 0)
				ui.Column(c).Radius(12).Background(ink.hover).Children(func() {
					for i, child := range p.Sources {
						if i != 0 {
							ui.Box(c).Height(1).Margin(0, 14).Background(ink.line)
						}
						ui.Column(c).Padding(11, 14).Gap(4).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, child.Source.Name).FontSize(14).FontWeight(600).Grow(1).MinWidth(0)
								ui.Text(c, strings.Join(child.Codecs, " / ")).FontSize(12).TextColor(ink.muted).Shrink(1)
							})
							ui.Text(c, child.Origin+"  ·  "+child.ID).FontSize(12).TextColor(ink.muted).LineHeight(1.4)
							ui.Text(c, permissionLabels(child)).FontSize(12.5).LineHeight(1.5)
						})
					}
				})
				ui.Text(c, "搜索和解析歌曲时，会将搜索词或曲目信息发送到上述来源。").FontSize(12.5).TextColor(ink.muted).LineHeight(1.45)
				if d.mode == "profile-install" {
					ui.Text(c, "按备份顺序添加，默认停用，不改变其他音源开关。").FontSize(12.5).TextColor(ink.muted)
				} else if d.mode == "install" {
					ui.Text(c, "新安装默认停用，更新保留启停状态。").FontSize(12.5).TextColor(ink.muted)
				}
			})
		}
		if checkingProfile {
			ui.Text(c, "正在核对云端版本…").Margin(4, 28).FontSize(12.5)
		} else if s.saving {
			ui.Text(c, "正在处理…").Margin(4, 28).FontSize(12.5)
		} else if s.message != "" {
			ui.Text(c, s.message).Margin(4, 28).FontSize(12.5).TextColor(dangerColor)
		}
		dialogFooter(c, func() {
			cancelLabel := "取消"
			if len(diff) > 0 {
				cancelLabel = "拒绝更新"
			}
			if button == "" {
				cancelLabel = "关闭详情"
			}
			if settingButton(c.Key("pack-cancel"), ink, cancelLabel, nil, !canCancel, false).Clicked() {
				closeDialog()
			}
			if button == "" {
				return
			}
			if d.mode == "remove" {
				if dangerButton(c.Key("pack-remove"), button, nil, s.saving).Clicked() {
					a.changePack(func(store sourcepack.Store) error { return store.Uninstall(p.ID) }, "已卸载音源包")
				}
			} else if primaryButton(c.Key("pack-"+d.mode), button, nil, a.pal, s.saving || checkingProfile).Clicked() {
				if d.mode == "profile-fetch" {
					a.previewProfilePack(d.restore)
				} else if d.mode == "profile-install" {
					a.confirmProfilePack(d.restore, p)
				} else if d.mode == "json-url" {
					a.previewJSON("", d.address)
				} else if d.mode == "json-review" {
					s.open = false
					a.appendSources(d.manual)
				} else if d.mode == "subscribe" {
					a.previewPack(false, d.address, "")
				} else {
					a.confirmPack(p)
				}
			}
		})
	})
}
func packLabel(name string) string {
	if r := []rune(name); len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return name
}
func (a *app) packIdentity(c *ui.Context, ink paneInk, p sourcepack.Preview) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(13, 14).Radius(13).Background(ink.hover).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Center().Shrink(0).Background(a.pal.accent.Alpha(.11)).Children(func() {
			ui.Icon(c, iconWave).Size(20, 20).TextColor(a.pal.accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			name := p.ID
			if p.Format == 1 && p.Source.Name != "" {
				name = p.Source.Name
			}
			ui.Text(c, name).FontSize(14.5).FontWeight(600).LineHeight(1.35)
			label := fmt.Sprintf("版本 %s   ·   %d 个来源", p.Version, len(p.Sources))
			if name != p.ID {
				label += "   ·   " + p.ID
			}
			ui.Text(c, label).FontSize(12.5).TextColor(ink.muted).LineHeight(1.35)
		})
	})
}

func fingerprintBlock(c *ui.Context, ink paneInk, hash string) {
	if len(hash) == 64 {
		hash = hash[:32] + "\n" + hash[32:]
	}
	ui.Box(c).Radius(10).Padding(9, 14).Background(ink.hover).Children(func() {
		ui.Text(c, hash).Font("Cascadia Mono, Consolas, monospace").FontSize(13).LineHeight(1.55)
	})
}

func packPermissions(c sourcepack.Child) string {
	return permissionLabels(c) + " · " + strings.Join(c.Codecs, " / ")
}
func permissionLabels(c sourcepack.Child) string {
	var labels []string
	for _, op := range c.Permissions {
		labels = append(labels, sourcepack.PermissionName(op))
	}
	return strings.Join(labels, "、")
}

func (a *app) packChild(k *settingsKit, e sourcepack.Entry, i int, c sourcepack.Child) {
	s := &a.sources
	key := e.ID + "." + c.ID
	action, state := "启用子源", ""
	if c.Source.Enabled {
		action = "停用子源"
	}
	actions := []string{action}
	if slices.Contains(c.Permissions, "check") {
		actions = append(actions, "测试连接")
	}
	if c.Source.Enabled && slices.Contains(c.Permissions, "search") && slices.Contains(c.Permissions, "resolve") {
		actions = append(actions, "测试完整解码")
	}
	if i > 0 {
		actions = append(actions, "上移")
	}
	if i+1 < len(e.Sources) {
		actions = append(actions, "下移")
	}
	index := -int(customsource.GlobalID(key, "check"))
	if result := s.status[index]; result != "" {
		state = result
	}
	run := func(j int) {
		if s.saving {
			return
		}
		switch actions[j] {
		case "测试连接":
			s.stopTest()
			ctx, cancel := context.WithCancel(context.Background())
			s.cancel = cancel
			post, timeout := s.post, s.config.TimeoutMS
			if s.status == nil {
				s.status = map[int]string{}
			}
			s.status[index] = "测试中…"
			go func() {
				err := customsource.CheckSource(ctx, c.Source, timeout)
				post(func() {
					if ctx.Err() != nil {
						return
					}
					s.status[index] = "连接正常"
					if err != nil {
						s.status[index] = "连接失败"
					}
					s.stopTest()
				})
			}()
		case "测试完整解码":
			a.checkFullSpec(index, c.Source)
		case "上移", "下移":
			delta := 1
			if actions[j] == "上移" {
				delta = -1
			}
			a.changePack(func(store sourcepack.Store) error { return store.Move(e.ID, c.ID, delta) }, "已调整子源顺序")
		default:
			a.changePack(func(store sourcepack.Store) error { return store.SetChild(e.ID, c.ID, !c.Source.Enabled) }, "已"+action)
		}
	}
	menu := func() [][]menuAction {
		items := make([]menuAction, 0, len(actions))
		for j, label := range actions {
			items = append(items, menuAction{label: label, icon: sourceActionIcon(label), do: func() { run(j) }})
		}
		return [][]menuAction{items}
	}
	k.rowOf(settingRow{label: "管理子源 " + key, title: packLabel(c.Source.Name), desc: state, sub: true, keep: state != "", menu: menu, tip: c.Source.Name + "\n" + c.Origin + "\n" + packPermissions(c)}, func() {
		on := c.Source.Enabled
		if settingSwitch(k.context().Key("child-on-"+key), &on).Label("子源开关 " + key).Disabled(s.saving).Changed() {
			nextAction := "启用子源"
			if !on {
				nextAction = "停用子源"
			}
			a.changePack(func(store sourcepack.Store) error { return store.SetChild(e.ID, c.ID, on) }, "已"+nextAction)
		}
	})
}
