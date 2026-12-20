package app

import (
	"context"
	"errors"
	"strings"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"
)

const (
	devicePairing = iota
	accountLogin
	accountRegistration
)

type accountForm struct {
	mode                               int
	user, password, repeat, invitation string
}
type ownDeviceState struct {
	devices []cloud.AccountDevice
	pairing cloud.Pairing
	qr      *qr.Code
}

func (a *app) accountField(k *settingsKit, label, hint string, value *string, secret bool) {
	k.row(label, "", func() {
		ui.Row(k.context().Key(label)).Width(240).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(a.inkOn(false).hover).Children(func() {
			input := ui.TextInputBase(k.context().Key("input"), value).Grow(1).MinWidth(0).FontSize(12.5).Label(label).Placeholder(hint).Disabled(a.privateCloud.busy)
			if secret {
				input.Password()
			}
		})
	})
}

func (a *app) useCloudInvitation(dir, link string) {
	s := &a.privateCloud
	if s.busy || s.device.Token != "" || s.mode == 2 {
		return
	}
	link = strings.TrimSpace(link)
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
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error { return n.pair(ctx, dir, link) })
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
	if f.mode != accountRegistration {
		title, help := "同步收藏和歌单", "在另一台设备的「我的设备」生成配对码并复制邀请链接，也可使用管理员发来的邀请。"
		if s.busy && s.cancel != nil {
			title, help = "正在连接私人云", "正在读取云端内容，确认前不会上传本机音乐库。"
		}
		a.cloudAction(k, title, help, "粘贴邀请链接", func() {
			raw, err := mygo.Clipboard.ReadFormat(transfer.Text)
			if err != nil {
				s.lastError = "无法读取剪贴板，请重新复制邀请链接。"
				return
			}
			a.useCloudInvitation(dir, string(raw))
		})
	}
	if s.mode == 0 {
		a.cloudButton(k, "enter-code", "有服务器地址和六位配对码", "", "输入配对码", func() { selectMethod(devicePairing) })
		a.cloudButton(k, "enter-login", "已有私人云账号", "", "账号登录", func() { selectMethod(accountLogin) })
		k.helpRow("只在这台电脑听歌？", "无需设置。音乐库会保存在本机，也可以在下方手动备份。", func() {})
		return
	}
	if f.mode == accountRegistration {
		k.helpRow("创建私人云账号", "请核对邀请中的服务器地址，确认来自可信的管理员。", func() {
			if k.button("cancel-registration", "返回", nil, s.busy, false).Clicked() {
				selectMethod(devicePairing)
			}
		})
		k.stateRow("服务器地址", s.pairBase, func() {})
	} else {
		k.row("连接方式", "", func() {
			mode := f.mode
			if k.pick("account-entry", "选择连接方式", &mode, "配对码", "账号登录") {
				selectMethod(mode)
			}
		})
		if f.mode == devicePairing {
			a.cloudPairFields(k, dir)
			return
		}
		a.accountField(k, "服务器地址", "https://music.example.com", &s.pairBase, false)
	}
	a.accountField(k, "用户名", "最多 48 个字符", &f.user, false)
	a.accountField(k, "密码", "至少 12 个字符", &f.password, true)
	label := "登录并预览"
	if f.mode == accountRegistration {
		a.accountField(k, "确认密码", "再次输入密码", &f.repeat, true)
		label = "创建账号并预览"
	}
	a.accountField(k, "设备名称", "可选，最多 48 个字符", &s.pairName, false)
	k.helpRow("预览音乐库", "不会保存密码，确认前不上传音乐库。", func() {
		if k.button("account-submit", label, nil, s.busy, false).Clicked() {
			a.submitAccount(dir)
		}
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
		a.say("cloud", "两次输入的密码不一致")
		return
	}
	if strings.TrimSpace(f.user) == "" || len([]rune(f.password)) < 12 || len(f.password) > 256 {
		a.say("cloud", "请填写用户名和至少 12 个字符的密码")
		return
	}
	s.account.password, s.account.repeat = "", ""
	s.lastError = ""
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		var d cloud.Device
		var err error
		if f.mode == accountRegistration {
			d, err = cloud.Register(ctx, f.invitation, f.user, f.password, n.pairName)
		} else {
			d, err = cloud.Login(ctx, n.pairBase, f.user, f.password, n.pairName)
		}
		if err != nil {
			return err
		}
		return n.acceptDevice(ctx, dir, d)
	})
}

func (a *app) ownDevices(k *settingsKit, dir string) {
	s := &a.privateCloud
	if s.mode != 1 || s.device.Token == "" || s.identity.UserID == "" || s.revoked {
		return
	}
	k.cloudSection("devices", "我的设备", &s.devicesOpen, func() {
		if s.canUpload() {
			k.helpRow("添加另一台设备", "在新设备上粘贴邀请链接，或输入服务器地址和配对码。", func() {
				if k.button("own-invite", "生成配对码", nil, s.busy, false).Clicked() {
					s.own.pairing = cloud.Pairing{}
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						p, err := n.device.InviteDevice(ctx)
						if err != nil {
							return err
						}
						n.own.pairing = p
						n.own.qr, _ = qr.Encode(p.Link, qr.M)
						return nil
					})
				}
			})
			if p := s.own.pairing; p.Link != "" {
				if time.Now().Unix() >= p.Expires {
					k.stateRow("配对码", "已过期，请重新生成", func() {})
				} else {
					k.rowOf(settingRow{label: "配对码  " + p.Code, desc: "仅限自己的设备，有效至 " + time.Unix(p.Expires, 0).Local().Format("15:04:05"), keep: true}, func() {
						if k.button("own-copy", "复制邀请链接", nil, s.busy, false).Clicked() && time.Now().Unix() < p.Expires {
							if copyText(p.Link) == nil {
								a.say("cloud", "已复制一次性邀请链接")
							}
						}
					})
					k.stateRow("服务器地址", s.device.Base, func() {})
					if code := s.own.qr; code != nil {
						k.block("扫码添加设备", func() {
							ui.Row(k.context()).Center().Padding(10).Children(func() {
								ui.Box(k.context()).Size(200, 200).Radius(14).Background(white).Draw(func(p *ui.Painter, r ui.Rect) { drawQR(p, r, code, 14) })
							})
						})
					}
				}
			}
			k.row("已授权设备", "只能查看和撤销自己的设备", func() {
				if k.button("own-refresh", "刷新设备", nil, s.busy, false).Clicked() {
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						devices, err := n.device.MyDevices(ctx)
						n.own.devices = devices
						return err
					})
				}
			})
			for _, d := range s.own.devices {
				label := d.Name
				if label == "" {
					label = "未命名设备"
				}
				if d.Current {
					label += " · 本机"
				}
				k.row(label, "设备标识 "+d.Hash[:min(12, len(d.Hash))], func() {
					if !d.Current {
						k.confirm("own-remove-"+d.Hash, "撤销授权", s.busy, func() {
							a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
								if err := n.device.RemoveDevice(ctx, d.Hash); err != nil {
									return err
								}
								n.own.devices = nil
								return nil
							})
						})
					}
				})
			}
		}
		k.helpRow("退出登录", "撤销这台设备的授权，保留本机音乐库。", func() {
			k.confirm("account-logout", "退出登录", s.busy, func() { a.logoutAccount(dir) })
		})
	})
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
			s.cancelPending()
			clearProtectedDevice(dir)
			*s = privateCloudState{mode: 1, gen: s.gen}
			a.say("cloud", "已退出并撤销本机授权")
		})
	}()
}
