package serverui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func isDirectorySetupError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errDirPreflight) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "数据目录") ||
		strings.Contains(msg, "写入权限") ||
		strings.Contains(msg, "锁定启动设置") ||
		strings.Contains(msg, "安装目录以外")
}

func (w *window) setupFailure(err error, clearedPassword bool) {
	msg := err.Error()
	if clearedPassword && !w.online {
		msg += " 网页管理密码已清除，如需启用请重新填写。"
	}
	w.fail(msg)
	if w.firstRun && !w.online && w.migration == nil && w.migrationErr == nil {
		if isDirectorySetupError(err) {
			w.confirm = ""
		} else {
			w.confirm = setupOptions
		}
		w.setupErr = msg
	} else if w.migration != nil && !w.online {
		w.confirm = ""
	}
}

func (w *window) checkStartOptions() bool {
	w.Port = strings.TrimSpace(w.Port)
	w.Base = strings.TrimSpace(w.Base)
	w.TrustedProxies = strings.TrimSpace(w.TrustedProxies)
	_, err := w.settings.arguments(w.dir, w.password)
	if err == nil {
		_, err = checkPorts(w.Port, w.password != "")
	}
	if err != nil {
		w.setupFailure(err, false)
		return false
	}
	w.notice, w.setupErr, w.diag.local = "", "", ""
	w.diag.localErr = false
	return true
}

func (w *window) setupView(k *kit) {
	step := w.setupStep()
	title := "首次配置 · 选择保存位置"
	if step == 2 {
		title = "首次配置 · 连接与备份选项（可选）"
	}
	if step == 3 {
		title = "首次配置 · 确认并启动"
	}
	switch step {
	case 1:
		k.group(title, func() {
			w.directory(k)
			if w.migrationErr != nil {
				k.warnRow("检查未通过", w.migrationErr.Error(), nil)
				return
			}
			if w.setupErr != "" {
				k.warnRow("检查未通过", w.setupErr, nil)
			}
			if w.freeBytesOK && w.freeBytes < lowDiskSpaceBytes {
				k.warnRow("磁盘空间不足", fmt.Sprintf("数据目录所在磁盘可用空间不足 100 MB（剩余 %s），建议预留空间或更换目录。", formatBytes(int64(w.freeBytes))), nil)
			}
			k.row("每天自动备份", "定期保存所有成员的歌单与收藏", func() {
				k.toggle("daily-setup", "自动备份开关", &w.Daily, w.busy)
			})
			k.row("连接与备份", "可调整端口、备份份数和网页管理密码", func() {
				if k.action("setup-more", "更多选项", nil, w.busy, false).Clicked() {
					w.confirm, w.notice, w.setupErr = setupOptions, "", ""
				}
				if k.primaryAction("setup-next", "下一步", nil, w.busy).Clicked() {
					freeBytes, dirErr := checkDirectoryWritableAndSpace(w.dir)
					if dirErr != nil {
						w.setupFailure(dirErr, false)
					} else {
						w.freeBytes, w.freeBytesOK = freeBytes, true
						if w.checkStartOptions() {
							if freeBytes < lowDiskSpaceBytes {
								w.setNotice(fmt.Sprintf("注意：数据目录所在磁盘可用空间不足 100 MB（剩余 %s），建议预留空间或更换目录。", formatBytes(int64(freeBytes))))
							}
							w.reviewOptions = false
							w.confirm = setupReview
						}
					}
				}
			})
		})
		if w.libraryFile != nil {
			k.foot("检测到已有数据，将沿用原曲库和成员。")
		}
	case 2:
		k.heading(title)
		w.serviceOptions(k)
		k.group("", func() {
			if w.setupErr != "" {
				k.warnRow("检查未通过", w.setupErr, nil)
			}
			k.row("下一步", "检查端口与参数是否可用", func() {
				if k.action("setup-back", "上一步", nil, w.busy, false).Clicked() {
					w.confirm, w.notice, w.setupErr = "", "", ""
				}
				label := "检查并继续"
				if w.setupErr != "" || w.notice != "" {
					label = "重新检查"
				}
				if k.primaryAction("setup-check", label, nil, w.busy).Clicked() {
					freeBytes, dirErr := checkDirectoryWritableAndSpace(w.dir)
					if dirErr != nil {
						w.setupFailure(dirErr, false)
					} else {
						w.freeBytes, w.freeBytesOK = freeBytes, true
						if w.checkStartOptions() {
							if freeBytes < lowDiskSpaceBytes {
								w.setNotice(fmt.Sprintf("注意：数据目录所在磁盘可用空间不足 100 MB（剩余 %s），建议预留空间或更换目录。", formatBytes(int64(freeBytes))))
							}
							w.reviewOptions = true
							w.confirm = setupReview
						}
					}
				}
			})
		})
	case 3:
		base, _ := remoteBase(strings.TrimSpace(w.Base))
		scope := "仅本机"
		if base != "" {
			scope = "外部入口 " + base
		}
		backup := "关闭"
		if w.Daily {
			backup = fmt.Sprintf("每 24 小时 · 保留 %d 份", w.backupKeep())
		}
		k.group(title, func() {
			k.stateRow("数据目录", w.dir, nil)
			k.stateRow("同步地址", "127.0.0.1:"+w.effectivePort()+" · "+scope, nil)
			if proxies := strings.TrimSpace(w.TrustedProxies); proxies != "" {
				k.stateRow("可信代理", proxies, nil)
			}
			if w.password != "" {
				k.plainRow(rowSpec{label: "网页管理", value: "仅本次运行 · " + webAddr, desc: "网页管理密码仅本次运行有效，重启服务后需重新填写"}, nil)
			} else {
				k.stateRow("网页管理", "关闭", nil)
			}
			k.stateRow("自动备份", backup, nil)
			k.row("启动服务", "确认无误后启动；「暂不启动」会保留已选目录并清除临时网页管理密码", func() {
				if k.action("setup-cancel", "暂不启动", nil, w.busy, false).Clicked() {
					w.resetSelection()
				}
				if k.action("setup-edit", "上一步", nil, w.busy, false).Clicked() {
					w.confirm = ""
					if w.reviewOptions {
						w.confirm = setupOptions
					}
				}
				if k.primaryAction("setup-start", "确认启动服务", nil, w.busy).Clicked() {
					w.startService(nil)
				}
			})
		})
		k.foot("已选目录与端口、备份草稿均保存在当前向导中；网页管理密码仅本次运行有效，重启后需重新填写。")
	}
}
