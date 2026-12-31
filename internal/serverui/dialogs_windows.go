package serverui

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// dialogs shows whichever one-time result or form is waiting over the page.
func (w *window) dialogs(c *ui.Context, p palette) {
	k := w.newKit(c, p)
	defer k.release()
	switch {
	case w.code != nil:
		w.dialog(k, "invite", w.invitationHead(), w.closeInvite, func() { w.invitation(k) }, func() { w.invitationActions(k) })
	case w.creating && w.online:
		closeForm := func() { w.creating = false }
		enter := false
		w.dialog(k, "create-member", dialogHead{title: "手动创建成员", subtitle: "先创建账号，再打开成员详情添加设备。"}, closeForm,
			func() { enter = w.createMemberForm(k) }, func() { w.createMemberActions(k, enter) })
	case w.deleteID != "" && w.online:
		u, ok := w.memberByID(w.deleteID)
		if !ok || u.Admin || u.ID != w.selected {
			w.deleteID, w.deleteName = "", ""
			return
		}
		closeForm := func() { w.deleteID, w.deleteName = "", "" }
		name := userDisplayName(u)
		head := dialogHead{title: "删除「" + name + "」？"}
		if utf8.RuneCountInString(name) > 12 {
			// The name has to be read in full to be typed, so it gets its own block.
			head = dialogHead{title: "删除成员？", name: name}
		}
		w.dialog(k, "delete-member", head, closeForm, func() { w.deleteMemberForm(k, u) }, func() { w.deleteMemberActions(k, u, closeForm) })
	case w.renameDevID != "" && w.online:
		u, ok := w.memberByID(w.selected)
		var slot deviceSlot
		found := false
		if ok {
			for _, d := range w.deviceSlots() {
				if d.id == w.renameDevID {
					slot, found = d, true
					break
				}
			}
		}
		if !found {
			w.renameDevID, w.renameDevName = "", ""
			return
		}
		closeForm := func() { w.renameDevID, w.renameDevName = "", "" }
		enter := false
		w.dialog(k, "rename-device", dialogHead{title: "重命名设备", subtitle: slot.name}, closeForm,
			func() { enter = w.renameDeviceForm(k) }, func() { w.renameDeviceActions(k, u, slot.id, enter, closeForm) })
	case w.inviting && w.online:
		enter := false
		w.dialog(k, "invite-form", dialogHead{title: "邀请成员", subtitle: "为新成员创建独立的私人云空间。"}, func() { w.inviting = false },
			func() { enter = w.inviteForm(k) }, func() { w.inviteActions(k, enter) })
	case w.passwordReset != nil && (w.passwordReset.Expires <= 0 || time.Now().Unix() < w.passwordReset.Expires):
		res := w.passwordReset
		who := res.UserName
		if u, ok := w.memberByID(w.selected); ok {
			who = userDisplayName(u)
		}
		sub := "一次性有效，截止 " + time.Unix(res.Expires, 0).Local().Format("15:04:05")
		if who != "" {
			sub = who + " · " + sub
		}
		w.dialog(k, "reset", dialogHead{title: "密码重置码", subtitle: sub}, func() { w.passwordReset = nil },
			func() { w.resetCode(k) }, func() { w.resetActions(k) })
	case w.restoring() != nil:
		b := *w.restoring()
		closeForm := func() { w.confirm = "" }
		w.dialog(k, "restore", dialogHead{title: "恢复到这份备份？", subtitle: dayTime(b.ModifiedAt, "15:04:05", "2006-01-02 15:04:05") + " · " + formatBytes(b.SizeBytes)}, closeForm,
			func() { w.restoreFacts(k) }, func() { w.restoreActions(k, b) })
	}
}

// restoring is the verified backup whose restore is waiting to be confirmed.
func (w *window) restoring() *cloud.BackupInfo {
	if w.online || w.activePage() != pageBackup || w.preview.Path == "" || w.confirm != "restore"+w.preview.Path {
		return nil
	}
	return &w.preview
}

