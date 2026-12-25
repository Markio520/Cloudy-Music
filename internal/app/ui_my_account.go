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
	accountPollInterval  = 6 * time.Second
)

const (
	passwordModeSetup = iota
	passwordModeChange
)

const maxDeviceQuotaRequest = 1000

func (a *app) warnInk() ui.Color {
	if a.pal.dark {
		return warnColor
	}
	return ui.Hex("#9a5200")
}

func (a *app) okInk() ui.Color {
	if a.pal.dark {
		return okColor
	}
	return ui.Hex("#18794e")
}

func hasChineseRune(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

func friendlyCloudError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "操作未完成，请检查网络连接后重试"
	}
	if hasChineseRune(msg) {
		return msg
	}
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "deadline exceeded") || strings.Contains(low, "timeout"):
		return "连接超时，请检查网络或服务器地址后重试"
	case strings.Contains(low, "canceled"):
		return "操作已取消"
	case strings.Contains(low, "connection refused") || strings.Contains(low, "connectex"):
		return "无法连接到服务器，请确认服务端已启动且地址正确"
	case strings.Contains(low, "no such host"):
		return "无法解析服务器域名，请检查服务器地址和网络连接"
	case strings.Contains(low, "tls") || strings.Contains(low, "x509") || strings.Contains(low, "certificate"):
		return "安全连接校验失败，请检查服务器 HTTPS 证书配置"
	case strings.Contains(low, "unsupported protocol") || strings.Contains(low, "missing protocol") || strings.Contains(low, "invalid url"):
		return "服务器地址格式无效，请填写完整的 http:// 或 https:// 地址"
	case strings.Contains(low, "eof"):
		return "服务器意外断开连接，请稍后重试"
	default:
		return "请求未完成，请检查服务器地址和网络连接后重试"
	}
}

// passwordTooLong is said of a password over the server's 256 bytes.
const passwordTooLong = "密码过长，最多 256 个英文字符（一个汉字按 3 个算）"

func validateNewPassword(pw, repeat, label string) string {
	if strings.TrimSpace(pw) == "" {
		return label + "不能为空或仅包含空格"
	}
	if len(pw) > 256 {
		return passwordTooLong
	}
	if utf8.RuneCountInString(pw) < cloud.MinPasswordLength {
		return label + "至少需要 8 个字符"
	}
	if pw != repeat {
		return "两次输入的密码不一致，请核对后重试"
	}
	return ""
}

type firstJoinPrompt struct {
	open     bool
	drawn    bool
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
	drawn           bool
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
	drawn       bool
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
	drawn          bool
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
	drawn      bool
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
	drawn    bool
	requests []cloud.ApprovalRequest
	lastReq  cloud.ApprovalRequest
	busy     bool
	err      string
}

func (s *privateCloudState) closeFirstJoinPrompt() {
	if p := s.firstJoinPrompt; p != nil {
		p.open = false
		p.password = ""
		p.repeat = ""
		if !p.drawn {
			s.firstJoinPrompt = nil
		}
	}
}

func (s *privateCloudState) closePasswordModal() {
	if m := s.passwordModal; m != nil {
		m.open = false
		m.currentPassword = ""
		m.newPassword = ""
		m.repeat = ""
		if !m.drawn {
			s.passwordModal = nil
		}
	}
}

func (s *privateCloudState) closeResetModal() {
	if m := s.resetModal; m != nil {
		m.open = false
		m.newPassword = ""
		m.repeat = ""
		m.resetCode = ""
		if !m.drawn {
			s.resetModal = nil
		}
	}
}

func (s *privateCloudState) closeLimitModal() {
	if m := s.limitModal; m != nil {
		m.open = false
		m.password = ""
		if !m.drawn {
			s.limitModal = nil
		}
	}
}

func (s *privateCloudState) closePendingApproval() {
	s.stopApprovalPolling()
	if m := s.pendingApproval; m != nil {
		m.open = false
		m.pollToken = ""
		if !m.drawn {
			s.pendingApproval = nil
		}
	}
}

func (s *privateCloudState) closeApproveModal() {
	if m := s.approveModal; m != nil {
		m.open = false
		if !m.drawn {
			s.approveModal = nil
		}
	}
}

func (s *privateCloudState) stopAccountPolling() {
	if s.accountPollTimer != nil {
		s.accountPollTimer.Stop()
		s.accountPollTimer = nil
	}
}

