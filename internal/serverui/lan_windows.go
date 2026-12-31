package serverui

import (
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	lanAdapters  = cloud.LANAdapters
	lanRunOnMain = mygo.RunOnMain
)

// reachable reports whether invitations carry an address other devices can use.
func (w *window) reachable() bool {
	if w.LAN {
		return w.status.LANAddr != ""
	}
	return strings.TrimSpace(w.Base) != ""
}

func (w *window) connectionHint() string {
	if w.LAN {
		return cloud.ErrNoLANAddress.Error()
	}
	return "当前仅本机可用。同一网络请开启局域网访问，跨网络请配置外部 HTTPS 地址。"
}

// localLink reports a link that only this computer can open.
func localLink(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

// adapterList returns the cached adapters immediately without blocking the
// render thread, refreshing in a background goroutine at most every three seconds.
func (w *window) adapterList() []cloud.LANAdapter {
	if !w.closed && !w.adaptersLoading && (w.adaptersAt.IsZero() || time.Since(w.adaptersAt) > 3*time.Second) {
		w.refreshAdapters()
	}
	return w.adapters
}

func (w *window) refreshAdapters() {
	if w.closed || w.adaptersLoading {
		return
	}
	w.adaptersLoading = true
	w.adaptersRequest++
	req := w.adaptersRequest
	go func() {
		list, _ := lanAdapters()
		doneAt := time.Now()
		lanRunOnMain(func() {
			if w.closed || req != w.adaptersRequest {
				return
			}
			firstLoad := w.adaptersAt.IsZero()
			w.adaptersLoading = false
			w.adaptersAt = doneAt
			changed := firstLoad || !slices.Equal(w.adapters, list)
			w.adapters = list
			if changed && w.win != nil {
				w.win.Invalidate()
			}
		})
	}()
}

// applyLAN saves the LAN settings, changing the firewall first when asked, and
// restarts a running service so that they take effect.
func (w *window) applyLAN(on bool, adapter, firewall string) {
	dir, exe, version, online := w.dir, w.daemon(), w.saved, w.online
	cfg := w.disk.cfg
	if online {
		cfg = w.settings
	}
	cfg.LAN, cfg.LANInterface = on, adapter
	stored := version != (settingsVersion{})
	var save task
	if stored && !online {
		save = w.saveSettingsTask(cfg, "局域网访问设置已保存")
	}
	w.perform(func() (func(), error) {
		var warning string
		if firewall != "" {
			if err := setFirewall(firewall); err != nil {
				// Never open the service without its rule; closing it goes ahead.
				if firewall == "on" {
					return nil, err
				}
				warning = "局域网访问已关闭，但防火墙规则未能删除：" + err.Error()
			}
		}
		apply := func() {}
		switch {
		case online:
			if err := version.check(dir); err != nil {
				return nil, err
			}
			if err := stop(dir); err != nil {
				return nil, err
			}
			if err := version.launch(dir, exe, cfg, "", nil, true); err != nil {
				return func() {
					w.startErr = err.Error()
					w.fail("原服务已停止，重新启动失败")
				}, nil
			}
			apply = func() {
				w.resetSelection()
				w.settings, w.saved = cfg, cfg.version()
				w.setNotice("服务已重启。网页管理需重新填写密码开启。")
			}
		case stored:
			var err error
			if apply, err = save(); err != nil {
				return nil, err
			}
		}
		return func() {
			apply()
			w.LAN, w.LANInterface = on, adapter
			if warning != "" {
				w.fail(warning)
			}
		}, nil
	})
}

func (w *window) lanRows(k *kit) {
	on := w.LAN
	k.row("局域网访问", "同一网络内扫码连接，防火墙仅放行专用网络", func() {
		k.toggle("lan", "局域网访问开关", &on, w.busy || w.settingsConflict())
	})
	if on != w.LAN {
		mode := "off"
		if on {
			mode = "on"
		}
		w.applyLAN(on, w.LANInterface, mode)
	}
	if !w.LAN {
		return
	}
	list := w.adapterList()
	choice := w.LANInterface
	k.row("网卡", "", func() { w.adapterSelect(k, &choice, list) })
	if choice != w.LANInterface {
		w.applyLAN(true, choice, "")
	}
	address := ""
	if a, ok := cloud.PickLANAdapter(list, w.LANInterface); ok {
		address = net.JoinHostPort(a.IP, w.effectivePort())
	}
	if address == "" {
		if w.adaptersLoading && w.adaptersAt.IsZero() {
			k.stateRow("局域网地址", "正在检测网卡…", nil)
		} else {
			k.warnRow("局域网地址", cloud.ErrNoLANAddress.Error(), nil)
		}
	} else {
		k.stateRow("局域网地址", address, nil)
	}
}

func (w *window) adapterSelect(k *kit, chosen *string, list []cloud.LANAdapter) {
	c := k.ctx()
	name := func(v string) string {
		if v == "" {
			return "自动"
		}
		return v
	}
	sel := ui.SelectBase(c.Key("lan-adapter"), chosen)
	bg := ui.Transparent
	if sel.Open() || sel.Trigger.Hovered() {
		bg = k.p.hover
	}
	sel.Trigger.Cursor(ui.CursorPointer).Label("局域网网卡").Height(32).PaddingX(10).Gap(6).Radius(8).
		Background(bg).AlignItems(ui.Center).Disabled(w.busy).Children(func() {
		ui.Text(c, name(*chosen)).FontSize(14).TextColor(k.p.muted).SingleLine()
		ui.Icon(c, iconDown).Size(13, 13).TextColor(k.p.muted).Rotate(180 * b2f(sel.Open()))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Width(260).Padding(6).Gap(1).Radius(14).Margin(6, 0, 0, 0).
			Background(k.p.surface).Border(0.5, k.p.cardEdge).
			Shadow(0, 10, 28, -6, ui.RGBA(0, 0, 0, 0.28)).Children(func() {
			item := func(value, label string) {
				opt := sel.Item(value).Cursor(ui.CursorPointer).Height(34).PaddingX(10).Radius(8).AlignItems(ui.Center)
				fill := ui.Transparent
				if value == *chosen {
					fill = k.p.accent.Alpha(0.10)
				} else if opt.Highlighted() {
					fill = k.p.hover
				}
				opt.Background(k.tint(opt, "item", fill))
				opt.Children(func() {
					ui.Text(c, label).FontSize(13).TextColor(k.p.text).Grow(1).SingleLine()
					if value == *chosen {
						ui.Icon(c, iconCheck).Size(14, 14).TextColor(k.p.accent)
					}
				})
			}
			item("", "自动")
			for _, a := range list {
				item(a.Name, a.Name+" · "+a.IP)
			}
		})
	})
}
