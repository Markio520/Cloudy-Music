package serverui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

var iconDevice = strokeIcon(`<rect x="3" y="3" width="18" height="13" rx="2"/><path d="M12 16v5M8 21h8"/>`)

func userDisplayName(u cloud.User) string {
	if n := strings.TrimSpace(u.Nickname); n != "" {
		return n
	}
	return strings.TrimSpace(u.Name)
}

func userAvatarRune(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError {
		return ""
	}
	return string(r)
}

func approvalModeToIndex(mode string) int {
	switch mode {
	case cloud.ApprovalAdmin:
		return 0
	case cloud.ApprovalSelf:
		return 2
	default:
		return 1
	}
}

func indexToApprovalMode(idx int) string {
	switch idx {
	case 0:
		return cloud.ApprovalAdmin
	case 2:
		return cloud.ApprovalSelf
	default:
		return cloud.ApprovalDevice
	}
}

func approvalModeFootnote(mode int) string {
	switch mode {
	case 0:
		return "新增设备须由管理员在「审批请求」中同意，适合防止账号外借。"
	case 2:
		return "成员可自行登录或配对新设备，达到上限时由服务端拦截。"
	default:
		return "成员可用自己已授权的电脑或手机确认新设备，仍受设备上限约束。"
	}
}

func memberListSummary(u cloud.User) (string, bool) {
	if u.Disabled {
		return "已停用", false
	}
	acct := strings.TrimSpace(u.Username)
	if acct == "" {
		if u.HasPassword {
			acct = "已设密码"
		} else {
			acct = "未设密码"
		}
	}
	limitText := "不限"
	warn := false
	if u.DeviceLimit > 0 {
		limitText = fmt.Sprintf("%d 台", u.DeviceLimit)
		warn = u.DeviceCount >= u.DeviceLimit
	}
	return fmt.Sprintf("%s · %d / %s", acct, u.DeviceCount, limitText), warn
}

func (w *window) syncMemberPolicyDraft(u cloud.User) {
	w.policyUserID = u.ID
	if u.DeviceLimit <= 0 {
		w.policyUnlimited = true
		w.policyLimit = 2
	} else {
		w.policyUnlimited = false
		w.policyLimit = u.DeviceLimit
	}
	w.policyMode = approvalModeToIndex(u.ApprovalMode)
	w.policySelfRem = u.AllowSelfRemove
	w.policyAllowPwd = u.AllowPassword
}

func userSavedPolicy(u cloud.User) cloud.UserPolicy {
	mode := u.ApprovalMode
	if mode == "" {
		mode = cloud.ApprovalDevice
	}
	return cloud.UserPolicy{
		DeviceLimit:     u.DeviceLimit,
		ApprovalMode:    mode,
		AllowSelfRemove: u.AllowSelfRemove,
		AllowPassword:   u.AllowPassword,
	}
}

func (w *window) currentMemberDeviceLimit() int {
	if w.policyUnlimited {
		return 0
	}
	if w.policyLimit < 1 {
		return 1
	}
	return w.policyLimit
}

func (w *window) currentMemberPolicy() cloud.UserPolicy {
	return cloud.UserPolicy{
		DeviceLimit:     w.currentMemberDeviceLimit(),
		ApprovalMode:    indexToApprovalMode(w.policyMode),
		AllowSelfRemove: w.policySelfRem,
		AllowPassword:   w.policyAllowPwd,
	}
}

func (w *window) openMember(u cloud.User) {
	w.resetSelection()
	w.performSelection(w.loadMember(u))
}

func (w *window) loadMember(u cloud.User) task {
	return func() (func(), error) {
		devs, ok, err := cloud.LocalUserDeviceDetails(w.dir, u.ID)
		if err := managed(ok, err); err != nil {
			return nil, err
		}
		usage, hasUsage, usageErr := cloud.LocalUserStorage(w.dir, u.ID)
		return func() {
			w.selected = u.ID
			w.memberDevices = devs
			w.devices = nil
			w.deviceNames = nil
			w.passwordReset = nil
			w.syncMemberPolicyDraft(u)
			w.usage = usage
			if !hasUsage || usageErr != nil {
				w.usage.Used = -1
			}
		}, nil
	}
}