func (a *app) ensureAccountInfoPolling() {
	s := &a.privateCloud
	if !s.canUpload() || s.accountPollTimer != nil {
		return
	}
	interval := accountPollInterval
	if interval <= 0 {
		interval = 6 * time.Second
	}
	gen := s.gen
	s.accountPollTimer = time.AfterFunc(interval, func() {
		a.cloudPost(func() {
			s := &a.privateCloud
			s.accountPollTimer = nil
			if gen != s.gen || !a.settingsView.open || a.settingsView.tab != settingsMyAccount || !s.canUpload() {
				return
			}
			if s.myDevicesSubpage {
				a.loadMyDevices(false)
			} else {
				a.refreshAccountInfo(false)
			}
			a.ensureAccountInfoPolling()
		})
	})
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

// syncTrouble reports whether the last sync failed, or left changes behind.
func (s *privateCloudState) syncTrouble() bool {
	return s.lastError != "" || s.heldReason != "" || s.libraryMismatch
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
	warn := a.warnInk()
	ok := a.okInk()
	if n := len(info.PendingApprovals); n > 0 {
		return name, fmt.Sprintf("%d 项新设备待确认", n), warn, initial, warn.Alpha(0.16), warn, warn.Alpha(0.45), true
	}
	prefix := "已同步"
	if s.pendingBind {
		prefix = "待确认"
	} else if s.syncing {
		prefix = "同步中"
	} else if s.syncTrouble() {
		prefix, ok = "同步未完成", warn
	} else if a.settings.CloudAutoSyncChoice == "off" {
		prefix = "自动同步已关"
	}
	if !info.HasPassword {
		return name, prefix + " · 未设密码", warn, initial, warn.Alpha(0.16), warn, p.hairline, true
	}
	if info.DeviceLimit > 0 {
		sub = fmt.Sprintf("%s · %d/%d 台", prefix, info.DeviceCount, info.DeviceLimit)
	} else if info.DeviceCount > 0 {
		sub = fmt.Sprintf("%s · %d 台", prefix, info.DeviceCount)
	} else {
		sub = prefix
	}
	return name, sub, ok, initial, p.accent.Alpha(0.16), p.accent, p.accent.Alpha(0.32), true
}

func (a *app) syncAccountInfoToState(info cloud.AccountInfo) {
	s := &a.privateCloud
	cp := info
	s.accountInfo = &cp
	if info.Nickname != "" {
		s.identity.Nickname = info.Nickname
		s.identity.UserName = info.Nickname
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
				if force && !s.revoked {
					a.say("cloud", "刷新失败："+friendlyCloudError(err))
					a.redraw()
				}
				return
			}
			a.syncAccountInfoToState(info)
			a.redraw()
		})
	}()
}

// loadMyDevices reads the account's devices again; asked for by the
// listener, it says why it could not.
func (a *app) loadMyDevices(asked bool) {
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
			s.own.failed = devErr != nil
			if devErr != nil {
				a.noteCloudError(devErr)
				if asked && !s.revoked {
					a.say("cloud", "刷新失败："+friendlyCloudError(devErr))
				}
				a.redraw()
				return
			}
			s.own.devices = devices
			if infoErr == nil && info.UserID != "" {
				a.syncAccountInfoToState(info)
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
	if s.syncing {
		a.say("cloud", "正在同步，请稍后再保存")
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
				a.say("cloud", friendlyCloudError(err))
				a.afterCloudBusy()
				return
			}
			s.editingNickname = false
			s.nicknameDraft = ""
			if refreshed != nil {
				a.syncAccountInfoToState(*refreshed)
			} else if s.accountInfo != nil {
				s.accountInfo.Nickname = nickname
			}
			s.identity.Nickname = nickname
			s.identity.UserName = nickname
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
	if s.syncing {
		a.say("cloud", "正在同步，请稍后再保存")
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
				a.say("cloud", friendlyCloudError(err))
				a.afterCloudBusy()
				return
			}
			s.renamingHash = ""
			s.renameDraft = ""
			if devices != nil {
				s.own.devices = devices
			}
			if info != nil {
				a.syncAccountInfoToState(*info)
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
				a.say("cloud", friendlyCloudError(err))
				a.afterCloudBusy()
				return
			}
			s.confirmRemoveHash = ""
			if devices != nil {
				s.own.devices = devices
			}
			if info != nil {
				a.syncAccountInfoToState(*info)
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
	if reqLimit > maxDeviceQuotaRequest {
		reqLimit = maxDeviceQuotaRequest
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
			case cloud.ApprovalStatusApproved:
				if res.Token != "" && res.Library != "" {
					s.closePendingApproval()
					d := cloud.Device{Base: base, Token: res.Token, Library: res.Library}
					// Preserve the newly issued device token immediately so an acceptDevice
					// preview timeout cannot discard it and permanently leak a device slot.
					s.cancelPending()
					s.resetExtrasState()
					s.account = accountForm{}
					s.own = ownDeviceState{}
					s.mode = 1
					s.device = d
					s.pendingBind = true
					s.pendingDir = dir
					s.revoked = false
					s.libraryMismatch = false
					s.lastError = ""
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						return n.acceptDevice(ctx, dir, d)
					})
					a.say("cloud", "新设备已获授权")
					a.redraw()
					return
				}
				a.scheduleApprovalPoll(seq, approvalPollInterval)
			case cloud.ApprovalStatusClaimed:
				if res.Token != "" && res.Library != "" {
					s.closePendingApproval()
					d := cloud.Device{Base: base, Token: res.Token, Library: res.Library}
					s.cancelPending()
					s.resetExtrasState()
					s.account = accountForm{}
					s.own = ownDeviceState{}
					s.mode = 1
					s.device = d
					s.pendingBind = true
					s.pendingDir = dir
					s.revoked = false
					s.libraryMismatch = false
					s.lastError = ""
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						return n.acceptDevice(ctx, dir, d)
					})
					a.say("cloud", "新设备已获授权")
					a.redraw()
					return
				}
				cur.status = cloud.ApprovalStatusClaimed
				cur.message = "此授权凭证已被使用，请重新发起连接"
				s.stopApprovalPolling()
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
		lastReq:  cp[0],
	}
	a.redraw()
}

