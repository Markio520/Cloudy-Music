package serverui

import (
	"strings"
	"time"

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
		w.dialog(k, "invite", "邀请已生成", w.closeInvite, func() { w.invitation(k) })
	case w.creating && w.online:
		w.dialog(k, "create-member", "手动创建成员", func() { w.creating = false }, func() { w.createMemberForm(k) })
	case w.deleteID != "" && w.online:
		u, ok := w.memberByID(w.deleteID)
		if !ok || u.Admin || u.ID != w.selected {
			w.deleteID, w.deleteName = "", ""
			return
		}
		closeForm := func() { w.deleteID, w.deleteName = "", "" }
		w.dialog(k, "delete-member", "删除成员", closeForm, func() { w.deleteMemberForm(k, u, closeForm) })
	case w.inviting && w.online:
		w.dialog(k, "invite-form", "邀请成员", func() { w.inviting = false }, func() { w.inviteForm(k) })
	case w.passwordReset != nil && (w.passwordReset.Expires <= 0 || time.Now().Unix() < w.passwordReset.Expires):
		w.dialog(k, "reset", "密码重置码", func() { w.passwordReset = nil }, func() { w.resetCode(k) })
	}
}

// dialog frames body; clicking the veil or pressing Escape calls dismiss.
func (w *window) dialog(k *kit, key, title string, dismiss func(), body func()) {
	c, p := k.ctx(), k.p
	open := true
	width, height := c.Size()
	ui.DialogBase(c, &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .34))
		dialogWidth := float32(468)
		if key == "invite" {
			dialogWidth = 548
		}
		panel.Width(min(dialogWidth, width-32)).MaxHeight(height-32).Radius(22).Background(p.surface).Border(1, p.cardEdge).
			Shadow(0, 18, 48, -8, ui.RGBA(0, 0, 0, .22))
		panel.Children(func() {
			ui.Scroll(c.Key(key)).Shrink(1).MinHeight(0).Padding(24).Gap(12).Children(func() {
				ui.Text(c, title).FontSize(21).FontWeight(700).TextColor(p.text)
				body()
			})
		})
	})
	if !open {
		dismiss()
	}
}

func (w *window) closeInvite() {
	w.stopInviteTimer()
	w.code = nil
	w.invite = cloud.Pairing{}
	w.inviteMeta = ""
}

