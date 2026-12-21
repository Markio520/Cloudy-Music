package app

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"
)

const (
	inviteLink = iota
	devicePairing
	accountLogin
	accountRegistration
)

type accountForm struct {
	mode                               int
	user, password, repeat, invitation string
}
type ownDeviceState struct {
	devices   []cloud.AccountDevice
	pairing   cloud.Pairing
	qr        *qr.Code
	dismissed bool
	drawn     bool
}

func (a *app) accountField(k *settingsKit, label, hint string, value *string, secret bool) {
	a.accountFieldOnChange(k, label, hint, value, secret, nil)
}

func (a *app) accountFieldOnChange(k *settingsKit, label, hint string, value *string, secret bool, onChange func()) {
	k.row(label, "", func() {
		ui.Row(k.context().Key(label)).Width(256).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(a.inkOn(false).hover).Children(func() {
			input := a.editor(ui.TextInputBase(k.context().Key("input"), value)).Grow(1).MinWidth(0).FontSize(12.5).Label(label).Placeholder(hint).Disabled(a.privateCloud.busy)
			if secret {
				input.Password()
			}
			if input.Changed() && onChange != nil {
				onChange()
			}
		})
	})
}

func (a *app) useCloudInvitation(dir, link string) {
	s := &a.privateCloud
	if s.busy || s.device.Token != "" {
		return
	}
	link = strings.TrimSpace(link)
	if base, token, ok := cloud.ResetBase(link); ok {
		s.mode = 1
		s.pairBase, s.pairCode, s.lastError = base, "", ""
		a.openPasswordReset(base, token, s.account.user)
		return
	}
	if base, err := cloud.RegistrationBase(link); err == nil {
		s.mode = 1
		s.pairBase, s.pairCode, s.lastError = base, "", ""
		s.account = accountForm{mode: accountRegistration, invitation: link}
		return
	}
	if !strings.Contains(link, "#") {
		s.lastError = "请复制完整的邀请链接。如果只有六位数字，请选择配对码。"
		return
	}
	s.mode = 1
	s.lastError = ""
	s.account = accountForm{}
	s.pairCode = ""
	a.pairCloudLink(dir, link)
}

// detectInvitePaste inspects the server address input when it contains a '#'
// fragment so users can paste a full pairing or registration invite directly.
func (a *app) detectInvitePaste(dir string) {
	s := &a.privateCloud
	raw := strings.TrimSpace(s.pairBase)
	if !strings.Contains(raw, "#") {
		return
	}
	if base, token, ok := cloud.ResetBase(raw); ok {
		s.mode = 1
		s.pairBase, s.pairCode, s.lastError = base, "", ""
		a.openPasswordReset(base, token, s.account.user)
		return
	}
	if base, err := cloud.RegistrationBase(raw); err == nil {
		s.mode = 1
		s.pairBase, s.pairCode, s.lastError = base, "", ""
		s.account = accountForm{mode: accountRegistration, invitation: raw}
		return
	}
	base, frag, ok := strings.Cut(raw, "#")
	if !ok {
		return
	}
	frag = strings.TrimSpace(frag)
	if len(frag) == 6 && strings.Trim(frag, "0123456789") == "" {
		s.mode = 1
		s.pairBase = strings.TrimRight(strings.TrimSpace(base), "/")
		s.pairCode = frag
		s.account.mode = devicePairing
		s.lastError = ""
		return
	}
	// Longer one-time invite token: route straight into preview-before-merge.
	s.pairBase = strings.TrimRight(strings.TrimSpace(base), "/")
	a.useCloudInvitation(dir, raw)
}

