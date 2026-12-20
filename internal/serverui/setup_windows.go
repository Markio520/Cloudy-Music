package serverui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

const (
	setupOptions = "setup-options"
	setupReview  = "setup-review"
)

func savedSettings(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "manager.json"))
	return err == nil && info.Mode().IsRegular()
}

// Stat an open handle so Windows captures the file identity now. A path
// stat can defer that lookup until SameFile, after the file was replaced.
func setupDatabase(dir string) (os.FileInfo, error) {
	f, err := os.Open(filepath.Join(dir, "server.sqlite"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

// Another manager or a restore may have populated this folder while the
// review was open. Never silently replace that instance's startup settings.
func (w *window) checkSetupTarget() error {
	if _, err := os.Stat(filepath.Join(w.dir, "manager.json")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("启动设置已变化，请重新打开管理窗口后核对")
	}
	file, err := setupDatabase(w.dir)
	if w.libraryFile == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || w.libraryFile == nil || !os.SameFile(file, w.libraryFile) {
		return errors.New("数据目录已变化，请刷新后重新核对")
	}
	return nil
}

func (w *window) setupStep() int {
	if !w.firstRun || w.online || w.migration != nil || w.page != 0 || w.help {
		return 0
	}
	switch w.confirm {
	case setupOptions:
		return 2
	case setupReview:
		return 3
	}
	return 1
}

func (w *window) setupFailure(err error, clearedPassword bool) {
	w.notice = err.Error()
	if w.firstRun && !w.online && w.migration == nil && w.migrationErr == nil {
		w.confirm = setupOptions
		if clearedPassword {
			w.notice += " 网页管理密码已清除，如需启用请重新填写。"
		}
	}
}

func (w *window) checkSetupOptions() bool {
	_, err := w.settings.arguments(w.dir, w.password)
	if err == nil {
		_, err = checkPorts(w.Port, w.password != "")
	}
	if err != nil {
		w.setupFailure(err, false)
		return false
	}
	w.notice, w.diag.local = "", ""
	return true
}

func (w *window) setupView(c *ui.Context) {
	step := w.setupStep()
	heading(c, fmt.Sprintf("首次配置  %d / 3   ·   %s", step, []string{"", "选择数据目录", "设置连接与备份", "核对启动设置"}[step]))
	switch step {
	case 1:
		if w.libraryFile != nil {
			hint(c, "此目录已有私人云数据。启动后将继续使用原有曲库和用户。")
		} else {
			hint(c, "首次启动将在此目录建立管理员空间。建议使用本机专用文件夹。")
		}
		w.directory(c)
		if w.migrationErr != nil {
			hint(c, w.migrationErr.Error())
			return
		}
		hint(c, "默认仅本机可用。完成核对并确认前，服务保持停止。")
		line(c, func() {
			if w.pressed(c, "setup-next", "下一步", true) {
				w.confirm, w.notice = setupOptions, ""
			}
		})
	case 2:
		hint(c, "仅在本机使用可保留默认值。跨设备连接需先配置 HTTPS 反向代理。")
		w.serviceOptions(c)
		line(c, func() {
			if w.pressed(c, "setup-back", "上一步", false) {
				w.confirm, w.notice = "", ""
			}
			label := "检查并继续"
			if w.notice != "" {
				label = "重新检查"
			}
			if w.pressed(c, "setup-check", label, true) && w.checkSetupOptions() {
				w.confirm = setupReview
			}
		})
	case 3:
		hint(c, "数据目录  "+w.dir)
		base, _ := remoteBase(w.Base)
		scope := "仅本机"
		if base != "" {
			scope = "外部入口  " + base
		}
		ui.Text(c, "同步地址  127.0.0.1:"+w.Port+"   ·   "+scope)
		web, backup := "关闭", "关闭"
		if w.password != "" {
			web = "仅本次运行 · " + webAddr
		}
		if w.Daily {
			backup = "每 24 小时"
		}
		ui.Text(c, "网页管理  "+web+"   ·   自动备份  "+backup)
		if base != "" {
			hint(c, "本机端口检查通过。请先在目标设备验证同步，再分享邀请。")
		} else {
			hint(c, "本机端口检查通过。启动后，可在「用户与设备」添加设备。")
		}
		line(c, func() {
			if w.pressed(c, "setup-cancel", "取消", false) {
				w.resetSelection()
			}
			if w.pressed(c, "setup-edit", "返回修改", false) {
				w.confirm = setupOptions
			}
			if w.pressed(c, "setup-start", "确认启动服务", true) && w.checkSetupOptions() {
				w.startService(nil)
			}
		})
	}
}
