package app

import (
	"fmt"
	"strconv"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Keep the existing spring as header buttons adapt to the window width.
var headerMove = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.06}}

type pageSocial struct {
	rolls   map[string]*rollState
	rollsOf route // the page rolls are of
}

// socialWide is how wide a page is, at least, for the buttons of its header
// to have all their room; playlistStack, for a playlist's to leave room for
// its covers beside.
const (
	socialWide    = 760
	playlistStack = 960
)

// headFit is how close the buttons of a header are set, and their words in
// them.
type headFit struct{ pad, gap float32 }

// headFitFor is how close they are on a page w wide: in the narrowest
// windows, all in a line still.
func headFitFor(w float32, tight bool) headFit {
	switch {
	case w < 700:
		return headFit{pad: 7, gap: 5}
	case tight:
		return headFit{pad: 12, gap: 8}
	}
	return headFit{pad: 15, gap: 10}
}

// eased is fit as the buttons of row come to it.
func (fit headFit) eased(a *app, row ui.Element) headFit {
	if a.motion == motionFull {
		fit.pad, fit.gap = row.AnimateTo("pad", fit.pad, headerMove), row.AnimateTo("gap", fit.gap, headerMove)
	}
	return fit
}

// headRow is the row of a header's buttons on a page w wide, in a line
// where they fit in one.
func (a *app) headRow(c *ui.Context, w float32, tight bool) (ui.Element, headFit) {
	row := ui.Row(c.Key("head-buttons"))
	fit := headFitFor(w, tight).eased(a, row)
	if w < 860 {
		row.Wrap()
	}
	return row.GapX(fit.gap).GapY(8).Margin(10, 0, 0, 0), fit
}

// playlistTight reports whether the buttons of a playlist's page w wide do
// without what words they can: the covers beside them take room too.
func playlistTight(w float32) bool {
	return w < 860 || w >= playlistStack && w < 1080
}

// wordPill is a pillButton that closes up round its icon, its words going,
// where there is no room for them.
func (a *app) wordPill(c *ui.Context, icon *ui.SVG, label string, words bool) ui.Element {
	return a.countPill(c, icon, label, 0, words)
}

// countPill is a wordPill with how many things wait in what it opens (下载队列,
// 上传列表) as a badge: after its words, or on the corner of its icon once
// they go. A plain number after the words read as which queue it was.
func (a *app) countPill(c *ui.Context, icon *ui.SVG, label string, n int, words bool) ui.Element {
	p := a.pal
	name := label
	if n > 0 {
		name = fmt.Sprintf("%s，%d 首", label, n)
	}
	b := pillBase(c, p.hover.Over(p.bg), p.text).Gap(0).Label(name)
	k := b2f(words)
	if a.motion == motionFull {
		k = b.AnimateTo("words", k, headerMove)
	}
	b.PaddingX(lerp(11, 18, k))
	if !words {
		b.Tooltip(name)
	}
	b.Children(func() {
		ui.Box(c.Key("icon")).Size(14, 14).Shrink(0).Children(func() {
			ui.Icon(c, icon).Size(14, 14)
			if n > 0 && k < 0.5 {
				countBadge(c.Key("corner"), n, p.accent, p.onAccent).Absolute().Top(-7).Left(9)
			}
		})
		if k <= 0.01 {
			return
		}
		// The words stay whole, cut off by the pill as it closes.
		room := max(0, (wordPillText(label)+8+countBadgeWidth(n))*k)
		row := ui.Row(c.Key("words")).Width(room).Height(20).Shrink(0).Clip().AlignItems(ui.Center).Opacity(easeRange(k, 0.2, 0.9))
		if k < 0.99 {
			row.Effect(sideEdgeFade{depth: 22 * clamp01((1-k)*5)})
		}
		row.Children(func() {
			ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine().Width(wordPillText(label)).Shrink(0).Margin(0, 0, 0, 8)
			if n > 0 && k >= 0.5 {
				countBadge(c.Key("after"), n, p.accent, p.onAccent).Margin(0, 0, 0, 6)
			}
		})
	})
	return b
}

// sideEdgeFade fades the right end of what it is on, depth DIPs of it.
type sideEdgeFade struct{ depth float32 }

