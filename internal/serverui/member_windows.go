package serverui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

var (
	iconDevice = strokeIcon(`<rect x="3" y="3" width="18" height="13" rx="2"/><path d="M12 16v5M8 21h8"/>`)
	iconPhone  = strokeIcon(`<rect x="7" y="3" width="10" height="18" rx="2.5"/><path d="M11 18h2"/>`)
	iconDots   = strokeIcon(`<path d="M5 12h.01M12 12h.01M19 12h.01" stroke-width="3"/>`)
	iconKey    = strokeIcon(`<circle cx="8" cy="15" r="4"/><path d="m11 12 9-9M17 6l3 3"/>`)
	iconStop   = strokeIcon(`<circle cx="12" cy="12" r="8"/><path d="m6.5 6.5 11 11"/>`)
	iconNext   = strokeIcon(`<path d="m9 18 6-6-6-6"/>`)
)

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

func memberListSummary(u cloud.User) (string, bool) {
	if u.Disabled {
		return "已停用", false
	}
	acct := strings.TrimSpace(u.Username)
	if acct == "" {
		if u.HasPassword {
			acct = "已设密码"
		} else {
			acct = "未设登录密码"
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
	w.opening = u.ID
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
			w.opening = ""
			w.memberDevices = devs
			w.devices = nil
			w.deviceNames = nil
			w.passwordReset = nil
			// The refresh that ran before this may have brought newer rules.
			if now, ok := w.memberByID(u.ID); ok {
				u = now
			}
			w.syncMemberPolicyDraft(u)
			w.usage = usage
			if !hasUsage || usageErr != nil {
				w.usage.Used = -1
			}
		}, nil
	}
}

// saveMemberPolicyTask sends the policy with the one on screen, so that only
// what was changed here is written.
func (w *window) saveMemberPolicyTask(userID string, policy cloud.UserPolicy) task {
	shown, ok := w.memberByID(userID)
	was := userSavedPolicy(shown)
	return func() (func(), error) {
		if !ok {
			return nil, errors.New("找不到指定成员")
		}
		if err := managed(cloud.LocalChangeUserPolicy(w.dir, userID, was, policy)); err != nil {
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
	preserveLimitDraft = preserveLimitDraft && w.currentMemberDeviceLimit() != fallback.DeviceLimit
	save := w.saveMemberPolicyTask(fallback.ID, policy)
	w.performSelection(func() (func(), error) {
		apply, err := save()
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
				w.fail(err.Error())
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
			w.scheduleResetExpiry(copyRes)
			w.setNotice("已生成一次性密码重置码")
		}, nil
	}
}

// Below this width the member list and the detail take turns in one column.
const twoPaneWidth = 760

// memberTones tells members apart at a glance; the list position picks one.
var memberTones = []ui.Color{ui.Hex("#7c6bb5"), ui.Hex("#c9687a"), ui.Hex("#3e8e86"), ui.Hex("#b7804a"), ui.Hex("#5b7bc0"), ui.Hex("#8a8a92")}

func (w *window) memberTone(id string) ui.Color {
	for i, u := range w.users {
		if u.ID == id {
			return memberTones[i%len(memberTones)]
		}
	}
	return memberTones[len(memberTones)-1]
}

func avatar(c *ui.Context, name string, size float32, col ui.Color) {
	ui.Box(c).Size(size, size).Shrink(0).Radius(999).Center().Background(col).Children(func() {
		if glyph := userAvatarRune(name); glyph != "" {
			ui.Text(c, glyph).FontSize(size * .4).FontWeight(700).TextColor(white).SingleLine()
		} else {
			ui.Icon(c, iconUsers).Size(size*.5, size*.5).TextColor(white)
		}
	})
}

// relativeSeen words the most recent contact of a member's devices.
func relativeSeen(unixSec int64, now time.Time) string {
	d := now.Sub(time.Unix(unixSec, 0))
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前在线", max(1, int(d/time.Minute)))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前在线", int(d/time.Hour))
	}
	return fmt.Sprintf("%d 天前在线", int(d/(24*time.Hour)))
}