func (w *window) saveMemberPolicyTask(userID string, policy cloud.UserPolicy) task {
	return func() (func(), error) {
		if err := managed(cloud.LocalSetUserPolicy(w.dir, userID, policy)); err != nil {
			return nil, err
		}
		return func() {
			for _, u := range w.users {
				if u.ID == userID {
					w.syncMemberPolicyDraft(u)
					break
				}
			}
			w.setNotice("已更新成员设备授权策略")
		}, nil
	}
}

func (w *window) applyMemberPolicy(fallback cloud.User, policy cloud.UserPolicy, preserveLimitDraft bool) {
	limitDraft, unlimDraft := w.policyLimit, w.policyUnlimited
	w.performSelection(func() (func(), error) {
		apply, err := w.saveMemberPolicyTask(fallback.ID, policy)()
		if err != nil {
			return func() {
				synced := false
				for _, cur := range w.users {
					if cur.ID == fallback.ID {
						w.syncMemberPolicyDraft(cur)
						synced = true
						break
					}
				}
				if !synced {
					w.syncMemberPolicyDraft(fallback)
				}
				w.setNotice(err.Error())
			}, nil
		}
		return func() {
			if apply != nil {
				apply()
			}
			if preserveLimitDraft {
				w.policyLimit, w.policyUnlimited = limitDraft, unlimDraft
			}
		}, nil
	})
}

func (w *window) issuePasswordResetTask(userID string) task {
	return func() (func(), error) {
		res, ok, err := cloud.LocalIssuePasswordReset(w.dir, userID)
		if err := managed(ok, err); err != nil {
			return nil, err
		}
		return func() {
			copyRes := res
			w.passwordReset = &copyRes
			w.setNotice("已生成一次性密码重置码")
		}, nil
	}
}

