package serverui

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type palette struct {
	dark       bool
	bg         ui.Color
	sidebar    ui.Color
	pane       ui.Color
	surface    ui.Color
	toastEdge  ui.Color
	text       ui.Color
	muted      ui.Color
	faint      ui.Color
	hairline   ui.Color
	hover      ui.Color
	press      ui.Color
	disabledBg ui.Color
	disabledFg ui.Color
	accent     ui.Color
	accentInk  ui.Color // text on the accent's own tints
	accentFill ui.Color // behind onAccent text
	onAccent   ui.Color
	danger     ui.Color
	dangerFill ui.Color // behind white text
	warn       ui.Color
	ok         ui.Color
	cardFill   ui.Color
	cardEdge   ui.Color
}

var white = ui.Hex("#ffffff")

func paletteFor(dark bool) palette {
	if dark {
		return palette{
			dark:       true,
			bg:         ui.Hex("#141416"),
			sidebar:    ui.Hex("#1c1c1f"),
			pane:       ui.Hex("#232327"),
			surface:    ui.Hex("#2c2c32"),
			toastEdge:  ui.RGBA(255, 255, 255, 0.14),
			text:       ui.Hex("#f5f5f7"),
			muted:      ui.RGBA(235, 235, 245, 0.56),
			faint:      ui.RGBA(235, 235, 245, 0.38),
			hairline:   ui.RGBA(255, 255, 255, 0.08),
			hover:      ui.RGBA(255, 255, 255, 0.06),
			press:      ui.RGBA(255, 255, 255, 0.11),
			disabledBg: ui.RGBA(255, 255, 255, 0.13),
			disabledFg: ui.RGBA(235, 235, 245, 0.56),
			accent:     ui.Oklch(0.66, 0.2, 22),
			accentInk:  ui.Oklch(0.76, 0.14, 22),
			accentFill: ui.Oklch(0.57, 0.2, 22),
			onAccent:   white,
			danger:     ui.Hex("#ff9095"),
			dangerFill: ui.Hex("#c8353c"),
			warn:       ui.Hex("#f5a623"),
			ok:         ui.Hex("#34c77b"),
			cardFill:   white.Alpha(0.05),
			cardEdge:   white.Alpha(0.09),
		}
	}
	return palette{
		bg:         ui.Hex("#ffffff"),
		sidebar:    ui.Hex("#f4f4f6"),
		pane:       ui.Hex("#f6f6f8"),
		surface:    ui.Hex("#ffffff"),
		toastEdge:  ui.RGBA(0, 0, 0, 0.12),
		text:       ui.Hex("#1d1d1f"),
		muted:      ui.RGBA(60, 60, 67, 0.76),
		faint:      ui.RGBA(60, 60, 67, 0.42),
		hairline:   ui.RGBA(0, 0, 0, 0.08),
		hover:      ui.RGBA(0, 0, 0, 0.04),
		press:      ui.RGBA(0, 0, 0, 0.08),
		disabledBg: ui.RGBA(0, 0, 0, 0.06),
		disabledFg: ui.RGBA(60, 60, 67, 0.42),
		accent:     ui.Oklch(0.54, 0.21, 24),
		accentInk:  ui.Oklch(0.47, 0.18, 24),
		accentFill: ui.Oklch(0.54, 0.21, 24),
		onAccent:   white,
		danger:     ui.Hex("#b8252c"),
		dangerFill: ui.Hex("#c22d35"),
		warn:       ui.Hex("#985800"),
		ok:         ui.Hex("#19794a"),
		cardFill:   white.Alpha(0.88),
		cardEdge:   ui.RGBA(0, 0, 0, 0.08),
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
	iconPause    = strokeIcon(`<path d="M9 5v14M15 5v14"/>`)
	iconTrash    = strokeIcon(`<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5"/>`)
	iconEdit     = strokeIcon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/>`)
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
	{"成员", false, iconUsers},
	{"审批", false, iconBell},
	{"备份", false, iconArchive},
	{"音源", false, iconWave},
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
	entered bool // Enter was pressed in the last text field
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
	ui.Text(k.ctx(), title).FontSize(18).FontWeight(700).TextColor(k.p.text).Margin(20, 0, 4, 4)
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
	ui.Column(k.ctx()).Background(k.p.cardFill).Border(0.5, k.p.cardEdge).Radius(14).Children(rows)
	k.rows = prev
}

func (k *kit) foot(text string) {
	k.footColor(text, k.p.muted)
}

func (k *kit) footWarn(text string) {
	k.footColor(text, k.p.warn)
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
	ok          bool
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

func (k *kit) okRow(label, desc string, control func()) {
	k.plainRow(rowSpec{label: label, desc: desc, ok: true, detail: true}, control)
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
	// A narrow window gives a long value the line under its label.
	value, under := r.value, ""
	if width, _ := c.Size(); width < 600 && utf8.RuneCountInString(value) > 24 {
		value, under = "", value
	}
	ui.Row(c).Padding(10, 16, 10, inset).Gap(18).AlignItems(ui.Center).MinHeight(height).
		Draw(func(pt *ui.Painter, b ui.Rect) {
			if !first {
				pt.Fill(ui.Rect{X: b.X + inset, Y: b.Y, W: b.W - inset - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(80).Gap(3).Children(func() {
				label := ui.Text(c, r.label).FontSize(14).FontWeight(500).TextColor(k.p.text).Shrink(1).MinWidth(0)
				if r.sub {
					label.TextColor(k.p.muted)
				}
				if said {
					col := k.p.muted
					if r.warn {
						col = k.p.warn
					} else if r.ok {
						col = k.p.ok
					}
					ui.Text(c, r.desc).FontSize(12).TextColor(col).LineHeight(1.45)
				}
				if under != "" {
					ui.Text(c, under).FontSize(13).TextColor(k.p.muted).SingleLine().Tooltip(under)
				}
			})
			// Only the value gives way; the controls keep their size and place.
			if value != "" {
				text := ui.Text(c, value).FontSize(14).TextColor(k.p.muted).SingleLine().Shrink(20).MinWidth(0).Tooltip(value)
				if control == nil {
					text.Margin(0, 6, 0, 0)
				}
			}
			if control != nil {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(control)
			}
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
			pt.Fill(ui.Rect{X: r.X + 6, Y: r.Y + 3, W: r.W - 12, H: r.H - 6}, bg, 8)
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

type pillStyle struct {
	bg, hoverBg ui.Color
	border      ui.Color
	fg, hoverFg ui.Color
	padX        float32
	weight      int
	ghost       bool
}

func (k *kit) pill(key, label string, icon *ui.SVG, disabled bool, st pillStyle) ui.Element {
	c := k.ctx()
	b := k.button(c.Key(key)).Height(32).PaddingX(st.padX).Gap(5).Radius(999).AlignItems(ui.Center).Shrink(0).
		Label(label).Disabled(disabled)
	if disabled {
		b.Cursor(ui.CursorDefault)
	}
	hot := b.Hovered() && !disabled
	bg, fg, edge := st.bg, st.fg, st.border
	if disabled {
		if st.ghost {
			bg, fg, edge = ui.Transparent, k.p.disabledFg, ui.Transparent
		} else {
			bg, fg, edge = k.p.disabledBg, k.p.disabledFg, k.p.hairline
		}
	} else if hot {
		bg, fg = st.hoverBg, st.hoverFg
	}
	fg = k.tint(b, "fg", fg)
	b.Background(k.tint(b, "bg", bg)).TextColor(fg)
	if edge.A > 0 {
		b.Border(0.5, edge)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(st.weight).SingleLine().TextColor(fg)
	})
	return b
}

// action renders a neutral secondary capsule, or a soft danger capsule when danger is true.
func (k *kit) action(key, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	if danger {
		return k.softDangerAction(key, label, icon, disabled)
	}
	return k.pill(key, label, icon, disabled, pillStyle{
		bg:      k.p.hover,
		hoverBg: k.p.press,
		border:  k.p.hairline,
		fg:      k.p.text,
		hoverFg: k.p.text,
		padX:    12,
		weight:  400,
	})
}

// toolAction renders a borderless neutral header/navigation action (e.g. refresh, back).
func (k *kit) toolAction(key, label string, icon *ui.SVG, disabled bool) ui.Element {
	return k.pill(key, label, icon, disabled, pillStyle{
		bg:      ui.Transparent,
		hoverBg: k.p.hover,
		border:  ui.Transparent,
		fg:      k.p.muted,
		hoverFg: k.p.text,
		padX:    10,
		weight:  400,
		ghost:   true,
	})
}

// primaryAction renders a solid accent primary CTA capsule.
func (k *kit) primaryAction(key, label string, icon *ui.SVG, disabled bool) ui.Element {
	return k.pill(key, label, icon, disabled, pillStyle{
		bg:      k.p.accentFill,
		hoverBg: k.p.accentFill.Mix(ui.Hex("#000000"), 0.12),
		fg:      k.p.onAccent,
		hoverFg: k.p.onAccent,
		padX:    14,
		weight:  600,
	})
}

// softDangerAction renders a soft-tinted destructive trigger capsule.
func (k *kit) softDangerAction(key, label string, icon *ui.SVG, disabled bool) ui.Element {
	return k.pill(key, label, icon, disabled, pillStyle{
		bg:      k.p.dangerFill.Alpha(0.10),
		hoverBg: k.p.dangerFill.Alpha(0.16),
		border:  k.p.dangerFill.Alpha(0.28),
		fg:      k.p.danger,
		hoverFg: k.p.danger,
		padX:    12,
		weight:  600,
	})
}

// solidDangerAction renders a high-emphasis solid red confirmation capsule.
func (k *kit) solidDangerAction(key, label string, icon *ui.SVG, disabled bool) ui.Element {
	return k.pill(key, label, icon, disabled, pillStyle{
		bg:      k.p.dangerFill,
		hoverBg: k.p.dangerFill.Mix(ui.Hex("#000000"), 0.12),
		fg:      white,
		hoverFg: white,
		padX:    12,
		weight:  600,
	})
}

// confirm asks in place: cancel on the left, the confirmation on the right.
func (k *kit) confirm(key, label string, disabled bool, run func()) {
	if k.w.confirm == key {
		if k.action(key+"-cancel", "取消", nil, false, false).AutoFocus().Clicked() {
			k.w.confirm = ""
		}
		// A button of its own: a second Enter must not confirm what the first asked.
		if k.solidDangerAction(key+"-confirm", "确认"+label, nil, disabled).Clicked() {
			k.w.confirm = ""
			run()
		}
		return
	}
	if k.softDangerAction(key, label, nil, disabled).Clicked() {
		k.w.confirm = key
	}
}

func (k *kit) noMotion() bool {
	return k.w.Motion == 0 || k.ctx().Preferences().ReduceMotion
}

func (k *kit) toggle(key, label string, on *bool, disabled bool) bool {
	sw := ui.SwitchBase(k.ctx().Key(key), on).Cursor(ui.CursorPointer).Size(44, 26).Radius(999).Shrink(0).Label(label).Disabled(disabled)
	if disabled {
		sw.Cursor(ui.CursorDefault)
	}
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

func (k *kit) pick(key, name string, selected *int, disabled bool, labels ...string) bool {
	c := k.ctx()
	height, inset := float32(30), float32(3)
	width := float32(0)
	for _, s := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: 13})
		width = max(width, w+26)
	}
	if key == "settings-tab" {
		width = max(width, (k.w.contentWidth(c)-2*inset)/float32(len(labels)))
		height = 36
	}
	track, capsule := ui.RGBA(0, 0, 0, 0.055), white
	if k.p.dark {
		track, capsule = white.Alpha(0.07), white.Alpha(0.17)
	}
	if disabled {
		track = k.p.disabledBg
		if k.p.dark {
			capsule = white.Alpha(0.10)
		} else {
			capsule = white.Alpha(0.75)
		}
	}
	before := *selected
	parts := ui.SegmentedBase(c.Key(key), selected, len(labels))
	parts.Track.Label(name).Height(height).Padding(inset).Radius(999).Background(track).AlignItems(ui.Stretch).Disabled(disabled)
	var at float32
	if k.noMotion() {
		at = parts.Track.Jump("at", float32(*selected))
	} else {
		at = parts.Track.AnimateTo("at", float32(*selected), ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.06}})
	}
	p := k.p
	parts.Track.Draw(func(pt *ui.Painter, r ui.Rect) {
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !p.dark && !disabled {
			pt.Shadow(pill, pill.H/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.08))
		}
		pt.Fill(pill, capsule, pill.H/2)
	}).Children(func() {
		for i, lbl := range labels {
			cursor := ui.CursorPointer
			if disabled {
				cursor = ui.CursorDefault
			}
			b := parts.Segment(i).Cursor(cursor).Width(width).Radius(999).Label(lbl).Center().FocusRing(false).Disabled(disabled)
			col := k.p.muted
			weight := 400
			if *selected == i {
				col = k.p.text
				weight = 600
			}
			if disabled {
				col = k.p.disabledFg
			} else if b.Hovered() {
				col = k.p.text
			}
			col = k.tint(b, "label", col)
			b.Children(func() {
				ui.Text(c, lbl).FontSize(13).FontWeight(weight).TextColor(col).SingleLine()
			})
		}
	})
	if disabled {
		*selected = before
		return false
	}
	return *selected != before
}

func (k *kit) input(key, label, placeholder string, val *string, width float32, password bool) bool {
	c := k.ctx()
	box := ui.Row(c.Key(key)).Height(34).PaddingX(12).Radius(9).AlignItems(ui.Center).Background(k.p.hover)
	if key == "invite-name" || key == "confirm-nickname" || key == "rename-device-name" {
		box.Height(42).Radius(11)
	}
	if width > 0 {
		box.MaxWidth(width).Width(width).Shrink(1).MinWidth(min(width, 120))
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
		edge := k.p.hairline
		if in.Focused() {
			edge = k.p.text.Alpha(0.85)
		} else if box.Hovered() {
			edge = k.p.text.Alpha(0.20)
		}
		box.Border(1, k.tint(box, "edge", edge))
		changed = in.Changed()
		k.entered = in.Submitted()
	})
	return changed
}

func (k *kit) codeBlock(key, content string) {
	c := k.ctx()
	ui.Box(c.Key(key)).Padding(12, 16).Radius(8).Background(k.p.hover).Children(func() {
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
	if k.w.busy {
		b.Cursor(ui.CursorDefault)
	}
	bg := ui.Transparent
	if b.Hovered() && !k.w.busy {
		bg = k.p.hover
	}
	bg = k.tint(b, "hover", bg)
	fg := k.p.accentInk
	if k.w.busy {
		fg = k.p.disabledFg
	}
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		if bg.A > 0 {
			pt.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, bg, 8)
		}
		if !first {
			pt.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, line, 0)
		}
	}).TextColor(fg).Children(func() {
		ui.Icon(c, iconPlus).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(14).FontWeight(600)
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
	k.entered = false
	isUnlim := unlimited != nil && *unlimited
	ui.Row(c.Key(key)).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		decDisabled := disabled || *val <= minVal
		if isUnlim {
			// Without a limit there is no number to set.
			k.unlimitedToggle(key, unlimited, disabled, &changed)
			return
		}
		dec := k.button(c.Key("dec")).Size(28, 28).Radius(8).Center().Label("减少设备上限").Disabled(decDisabled)
		decBg, decFg := k.p.hover, k.p.text
		if decDisabled {
			dec.Cursor(ui.CursorDefault)
			decBg, decFg = k.p.disabledBg, k.p.disabledFg
		} else if dec.Hovered() {
			decBg = k.p.press
		}
		dec.Background(k.tint(dec, "bg", decBg)).Border(0.5, k.p.hairline)
		dec.Children(func() {
			ui.Text(c, "－").FontSize(14).FontWeight(600).TextColor(decFg).SingleLine()
		})
		if dec.Clicked() && !decDisabled {
			*val--
			k.w.stepKey, changed = "", true
		}

		if k.stepValue(key, val, minVal, maxVal, disabled) {
			changed = true
		}

		incDisabled := disabled || *val >= maxVal
		inc := k.button(c.Key("inc")).Size(28, 28).Radius(8).Center().Label("增加设备上限").Disabled(incDisabled)
		incBg, incFg := k.p.hover, k.p.text
		if incDisabled {
			inc.Cursor(ui.CursorDefault)
			incBg, incFg = k.p.disabledBg, k.p.disabledFg
		} else if inc.Hovered() {
			incBg = k.p.press
		}
		inc.Background(k.tint(inc, "bg", incBg)).Border(0.5, k.p.hairline)
		inc.Children(func() {
			ui.Text(c, "＋").FontSize(14).FontWeight(600).TextColor(incFg).SingleLine()
		})
		if inc.Clicked() && !incDisabled {
			*val++
			k.w.stepKey, changed = "", true
		}
		k.unlimitedToggle(key, unlimited, disabled, &changed)
	})
	return changed
}

func (k *kit) unlimitedToggle(key string, unlimited *bool, disabled bool, changed *bool) {
	if unlimited == nil {
		return
	}
	c := k.ctx()
	ui.Text(c, "不限").FontSize(12.5).TextColor(k.p.muted).SingleLine().Margin(0, 2, 0, 6)
	if k.toggle(key+"-unlimited", "不限设备数量", unlimited, disabled) {
		*changed = true
	}
}

// stepValue is the number between the two buttons, open to typing. What is
// typed stays as it is while the field has the focus and counts once in range.
func (k *kit) stepValue(key string, val *int, minVal, maxVal int, disabled bool) bool {
	c, w := k.ctx(), k.w
	text := strconv.Itoa(*val)
	if w.stepKey == key {
		text = w.stepText
	}
	changed := false
	box := ui.Row(c.Key("value")).Height(28).PaddingX(5).Gap(2).Radius(8).AlignItems(ui.Center).Shrink(0)
	box.Children(func() {
		in := ui.TextInputBase(c.Key("in"), &text).Width(32).TextAlign(ui.End).FontSize(13.5).Label("设备上限").Disabled(disabled)
		if in.Changed() {
			w.stepKey, w.stepText = key, text
			if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && n >= minVal && n <= maxVal && n != *val {
				*val, changed = n, true
			}
		} else if !in.Focused() && w.stepKey == key {
			w.stepKey = ""
		}
		k.entered = in.Submitted()
		edge := k.p.hairline
		if in.Focused() {
			edge = k.p.text.Alpha(0.85)
		}
		box.Border(1, edge)
		ui.Text(c, "台").FontSize(13.5).TextColor(k.p.text).SingleLine()
	})
	return changed
}

// iconButton is a borderless round button naming itself to assistive technology.
func (k *kit) iconButton(key, label string, icon *ui.SVG, disabled bool) ui.Element {
	c := k.ctx()
	b := k.button(c.Key(key)).Size(34, 34).Shrink(0).Radius(999).Center().Label(label).Disabled(disabled).Tooltip(label)
	ink, bg := k.p.muted, ui.Transparent
	if disabled {
		b.Cursor(ui.CursorDefault)
		ink = k.p.disabledFg
	} else if b.Hovered() {
		ink, bg = k.p.text, k.p.hover
	}
	b.Background(k.tint(b, "bg", bg)).Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(ink)
	})
	return b
}

func (k *kit) menuItem(key, label string, icon *ui.SVG, ink ui.Color) bool {
	c := k.ctx()
	b := k.button(c.Key(key)).Height(36).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = k.p.hover
	}
	b.Background(bg).Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(ink)
		ui.Text(c, label).FontSize(13.5).TextColor(ink).SingleLine()
	})
	return b.Clicked()
}

func (k *kit) badge(label string, ink, fill ui.Color) {
	c := k.ctx()
	ui.Box(c).Padding(2, 8).Radius(999).Shrink(0).Background(fill).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(ink).SingleLine()
	})
}

// section titles a block of the detail column, with a count or total at its end.
func (k *kit) section(title, side string) {
	c := k.ctx()
	ui.Row(c).AlignItems(ui.End).Margin(22, 2, 9, 2).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(k.p.text).Grow(1)
		if side != "" {
			ui.Text(c, side).FontSize(12.5).TextColor(k.p.muted).SingleLine()
		}
	})
}

// infoRow is a label with a value that may take a second line. Each value is
// one line of its own; long ones lose their middle so that the end stays.
func (k *kit) infoRow(label string, width float32, warn bool, values ...string) {
	c, p := k.ctx(), k.p
	first := k.rows == 0
	k.rows++
	ui.Row(c).Padding(10, 16).Gap(12).AlignItems(ui.Center).MinHeight(46).Draw(func(pt *ui.Painter, r ui.Rect) {
		if !first {
			pt.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, p.hairline, 0)
		}
	}).Children(func() {
		name := ui.Text(c, label).FontSize(14).FontWeight(500).TextColor(p.text).SingleLine().Shrink(0)
		if warn {
			name.TextColor(p.warn)
		}
		space, _ := c.MeasureText(0, ui.Span{Text: label, Size: 14})
		space = max(80, width-space-44)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.End).Children(func() {
			for _, v := range values {
				text := ui.Text(c, middleEllipsis(c, v, 13, space)).FontSize(13).TextColor(p.muted).SingleLine().MaxWidth(space).Tooltip(v)
				if warn {
					text.TextColor(p.warn)
				}
			}
		})
	})
}

// middleEllipsis cuts the middle out of s so that it fits width; the end of a
// path or an address is what tells it apart.
func middleEllipsis(c *ui.Context, s string, size, width float32) string {
	fits := func(t string) bool {
		w, _ := c.MeasureText(0, ui.Span{Text: t, Size: size})
		return w <= width
	}
	if fits(s) {
		return s
	}
	r := []rune(s)
	for keep := len(r) - 1; keep > 4; keep-- {
		head := keep * 2 / 5
		if t := string(r[:head]) + "…" + string(r[len(r)-(keep-head):]); fits(t) {
			return t
		}
	}
	return s
}

// linkRow is a whole row that opens or asks something.
func (k *kit) linkRow(key, label, desc, side string, danger, disabled bool) ui.Element {
	c, p := k.ctx(), k.p
	first := k.rows == 0
	k.rows++
	b := k.button(c.Key(key)).Padding(10, 16).Gap(10).MinHeight(50).AlignItems(ui.Center).Justify(ui.Start).Label(label).Disabled(disabled)
	ink := p.text
	if danger {
		ink = p.danger
	}
	bg := ui.Transparent
	if disabled {
		b.Cursor(ui.CursorDefault)
		ink = p.disabledFg
	} else if b.Hovered() {
		bg = p.hover
	}
	bg = k.tint(b, "hover", bg)
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		if bg.A > 0 {
			pt.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, bg, 8)
		}
		if !first {
			pt.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, p.hairline, 0)
		}
	}).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(14).FontWeight(500).TextColor(ink)
			if desc != "" {
				ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
			}
		})
		if side != "" {
			ui.Text(c, side).FontSize(13).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
		}
		ui.Icon(c, iconNext).Size(15, 15).Shrink(0).TextColor(p.faint)
	})
	return b
}

// boxed is a tinted block inside a page or dialog.
func (k *kit) boxed(fill ui.Color, children func()) {
	ui.Column(k.ctx()).Padding(12, 14).Gap(8).Radius(14).Background(fill).Children(children)
}

// fact is one consequence, led by a small icon.
func (k *kit) fact(icon *ui.SVG, text string) {
	c, p := k.ctx(), k.p
	ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, icon).Size(14, 14).Shrink(0).Margin(2, 0, 0, 0).TextColor(p.muted)
		ui.Text(c, text).FontSize(13.5).TextColor(p.text).LineHeight(1.4).Grow(1).Shrink(1).MinWidth(0)
	})
}
