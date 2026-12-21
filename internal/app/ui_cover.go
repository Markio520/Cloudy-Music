package app

import (
	"math"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// The cover of Now Playing is a thing to touch. It tilts toward the
// pointer in depth, a glare following the pointer over it as light over a
// card held up. Dragged or swiped across, it swings as it goes, and flung
// far enough it flies off: to the left for the next song, to the right
// for the one before, and the new cover comes in from the other side. A
// fling too weak springs back. Another song played by the buttons, the
// keys or the queue slides in the same way, the cover before sliding off.
// Asked for less motion, it neither tilts nor swings, and a song coming
// fades in over the one going.

// coverState is the cover as the pointer and the trackpad move it.
type coverState struct {
	off   ui.Point // where Draggable rests it, from its place
	gen   int      // counts the flings, each cover after one a new element
	flung int      // 1 flying off for the next song, -1 for the one before
	enter float32  // where the next cover comes in from, 0 for none
	// A trackpad's swipe: how far it has gone, when it last moved, and
	// whether it was decided, the momentum after it swallowed.
	swipe   float32
	swipeAt time.Time
	decided bool
	// The song the cover shows, where it is in the play order, and where
	// its cover goes as another comes (exit).
	track int64
	at    int
	exit  *ui.Motion
}

type coverKey struct {
	id  int64
	gen int
}

// glareSource paints the glare as the shadow of a point, grown by Core
// and blurred by Sigma, would be: the blur of a square Core from Center
// each way. It rounds the cover's corners itself, where a clip would be
// rasterized anew each frame the cover tilts in depth.
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

// erf approximates the error function, within 0.0002.
func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

// spread is how much of a line of length 2*Core around 0, blurred, is at d.
func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

// coverSwing is how the cover goes to rest, or off.
var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

// coverSlide is how a cover slides in, or off, as the song changes.
var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest is how long a swipe is still before it is let go, for a
// trackpad that sends no momentum after it.
const swipeRest = 140 * time.Millisecond

// npCover shows the cover of tr, size across, which the pointer tilts,
// drags and flings.
func (a *app) npCover(c *ui.Context, tr *model.Track, art *artwork, size float32) {
	cs, pl := &a.npCoverState, a.pl
	far := size * 1.5 // where a cover flies off to
	fling := func(dir int) {
		cs.flung = dir
		cs.off = ui.Point{X: -float32(dir) * far}
	}
	wrap := ui.Box(c.Key(coverKey{tr.ID, cs.gen})).Size(size, size).AlignSelf(ui.Start).Label("专辑封面")
	a.coverContext(wrap, tr)
	a.npSpot.cover = wrap.LayoutBounds()
	a.flown(wrap)
	entering := cs.enter != 0
	if entering {
		// A new cover's first frame: it shows where it comes in from.
		cs.off, cs.enter = ui.Point{X: cs.enter}, 0
	}
	// Another song, not flung to, comes in from the side it is on in the
	// play order, and the cover before goes off the other way.
	var enter *ui.Motion
	if order, at := pl.PlayOrder(); cs.track != tr.ID {
		if cs.exit != nil && !entering {
			dir := float32(stepDir(cs.at, at, len(order)))
			// Its copy leaves from this frame on, which first knows the way.
			cs.exit.X = -dir * size * 0.5
			enter = &ui.Motion{X: dir * size * 0.5, Scale: 0.92}
		}
		cs.track, cs.at, cs.exit = tr.ID, at, &ui.Motion{Scale: 0.92}
	}
	exit := cs.exit
	if cs.flung != 0 {
		// Flown off already.
		exit = nil
	}
	wrap.Transition(ui.ElementTransition{Animation: &coverSlide, Colors: true, Enter: enter, Exit: exit})
	wrap.Draggable(&cs.off, ui.DraggableOptions{
		Axis: ui.Horizontal,
		Snap: func(p ui.Point) ui.Point {
			switch {
			case p.X < -size*0.4:
				fling(1)
			case p.X > size*0.4:
				fling(-1)
			default:
				return ui.Point{}
			}
			return cs.off
		},
		Animation: coverSwing,
	})
	if entering {
		cs.off = ui.Point{}
		c.AnimationFrame()
	}
	// Two fingers swiping across the trackpad move it as a drag does.
	wrap.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || !ev.Precise || cs.flung != 0 {
			return false
		}
		if ev.Momentum {
			if cs.swipe != 0 {
				a.letSwipeGo(size, fling)
			}
			return cs.decided
		}
		if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
			return false
		}
		cs.decided = false
		cs.swipe -= ev.DX
		cs.swipeAt = ev.Time
		cs.off = ui.Point{X: rubber(cs.swipe, size)}
		return true
	})
	if cs.swipe != 0 {
		if c.Now().Sub(cs.swipeAt) >= swipeRest {
			a.letSwipeGo(size, fling)
		} else {
			c.After(swipeRest)
		}
	}

	// A tap, which a drag never is, closes the view, as the chevron does.
	if wrap.Clicked() && cs.flung == 0 && cs.swipe == 0 {
		a.nowPlaying = false
	}

	at := wrap.DragOffset()
	if cs.flung != 0 && math.Abs(float64(at.X)) >= float64(far)*0.97 {
		// Gone: the next cover comes in from the other side.
		dir := cs.flung
		cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
		if dir > 0 {
			pl.Next()
		} else {
			pl.Prev()
		}
	}

	// It tilts toward the pointer, and swings as it is dragged.
	px, py, over := wrap.PointerPosition()
	if a.npFlying() {
		over = false
	}
	tx, ty := float32(0), float32(0)
	if over && !wrap.Dragging() {
		tx = clamp1(px/size*2 - 1)
		ty = clamp1(py/size*2 - 1)
	}
	swing := clamp1(at.X/size) * 16
	if c.Preferences().ReduceMotion {
		tx, ty, swing = 0, 0, 0
	}
	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	ry := wrap.AnimateTo("ry", tx*7+swing, tilt)
	rx := wrap.AnimateTo("rx", -ty*7, tilt)
	a.npSpot.tilt = ui.Point{X: rx, Y: ry}
	shine := float32(0)
	if over {
		shine = 1
	}
	shine = wrap.AnimateTo("shine", shine, ui.Animation{Duration: 300 * time.Millisecond})
	gx := wrap.AnimateTo("gx", px, tilt)
	gy := wrap.AnimateTo("gy", py, tilt)
	a.npSpot.glare, a.npSpot.shine = ui.Point{X: gx, Y: gy}, shine
	if over || wrap.Dragging() {
		wrap.Cursor(ui.CursorGrab)
	}
	// Flying off, it fades.
	if f := float32(math.Abs(float64(at.X))) / far; f > 0.01 {
		wrap.Opacity(1 - 0.85*min(f, 1))
	}

	wrap.Children(func() {
		// The cover breathes: smaller while paused, a little nearer under
		// the pointer.
		scale := float32(1)
		if !pl.Playing() {
			scale = 0.88
		}
		if over {
			scale *= 1.02
		}
		if a.npFlying() && !a.npOpen && a.npCoverScale > 0 {
			scale = a.npCoverScale
		}
		a.npCoverScale = scale
		box := ui.Box(c).Fill().Radius(14)
		if !a.npFlying() {
			// During a flight one independent shadow follows both images.
			// At rest retain the original shadow, including its pose.
			box.Shadow(0, 30, 60, -12, ui.RGBA(0, 0, 0, 0.55))
		}
		if math.Abs(float64(rx))+math.Abs(float64(ry)) > 0.05 {
			// In depth only while tilted: flat, it draws as an image does.
			box.RotateX(rx).RotateY(ry).Perspective(900)
		}
		box.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		in := artIn(box, bitmap(art))
		// The bar's holds its place, for the flight to land on, until the
		// larger one comes in over it.
		small := bitmap(a.art.peek(coverfile.Sized(tr.Album.PicURL, 120)))
		box.Children(func() {
			if in < 1 && small == nil {
				a.drawDefaultCover(c, tr, size, 14, 1-in)
			}
			if in < 1 {
				artImage(c, small, 14, 1)
			}
			artImage(c, bitmap(art), 14, in)
			if shine > 0.01 {
				drawCoverGlare(c, gx, gy, 14, shine)
			}
		})
	})
}