func (w *window) restoreFacts(k *kit) {
	c, p := k.ctx(), k.p
	k.boxed(p.hover, func() {
		k.fact(iconUsers, "恢复会替换所有成员的数据")
		k.fact(iconArchive, "系统将先保存当前副本")
		k.fact(iconRefresh, "在该备份之后同步过的设备会停止同步")
	})
	if missing := w.preview.MissingRecord; missing != "" {
		k.boxed(p.warn.Alpha(0.10), func() {
			ui.Text(c, "缺少恢复保护记录 "+missing).FontSize(13.5).FontWeight(700).TextColor(p.warn)
			ui.Text(c, "请先从原数据目录找回并放进当前数据目录，否则已配对的设备可能都会停止同步。").FontSize(13).TextColor(p.warn).LineHeight(1.45)
		})
	}
}

func (w *window) restoreActions(k *kit, b cloud.BackupInfo) {
	key := "restore" + b.Path
	if wide(k.action(key+"-cancel", "取消", nil, false, false)).AutoFocus().Clicked() {
		w.confirm = ""
	}
	if wide(k.solidDangerAction(key+"-confirm", "确认恢复", nil, w.busy)).Clicked() && !w.busy {
		w.confirm = ""
		w.restoreBackup(b.Path)
	}
}

func (w *window) restoreBackup(path string) {
	w.preview = cloud.BackupInfo{}
	dir := w.dir
	w.perform(func() (func(), error) {
		if _, ok, e := localStatus(dir); ok || e != nil {
			return nil, errors.New("请先停止服务")
		}
		info, e := cloud.RestoreServerBackup(dir, path, true)
		if e != nil {
			return nil, e
		}
		invalidateDiskUsageCache(dir)
		return func() { w.setNotice(restoredNotice(info)) }, nil
	})
}

// wide makes a dialog button share the footer evenly.
func wide(b ui.Element) ui.Element {
	return b.Grow(1).Height(40).Justify(ui.Center).PaddingX(8)
}

type dialogHead struct{ title, subtitle, name string }

// dialog frames body between a fixed title and fixed actions, so that the
// buttons stay in view however small the window is. Clicking the veil, the
// cross or pressing Escape calls dismiss.
func (w *window) dialog(k *kit, key string, head dialogHead, dismiss func(), body, actions func()) {
	c, p := k.ctx(), k.p
	open, closed := true, false
	width, height := c.Size()
	pad := float32(24)
	if height < 560 {
		pad = 18
	}
	ui.DialogBase(c, &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .34))
		panel.Width(min(468, width-32)).MaxHeight(height-32).Radius(22).Background(p.surface).Border(1, p.cardEdge).
			Shadow(0, 18, 48, -8, ui.RGBA(0, 0, 0, .22))
		panel.Children(func() {
			ui.Column(c).Shrink(0).Padding(pad, pad+30, 0, pad).Gap(4).Children(func() {
				ui.Text(c, head.title).FontSize(19).FontWeight(700).TextColor(p.text)
				if head.subtitle != "" {
					ui.Text(c, head.subtitle).FontSize(13).TextColor(p.muted).LineHeight(1.45)
				}
			})
			ui.Scroll(c.Key(key)).Shrink(1).MinHeight(0).Padding(12, pad).Gap(10).Children(func() {
				if head.name != "" {
					k.boxed(p.hover, func() { ui.Text(c, head.name).FontSize(14).FontWeight(700).TextColor(p.text) })
				}
				body()
			})
			ui.Row(c.Key(key+"-actions")).Shrink(0).Gap(8).Padding(10, pad, pad, pad).Draw(func(pt *ui.Painter, r ui.Rect) {
				if height < 560 {
					pt.Fill(ui.Rect{X: r.X + pad, Y: r.Y, W: r.W - 2*pad, H: 1}, p.hairline, 0)
				}
			}).Children(actions)
			// Last in the tree, so that the first field keeps the opening focus.
			cross := k.iconButton(key+"-close", "关闭对话框", iconClose, false)
			cross.Absolute().Right(pad - 10).Top(pad - 6)
			if cross.Clicked() {
				open = false
				closed = true
			}
		})
	})
	if !open || closed {
		dismiss()
	}
}

func (w *window) closeInvite() {
	w.stopInviteTimer()
	w.code = nil
	w.invite = cloud.Pairing{}
	w.inviteMeta = ""
}

