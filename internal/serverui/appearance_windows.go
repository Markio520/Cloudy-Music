package serverui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Manager preferences stay separate from server data, network settings and backups.
type appearance struct {
	Theme  int
	Motion int
	Glass  bool
}

func readAppearance(path string) appearance {
	var a appearance
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &a) != nil || a.Theme < 0 || a.Theme > 2 || a.Motion < 0 || a.Motion > 2 {
		return appearance{Motion: 1}
	}
	return a
}
func (a appearance) save(path string) error {
	data, e := json.Marshal(a)
	if e != nil {
		return e
	}
	root := filepath.Dir(path)
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(root, "appearance-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if e = errors.Join(writeErr, tmp.Close()); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), path)
}
func (w *window) nativeTheme() {
	switch w.Theme {
	case 1:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case 2:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}
func (w *window) useGlass(c *ui.Context) bool {
	return w.Glass && !w.opaque && !c.Preferences().HighContrast
}

func (w *window) transition(c *ui.Context, body ui.Element) {
	if w.Motion == 0 || c.Preferences().ReduceMotion {
		return
	}
	enter := ui.Motion{}
	duration := 240 * time.Millisecond
	if w.Motion == 2 {
		enter.Y = 8
		duration = 340 * time.Millisecond
	}
	body.Transition(ui.ElementTransition{Duration: duration, Enter: &enter, Colors: true})
}

func (w *window) navigation(c *ui.Context) {
	t := c.Theme()
	bar := ui.Row(c.Key("tabs")).Height(44).Shrink(0).Padding(4).Radius(999).AlignItems(ui.Stretch)
	if w.useGlass(c) {
		bar.Material(glass.Glass{Tint: t.Background.Alpha(.58), Basis: 44}).Border(.5, t.Border)
	} else {
		bar.Background(t.Surface)
	}
	bar.Children(func() {
		for i, title := range []string{"概览", "用户与设备", "备份", "共享音源", "设置"} {
			b := ui.ButtonBase(c.Key(title)).Label(title).Radius(999).PaddingX(8).MinWidth(0).Grow(1).Center().Disabled(w.busy)
			ink := t.Text
			switch {
			case w.page == i && !w.help:
				b.Background(t.Accent)
				ink = t.AccentText
			case b.Pressed():
				b.Background(t.SurfacePressed)
			case b.Hovered():
				b.Background(t.SurfaceHover)
			}
			if w.Motion > 0 && !c.Preferences().ReduceMotion {
				b.Transition(ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond})
			}
			b.Children(func() { ui.Text(c, title).FontSize(13).TextColor(ink).SingleLine() })
			if b.Clicked() {
				w.page = i
				w.help = false
				w.resetSelection()
			}
		}
	})
}

func (w *window) appearanceView(c *ui.Context) {
	heading(c, "外观")
	before := w.appearance
	for _, item := range []struct {
		label  string
		value  *int
		labels []string
	}{
		{"主题", &w.Theme, []string{"跟随系统", "浅色", "深色"}},
		{"动效", &w.Motion, []string{"关闭", "精简", "完整"}},
	} {
		ui.Row(c.Key(item.label)).Height(48).AlignItems(ui.Center).Children(func() {
			ui.Text(c, item.label).Grow(1)
			seg := ui.SegmentedBase(c.Key("choice"+item.label), item.value, len(item.labels))
			seg.Track.Label(item.label).AlignItems(ui.Stretch).Radius(999).Height(30).Padding(3).Background(c.Theme().Surface).Children(func() {
				for i, name := range item.labels {
					b := seg.Segment(i).Width(80).Radius(999).Label(name)
					if *item.value == i {
						b.Background(c.Theme().Background).Border(.5, c.Theme().Border)
					} else if b.Hovered() {
						b.Background(c.Theme().SurfaceHover)
					}
					b.Children(func() { ui.Text(c, name).FontSize(13).SingleLine() })
				}
			})
		})
	}
	ui.Row(c).Height(48).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "导航栏玻璃效果").Grow(1)
		ui.Switch(c.Key("glass"), &w.Glass).Label("玻璃效果")
	})
	if w.Glass && !w.useGlass(c) {
		hint(c, "系统要求降低透明度或提高对比度，已使用纯色背景。")
	}
	if w.Motion > 0 && c.Preferences().ReduceMotion {
		hint(c, "系统已关闭动画，页面将直接切换。")
	}
	if before != w.appearance {
		if w.win != nil && before.Theme != w.Theme {
			w.nativeTheme()
		}
		if w.appearancePath != "" && w.appearance.save(w.appearancePath) != nil {
			w.notice = "无法保存外观设置，本次窗口仍可使用"
		}
	}
}
