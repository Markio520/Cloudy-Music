package serverui

import (
	_ "embed"

	"github.com/egoist/mygo"
)

// trayIcon is the application icon (resources/icon.png) scaled down, so that
// the tray, the program and the web sign-in page show the same mark.
//
//go:embed tray.png
var trayIcon []byte

func (w *window) syncTray() {
	if w.win == nil {
		return
	}
	if !w.MinimizeToTray {
		if w.tray != nil {
			w.tray.Destroy()
			w.tray = nil
		}
		return
	}
	if w.tray != nil {
		return
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "显示 Cloudy Server",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.RunOnMain(w.showMain)
			},
		},
		mygo.Separator(),
		{
			Label: "退出管理窗口（不停止服务）",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.RunOnMain(func() {
					w.quitting = true
					w.win.Close()
				})
			},
		},
	})
	t, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "cloudy-server",
		Icon:    trayIcon,
		ToolTip: "Cloudy Server（关闭窗口不停止服务）",
		Menu:    menu,
	})
	if err != nil {
		w.setNotice("无法创建系统托盘图标")
		return
	}
	t.OnClick(func() {
		mygo.RunOnMain(w.showMain)
	})
	w.tray = t
}