func (a *app) resolvePendingDeviceApproval(id string, approve bool) {
	s := &a.privateCloud
	orig := s.approveModal
	if orig == nil || orig.busy || !s.canUpload() {
		return
	}
	d, gen := s.device, s.gen
	orig.busy = true
	orig.err = ""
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
			if err != nil {
				a.noteCloudError(err)
				if cur == orig {
					cur.busy = false
					cur.err = friendlyCloudError(err)
				} else {
					a.say("cloud", friendlyCloudError(err))
				}
				a.redraw()
				return
			}
			// Always refresh global account/device state even if modal was closed or replaced.
			if info != nil {
				a.syncAccountInfoToState(*info)
			}
			if devices != nil {
				s.own.devices = devices
			}
			if cur == orig {
				cur.busy = false
				remaining := make([]cloud.ApprovalRequest, 0, len(cur.requests))
				for _, r := range cur.requests {
					if r.ID != id {
						remaining = append(remaining, r)
					}
				}
				if info != nil {
					remaining = append([]cloud.ApprovalRequest(nil), info.PendingApprovals...)
				}
				if len(remaining) == 0 {
					cur.requests = nil
					s.closeApproveModal()
				} else {
					cur.requests = remaining
					cur.lastReq = remaining[0]
				}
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

	// Disconnected or revoked: offer the connection flow. Password reset belongs to login.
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
					a.settingsView.tab, a.settingsView.query = settingsHome, ""
				}
			})
		})
		return
	}

	// Auto-fetch fresh AccountInfo once when visiting My Account without blocking sync,
	// and keep low-frequency polling alive while this tab is visible.
	if !k.probe && !k.searching {
		if s.accountInfo == nil && s.accountInfoRead == 0 {
			a.refreshAccountInfo(false)
		}
		a.ensureAccountInfoPolling()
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
		k.block("我的账号 "+nickname+" "+cloud.DisplayBase(s.device.Base), func() {
			warn := a.warnInk()
			ok := a.okInk()
			avBg, avFg := a.pal.accent.Alpha(0.16), a.pal.accent
			if !info.HasPassword {
				avBg, avFg = warn.Alpha(0.16), warn
			}
			syncState := "已同步"
			if s.pendingBind {
				syncState = "待确认首次同步"
			} else if s.syncing {
				syncState = "正在同步"
			} else if s.syncTrouble() {
				syncState, ok = "同步未完成", warn
			} else if !a.settings.CloudAutoSync {
				syncState = "自动同步已关闭"
			}
			ui.Row(c).Padding(16, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(44, 44).Radius(999).Center().Shrink(0).Background(avBg).Children(func() {
					ui.Text(c, firstRuneString(nickname)).FontSize(17).FontWeight(700).TextColor(avFg)
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, nickname).FontSize(16).FontWeight(700).SingleLine().Shrink(1).MinWidth(0).Tooltip(nickname)
						if info.Admin {
							ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(a.pal.accent.Alpha(0.14)).Children(func() {
								ui.Text(c, "管理员").FontSize(11).FontWeight(600).TextColor(a.pal.accent)
							})
						}
					})
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(7, 7).Radius(999).Shrink(0).Background(ok)
						baseStatus := cloud.DisplayBase(s.device.Base) + " · " + syncState
						ui.Text(c, baseStatus).FontSize(12.5).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0).Tooltip(baseStatus)
					})
				})
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					if s.pendingBind {
						if k.button("header-complete-bind", "去完成连接", nil, s.busy, false).Clicked() {
							a.settingsView.tab, a.settingsView.query = settingsHome, ""
						}
					}
					if k.secondary("header-refresh", "刷新", nil, s.busy).Clicked() {
						a.refreshAccountInfo(true)
					}
				})
			})
		})
	})

	// Group 1: 账号信息
	k.group("账号信息", func() {
		if s.editingNickname && !k.searching {
			k.row("昵称", "", func() {
				ui.Row(c.Key("nick-edit-box")).Width(170).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(ink.hover).Children(func() {
					in := a.editor(ui.TextInputBase(c.Key("nick-input"), &s.nicknameDraft)).Grow(1).MinWidth(0).FontSize(13).Label("修改昵称").Placeholder("输入新昵称").AutoFocus().Disabled(s.busy && !s.syncing)
					if in.Submitted() {
						a.saveMyNickname(s.nicknameDraft)
					}
					if in.Shortcut(0, ui.KeyEscape) {
						s.editingNickname = false
						s.nicknameDraft = ""
					}
				})
				if k.button("nick-save", "保存", nil, s.busy, false).Clicked() {
					a.saveMyNickname(s.nicknameDraft)
				}
				if k.secondary("nick-cancel", "取消", nil, s.busy).Clicked() {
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
				a.settingsView.tab, a.settingsView.query = settingsMyAccount, ""
				s.myDevicesSubpage = true
				s.renamingHash = ""
				s.confirmRemoveHash = ""
				a.loadMyDevices(true)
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
		k.row("自动同步", "自动更新所选同步内容，不上传音频文件", func() {
			k.toggle("my-account-autosync", "自动同步开关", &a.settings.CloudAutoSync, s.busy, func() {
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
				a.settingsView.tab, a.settingsView.query = settingsHome, ""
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
		if k.secondary("back-my-account", "‹ 我的账号", nil, false).Clicked() {
			s.myDevicesSubpage = false
			s.renamingHash = ""
			s.confirmRemoveHash = ""
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			quotaCol := a.okInk()
			if isFull {
				quotaCol = a.warnInk()
			}
			ui.Text(c, formatDeviceQuota(devCount, info.DeviceLimit)).FontSize(13).FontWeight(600).TextColor(quotaCol)
			if k.secondary("refresh-my-devices", "刷新", nil, s.busy).Clicked() {
				a.loadMyDevices(true)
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
			state := "正在加载…"
			if s.own.failed {
				state = "加载失败，请点刷新重试"
			}
			k.stateRow("设备列表", state, func() {})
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
						in := a.editor(ui.TextInputBase(c.Key("rename-in-"+dev.Hash), &s.renameDraft)).Grow(1).MinWidth(0).FontSize(12.5).Label("设备名称").Placeholder("输入设备名").AutoFocus().Disabled(s.busy && !s.syncing)
						if in.Submitted() {
							a.renameMyDevice(dev.Hash, s.renameDraft)
						}
						if in.Shortcut(0, ui.KeyEscape) {
							s.renamingHash = ""
							s.renameDraft = ""
						}
					})
					if k.button("rename-save-"+dev.Hash, "保存", nil, s.busy, false).Clicked() {
						a.renameMyDevice(dev.Hash, s.renameDraft)
					}
					if k.secondary("rename-cancel-"+dev.Hash, "取消", nil, s.busy).Clicked() {
						s.renamingHash = ""
						s.renameDraft = ""
					}
					return
				}
				if k.secondary("rename-"+dev.Hash, "改名", nil, s.busy).Clicked() {
					s.renamingHash = dev.Hash
					s.renameDraft = name
					s.confirmRemoveHash = ""
				}
				if !dev.Current && (info.AllowSelfRemove || info.Admin) {
					if s.confirmRemoveHash == dev.Hash {
						if k.button("confirm-remove-"+dev.Hash, "确认移除", nil, s.busy, true).Clicked() {
							a.removeMyDevice(dev.Hash)
						}
						if k.secondary("cancel-remove-"+dev.Hash, "取消", nil, s.busy).Clicked() {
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
			if isLoopbackBase(s.device.Base) {
				k.rowOf(settingRow{label: "添加新设备", desc: "当前连接的是本机地址；请在 Cloudy Server 开启局域网访问后生成邀请。", detail: true}, func() {})
			} else {
				k.addRow("add-new-device", "添加新设备…", func() {
					a.startInviteDevice()
				})
			}
		} else {
			k.rowOf(settingRow{label: "添加新设备", desc: "已达到设备数量上限", warn: true, keep: true}, func() {
				if k.button("request-quota-inline", "申请增加额度", nil, s.busy, false).Clicked() {
					a.openDeviceLimitModal(devCount, info.DeviceLimit, info.Nickname, true, s.device.Base, info.Username, "")
				}
			})
		}
	})

	footnote := "离线设备同样占用授权名额；同一台已授权设备重连不会重复计数。"
	if !info.AllowSelfRemove && !info.Admin {
		footnote += "管理员已关闭成员自助移除设备，如需解绑旧设备请联系管理员。"
	}
	settingsFootnote(c, ink, footnote)
}

// dialogCard wraps a list of rows in a native rounded settings card inside a modal.
func (a *app) dialogCard(c *ui.Context, ink paneInk, body func()) {
	fill, edge := a.cardColors()
	dialogBody(c).Margin(0, 24, 0, 24).Radius(14).Background(fill).Border(0.5, edge).Children(body)
}

func (a *app) dialogFieldRow(c *ui.Context, ink paneInk, first bool, key, label, placeholder string, value *string, secret, disabled bool, autoFocus bool, onChange, onSubmit func()) {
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
			if autoFocus {
				in.AutoFocus()
			}
			if in.Changed() && onChange != nil {
				onChange()
			}
			if in.Submitted() && !disabled && onSubmit != nil {
				onSubmit()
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
		ui.Text(c, value).FontSize(13).TextColor(valColor).SingleLine().Shrink(1).MinWidth(0).Tooltip(value)
	})
}

// 1. First-join optional account setup dialog (NEVER shown on existing-member device pairing).
func (a *app) firstJoinSetupDialog(c *ui.Context) {
	s := &a.privateCloud
	p := s.firstJoinPrompt
	canShow := s.device.Token != "" && !s.revoked
	wasBusy := p != nil && p.busy
	open := p != nil && p.open && canShow
	left := false // by its own buttons
	drawn := a.dialogProgress(c, "first-join-setup", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if p == nil {
			return
		}
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(430, w-40)).TextColor(ink.text).Label("设置登录账号")
		a.dialogPane(panel, 26, false)
		clearErr := func() { p.err = "" }
		submit := func() { a.submitFirstJoinPassword() }
		panel.Children(func() {
			dialogHeader(c, ink, "设置登录账号", "已连接 "+cloud.DisplayBase(s.device.Base)+" · 可暂时跳过", func() {
				if !p.busy {
					open, left = false, true
				}
			})
			a.dialogCard(c, ink, func() {
				a.dialogFieldRow(c, ink, true, "fj-nick", "昵称", "可选，例如小明", &p.nickname, false, p.busy, true, clearErr, submit)
				a.dialogFieldRow(c, ink, false, "fj-user", "用户名", "最多 48 个字符", &p.username, false, p.busy, false, clearErr, submit)
				a.dialogFieldRow(c, ink, false, "fj-pass", "密码", "至少 8 个字符", &p.password, !p.showPass, p.busy, false, clearErr, submit)
				a.dialogFieldRow(c, ink, false, "fj-repeat", "确认密码", "再次输入密码", &p.repeat, !p.showPass, p.busy, false, clearErr, submit)
			})
			if p.err != "" {
				ui.Text(c, p.err).FontSize(12.5).TextColor(a.warnInk()).Margin(10, 28, 0, 28)
			}
			ui.Text(c, "稍后可在「我的账号」中补设登录密码").FontSize(12).TextColor(ink.muted).Margin(10, 28, 0, 28)
			dialogFooter(c, func() {
				if settingButton(c.Key("fj-skip"), ink, "暂时跳过", nil, p.busy, false).Clicked() {
					open, left = false, true
				}
				if primaryButton(c.Key("fj-submit"), "设置并继续", nil, a.pal, p.busy).Clicked() {
					submit()
				}
			})
		})
	})
	if p != nil {
		if !open && !left && p.open && (p.password != "" || p.repeat != "") && canShow {
			open = true // a press outside or Esc: what was typed stays
		}
		if (wasBusy || p.busy) && p.open && canShow {
			open = true
		}
		p.drawn = drawn
		if !open {
			if p.open {
				p.open = false
				p.password = ""
				p.repeat = ""
			}
			if !drawn && s.firstJoinPrompt == p {
				s.firstJoinPrompt = nil
			}
		}
	}
}

func (a *app) submitFirstJoinPassword() {
	s := &a.privateCloud
	orig := s.firstJoinPrompt
	if orig == nil || orig.busy || s.device.Token == "" {
		return
	}
	nick := strings.TrimSpace(orig.nickname)
	if nick != "" && utf8.RuneCountInString(nick) > 48 {
		orig.err = "昵称最多 48 个字符"
		return
	}
	user := strings.TrimSpace(orig.username)
	if user == "" || utf8.RuneCountInString(user) > 48 {
		orig.err = "用户名需为 1 到 48 个字符"
		return
	}
	if msg := validateNewPassword(orig.password, orig.repeat, "密码"); msg != "" {
		orig.err = msg
		return
	}
	d, gen := s.device, s.gen
	pw := orig.password
	orig.busy = true
	orig.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := d.SetInitialPassword(ctx, user, pw, nick)
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			cur := s.firstJoinPrompt
			if err != nil {
				a.noteCloudError(err)
				if cur == orig {
					cur.busy = false
					cur.err = friendlyCloudError(err)
				} else {
					a.say("cloud", friendlyCloudError(err))
				}
				a.redraw()
				return
			}
			if cur == orig {
				cur.busy = false
				s.closeFirstJoinPrompt()
			}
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
	canShow := s.device.Token != "" && !s.revoked
	wasBusy := m != nil && m.busy
	open := m != nil && m.open && canShow
	left := false // by its own buttons
	drawn := a.dialogProgress(c, "account-password-modal", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if m == nil {
			return
		}
		ink := a.inkOn(false)
		w, _ := c.Size()
		title := "修改密码"
		hint := "忘记当前密码时，可请管理员在服务端发起一次性重置。"
		if m.mode == passwordModeSetup {
			title = "补设登录密码"
			hint = "设置后可在其他设备使用用户名和密码登录，忘记密码时可请管理员发起重置。"
		}
		panel.Width(min(420, w-40)).TextColor(ink.text).Label(title)
		a.dialogPane(panel, 26, false)
		clearErr := func() { m.err = "" }
		submit := func() { a.submitAccountPassword() }
		panel.Children(func() {
			dialogHeader(c, ink, title, "", func() {
				if !m.busy {
					open, left = false, true
				}
			})
			a.dialogCard(c, ink, func() {
				if m.mode == passwordModeSetup {
					a.dialogFieldRow(c, ink, true, "ap-user", "用户名", "最多 48 个字符", &m.username, false, m.busy, true, clearErr, submit)
					a.dialogFieldRow(c, ink, false, "ap-new", "登录密码", "至少 8 个字符", &m.newPassword, true, m.busy, false, clearErr, submit)
					a.dialogFieldRow(c, ink, false, "ap-rep", "确认密码", "再次输入密码", &m.repeat, true, m.busy, false, clearErr, submit)
				} else {
					a.dialogFieldRow(c, ink, true, "ap-cur", "当前密码", "输入当前密码", &m.currentPassword, true, m.busy, true, clearErr, submit)
					a.dialogFieldRow(c, ink, false, "ap-new", "新密码", "至少 8 个字符", &m.newPassword, true, m.busy, false, clearErr, submit)
					a.dialogFieldRow(c, ink, false, "ap-rep", "确认密码", "再次输入新密码", &m.repeat, true, m.busy, false, clearErr, submit)
				}
			})
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(a.warnInk()).Margin(10, 28, 0, 28)
			}
			ui.Text(c, hint).FontSize(12).TextColor(ink.muted).Margin(10, 28, 0, 28)
			dialogFooter(c, func() {
				if settingButton(c.Key("ap-cancel"), ink, "取消", nil, m.busy, false).Clicked() {
					open, left = false, true
				}
				if primaryButton(c.Key("ap-save"), "保存", nil, a.pal, m.busy).Clicked() {
					submit()
				}
			})
		})
	})
	if m != nil {
		if !open && !left && m.open && (m.currentPassword != "" || m.newPassword != "" || m.repeat != "") && canShow {
			open = true // a press outside or Esc: what was typed stays
		}
		if (wasBusy || m.busy) && m.open && canShow {
			open = true
		}
		m.drawn = drawn
		if !open {
			if m.open {
				m.open = false
				m.currentPassword = ""
				m.newPassword = ""
				m.repeat = ""
			}
			if !drawn && s.passwordModal == m {
				s.passwordModal = nil
			}
		}
	}
}

func (a *app) submitAccountPassword() {
	s := &a.privateCloud
	orig := s.passwordModal
	if orig == nil || orig.busy || s.device.Token == "" {
		return
	}
	user := strings.TrimSpace(orig.username)
	if orig.mode == passwordModeSetup {
		if user == "" || utf8.RuneCountInString(user) > 48 {
			orig.err = "用户名需为 1 到 48 个字符"
			return
		}
	}
	if orig.mode == passwordModeChange && orig.currentPassword == "" {
		orig.err = "请输入当前密码"
		return
	}
	if msg := validateNewPassword(orig.newPassword, orig.repeat, "新密码"); msg != "" {
		orig.err = msg
		return
	}
	d, gen := s.device, s.gen
	mode := orig.mode
	curPw, newPw := orig.currentPassword, orig.newPassword
	orig.busy = true
	orig.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if mode == passwordModeSetup {
			// Pass "" nickname so server preserves the member's existing nickname.
			err = d.SetInitialPassword(ctx, user, newPw, "")
		} else {
			err = d.ChangePassword(ctx, curPw, newPw)
		}
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			cur := s.passwordModal
			if err != nil {
				a.noteCloudError(err)
				if cur == orig {
					cur.busy = false
					cur.err = friendlyCloudError(err)
				} else {
					a.say("cloud", friendlyCloudError(err))
				}
				a.redraw()
				return
			}
			if cur == orig {
				cur.busy = false
				s.closePasswordModal()
			}
			a.refreshAccountInfo(true)
			if mode == passwordModeSetup {
				a.say("cloud", "已设置登录密码")
			} else {
				a.say("cloud", "登录密码已更新，已登录的设备不受影响，请核对设备列表")
			}
			a.redraw()
		})
	}()
}

