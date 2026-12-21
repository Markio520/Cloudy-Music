package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

var (
	okColor              = ui.Hex("#30a46c")
	approvalPollInterval = 2 * time.Second
)

const (
	passwordModeSetup = iota
	passwordModeChange
)

type firstJoinPrompt struct {
	open     bool
	nickname string
	username string
	password string
	repeat   string
	err      string
	busy     bool
	showPass bool
}

type accountPasswordModal struct {
	open            bool
	mode            int
	username        string
	currentPassword string
	newPassword     string
	repeat          string
	err             string
	busy            bool
}

type passwordResetModal struct {
	open        bool
	base        string
	username    string
	resetCode   string
	newPassword string
	repeat      string
	err         string
	busy        bool
}

type deviceLimitModal struct {
	open           bool
	current        int
	limit          int
	user           string
	loggedIn       bool
	base           string
	username       string
	password       string
	requestedLimit int
	reason         string
	err            string
	submitted      bool
	busy           bool
}

type pendingApprovalModal struct {
	open       bool
	base       string
	dir        string
	approvalID string
	mode       string
	pollToken  string
	expires    int64
	current    int
	limit      int
	status     string
	message    string
	cancel     context.CancelFunc
	timer      *time.Timer
	seq        uint64
}

type deviceApproveModal struct {
	open     bool
	requests []cloud.ApprovalRequest
	busy     bool
	err      string
}

func firstRuneString(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "我"
	}
	for _, r := range s {
		return string(r)
	}
	return "我"
}

func approvalModeLabel(mode string) string {
	switch mode {
	case cloud.ApprovalAdmin:
		return "管理员审批"
	case cloud.ApprovalSelf:
		return "自主管理"
	default:
		return "已授权设备确认"
	}
}

func formatPlatformLabel(platform string) string {
	p := strings.TrimSpace(platform)
	switch strings.ToLower(p) {
	case "":
		return "桌面端"
	case "windows":
		return "Windows"
	case "darwin", "macos":
		return "macOS"
	case "linux":
		return "Linux"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	case "ipados":
		return "iPadOS"
	default:
		return p
	}
}

func formatDeviceQuota(count, limit int) string {
	if limit > 0 {
		return fmt.Sprintf("%d / %d 台", count, limit)
	}
	return fmt.Sprintf("%d / 不限", count)
}

func formatDeviceDetail(d cloud.AccountDevice) string {
	var parts []string
	parts = append(parts, formatPlatformLabel(d.Platform))
	if d.Current {
		parts = append(parts, "当前设备")
	}
	if d.Online {
		parts = append(parts, "在线")
	} else if d.LastSeenAt > 0 {
		parts = append(parts, "离线 · 上次连接 "+time.Unix(d.LastSeenAt, 0).Local().Format("01-02 15:04"))
	} else {
		parts = append(parts, "离线")
	}
	return strings.Join(parts, " · ")
}

func (a *app) effectiveAccountInfo() cloud.AccountInfo {
	s := &a.privateCloud
	if s.accountInfo != nil {
		return *s.accountInfo
	}
	id := s.identity
	nick := strings.TrimSpace(id.Nickname)
	if nick == "" {
		nick = strings.TrimSpace(id.UserName)
	}
	if nick == "" {
		nick = "家庭成员"
	}
	user := strings.TrimSpace(id.Username)
	if user == "" && id.HasPassword {
		user = strings.TrimSpace(id.UserName)
	}
	mode := id.ApprovalMode
	if mode == "" {
		mode = cloud.ApprovalDevice
	}
	count := id.DeviceCount
	if count == 0 && len(s.own.devices) > 0 {
		count = len(s.own.devices)
	}
	return cloud.AccountInfo{
		UserID:            id.UserID,
		Nickname:          nick,
		Username:          user,
		HasPassword:       id.HasPassword,
		Admin:             id.Admin,
		JoinedAt:          id.JoinedAt,
		DeviceLimit:       id.DeviceLimit,
		DeviceCount:       count,
		OnlineCount:       id.OnlineCount,
		ApprovalMode:      mode,
		AllowSelfRemove:   id.AllowSelfRemove,
		AllowPassword:     id.AllowPassword,
		CurrentDeviceName: id.DeviceName,
	}
}

func (a *app) sidebarAccountSummary(p palette) (name, sub string, subColor ui.Color, initial string, avBg, avFg, border ui.Color, online bool) {
	s := &a.privateCloud
	if s.device.Token == "" || s.revoked {
		return "本地用户", "未连接私人云", p.muted, "", p.hover, p.muted, p.hairline, false
	}
	info := a.effectiveAccountInfo()
	name = strings.TrimSpace(info.Nickname)
	if name == "" {
		name = "家庭成员"
	}
	initial = firstRuneString(name)
	prefix := "已同步"
	if s.pendingBind {
		prefix = "待确认"
	} else if s.syncing {
		prefix = "同步中"
	}
	if !info.HasPassword {
		return name, prefix + " · 未设密码", warnColor, initial, warnColor.Alpha(0.16), warnColor, p.hairline, true
	}
	if info.DeviceLimit > 0 {
		sub = fmt.Sprintf("%s · %d/%d 台", prefix, info.DeviceCount, info.DeviceLimit)
	} else if info.DeviceCount > 0 {
		sub = fmt.Sprintf("%s · %d 台", prefix, info.DeviceCount)
	} else {
		sub = prefix
	}
	return name, sub, okColor, initial, p.accent.Alpha(0.16), p.accent, p.accent.Alpha(0.32), true
}

func (a *app) refreshAccountInfo(force bool) {
	s := &a.privateCloud
	if s.device.Token == "" || s.revoked {
		return
	}
	if !force && s.busy {
		return
	}
	s.accountInfoRead++
	read, gen, d := s.accountInfoRead, s.gen, s.device
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		info, err := d.AccountInfo(ctx)
		a.cloudPost(func() {
			if !s.owns(d, gen) || read != s.accountInfoRead {
				return
			}
			if err != nil {
				a.noteCloudError(err)
				return
			}
			cp := info
			s.accountInfo = &cp
			if info.Nickname != "" {
				s.identity.Nickname = info.Nickname
				if s.identity.UserName == "" {
					s.identity.UserName = info.Nickname
				}
			}
			s.identity.Username = info.Username
			s.identity.HasPassword = info.HasPassword
			s.identity.Admin = info.Admin
			s.identity.JoinedAt = info.JoinedAt
			s.identity.DeviceLimit = info.DeviceLimit
			s.identity.DeviceCount = info.DeviceCount
			s.identity.OnlineCount = info.OnlineCount
			s.identity.ApprovalMode = info.ApprovalMode
			s.identity.AllowSelfRemove = info.AllowSelfRemove
			s.identity.AllowPassword = info.AllowPassword
			if info.CurrentDeviceName != "" {
				s.identity.DeviceName = info.CurrentDeviceName
			}
			a.redraw()
		})
	}()
}

