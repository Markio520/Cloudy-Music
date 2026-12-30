package serverui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// dayTime words a moment as 今天 when it falls today.
func dayTime(t time.Time, clock, full string) string {
	t = t.Local()
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return "今天 " + t.Format(clock)
	}
	return t.Format(full)
}

func (w *window) statTiles(k *kit) {
	c, p := k.ctx(), k.p
	online := 0
	for _, u := range w.users {
		online += u.OnlineCount
	}
	latest := "暂无"
	var latestTime time.Time
	for _, b := range w.backups {
		if b.ModifiedAt.After(latestTime) {
			latestTime = b.ModifiedAt
		}
	}
	if !latestTime.IsZero() {
		full := "01-02 15:04"
		if latestTime.Local().Year() != time.Now().Year() {
			full = "2006-01-02"
		}
		latest = dayTime(latestTime, "15:04", full)
	}
	stats := [...]struct{ label, value, tip string }{
		{"成员", fmt.Sprint(len(w.users)), ""},
		{"在线设备", fmt.Sprintf("%d / %d", online, w.status.Devices), "在线 / 已授权"},
		{"数据与备份", formatBytes(w.usageBytes.dataBytes + w.usageBytes.backupBytes), fmt.Sprintf("%d 份备份 · 修订 %d", w.status.Backups, w.status.Revision)},
		{"最近备份", latest, ""},
	}
	columns := 4
	if w.contentWidth(c) < 520 {
		columns = 2
	}
	// One strip: hairlines part the figures.
	ui.Grid(c.Key("stats")).Columns(columns).Margin(14, 0, 0, 0).Padding(8, 0).Radius(14).Background(p.hover).Children(func() {
		for i, s := range stats {
			tile := ui.Column(c.Key(s.label)).MinWidth(0).Padding(4, 16).Gap(2).Draw(func(pt *ui.Painter, r ui.Rect) {
				if i%columns > 0 {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y + 4, W: 1, H: r.H - 8}, p.hairline, 0)
				}
			})
			if s.tip != "" {
				tile.Tooltip(s.tip)
			}
			tile.Children(func() {
				ui.Text(c, s.label).FontSize(12).TextColor(p.muted).SingleLine()
				ui.Text(c, s.value).FontSize(19).FontWeight(700).TextColor(p.text).SingleLine()
			})
		}
	})
}

func (w *window) onlineOverview(k *kit) {
	adminID := w.adminUserID()
	port := w.effectivePort()
	local, scope := "127.0.0.1:"+port, "仅本机"
	sync := []string{}
	if base, err := remoteBase(strings.TrimSpace(w.Base)); err == nil && base != "" {
		sync = []string{local, "外部 " + base}
	}
	if w.LAN {
		if w.status.LANAddr != "" {
			sync = []string{local, "局域网 " + w.status.LANAddr}
		} else {
			sync = []string{local, "局域网无可用地址"}
		}
	}
	if len(sync) == 0 {
		sync = []string{local + " · " + scope}
	}
	lastSync := "暂无同步"
	if raw := strings.TrimSpace(w.status.LastSyncAt); raw != "" {
		if ts, err := time.Parse(time.RFC3339, raw); err == nil {
			lastSync = dayTime(ts, "15:04:05", "2006-01-02 15:04:05")
		} else {
			lastSync = raw
		}
	}
	w.statTiles(k)
	if n := w.pendingApprovalCount(); n > 0 {
		k.section(fmt.Sprintf("待处理 %d", n), "")
		w.approvalRows(k)
	}
	c := k.ctx()
	width := w.contentWidth(c)
	two := width >= 560
	column := width
	if two {
		column = (width - 14) / 2
	}
	connect := func() {
		k.section("连接设备", "")
		k.card(func() {
			k.row("本机播放器", "", func() {
				b := k.primaryAction("pair-local-player", "一键连接", nil, w.busy || adminID == "")
				b.Tooltip("生成 5 分钟一次性凭证，客户端预览确认后再合并")
				if b.Clicked() {
					w.connectPlayer(adminID)
				}
			})
			k.row("手机或其他电脑", "", func() {
				w.inviteAction(k, "invite-overview", adminID, "扫码或复制链接")
			})
			if w.status.AdminAddr == webAddr {
				k.row("网页管理", webAddr, func() {
					if k.action("open", "打开网页管理", iconExternal, w.busy, false).Clicked() {
						w.perform(w.adminPageTask(mygo.Shell.OpenExternal))
					}
				})
			} else {
				k.plainRow(rowSpec{label: "网页管理", value: "未开启", desc: "停止服务后设密码开启"}, nil)
			}
		})
	}
	info := func() {
		k.section("服务信息", "")
		k.card(func() {
			k.infoRow("同步地址", column, false, sync...)
			k.infoRow("数据目录", column, false, w.dir)
			if w.freeBytesOK {
				free := formatBytes(int64(w.freeBytes))
				if w.freeBytes < lowDiskSpaceBytes {
					k.warnRow("磁盘可用空间", fmt.Sprintf("剩余 %s（低于 100 MB，请及时清理）", free), nil)
				} else {
					k.infoRow("磁盘可用", column, false, free)
				}
			}
			k.infoRow("最近同步", column, false, lastSync)
			if w.daemonMemOK {
				k.infoRow("后台内存", column, false, "工作集 "+formatBytes(int64(w.daemonWS)), "私有 "+formatBytes(int64(w.daemonPriv)))
			}
			if w.recentErrors > 0 || w.recentWarns > 0 {
				k.warnRow("近期日志提醒", fmt.Sprintf("最近日志中有 %d 条错误、%d 条警告", w.recentErrors, w.recentWarns), func() {
					if k.action("jump-logs", "查看日志", iconTerminal, false, false).Clicked() {
						w.selectPage(pageLogs)
					}
				})
			}
		})
	}
	if two {
		ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Width(column).Shrink(0).Children(connect)
			ui.Column(c).Width(column).Shrink(0).Children(info)
		})
	} else {
		connect()
		info()
	}
	if w.settingsConflict() {
		k.group("启动设置提醒", func() {
			k.warnRow("设置已变化", "启动设置已在其他窗口更改或无法读取。停止服务后可重新核对。", nil)
		})
	}
}
