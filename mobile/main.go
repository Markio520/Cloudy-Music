package main

import (
	"context"
	"os"
	"strings"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Markio520/Cloudy-Music/mobile/client"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("Cloudy Music"), app.Size(400, 650))
		run(w)
		os.Exit(0)
	}()
	app.Main()
}

func run(w *app.Window) {
	var ops op.Ops
	th := material.NewTheme()
	list := widget.List{List: layout.List{Axis: layout.Vertical}}
	var library client.Library
	var sync, preview widget.Clickable
	invite := widget.Editor{SingleLine: true, Mask: '•'}
	subscription := widget.Editor{SingleLine: true}
	status := "未配对 · 未安装音源"
	result := make(chan string, 1)
	busy := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := func(work func() (string, error)) {
		busy = true
		status = "正在连接…"
		go func() {
			s, err := work()
			if err != nil {
				s = err.Error()
			}
			result <- s
			w.Invalidate()
		}()
	}
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			select {
			case status = <-result:
				busy = false
			default:
			}
			if !busy && sync.Clicked(gtx) {
				code := strings.TrimSpace(invite.Text())
				invite.SetText("")
				start(func() (string, error) { return library.Refresh(ctx, code) })
			}
			if !busy && preview.Clicked(gtx) {
				url := strings.TrimSpace(subscription.Text())
				start(func() (string, error) { return client.Preview(ctx, url) })
			}
			paint.Fill(gtx.Ops, th.Bg)
			rows := []layout.Widget{
				material.H5(th, "Cloudy Music").Layout,
				material.Body2(th, "私人云 · 配对仅本次有效，留空可刷新").Layout,
				material.Editor(th, &invite, "一次性配对链接").Layout,
				material.Button(th, &sync, "读取收藏").Layout,
				material.Body2(th, "音源包 · 只验签和预览").Layout,
				material.Editor(th, &subscription, "订阅地址").Layout,
				material.Button(th, &preview, "预览权限").Layout,
				material.Body1(th, status).Layout,
			}
			material.List(th, &list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
				if busy {
					gtx = gtx.Disabled()
				}
				return (layout.Inset{Left: 20, Right: 20, Top: 12, Bottom: 12}).Layout(gtx, rows[i])
			})
			e.Frame(gtx.Ops)
		}
	}
}