func (a *app) loadMyDevicesBackground() {
	s := &a.privateCloud
	if !s.canUpload() {
		return
	}
	s.deviceRead++
	read, gen, d := s.deviceRead, s.gen, s.device
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		devices, devErr := d.MyDevices(ctx)
		info, infoErr := d.AccountInfo(ctx)
		a.cloudPost(func() {
			if !s.owns(d, gen) || read != s.deviceRead {
				return
			}
			if devErr != nil {
				a.noteCloudError(devErr)
				return
			}
			s.own.devices = devices
			if infoErr == nil && info.UserID != "" {
				cp := info
				s.accountInfo = &cp
			}
			a.redraw()
		})
	}()
}

func (a *app) saveMyNickname(nickname string) {
	s := &a.privateCloud
	nickname = strings.TrimSpace(nickname)
	if nickname == "" || utf8.RuneCountInString(nickname) > 48 {
		a.say("cloud", "昵称需为 1 到 48 个字符")
		return
	}
	if !s.canUpload() || s.busy {
		return
	}
	d, gen := s.device, s.gen
	s.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := d.UpdateNickname(ctx, nickname)
		var refreshed *cloud.AccountInfo
		if err == nil {
			if info, iErr := d.AccountInfo(ctx); iErr == nil && info.UserID != "" {
				refreshed = &info
			}
		}
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			s.busy = false
			if err != nil {
				a.noteCloudError(err)
				a.say("cloud", err.Error())
				a.afterCloudBusy()
				return
			}
			s.editingNickname = false
			s.nicknameDraft = ""
			if refreshed != nil {
				s.accountInfo = refreshed
			} else if s.accountInfo != nil {
				s.accountInfo.Nickname = nickname
			}
			s.identity.Nickname = nickname
			a.say("cloud", "昵称已更新")
			a.afterCloudBusy()
			a.redraw()
		})
	}()
}

func (a *app) renameMyDevice(hash, name string) {
	s := &a.privateCloud
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 48 {
		a.say("cloud", "设备名称需为 1 到 48 个字符")
		return
	}
	if !s.canUpload() || s.busy {
		return
	}
	d, gen := s.device, s.gen
	s.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := d.RenameDevice(ctx, hash, name)
		var devices []cloud.AccountDevice
		var info *cloud.AccountInfo
		if err == nil {
			devices, _ = d.MyDevices(ctx)
			if inf, iErr := d.AccountInfo(ctx); iErr == nil && inf.UserID != "" {
				info = &inf
			}
		}
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			s.busy = false
			if err != nil {
				a.noteCloudError(err)
				a.say("cloud", err.Error())
				a.afterCloudBusy()
				return
			}
			s.renamingHash = ""
			s.renameDraft = ""
			if devices != nil {
				s.own.devices = devices
			}
			if info != nil {
				s.accountInfo = info
				if info.CurrentDeviceName != "" {
					s.identity.DeviceName = info.CurrentDeviceName
				}
			}
			a.say("cloud", "设备名称已更新")
			a.afterCloudBusy()
			a.redraw()
		})
	}()
}

func (a *app) removeMyDevice(hash string) {
	s := &a.privateCloud
	if !s.canUpload() || s.busy {
		return
	}
	d, gen := s.device, s.gen
	s.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := d.RemoveDevice(ctx, hash)
		var devices []cloud.AccountDevice
		var info *cloud.AccountInfo
		if err == nil {
			devices, _ = d.MyDevices(ctx)
			if inf, iErr := d.AccountInfo(ctx); iErr == nil && inf.UserID != "" {
				info = &inf
			}
		}
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			s.busy = false
			if err != nil {
				a.noteCloudError(err)
				a.say("cloud", err.Error())
				a.afterCloudBusy()
				return
			}
			s.confirmRemoveHash = ""
			if devices != nil {
				s.own.devices = devices
			}
			if info != nil {
				s.accountInfo = info
			}
			a.say("cloud", "已移除该设备授权")
			a.afterCloudBusy()
			a.redraw()
		})
	}()
}

func (a *app) openPasswordModal(mode int) {
	info := a.effectiveAccountInfo()
	a.privateCloud.passwordModal = &accountPasswordModal{
		open:     true,
		mode:     mode,
		username: info.Username,
	}
	a.redraw()
}

func (a *app) openPasswordReset(base, code, username string) {
	a.privateCloud.resetModal = &passwordResetModal{
		open:      true,
		base:      strings.TrimRight(strings.TrimSpace(base), "/"),
		username:  strings.TrimSpace(username),
		resetCode: strings.TrimSpace(code),
	}
	a.redraw()
}

func (a *app) openDeviceLimitModal(current, limit int, user string, loggedIn bool, base, username, password string) {
	reqLimit := limit + 1
	if current+1 > reqLimit {
		reqLimit = current + 1
	}
	if reqLimit < 2 {
		reqLimit = 2
	}
	if reqLimit > 20 {
		reqLimit = 20
	}
	a.privateCloud.limitModal = &deviceLimitModal{
		open:           true,
		current:        current,
		limit:          limit,
		user:           user,
		loggedIn:       loggedIn,
		base:           strings.TrimRight(strings.TrimSpace(base), "/"),
		username:       strings.TrimSpace(username),
		password:       password,
		requestedLimit: reqLimit,
	}
	a.redraw()
}

func (s *privateCloudState) stopApprovalPolling() {
	m := s.pendingApproval
	if m == nil {
		return
	}
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
}

func (a *app) openPendingApprovalModal(base, dir string, pend *cloud.PendingApprovalError) {
	if pend == nil {
		return
	}
	s := &a.privateCloud
	s.stopApprovalPolling()
	seq := uint64(1)
	if s.pendingApproval != nil {
		seq = s.pendingApproval.seq + 1
	}
	s.pendingApproval = &pendingApprovalModal{
		open:       true,
		base:       strings.TrimRight(strings.TrimSpace(base), "/"),
		dir:        dir,
		approvalID: pend.ApprovalID,
		mode:       pend.ApprovalMode,
		pollToken:  pend.PollToken,
		expires:    pend.Expires,
		current:    pend.Current,
		limit:      pend.Limit,
		status:     cloud.ApprovalStatusPending,
		message:    "正在等待确认，自动刷新中…",
		seq:        seq,
	}
	a.scheduleApprovalPoll(seq, approvalPollInterval)
	a.redraw()
}