func (sideEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f sideEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X + from*scale, Y: inset.Y, W: (to - from) * scale, H: box.H * scale}
		dst := ui.Rect{X: box.X + from, Y: box.Y, W: to - from, H: box.H}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	depth := min(f.depth, box.W)
	solid := box.W - depth
	if solid > 0 {
		draw(0, solid, 1)
	}
	const steps = 12
	for i := range steps {
		t := float32(i) / steps
		draw(solid+depth*t, solid+depth*(t+1.0/steps), 1-(t+0.5/steps))
	}
}

// wordPillText is how wide the words of a wordPill are, full-width
// characters all.
func wordPillText(label string) float32 {
	width := float32(1)
	for _, r := range label {
		switch {
		case unicode.IsSpace(r):
			width += 4
		case r < 128:
			switch r {
			case 'i', 'l', 'I', '.', ',', ':', '!':
				width += 4.5
			case 'm', 'w', 'M', 'W':
				width += 13
			default:
				width += 8.8
			}
		default:
			width += 14
		}
	}
	return width
}

// privatePlaylist is the Privacy of a playlist only its creator sees.
const privatePlaylist = 10

// pageWidth excludes the sidebar.
func (a *app) pageWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	w -= a.sideWidth(w)
	return w
}

func (a *app) stackFits(c *ui.Context) bool { return a.pageWidth(c) >= playlistStack }

// socialPill is a button of a page's header with how many did what it does:
// the label where none did, or NetEase has not said, or its icon alone
// where bare. what is said of the number as the pointer rests on it, as
// 人收藏.
func (a *app) socialPill(c *ui.Context, key string, icon *ui.SVG, label string, bare bool, n int, what string, fg ui.Color, fit headFit) ui.Element {
	p, s := a.pal, &a.more.social
	bg := p.hover.Over(p.bg)
	if s.rolls == nil || s.rollsOf != a.route {
		s.rolls, s.rollsOf = map[string]*rollState{}, a.route
	}
	st := s.rolls[key]
	if st == nil {
		st = &rollState{n: n}
		s.rolls[key] = st
	}
	b := pillBase(c.Key(key), bg, fg).Label(label)
	if bare && n == 0 {
		// A round button, as wide as it is high.
		b.Width(36).PaddingX(0).Justify(ui.Center).Shrink(0)
		b.Children(func() { ui.Icon(c, icon).Size(15, 15) })
		return b.Tooltip(label)
	}
	b.PaddingX(fit.pad)
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15)
		text := label
		if n > 0 {
			text = count(n)
		}
		if a.motion != motionFull {
			ui.Text(c, text).FontSize(14).FontWeight(600).FontFeatures("tnum").SingleLine()
			return
		}
		rollText(c, st, n, text, fg, 14)
	})
	if n > 0 {
		b.Tooltip(grouped(n) + " " + what)
	} else {
		b.Tooltip(label)
	}
	return b
}

// grouped writes n with its thousands apart, as 15,381.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// sharePill offers the link of a page, of kind, named name, shared n times.
func (a *app) sharePill(c *ui.Context, kind, name, url string, n int, fit headFit) {
	b := a.socialPill(c, "share", iconShare, "分享", true, n, "次分享", a.pal.text, fit)
	if b.Clicked() {
		a.menuBelow(b, false, [][]menuAction{a.linkActions(kind, name, url)}, nil)
	}
}

// savePill saves what the page shows or unsaves it, saved by n listeners.
func (a *app) savePill(c *ui.Context, saved bool, n int, fit headFit) ui.Element {
	label, icon, color, what := "收藏", iconHeart, a.pal.text, "人收藏"
	if saved {
		label, icon, color, what = "已收藏", iconHeartFill, a.pal.accent, "人收藏，你已收藏"
	}
	return a.socialPill(c, "save", icon, label, false, n, what, color, fit)
}

// linkActions are what there is to do with the link of a kind of page, as
// 歌单, named name.
func (a *app) linkActions(kind, name, url string) []menuAction {
	return []menuAction{
		{label: "复制" + kind + "链接", icon: iconCopy, do: func() { copyText(url) }},
		{label: "复制" + kind + "名和链接", icon: iconCopy, do: func() { copyText(name + "\n" + url) }},
		{label: "在浏览器中打开", icon: iconLink, do: func() {
			if err := mygo.Shell.OpenExternal(url); err != nil {
				a.toast = "无法打开浏览器"
			}
		}},
	}
}

// savedBy says how many saved a playlist of the listener's own, who cannot
// save it themselves and so has no button that says it.
func savedBy(n int) string { return fmt.Sprintf("%s 人收藏", count(n)) }
