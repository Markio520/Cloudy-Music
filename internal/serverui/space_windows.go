package serverui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

// Preserve quotas with up to 6 decimal places of decimal MB, matching web admin.
func formatQuotaMB(n int64) string {
	if n <= 0 {
		return "0"
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%06d", n/1_000_000, n%1_000_000), "0"), ".")
}

func parseQuotaMB(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	whole, fraction, dot := strings.Cut(s, ".")
	if len(fraction) > 6 || (dot && fraction == "") {
		return 0, false
	}
	mb, err := strconv.ParseUint(whole, 10, 42)
	if err != nil {
		return 0, false
	}
	remainder, err := strconv.ParseUint(fraction+strings.Repeat("0", 6-len(fraction)), 10, 20)
	if err != nil {
		return 0, false
	}
	n := int64(mb)*1_000_000 + int64(remainder)
	return n, n <= maxQuotaBytes
}

// maxQuotaBytes is 104857600 MB (100 TB): far beyond any library, it only
// catches a slip of the keyboard.
const maxQuotaBytes = 104_857_600 * 1_000_000

func (w *window) loadSpace(u cloud.User, notice string) task {
	return func() (func(), error) {
		usage, ok, e := cloud.LocalUserStorage(w.dir, u.ID)
		return func() {
			w.space = u
			w.usage = usage
			w.limit = formatQuotaMB(usage.Limit)
			if notice != "" {
				w.setNotice(notice)
			} else {
				w.notice = ""
			}
		}, managed(ok, e)
	}
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	if n < 1000 {
		return fmt.Sprintf("%d 字节", n)
	}
	if n < 1_000_000 {
		return fmt.Sprintf("%.1f KB", float64(n)/1e3)
	}
	if n < 1_000_000_000 {
		return fmt.Sprintf("%.2f MB", float64(n)/1e6)
	}
	if n < 1_000_000_000_000 {
		return fmt.Sprintf("%.2f GB", float64(n)/1e9)
	}
	return fmt.Sprintf("%.2f TB", float64(n)/1e12)
}

func (w *window) spaceView(k *kit) {
	u := w.space
	displayName := userDisplayName(u)
	limit := "不限"
	if w.usage.Limit > 0 {
		limit = formatBytes(w.usage.Limit)
	}
	ui.Row(k.ctx()).AlignItems(ui.Center).Children(func() {
		if k.toolAction("back", "返回成员详情", iconBack, w.busy).Clicked() {
			w.space = cloud.User{}
			w.notice = ""
			w.confirm = ""
		}
	})
	k.group("个人空间 · "+displayName, func() {
		k.stateRow("当前用量", fmt.Sprintf("已用 %s · 上限 %s", formatBytes(w.usage.Used), limit), nil)
		k.row("存储上限", "单位 MB，0 表示不限；降低上限不会删除已有数据", func() {
			k.input("limit", "存储上限（MB）", "0 表示不限，支持小数", &w.limit, 130, false)
			enter := k.entered
			ui.Text(k.ctx(), "MB").FontSize(13).TextColor(k.p.muted)
			if k.primaryAction("apply", "应用上限", nil, w.busy).Clicked() || enter && !w.busy {
				bytesLimit, ok := parseQuotaMB(w.limit)
				if !ok {
					w.setNotice("请输入 0 到 104857600 MB 之间的容量（最多 6 位小数），0 表示不限")
					return
				}
				w.performSelection(func() (func(), error) {
					if e := managed(cloud.LocalSetUserQuota(w.dir, u.ID, bytesLimit)); e != nil {
						return nil, e
					}
					return w.loadSpace(u, "存储上限已更新")()
				})
			}
		})
	})
	k.group("独立备份", func() {
		k.row("备份个人空间", "仅保存该用户的数据，不含设备授权", func() {
			if k.action("backupSpace", "备份个人空间", nil, w.busy, false).Clicked() {
				w.performSelection(func() (func(), error) {
					path, ok, e := cloud.LocalBackupUser(w.dir, u.ID)
					if e = managed(ok, e); e != nil {
						return nil, e
					}
					invalidateDiskUsageCache(w.dir)
					return w.loadSpace(u, "已校验并保存到数据目录 · "+filepath.Base(path))()
				})
			}
		})
		k.row("数据目录", "打开服务器数据目录查看备份文件", func() {
			w.folder(k, "", "打开数据目录")
		})
	})
	k.foot("恢复时需使用空目录并重新配对。")
}