func (w *window) memberPresence(u cloud.User) string {
	switch {
	case u.Disabled:
		return "已停用"
	case u.OnlineCount > 0:
		return fmt.Sprintf("%d 台在线", u.OnlineCount)
	case u.DeviceCount == 0:
		return "无设备"
	case u.LastSeenAt > 0:
		return relativeSeen(u.LastSeenAt, time.Now())
	}
	return "离线"
}

func (w *window) visibleMembers() []cloud.User {
	query := strings.ToLower(strings.TrimSpace(w.memberQuery))
	if query == "" {
		return w.users
	}
	var out []cloud.User
	for _, u := range w.users {
		if strings.Contains(strings.ToLower(userDisplayName(u)+"\n"+u.Name+"\n"+u.Username), query) {
			out = append(out, u)
		}
	}
	return out
}

func (w *window) memberByID(id string) (cloud.User, bool) {
	for _, u := range w.users {
		if u.ID == id {
			return u, true
		}
	}
	return cloud.User{}, false
}

// peoplePane lays out the member list and the detail of the chosen member.
func (w *window) peoplePane(k *kit, p palette) {
	c := k.ctx()
	width, _ := c.Size()
	two := width >= twoPaneWidth
	if w.opening != "" {
		if _, exists := w.memberByID(w.opening); !exists {
			w.resetSelection()
		}
	}
	u, chosen := w.memberByID(w.selected)
	if w.space.ID != "" {
		u, chosen = w.space, true
	}
	// A wide window never shows an empty detail column: open the first member.
	if two && !chosen && w.opening == "" && !w.busy && !w.autoOpened && w.win != nil && len(w.users) > 0 {
		w.autoOpened = true
		w.openMember(w.users[0])
	}
	showList := two || (!chosen && w.opening == "")
	listW := float32(242)
	if width < 960 {
		listW = 210
	}
	if showList {
		w.memberList(k, p, two, listW)
	}
	if !two && showList {
		return
	}
	pad := float32(28)
	if width < 600 {
		pad = 14
	}
	body := ui.Scroll(c.Key(fmt.Sprint("member", w.selected, w.space.ID))).Grow(1).MinWidth(0).MinHeight(0).Padding(18, pad, 88, pad)
	w.paneBackground(c, p, body)
	w.transition(c, body)
	body.Children(func() {
		if !two && w.space.ID == "" {
			ui.Row(c).Children(func() {
				if k.toolAction("back-members", "全部成员", iconBack, w.busy).Clicked() {
					w.resetSelection()
				}
			})
		}
		switch {
		case w.space.ID != "":
			w.spaceView(k)
		case chosen:
			detail := width - w.navWidth(width) - 2*pad
			if two {
				detail -= listW
			}
			w.memberDetails(k, u, detail)
		case w.opening != "":
			w.memberPlaceholder(k)
		default:
			ui.Box(c).Grow(1).Center().Children(func() {
				ui.Text(c, "选择成员，查看设备和权限").FontSize(14).TextColor(p.muted)
			})
		}
	})
}

// memberPlaceholder stands for a member being read, or one that failed to load.
func (w *window) memberPlaceholder(k *kit) {
	u, ok := w.memberByID(w.opening)
	if !ok {
		return
	}
	k.group(userDisplayName(u), func() {
		if w.busy {
			k.stateRow("正在读取…", "", nil)
			return
		}
		k.warnRow("读取失败", "没有读到这位成员的设备，请重试。", func() {
			if k.action("retry-member", "重试", iconRefresh, false, false).Clicked() {
				w.openMember(u)
			}
		})
	})
}

