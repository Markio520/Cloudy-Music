package app

import (
	"image"
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The listener's own gradient behind the sidebar and the pages (主页渐变).
// Left alone, the main window shows what it always has: the material of the
// window, which takes its colors from the desktop, under the cover's. A style
// chosen paints an opaque gradient over that; turned off, the window is plain.
// A background picture of the listener's own comes before either.

const (
	gradientOff      = "off"
	gradientDawn     = "dawn"     // 晨昏: top to foot
	gradientDiagonal = "diagonal" // 斜流: two corners, the page clear between
	gradientGlow     = "glow"     // 光晕: soft lights
	gradientCurtain  = "curtain"  // 顶幕: color along the top only
)

var gradientStyles = []struct{ id, label string }{
	{"", "默认"}, {gradientOff, "关闭"}, {gradientDawn, "晨昏"}, {gradientDiagonal, "斜流"}, {gradientGlow, "光晕"}, {gradientCurtain, "顶幕"},
}

// gradientHues are the sets of colors on offer, three hues each, in Oklch
// degrees. "accent" takes its hues from the theme color, and #RRGGBB from a
// color of the listener's own.
var gradientHues = []struct {
	id, label string
	hues      [3]float64
}{
	{"", "晨雾", [3]float64{155, 105, 55}},
	{"sea", "海盐", [3]float64{195, 235, 280}},
	{"lilac", "丁香", [3]float64{285, 330, 245}},
	{"sunset", "落日", [3]float64{75, 35, 350}},
	{"accent", "跟随主题色", [3]float64{}},
}

// gradientStyle is the style in force: "" where the window is as it was.
func (s settings) gradientStyle() string {
	if s.PowerSaver {
		return ""
	}
	for _, g := range gradientStyles {
		if g.id == s.PageGradient {
			return g.id
		}
	}
	return ""
}

// gradientColors are the three colors of the set id in the light or the dark.
func (a *app) gradientColors(id string, dark bool) [3]ui.Color {
	var hues [3]float64
	chroma := 1.0
	around := func(c ui.Color) {
		_, ch, h := oklchOf(c)
		hues = [3]float64{math.Mod(h+325, 360), h, math.Mod(h+40, 360)}
		chroma = min(ch/0.1, 1)
	}
	switch {
	case id == "accent":
		around(a.pal.accent)
	case len(id) == 7 && id[0] == '#':
		around(ui.Hex(id))
	default:
		hues = gradientHues[0].hues
		for _, g := range gradientHues {
			if g.id == id {
				hues = g.hues
			}
		}
	}
	l, ch := 0.915, 0.07
	if dark {
		l, ch = 0.28, 0.065
	}
	var out [3]ui.Color
	for i, h := range hues {
		out[i] = ui.Oklch(float32(l), float32(ch*chroma), float32(h))
	}
	return out
}

// softLight is a round light, white, fading to nothing at its edge.
var softLight = sync.OnceValue(func() *ui.Bitmap {
	const n = 256
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			d := math.Hypot(float64(x)+0.5-n/2, float64(y)+0.5-n/2) / (n / 2)
			k := max(0, 1-d*d)
			// Dithered, for the long fade to show no rings.
			noise := float64((x*7919+y*104729)%97)/97 - 0.5
			v := uint8(max(0, min(255, k*k*255+noise)))
			img.Pix[img.PixOffset(x, y)+0] = v
			img.Pix[img.PixOffset(x, y)+1] = v
			img.Pix[img.PixOffset(x, y)+2] = v
			img.Pix[img.PixOffset(x, y)+3] = v
		}
	}
	return ui.NewBitmap(img)
})

// gradientPageBackdrop paints the gradient chosen behind both panes.
func (a *app) gradientPageBackdrop(page ui.Element) {
	style, bg := a.settings.gradientStyle(), a.pal.bg
	cs := a.gradientColors(a.settings.PageGradientColors, a.pal.dark)
	page.Draw(func(p *ui.Painter, r ui.Rect) { drawPageGradient(p, r, style, bg, cs) })
}

