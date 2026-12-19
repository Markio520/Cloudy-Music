package serverui

import (
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"strconv"
	"strings"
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
	if n < 10000 {
		return fmt.Sprintf("%d 字节", n)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/1e6)
}
func (w *window) spaceView(c *ui.Context) {
	u := w.space
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		if w.pressed(c, "back", "返回用户", false) {
			w.space = cloud.User{}
			w.notice = ""
			w.confirm = ""
		}
		ui.Text(c, u.Name).Grow(1).MinWidth(0).SingleLine().Bold().Tooltip(u.Name)
	})
	heading(c, "同步容量")
	limit := "不限"
	if w.usage.Limit > 0 {
		limit = formatBytes(w.usage.Limit)
	}
	hint(c, fmt.Sprintf("已用 %s   ·   上限 %s。按同步内容与操作标识计量。", formatBytes(w.usage.Used), limit))
	line(c, func() {
		ui.Text(c, "新上限")
		ui.TextInput(c.Key("limit"), &w.limit).Width(130).Placeholder("非负整数")
		ui.Text(c, "MB")
		if w.pressed(c, "apply", "应用上限", true) {
			mb, e := strconv.ParseUint(strings.TrimSpace(w.limit), 10, 42)
			if e != nil {
				w.notice = "请输入非负整数容量，0 表示不限"
				return
			}
			w.perform(func() (func(), error) {
				if e := managed(cloud.LocalSetUserQuota(w.dir, u.ID, int64(mb)*1_000_000)); e != nil {
					return nil, e
				}
				return w.loadSpace(u, "已更新同步容量")()
			})
		}
	})
	hint(c, "0 表示不限。降低上限不会删除已有数据，超过上限后无法新增数据。")
	heading(c, "独立备份")
	hint(c, "仅保存该用户的数据，不含设备授权。请妥善保存备份文件，恢复时使用空目录并重新配对。")
	line(c, func() {
		if w.confirmed(c, "backupSpace", "备份个人空间") {
			w.perform(func() (func(), error) {
				path, ok, e := cloud.LocalBackupUser(w.dir, u.ID)
				if e = managed(ok, e); e != nil {
					return nil, e
				}
				return w.loadSpace(u, "已校验并保存到数据目录 · "+filepath.Base(path))()
			})
		}
		w.folder(c, "", "打开数据目录")
	})
}