// 3. One-time admin reset code password reset dialog.
func (a *app) passwordResetDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.resetModal
	wasBusy := m != nil && m.busy
	open := m != nil && m.open
	left := false // by its own buttons
	drawn := a.dialogProgress(c, "password-reset-modal", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if m == nil {
			return
		}
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(440, w-40)).TextColor(ink.text).Label("重置登录密码")
		a.dialogPane(panel, 26, false)
		clearErr := func() { m.err = "" }
		submit := func() { a.submitPasswordReset() }
		panel.Children(func() {
			dialogHeader(c, ink, "重置登录密码", "使用管理员提供的一次性重置码设置新密码", func() {
				if !m.busy {
					open, left = false, true
				}
			})
			// If user pastes a full #reset-<token> link into resetCode or base, split it cleanly.
			if base, token, ok := cloud.ResetBase(m.resetCode); ok {
				m.base, m.resetCode = base, token
			} else if base, token, ok := cloud.ResetBase(m.base); ok {
				m.base, m.resetCode = base, token
			}
			a.dialogCard(c, ink, func() {
				a.dialogFieldRow(c, ink, true, "pr-base", "服务器地址", "https://…", &m.base, false, m.busy, m.base == "", clearErr, submit)
				a.dialogFieldRow(c, ink, false, "pr-user", "用户名", "可选，留空沿用原用户名", &m.username, false, m.busy, false, clearErr, submit)
				a.dialogFieldRow(c, ink, false, "pr-code", "重置码", "粘贴一次性重置码或链接", &m.resetCode, false, m.busy, m.base != "" && m.resetCode == "", clearErr, submit)
				a.dialogFieldRow(c, ink, false, "pr-new", "新密码", "至少 8 个字符", &m.newPassword, true, m.busy, m.base != "" && m.resetCode != "", clearErr, submit)
				a.dialogFieldRow(c, ink, false, "pr-rep", "确认密码", "再次输入新密码", &m.repeat, true, m.busy, false, clearErr, submit)
			})
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(a.warnInk()).Margin(10, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if settingButton(c.Key("pr-cancel"), ink, "取消", nil, m.busy, false).Clicked() {
					open, left = false, true
				}
				if primaryButton(c.Key("pr-submit"), "重置密码", nil, a.pal, m.busy).Clicked() {
					submit()
				}
			})
		})
	})
	if m != nil {
		if !open && !left && m.open && (m.resetCode != "" || m.newPassword != "" || m.repeat != "") {
			open = true // a press outside or Esc: what was typed stays
		}
		if (wasBusy || m.busy) && m.open {
			open = true
		}
		m.drawn = drawn
		if !open {
			if m.open {
				m.open = false
				m.newPassword = ""
				m.repeat = ""
				m.resetCode = ""
			}
			if !drawn && s.resetModal == m {
				s.resetModal = nil
			}
		}
	}
}