func (a *app) scheduleApprovalPoll(seq uint64, delay time.Duration) {
	s := &a.privateCloud
	m := s.pendingApproval
	if m == nil || !m.open || m.seq != seq || m.status != cloud.ApprovalStatusPending {
		return
	}
	if delay <= 0 {
		delay = 2 * time.Second
	}
	if m.timer != nil {
		m.timer.Stop()
	}
	m.timer = time.AfterFunc(delay, func() {
		a.cloudPost(func() {
			a.pollPendingApprovalOnce(seq)
		})
	})
}

func (a *app) pollPendingApprovalOnce(seq uint64) {
	s := &a.privateCloud
	m := s.pendingApproval
	if m == nil || !m.open || m.seq != seq || m.status != cloud.ApprovalStatusPending {
		return
	}
	if m.expires > 0 && time.Now().Unix() >= m.expires {
		m.status = cloud.ApprovalStatusExpired
		m.message = "授权请求已过期，请重新发起连接"
		s.stopApprovalPolling()
		a.redraw()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	m.cancel = cancel
	base, token, dir := m.base, m.pollToken, m.dir
	go func() {
		res, err := cloud.PollDeviceApproval(ctx, base, token)
		cancel()
		a.cloudPost(func() {
			cur := s.pendingApproval
			if cur == nil || !cur.open || cur.seq != seq {
				return
			}
			cur.cancel = nil
			if err != nil {
				if cur.expires > 0 && time.Now().Unix() >= cur.expires {
					cur.status = cloud.ApprovalStatusExpired
					cur.message = "授权请求已过期，请重新发起连接"
					s.stopApprovalPolling()
					a.redraw()
					return
				}
				cur.message = "连接波动，正在继续等待确认…"
				a.scheduleApprovalPoll(seq, approvalPollInterval)
				a.redraw()
				return
			}
			switch res.Status {
			case cloud.ApprovalStatusApproved, cloud.ApprovalStatusClaimed:
				if res.Token != "" && res.Library != "" {
					s.stopApprovalPolling()
					s.pendingApproval = nil
					d := cloud.Device{Base: base, Token: res.Token, Library: res.Library}
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						return n.acceptDevice(ctx, dir, d)
					})
					a.say("cloud", "新设备已获授权")
					a.redraw()
					return
				}
				a.scheduleApprovalPoll(seq, approvalPollInterval)
			case cloud.ApprovalStatusRejected:
				cur.status = cloud.ApprovalStatusRejected
				cur.message = "授权请求已被拒绝"
				s.stopApprovalPolling()
			case cloud.ApprovalStatusExpired:
				cur.status = cloud.ApprovalStatusExpired
				cur.message = "授权请求已过期，请重新发起连接"
				s.stopApprovalPolling()
			default:
				if res.ApprovalMode != "" {
					cur.mode = res.ApprovalMode
				}
				if res.Expires > 0 {
					cur.expires = res.Expires
				}
				cur.message = "正在等待确认，自动刷新中…"
				a.scheduleApprovalPoll(seq, approvalPollInterval)
			}
			a.redraw()
		})
	}()
}

func (a *app) openDeviceApproveModal(reqs []cloud.ApprovalRequest) {
	if len(reqs) == 0 {
		return
	}
	cp := make([]cloud.ApprovalRequest, len(reqs))
	copy(cp, reqs)
	a.privateCloud.approveModal = &deviceApproveModal{
		open:     true,
		requests: cp,
	}
	a.redraw()
}

func (a *app) resolvePendingDeviceApproval(id string, approve bool) {
	s := &a.privateCloud
	m := s.approveModal
	if m == nil || m.busy || !s.canUpload() {
		return
	}
	d, gen := s.device, s.gen
	m.busy = true
	m.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := d.ResolveDeviceApproval(ctx, id, approve)
		var info *cloud.AccountInfo
		var devices []cloud.AccountDevice
		if err == nil {
			if inf, iErr := d.AccountInfo(ctx); iErr == nil && inf.UserID != "" {
				info = &inf
			}
			devices, _ = d.MyDevices(ctx)
		}
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			cur := s.approveModal
			if cur == nil {
				return
			}
			cur.busy = false
			if err != nil {
				a.noteCloudError(err)
				cur.err = err.Error()
				a.redraw()
				return
			}
			if info != nil {
				s.accountInfo = info
			}
			if devices != nil {
				s.own.devices = devices
			}
			remaining := make([]cloud.ApprovalRequest, 0, len(cur.requests))
			for _, r := range cur.requests {
				if r.ID != id {
					remaining = append(remaining, r)
				}
			}
			if info != nil && len(info.PendingApprovals) > 0 {
				remaining = append([]cloud.ApprovalRequest(nil), info.PendingApprovals...)
			}
			if len(remaining) == 0 {
				s.approveModal = nil
			} else {
				cur.requests = remaining
			}
			if approve {
				a.say("cloud", "已允许新设备登录")
			} else {
				a.say("cloud", "已拒绝登录请求")
			}
			a.redraw()
		})
	}()
}

func settingsFootnote(c *ui.Context, ink paneInk, text string) {
	ui.Text(c, text).FontSize(12).TextColor(ink.muted).LineHeight(1.45).Margin(8, 14, 0, 14)
}

