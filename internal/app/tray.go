package app

import (
	_ "embed"
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// The app's icon in the menu bar on macOS, as the settings choose
// (appIcons), and always in the notification area on Windows and Linux.
// While it shows, closing the window leaves the music playing there, until
// the listener quits; the icon opens the window again.

// trayTemplate is the app's C, black on transparent for macOS to tint,
// at 2× of the menu bar's 18 points, as icon/main.go draws it.
//
//go:embed tray/tray-template.png
var trayTemplate []byte

// showsTray tells whether the app's icon shows in the menu bar or the
// notification area.
func showsTray(s settings) bool {
	return runtime.GOOS != "darwin" || s.AppIcon != "dock"
}

// activationPolicy is macOS's for the settings: with the icon in the menu
// bar alone ("menubar", 在程序坞中显示 off), no Dock icon, nor Command-Tab
// nor the app's menu, even with a window open; unless the menu bar icon
// could not be made (trayReady), as the Dock is then the only way back in.
func activationPolicy(s settings, trayReady bool) mygo.ActivationPolicy {
	if trayReady && s.AppIcon == "menubar" {
		return mygo.ActivationPolicyAccessory
	}
	return mygo.ActivationPolicyRegular
}

// Describe the actual way back into the app without replacing a saved
// preference when the desktop could not provide a tray this session.
func traySettingsText(platform string, ready bool) (hide, login, close string) {
	if platform == "darwin" {
		if !ready {
			return "隐藏窗口", "登录后不弹出窗口，从程序坞打开", "隐藏后音乐继续播放，可从程序坞打开窗口"
		}
		return "隐藏窗口", "登录后不弹出窗口，从菜单栏图标打开", "隐藏后音乐继续播放，可从菜单栏图标打开窗口"
	}
	if !ready {
		return "隐藏到托盘", "系统托盘暂不可用", "托盘不可用，关闭窗口将退出。已保留你的设置"
	}
	return "隐藏到托盘", "开机自动打开时不弹出窗口，从托盘图标打开", "隐藏到托盘时音乐继续播放，从托盘图标打开"
}

func desktopProgressText(platform string) (surface, desc string) {
	switch platform {
	case "darwin":
		return "程序坞", "在程序坞的 Cloudy 图标上显示播放进度，需要开启「在程序坞（Dock）中显示」"
	case "linux":
		return "启动器", "在 Cloudy 图标上显示播放进度，需要桌面环境支持 Unity 启动器接口"
	default:
		return "任务栏", "在任务栏图标上显示当前歌曲播放到哪里，暂停时显示为黄色"
	}
}

// syncDock shows or hides the Dock icon, as the settings say.
func (a *app) syncDock() {
	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(activationPolicy(a.settings, a.tray != nil))
	}
}

// applyTray adds or removes the icon in the menu bar or notification area,
// as the settings say.
func (a *app) applyTray() {
	if isolatedProfile {
		return
	}
	switch show := showsTray(a.settings); {
	case show && a.tray == nil:
		icon, template := trayIcon(a.thumbDark)
		menu := a.trayMenu()
		if runtime.GOOS == "windows" {
			menu = nil // Right click belongs to the independent native-UI flyout.
		}
		t, err := mygo.NewTray(mygo.TrayOptions{ID: "cloudy-music", Icon: icon, IconIsTemplate: template, ToolTip: playerName(), Menu: menu})
		if err != nil {
			log.Println("tray:", err)
			switch runtime.GOOS {
			case "linux":
				a.toast = "系统托盘不可用，关闭窗口将退出。请检查面板指示器后重新打开 Cloudy"
			case "windows":
				a.toast = "系统托盘不可用，关闭窗口将退出。请重新打开 Cloudy 再试"
			case "darwin":
				a.toast = "菜单栏图标不可用，已保留程序坞图标，可从那里打开 Cloudy"
			}
			return
		}
		// Windows' left click, where the right one opens the menu.
		t.OnClick(func() {
			a.closeTrayPopup()
			a.openMain()
		})
		t.OnAppearanceChange(func() { a.post(a.readTaskbarDark) })
		a.tray = t
		if runtime.GOOS == "windows" {
			t.OnRightClick(a.toggleTrayPopup)
		}
	case !show && a.tray != nil:
		a.closeTrayPopup()
		a.tray.Destroy()
		a.tray = nil
	}
}

// trayMenu is the icon's menu: the window, the player's controls,
// settings, updates, and quitting.
func (a *app) trayMenu() *mygo.Menu {
	run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	// In front, as from the menu bar alone, where the app may not be.
	front := func(fn func()) func() {
		return func() {
			mygo.App.Focus()
			fn()
		}
	}
	name := playerName()
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开" + name, Click: run(a.openMain)},
		mygo.Separator(),
		{Label: "播放/暂停", Click: run(func() { a.pl.TogglePlay() })},
		{Label: "下一首", Click: run(func() { a.pl.Next() })},
		{Label: "上一首", Click: run(func() { a.pl.Prev() })},
		{Label: "喜欢/取消喜欢", Click: run(a.likeCurrent)},
		mygo.Separator(),
		{Label: "桌面歌词 开/关", Click: run(a.toggleDeskLyrics)},
		{Label: "桌面歌词 锁定/解锁", Click: run(a.toggleDeskLock)},
		{Label: "迷你窗口", Click: run(a.showMini)},
		mygo.Separator(),
		{Label: "设置…", Click: run(front(a.openSettings))},
		{Label: "音源管理…", Click: run(front(func() { a.openSettingsAt(settingsAccount) }))},
		mygo.Separator(),
		{Label: "退出" + name, Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
}
