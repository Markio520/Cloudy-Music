package app

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo"
)

// The update check and the install, which tests swap: they need a build
// with updates, and the network.
var (
	checkUpdate   = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.Check(ctx) }
	installUpdate = func(up *mygo.Update, progress func(got, total int64)) error {
		return installWatched(updateStall, progress, func(ctx context.Context, progress func(got, total int64)) error {
			return installWithServer(ctx, up, progress)
		})
	}
	relaunchApp = mygo.App.Relaunch
)

// updateStall is how long the update may go without a byte.
const updateStall = 2 * time.Minute

// installWatched runs install and cancels it once its download has not moved
// for stall, so that it can be tried again. What follows the download,
// unpacking and replacing, reports no progress and is never interrupted.
func installWatched(stall time.Duration, progress func(got, total int64), install func(context.Context, func(got, total int64)) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watch := time.AfterFunc(stall, cancel)
	defer watch.Stop()
	return install(ctx, func(got, total int64) {
		if got < total {
			watch.Reset(stall)
		} else {
			watch.Stop()
		}
		progress(got, total)
	})
}

// updateState is what the update pane shows: the check under way, the update
// it found, and the download of it.
type updateState struct {
	open        bool
	checking    bool
	auto        bool // the check is the app's own, not the listener's
	checked     bool // a check finished
	up          *mygo.Update
	err         string
	downloading bool
	got, total  int64
	ready       bool // installed, waiting for the restart
}

// checkForUpdates checks for updates as the listener asked, and shows what
// it finds in the update pane.
func (a *app) checkForUpdates() {
	a.startCheck(false)
}

// startCheck checks for updates: auto for the app's own check, which tells
// the listener only when there is one, else for the listener, who sees the
// pane from the start.
func (a *app) startCheck(auto bool) {
	u := &a.update
	// Installed, the update waits for the restart: checking again would
	// find it once more, as this is still the version before, and installing
	// it again fails, its files in use. The pane says to restart.
	if u.checking || u.downloading || u.ready {
		if !auto {
			// The listener asking while the app's own check runs takes it
			// over: what it finds is offered, not installed unasked (#129).
			if u.checking {
				u.auto = false
			}
			u.open = true
			a.redraw()
		}
		return
	}
	*u = updateState{open: u.open, checking: true, auto: auto}
	if !auto {
		u.open = true
		a.redraw()
	}
	check := checkUpdate
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := check(ctx)
		a.post(func() {
			a.checkedUpdates(up, err)
		})
	}()
}

// checkedUpdates applies what a check found, or why it failed.
func (a *app) checkedUpdates(up *mygo.Update, err error) {
	u := &a.update
	u.checking, u.checked = false, true
	if u.auto && !a.settings.UpdateChecks {
		u.up, u.err = nil, ""
		return
	}
	if err == nil {
		a.settings.UpdateChecked = time.Now().Unix()
		a.settings.save()
	}
	switch {
	case err != nil:
		u.up, u.err = nil, updateError(err)
	case up == nil:
		u.up, u.err = nil, ""
	default:
		u.up, u.err = up, ""
	}
	switch {
	case u.up != nil && a.settings.UpdateInstall && u.auto:
		// The app's own check installs in the background, for the next
		// launch: nothing to ask. One the listener asked for offers the
		// update, for them to choose to install it now or not.
		a.installUpdate()
	case u.up != nil:
		u.open = true
	default:
		if u.auto {
			u.open = false
		}
	}
	a.redraw()
}

const serverUpdateBusy = "请等服务端打开或导出完成后再重试。"

// installUpdate downloads the update found, and installs it.
func (a *app) installUpdate() {
	u := &a.update
	if u.up == nil || u.up.Older || u.downloading || u.ready {
		return
	}
	// The save dialog opens before the export acquires its file locks.
	// Gate both manual and automatic installs on the same UI-thread flag.
	if a.exportingServer {
		u.err = serverUpdateBusy
		if !u.open {
			a.say("update", "已暂停更新，"+serverUpdateBusy)
		}
		a.redraw()
		return
	}
	u.downloading, u.err, u.got, u.total = true, "", 0, 0
	up := u.up

	a.redraw()
	install := installUpdate
	go func() {
		err := install(up, func(got, total int64) {
			a.post(func() {
				a.update.got, a.update.total = got, total
				a.redraw()
			})
		})
		a.post(func() {
			u := &a.update
			u.downloading = false
			if err != nil {
				u.err = "更新包下载、签名校验或安装失败，请重试。"
				if errors.Is(err, errServerUpdate) {
					u.err = errServerUpdate.Error()
				}
			} else {
				u.ready = true
				// Said at the first launch of it.
				a.settings.UpdateNotes = &updateNotes{Version: up.Version, Notes: up.Notes}
				a.settings.save()
				if !u.open {
					a.toast = "新版本已装好，下次打开软件时生效"
				}
			}
			a.redraw()
		})
	}()
}

// updateError says why a check failed, in the listener's words.
func updateError(err error) string {
	if errors.Is(err, mygo.ErrUpdatesDisabled) {
		return "当前版本未配置更新服务，或安装目录不可写。"
	}
	return "检查更新失败，请检查网络连接后重试。"
}

// Re-read the preferences on the UI thread, including changes made since startup.
func (a *app) scheduleUpdateCheck(delay time.Duration) {
	time.AfterFunc(delay, func() {
		a.post(func() {
			if a.settings.UpdateChecks && time.Since(time.Unix(a.settings.UpdateChecked, 0)) >= 20*time.Hour {
				a.startCheck(true)
			}
			a.scheduleUpdateCheck(24 * time.Hour)
		})
	})
}
