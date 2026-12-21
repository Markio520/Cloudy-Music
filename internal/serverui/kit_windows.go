package serverui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type palette struct {
	dark     bool
	bg       ui.Color
	sidebar  ui.Color
	pane     ui.Color
	text     ui.Color
	muted    ui.Color
	faint    ui.Color
	hairline ui.Color
	hover    ui.Color
	press    ui.Color
	accent   ui.Color
	onAccent ui.Color
	cardFill ui.Color
	cardEdge ui.Color
}

var (
	white       = ui.Hex("#ffffff")
	warnColor   = ui.Hex("#e0a84e")
	dangerColor = ui.Hex("#e5484d")
	okColor     = ui.Hex("#30a46c")
)

func paletteFor(dark bool) palette {
	if dark {
		return palette{
			dark:     true,
			bg:       ui.Hex("#141416"),
			sidebar:  ui.Hex("#1c1c1f"),
			pane:     ui.Hex("#232327"),
			text:     ui.Hex("#f5f5f7"),
			muted:    ui.RGBA(235, 235, 245, 0.56),
			faint:    ui.RGBA(235, 235, 245, 0.59),
			hairline: ui.RGBA(255, 255, 255, 0.07),
			hover:    ui.RGBA(255, 255, 255, 0.06),
			press:    ui.RGBA(255, 255, 255, 0.1),
			accent:   ui.Oklch(0.66, 0.2, 22),
			onAccent: white,
			cardFill: white.Alpha(0.05),
			cardEdge: white.Alpha(0.09),
		}
	}
	return palette{
		bg:       ui.Hex("#ffffff"),
		sidebar:  ui.Hex("#f4f4f6"),
		pane:     ui.Hex("#f6f6f8"),
		text:     ui.Hex("#1d1d1f"),
		muted:    ui.RGBA(60, 60, 67, 0.62),
		faint:    ui.RGBA(60, 60, 67, 0.68),
		hairline: ui.RGBA(0, 0, 0, 0.07),
		hover:    ui.RGBA(0, 0, 0, 0.04),
		press:    ui.RGBA(0, 0, 0, 0.08),
		accent:   ui.Oklch(0.6, 0.21, 24),
		onAccent: white,
		cardFill: white.Alpha(0.85),
		cardEdge: ui.RGBA(0, 0, 0, 0.07),
	}
}

func strokeIcon(inner string) *ui.SVG {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
	s, err := ui.ParseSVG([]byte(svg))
	if err != nil {
		panic(err)
	}
	return s
}