// npDefaultCoverGlyph returns the album or track's first visible alphanumeric
// rune to mark the vinyl label of the fallback cover, or "" when none applies.
func npDefaultCoverGlyph(tr *model.Track) string {
	if tr == nil {
		return ""
	}
	for _, s := range []string{tr.Album.Name, tr.Name} {
		s = strings.TrimSpace(s)
		if s == "" || s == "未知专辑" {
			continue
		}
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return strings.ToUpper(string(r))
			}
		}
	}
	return ""
}

// drawDefaultCover paints an artistic vinyl fallback cover derived from the
// active accent / glow color so missing or failed artwork never appears as a
// bare grey rectangle. Fades smoothly out via Opacity(opacity) as artwork lands.
func (a *app) drawDefaultCover(c *ui.Context, tr *model.Track, size, radius, opacity float32) {
	if opacity <= 0.01 {
		return
	}
	base := a.pal.accent
	if a.glowColor.A > 0 {
		base = base.Mix(a.glowColor, 0.35)
	}
	darkBg := ui.RGB(22, 22, 26)
	topLeft := darkBg.Mix(base, 0.34)
	mid := darkBg.Mix(base, 0.16)
	bottomRight := darkBg.Mix(base, 0.08)
	labelFrom := base.Mix(white, 0.24).Alpha(0.90)
	labelTo := base.Mix(darkBg, 0.38).Alpha(0.94)

	el := ui.Box(c.Key("default-cover")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).PassThrough().Center()
	if opacity < 1 {
		el.Opacity(opacity)
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{
			Angle: 140,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: topLeft, At: 0},
				{Color: mid, At: 0.55},
				{Color: bottomRight, At: 1},
			},
		}, radius)
		minDim := min(r.W, r.H)
		if minDim <= 0 {
			return
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		// Vinyl disc silhouette
		discR := minDim * 0.39
		disc := ui.Rect{X: cx - discR, Y: cy - discR, W: 2 * discR, H: 2 * discR}
		p.Fill(disc, ui.RGBA(10, 10, 14, 0.72), discR)
		p.Stroke(disc, white.Alpha(0.14), discR, max(1, minDim*0.005))
		// Subtle concentric groove rings
		if minDim >= 60 {
			for _, frac := range []float32{0.84, 0.70, 0.56} {
				gr := discR * frac
				groove := ui.Rect{X: cx - gr, Y: cy - gr, W: 2 * gr, H: 2 * gr}
				p.Stroke(groove, white.Alpha(0.075), gr, max(0.75, minDim*0.003))
			}
		} else {
			gr := discR * 0.72
			groove := ui.Rect{X: cx - gr, Y: cy - gr, W: 2 * gr, H: 2 * gr}
			p.Stroke(groove, white.Alpha(0.09), gr, 0.75)
		}
		// Tinted center label
		labelR := discR * 0.42
		label := ui.Rect{X: cx - labelR, Y: cy - labelR, W: 2 * labelR, H: 2 * labelR}
		p.FillGradient(label, ui.LinearGradient{
			Angle: 135,
			Oklab: true,
			From:  labelFrom,
			To:    labelTo,
		}, labelR)
		p.Stroke(label, white.Alpha(0.22), labelR, max(0.75, minDim*0.004))
		// Crisp hairline edge around the sleeve
		p.Stroke(r, white.Alpha(0.10), radius, 1)
	})
	el.Children(func() {
		if glyph := npDefaultCoverGlyph(tr); size >= 72 && glyph != "" {
			fs := max(14, min(36, size*0.13))
			ui.Text(c, glyph).FontSize(fs).FontWeight(700).TextColor(white.Alpha(0.92)).SingleLine()
			return
		}
		iconSize := max(12, min(28, size*0.16))
		ui.Icon(c, iconNote).Size(iconSize, iconSize).TextColor(white.Alpha(0.88))
	})
}

func drawCoverGlare(c *ui.Context, gx, gy, radius, shine float32) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		glareShader().Draw(p, r, shader.Options{Radius: radius, Uniforms: map[string]any{
			"Center": [2]float32{gx, gy}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * shine,
		}})
	})
}

// letSwipeGo ends a trackpad's swipe: flung if it went far enough,
// springing back if not.
func (a *app) letSwipeGo(size float32, fling func(int)) {
	cs := &a.npCoverState
	switch {
	case cs.swipe < -size*0.3:
		fling(1)
	case cs.swipe > size*0.3:
		fling(-1)
	default:
		cs.off = ui.Point{}
	}
	cs.swipe, cs.decided = 0, true
}

// stepDir tells which way the play order went from from to to, of n
// songs: 1 on, -1 back, around its end as Next and Prev go.
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber holds a swipe's travel back past where it would fling, as a
// drag past an edge.
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