func (w *window) invitationHead() dialogHead {
	sub := "单次有效，截止 " + time.Unix(w.invite.Expires, 0).Format("15:04:05")
	if !localLink(w.invite.Link) {
		sub = "手机扫码加入 · " + sub
	}
	if w.inviteMeta != "" {
		sub = w.inviteMeta + " · " + sub
	}
	return dialogHead{title: "邀请已生成", subtitle: sub}
}

func (w *window) invitation(k *kit) {
	c, p := k.ctx(), k.p
	note := func(text string) {
		ui.Text(c, text).FontSize(12.5).TextColor(p.muted).LineHeight(1.45)
	}
	base := cloud.DisplayBase(strings.SplitN(w.invite.Link, "#", 2)[0])
	pinned, local := cloud.Pinned(w.invite.Link), localLink(w.invite.Link)
	if !local {
		_, height := c.Size()
		side := float32(152)
		if height < 560 {
			side = 124
		}
		ui.Row(c).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Size(side+20, side+20).Radius(14).Background(white).Border(1, p.hairline).Center().Shrink(0).Children(func() {
				ui.Image(c, w.code).Size(side, side).Label("邀请二维码")
			})
		})
	}
	if pinned {
		note("连接同一网络，扫码或粘贴完整链接")
		note("在「我的」右上角打开扫码。六位码不含证书指纹，无法单独验证这台服务器。")
	}
	if code := w.invite.Code; code != "" && !pinned {
		if len(code) == 6 {
			ui.Row(c).Gap(6).Justify(ui.Center).Shrink(0).Label("配对码").Children(func() {
				for i, digit := range code {
					box := ui.Box(c.Key(i)).Width(40).Height(48).Radius(10).Background(p.hover).Center()
					if i == 3 {
						box.Margin(0, 0, 0, 12)
					}
					box.Children(func() {
						ui.Text(c, string(digit)).FontSize(24).FontWeight(700).TextColor(p.text)
					})
				}
			})
		} else {
			ui.Text(c, code).FontSize(24).FontWeight(700).TextColor(p.text).SingleLine()
		}
	}
	// The address is typed in by the invited person, so it is never cut short.
	ui.Row(c).Shrink(0).Gap(14).Padding(11, 14).Radius(12).Border(1, p.cardEdge).AlignItems(ui.Start).Children(func() {
		ui.Text(c, "服务器地址").FontSize(13).TextColor(p.muted).SingleLine().Shrink(0)
		ui.Text(c, base).FontSize(13.5).TextColor(p.text).Selectable().Grow(1).Shrink(1).MinWidth(0).LineHeight(1.4)
	})
	if local {
		ui.Row(c).Shrink(0).Padding(11, 14).Gap(10).Radius(12).Background(p.warn.Alpha(0.10)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "当前地址仅限本机访问").FontSize(13).FontWeight(700).TextColor(p.warn)
				ui.Text(c, "手机或其他电脑需先设置局域网或外部地址").FontSize(12.5).TextColor(p.warn).LineHeight(1.4)
			})
			if k.action("invite-connection", "设置连接方式", nil, w.busy, false).Clicked() {
				w.openHelpShortcut()
			}
		})
	}
}

func (w *window) invitationActions(k *kit) {
	if w.code == nil {
		return
	}
	if wide(k.action("copy", "复制链接", nil, false, false)).Clicked() {
		w.copyWithNotice(w.invite.Link, "已复制，请仅分享给受邀人")
	}
	if w.invite.Code != "" && !cloud.Pinned(w.invite.Link) && wide(k.action("copy-code", "复制配对码", nil, false, false)).Clicked() {
		w.copyWithNotice(w.invite.Code, "已复制 6 位配对码")
	}
	if wide(k.primaryAction("invite-done", "完成", nil, false)).Clicked() {
		w.closeInvite()
	}
}

// scheduleResetExpiry takes the code off the screen when it stops working.
func (w *window) scheduleResetExpiry(res cloud.PasswordReset) {
	if w.resetTimer != nil {
		w.resetTimer.Stop()
		w.resetTimer = nil
	}
	if w.win == nil || w.closed || res.Expires <= 0 {
		return
	}
	w.resetTimer = time.AfterFunc(max(0, time.Until(time.Unix(res.Expires, 0))), func() {
		mygo.RunOnMain(func() { w.expireReset(res.Code) })
	})
}