func (w *window) memberList(k *kit, p palette, two bool, width float32) {
	c := k.ctx()
	col := ui.Column(c.Key("member-list")).MinHeight(0).Padding(18, 10, 0, 10).Gap(8)
	if two {
		col.Width(width).Shrink(0).Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, p.hairline, 0)
		})
	} else {
		col.Grow(1).MinWidth(0)
		w.paneBackground(c, p, col)
	}
	col.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(4).Padding(0, 0, 4, 8).Children(func() {
			ui.Text(c, "成员").FontSize(20).FontWeight(700).TextColor(p.text).Grow(1).MinWidth(0).SingleLine()
			if k.iconButton("refresh", "刷新", iconRefresh, w.busy).Clicked() {
				w.refreshCurrentView()
			}
		})
		ui.Row(c).Gap(6).Justify(ui.Center).Wrap().Children(func() {
			if k.action("manual-member", "手动创建", nil, w.busy, false).Clicked() {
				w.name = ""
				w.creating = true
			}
			if k.primaryAction("new-member", "邀请", iconPlus, w.busy).Clicked() {
				w.openInviteForm()
			}
		})
		ui.Row(c).Shrink(0).Children(func() {
			k.input("member-search", "搜索成员", "搜索", &w.memberQuery, 0, false)
		})
		users := w.visibleMembers()
		if len(users) == 0 {
			msg := "无匹配成员"
			if len(w.users) == 0 {
				msg = "暂无成员记录"
			}
			ui.Text(c, msg).FontSize(13).TextColor(p.muted).Margin(10, 0, 0, 8)
			return
		}
		// Only the rows in view are built; the last one leaves room for notices.
		w.memberRows.Key = func(i int) any { return users[i].ID }
		ui.List(c.Key("member-rows"), &w.memberRows, len(users), func(i int) {
			row := ui.Column(c).Padding(0, 0, 2, 0)
			if i == len(users)-1 {
				row.Padding(0, 0, 88, 0)
			}
			row.Children(func() { w.memberRow(k, p, users[i]) })
		}).Grow(1).MinHeight(0)
	})
}

func (w *window) memberRow(k *kit, p palette, u cloud.User) {
	c := k.ctx()
	name := userDisplayName(u)
	selected := u.ID == w.selected || u.ID == w.opening || u.ID == w.space.ID
	summary, _ := memberListSummary(u)
	b := k.button(c.Key("member-" + u.ID)).Label(name).Selected(selected).Disabled(w.busy).
		MinHeight(52).Shrink(0).PaddingX(8).Gap(10).Radius(12).AlignItems(ui.Center).Justify(ui.Start).Tooltip(summary)
	if w.busy {
		b.Cursor(ui.CursorDefault)
	}
	bg := ui.Transparent
	if selected {
		bg = p.accent.Alpha(.12)
	} else if b.Hovered() && !w.busy {
		bg = p.hover
	}
	b.Background(k.tint(b, "row", bg)).Children(func() {
		avatar(c, name, 32, w.memberTone(u.ID))
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0)
				if u.Admin && name != "管理员" {
					k.badge("管理员", p.accentInk, p.accent.Alpha(.12))
				}
			})
			ui.Text(c, w.memberPresence(u)).FontSize(12).TextColor(p.muted).SingleLine()
		})
	})
	if b.Clicked() {
		w.openMember(u)
	}
}

func (w *window) setDisabledTask(id string, disabled bool) {
	w.do("成员状态已更新", func() error { return managed(cloud.LocalSetUserDisabled(w.dir, id, disabled)) })
}

func (w *window) backupSpaceTask(userID string) task {
	return func() (func(), error) {
		path, ok, err := cloud.LocalBackupUser(w.dir, userID)
		if err = managed(ok, err); err != nil {
			return nil, err
		}
		invalidateDiskUsageCache(w.dir)
		return func() { w.setNotice("已校验并保存到数据目录 · " + filepath.Base(path)) }, nil
	}
}

