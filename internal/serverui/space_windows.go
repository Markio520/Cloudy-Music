package serverui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func (w *window) loadSpace(u cloud.User, notice string) task {
	return func() (func(), error) {
		usage, ok, e := cloud.LocalUserStorage(w.dir, u.ID)
		return func() {
			w.space = u
			w.usage = usage
			w.limit = ""
			if usage.Limit%1_000_000 == 0 {
				w.limit = strconv.FormatInt(usage.Limit/1_000_000, 10)
			}
			w.notice = notice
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
	return fmt.Sprintf("%.2f GB", float64(n)/1e9)
}

func (w *window) spaceView(k *kit) {
	u := w.space
	limit := "不限"
	if w.usage.Limit > 0 {
		limit = formatBytes(w.usage.Limit)
	}
	k.group("个人空间 · "+u.Name, func() {
		k.row("返回成员详情", u.Name, func() {
			if k.action("back", "返回用户", iconBack, w.busy, false).Clicked() {
				w.space = cloud.User{}
				w.notice = ""
				w.confirm = ""
			}
		})
		k.stateRow("当前用量", fmt.Sprintf("已用 %s · 上限 %s", formatBytes(w.usage.Used), limit), nil)
		k.row("新上限", "0 表示不限；降低上限不会删除已有数据", func() {
			k.input("limit", "新上限（MB）", "非负整数", &w.limit, 120, false)
			ui.Text(k.ctx(), "MB").FontSize(13).TextColor(k.p.muted)
			if k.action("apply", "应用上限", nil, w.busy, false).Clicked() {
				mb, e := strconv.ParseUint(strings.TrimSpace(w.limit), 10, 42)
				if e != nil {
					w.notice = "请输入非负整数容量，0 表示不限"
					return
				}
				w.performSelection(func() (func(), error) {
					if e := managed(cloud.LocalSetUserQuota(w.dir, u.ID, int64(mb)*1_000_000)); e != nil {
						return nil, e
					}
					return w.loadSpace(u, "已更新同步容量")()
				})
			}
		})
	})
	k.group("独立备份", func() {
		k.row("备份个人空间", "仅保存该用户的数据，不含设备授权", func() {
			k.confirm("backupSpace", "备份个人空间", w.busy, func() {
				w.performSelection(func() (func(), error) {
					path, ok, e := cloud.LocalBackupUser(w.dir, u.ID)
					if e = managed(ok, e); e != nil {
						return nil, e
					}
					return w.loadSpace(u, "已校验并保存到数据目录 · "+filepath.Base(path))()
				})
			})
		})
		k.row("数据目录", "打开服务器数据目录查看备份文件", func() {
			w.folder(k, "", "打开数据目录")
		})
	})
	k.foot("恢复时需使用空目录并重新配对。")
}