func (a *app) cloudConnectionForm(k *settingsKit, dir string) {
	s := &a.privateCloud
	f := &s.account
	selectMethod := func(i int) {
		if s.busy {
			return
		}
		s.mode = 1
		*f = accountForm{mode: i}
		s.pairCode, s.lastError = "", ""
	}
	if f.mode == accountRegistration {
		k.helpRow("创建私人云账号", "请核对邀请中的服务器地址，确认来自可信的管理员。", func() {
			if k.secondary("cancel-registration", "返回", nil, s.busy).Clicked() {
				selectMethod(inviteLink)
			}
		})
		k.stateRow("服务器地址", s.pairBase, func() {})
		a.accountField(k, "用户名", "最多 48 个字符", &f.user, false)
		a.accountField(k, "密码", "至少 8 个字符", &f.password, true)
		a.accountField(k, "确认密码", "再次输入密码", &f.repeat, true)
		a.accountField(k, "设备名称", "可选，最多 48 个字符", &s.pairName, false)
		k.row("预览音乐库", "不会保存密码，确认前不上传音乐库", func() {
			if k.cloudPrimary("account-submit", "创建账号并预览", s.busy) {
				a.submitAccount(dir)
			}
		})
		return
	}

	k.row("连接方式", "也可直接将完整邀请链接粘贴到下方服务器地址框", func() {
		mode := f.mode
		if k.pick("account-entry", "选择连接方式", &mode, "邀请链接", "配对码", "账号登录") {
			selectMethod(mode)
		}
	})
	if f.mode == inviteLink {
		a.accountField(k, "邀请链接", "粘贴设备或注册邀请链接", &f.invitation, false)
		a.accountField(k, "设备名称", "可选，例如书房电脑", &s.pairName, false)
		k.row("确认前不会上传本机内容", "连接后先预览曲库", func() {
			if k.cloudPrimary("cloud-invitation", "连接并预览", s.busy) {
				a.useCloudInvitation(dir, f.invitation)
			}
		})
		return
	}
	a.accountField(k, "服务器地址", "https://… 或粘贴完整邀请链接", &s.pairBase, false)
	if strings.Contains(s.pairBase, "#") {
		k.helpRow("检测到邀请", "核对服务器地址后再继续。", func() {
			if k.button("use-link", "使用邀请链接", nil, s.busy, false).Clicked() {
				a.detectInvitePaste(dir)
			}
		})
		return
	}
	if f.mode == devicePairing {
		a.accountField(k, "六位配对码", "五分钟内有效", &s.pairCode, false)
		a.accountField(k, "设备名称", "可选，最多 48 个字符", &s.pairName, false)
		k.row("确认前不会上传本机内容", "连接后先预览曲库", func() {
			if k.cloudPrimary("cloud-short", "连接并预览", s.busy) {
				s.mode = 1
				link, err := shortInvitation(s.pairBase, s.pairCode)
				if err != nil {
					a.say("cloud", err.Error())
					return
				}
				s.pairCode, s.lastError = "", ""
				a.pairCloudLink(dir, link)
			}
		})
		return
	}
	a.accountField(k, "用户名", "最多 48 个字符", &f.user, false)
	a.accountField(k, "密码", "至少 8 个字符", &f.password, true)
	a.accountField(k, "设备名称", "可选，最多 48 个字符", &s.pairName, false)
	k.row("确认前不会上传本机内容", "不会保存密码", func() {
		if k.button("account-forgot-password", "忘记密码？使用重置码", nil, s.busy, false).Clicked() {
			a.openPasswordReset(s.pairBase, "", f.user)
		}
		if k.cloudPrimary("account-submit", "登录并预览", s.busy) {
			a.submitAccount(dir)
		}
	})
}

func (a *app) pairCloudLink(dir, link string) {
	base, _, _ := strings.Cut(strings.TrimSpace(link), "#")
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	var jobErr error
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		jobErr = n.pair(ctx, dir, link)
		return jobErr
	}, func() {
		a.handleAuthFlowError(jobErr, dir, base, "", "", false)
	})
}

func (a *app) submitAccount(dir string) {
	s := &a.privateCloud
	if s.busy || s.device.Token != "" {
		return
	}
	f := s.account
	if f.mode != accountLogin && f.mode != accountRegistration {
		return
	}
	if f.mode == accountRegistration && f.password != f.repeat {
		s.lastError = "两次输入的密码不一致，请核对后重新输入"
		a.say("cloud", s.lastError)
		return
	}
	user := strings.TrimSpace(f.user)
	if user == "" || utf8.RuneCountInString(user) > 48 || strings.TrimSpace(f.password) == "" || utf8.RuneCountInString(f.password) < cloud.MinPasswordLength || len(f.password) > 256 {
		s.lastError = "请填写 1 到 48 个字符的用户名和至少 8 个字符的密码"
		a.say("cloud", s.lastError)
		return
	}
	s.mode = 1
	s.account.password, s.account.repeat = "", ""
	s.lastError = ""
	var jobErr error
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		var d cloud.Device
		var err error
		if f.mode == accountRegistration {
			d, err = cloud.Register(ctx, f.invitation, f.user, f.password, n.pairName)
		} else {
			d, err = cloud.LoginDetailed(ctx, n.pairBase, f.user, f.password, n.pairName, runtime.GOOS)
		}
		if err != nil {
			jobErr = err
			return err
		}
		jobErr = n.acceptDevice(ctx, dir, d)
		return jobErr
	}, func() {
		base := strings.TrimRight(strings.TrimSpace(s.pairBase), "/")
		if a.handleAuthFlowError(jobErr, dir, base, f.user, f.password, false) {
			return
		}
		if s.account.mode == f.mode && s.account.user == f.user && s.account.invitation == f.invitation {
			s.account.password, s.account.repeat = f.password, f.repeat
		}
	})
}