func (w *window) memberDetails(k *kit, u cloud.User, width float32) {
	c := k.ctx()
	if w.policyUserID != u.ID {
		w.syncMemberPolicyDraft(u)
	}
	if w.passwordReset != nil && w.passwordReset.Expires > 0 && time.Now().Unix() >= w.passwordReset.Expires {
		w.passwordReset = nil
	}
	slots := w.deviceSlots()
	w.memberHeader(k, u)

	if !u.Disabled && !u.Admin && w.confirm == "disable"+u.ID {
		ui.Box(c).Height(14)
		k.card(func() {
			k.detailRow("停用成员", "暂时阻止该成员的所有设备访问，保留已有数据。", func() {
				k.confirm("disable"+u.ID, "停用成员", w.busy, func() { w.setDisabledTask(u.ID, true) })
			})
		})
	}

	side := fmt.Sprintf("%d 台", len(slots))
	if u.DeviceLimit > 0 {
		side = fmt.Sprintf("%d / %d", len(slots), u.DeviceLimit)
	}
	k.section("设备", side)
	w.deviceGrid(k, u, slots, width)
	if !w.policyUnlimited && w.policyLimit > 0 && len(slots) > w.policyLimit {
		k.footWarn(fmt.Sprintf("当前已授权 %d 台，高于上限 %d 台。现有设备已保留，系统将阻止新增授权，可手动移除。", len(slots), w.policyLimit))
	}

	w.storageSection(k, u)

	k.section("权限", "")
	draftLimit := w.currentMemberDeviceLimit()
	k.card(func() {
		k.row("设备数量上限", "", func() {
			k.stepper("member-limit", &w.policyLimit, 1, 1000, &w.policyUnlimited, w.busy)
			enter := k.entered
			if draftLimit != u.DeviceLimit && (k.primaryAction("apply-member-limit", "应用", nil, w.busy).Clicked() || enter && !w.busy) {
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
	k.section("账号管理", "")
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		if !u.Disabled && k.action("member-password", "重置密码", iconKey, w.busy, false).Clicked() {
			w.performSelection(w.issuePasswordResetTask(u.ID))
		}
		if k.action("member-backup", "备份个人空间", iconArchive, w.busy, false).Clicked() {
			w.performSelection(w.backupSpaceTask(u.ID))
		}
	})
	if !u.Admin {
		k.foot("停用后保留数据，可随时恢复。删除将清除云端数据。")
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if !u.Disabled {
				k.confirm("quick-disable"+u.ID, "停用账号", w.busy, func() { w.setDisabledTask(u.ID, true) })
			}
			if k.softDangerAction("delete-member", "删除成员", nil, w.busy).Clicked() {
				w.deleteID, w.deleteName = u.ID, ""
			}
		})
	}
}

func (w *window) memberHeader(k *kit, u cloud.User) {
	c, p := k.ctx(), k.p
	name := userDisplayName(u)
	acct := strings.TrimSpace(u.Username)
	if acct == "" {
		if u.HasPassword {
			acct = "已设密码"
		} else {
			acct = "未设登录密码"
		}
	}
	presence := w.memberPresence(u)
	if !u.Disabled {
		online := 0
		for _, d := range w.memberDevices {
			if d.Online {
				online++
			}
		}
		if online > 0 {
			presence = fmt.Sprintf("%d 台在线", online)
		}
	}
	var more ui.Element
	ui.Row(c).AlignItems(ui.Center).Gap(13).Margin(4, 0, 0, 0).Children(func() {
		avatar(c, name, 48, w.memberTone(u.ID))
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(22).FontWeight(700).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0).Tooltip(name)
				if u.Admin && name != "管理员" {
					k.badge("管理员", p.accentInk, p.accent.Alpha(.12))
				} else if u.Disabled {
					k.badge("已停用", p.muted, p.hover)
				}
			})
			ui.Text(c, presence+" · "+acct).FontSize(12.5).TextColor(p.muted).SingleLine()
		})
		if u.Disabled && !u.Admin && k.action("enable"+u.ID, "启用成员", nil, w.busy, false).Clicked() {
			w.setDisabledTask(u.ID, false)
		}
		more = k.button(c.Key("member-more")).Size(34, 34).Shrink(0).Radius(999).Center().
			Label("更多操作").Disabled(w.busy).Border(1, p.hairline)
		ink := p.text
		if w.busy {
			ink = p.disabledFg
			more.Cursor(ui.CursorDefault)
		} else if more.Hovered() {
			more.Background(p.hover)
		}
		more.Children(func() { ui.Icon(c, iconDots).Size(17, 17).TextColor(ink) })
		if more.Clicked() {
			w.menuOpen = !w.menuOpen
		}
	})
	ui.PopoverBase(c, more, &w.menuOpen, func(panel ui.Element) {
		panel.AttachTo(more, ui.AnchorBottomEnd, ui.AnchorTopEnd).Margin(6, 0, 0, 0).Width(204).Padding(6).Gap(2).
			Radius(14).Background(p.surface).Border(1, p.cardEdge).Shadow(0, 14, 34, -8, ui.RGBA(0, 0, 0, .3))
		panel.Children(func() {
			if !u.Disabled && k.menuItem("reset-pwd", "重置密码", iconKey, p.text) {
				w.menuOpen = false
				w.performSelection(w.issuePasswordResetTask(u.ID))
			}
			if !u.Disabled && !w.reachable() && k.menuItem("pair-local", "本机配对", iconDevice, p.text) {
				w.menuOpen = false
				w.pair(u.ID)
			}
			if k.menuItem("backup-space", "备份个人空间", iconArchive, p.text) {
				w.menuOpen = false
				w.performSelection(w.backupSpaceTask(u.ID))
			}
			if !u.Admin && k.menuItem("remove-account", "删除账号", iconStop, p.danger) {
				w.menuOpen = false
				w.deleteID, w.deleteName = u.ID, ""
			}
			if !u.Disabled && !u.Admin && k.menuItem("disable", "停用成员", iconStop, p.danger) {
				w.menuOpen = false
				w.confirm = "disable" + u.ID
			}
		})
	})
}

