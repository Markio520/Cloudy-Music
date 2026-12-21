package serverui

import (
	"fmt"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

var iconDevice = strokeIcon(`<rect x="3" y="3" width="18" height="13" rx="2"/><path d="M12 16v5M8 21h8"/>`)

func (w *window) openMember(u cloud.User) {
	w.resetSelection()
	w.performSelection(w.loadMember(u))
}

func (w *window) loadMember(u cloud.User) task {
	return func() (func(), error) {
		ids, ok, err := cloud.LocalUserDevices(w.dir, u.ID)
		if err := managed(ok, err); err != nil {
			return nil, err
		}
		names, _, _ := cloud.LocalDeviceNames(w.dir)
		usage, hasUsage, usageErr := cloud.LocalUserStorage(w.dir, u.ID)
		return func() {
			w.selected, w.devices, w.deviceNames = u.ID, ids, names
			w.usage = usage
			if !hasUsage || usageErr != nil {
				w.usage.Used = -1
			}
		}, nil
	}
}

func (w *window) memberDetails(k *kit, u cloud.User) {
	c, p := k.ctx(), k.p
	role := "成员"
	if u.Admin {
		role = "管理员"
	} else if u.Disabled {
		role = "已停用"
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		if k.action("back-members", "全部成员", iconBack, w.busy, false).Clicked() {
			w.resetSelection()
		}
	})
	ui.Row(c).AlignItems(ui.Center).Padding(12, 8, 0, 8).Gap(13).Children(func() {
		ui.Box(c).Size(42, 42).Shrink(0).Radius(21).Center().Background(p.accent.Alpha(.12)).Children(func() {
			ui.Icon(c, iconUsers).Size(23, 23).TextColor(p.accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, u.Name).FontSize(19).FontWeight(600).TextColor(p.text).SingleLine().Tooltip(u.Name)
			summary := fmt.Sprintf("%d 台设备", len(w.devices))
			if u.Name != role {
				summary = role + "  ·  " + summary
			}
			ui.Text(c, summary).FontSize(12.5).TextColor(p.muted)
		})
		if !u.Disabled && strings.TrimSpace(w.Base) != "" && k.action("pair-member", "添加设备", iconPlus, w.busy, false).Clicked() {
			w.pair(u.ID)
		}
	})
	k.group("已授权设备", func() {
		if len(w.devices) == 0 {
			k.stateRow("还没有连接设备", "", nil)
		}
		for _, id := range w.devices {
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
							w.notice = "已撤销设备授权"
						}, nil
					})
				})
			})
		}
	})
	if strings.HasPrefix(w.confirm, "revoke") {
		k.foot("移除后，该设备需重新配对。")
	}
	k.group("个人空间", func() {
		usage := "暂时无法读取"
		if w.usage.Used >= 0 {
			usage = formatBytes(w.usage.Used)
			if w.usage.Limit > 0 {
				usage += " / " + formatBytes(w.usage.Limit)
			}
		}
		k.stateRow("已用空间", usage, func() {
			if k.action("storage"+u.ID, "管理空间", nil, w.busy, false).Clicked() {
				w.performSelection(w.loadSpace(u, ""))
			}
		})
	})
	if !u.Admin {
		k.group("账号管理", func() {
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
		})
	}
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
			ui.Text(c, name).FontSize(14).FontWeight(500).TextColor(p.text).SingleLine().Tooltip(name)
			ui.Text(c, detail).FontSize(12).TextColor(p.muted).SingleLine().Tooltip(detail)
		})
		control()
	})
}
