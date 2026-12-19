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

func (a *app) accountEntry(k *settingsKit, dir string) bool {
	s := &a.privateCloud
	f := &s.account
	labels := []string{"添加设备", "账号登录", "接受用户邀请"}
	k.row("连接方式", "只有新用户邀请可以创建账号，已有用户可直接添加设备", func() {
		k.choose("account-entry", "选择连接方式", labels[f.mode], labels, func(i int) {
			if !s.busy && f.mode != i {
				*f = accountForm{mode: i}
				s.pairCode = ""
				s.lastError = ""
			}
		})
	})
	if f.mode == devicePairing {
		return false
	}
	if f.mode == accountRegistration {
		k.row("新用户邀请", "仅接受管理员发给你的邀请，创建独立的私人空间", func() {
			if k.button("account-link", "粘贴用户邀请", nil, s.busy, false).Clicked() {
				raw, err := mygo.Clipboard.ReadFormat(transfer.Text)
				link := strings.TrimSpace(string(raw))
				base, e := cloud.RegistrationBase(link)
				*f = accountForm{mode: accountRegistration}
				if err != nil || e != nil {
					a.say("cloud", "请复制有效的新用户邀请链接")
					return
				}
				s.pairBase = base
				f.invitation = link
			}
		})
		if f.invitation == "" {
			return true
		}
		k.rowOf(settingRow{label: "请核对服务器地址", desc: s.pairBase, keep: true, warn: true}, func() {})
	} else {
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
	k.rowOf(settingRow{label: "此设备", desc: "不保存密码，确认绑定前不上传。", keep: true}, func() {
		if k.button("account-submit", label, nil, s.busy, false).Clicked() {
			a.submitAccount(dir)
		}
	})
	return true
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
	k.group("我的设备", func() {
		if s.canUpload() {
			k.row("添加设备", "为当前用户生成一次性授权，五分钟内有效", func() {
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
		k.row("退出登录", "撤销此设备的服务器授权，保留本地音乐库", func() {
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
