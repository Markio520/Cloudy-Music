package serverui

import (
	"fmt"
	"strings"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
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
	columns := 4
	if width, _ := c.Size(); width < 760 {
		columns = 2
	}
	ui.Grid(c.Key("stats")).Columns(columns).Gap(10).Margin(14, 0, 0, 0).Children(func() {
		for _, s := range [...]struct{ label, value, tip string }{
			{"成员", fmt.Sprint(len(w.users)), ""},
			{"在线设备", fmt.Sprintf("%d / %d", online, w.status.Devices), "在线 / 已授权"},
			{"数据与备份", formatBytes(w.usageBytes.dataBytes + w.usageBytes.backupBytes), fmt.Sprintf("%d 份备份 · 修订 %d", w.status.Backups, w.status.Revision)},
			{"最近备份", latest, ""},
		} {
			tile := ui.Column(c.Key(s.label)).MinWidth(0).Padding(12, 14).Gap(2).Radius(14).Background(p.cardFill).Border(1, p.cardEdge)
			if s.tip != "" {
				tile.Tooltip(s.tip)
			}
			tile.Children(func() {
				ui.Text(c, s.label).FontSize(12).TextColor(p.muted).SingleLine()
				ui.Text(c, s.value).FontSize(20).FontWeight(700).TextColor(p.text).SingleLine()
			})
		}
	})
}

func (w *window) onlineOverview(k *kit) {
	adminID := w.adminUserID()
	port := w.effectivePort()
	syncScope := "127.0.0.1:" + port + " · 仅本机"
	if base, err := remoteBase(strings.TrimSpace(w.Base)); err == nil && base != "" {
		syncScope = "127.0.0.1:" + port + " · 外部 " + base
	}
	if w.LAN {
		if w.status.LANAddr != "" {
			syncScope = "127.0.0.1:" + port + " · 局域网 " + w.status.LANAddr
		} else {
			syncScope = "127.0.0.1:" + port + " · 局域网无可用地址"
		}
	}
	ver := strings.TrimSpace(w.status.Version)
	if ver == "" {
		ver = cloud.ServerVersion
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
	k.group("服务", func() {
		k.stateRow("私人云正在运行", "v"+ver, func() {
			k.confirm("restart", "重启", w.busy, w.restartService)
			k.confirm("stop", "停止服务", w.busy, func() {
				w.do("服务已停止", func() error { return stop(w.dir) })
			})
		})
		k.stateRow("同步地址", syncScope, nil)
		k.stateRow("数据目录", w.dir, nil)
		if w.freeBytesOK {
			freeText := formatBytes(int64(w.freeBytes))
			if w.freeBytes < lowDiskSpaceBytes {
				k.warnRow("磁盘可用空间", fmt.Sprintf("剩余 %s（低于 100 MB，请及时清理）", freeText), nil)
			} else {
				k.stateRow("磁盘可用空间", freeText, nil)
			}
		}
		k.stateRow("最近同步", lastSync, nil)
		if w.daemonMemOK {
			k.stateRow("后台内存", fmt.Sprintf("工作集 %s · 私有 %s", formatBytes(int64(w.daemonWS)), formatBytes(int64(w.daemonPriv))), nil)
		}
		if w.recentErrors > 0 || w.recentWarns > 0 {
			k.warnRow("近期日志提醒", fmt.Sprintf("最近日志中有 %d 条错误、%d 条警告", w.recentErrors, w.recentWarns), func() {
				if k.action("jump-logs", "查看日志", iconTerminal, false, false).Clicked() {
					w.selectPage(pageLogs)
				}
			})
		}
	})
	k.group("常用操作", func() {
		k.row("本机播放器", "", func() {
			b := k.primaryAction("pair-local-player", "一键连接", nil, w.busy || adminID == "")
			b.Tooltip("生成 5 分钟一次性凭证，客户端预览确认后再合并")
			if b.Clicked() {
				w.connectPlayer(adminID)
			}
		})
		k.row("添加手机或其他电脑", "", func() {
			w.inviteAction(k, "invite-overview", adminID, "扫码或复制链接")
		})
		if w.status.AdminAddr == webAddr {
			k.stateRow("网页管理", webAddr, func() {
				b := k.action("open", "打开网页管理", iconExternal, w.busy, false)
				if b.Clicked() {
					w.perform(w.adminPageTask(mygo.Shell.OpenExternal))
				}
			})
		} else {
			k.plainRow(rowSpec{label: "网页管理", value: "未开启", desc: "停止服务后设置网页管理密码即可开启"}, nil)
		}
	})
	if w.settingsConflict() {
		k.group("启动设置提醒", func() {
			k.warnRow("设置已变化", "启动设置已在其他窗口更改或无法读取。停止服务后可重新核对。", nil)
		})
	}
}