func (w *window) invitation(k *kit) {
	c, p := k.ctx(), k.p
	note := func(text string) {
		ui.Text(c, text).FontSize(12.5).TextColor(p.muted)
	}
	if w.inviteMeta != "" {
		note(w.inviteMeta)
	}
	base := cloud.DisplayBase(strings.SplitN(w.invite.Link, "#", 2)[0])
	pinned, local := cloud.Pinned(w.invite.Link), localLink(w.invite.Link)
	ui.Row(c).AlignItems(ui.Center).Gap(18).Wrap().Children(func() {
		if !local {
			ui.Box(c).Size(174, 174).Radius(16).Background(white).Border(1, p.hairline).Center().Shrink(0).Children(func() {
				ui.Image(c, w.code).Size(152, 152).Label("邀请二维码")
			})
		}
		ui.Column(c).Grow(1).MinWidth(192).Gap(7).Children(func() {
			if pinned {
				ui.Text(c, "用手机扫码加入").FontSize(16).FontWeight(600).TextColor(p.text)
				note("连接同一网络，扫码或粘贴完整链接")
				note("在「我的」右上角打开扫码。六位码不含证书指纹，无法单独验证这台服务器。")
			}
			note("服务器地址")
			ui.Text(c, base).FontSize(14).TextColor(p.text).Selectable().SingleLine().Tooltip(base)
			if code := w.invite.Code; code != "" && !pinned {
				note("六位配对码")
				if len(code) == 6 {
					ui.Row(c).Gap(5).Children(func() {
						for _, digit := range code {
							ui.Box(c).Grow(1).MinWidth(24).MaxWidth(44).Height(48).Radius(10).Background(p.hover).Center().Children(func() {
								ui.Text(c, string(digit)).FontSize(24).FontWeight(700).TextColor(p.text)
							})
						}
					})
				} else {
					ui.Text(c, code).FontSize(24).FontWeight(700).TextColor(p.text).SingleLine()
				}
			}
		})
	})
	if local {
		ui.Text(c, "当前地址仅限本机访问").FontSize(13).FontWeight(500).TextColor(p.warn)
		note("添加手机或其他电脑，请先设置局域网或外部地址")
		if k.action("invite-connection", "设置连接方式", iconExternal, w.busy, false).Clicked() {
			w.openHelpShortcut()
			return
		}
	}
	note("单次有效，截止 " + time.Unix(w.invite.Expires, 0).Format("15:04:05"))
	ui.Row(c).Gap(8).Margin(8, 0, 0, 0).Wrap().Justify(ui.End).Children(func() {
		if k.action("copy", "复制链接", iconCopy, false, false).Clicked() {
			w.copyWithNotice(w.invite.Link, "已复制，请仅分享给受邀人")
		}
		if w.invite.Code != "" && !cloud.Pinned(w.invite.Link) && k.action("copy-code", "复制配对码", iconCopy, false, false).Clicked() {
			w.copyWithNotice(w.invite.Code, "已复制 6 位配对码")
		}
		if k.primaryAction("invite-done", "完成", nil, false).Clicked() {
			w.closeInvite()
		}
	})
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
	res := w.passwordReset
	ui.Text(c, "一次性有效，截止 "+time.Unix(res.Expires, 0).Local().Format("15:04:05")).FontSize(12.5).TextColor(p.muted)
	ui.Text(c, res.Code).FontSize(24).FontWeight(700).TextColor(p.text).Selectable()
	ui.Row(c).Gap(8).Margin(8, 0, 0, 0).Wrap().Justify(ui.Center).Children(func() {
		if strings.TrimSpace(res.Link) != "" && k.action("copy-reset-link", "复制重置链接", iconCopy, false, false).Clicked() {
			w.copyWithNotice(res.Link, "已复制一次性密码重置链接")
		}
		if k.action("copy-reset-code", "复制重置码", iconCopy, false, false).Clicked() {
			w.copyWithNotice(res.Code, "已复制一次性密码重置码")
		}
		if k.primaryAction("hide-reset-code", "完成", nil, false).Clicked() {
			w.passwordReset = nil
		}
	})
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

func (w *window) inviteForm(k *kit) {
	c, p := k.ctx(), k.p
	ui.Text(c, "为新成员创建独立的私人云空间。").FontSize(13).TextColor(p.muted)
	ui.Text(c, "成员昵称").FontSize(14).FontWeight(600).TextColor(p.text).Margin(6, 0, 0, 0)
	ui.Row(c).Children(func() { k.input("invite-name", "成员名称", "选填", &w.inviteName, 0, false) })
	enter := k.entered
	ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Margin(4, 0).Children(func() {
		ui.Text(c, "设备上限").FontSize(14).FontWeight(600).TextColor(p.text).Grow(1)
		k.stepper("invite-limit", &w.inviteLimit, 1, 1000, &w.inviteUnlimited, w.busy)
		enter = enter || k.entered
	})
	ui.Text(c, "加入方式").FontSize(14).FontWeight(600).TextColor(p.text)
	k.pick("invite-mode", "邀请方式", &w.inviteMode, w.busy, "可设密码", "仅配对")
	hint := "加入后可设置个人密码，方便在其他设备登录。"
	if w.inviteMode == 1 {
		hint = "成员通过邀请加入，无需设置登录密码。"
	}
	ui.Text(c, hint).FontSize(13).TextColor(p.muted)
	hasBase := w.reachable()
	if !hasBase {
		k.footWarn(w.connectionHint())
	}
	ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Justify(ui.End).Wrap().Children(func() {
		if !hasBase && k.action("setup-remote", "设置连接方式", iconExternal, w.busy, false).Clicked() {
			w.inviting = false
			w.openHelpShortcut()
		}
		if k.action("invite-cancel", "取消", nil, false, false).Clicked() {
			w.inviting = false
			return
		}
		label := "生成邀请"
		if w.busy {
			label = "处理中…"
		}
		if k.primaryAction("invite-member", label, nil, w.busy).Clicked() || enter && !w.busy {
			limit := max(1, w.inviteLimit)
			if w.inviteUnlimited {
				limit = 0
			}
			allow := w.inviteMode == 0
			w.pairMember(cloud.MemberInviteOptions{Nickname: strings.TrimSpace(w.inviteName), DeviceLimit: &limit, AllowPassword: &allow})
		}
	})
}

func (w *window) createMemberForm(k *kit) {
	c := k.ctx()
	ui.Text(c, "先创建账号，再打开成员详情添加设备。").FontSize(13).TextColor(k.p.muted)
	ui.Row(c).Children(func() { k.input("name", "新用户名称", "用户名", &w.name, 0, false) })
	enter := k.entered
	ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
		if k.action("create-cancel", "取消", nil, false, false).Clicked() {
			w.creating = false
			return
		}
		name := strings.TrimSpace(w.name)
		if (k.primaryAction("add", "创建", iconPlus, w.busy || name == "").Clicked() || enter) && name != "" && !w.busy {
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
	})
}

func (w *window) deleteMemberForm(k *kit, u cloud.User, closeForm func()) {
	c, p := k.ctx(), k.p
	name := userDisplayName(u)
	ui.Text(c, "删除「"+name+"」？").FontSize(16).FontWeight(600).TextColor(p.text)
	ui.Text(c, "所有设备授权和该成员的云端数据将被删除，无法撤销。设备上的本地音乐和已有备份会保留。").FontSize(14).TextColor(p.muted)
	ui.Text(c, "输入成员昵称以确认").FontSize(14).FontWeight(600).TextColor(p.text)
	ui.Row(c).Children(func() { k.input("confirm-nickname", "确认成员昵称", "成员昵称", &w.deleteName, 0, false) })
	ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
		if k.action("delete-cancel", "取消", nil, w.busy, false).Clicked() {
			closeForm()
			return
		}
		disabled := w.busy || name == "" || strings.TrimSpace(w.deleteName) != name
		if k.solidDangerAction("delete-confirm", "确认删除", nil, disabled).Clicked() && !disabled {
			dir := w.dir
			w.perform(func() (func(), error) {
				if err := managed(cloud.LocalDeleteUser(dir, u.ID, name)); err != nil {
					return nil, err
				}
				return func() { w.resetSelection(); w.setNotice("成员及其云端数据已删除") }, nil
			})
		}
	})
}
