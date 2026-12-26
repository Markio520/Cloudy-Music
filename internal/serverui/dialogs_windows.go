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
		panel.Width(min(400, width-32)).MaxHeight(height-32).Radius(20).Background(p.surface).Border(1, p.cardEdge)
		panel.Children(func() {
			ui.Scroll(c.Key(key)).Shrink(1).MinHeight(0).Padding(18, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(18).FontWeight(700).TextColor(p.text)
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
	note("单次有效，截止 " + time.Unix(w.invite.Expires, 0).Format("15:04:05"))
	if w.invite.Code != "" && !cloud.Pinned(w.invite.Link) {
		code := w.invite.Code
		if len(code) == 6 {
			code = code[:3] + " " + code[3:]
		}
		ui.Text(c, code).FontSize(30).FontWeight(700).TextColor(p.text).SingleLine()
	}
	// A QR code is for another device, which cannot use this computer's own address.
	if localLink(w.invite.Link) {
		ui.Text(c, "当前地址仅限本机访问").FontSize(13).FontWeight(500).TextColor(p.warn)
		note("添加手机或其他电脑，请先设置局域网或外部地址")
		if k.action("invite-connection", "设置连接方式", iconExternal, w.busy, false).Clicked() {
			w.openHelpShortcut()
			return
		}
	} else {
		if cloud.Pinned(w.invite.Link) {
			note("连接同一网络，扫码或粘贴完整链接")
		}
		ui.Box(c).Size(164, 164).Radius(14).Background(white).Center().Shrink(0).Children(func() {
			ui.Image(c, w.code).Size(150, 150).Label("邀请二维码")
		})
	}
	ui.Text(c, cloud.DisplayBase(strings.SplitN(w.invite.Link, "#", 2)[0])).FontSize(12).TextColor(p.muted).SingleLine()
	ui.Row(c).Gap(8).Margin(8, 0, 0, 0).Wrap().Justify(ui.Center).Children(func() {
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
	c := k.ctx()
	hasBase := w.reachable()
	enter := false
	ui.Column(c).AlignSelf(ui.Stretch).Margin(6, 0, 0, 0).Children(func() {
		k.card(func() {
			k.row("成员名称", "", func() {
				k.input("invite-name", "成员名称", "选填", &w.inviteName, 180, false)
				enter = k.entered
			})
			k.row("设备上限", "", func() {
				k.stepper("invite-limit", &w.inviteLimit, 1, 1000, &w.inviteUnlimited, w.busy)
				enter = enter || k.entered
			})
			k.row("邀请方式", "", func() {
				k.pick("invite-mode", "邀请方式", &w.inviteMode, w.busy, "可设密码", "仅配对")
			})
		})
		if !hasBase {
			k.footWarn(w.connectionHint())
		}
		ui.Row(c).Gap(8).Margin(12, 0, 0, 0).Justify(ui.End).Wrap().Children(func() {
			if !hasBase && k.action("setup-remote", "设置连接方式", iconExternal, w.busy, false).Clicked() {
				w.openHelpShortcut()
				return
			}
			if k.action("invite-cancel", "取消", nil, false, false).Clicked() {
				w.inviting = false
			}
			label := "生成邀请"
			if w.busy {
				label = "处理中…"
			}
			if k.primaryAction("invite-member", label, nil, w.busy).Clicked() || enter && !w.busy {
				limit := w.inviteLimit
				if w.inviteUnlimited {
					limit = 0
				} else if limit < 1 {
					limit = 1
				}
				allowPwd := w.inviteMode == 0
				w.pairMember(cloud.MemberInviteOptions{
					Nickname:      strings.TrimSpace(w.inviteName),
					DeviceLimit:   &limit,
					AllowPassword: &allowPwd,
				})
			}
		})
		ui.Box(c).Height(14)
		k.card(func() {
			k.row("连接我自己的其他设备", "", func() {
				id := w.adminUserID()
				if hasBase {
					if k.action("invite-own", "邀请新设备", nil, w.busy || id == "", false).Clicked() {
						w.inviting = false
						w.pair(id)
					}
				} else if k.action("invite-own", "查看连接方式", nil, w.busy, false).Clicked() {
					w.inviting = false
					w.openHelpShortcut()
				}
			})
			k.row("手动添加", "", func() {
				k.input("name", "新用户名称", "用户名", &w.name, 130, false)
				enter := k.entered
				if k.action("add", "创建", iconPlus, w.busy, false).Clicked() || enter && !w.busy {
					name := strings.TrimSpace(w.name)
					if name == "" {
						w.setNotice("请填写用户名称")
						return
					}
					w.perform(func() (func(), error) {
						_, ok, e := cloud.LocalCreateUser(w.dir, name)
						if e = managed(ok, e); e != nil {
							return nil, e
						}
						return func() {
							w.name = ""
							w.inviting = false
							if hasBase {
								w.setNotice("已创建，请点开成员后选择「添加设备」")
							} else {
								w.setNotice("已创建，可在该成员的「更多操作」里选择「本机配对」")
							}
						}, nil
					})
				}
			})
		})
	})
}