const unnamedDevice = "未命名设备"

// platformName spells what a client reported the way its maker does.
func platformName(raw string) string {
	raw = strings.TrimSpace(raw)
	switch strings.ToLower(raw) {
	case "":
		return "未知系统"
	case "windows":
		return "Windows"
	case "android":
		return "Android"
	case "macos", "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "ios":
		return "iOS"
	case "ipados":
		return "iPadOS"
	}
	return raw
}

type deviceSlot struct {
	id, name, platform, legacy string
	online                     bool
	seen                       int64
}

func (w *window) deviceSlots() []deviceSlot {
	clean := func(name string) string {
		if name = strings.TrimSpace(name); name == "" || name == "设备" {
			return unnamedDevice
		}
		return name
	}
	var out []deviceSlot
	for _, d := range w.memberDevices {
		name := clean(d.Name)
		if name == unnamedDevice {
			name += " " + d.Hash[:min(len(d.Hash), 6)]
		}
		out = append(out, deviceSlot{id: d.Hash, name: name, platform: platformName(d.Platform), online: d.Online, seen: d.LastSeenAt})
	}
	if len(out) > 0 {
		return out
	}
	for _, id := range w.devices {
		out = append(out, deviceSlot{id: id, name: clean(w.deviceNames[id]), legacy: "设备标识  " + id[:min(len(id), 12)]})
	}
	return out
}

func (d deviceSlot) status() string {
	if d.legacy != "" {
		return d.legacy
	}
	if !d.online && d.seen > 0 {
		return d.platform + " · " + relativeSeen(d.seen, time.Now())
	}
	if !d.online {
		return d.platform + " · 离线"
	}
	return d.platform
}