func (a *app) handleAuthFlowError(err error, dir, base, username, password string, loggedIn bool) bool {
	if err == nil {
		return false
	}
	var limErr *cloud.DeviceLimitError
	if errors.As(err, &limErr) {
		a.openDeviceLimitModal(limErr.Current, limErr.Limit, limErr.User, loggedIn, base, username, password)
		return true
	}
	var pendErr *cloud.PendingApprovalError
	if errors.As(err, &pendErr) {
		a.openPendingApprovalModal(base, dir, pendErr)
		return true
	}
	return false
}

func (a *app) startInviteDevice() {
	s := &a.privateCloud
	if s.busy || !s.canUpload() {
		return
	}
	if isLoopbackBase(s.device.Base) {
		a.say("cloud", "当前为本机回环地址，无法跨设备扫码连接，请先配置局域网或公网地址")
		return
	}
	s.own.pairing = cloud.Pairing{}
	s.own.qr = nil
	s.own.dismissed = false
	var jobErr error
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		p, err := n.device.InviteDevice(ctx)
		if err != nil {
			jobErr = err
			return err
		}
		n.own.pairing = p
		n.own.qr, _ = qr.Encode(p.Link, qr.M)
		n.own.dismissed = false
		time.AfterFunc(time.Until(time.Unix(p.Expires, 0)), func() { a.post(func() {}) })
		return nil
	}, func() {
		a.handleAuthFlowError(jobErr, "", s.device.Base, "", "", true)
	})
}

func (a *app) inviteDeviceRow(k *settingsKit) {
	s := &a.privateCloud
	if !s.canUpload() || s.identity.UserID == "" {
		return
	}
	if isLoopbackBase(s.device.Base) {
		return
	}
	k.row("添加手机或其他电脑", "在新设备扫码、粘贴邀请链接或输入地址和配对码。", func() {
		if k.button("own-invite", "邀请新设备", nil, s.busy, false).Clicked() {
			a.startInviteDevice()
		}
	})
}

// Keep the invitation out of search results. Only display a credential
// while its account is active and the private cloud settings are open.
func (a *app) cloudInvitationDialog(c *ui.Context) {
	s := &a.privateCloud
	p := s.own.pairing
	onAllowedTab := a.settingsView.tab == settingsHome || a.settingsView.tab == settingsMyAccount
	open := p.Link != "" && !s.own.dismissed && a.settingsView.open && onAllowedTab && !a.settingsView.searching() && s.canUpload()
	drawn := a.dialogProgress(c, "cloud-device-invite", 0.3, &open, func(panel ui.Element, _ float32, _ bool) {
		if p.Link == "" {
			return
		}
		ink := a.inkOn(false)
		w, h := c.Size()
		panel.Width(min(460, w-40)).TextColor(ink.text).Label("邀请新设备")
		a.dialogPane(panel, 26, false)
		expired := time.Now().Unix() >= p.Expires
		panel.Children(func() {
			dialogHeader(c, ink, "邀请新设备", "请在自己的设备上扫码，或粘贴邀请链接。", func() { open = false })
			if expired {
				ui.Text(c, "邀请已过期，请重新生成。").Margin(12, 28).TextColor(a.warnInk())
			} else {
				ui.Row(c).Padding(4, 24).Gap(18).AlignItems(ui.Center).Children(func() {
					if code := s.own.qr; code != nil {
						side := max(float32(124), min(float32(176), h-228, (w-110)*0.45))
						ui.Box(c).Size(side, side).Radius(14).Background(white).Shrink(0).Label("设备配对二维码").Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 16) })
					}
					ui.Column(c).MinWidth(0).Grow(1).Gap(6).Children(func() {
						ui.Text(c, "六位配对码").FontSize(13).TextColor(ink.muted)
						ui.Text(c, p.Code).FontSize(25).FontWeight(700)
						ui.Text(c, s.device.Base).FontSize(13).SingleLine().Tooltip(s.device.Base)
						ui.Text(c, "单次使用，有效至 "+time.Unix(p.Expires, 0).Local().Format("15:04:05")).FontSize(12).TextColor(ink.muted)
					})
				})
			}
			dialogFooter(c, func() {
				if settingButton(c.Key("done"), ink, "完成", nil, false, false).Clicked() {
					open = false
				}
				if !expired && primaryButton(c.Key("copy"), "复制邀请链接", nil, a.pal, false).Clicked() && time.Now().Unix() < p.Expires {
					if copyText(p.Link) == nil {
						a.say("cloud", "已复制一次性邀请链接")
					} else {
						a.say("cloud", "无法复制，请使用配对码")
					}
				}
			})
		})
	})
	s.own.drawn = drawn
	if !open {
		if p.Link != "" {
			s.own.dismissed = true
		}
		if !drawn {
			s.own.pairing = cloud.Pairing{}
			s.own.qr = nil
			s.own.dismissed = false
		}
	}
}

