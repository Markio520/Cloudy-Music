package serverui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/egoist/mygo"
)

func buildServerTrayIcon() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// Coral rounded square matching Cloudy-Music accent.
	bg := color.NRGBA{R: 230, G: 78, B: 68, A: 255}
	fg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	const r = 8.0
	for y := range size {
		for x := range size {
			cx := float64(x) + 0.5
			cy := float64(y) + 0.5
			dx := math.Max(math.Abs(cx-size/2)-(size/2-r), 0)
			dy := math.Max(math.Abs(cy-size/2)-(size/2-r), 0)
			d := math.Hypot(dx, dy)
			if d <= r-0.5 {
				img.SetNRGBA(x, y, bg)
			} else if d < r+0.5 {
				a := uint8(math.Round((r + 0.5 - d) * 255))
				img.SetNRGBA(x, y, color.NRGBA{R: bg.R, G: bg.G, B: bg.B, A: a})
			}
		}
	}
	// Minimalist stacked server bars in white.
	fillRect := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.SetNRGBA(x, y, fg)
			}
		}
	}
	fillRect(8, 9, 24, 13)
	fillRect(8, 15, 24, 19)
	fillRect(8, 21, 24, 25)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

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
				mygo.RunOnMain(func() {
					w.win.Show()
					w.win.Focus()
				})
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
		Icon:    buildServerTrayIcon(),
		ToolTip: "Cloudy Server（关闭窗口不停止服务）",
		Menu:    menu,
	})
	if err != nil {
		w.notice = "无法创建系统托盘图标"
		return
	}
	t.OnClick(func() {
		mygo.RunOnMain(func() {
			w.win.Show()
			w.win.Focus()
		})
	})
	w.tray = t
}
