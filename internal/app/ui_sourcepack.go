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
		k.row("本机音源包", "选择或拖入已签名的 .cloudysource 文件", func() {
			if k.button("pack-file", "导入音源包…", nil, s.saving, false).Clicked() {
				a.previewPack(true, "", "")
			}
		})
		k.row("订阅音源包", "通过直链安装，自动检查默认关闭", func() {
			if k.button("pack-url", "添加订阅…", nil, s.saving, false).Clicked() {
				s.openPack("subscribe", sourcepack.Preview{})
			}
		})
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
			k.row(packLabel(name)+" · "+e.Version, e.ID, func() {
				k.menu("pack-"+e.ID, "管理音源包 "+e.ID, state, actions, func(i int) {
					if s.saving {
						return
					}
					switch actions[i] {
					case "查看权限…":
						s.openPack("details", e.Preview)
					case "卸载…":
						s.openPack("remove", e.Preview)
					case "取消检查":
						check.stop()
						check.retry = time.Now().Add(24 * time.Hour)
					case "审核更新…":
						s.openPack("install", check.pending)
					case "检查更新…":
						a.previewPack(false, e.Subscription, e.ID)
					case "回滚到上一版":
						a.changePack(func(store sourcepack.Store) error { return store.Rollback(e.ID) }, "已回滚音源包")
					default:
						a.changePack(func(store sourcepack.Store) error { return store.SetEnabled(e.ID, !e.Enabled) }, "已"+action+"音源包")
					}
				})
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
				k.row("自动检查 · "+packLabel(name), tip, func() {
					if settingSwitch(k.context().Key("auto-"+e.ID), &on).Label("自动检查 " + e.ID).Disabled(s.saving).Changed() {
						a.changePack(func(store sourcepack.Store) error { return store.SetAuto(e.ID, on) }, "已保存检查设置")
					}
				})
			}
			if e.Format == 2 && !conflict {
				for i, child := range e.Sources {
					a.packChild(k, e, i, child)
				}
			}
		}
	})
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
		title, sub, button = "卸载音源包？", "将移除订阅、信任记录和回滚副本，保留已下载的歌曲。", "确认卸载"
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
	panel.Width(min(528, w-40)).TextColor(ink.text).Label(title)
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
		if d.mode == "profile-fetch" {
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
			ui.Scroll(c.Key("pack-info")).Height(min(396, max(96, h-218))).Padding(4, 28).Gap(8).Children(func() {
				ui.Text(c, p.ID+" · "+p.Version).FontSize(14).FontWeight(600)
				ui.Text(c, "公钥指纹 · SHA-256").FontSize(12.5).TextColor(ink.muted)
				ui.Text(c, p.Fingerprint[:32]+"\n"+p.Fingerprint[32:]).FontSize(14).LineHeight(1.5)
				for _, line := range diff {
					ui.Text(c, line).FontSize(13).LineHeight(1.5).TextColor(dangerColor)
				}
				for _, child := range p.Sources {
					ui.Text(c, child.Source.Name+" · "+child.ID+"\n"+child.Origin).FontSize(13).LineHeight(1.5)
					ui.Text(c, packPermissions(child)).FontSize(12.5).TextColor(ink.muted)
				}
				ui.Text(c, "搜索与解析会向所列来源发送搜索词或曲目信息。").FontSize(12.5)
				if p.Subscription != "" {
					ui.Text(c, "订阅  "+p.Subscription).FontSize(13)
				}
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
	if r := []rune(name); len(r) > 18 {
		return string(r[:17]) + "…"
	}
	return name
}
func packPermissions(c sourcepack.Child) string {
	var labels []string
	for _, op := range c.Permissions {
		labels = append(labels, sourcepack.PermissionName(op))
	}
	return strings.Join(labels, "、") + " · " + strings.Join(c.Codecs, " / ")
}

func (a *app) packChild(k *settingsKit, e sourcepack.Entry, i int, c sourcepack.Child) {
	s := &a.sources
	key := e.ID + "." + c.ID
	action, state := "启用子源", "已停用"
	if c.Source.Enabled {
		action, state = "停用子源", "已启用"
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
		state = result + " · " + state
	}
	k.row(fmt.Sprintf("%d. %s", i+1, packLabel(c.Source.Name)), c.Source.Name+"\n"+c.Origin+"\n"+packPermissions(c), func() {
		k.menu("child-"+key, "管理子源 "+key, state, actions, func(j int) {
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
		})
	})
}