func (a *app) settingsMyAccountPage(k *settingsKit) {
	s := &a.privateCloud
	c, ink := k.context(), k.ink
	dir, err := a.cloudDataDir()
	if err != nil {
		k.group("", func() {
			k.rowOf(settingRow{label: "无法打开音乐库", desc: "请检查本机数据目录的访问权限。", warn: true}, func() {})
		})
		return
	}

	// Disconnected or revoked: clean local mode card with connect & reset actions.
	if s.device.Token == "" || s.revoked {
		k.group("", func() {
			k.block("本地用户 离线本地模式 未连接私人云", func() {
				ui.Row(c).Padding(16, 16).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(44, 44).Radius(999).Center().Shrink(0).Background(ink.hover).Children(func() {
						ui.Icon(c, iconUser).Size(20, 20).TextColor(ink.muted)
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, "本地用户").FontSize(16).FontWeight(700)
						sub := "离线本地模式 · 未连接私人云"
						if s.revoked {
							sub = "设备授权已失效 · 本地音乐已保留"
						}
						ui.Text(c, sub).FontSize(12.5).TextColor(ink.muted)
					})
				})
			})
		})
		k.group("私人云账号", func() {
			k.row("连接私人云", "加入家庭私人云或登录已有账号", func() {
				if k.cloudPrimary("my-account-connect", "连接或加入私人云", s.busy) {
					if s.revoked {
						s.resetDisconnected(1)
					}
					a.settingsView.tab = settingsHome
				}
			})
			k.row("忘记登录密码", "使用管理员提供的一次性重置码", func() {
				if k.button("my-account-reset", "使用重置码重置密码", nil, s.busy, false).Clicked() {
					a.openPasswordReset(s.pairBase, "", s.account.user)
				}
			})
		})
		if !k.probe && !k.searching {
			settingsFootnote(c, ink, "本地音乐与离线播放始终独立可用，连接私人云完全可选。")
		}
		return
	}

	// Auto-fetch fresh AccountInfo once when visiting My Account without blocking sync.
	if !k.probe && !k.searching && s.accountInfo == nil && s.accountInfoRead == 0 {
		a.refreshAccountInfo(false)
	}

	if s.myDevicesSubpage && !k.searching && !k.probe {
		a.settingsMyDevicesSubpage(k, dir)
		return
	}

	info := a.effectiveAccountInfo()
	nickname := strings.TrimSpace(info.Nickname)
	if nickname == "" {
		nickname = "家庭成员"
	}

	// Profile Header Card
	k.group("", func() {
		k.block("我的账号 "+nickname+" "+s.device.Base, func() {
			avBg, avFg := a.pal.accent.Alpha(0.16), a.pal.accent
			if !info.HasPassword {
				avBg, avFg = warnColor.Alpha(0.16), warnColor
			}
			syncState := "已同步"
			if s.pendingBind {
				syncState = "待确认首次同步"
			} else if s.syncing {
				syncState = "正在同步"
			} else if !a.settings.CloudAutoSync {
				syncState = "自动同步已关闭"
			}
			ui.Row(c).Padding(16, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(44, 44).Radius(999).Center().Shrink(0).Background(avBg).Children(func() {
					ui.Text(c, firstRuneString(nickname)).FontSize(17).FontWeight(700).TextColor(avFg)
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, nickname).FontSize(16).FontWeight(700).SingleLine().Shrink(1).MinWidth(0)
						if info.Admin {
							ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(a.pal.accent.Alpha(0.14)).Children(func() {
								ui.Text(c, "管理员").FontSize(11).FontWeight(600).TextColor(a.pal.accent)
							})
						}
					})
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(7, 7).Radius(999).Shrink(0).Background(okColor)
						ui.Text(c, s.device.Base+" · "+syncState).FontSize(12.5).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0)
					})
				})
				if !info.HasPassword && info.AllowPassword {
					if k.button("header-set-pwd", "设置账号密码", nil, s.busy, false).Clicked() {
						a.openPasswordModal(passwordModeSetup)
					}
				} else if s.pendingBind {
					if k.button("header-complete-bind", "去完成连接", nil, s.busy, false).Clicked() {
						a.settingsView.tab = settingsHome
					}
				} else if k.button("header-refresh", "刷新", nil, s.busy, false).Clicked() {
					a.refreshAccountInfo(true)
				}
			})
		})
	})

	// Group 1: 账号信息
	k.group("账号信息", func() {
		if s.editingNickname && !k.searching {
			k.row("昵称", "", func() {
				ui.Row(c.Key("nick-edit-box")).Width(170).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(ink.hover).Children(func() {
					in := a.editor(ui.TextInputBase(c.Key("nick-input"), &s.nicknameDraft)).Grow(1).MinWidth(0).FontSize(13).Label("修改昵称").Placeholder("输入新昵称").Disabled(s.busy)
					if in.Submitted() {
						a.saveMyNickname(s.nicknameDraft)
					}
				})
				if k.button("nick-save", "保存", nil, s.busy, false).Clicked() {
					a.saveMyNickname(s.nicknameDraft)
				}
				if k.button("nick-cancel", "取消", nil, s.busy, false).Clicked() {
					s.editingNickname = false
					s.nicknameDraft = ""
				}
			})
		} else {
			k.stateRow("昵称", nickname, func() {
				if s.canUpload() && k.button("nick-edit", "修改", nil, s.busy, false).Clicked() {
					s.editingNickname = true
					s.nicknameDraft = nickname
				}
			})
		}

		usernameText := strings.TrimSpace(info.Username)
		if usernameText == "" {
			usernameText = "未设置"
		}
		k.stateRow("登录用户名", usernameText, func() {})

		if !info.HasPassword {
			if info.AllowPassword {
				k.stateRow("登录密码", "未设置", func() {
					if k.button("pwd-setup", "去设置", nil, s.busy, false).Clicked() {
						a.openPasswordModal(passwordModeSetup)
					}
				})
			} else {
				k.stateRow("登录密码", "未开启密码登录", func() {})
			}
		} else {
			k.stateRow("登录密码", "已设置", func() {
				if k.button("pwd-change", "修改密码", nil, s.busy, false).Clicked() {
					a.openPasswordModal(passwordModeChange)
				}
			})
		}

		joined := "—"
		if info.JoinedAt > 0 {
			joined = time.Unix(info.JoinedAt, 0).Local().Format("2006-01-02")
		}
		k.stateRow("加入时间", joined, func() {})
	})

	// Group 2: 我的设备
	k.group("我的设备", func() {
		curDev := strings.TrimSpace(info.CurrentDeviceName)
		if curDev == "" {
			curDev = strings.TrimSpace(s.identity.DeviceName)
		}
		if curDev == "" {
			curDev = "当前设备"
		}
		k.stateRow("当前设备", curDev, func() {})
		k.row("已授权设备", "查看与管理本账号的已授权设备", func() {
			if k.button("open-my-devices", formatDeviceQuota(info.DeviceCount, info.DeviceLimit)+" ›", nil, s.busy || !s.canUpload(), false).Clicked() {
				s.myDevicesSubpage = true
				s.renamingHash = ""
				s.confirmRemoveHash = ""
				a.loadMyDevicesBackground()
			}
		})
		k.stateRow("新设备授权方式", approvalModeLabel(info.ApprovalMode), func() {})
		if len(info.PendingApprovals) > 0 {
			k.rowOf(settingRow{
				label: "新设备登录请求",
				desc:  fmt.Sprintf("%d 项待确认", len(info.PendingApprovals)),
				warn:  true,
				keep:  true,
			}, func() {
				if k.button("view-pending-approvals", "查看并处理", nil, s.busy, false).Clicked() {
					a.openDeviceApproveModal(info.PendingApprovals)
				}
			})
		}
	})

	// Group 3: 同步与操作
	k.group("同步与操作", func() {
		k.row("自动同步", "有更改时自动同步收藏与歌单", func() {
			k.toggle("my-account-autosync", "自动同步", &a.settings.CloudAutoSync, s.busy, func() {
				a.settings.setAutoSyncChoice(a.settings.CloudAutoSync)
				if a.settings.CloudAutoSync {
					a.scheduleAutoSyncPoll()
				} else {
					s.stopAutoTimers()
				}
			})
		})
		k.row("同步内容与备份", "前往私人云与同步管理范围与备份", func() {
			if k.button("open-cloud-sync", "私人云与同步 ›", nil, false, false).Clicked() {
				a.settingsView.tab = settingsHome
			}
		})
		k.rowOf(settingRow{label: "本机登录状态", desc: "撤销本机授权并保留本地音乐", keywords: "退出登录"}, func() {
			k.confirm("my-account-logout", "退出登录", s.busy, func() { a.logoutAccount(dir) })
		})
	})

	if !k.probe && !k.searching {
		settingsFootnote(c, ink, "退出登录仅撤销本机授权并保留本地音乐；空间大小与设备上限由管理员统一设置。")
	}
}