func (a *app) submitPasswordReset() {
	s := &a.privateCloud
	orig := s.resetModal
	if orig == nil || orig.busy {
		return
	}
	base := strings.TrimRight(strings.TrimSpace(orig.base), "/")
	user := strings.TrimSpace(orig.username)
	code := strings.TrimSpace(orig.resetCode)
	if parsedBase, parsedToken, ok := cloud.ResetBase(code); ok {
		base, code = parsedBase, parsedToken
	}
	if base == "" || code == "" {
		orig.err = "请填写服务器地址和重置码"
		return
	}
	if user != "" && utf8.RuneCountInString(user) > 48 {
		orig.err = "用户名最多 48 个字符"
		return
	}
	if msg := validateNewPassword(orig.newPassword, orig.repeat, "新密码"); msg != "" {
		orig.err = msg
		return
	}
	newPw := orig.newPassword
	orig.busy = true
	orig.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := cloud.ResetPasswordWithCode(ctx, base, user, code, newPw)
		a.cloudPost(func() {
			cur := s.resetModal
			if err != nil {
				if cur == orig {
					cur.busy = false
					cur.err = friendlyCloudError(err)
				} else {
					a.say("cloud", friendlyCloudError(err))
				}
				a.redraw()
				return
			}
			if cur == orig {
				cur.busy = false
				s.closeResetModal()
			}
			if s.device.Token == "" {
				s.pairBase = base
				s.account.mode = accountLogin
				if user != "" {
					s.account.user = user
				}
				s.lastError = ""
				a.settingsView.tab, a.settingsView.query = settingsHome, ""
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
	wasBusy := m != nil && m.busy
	open := m != nil && m.open
	drawn := a.dialogProgress(c, "device-limit-modal", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if m == nil {
			return
		}
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(430, w-40)).TextColor(ink.text).Label("已达到设备数量上限")
		a.dialogPane(panel, 26, false)
		clearErr := func() { m.err = "" }
		submit := func() { a.submitQuotaIncreaseRequest() }
		panel.Children(func() {
			sub := fmt.Sprintf("当前账号已授权 %d / %d 台设备，请先移除旧设备或申请增加额度。", m.current, m.limit)
			if m.limit <= 0 {
				sub = "当前账号已达到设备数量上限，请先移除旧设备或申请增加额度。"
			}
			dialogHeader(c, ink, "已达到设备数量上限", sub, func() {
				if !m.busy {
					open = false
				}
			})
			a.dialogCard(c, ink, func() {
				a.dialogValueRow(c, ink, true, "已授权设备", formatDeviceQuota(m.current, m.limit), a.warnInk())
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
						if settingButton(c.Key("lim-inc"), ink, "＋", nil, m.busy || m.submitted || m.requestedLimit >= maxDeviceQuotaRequest, false).Clicked() {
							m.requestedLimit++
						}
					})
				})
				a.dialogFieldRow(c, ink, false, "lim-reason", "申请说明", "可选，例如新换了电脑或手机", &m.reason, false, m.busy || m.submitted, !m.submitted, clearErr, submit)
			})
			if m.submitted {
				ui.Text(c, "已提交增加额度申请，等待管理员审批。").FontSize(12.5).FontWeight(600).TextColor(a.okInk()).Margin(10, 28, 0, 28)
			}
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(a.warnInk()).Margin(10, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if m.loggedIn && s.canUpload() {
					if settingButton(c.Key("lim-manage"), ink, "管理设备", nil, m.busy, false).Clicked() {
						open = false
						s.myDevicesSubpage = true
						a.openSettingsAt(settingsMyAccount)
						a.loadMyDevices(true)
					}
				}
				if settingButton(c.Key("lim-close"), ink, "关闭", nil, m.busy, false).Clicked() {
					open = false
				}
				if !m.submitted {
					if primaryButton(c.Key("lim-request"), "申请增加额度", nil, a.pal, m.busy).Clicked() {
						submit()
					}
				}
			})
		})
	})
	if m != nil {
		if (wasBusy || m.busy) && m.open {
			open = true
		}
		m.drawn = drawn
		if !open {
			if m.open {
				m.open = false
				m.password = ""
			}
			if !drawn && s.limitModal == m {
				s.limitModal = nil
			}
		}
	}
}

