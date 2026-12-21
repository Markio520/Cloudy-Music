package app

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Alt+Tab and Win+Tab, unlike the taskbar, show the window as itself: a
// cover in its place is drawn no larger than DWM asks for, which there is
// shorter than the windows beside it, and DWM refuses a larger one. Nothing
// tells a window which of them asks, so the cover gives way while a switcher
// is open (switcherOpen says when).

const (
	wineventOutOfContext   = 0x0000
	wineventSkipOwnProcess = 0x0002
)

var (
	procSetWinEventHook   = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent    = user32.NewProc("UnhookWinEvent")
	procWindowTitleLength = user32.NewProc("GetWindowTextLengthW")
	procSwitcherVisible   = user32.NewProc("IsWindowVisible")
	procSwitcherKeyState  = user32.NewProc("GetAsyncKeyState")
	altTabHook            uintptr // the callback, made once
	altTabTarget          *app    // active app receiving hook callbacks on the main thread

	clsIslandUTF16  = utf16.Encode([]rune("XamlExplorerHostIslandWindow"))
	clsClassicUTF16 = utf16.Encode([]rune("MultitaskingViewFrame"))
	clsStagingUTF16 = utf16.Encode([]rune("ForegroundStaging"))
)

// watchAltTab follows Alt+Tab and Win+Tab opening and closing, on the main
// thread, whose message loop the hook's events come through.
func (a *app) watchAltTab() {
	if a.altTabHooks[0] != 0 || a.altTabHooks[1] != 0 || a.altTabHooks[2] != 0 {
		return
	}
	altTabTarget = a
	if altTabHook == 0 {
		altTabHook = syscall.NewCallback(func(hook, event, hwnd, object, child, thread, at uintptr) uintptr {
			app := altTabTarget
			if app == nil || app.quitting || app.win == nil || !app.hasSong() {
				return 0
			}
			if event == eventObjectShow || event == eventObjectHide {
				if event == eventObjectHide && !app.altTab {
					return 0
				}
				// Only whole windows: a show or hide of anything in them
				// comes through too, and often.
				if object != 0 || hwnd == 0 {
					return 0
				}
				if top, _, _ := procGetAncestor.Call(hwnd, 2); top != hwnd {
					return 0
				}
			}
			cls := ""
			var titled, visible, foreground, shortcut bool
			if event != eventSystemSwitchStart && event != eventSystemSwitchEnd {
				cls = switcherWindowClass(hwnd)
				if cls == "XamlExplorerHostIslandWindow" {
					width, _, _ := procWindowTitleLength.Call(hwnd)
					titled = width != 0
					if titled && event == eventSystemForeground {
						shown, _, _ := procSwitcherVisible.Call(hwnd)
						visible = shown != 0
					}
				}
				if event == eventObjectShow && (titled || cls == "MultitaskingViewFrame") {
					fore, _, _ := procGetForegroundWnd.Call()
					foreground = fore == hwnd
				}
				if event == eventSystemForeground && (cls == "ForegroundStaging" || titled && !visible) {
					shortcut = switcherModifierHeld()
				}
			}
			open := switcherOpen(app.altTab, uint32(event), cls, titled, foreground, visible, shortcut)
			if open != app.altTab {
				app.altTab = open
				app.syncThumbs()
			}
			return 0
		})
	}
	const flags = wineventOutOfContext | wineventSkipOwnProcess
	a.altTabHooks[0], _, _ = procSetWinEventHook.Call(eventSystemForeground, eventSystemForeground, 0, altTabHook, 0, 0, flags)
	a.altTabHooks[1], _, _ = procSetWinEventHook.Call(eventSystemSwitchStart, eventSystemSwitchEnd, 0, altTabHook, 0, 0, flags)
	a.altTabHooks[2], _, _ = procSetWinEventHook.Call(eventObjectShow, eventObjectHide, 0, altTabHook, 0, 0, flags)
}

// unwatchAltTab removes the three global WinEvent hooks installed by watchAltTab.
func (a *app) unwatchAltTab() {
	for i, h := range a.altTabHooks {
		if h != 0 {
			procUnhookWinEvent.Call(h)
			a.altTabHooks[i] = 0
		}
	}
	if altTabTarget == a {
		altTabTarget = nil
	}
}

func switcherModifierHeld() bool {
	for _, vk := range [...]uintptr{0x12, 0x5b, 0x5c} { // Alt, left Windows, right Windows
		if state, _, _ := procSwitcherKeyState.Call(vk); state&0x8000 != 0 {
			return true
		}
	}
	return false
}

func equalUTF16(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// switcherWindowClass identifies the few task-switcher window classes directly
// from a stack UTF-16 buffer without heap allocations.
func switcherWindowClass(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [64]uint16
	n, _, _ := syscall.SyscallN(procGetClassNameW.Addr(), hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return ""
	}
	got := buf[:n]
	switch {
	case equalUTF16(got, clsIslandUTF16):
		return "XamlExplorerHostIslandWindow"
	case equalUTF16(got, clsClassicUTF16):
		return "MultitaskingViewFrame"
	case equalUTF16(got, clsStagingUTF16):
		return "ForegroundStaging"
	}
	return ""
}