func (w *window) memberDetails(k *kit, u cloud.User) {
	c, p := k.ctx(), k.p
	if w.policyUserID != u.ID {
		w.syncMemberPolicyDraft(u)
	}
	if w.passwordReset != nil && w.passwordReset.Expires > 0 && time.Now().Unix() >= w.passwordReset.Expires {
		w.passwordReset = nil
	}
	displayName := userDisplayName(u)
	devCount := len(w.memberDevices)
	if devCount == 0 && len(w.devices) > 0 {
		devCount = len(w.devices)
	}
	acct := strings.TrimSpace(u.Username)
	if acct == "" {
		if u.HasPassword {
			acct = "已设密码"
		} else {
			acct = "未设密码"
		}
	}
	quotaText := "不限"
	if u.DeviceLimit > 0 {
		quotaText = fmt.Sprintf("%d 台", u.DeviceLimit)
	}

	ui.Row(c).AlignItems(ui.Center).Children(func() {
		if k.toolAction("back-members", "全部成员", iconBack, w.busy).Clicked() {
			w.resetSelection()
		}
	})
	ui.Row(c).AlignItems(ui.Center).Padding(12, 8, 0, 8).Gap(13).Children(func() {
		ui.Box(c).Size(42, 42).Shrink(0).Radius(999).Center().Background(p.accent.Alpha(.12)).Children(func() {
			if glyph := userAvatarRune(displayName); glyph != "" {
				ui.Text(c, glyph).FontSize(16).FontWeight(700).TextColor(p.accent).SingleLine()
			} else {
				ui.Icon(c, iconUsers).Size(22, 22).TextColor(p.accent)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, displayName).FontSize(19).FontWeight(600).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0).Tooltip(displayName)
				if u.Admin {
					ui.Box(c).Padding(2, 8).Radius(999).Shrink(0).Background(p.accent.Alpha(0.14)).Children(func() {
						ui.Text(c, "管理员").FontSize(11.5).FontWeight(600).TextColor(p.accent).SingleLine()
					})
				} else if u.Disabled {
					ui.Box(c).Padding(2, 8).Radius(999).Shrink(0).Background(p.hover).Children(func() {
						ui.Text(c, "已停用").FontSize(11.5).FontWeight(600).TextColor(p.muted).SingleLine()
					})
				}
			})
			subtitle := fmt.Sprintf("%s · 已授权 %d / %s", acct, devCount, quotaText)
			ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted).SingleLine()
		})
		if !u.Disabled && strings.TrimSpace(w.Base) != "" && k.action("pair-member", "添加设备", iconPlus, w.busy, false).Clicked() {
			w.pair(u.ID)
		}
	})

	// Group 1: 设备授权 (single-column rows + inline controls)
	draftLimit := w.currentMemberDeviceLimit()
	limitDirty := draftLimit != u.DeviceLimit
	k.group("设备授权", func() {
		k.row("设备数量上限", "", func() {
			k.stepper("member-limit", &w.policyLimit, 1, 1000, &w.policyUnlimited, w.busy)
			var applyBtn ui.Element
			if limitDirty {
				applyBtn = k.primaryAction("apply-member-limit", "应用", nil, w.busy)
			} else {
				applyBtn = k.action("apply-member-limit", "应用", nil, true, false)
			}
			if applyBtn.Clicked() {
				pol := userSavedPolicy(u)
				pol.DeviceLimit = draftLimit
				w.applyMemberPolicy(u, pol, false)
			}
		})
		k.row("新设备审批", "", func() {
			if k.pick("member-approval", "新设备审批", &w.policyMode, w.busy, "管理员审批", "已授权设备", "自主管理") {
				pol := userSavedPolicy(u)
				pol.ApprovalMode = indexToApprovalMode(w.policyMode)
				w.applyMemberPolicy(u, pol, true)
			}
		})
		k.row("允许自行移除旧设备", "", func() {
			if k.toggle("member-self-remove", "允许自行移除旧设备", &w.policySelfRem, w.busy) {
				pol := userSavedPolicy(u)
				pol.AllowSelfRemove = w.policySelfRem
				w.applyMemberPolicy(u, pol, true)
			}
		})
		k.row("允许密码登录", "", func() {
			if k.toggle("member-allow-pwd", "允许密码登录", &w.policyAllowPwd, w.busy) {
				pol := userSavedPolicy(u)
				pol.AllowPassword = w.policyAllowPwd
				w.applyMemberPolicy(u, pol, true)
			}
		})
	})
	if !w.policyUnlimited && w.policyLimit > 0 && devCount > w.policyLimit {
		k.footWarn(fmt.Sprintf("当前已授权 %d 台，高于上限 %d 台。现有设备已保留，系统将阻止新增授权，可在下方手动撤销。", devCount, w.policyLimit))
	} else {
		k.foot(approvalModeFootnote(w.policyMode))
	}

	// Group 2: 已授权设备
	k.group("已授权设备", func() {
		if len(w.memberDevices) > 0 {
			for _, d := range w.memberDevices {
				d := d
				label := strings.TrimSpace(d.Name)
				if label == "" || label == "设备" {
					label = "未命名设备"
				}
				status := "离线"
				if d.Online {
					status = "在线"
				}
				tag := d.Hash[:min(len(d.Hash), 12)]
				detail := fmt.Sprintf("%s · %s", status, tag)
				if plat := strings.TrimSpace(d.Platform); plat != "" {
					detail = fmt.Sprintf("%s · %s · %s", plat, status, tag)
				}
				k.deviceRow(d.Hash, label, detail, func() {
					k.confirm("revoke"+d.Hash, "移除", w.busy, func() {
						w.performSelection(func() (func(), error) {
							if err := managed(cloud.CallLocalRevoke(w.dir, d.Hash)); err != nil {
								return nil, err
							}
							apply, err := w.loadMember(u)()
							if err != nil {
								return nil, err
							}
							return func() {
								apply()
								w.setNotice("已撤销设备授权")
							}, nil
						})
					})
				})
			}
			return
		}
		if len(w.devices) > 0 {
			for _, id := range w.devices {
				id := id
				label := strings.TrimSpace(w.deviceNames[id])
				if label == "" || label == "设备" {
					label = "未命名设备"
				}
				tag := id[:min(len(id), 12)]
				k.deviceRow(id, label, "设备标识  "+tag, func() {
					k.confirm("revoke"+id, "移除", w.busy, func() {
						w.performSelection(func() (func(), error) {
							if err := managed(cloud.CallLocalRevoke(w.dir, id)); err != nil {
								return nil, err
							}
							apply, err := w.loadMember(u)()
							if err != nil {
								return nil, err
							}
							return func() {
								apply()
								w.setNotice("已撤销设备授权")
							}, nil
						})
					})
				})
			}
			return
		}
		k.detailRow("暂未授权任何设备", "生成邀请并在新设备完成配对后，设备会显示在这里。", nil)
	})
	if strings.HasPrefix(w.confirm, "revoke") {
		k.foot("移除后，该设备需重新配对。")
	} else if !u.Disabled && strings.TrimSpace(w.Base) == "" {
		k.foot("当前仅启用本机访问；如需为该成员添加其他设备，请先在「外网与部署」配置外部 HTTPS 地址。")
	}

	// Group 3: 空间与账号
	k.group("空间与账号", func() {
		usage := "暂时无法读取"
		if w.usage.Used >= 0 {
			usage = formatBytes(w.usage.Used)
			if w.usage.Limit > 0 {
				usage += " / " + formatBytes(w.usage.Limit)
			} else {
				usage += " / 不限"
			}
		}
		k.stateRow("已用空间", usage, func() {
			if k.action("storage"+u.ID, "管理空间", nil, w.busy, false).Clicked() {
				w.performSelection(w.loadSpace(u, ""))
			}
		})
		pwdState := "未设置"
		if u.HasPassword {
			pwdState = "已设置"
		}
		k.stateRow("登录密码", pwdState, func() {
			if !u.Disabled && k.action("reset-pwd-"+u.ID, "重置密码", nil, w.busy, false).Clicked() {
				w.performSelection(w.issuePasswordResetTask(u.ID))
			}
		})
		if w.passwordReset != nil && w.passwordReset.UserID == u.ID {
			res := w.passwordReset
			expText := "一次性有效，截止 " + time.Unix(res.Expires, 0).Local().Format("15:04:05")
			k.subRow("重置码  "+res.Code, expText, func() {
				if k.action("copy-reset-code", "复制重置码", iconCopy, false, false).Clicked() {
					w.copyWithNotice(res.Code, "已复制一次性密码重置码")
				}
				if strings.TrimSpace(res.Link) != "" && k.action("copy-reset-link", "复制重置链接", iconCopy, false, false).Clicked() {
					w.copyWithNotice(res.Link, "已复制一次性密码重置链接")
				}
				if k.action("hide-reset-code", "隐藏", nil, false, false).Clicked() {
					w.passwordReset = nil
				}
			})
		}
		if !u.Admin {
			if u.Disabled {
				k.plainRow(rowSpec{label: "访问权限", desc: "恢复该成员的访问权限。"}, func() {
					if k.action("enable"+u.ID, "启用成员", nil, w.busy, false).Clicked() {
						w.do("成员状态已更新", func() error { return managed(cloud.LocalSetUserDisabled(w.dir, u.ID, false)) })
					}
				})
			} else {
				k.plainRow(rowSpec{label: "访问权限", desc: "暂时阻止该成员的所有设备访问，保留已有数据。", detail: w.confirm == "disable"+u.ID}, func() {
					k.confirm("disable"+u.ID, "停用成员", w.busy, func() {
						w.do("成员状态已更新", func() error { return managed(cloud.LocalSetUserDisabled(w.dir, u.ID, true)) })
					})
				})
			}
		}
	})
}

func (k *kit) deviceRow(id, name, detail string, control func()) {
	c, p := k.ctx(), k.p
	first := k.rows == 0
	k.rows++
	ui.Row(c.Key("device-"+id)).MinHeight(64).Padding(10, 12, 10, 16).Gap(12).AlignItems(ui.Center).Draw(func(pt *ui.Painter, r ui.Rect) {
		if !first {
			pt.Fill(ui.Rect{X: r.X + 48, Y: r.Y, W: r.W - 48, H: 1}, p.hairline, 0)
		}
	}).Children(func() {
		ui.Icon(c, iconDevice).Size(20, 20).Shrink(0).TextColor(p.muted)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine().Tooltip(name)
			ui.Text(c, detail).FontSize(12).TextColor(p.muted).SingleLine().Tooltip(detail)
		})
		control()
	})
}