func (a *app) submitQuotaIncreaseRequest() {
	s := &a.privateCloud
	orig := s.limitModal
	if orig == nil || orig.busy || orig.submitted {
		return
	}
	reqLimit := orig.requestedLimit
	reason := strings.TrimSpace(orig.reason)
	if orig.loggedIn && s.canUpload() {
		d, gen := s.device, s.gen
		orig.busy = true
		orig.err = ""
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, err := d.RequestQuotaIncrease(ctx, reqLimit, reason)
			a.cloudPost(func() {
				if !s.owns(d, gen) {
					return
				}
				cur := s.limitModal
				if err != nil {
					a.noteCloudError(err)
					if cur == orig {
						cur.busy = false
						cur.err = friendlyCloudError(err)
					} else {
						a.say("cloud", friendlyCloudError(err))
					}
					a.redraw()
					return
				}
				if cur == orig {
					cur.busy = false
					cur.submitted = true
				}
				a.say("cloud", "已提交增加额度申请，等待管理员审批")
				a.redraw()
			})
		}()
		return
	}
	if orig.base == "" || orig.username == "" || orig.password == "" {
		orig.err = "请在已授权设备上申请增加额度，或使用账号密码登录发起申请"
		return
	}
	base, user, pw := orig.base, orig.username, orig.password
	orig.busy = true
	orig.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := cloud.RequestQuotaWithLogin(ctx, base, user, pw, reqLimit, reason)
		a.cloudPost(func() {
			cur := s.limitModal
			if err != nil {
				if cur == orig {
					cur.busy = false
					cur.err = friendlyCloudError(err)
				} else {
					a.say("cloud", friendlyCloudError(err))
				}
				a.redraw()
				return
			}
			if cur == orig {
				cur.busy = false
				cur.password = ""
				cur.submitted = true
			}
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
	drawn := a.dialogProgress(c, "pending-approval-modal", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if m == nil {
			return
		}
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
				terminal := m.status == cloud.ApprovalStatusRejected || m.status == cloud.ApprovalStatusExpired || m.status == cloud.ApprovalStatusClaimed
				if terminal {
					stateCol = a.warnInk()
				}
				a.dialogValueRow(c, ink, false, "当前状态", m.message, stateCol)
			})
			dialogFooter(c, func() {
				btnLabel := "取消"
				if m.status == cloud.ApprovalStatusRejected || m.status == cloud.ApprovalStatusExpired || m.status == cloud.ApprovalStatusClaimed {
					btnLabel = "关闭"
				}
				if settingButton(c.Key("pa-cancel"), ink, btnLabel, nil, false, false).AutoFocus().Clicked() {
					open = false
				}
			})
		})
	})
	if m != nil {
		m.drawn = drawn
		if !open {
			if m.open {
				m.open = false
				m.pollToken = ""
				s.stopApprovalPolling()
			}
			if !drawn && s.pendingApproval == m {
				s.pendingApproval = nil
			}
		}
	}
}