func drawPageGradient(p *ui.Painter, r ui.Rect, style string, bg ui.Color, cs [3]ui.Color) {
	p.Fill(r, bg, 0)
	switch style {
	case gradientDawn:
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
			{At: 0, Color: cs[0]}, {At: 0.55, Color: cs[1]}, {At: 1, Color: cs[2]},
		}}, 0)
	case gradientDiagonal:
		p.FillGradient(r, ui.LinearGradient{Angle: 125, Oklab: true, Stops: []ui.GradientStop{
			{At: 0, Color: cs[0]}, {At: 0.3, Color: cs[0].Mix(bg, 0.55)}, {At: 0.52, Color: bg},
			{At: 0.74, Color: cs[2].Mix(bg, 0.45)}, {At: 1, Color: cs[2]},
		}}, 0)
	case gradientGlow:
		light := softLight()
		p.Clip(r, 0, func() {
			for _, g := range []struct {
				x, y, r float32
				c       int
			}{{0.08, 0.04, 0.48, 0}, {0.9, 0.2, 0.42, 1}, {0.55, 1.04, 0.52, 2}} {
				rad := g.r * max(r.W, r.H)
				p.ImageRegion(light, ui.Rect{}, ui.Rect{X: r.X + g.x*r.W - rad, Y: r.Y + g.y*r.H - rad, W: 2 * rad, H: 2 * rad}, ui.ImageOptions{Tint: cs[g.c]})
			}
		})
	case gradientCurtain:
		band := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H * 0.62}
		p.FillGradient(band, ui.LinearGradient{Angle: 90, Oklab: true, Stops: []ui.GradientStop{
			{At: 0, Color: cs[0]}, {At: 0.5, Color: cs[1]}, {At: 1, Color: cs[2]},
		}}, 0)
		p.FillGradient(band, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{At: 0, Color: bg.Alpha(0)}, {At: 0.35, Color: bg.Alpha(0.15)}, {At: 0.7, Color: bg.Alpha(0.7)}, {At: 1, Color: bg},
		}}, 0)
	}
}

// gradientRows are 主页渐变 in 主题: the style, and its colors once one is on.
func (a *app) gradientRows(k *settingsKit) {
	c, ink, s := k.context(), k.ink, &a.settings
	k.row("主页渐变", "主界面和侧栏的背景渐变。默认：跟随窗口材质（颜色来自系统桌面壁纸和歌曲封面）；关闭：纯色背景。设置了背景图片时以图片为准", func() {
		i, labels := 0, make([]string, len(gradientStyles))
		for n, g := range gradientStyles {
			labels[n] = g.label
			if g.id == s.PageGradient {
				i = n
			}
		}
		if k.pick("page-gradient", "主页渐变", &i, labels...) {
			s.PageGradient = gradientStyles[i].id
			a.changed()
		}
	})
	style := s.gradientStyle()
	k.sub("渐变配色", "浅色、深色各自调成合适的深浅", style != "" && style != gradientOff, func() {
		dark := c.Theme().Dark
		swatch := func(cs [3]ui.Color) func(ui.Element) {
			// Stronger than on the page, to be told apart at this size.
			for i, col := range cs {
				l, ch, h := oklchOf(col)
				if dark {
					l += 0.28
				} else {
					l -= 0.12
				}
				cs[i] = ui.Oklch(float32(l), float32(ch*1.6), float32(h))
			}
			return func(b ui.Element) {
				b.Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
						{At: 0, Color: cs[0]}, {At: 0.5, Color: cs[1]}, {At: 1, Color: cs[2]},
					}}, r.H/2)
				})
			}
		}
		own := len(s.PageGradientColors) == 7
		ui.Row(c.Key("gradient-colors")).Gap(2).AlignItems(ui.Center).Children(func() {
			for _, g := range gradientHues {
				if a.accentSwatch(c.Key("gradient-"+g.id), ink, "渐变配色："+g.label, s.PageGradientColors == g.id, swatch(a.gradientColors(g.id, dark))) {
					s.PageGradientColors = g.id
					a.changed()
				}
			}
			var at ui.Rect
			if a.accentSwatch(c.Key("gradient-custom"), ink, "自定义渐变颜色", own, func(b ui.Element) {
				at = b.Bounds()
				b.Draw(func(pt *ui.Painter, r ui.Rect) { colorWheel(pt, r) })
			}) {
				a.growFromRect("accent", at, at.H/2)
				draft := a.pal.accent
				if own {
					draft = ui.Hex(s.PageGradientColors)
				}
				a.settingsView.accentDraft = accentPick{open: true, color: draft, gradient: true}
				a.redraw()
			}
		})
	})
}

// pageBacked says something shows behind the page, that nothing of the
// page's own color may be painted over: the cover background or a gradient.
func (a *app) pageBacked() bool {
	switch a.settings.gradientStyle() {
	case "":
		return a.settings.mainGlass()
	case gradientOff:
		return false
	}
	return true
}

// gradientShown says one of the gradients is what the main window shows now:
// the bars over it stay neutral, for none of its color to come into them.
func (a *app) gradientShown() bool {
	style := a.settings.gradientStyle()
	return style != "" && style != gradientOff && !a.pageImageOn()
}