func (a *app) ownDevices(k *settingsKit, dir string) {
	s := &a.privateCloud
	if s.device.Token == "" || s.identity.UserID == "" || s.revoked {
		return
	}
	info := a.effectiveAccountInfo()
	k.cloudSection("devices", "我的设备", &s.devicesOpen, func() {
		if s.canUpload() {
			k.row("已授权设备", "只能查看和撤销自己的设备", func() {
				if k.secondary("own-refresh", "刷新设备", nil, s.busy).Clicked() {
					a.loadOwnDevices()
				}
			})
			for _, d := range s.own.devices {
				dev := d
				label := dev.Name
				if label == "" {
					label = "未命名设备"
				}
				if dev.Current {
					label += " · 本机"
				}
				k.stateRow(label, "设备标识  "+dev.Hash[:min(12, len(dev.Hash))], func() {
					if !dev.Current && (info.AllowSelfRemove || info.Admin) {
						k.confirm("own-remove-"+dev.Hash, "撤销授权", s.busy, func() {
							a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
								if err := n.device.RemoveDevice(ctx, dev.Hash); err != nil {
									return err
								}
								devices, _ := n.device.MyDevices(ctx)
								n.own.devices = devices
								if inf, iErr := n.device.AccountInfo(ctx); iErr == nil && inf.UserID != "" {
									n.accountInfo = &inf
								}
								return nil
							})
						})
					}
				})
			}
		}
		k.rowOf(settingRow{label: "当前账号", desc: "撤销这台设备的授权，保留本机音乐库。", keywords: "退出登录"}, func() {
			k.confirm("account-logout", "退出登录", s.busy, func() { a.logoutAccount(dir) })
		})
	}, a.previewOwnDevices)
}

func (a *app) logoutAccount(dir string) {
	s := &a.privateCloud
	if s.busy || s.device.Token == "" {
		return
	}
	d, gen := s.device, s.gen
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.busy = true
	s.cancel = cancel
	go func() {
		err := d.Logout(ctx)
		cancel()
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			s.busy = false
			s.cancel = nil
			if err != nil && !errors.Is(err, cloud.ErrUnauthorized) {
				a.say("cloud", "未能撤销服务器授权，请检查连接后重试")
				a.afterCloudBusy()
				return
			}
			clearProtectedDevice(dir)
			s.resetDisconnected(1)
			a.say("cloud", "已退出并撤销本机授权")
		})
	}()
}

func (a *app) loadOwnDevices() {
	if !a.privateCloud.canUpload() {
		return
	}
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		devices, err := n.device.MyDevices(ctx)
		n.own.devices = devices
		if err == nil {
			if info, iErr := n.device.AccountInfo(ctx); iErr == nil && info.UserID != "" {
				n.accountInfo = &info
			}
		}
		return err
	})
}

// A background refresh must not block sync or overwrite later device edits.
func (a *app) previewOwnDevices() {
	s := &a.privateCloud
	if !s.canUpload() {
		return
	}
	s.deviceRead++
	read, gen, d := s.deviceRead, s.gen, s.device
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		devices, err := d.MyDevices(ctx)
		info, infoErr := d.AccountInfo(ctx)
		a.cloudPost(func() {
			if !s.owns(d, gen) || read != s.deviceRead || s.busy || !s.devicesOpen {
				return
			}
			if err != nil {
				a.say("cloud", "无法加载设备，请刷新重试")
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
