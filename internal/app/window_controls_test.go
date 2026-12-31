package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCustomWindowButtonsOnWindows(t *testing.T) {
	a := newTestApp()

	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()

	_, hasMin := tt.Find("最小化")
	_, hasMax := tt.Find("最大化")
	_, hasClose := tt.Find("关闭窗口")
	want := runtime.GOOS == "windows"
	if hasMin != want || hasMax != want || hasClose != want {
		t.Fatalf("custom window buttons visibility=(%v,%v,%v), want %v", hasMin, hasMax, hasClose, want)
	}

	// Main page F11 full screen must hide custom window buttons.
	a.setNpFull(true)
	tt.Frame()
	if _, ok := tt.Find("关闭窗口"); ok {
		t.Fatal("custom window close button still visible in main page full screen")
	}
	a.setNpFull(false)
	tt.Frame()
	if _, ok := tt.Find("关闭窗口"); ok != want {
		t.Fatalf("custom window close button after leaving full screen=%v, want %v", ok, want)
	}

	// Settings panel / modal dialogs must not block custom window buttons.
	if want {
		a.openSettings()
		tt.Frame()
		for _, label := range []string{"最小化", "最大化", "关闭窗口"} {
			if err := tt.Click(label); err != nil {
				t.Fatalf("window button %q not hittable while settings panel open: %v", label, err)
			}
		}
		a.settingsView.open = false
		tt.Frame()
	}

	// When native titlebar controls occupy the right inset, do not duplicate them.
	tt.SetTitleBar(ui.TitleBar{Height: buttonsHeight, Right: 138})
	tt.Frame()
	if _, ok := tt.Find("关闭窗口"); ok {
		t.Fatal("custom window close button rendered alongside native titlebar controls")
	}
}