func (d deviceSlot) tip() string {
	tip := "设备标识 " + d.id[:min(len(d.id), 12)]
	if d.seen > 0 {
		tip += " · 最后在线 " + time.Unix(d.seen, 0).Format("01-02 15:04")
	}
	return tip
}

func (d deviceSlot) icon() *ui.SVG {
	switch strings.ToLower(d.platform) {
	case "android", "ios", "ipados":
		return iconPhone
	}
	return iconDevice
}

func (w *window) revokeDevice(u cloud.User, id string) {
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
}

// deviceGrid shows devices as slots, or as rows where slots would be too narrow.
func (w *window) deviceGrid(k *kit, u cloud.User, slots []deviceSlot, width float32) {
	c, p := k.ctx(), k.p
	addable := !u.Disabled
	remote := w.reachable()
	add := func() {
		if remote {
			w.pair(u.ID)
		} else {
			w.openHelpShortcut()
		}
	}
	addLabel := "添加设备"
	if !remote {
		addLabel = "设置设备连接"
	}
	if winW, _ := c.Size(); width < 300 || winW < 600 {
		k.card(func() {
			if len(slots) == 0 {
				k.stateRow("暂未授权任何设备", "", nil)
			}
			for _, d := range slots {
				status := d.status()
				if d.online {
					status = "在线 · " + status
				}
				k.deviceRow(d.id, d.name, status, d.icon(), func() {
					k.confirm("revoke"+d.id, "移除", w.busy, func() { w.revokeDevice(u, d.id) })
				})
			}
		})
		if strings.HasPrefix(w.confirm, "revoke") {
			k.foot("移除后，该设备需重新配对。")
		}
		if addable {
			ui.Row(c).Margin(8, 0, 0, 0).Justify(ui.Center).Children(func() {
				button := k.primaryAction
				if !remote {
					button = func(key, label string, icon *ui.SVG, disabled bool) ui.Element {
						return k.action(key, label, icon, disabled, false)
					}
				}
				if button("add-device", addLabel, iconPlus, w.busy).Clicked() {
					add()
				}
			})
			if !remote {
				k.foot(w.connectionHint())
			}
		}
		return
	}
	columns := 2
	if width >= 450 {
		columns = 3
	}
	if len(slots) == 0 && !addable {
		k.card(func() { k.stateRow("暂未授权任何设备", "", nil) })
		return
	}
	ui.Grid(c.Key("slots")).Columns(columns).Gap(10).Children(func() {
		for _, d := range slots {
			w.deviceCard(k, u, d)
		}
		if !addable {
			return
		}
		b := k.button(c.Key("add-device")).Column().Height(124).Radius(14).Gap(6).Padding(8).
			Label(addLabel).Disabled(w.busy).Justify(ui.Center).AlignItems(ui.Center)
		fill, hover, edge, ink := p.accent.Alpha(.05), p.accent.Alpha(.10), p.accent.Alpha(.55), p.accentInk
		if !remote {
			// Setting up the address is a detour, not a call to action or an error.
			fill, hover, edge, ink = ui.Transparent, p.hover, p.muted.Alpha(.45), p.muted
		}
		if b.Hovered() && !w.busy {
			fill = hover
		}
		if w.busy {
			b.Cursor(ui.CursorDefault)
			fill, edge, ink = p.disabledBg, p.hairline, p.disabledFg
		}
		b.Background(k.tint(b, "slot", fill)).Border(1, edge).BorderStyle(ui.BorderDashed).Children(func() {
			ui.Icon(c, iconPlus).Size(18, 18).TextColor(ink)
			ui.Text(c, addLabel).FontSize(13.5).FontWeight(600).TextColor(ink).SingleLine()
			if !remote {
				hint := "当前仅启用本机访问"
				if w.LAN {
					hint = "请检查局域网网卡"
				}
				ui.Text(c, hint).FontSize(12).TextColor(p.muted).SingleLine()
			}
		})
		if b.Clicked() {
			add()
		}
	})
}