func (a *app) settingsMyDevicesSubpage(k *settingsKit, dir string) {
	_ = dir
	s := &a.privateCloud
	c, ink := k.context(), k.ink
	info := a.effectiveAccountInfo()
	devCount := info.DeviceCount
	if len(s.own.devices) > 0 {
		devCount = len(s.own.devices)
	}
	isFull := info.DeviceLimit > 0 && devCount >= info.DeviceLimit

	ui.Row(c.Key("my-devices-top")).AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(0, 40, 8, 0).Children(func() {
		if k.button("back-my-account", "‹ 我的账号", nil, false, false).Clicked() {
			s.myDevicesSubpage = false
			s.renamingHash = ""
			s.confirmRemoveHash = ""
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			quotaCol := okColor
			if isFull {
				quotaCol = warnColor
			}
			ui.Text(c, formatDeviceQuota(devCount, info.DeviceLimit)).FontSize(13).FontWeight(600).TextColor(quotaCol)
			if k.button("refresh-my-devices", "刷新", nil, s.busy, false).Clicked() {
				a.loadMyDevicesBackground()
			}
		})
	})

	ui.Text(c, "我的设备").FontSize(26).FontWeight(700).Margin(0, 40, 4, 4)

	if len(info.PendingApprovals) > 0 {
		k.group("待确认请求", func() {
			k.rowOf(settingRow{
				label: "新设备登录请求",
				desc:  fmt.Sprintf("%d 项待确认", len(info.PendingApprovals)),
				warn:  true,
				keep:  true,
			}, func() {
				if k.button("sub-view-approvals", "查看并处理", nil, s.busy, false).Clicked() {
					a.openDeviceApproveModal(info.PendingApprovals)
				}
			})
		})
	}

	k.group("已授权设备", func() {
		if len(s.own.devices) == 0 {
			k.stateRow("设备列表", "正在加载或暂无记录", func() {
				if k.button("empty-refresh-devices", "刷新", nil, s.busy, false).Clicked() {
					a.loadMyDevicesBackground()
				}
			})
		}
		for _, d := range s.own.devices {
			dev := d
			name := strings.TrimSpace(dev.Name)
			if name == "" {
				name = "未命名设备"
			}
			detail := formatDeviceDetail(dev)
			k.rowOf(settingRow{label: name, desc: detail, detail: true}, func() {
				if s.renamingHash == dev.Hash {
					ui.Row(c.Key("rename-box-" + dev.Hash)).Width(150).Height(30).PaddingX(8).Radius(8).AlignItems(ui.Center).Background(ink.hover).Children(func() {
						in := a.editor(ui.TextInputBase(c.Key("rename-in-"+dev.Hash), &s.renameDraft)).Grow(1).MinWidth(0).FontSize(12.5).Label("设备名称").Placeholder("输入设备名").Disabled(s.busy)
						if in.Submitted() {
							a.renameMyDevice(dev.Hash, s.renameDraft)
						}
					})
					if k.button("rename-save-"+dev.Hash, "保存", nil, s.busy, false).Clicked() {
						a.renameMyDevice(dev.Hash, s.renameDraft)
					}
					if k.button("rename-cancel-"+dev.Hash, "取消", nil, s.busy, false).Clicked() {
						s.renamingHash = ""
						s.renameDraft = ""
					}
					return
				}
				if k.button("rename-"+dev.Hash, "改名", nil, s.busy, false).Clicked() {
					s.renamingHash = dev.Hash
					s.renameDraft = name
					s.confirmRemoveHash = ""
				}
				if !dev.Current && (info.AllowSelfRemove || info.Admin) {
					if s.confirmRemoveHash == dev.Hash {
						if k.button("confirm-remove-"+dev.Hash, "确认移除", nil, s.busy, true).Clicked() {
							a.removeMyDevice(dev.Hash)
						}
						if k.button("cancel-remove-"+dev.Hash, "取消", nil, s.busy, false).Clicked() {
							s.confirmRemoveHash = ""
						}
					} else if k.button("remove-"+dev.Hash, "移除", nil, s.busy, true).Clicked() {
						s.confirmRemoveHash = dev.Hash
						s.renamingHash = ""
					}
				}
			})
		}

		if !isFull {
			k.addRow("add-new-device", "添加新设备…", func() {
				a.startInviteDevice()
			})
		} else {
			k.rowOf(settingRow{label: "添加新设备", desc: "已达到设备数量上限", warn: true, keep: true}, func() {
				if k.button("add-device-full", "添加新设备…", iconPlus, s.busy, false).Clicked() {
					a.openDeviceLimitModal(devCount, info.DeviceLimit, info.Nickname, true, s.device.Base, info.Username, "")
				}
				if k.button("request-quota-inline", "申请增加额度", nil, s.busy, false).Clicked() {
					a.openDeviceLimitModal(devCount, info.DeviceLimit, info.Nickname, true, s.device.Base, info.Username, "")
				}
			})
		}
	})

	settingsFootnote(c, ink, "离线设备同样占用授权名额；同一台已授权设备重连不会重复计数。")
}

// dialogCard wraps a list of rows in a native rounded settings card inside a modal.
func (a *app) dialogCard(c *ui.Context, ink paneInk, body func()) {
	fill, edge := a.cardColors()
	ui.Column(c).Margin(0, 24, 0, 24).Radius(14).Background(fill).Border(0.5, edge).Children(body)
}