var (
	iconHome     = strokeIcon(`<path d="M12 3 4 9v11a1 1 0 0 0 1 1h4v-6h6v6h4a1 1 0 0 0 1-1V9z"/>`)
	iconUsers    = strokeIcon(`<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/>`)
	iconBell     = strokeIcon(`<path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/>`)
	iconArchive  = strokeIcon(`<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	iconWave     = strokeIcon(`<path d="M2 10v3"/><path d="M6 6v11"/><path d="M10 3v18"/><path d="M14 8v7"/><path d="M18 5v13"/><path d="M22 10v3"/>`)
	iconTerminal = strokeIcon(`<path d="m4 17 6-6-6-6"/><path d="M12 19h8"/>`)
	iconSliders  = strokeIcon(`<line x1="4" x2="4" y1="21" y2="14"/><line x1="4" x2="4" y1="10" y2="3"/><line x1="12" x2="12" y1="21" y2="12"/><line x1="12" x2="12" y1="8" y2="3"/><line x1="20" x2="20" y1="21" y2="16"/><line x1="20" x2="20" y1="12" y2="3"/><line x1="2" x2="6" y1="14" y2="14"/><line x1="10" x2="14" y1="8" y2="8"/><line x1="18" x2="22" y1="16" y2="16"/>`)
	iconBook     = strokeIcon(`<path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"/>`)
	iconRefresh  = strokeIcon(`<path d="M21 12a9 9 0 1 1-2.64-6.36L21 8"/><path d="M21 3v5h-5"/>`)
	iconClose    = strokeIcon(`<path d="m6 6 12 12M6 18 18 6"/>`)
	iconCheck    = strokeIcon(`<path d="m5 12 4 4 10-10"/>`)
	iconDown     = strokeIcon(`<path d="m6 9 6 6 6-6"/>`)
	iconPlus     = strokeIcon(`<path d="M12 5v14"/><path d="M5 12h14"/>`)
	iconWarn     = strokeIcon(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4.5M12 17.5h.01"/>`)
	iconCopy     = strokeIcon(`<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	iconBack     = strokeIcon(`<path d="m15 18-6-6 6-6"/>`)
	iconCloud    = strokeIcon(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	iconExternal = strokeIcon(`<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>`)
)

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

type navItem struct {
	label string
	gap   bool
	icon  *ui.SVG
}

var navItems = [...]navItem{
	{"概览", false, iconHome},
	{"设备与成员", false, iconUsers},
	{"审批请求", false, iconBell},
	{"备份", false, iconArchive},
	{"共享音源", false, iconWave},
	{"日志与诊断", false, iconTerminal},
	{"设置", true, iconSliders},
	{"外网与部署", true, iconBook},
}

const (
	pageOverview = iota
	pagePeople
	pageApprovals
	pageBackup
	pageShare
	pageLogs
	pageSettings
	pageHelp
)

type kit struct {
	w       *window
	context func() *ui.Context
	p       palette
	rows    int
}

func (w *window) newKit(c *ui.Context, p palette) *kit {
	return &kit{w: w, context: func() *ui.Context { return c }, p: p}
}

func (k *kit) ctx() *ui.Context {
	return k.context()
}

func (k *kit) release() {
	k.context = nil
}

func (k *kit) button(c *ui.Context) ui.Element {
	b := ui.ButtonBase(c).Cursor(ui.CursorPointer)
	if !k.noMotion() {
		y := b.AnimateTo("press-offset", b2f(b.Pressed()), ui.Animation{Duration: 100 * time.Millisecond})
		if y > 0 {
			b.Translate(0, y)
		}
	}
	return b
}

func (k *kit) tint(b ui.Element, key string, color ui.Color) ui.Color {
	if k.noMotion() {
		return color
	}
	return b.AnimateColor(key, color, ui.Animation{Duration: 140 * time.Millisecond})
}

func (k *kit) heading(title string) {
	if strings.TrimSpace(title) == "" {
		return
	}
	ui.Text(k.ctx(), title).FontSize(15).FontWeight(600).TextColor(k.p.text).Margin(20, 0, 0, 4)
}

func (k *kit) group(title string, rows func()) {
	c := k.ctx()
	top := float32(24)
	if title == "" {
		ui.Box(c).Height(10)
	} else {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(k.p.text).Margin(top, 0, 9, 4)
	}
	k.card(rows)
}

func (k *kit) card(rows func()) {
	prev := k.rows
	k.rows = 0
	ui.Column(k.ctx()).Background(k.p.cardFill).Radius(14).Children(rows)
	k.rows = prev
}

func (k *kit) foot(text string) {
	k.footColor(text, k.p.muted)
}

func (k *kit) footWarn(text string) {
	k.footColor(text, warnColor)
}

func (k *kit) footColor(text string, col ui.Color) {
	if strings.TrimSpace(text) == "" {
		return
	}
	ui.Text(k.ctx(), text).FontSize(12).TextColor(col).LineHeight(1.45).Margin(8, 16, 0, 16)
}

type rowSpec struct {
	label, desc string
	value       string
	warn        bool
	detail      bool
	sub         bool
}

func (k *kit) row(label, tip string, control func()) {
	k.plainRow(rowSpec{label: label, desc: tip}, control)
}

func (k *kit) stateRow(label, value string, control func()) {
	k.plainRow(rowSpec{label: label, value: value}, control)
}

func (k *kit) detailRow(label, desc string, control func()) {
	k.plainRow(rowSpec{label: label, desc: desc, detail: true}, control)
}

func (k *kit) warnRow(label, desc string, control func()) {
	k.plainRow(rowSpec{label: label, desc: desc, warn: true, detail: true}, control)
}

func (k *kit) subRow(label, desc string, control func()) {
	k.plainRow(rowSpec{label: label, desc: desc, sub: true}, control)
}

func (k *kit) plainRow(r rowSpec, control func()) {
	c := k.ctx()
	first := k.rows == 0
	k.rows++
	line := k.p.hairline.Alpha(0.9)
	said := r.desc != ""
	inset, height := float32(16), float32(50)
	if r.sub {
		inset, height = 36, 44
	}
	ui.Row(c).Padding(6, 12, 6, inset).Gap(16).AlignItems(ui.Center).MinHeight(height).
		Draw(func(pt *ui.Painter, b ui.Rect) {
			if !first {
				pt.Fill(ui.Rect{X: b.X + inset, Y: b.Y, W: b.W - inset - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(88).Gap(3).Children(func() {
				label := ui.Text(c, r.label).FontSize(14).TextColor(k.p.text).Shrink(1).MinWidth(0)
				if r.sub {
					label.TextColor(k.p.muted)
				}
				if said {
					col := k.p.muted
					if r.warn {
						col = warnColor
					}
					ui.Text(c, r.desc).FontSize(12).TextColor(col).LineHeight(1.4)
				}
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				if r.value != "" {
					ui.Text(c, r.value).FontSize(14).TextColor(k.p.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Tooltip(r.value)
				}
				if control != nil {
					control()
				}
			})
		})
}

func (k *kit) disclosure(key, label string, open *bool, content func()) {
	c := k.ctx()
	first := k.rows == 0
	k.rows++
	b := k.button(c.Key(key)).Label(label).Role(ui.RoleDisclosure).Expanded(*open).
		Height(50).PaddingX(16).Gap(12).AlignItems(ui.Center)
	if b.Clicked() {
		*open = !*open
	}
	bg := ui.Transparent
	if b.Hovered() {
		bg = k.p.hover
	}
	bg = k.tint(b, "hover", bg)
	p := k.p
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		if !first {
			pt.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, p.hairline, 0)
		}
		if bg.A > 0 {
			pt.Fill(ui.Rect{X: r.X + 6, Y: r.Y + 3, W: r.W - 12, H: r.H - 6}, bg, 10)
		}
	}).Children(func() {
		title := ui.Text(c, label).FontSize(14).Grow(1).TextColor(k.p.text)
		if *open {
			title.FontWeight(600)
		}
		angle := -90 * (1 - b2f(*open))
		if !k.noMotion() {
			angle = b.AnimateTo("turn", angle, ui.Animation{Duration: 140 * time.Millisecond})
		}
		ui.Icon(c, iconDown).Size(15, 15).TextColor(k.p.muted).Rotate(angle)
	})
	if *open {
		section := ui.Column(c.Key(key+"-content")).Margin(0, 0, 12, 20)
		if !k.noMotion() {
			section.Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Enter: &ui.Motion{Y: -5}})
		}
		section.Children(content)
	}
}

func (k *kit) block(fn func()) {
	k.rows++
	fn()
}

// action renders the native borderless accent text action (or muted-to-red danger action).
func (k *kit) action(key, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	return k.actionColor(key, label, icon, k.p.accent, disabled, danger)
}

// primaryAction renders an accent-filled compact button matching primary CTA keys.
func (k *kit) primaryAction(key, label string, icon *ui.SVG, disabled bool) ui.Element {
	c := k.ctx()
	b := k.button(c.Key(key)).Height(32).PaddingX(14).Gap(5).Radius(8).AlignItems(ui.Center).Shrink(0).
		Label(label).Disabled(disabled)
	hot := b.Hovered() && !disabled
	bg, fg := k.p.accent, k.p.onAccent
	if hot {
		bg = bg.Mix(k.p.text, .12)
	}
	fg = k.tint(b, "fg", fg)
	b.Background(k.tint(b, "bg", bg)).TextColor(fg)
	if disabled {
		b.Opacity(0.4)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(600).SingleLine().TextColor(fg)
	})
	return b
}

func (k *kit) actionColor(key, label string, icon *ui.SVG, accent ui.Color, disabled, danger bool) ui.Element {
	c := k.ctx()
	b := k.button(c.Key(key)).Height(32).PaddingX(8).Gap(5).Radius(8).AlignItems(ui.Center).Shrink(0).
		Label(label).Disabled(disabled)
	hot := b.Hovered() && !disabled
	bg, fg := ui.Transparent, accent
	if danger {
		fg = dangerColor.Mix(k.p.text, .16)
		if hot {
			fg = dangerColor
		}
	}
	if hot {
		bg = k.p.hover
	}
	switch key {
	case "start", "setup-start", "setup-next", "setup-check", "backup", "save-backup", "pair-local-player", "create-pack":
		bg, fg = k.p.accent, k.p.onAccent
		if hot {
			bg = bg.Mix(k.p.text, .12)
		}
		b.PaddingX(14)
	}
	fg = k.tint(b, "fg", fg)
	b.Background(k.tint(b, "bg", bg)).TextColor(fg)
	if disabled {
		b.Opacity(0.4)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine().TextColor(fg)
	})
	return b
}

func (k *kit) confirm(key, label string, disabled bool, run func()) {
	asking := k.w.confirm == key
	words := label
	if asking {
		words = "确认" + label
		b := k.actionColor(key, words, nil, dangerColor, disabled, false)
		if b.Clicked() {
			k.w.confirm = ""
			run()
		}
		if k.action(key+"-cancel", "取消", nil, false, false).Clicked() {
			k.w.confirm = ""
		}
		return
	}
	if k.action(key, words, nil, disabled, true).Clicked() {
		k.w.confirm = key
	}
}

func (k *kit) noMotion() bool {
	return k.w.Motion == 0 || k.ctx().Preferences().ReduceMotion
}

func (k *kit) toggle(key, label string, on *bool, disabled bool) bool {
	sw := ui.SwitchBase(k.ctx().Key(key), on).Cursor(ui.CursorPointer).Size(44, 26).Radius(13).Shrink(0).Label(label).Disabled(disabled)
	var pos, stretch float32
	if k.noMotion() {
		pos = sw.Jump("knob", b2f(*on))
	} else {
		pos = sw.AnimateTo("knob", b2f(*on), ui.Snappy)
		held := float32(0)
		if sw.Pressed() {
			held = 1
		}
		stretch = float32(6) * max(0, sw.AnimateTo("held", held, ui.Animation{Duration: 90 * time.Millisecond}))
	}
	off := ui.RGBA(120, 120, 128, 0.3)
	if k.p.dark {
		off = ui.RGBA(120, 120, 128, 0.42)
	}
	hover := float32(0)
	if !k.noMotion() {
		hover = sw.AnimateTo("hover", b2f(sw.Hovered() && !disabled), ui.Animation{Duration: 140 * time.Millisecond})
	}
	sw.Background(off.Mix(k.p.accent, min(max(pos, 0), 1)).Mix(k.p.text, hover*0.08))
	if disabled {
		sw.Opacity(0.45)
	}
	sw.Draw(func(pt *ui.Painter, r ui.Rect) {
		const in = float32(2)
		d := r.H - 2*in
		knob := ui.Rect{X: r.X + in + pos*(r.W-r.H-stretch), Y: r.Y + in, W: d + stretch, H: d}
		pt.Shadow(knob, d/2, 0, 1.5, 4, 0, ui.RGBA(0, 0, 0, 0.28))
		pt.Fill(knob, white, d/2)
	})
	return sw.Changed()
}

func (k *kit) pick(key, name string, selected *int, labels ...string) bool {
	c := k.ctx()
	const height, inset = float32(30), float32(3)
	width := float32(0)
	for _, s := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: 13})
		width = max(width, w+26)
	}
	track, capsule := ui.RGBA(0, 0, 0, 0.055), white
	if k.p.dark {
		track, capsule = white.Alpha(0.07), white.Alpha(0.17)
	}
	before := *selected
	parts := ui.SegmentedBase(c.Key(key), selected, len(labels))
	parts.Track.Label(name).Height(height).Padding(inset).Radius(999).Background(track).AlignItems(ui.Stretch)
	var at float32
	if k.noMotion() {
		at = parts.Track.Jump("at", float32(*selected))
	} else {
		at = parts.Track.AnimateTo("at", float32(*selected), ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.06}})
	}
	p := k.p
	parts.Track.Draw(func(pt *ui.Painter, r ui.Rect) {
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !p.dark {
			pt.Shadow(pill, pill.H/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.08))
		}
		pt.Fill(pill, capsule, pill.H/2)
	}).Children(func() {
		for i, lbl := range labels {
			b := parts.Segment(i).Cursor(ui.CursorPointer).Width(width).Radius(999).Label(lbl).Center().FocusRing(false)
			col := k.p.muted
			weight := 400
			if *selected == i {
				col = k.p.text
				weight = 500
			}
			if b.Hovered() {
				col = k.p.text
			}
			col = k.tint(b, "label", col)
			b.Children(func() {
				ui.Text(c, lbl).FontSize(13).FontWeight(weight).TextColor(col).SingleLine()
			})
		}
	})
	return *selected != before
}

func (k *kit) input(key, label, placeholder string, val *string, width float32, password bool) bool {
	c := k.ctx()
	box := ui.Row(c.Key(key)).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(k.p.hover)
	if width > 0 {
		box.Width(width).Shrink(0)
	} else {
		box.Grow(1).MinWidth(0)
	}
	changed := false
	box.Children(func() {
		in := ui.TextInputBase(c.Key("in"), val).Grow(1).MinWidth(0).FontSize(13).
			Label(label).Placeholder(placeholder).Disabled(k.w.busy)
		if password {
			in.Password()
		}
		edge := ui.Transparent
		if in.Focused() {
			edge = k.p.accent.Alpha(0.65)
		} else if box.Hovered() {
			edge = k.p.hairline
		}
		box.Border(1, k.tint(box, "edge", edge))
		changed = in.Changed()
	})
	return changed
}

func (k *kit) codeBlock(key, content string) {
	c := k.ctx()
	ui.Box(c.Key(key)).Padding(12, 16).Radius(10).Background(k.p.hover).Children(func() {
		ui.Text(c, content).Selectable().Font("Cascadia Mono, Consolas, monospace").FontSize(12).TextColor(k.p.text).LineHeight(1.5)
	})
}

func (k *kit) addRow(key, label string, run func()) {
	c := k.ctx()
	first := k.rows == 0
	k.rows++
	line := k.p.hairline.Alpha(0.9)
	b := k.button(c.Key(key)).Padding(4, 12, 4, 16).Gap(8).MinHeight(50).
		AlignItems(ui.Center).Justify(ui.Start).Label(label).Disabled(k.w.busy)
	bg := ui.Transparent
	if b.Hovered() && !k.w.busy {
		bg = k.p.hover
	}
	bg = k.tint(b, "hover", bg)
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		if bg.A > 0 {
			pt.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, bg, 8)
		}
		if !first {
			pt.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, line, 0)
		}
	}).TextColor(k.p.accent).Children(func() {
		ui.Icon(c, iconPlus).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(14).FontWeight(500)
	})
	if b.Clicked() {
		run()
	}
}

// Keep page IDs stable while grouping the two navigation layouts identically.
var navigationOrder = [...]int{pageOverview, pagePeople, pageApprovals, pageShare, pageBackup, pageHelp, pageLogs, pageSettings}

func (k *kit) stepper(key string, val *int, minVal, maxVal int, unlimited *bool, disabled bool) bool {
	c := k.ctx()
	changed := false
	isUnlim := unlimited != nil && *unlimited
	ui.Row(c.Key(key)).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		decDisabled := disabled || (!isUnlim && *val <= minVal)
		dec := k.button(c.Key("dec")).Size(28, 28).Radius(7).Center().Label("减少设备上限").Disabled(decDisabled)
		decBg := k.p.hover
		if dec.Hovered() && !decDisabled {
			decBg = k.p.press
		}
		dec.Background(k.tint(dec, "bg", decBg)).Border(1, k.p.hairline)
		if decDisabled {
			dec.Opacity(0.4)
		}
		dec.Children(func() {
			ui.Text(c, "－").FontSize(14).FontWeight(600).TextColor(k.p.text).SingleLine()
		})
		if dec.Clicked() && !decDisabled {
			if isUnlim {
				*unlimited = false
				if *val < minVal {
					*val = minVal
				} else if *val > maxVal {
					*val = maxVal
				}
			} else if *val > minVal {
				*val--
			}
			changed = true
		}

		display := fmt.Sprintf("%d 台", *val)
		if unlimited != nil && *unlimited {
			display = "不限"
		}
		ui.Box(c).MinWidth(46).Center().Children(func() {
			ui.Text(c, display).FontSize(13.5).FontWeight(600).TextColor(k.p.text).SingleLine()
		})

		incDisabled := disabled || (!isUnlim && *val >= maxVal)
		inc := k.button(c.Key("inc")).Size(28, 28).Radius(7).Center().Label("增加设备上限").Disabled(incDisabled)
		incBg := k.p.hover
		if inc.Hovered() && !incDisabled {
			incBg = k.p.press
		}
		inc.Background(k.tint(inc, "bg", incBg)).Border(1, k.p.hairline)
		if incDisabled {
			inc.Opacity(0.4)
		}
		inc.Children(func() {
			ui.Text(c, "＋").FontSize(14).FontWeight(600).TextColor(k.p.text).SingleLine()
		})
		if inc.Clicked() && !incDisabled {
			if isUnlim {
				*unlimited = false
				if *val < minVal {
					*val = minVal
				} else if *val > maxVal {
					*val = maxVal
				}
			} else if *val < maxVal {
				*val++
			}
			changed = true
		}

		if unlimited != nil {
			ui.Text(c, "不限").FontSize(12.5).TextColor(k.p.muted).SingleLine().Margin(0, 2, 0, 6)
			if k.toggle(key+"-unlimited", "不限设备数量", unlimited, disabled) {
				changed = true
			}
		}
	})
	return changed
}

func (k *kit) memberRow(id, name string, admin bool, summary string, warnSummary bool, run func()) {
	c := k.ctx()
	first := k.rows == 0
	k.rows++
	b := k.button(c.Key("member-"+id)).Label(name).Disabled(k.w.busy).
		MinHeight(50).Padding(4, 16).Gap(10).AlignItems(ui.Center)
	bg := ui.Transparent
	if b.Hovered() && !k.w.busy {
		bg = k.p.hover
	}
	b.Background(k.tint(b, "row", bg)).Radius(10)
	p := k.p
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		if !first {
			pt.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, p.hairline, 0)
		}
	}).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, name).Shrink(1).MinWidth(0).SingleLine().Tooltip(name).FontSize(14).FontWeight(500).TextColor(k.p.text)
			if admin {
				ui.Box(c).Padding(2, 8).Radius(999).Shrink(0).Background(k.p.accent.Alpha(0.14)).Children(func() {
					ui.Text(c, "管理员").FontSize(11.5).FontWeight(600).TextColor(k.p.accent).SingleLine()
				})
			}
		})
		sumCol := k.p.muted
		if warnSummary {
			sumCol = warnColor
		}
		ui.Text(c, summary).SingleLine().Shrink(0).FontSize(13).TextColor(sumCol)
		ui.Icon(c, iconNext).Size(14, 14).TextColor(k.p.muted)
	})
	if b.Clicked() {
		run()
	}
}

var iconNext = strokeIcon(`<path d="m9 18 6-6-6-6"/>`)
