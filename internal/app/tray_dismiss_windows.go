package app

import (
	"image"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	gdi32                    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi                   = syscall.NewLazyDLL("dwmapi.dll")
	procGetAsyncKeyState     = user32.NewProc("GetAsyncKeyState")
	procGetCursorPos         = user32.NewProc("GetCursorPos")
	procGetWindowRect        = user32.NewProc("GetWindowRect")
	procIsWindow             = user32.NewProc("IsWindow")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetForegroundWnd     = user32.NewProc("GetForegroundWindow")
	procWindowFromPoint      = user32.NewProc("WindowFromPoint")
	procGetAncestor          = user32.NewProc("GetAncestor")
	procGetClassNameW        = user32.NewProc("GetClassNameW")
	procMonitorFromPointTray = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW      = user32.NewProc("GetMonitorInfoW")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection     = gdi32.NewProc("CreateDIBSection")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procBitBlt               = gdi32.NewProc("BitBlt")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procDwmGetWindowAttrTray = dwmapi.NewProc("DwmGetWindowAttribute")
)

type trayPoint struct{ x, y int32 }
type trayRect struct{ left, top, right, bottom int32 }

// mouseHeld reports whether the primary mouse button is down, as in a drag,
// respecting SM_SWAPBUTTON for left-handed mice.
func mouseHeld() bool {
	down, _ := primaryButtonDown()
	return down
}

func cursorPos() trayPoint {
	var pt trayPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt
}

// trayHostAtCursor finds the window of the icon just right-clicked: the
// taskbar (Shell_TrayWnd, Shell_SecondaryTrayWnd), or the overflow of hidden
// icons (TopLevelWindowForOverflowXamlIsland on Windows 11,
// NotifyIconOverflowWindow on 10), which folds as soon as another window is
// activated. overflow is everything not the taskbar itself.
func trayHostAtCursor() (host uintptr, overflow bool) {
	pt := cursorPos()
	w, _, _ := procWindowFromPoint.Call(uintptr(*(*int64)(unsafe.Pointer(&pt))))
	if w == 0 {
		return 0, false
	}
	root, _, _ := procGetAncestor.Call(w, 2) // GA_ROOT
	var buf [64]uint16
	procGetClassNameW.Call(root, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	switch syscall.UTF16ToString(buf[:]) {
	case "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return root, false
	}
	return root, true
}

// hostGone reports whether the overflow the menu opened from has folded:
// hidden, destroyed, or cloaked by DWM, as Windows 11 folds it.
func hostGone(host uintptr) bool {
	if ok, _, _ := procIsWindow.Call(host); ok == 0 {
		return true
	}
	if v, _, _ := procIsWindowVisible.Call(host); v == 0 {
		return true
	}
	var cloaked uint32
	if r, _, _ := procDwmGetWindowAttrTray.Call(host, 14 /* DWMWA_CLOAKED */, uintptr(unsafe.Pointer(&cloaked)), 4); r == 0 && cloaked != 0 {
		return true
	}
	return false
}

// watchTrayPopup closes the tray menu at hwnd as a menu closes: on a press
// outside it, when the foreground leaves it after it had it, and when the
// overflow it opened from (host, 0 for the taskbar) folds. The flyout closes
// itself when deactivated, but Windows does not always activate it, and one
// opened from the overflow is not focusable, so that the overflow stays
// open beside it. done stops the watch; dismiss runs on its goroutine.
func watchTrayPopup(hwnd, host uintptr, done <-chan struct{}, dismiss func()) {
	if hwnd == 0 {
		return
	}
	go func() {
		t := time.NewTicker(40 * time.Millisecond)
		defer t.Stop()
		down := func(vk uintptr) bool {
			r, _, _ := procGetAsyncKeyState.Call(vk)
			return r&0x8000 != 0
		}
		// A button still held from the click that opened the menu is not
		// a press outside it.
		held := down(0x01) || down(0x02) || down(0x04)
		hadForeground := false
		for {
			select {
			case <-done:
				return
			case <-t.C:
			}
			if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
				continue // not shown yet, or hiding
			}
			if host != 0 && hostGone(host) {
				dismiss()
				return
			}
			fg, _, _ := procGetForegroundWnd.Call()
			if fg == hwnd {
				hadForeground = true
			} else if hadForeground {
				dismiss()
				return
			}
			pressed := down(0x01) || down(0x02) || down(0x04)
			if !pressed {
				held = false
				continue
			}
			if held {
				continue
			}
			pt := cursorPos()
			var r trayRect
			if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
				continue
			}
			if pt.x < r.left || pt.x >= r.right || pt.y < r.top || pt.y >= r.bottom {
				dismiss()
				return
			}
			held = true // inside: the menu handles it
		}
	}()
}

// captureBehind returns a capture function invoked once the hidden flyout
// window has been positioned and before Show(), copying only the popup's own
// rectangle from the desktop rather than the whole monitor.
func captureBehind() (crop func(hwnd uintptr) image.Image) {
	return captureWindowBehind
}

const maxTrayCaptureDim = 4096

func captureWindowBehind(hwnd uintptr) image.Image {
	if hwnd == 0 {
		return nil
	}
	var r trayRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return nil
	}
	w, h := r.right-r.left, r.bottom-r.top
	if w <= 0 || h <= 0 || w > maxTrayCaptureDim || h > maxTrayCaptureDim {
		return nil
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil
	}
	defer procReleaseDC.Call(0, screen)
	dc, _, _ := procCreateCompatibleDC.Call(screen)
	if dc == 0 {
		return nil
	}
	defer procDeleteDC.Call(dc)
	var bi struct {
		size                 uint32
		width, height        int32
		planes, bitCount     uint16
		compression, sizeImg uint32
		xppm, yppm           int32
		clrUsed, clrImp      uint32
	}
	bi.size = uint32(unsafe.Sizeof(bi))
	bi.width, bi.height, bi.planes, bi.bitCount = w, -h, 1, 32 // top-down BGRA
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(dc, bmp)
	defer procSelectObject.Call(dc, old)
	// CAPTUREBLT takes layered windows too, as the overflow of hidden icons.
	if ok, _, _ := procBitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.left), uintptr(r.top), 0x00CC0020|0x40000000); ok == 0 {
		return nil
	}
	pix := unsafe.Slice((*byte)(bits), int(w)*int(h)*4)
	out := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < len(pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = pix[i+2], pix[i+1], pix[i], 255
	}
	return out
}
