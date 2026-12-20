package serverui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	setupOptions = "setup-options"
	setupReview  = "setup-review"
)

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
		return errSettingsChanged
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
	if w.settingsConflict() || !w.firstRun || w.online || w.migration != nil || w.page != 0 || w.help {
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
	} else if w.migration != nil && !w.online {
		w.confirm = ""
	}
	if clearedPassword && !w.online {
		w.notice += " 网页管理密码已清除，如需启用请重新填写。"
	}
}

func (w *window) checkStartOptions() bool {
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

func (w *window) setupView(k *kit) {
	step := w.setupStep()
	title := "首次配置 1 / 2 · 选择保存位置"
	if step == 2 {
		title = "首次配置 2 / 3 · 连接与备份选项"
	}
	if step == 3 {
		title = "首次配置 2 / 2 · 确认设置"
		if w.reviewOptions {
			title = "首次配置 3 / 3 · 确认设置"
		}
	}
	switch step {
	case 1:
		k.group(title, func() {
			w.directory(k)
			if w.migrationErr != nil {
				k.warnRow("检查未通过", w.migrationErr.Error(), nil)
				return
			}
			k.row("每天自动备份", "定期保存所有成员的歌单与收藏", func() {
				k.toggle("daily-setup", "自动备份开关", &w.Daily, w.busy)
			})
			k.row("连接与备份", "可调整端口、备份份数和网页管理密码", func() {
				if k.action("setup-more", "更多选项", nil, w.busy, false).Clicked() {
					w.confirm, w.notice = setupOptions, ""
				}
				if k.action("setup-next", "下一步", nil, w.busy, false).Clicked() && w.checkStartOptions() {
					w.reviewOptions = false
					w.confirm = setupReview
				}
			})
		})
		if w.libraryFile != nil {
			k.foot("检测到已有数据，将沿用原曲库和成员。")
		}
	case 2:
		k.foot(title)
		w.serviceOptions(k)
		k.group("", func() {
			k.row("下一步", "检查端口与参数是否可用", func() {
				if k.action("setup-back", "上一步", nil, w.busy, false).Clicked() {
					w.confirm, w.notice = "", ""
				}
				label := "检查并继续"
				if w.notice != "" {
					label = "重新检查"
				}
				if k.action("setup-check", label, nil, w.busy, false).Clicked() && w.checkStartOptions() {
					w.reviewOptions = true
					w.confirm = setupReview
				}
			})
		})
	case 3:
		base, _ := remoteBase(w.Base)
		scope := "仅本机"
		if base != "" {
			scope = "外部入口 " + base
		}
		web, backup := "关闭", "关闭"
		if w.password != "" {
			web = "仅本次运行 · " + webAddr
		}
		if w.Daily {
			backup = fmt.Sprintf("每 24 小时 · 保留 %d 份", w.backupKeep())
		}
		k.group(title, func() {
			k.stateRow("数据目录", w.dir, nil)
			k.stateRow("同步地址", "127.0.0.1:"+w.Port+" · "+scope, nil)
			k.stateRow("网页管理", web, nil)
			k.stateRow("自动备份", backup, nil)
			k.row("启动服务", "确认以上设置无误后启动", func() {
				if k.action("setup-cancel", "取消", nil, w.busy, false).Clicked() {
					w.resetSelection()
				}
				if k.action("setup-edit", "上一步", nil, w.busy, false).Clicked() {
					w.confirm = ""
					if w.reviewOptions {
						w.confirm = setupOptions
					}
				}
				if k.action("setup-start", "确认启动服务", nil, w.busy, false).Clicked() {
					w.startService(nil)
				}
			})
		})
	}
}