func (a *app) dialogFieldRow(c *ui.Context, ink paneInk, first bool, key, label, placeholder string, value *string, secret, disabled bool) {
	line := ink.line.Alpha(0.75)
	ui.Row(c.Key(key)).Padding(8, 14).Gap(12).MinHeight(46).AlignItems(ui.Center).Draw(func(p *ui.Painter, b ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: b.X + 14, Y: b.Y, W: b.W - 28, H: 1}, line, 0)
		}
	}).Children(func() {
		ui.Text(c, label).FontSize(13.5).Width(78).Shrink(0)
		ui.Row(c.Key(key + "-wrap")).Grow(1).MinWidth(0).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(ink.hover).Children(func() {
			in := a.editor(ui.TextInputBase(c.Key(key+"-in"), value)).Grow(1).MinWidth(0).FontSize(13).Label(label).Placeholder(placeholder).Disabled(disabled)
			if secret {
				in.Password()
			}
		})
	})
}

func (a *app) dialogValueRow(c *ui.Context, ink paneInk, first bool, label, value string, valColor ui.Color) {
	line := ink.line.Alpha(0.75)
	ui.Row(c).Padding(8, 14).Gap(12).MinHeight(44).AlignItems(ui.Center).Justify(ui.SpaceBetween).Draw(func(p *ui.Painter, b ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: b.X + 14, Y: b.Y, W: b.W - 28, H: 1}, line, 0)
		}
	}).Children(func() {
		ui.Text(c, label).FontSize(13.5).Shrink(0)
		ui.Text(c, value).FontSize(13).TextColor(valColor).SingleLine().Shrink(1).MinWidth(0)
	})
}

// 1. First-join optional account setup dialog (NEVER shown on existing-member device pairing).
func (a *app) firstJoinSetupDialog(c *ui.Context) {
	s := &a.privateCloud
	p := s.firstJoinPrompt
	open := p != nil && p.open && s.device.Token != "" && !s.revoked
	a.dialog(c, "first-join-setup", 0.3, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(430, w-40)).TextColor(ink.text).Label("设置登录账号")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "设置登录账号", "已连接 "+s.device.Base+" · 可暂时跳过", func() { open = false })
			a.dialogCard(c, ink, func() {
				a.dialogFieldRow(c, ink, true, "fj-nick", "昵称", "可选，例如小明", &p.nickname, false, p.busy)
				a.dialogFieldRow(c, ink, false, "fj-user", "用户名", "最多 48 个字符", &p.username, false, p.busy)
				a.dialogFieldRow(c, ink, false, "fj-pass", "密码", "至少 8 个字符", &p.password, !p.showPass, p.busy)
				a.dialogFieldRow(c, ink, false, "fj-repeat", "确认密码", "再次输入密码", &p.repeat, !p.showPass, p.busy)
			})
			if p.err != "" {
				ui.Text(c, p.err).FontSize(12.5).TextColor(warnColor).Margin(10, 28, 0, 28)
			}
			ui.Text(c, "稍后可在「我的账号」中补设登录密码").FontSize(12).TextColor(ink.muted).Margin(10, 28, 0, 28)
			dialogFooter(c, func() {
				if settingButton(c.Key("fj-skip"), ink, "暂时跳过", nil, p.busy, false).Clicked() {
					open = false
				}
				if primaryButton(c.Key("fj-submit"), "设置并继续", nil, a.pal, p.busy).Clicked() {
					a.submitFirstJoinPassword()
				}
			})
		})
	})
	if !open && s.firstJoinPrompt != nil {
		s.firstJoinPrompt = nil
	}
}

func (a *app) submitFirstJoinPassword() {
	s := &a.privateCloud
	p := s.firstJoinPrompt
	if p == nil || p.busy || s.device.Token == "" {
		return
	}
	user := strings.TrimSpace(p.username)
	if user == "" {
		p.err = "请输入登录用户名"
		return
	}
	if utf8.RuneCountInString(p.password) < cloud.MinPasswordLength || len(p.password) > 256 {
		p.err = "密码至少需要 8 个字符"
		return
	}
	if p.password != p.repeat {
		p.err = "两次输入的密码不一致，请核对后重试"
		return
	}
	d, gen := s.device, s.gen
	nick, pw := strings.TrimSpace(p.nickname), p.password
	p.busy = true
	p.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := d.SetInitialPassword(ctx, user, pw, nick)
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			cur := s.firstJoinPrompt
			if cur == nil {
				return
			}
			cur.busy = false
			if err != nil {
				a.noteCloudError(err)
				cur.err = err.Error()
				a.redraw()
				return
			}
			s.firstJoinPrompt = nil
			a.refreshAccountInfo(true)
			a.say("cloud", "已设置登录账号和密码")
			a.redraw()
		})
	}()
}

// 2. Account password setup / change dialog.
func (a *app) accountPasswordDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.passwordModal
	open := m != nil && m.open && s.device.Token != "" && !s.revoked
	a.dialog(c, "account-password-modal", 0.3, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		title := "修改密码"
		if m.mode == passwordModeSetup {
			title = "补设登录密码"
		}
		panel.Width(min(420, w-40)).TextColor(ink.text).Label(title)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, title, "", func() { open = false })
			a.dialogCard(c, ink, func() {
				if m.mode == passwordModeSetup {
					a.dialogFieldRow(c, ink, true, "ap-user", "用户名", "最多 48 个字符", &m.username, false, m.busy)
					a.dialogFieldRow(c, ink, false, "ap-new", "登录密码", "至少 8 个字符", &m.newPassword, true, m.busy)
					a.dialogFieldRow(c, ink, false, "ap-rep", "确认密码", "再次输入密码", &m.repeat, true, m.busy)
				} else {
					a.dialogFieldRow(c, ink, true, "ap-cur", "当前密码", "输入当前密码", &m.currentPassword, true, m.busy)
					a.dialogFieldRow(c, ink, false, "ap-new", "新密码", "至少 8 个字符", &m.newPassword, true, m.busy)
					a.dialogFieldRow(c, ink, false, "ap-rep", "确认密码", "再次输入新密码", &m.repeat, true, m.busy)
				}
			})
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(warnColor).Margin(10, 28, 0, 28)
			}
			ui.Text(c, "忘记当前密码时，可请管理员在服务端发起一次性重置。").FontSize(12).TextColor(ink.muted).Margin(10, 28, 0, 28)
			dialogFooter(c, func() {
				if settingButton(c.Key("ap-cancel"), ink, "取消", nil, m.busy, false).Clicked() {
					open = false
				}
				if primaryButton(c.Key("ap-save"), "保存", nil, a.pal, m.busy).Clicked() {
					a.submitAccountPassword()
				}
			})
		})
	})
	if !open && s.passwordModal != nil {
		s.passwordModal = nil
	}
}