func (w *window) expireReset(code string) {
	if w.closed || w.passwordReset == nil || w.passwordReset.Code != code {
		return
	}
	w.passwordReset = nil
	w.setNotice("重置码已过期，请重新生成")
	if w.win != nil {
		w.win.Invalidate()
	}
}

func (w *window) resetCode(k *kit) {
	c, p := k.ctx(), k.p
	if w.passwordReset == nil {
		return
	}
	ui.Box(c).Padding(20, 14).Radius(14).Background(p.hover).Center().Children(func() {
		ui.Text(c, w.passwordReset.Code).FontSize(26).FontWeight(700).TextColor(p.text).Selectable()
	})
}

func (w *window) resetActions(k *kit) {
	res := w.passwordReset
	if res == nil {
		return
	}
	if strings.TrimSpace(res.Link) != "" && wide(k.action("copy-reset-link", "复制重置链接", nil, false, false)).Clicked() {
		w.copyWithNotice(res.Link, "已复制一次性密码重置链接")
	}
	if wide(k.action("copy-reset-code", "复制重置码", nil, false, false)).Clicked() {
		w.copyWithNotice(res.Code, "已复制一次性密码重置码")
	}
	if wide(k.primaryAction("hide-reset-code", "完成", nil, false)).Clicked() {
		w.passwordReset = nil
	}
}

// openInviteForm starts a new-member draft from the saved defaults.
func (w *window) openInviteForm() {
	w.inviting = true
	w.menuOpen = false
	if w.inviteInit {
		return
	}
	w.inviteInit = true
	w.inviteLimit, w.inviteUnlimited, w.inviteMode = 2, false, 0
	if w.defaultsOK {
		if w.defaults.DefaultDeviceLimit <= 0 {
			w.inviteUnlimited = true
		} else {
			w.inviteLimit = w.defaults.DefaultDeviceLimit
		}
		if !w.defaults.DefaultAllowPassword {
			w.inviteMode = 1
		}
	}
}

// inviteForm draws the fields and reports whether Enter asked to send them.
func (w *window) inviteForm(k *kit) bool {
	c, p := k.ctx(), k.p
	ui.Text(c, "成员昵称").FontSize(13).TextColor(p.muted)
	ui.Row(c).Shrink(0).Children(func() { k.input("invite-name", "成员名称", "选填", &w.inviteName, 0, false) })
	enter := k.entered
	ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
		ui.Text(c, "设备上限").FontSize(14).FontWeight(600).TextColor(p.text).Grow(1)
		k.stepper("invite-limit", &w.inviteLimit, 1, 1000, &w.inviteUnlimited, w.busy)
		enter = enter || k.entered
	})
	ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
		ui.Text(c, "加入方式").FontSize(14).FontWeight(600).TextColor(p.text).Grow(1)
		k.pick("invite-mode", "邀请方式", &w.inviteMode, w.busy, "可设密码", "仅配对")
	})
	hint := "加入后可设置个人密码，方便在其他设备登录。"
	if w.inviteMode == 1 {
		hint = "成员通过邀请加入，无需设置登录密码。"
	}
	ui.Text(c, hint).FontSize(13).TextColor(p.muted).LineHeight(1.45)
	if !w.reachable() {
		ui.Row(c).Shrink(0).Padding(11, 14).Gap(10).Radius(12).Background(p.warn.Alpha(0.10)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, w.connectionHint()).FontSize(12.5).TextColor(p.warn).LineHeight(1.45).Grow(1).Shrink(1).MinWidth(0)
			if k.action("setup-remote", "设置连接方式", nil, w.busy, false).Clicked() {
				w.inviting = false
				w.openHelpShortcut()
			}
		})
	}
	return enter
}

func (w *window) inviteActions(k *kit, enter bool) {
	if !w.inviting {
		return
	}
	if wide(k.action("invite-cancel", "取消", nil, false, false)).Clicked() {
		w.inviting = false
		return
	}
	label := "生成邀请"
	if w.busy {
		label = "处理中…"
	}
	if wide(k.primaryAction("invite-member", label, nil, w.busy)).Clicked() || enter && !w.busy {
		limit := max(1, w.inviteLimit)
		if w.inviteUnlimited {
			limit = 0
		}
		allow := w.inviteMode == 0
		w.pairMember(cloud.MemberInviteOptions{Nickname: strings.TrimSpace(w.inviteName), DeviceLimit: &limit, AllowPassword: &allow})
	}
}