func (w *window) deviceCard(k *kit, u cloud.User, d deviceSlot) {
	c, p := k.ctx(), k.p
	key := "revoke" + d.id
	ui.Column(c.Key("slot-"+d.id)).MinHeight(124).MinWidth(0).Padding(12).Radius(14).Background(p.cardFill).Border(1, p.cardEdge).Children(func() {
		if w.confirm == key {
			ui.Text(c, d.name).FontSize(13.5).FontWeight(600).TextColor(p.text).SingleLine()
			ui.Text(c, "移除后需重新配对").FontSize(12).TextColor(p.muted).SingleLine()
			ui.Box(c).Grow(1)
			ui.Row(c).Gap(6).Wrap().Children(func() {
				k.confirm(key, "移除", w.busy, func() { w.revokeDevice(u, d.id) })
			})
			return
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(34, 34).Radius(10).Center().Background(p.hover).Children(func() {
				ui.Icon(c, d.icon()).Size(17, 17).TextColor(p.text)
			})
			ui.Box(c).Grow(1)
			remove := k.iconButton("x-"+d.id, "移除", iconClose, w.busy)
			remove.Size(26, 26).Tooltip("移除设备")
			if remove.Clicked() {
				w.confirm = key
			}
		})
		ui.Box(c).Grow(1)
		ui.Text(c, d.name).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine().Tooltip(d.name)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Tooltip(d.tip()).Children(func() {
			dot := p.faint
			if d.online {
				dot = p.ok
			}
			ui.Box(c).Size(6, 6).Shrink(0).Radius(999).Background(dot)
			ui.Text(c, d.status()).FontSize(12).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
		})
	})
}

func (w *window) storageSection(k *kit, u cloud.User) {
	c, p := k.ctx(), k.p
	text := "暂时无法读取"
	if w.usage.Used >= 0 {
		text = "不限"
		if w.usage.Limit > 0 {
			text = formatBytes(w.usage.Used) + " / " + formatBytes(w.usage.Limit)
		}
	}
	k.section("存储", text)
	k.card(func() {
		ui.Row(c).Padding(12, 14).Gap(14).AlignItems(ui.Center).Children(func() {
			if w.usage.Used >= 0 && w.usage.Limit > 0 {
				frac := min(float32(w.usage.Used)/float32(w.usage.Limit), 1)
				ui.Box(c).Grow(1).Height(8).Label("存储用量").Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.Fill(r, p.press, 4)
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, p.accent, 4)
				})
			} else if w.usage.Used >= 0 {
				ui.Text(c, "已用 "+formatBytes(w.usage.Used)).FontSize(14).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
			} else {
				ui.Box(c).Grow(1)
			}
			if k.action("storage"+u.ID, "调整上限", nil, w.busy, false).Clicked() {
				w.performSelection(w.loadSpace(u, ""))
			}
		})
	})
}

func (k *kit) deviceRow(id, name, detail string, icon *ui.SVG, control func()) {
	c, p := k.ctx(), k.p
	first := k.rows == 0
	k.rows++
	ui.Row(c.Key("device-"+id)).MinHeight(64).Padding(10, 12, 10, 16).Gap(12).AlignItems(ui.Center).Draw(func(pt *ui.Painter, r ui.Rect) {
		if !first {
			pt.Fill(ui.Rect{X: r.X + 48, Y: r.Y, W: r.W - 48, H: 1}, p.hairline, 0)
		}
	}).Children(func() {
		ui.Icon(c, icon).Size(20, 20).Shrink(0).TextColor(p.muted)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine().Tooltip(name)
			ui.Text(c, detail).FontSize(12).TextColor(p.muted).SingleLine().Tooltip(detail)
		})
		control()
	})
}
