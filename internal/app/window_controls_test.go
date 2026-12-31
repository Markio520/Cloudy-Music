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

	// When native titlebar controls occupy the right inset, do not duplicate them.
	tt.SetTitleBar(ui.TitleBar{Height: buttonsHeight, Right: 138})
	tt.Frame()
	if _, ok := tt.Find("关闭窗口"); ok {
		t.Fatal("custom window close button rendered alongside native titlebar controls")
	}
}