func (w *window) createMemberForm(k *kit) bool {
	c := k.ctx()
	ui.Text(c, "用户名").FontSize(13).TextColor(k.p.muted)
	ui.Row(c).Shrink(0).Children(func() { k.input("name", "新用户名称", "用户名", &w.name, 0, false) })
	return k.entered
}

func (w *window) createMemberActions(k *kit, enter bool) {
	if wide(k.action("create-cancel", "取消", nil, false, false)).Clicked() {
		w.creating = false
		return
	}
	name := strings.TrimSpace(w.name)
	if (wide(k.primaryAction("add", "创建", nil, w.busy || name == "")).Clicked() || enter) && name != "" && !w.busy {
		dir := w.dir
		w.perform(func() (func(), error) {
			u, ok, err := cloud.LocalCreateUser(dir, name)
			if err = managed(ok, err); err != nil {
				return nil, err
			}
			return func() {
				w.name, w.creating, w.memberQuery = "", false, ""
				w.openMember(u)
			}, nil
		})
	}
}

func (w *window) deleteMemberForm(k *kit, u cloud.User) {
	c, p := k.ctx(), k.p
	name := userDisplayName(u)
	k.boxed(p.hover, func() {
		k.fact(iconClose, "撤销所有设备授权，删除该成员的云端数据，无法撤销")
		k.fact(iconArchive, "设备上的本地音乐和已有备份会保留")
	})
	prompt := "输入成员昵称「" + name + "」以确认"
	if utf8.RuneCountInString(name) > 12 {
		prompt = "输入成员昵称以确认"
	}
	ui.Text(c, prompt).FontSize(13).TextColor(p.muted)
	ui.Row(c).Shrink(0).Children(func() { k.input("confirm-nickname", "确认成员昵称", "成员昵称", &w.deleteName, 0, false) })
}

func (w *window) deleteMemberActions(k *kit, u cloud.User, closeForm func()) {
	name := userDisplayName(u)
	if wide(k.action("delete-cancel", "取消", nil, w.busy, false)).Clicked() {
		closeForm()
		return
	}
	disabled := w.busy || name == "" || strings.TrimSpace(w.deleteName) != name
	if wide(k.solidDangerAction("delete-confirm", "确认删除", nil, disabled)).Clicked() && !disabled {
		dir := w.dir
		w.perform(func() (func(), error) {
			if err := managed(cloud.LocalDeleteUser(dir, u.ID, name)); err != nil {
				return nil, err
			}
			return func() { w.resetSelection(); w.setNotice("成员及其云端数据已删除") }, nil
		})
	}
}

func validateDeviceNameInput(raw string) (name, errMsg string) {
	name = strings.TrimSpace(raw)
	if name == "" {
		if raw != "" {
			return "", "设备名称不能为空"
		}
		return "", ""
	}
	if !utf8.ValidString(name) || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
		return "", "设备名称不能包含控制字符或方向控制符"
	}
	if utf8.RuneCountInString(name) > 48 {
		return "", "设备名称不能超过 48 个字符"
	}
	return name, ""
}

func (w *window) renameDeviceForm(k *kit) bool {
	c := k.ctx()
	ui.Text(c, "设备名称（1 到 48 个字符）").FontSize(13).TextColor(k.p.muted)
	ui.Row(c).Shrink(0).Children(func() {
		k.input("rename-device-name", "设备名称", "例如：客厅电脑、我的手机", &w.renameDevName, 0, false)
	})
	if _, errMsg := validateDeviceNameInput(w.renameDevName); errMsg != "" {
		ui.Text(c, errMsg).FontSize(12.5).TextColor(k.p.danger).LineHeight(1.4)
	}
	return k.entered
}

func (w *window) renameDeviceActions(k *kit, u cloud.User, devID string, enter bool, closeForm func()) {
	if wide(k.action("rename-cancel", "取消", nil, w.busy, false)).Clicked() {
		closeForm()
		return
	}
	name, errMsg := validateDeviceNameInput(w.renameDevName)
	disabled := w.busy || name == "" || errMsg != ""
	if (wide(k.primaryAction("rename-save", "保存", nil, disabled)).Clicked() || enter) && !disabled {
		w.renameDevice(u, devID, name)
	}
}