func (a *app) submitAccountPassword() {
	s := &a.privateCloud
	m := s.passwordModal
	if m == nil || m.busy || s.device.Token == "" {
		return
	}
	if m.mode == passwordModeSetup && strings.TrimSpace(m.username) == "" {
		m.err = "请输入登录用户名"
		return
	}
	if m.mode == passwordModeChange && m.currentPassword == "" {
		m.err = "请输入当前密码"
		return
	}
	if utf8.RuneCountInString(m.newPassword) < cloud.MinPasswordLength || len(m.newPassword) > 256 {
		m.err = "新密码至少需要 8 个字符"
		return
	}
	if m.newPassword != m.repeat {
		m.err = "两次输入的密码不一致，请核对后重试"
		return
	}
	d, gen := s.device, s.gen
	mode := m.mode
	user, curPw, newPw := strings.TrimSpace(m.username), m.currentPassword, m.newPassword
	nick := a.effectiveAccountInfo().Nickname
	m.busy = true
	m.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if mode == passwordModeSetup {
			err = d.SetInitialPassword(ctx, user, newPw, nick)
		} else {
			err = d.ChangePassword(ctx, curPw, newPw)
		}
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			cur := s.passwordModal
			if cur == nil {
				return
			}
			cur.busy = false
			if err != nil {
				a.noteCloudError(err)
				cur.err = err.Error()
				a.redraw()
				return
			}
			s.passwordModal = nil
			a.refreshAccountInfo(true)
			if mode == passwordModeSetup {
				a.say("cloud", "已设置登录密码")
			} else {
				a.say("cloud", "登录密码已更新")
			}
			a.redraw()
		})
	}()
}

// 3. One-time admin reset code password reset dialog.
func (a *app) passwordResetDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.resetModal
	open := m != nil && m.open
	a.dialog(c, "password-reset-modal", 0.3, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(440, w-40)).TextColor(ink.text).Label("重置登录密码")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "重置登录密码", "使用管理员提供的一次性重置码设置新密码", func() { open = false })
			// If user pastes a full #reset-<token> link into resetCode or base, split it cleanly.
			if base, token, ok := cloud.ResetBase(m.resetCode); ok {
				m.base, m.resetCode = base, token
			} else if base, token, ok := cloud.ResetBase(m.base); ok {
				m.base, m.resetCode = base, token
			}
			a.dialogCard(c, ink, func() {
				a.dialogFieldRow(c, ink, true, "pr-base", "服务器地址", "https://…", &m.base, false, m.busy)
				a.dialogFieldRow(c, ink, false, "pr-user", "用户名", "输入要重置的用户名", &m.username, false, m.busy)
				a.dialogFieldRow(c, ink, false, "pr-code", "重置码", "粘贴一次性重置码或链接", &m.resetCode, false, m.busy)
				a.dialogFieldRow(c, ink, false, "pr-new", "新密码", "至少 8 个字符", &m.newPassword, true, m.busy)
				a.dialogFieldRow(c, ink, false, "pr-rep", "确认密码", "再次输入新密码", &m.repeat, true, m.busy)
			})
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(warnColor).Margin(10, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if settingButton(c.Key("pr-cancel"), ink, "取消", nil, m.busy, false).Clicked() {
					open = false
				}
				if primaryButton(c.Key("pr-submit"), "重置密码", nil, a.pal, m.busy).Clicked() {
					a.submitPasswordReset()
				}
			})
		})
	})
	if !open && s.resetModal != nil {
		s.resetModal = nil
	}
}

func (a *app) submitPasswordReset() {
	s := &a.privateCloud
	m := s.resetModal
	if m == nil || m.busy {
		return
	}
	base := strings.TrimRight(strings.TrimSpace(m.base), "/")
	user := strings.TrimSpace(m.username)
	code := strings.TrimSpace(m.resetCode)
	if parsedBase, parsedToken, ok := cloud.ResetBase(code); ok {
		base, code = parsedBase, parsedToken
	}
	if base == "" || user == "" || code == "" {
		m.err = "请填写服务器地址、用户名和重置码"
		return
	}
	if utf8.RuneCountInString(m.newPassword) < cloud.MinPasswordLength || len(m.newPassword) > 256 {
		m.err = "新密码至少需要 8 个字符"
		return
	}
	if m.newPassword != m.repeat {
		m.err = "两次输入的密码不一致，请核对后重试"
		return
	}
	newPw := m.newPassword
	m.busy = true
	m.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := cloud.ResetPasswordWithCode(ctx, base, user, code, newPw)
		a.cloudPost(func() {
			cur := s.resetModal
			if cur == nil {
				return
			}
			cur.busy = false
			if err != nil {
				cur.err = err.Error()
				a.redraw()
				return
			}
			s.resetModal = nil
			if s.device.Token == "" {
				s.pairBase = base
				s.account.mode = accountLogin
				s.account.user = user
				s.lastError = ""
			}
			a.say("cloud", "密码已重置，请使用新密码登录")
			a.redraw()
		})
	}()
}

// 4. Device limit reached modal with quota increase request.
func (a *app) deviceLimitDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.limitModal
	open := m != nil && m.open
	a.dialog(c, "device-limit-modal", 0.3, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(430, w-40)).TextColor(ink.text).Label("已达到设备数量上限")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			sub := fmt.Sprintf("当前账号已授权 %d / %d 台设备，请先移除旧设备或申请增加额度。", m.current, m.limit)
			if m.limit <= 0 {
				sub = "当前账号已达到设备数量上限，请先移除旧设备或申请增加额度。"
			}
			dialogHeader(c, ink, "已达到设备数量上限", sub, func() { open = false })
			a.dialogCard(c, ink, func() {
				a.dialogValueRow(c, ink, true, "已授权设备", formatDeviceQuota(m.current, m.limit), warnColor)
				if m.loggedIn {
					for i, dev := range s.own.devices {
						if i >= 3 {
							break
						}
						name := strings.TrimSpace(dev.Name)
						if name == "" {
							name = "未命名设备"
						}
						a.dialogValueRow(c, ink, false, name, formatDeviceDetail(dev), ink.muted)
					}
				}
				// Stepper row for requested limit.
				line := ink.line.Alpha(0.75)
				ui.Row(c).Padding(8, 14).Gap(12).MinHeight(46).AlignItems(ui.Center).Justify(ui.SpaceBetween).Draw(func(p *ui.Painter, b ui.Rect) {
					p.Fill(ui.Rect{X: b.X + 14, Y: b.Y, W: b.W - 28, H: 1}, line, 0)
				}).Children(func() {
					ui.Text(c, "申请目标上限").FontSize(13.5).Shrink(0)
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						minReq := max(m.limit+1, m.current+1)
						if minReq < 2 {
							minReq = 2
						}
						if settingButton(c.Key("lim-dec"), ink, "－", nil, m.busy || m.submitted || m.requestedLimit <= minReq, false).Clicked() {
							m.requestedLimit--
						}
						ui.Text(c, fmt.Sprintf("%d 台", m.requestedLimit)).FontSize(13.5).FontWeight(600)
						if settingButton(c.Key("lim-inc"), ink, "＋", nil, m.busy || m.submitted || m.requestedLimit >= 20, false).Clicked() {
							m.requestedLimit++
						}
					})
				})
				a.dialogFieldRow(c, ink, false, "lim-reason", "申请说明", "可选，例如新换了电脑或手机", &m.reason, false, m.busy || m.submitted)
			})
			if m.submitted {
				ui.Text(c, "已提交增加额度申请，等待管理员审批。").FontSize(12.5).FontWeight(600).TextColor(okColor).Margin(10, 28, 0, 28)
			}
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(warnColor).Margin(10, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if m.loggedIn && s.canUpload() {
					if settingButton(c.Key("lim-manage"), ink, "管理设备", nil, m.busy, false).Clicked() {
						open = false
						s.myDevicesSubpage = true
						a.openSettingsAt(settingsMyAccount)
						a.loadMyDevicesBackground()
					}
				}
				if settingButton(c.Key("lim-close"), ink, "关闭", nil, m.busy, false).Clicked() {
					open = false
				}
				if !m.submitted {
					if primaryButton(c.Key("lim-request"), "申请增加额度", nil, a.pal, m.busy).Clicked() {
						a.submitQuotaIncreaseRequest()
					}
				}
			})
		})
	})
	if !open && s.limitModal != nil {
		s.limitModal.password = ""
		s.limitModal = nil
	}
}