// 6. On an already-authorized device: approve/reject pending new device login request.
func (a *app) deviceApproveDialog(c *ui.Context) {
	s := &a.privateCloud
	m := s.approveModal
	canShow := s.canUpload()
	wasBusy := m != nil && m.busy
	open := m != nil && m.open && len(m.requests) > 0 && canShow
	drawn := a.dialogProgress(c, "device-approve-modal", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if m == nil {
			return
		}
		req := m.lastReq
		if len(m.requests) > 0 {
			req = m.requests[0]
			m.lastReq = req
		}
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(400, w-40)).TextColor(ink.text).Label("新设备登录请求")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "新设备登录请求", "是否允许此设备访问你的私人云？", func() {
				if !m.busy {
					open = false
				}
			})
			a.dialogCard(c, ink, func() {
				devName := strings.TrimSpace(req.DeviceName)
				if devName == "" {
					devName = "未命名设备"
				}
				a.dialogValueRow(c, ink, true, "设备名称", devName, ink.text)
				a.dialogValueRow(c, ink, false, "系统类型", formatPlatformLabel(req.Platform), ink.muted)
				quotaCol := a.okInk()
				if req.DeviceLimit > 0 && req.CurrentDevices >= req.DeviceLimit {
					quotaCol = a.warnInk()
				}
				a.dialogValueRow(c, ink, false, "设备名额", formatDeviceQuota(req.CurrentDevices, req.DeviceLimit), quotaCol)
			})
			if len(m.requests) > 1 {
				ui.Text(c, fmt.Sprintf("还有 %d 项待处理请求", len(m.requests)-1)).FontSize(12).TextColor(ink.muted).Margin(8, 28, 0, 28)
			}
			if m.err != "" {
				ui.Text(c, m.err).FontSize(12.5).TextColor(a.warnInk()).Margin(10, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if settingButton(c.Key("da-reject"), ink, "拒绝", nil, m.busy, false).Clicked() {
					a.resolvePendingDeviceApproval(req.ID, false)
				}
				if primaryButton(c.Key("da-approve"), "允许", nil, a.pal, m.busy).AutoFocus().Clicked() {
					a.resolvePendingDeviceApproval(req.ID, true)
				}
			})
		})
	})
	if m != nil {
		if (wasBusy || m.busy) && m.open && len(m.requests) > 0 && canShow {
			open = true
		}
		m.drawn = drawn
		if !open {
			m.open = false
			if !drawn && s.approveModal == m {
				s.approveModal = nil
			}
		}
	}
}