func (a *app) submitQuotaIncreaseRequest() {
	s := &a.privateCloud
	m := s.limitModal
	if m == nil || m.busy || m.submitted {
		return
	}
	reqLimit := m.requestedLimit
	reason := strings.TrimSpace(m.reason)
	if m.loggedIn && s.canUpload() {
		d, gen := s.device, s.gen
		m.busy = true
		m.err = ""
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, err := d.RequestQuotaIncrease(ctx, reqLimit, reason)
			a.cloudPost(func() {
				if !s.owns(d, gen) {
					return
				}
				cur := s.limitModal
				if cur == nil {
					return
				}
				cur.busy = false
				if err != nil {
					a.noteCloudError(err)
					cur.err = err.Error()
					a.redraw()
					return
				}
				cur.submitted = true
				a.say("cloud", "已提交增加额度申请，等待管理员审批")
				a.redraw()
			})
		}()
		return
	}
	if m.base == "" || m.username == "" || m.password == "" {
		m.err = "请在已授权设备上申请增加额度，或使用账号密码登录发起申请"
		return
	}
	base, user, pw := m.base, m.username, m.password
	m.busy = true
	m.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := cloud.RequestQuotaWithLogin(ctx, base, user, pw, reqLimit, reason)
		a.cloudPost(func() {
			cur := s.limitModal
			if cur == nil {
				return
			}
			cur.busy = false
			if err != nil {
				cur.err = err.Error()
				a.redraw()
				return
			}
			cur.password = ""
			cur.submitted = true
			a.say("cloud", "已提交增加额度申请，等待管理员审批")
			a.redraw()
		})
	}()
}

// 5. Waiting for device/admin approval modal with live polling.
func (a *app) pendingApprovalDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.pendingApproval
	open := m != nil && m.open
	a.dialog(c, "pending-approval-modal", 0.3, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(420, w-40)).TextColor(ink.text).Label("等待授权确认")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			sub := "请在已授权的电脑或手机上打开「我的账号」，确认此次新设备登录请求。"
			if m.mode == cloud.ApprovalAdmin {
				sub = "已向私人云管理员提交新设备授权申请，请等待管理员同意。"
			}
			dialogHeader(c, ink, "等待授权确认", sub, func() { open = false })
			a.dialogCard(c, ink, func() {
				a.dialogValueRow(c, ink, true, "授权方式", approvalModeLabel(m.mode), ink.text)
				if m.limit > 0 {
					a.dialogValueRow(c, ink, false, "当前设备名额", formatDeviceQuota(m.current, m.limit), ink.muted)
				}
				stateCol := ink.muted
				if m.status == cloud.ApprovalStatusRejected || m.status == cloud.ApprovalStatusExpired {
					stateCol = warnColor
				}
				a.dialogValueRow(c, ink, false, "当前状态", m.message, stateCol)
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("pa-cancel"), ink, "取消", nil, false, false).Clicked() {
					open = false
				}
			})
		})
	})
	if !open && s.pendingApproval != nil {
		s.stopApprovalPolling()
		s.pendingApproval = nil
	}
}

// 6. On an already-authorized device: approve/reject pending new device login request.
func (a *app) deviceApproveDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.approveModal
	open := m != nil && m.open && len(m.requests) > 0 && s.canUpload()
	a.dialog(c, "device-approve-modal", 0.3, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		req := m.requests[0]
		panel.Width(min(400, w-40)).TextColor(ink.text).Label("新设备登录请求")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "新设备登录请求", "是否允许此设备访问你的私人云？", func() { open = false })
			a.dialogCard(c, ink, func() {
				devName := strings.TrimSpace(req.DeviceName)
				if devName == "" {
					devName = "未命名设备"
				}
				a.dialogValueRow(c, ink, true, "设备名称", devName, ink.text)
				a.dialogValueRow(c, ink, false, "系统类型", formatPlatformLabel(req.Platform), ink.muted)
				quotaCol := okColor
				if req.DeviceLimit > 0 && req.CurrentDevices >= req.DeviceLimit {
					quotaCol = warnColor
				}
				a.dialogValueRow(c, ink, false, "设备名额", formatDeviceQuota(req.CurrentDevices, req.DeviceLimit), quotaCol)
			})
			if len(m.requests) > 1 {
				ui.Text(c, fmt.Sprintf("还有 %d 项待处理请求", len(m.requests)-1)).FontSize(12).TextColor(ink.muted).Margin(8, 28, 0, 28)
			}
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(warnColor).Margin(10, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if settingButton(c.Key("da-reject"), ink, "拒绝", nil, m.busy, false).Clicked() {
					a.resolvePendingDeviceApproval(req.ID, false)
				}
				if primaryButton(c.Key("da-approve"), "允许", nil, a.pal, m.busy).Clicked() {
					a.resolvePendingDeviceApproval(req.ID, true)
				}
			})
		})
	})
	if !open && s.approveModal != nil {
		s.approveModal = nil
	}
}
