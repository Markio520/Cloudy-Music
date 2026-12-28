package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	v float64
	// chorusNamed is the chorus the pointer was last over, named as it
	// goes (#94).
	chorusNamed chorusSegment
	// flownChoruses is how many choruses the progress flying between the
	// player bar and Now Playing drew last, for the tests.
	flownChoruses int
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
	// lens makes the knob a lens of glass, as the sliders of iOS 26 have,
	// for a bar on glass.
	lens bool
	// lamp gives the bar its glow in Now Playing (ui_light.go).
	lamp bool
	// wave shows the track's loudness along it behind the bar
	// (player.Wave), in Now Playing.
	wave      bool
	waveCache wavePathCache
	level     barState
}

// wavePathCache retains the computed waveform outline across frames while the
// measured loudness buckets and bar geometry are unchanged.
type wavePathCache struct {
	rect   ui.Rect
	cy     float32
	height float32
	filled int
	vals   [player.WaveBuckets]float32
	path   *ui.Path
}

// scrubPos returns the active drag target while scrubbing, or the live
// playback position at rest, so displayed timestamps track drags in real time.
func (a *app) scrubPos(st *scrubState) time.Duration {
	if st != nil && (st.held || st.active) {
		return secs(max(0, st.v))
	}
	return a.pl.Position()
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubTouch is how far over and under a progress bar it can be taken
// hold of.
const scrubTouch = 6

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func (a *app) scrubber(c *ui.Context, st *scrubState, track, fill ui.Color, height float32, smoke ui.Color) ui.Element {
	pl := a.pl
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	// It takes hold scrubTouch over and under what it takes up, for a
	// finger on a touch screen: the thin bar was hard to catch.
	touch := float32(scrubTouch)
	if st == &a.barScrub || st == &a.miniScrub {
		touch = 0
	}
	span := dur
	if span <= 0 {
		span = 1 // SliderBase requires a nonempty range while metadata loads.
	}
	s := ui.SliderBase(c, &st.v, 0, span).Cursor(ui.CursorPointer).Height(height+2*touch).Margin(-touch, 0, -touch, 0).
		Label("播放进度").Cursor(ui.CursorPointer)
	// The press and its release come to the bar wherever the pointer is,
	// and go on to the slider, which follows the pointer.
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = ev.Button == 0
		case ui.InputPointerUp:
			st.held = false
		}
		return false
	})
	pressed := st.held
	switch {
	case pressed:
		st.active = true
	case st.active || s.Changed():
		// Let go: there, but not right at the end, which would end the
		// song as it begins to play.
		st.active = false
		// Leave room before EOF, without swallowing an entire short clip.
		pl.Seek(secs(max(0, min(st.v, dur-min(1, dur/100)))))
	}
	hot := s.Hovered() || pressed
	thick := float32(4)
	if hot {
		thick = 6
	}
	switch a.motion {
	case motionFull:
		thick = s.AnimateTo("thick", thick, ui.Snappy)
	case motionLite:
		thick = s.AnimateTo("thick", thick, motionHover)
	}
	knob := float32(0)
	if hot {
		knob = 1
	}
	if st.lens && pressed {
		knob = 1.25
	}
	switch a.motion {
	case motionFull:
		if st.lens {
			// The lens swells as it is held, and settles with a little spring.
			knob = s.AnimateTo("knob", knob, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
		} else {
			knob = s.AnimateTo("knob", knob, ui.Snappy)
		}
	case motionLite:
		knob = s.AnimateTo("knob", knob, motionHover)
	}
	// The smoke settles away as the music pauses, and while dragging.
	smoking := float32(0)
	if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !st.active && a.motion != motionOff {
		smoking = 1
	}
	if a.motion != motionOff {
		smoking = s.AnimateTo("smoke", smoking, ui.Animation{Duration: 600 * time.Millisecond})
	}
	// Where the choruses are, coming in as they are known, each named
	// while the pointer is over it (#94).
	choruses, chorusSince := a.choruses(c.Now())
	named := float32(0)
	if s.Hovered() && !pressed {
		if px, _, in := s.PointerPosition(); in {
			if ch, ok := chorusUnder(choruses, px, 0, s.LayoutBounds().W, dur); ok {
				st.chorusNamed, named = ch, 1
			}
		}
	}
	near := b2f(s.Hovered() || pressed)
	if a.motion != motionOff {
		named = s.AnimateTo("chorus-name", named, motionHover)
		near = s.AnimateTo("chorus-near", near, motionHover)
	}
	chorusIn := chorusColor(fill, smoke)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := st.v
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		if st.wave {
			drawWaveCached(p, r, head, cy, height, thick, pl, &st.waveCache)
		}
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
		}
		if len(choruses) > 0 {
			in := a.chorusAlpha(chorusSince, p.Now())
			if in < 1 {
				p.AnimationFrame()
			}
			for _, ch := range choruses {
				if x0, x1, ok := chorusSpan(ch, r.X, r.W, dur); ok {
					hot := near * 0.5
					if ch == st.chorusNamed {
						hot = max(hot, named)
					}
					drawChorus(p, x0, x1, y, thick, chorusIn, in, hot)
				}
			}
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		if st.lamp {
			drawBarGlow(p, played, cy, a.glowColor, a.glowGain())
		}
		if smoking > 0.01 {
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			drawStreak(p, played, head, cy, thick, st.level.group(0, 6), fill, smoke, smoking)
		} else {
			p.Fill(played, fill, thick/2)
		}
		if st.lens && knob > 0.01 {
			w, h := 20*knob, 13*knob
			k := ui.Rect{X: head - w/2, Y: cy - h/2, W: w, H: h}
			p.Shadow(k, h/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, .22))
			p.Fill(k, white, h/2)
			p.Stroke(k, ui.RGBA(0, 0, 0, .15), h/2, .75)
		} else if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, solid(fill), k/2)
		}
		if pressed || st.active {
			// Dragged, the time it would go to, to a tenth of a second,
			// over the knob.
			drawScrubTime(p, r, head, cy-max(thick, 12*knob)/2, at)
		} else if named > 0.01 {
			if x0, x1, ok := chorusSpan(st.chorusNamed, r.X, r.W, dur); ok {
				drawChorusName(p, r, (x0+x1)/2, cy-thick/2, st.chorusNamed, named)
			}
		}
		switch {
		case smoking > 0.01 && (pl.Playing() || smoking < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.After(time.Second / 30)
		case pl.Playing() && !st.active && dur > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.After(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// drawWave draws the loudness of the track playing along r as its
// waveform: an outline swelling over and under the bar where the music
// is loud and narrowing where it is quiet, measured against the track's
// own loudest, what has played (left of head) lighter; as far as it is
// measured yet.
func drawWave(p *ui.Painter, r ui.Rect, head, cy, height, thick float32, pl *player.Player) {
	drawWaveCached(p, r, head, cy, height, thick, pl, nil)
}

func drawWaveCached(p *ui.Painter, r ui.Rect, head, cy, height, thick float32, pl *player.Player, cache *wavePathCache) {
	vals, filled := pl.Wave()
	if filled < 2 {
		if pl.Current() != nil {
			p.After(300 * time.Millisecond)
		}
		return
	}
	drawWaveWithCache(p, r, head, cy, height, &vals, filled, cache)
	if filled < player.WaveBuckets {
		// Measuring still: it fills in as it goes.
		p.After(250 * time.Millisecond)
	}
}

// drawWaveOf is drawWave of vals, measured as far as filled.
func drawWaveOf(p *ui.Painter, r ui.Rect, head, cy, height, thick float32, vals *[player.WaveBuckets]float32, filled int) {
	drawWaveWithCache(p, r, head, cy, height, vals, filled, nil)
}

func drawWaveWithCache(p *ui.Painter, r ui.Rect, head, cy, height float32, vals *[player.WaveBuckets]float32, filled int, cache *wavePathCache) {
	var path *ui.Path
	if cache != nil && cache.path != nil &&
		cache.rect == r && cache.cy == cy && cache.height == height &&
		cache.filled == filled && cache.vals == *vals {
		path = cache.path
	} else {
		path = buildWavePath(r, cy, height, vals, filled)
		if cache != nil {
			cache.rect, cache.cy, cache.height, cache.filled, cache.vals, cache.path = r, cy, height, filled, *vals, path
		}
	}
	if path == nil {
		return
	}
	full := height + 16
	p.FillPath(path, white.Alpha(0.14))
	if head > r.X {
		p.Clip(ui.Rect{X: r.X, Y: cy - full, W: head - r.X, H: 2 * full}, 0, func() { p.FillPath(path, white.Alpha(0.3)) })
	}
}

// buildWavePath computes the smoothed waveform polygon in a single pass using
// stack arrays so painting avoids per-frame slice allocations and duplicate math.
func buildWavePath(r ui.Rect, cy, height float32, vals *[player.WaveBuckets]float32, filled int) *ui.Path {
	if filled < 2 || filled > player.WaveBuckets {
		return nil
	}
	// Against the loud parts of the song, not its one loudest moment,
	// which would flatten the rest.
	var sorted [player.WaveBuckets]float32
	copy(sorted[:filled], vals[:filled])
	slices.Sort(sorted[:filled])
	loudest := sorted[int(0.97*float32(filled-1))]
	if loudest <= 0 {
		return nil
	}
	// Eased over its neighbors, for an outline rather than a comb, and
	// curved, for the swells and the quiet parts to stand apart.
	full := height + 16
	var xs, hs [player.WaveBuckets]float32
	weights := [5]float32{0.1, 0.2, 0.4, 0.2, 0.1}
	for i := range filled {
		var v, wsum float32
		for d, wt := range weights {
			if j := i + d - 2; j >= 0 && j < filled {
				v += vals[j] * wt
				wsum += wt
			}
		}
		v /= wsum
		k := float32(math.Pow(float64(clamp01(v/loudest)), 2.2))
		// The quiet goes thinner than the bar, the loud well over it.
		xs[i] = r.X + r.W*(float32(i)+0.5)/player.WaveBuckets
		hs[i] = 1.5 + k*(full-1.5)
	}
	path := &ui.Path{}
	path.MoveTo(r.X, cy-hs[0]/2)
	path.LineTo(xs[0], cy-hs[0]/2)
	for i := 1; i < filled; i++ {
		path.LineTo(xs[i], cy-hs[i]/2)
	}
	for i := filled - 1; i >= 0; i-- {
		path.LineTo(xs[i], cy+hs[i]/2)
	}
	path.LineTo(r.X, cy+hs[0]/2).Close()
	return path
}

// drawScrubTime draws the time at, in seconds, in a little bubble over
// (x, top), kept within r's width.
func drawScrubTime(p *ui.Painter, r ui.Rect, x, top float32, at float64) {
	// To the second, as the times either side show it (the user,
	// 1.3.7-test.6: tenths were more than anyone drags to).
	s := int(max(0, at))
	text := fmt.Sprintf("%d:%02d", s/60, s%60)
	sp := ui.Span{Text: text, Size: 12, Weight: 700, Color: white, Features: "tnum"}
	tw, th := p.MeasureText(200, sp)
	w, h := tw+16, th+8
	bx := min(max(x-w/2, r.X), r.X+r.W-w)
	b := ui.Rect{X: bx, Y: top - 8 - h, W: w, H: h}
	p.Shadow(b, h/2, 0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.3))
	p.Fill(b, ui.RGBA(24, 24, 28, 0.92), h/2)
	p.RichText(b.X+8, b.Y+4, 200, sp)
}

// solid is c with no transparency: a knob's color, the bar not showing
// through it.
func solid(c ui.Color) ui.Color { return ui.RGB(c.R, c.G, c.B) }

// drawStreak draws what has played, as music plays: a streak of light,
// brightest at its head, with the smoke of the head and its glow, swelling
// with the bass.
func drawStreak(p *ui.Painter, played ui.Rect, head, cy, thick, bass float32, fill, smoke ui.Color, smoking float32) {
	p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
		From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
	drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
	glow := 9 + 8*bass
	p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
	core := thick * (1 + 0.25*bass)
	p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smoking), core/2)
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color ui.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// tickTimes redraws the view as the next second of the track begins, for
// the times shown.
func (a *app) tickTimes(c *ui.Context) {
	if a.pl.Playing() && a.pl.Ready() {
		pos := a.pl.Position()
		c.After(time.Second - pos%time.Second + 10*time.Millisecond)
	}
}

// A slider opens the volume controls. Speaker icons always toggle mute.
var iconVolumePanel = strokeIcon(`<path d="M4 3v10m0 4v4M12 3v4m0 4v10M20 3v10m0 4v4"/><circle cx="4" cy="15" r="2"/><circle cx="12" cy="9" r="2"/><circle cx="20" cy="15" r="2"/>`)

func (a *app) volumeButton(c *ui.Context, color ui.Color, size float32) {
	a.volumeButtonOn(c, color, size, false)
}

// volumeButtonOn renders the volume trigger and its popover, adapting the pane
// material, ink, and accent to dark stages when onDark is true.
func (a *app) volumeButtonOn(c *ui.Context, color ui.Color, size float32, onDark bool) {
	tint := color
	accent := a.pal.accent
	if onDark {
		accent = accentFor(accent, true)
	}
	if a.volumeOpen {
		tint = accent
	}
	b := iconButton(c.Key("volume-button"), crisp(iconVolumePanel), size, tint, "音量").Size(size+18, size+18)
	if b.Clicked() {
		switch {
		case a.volumeOpen:
			a.volumeOpen = false
		case !a.growJustShut("volume"):
			a.volumeOpen = true
		}
	}
	if b.RightClicked() {
		a.toggleMute()
	}
	b.Tooltip(fmt.Sprintf("音量 %d%% · 点击调节，右键%s", int(a.volume*100+0.5), a.muteLabel()))
	b.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	ink := a.inkOn(onDark)
	pop := popoverColors(onDark || a.pal.dark)
	k := a.growK(c, "volume", a.volumeOpen, growQuick)
	if r := b.Bounds(); (a.volumeOpen || k > growGone) && r.W > 0 && r.H > 0 {
		winW, winH := c.Size()
		const w, tall, gap = 52, 210, 8
		px := min(max(r.X+r.W/2-w/2, 8), max(8, winW-w-8))
		py := r.Y - tall - gap
		if py < 8 {
			py = min(r.Y+r.H+gap, max(8, winH-tall-8))
		}
		py = min(max(py, 8), max(8, winH-tall-8))
		full := ui.Rect{X: px, Y: py, W: w, H: tall}
		ui.Overlay(c, func() {
			spec := growSpec{key: "volume", k: k, open: a.volumeOpen, from: r, fromRadius: min(r.H/2, 14), full: full, radius: 26, onDark: onDark}
			shape, _ := a.growPane(c, spec, func(panel ui.Element) {
				panel.Padding(11, 0, 12, 0).AlignItems(ui.Center).Gap(8).Label("音量")
				panel.Children(func() {
					ui.Textf(c, "%d%%", int(a.volume*100+0.5)).FontSize(11).FontWeight(500).FontFeatures("tnum").TextColor(ink.muted)
					a.nativeVolumeSliderOn(c, pop, accent)
					a.muteButton(c, ink.muted)
				})
			})
			// The trigger handles both clicks itself. Muting must leave a pinned slider open.
			if a.volumeOpen && ((shape.PressedOutside() && !b.Hovered()) || shape.OverlayShortcut(0, ui.KeyEscape)) {
				a.volumeOpen = false
				a.growShut("volume")
			}
		})
	}
}

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob ui.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: ui.Hex("#2b2b2e"), edge: ui.RGBA(255, 255, 255, 0.14), track: ui.RGBA(255, 255, 255, 0.16), knob: ui.Hex("#ececec")}
	}
	return popover{fill: ui.Hex("#f6f6f6"), edge: ui.RGBA(0, 0, 0, 0.12), track: ui.RGBA(0, 0, 0, 0.12), knob: ui.Hex("#ffffff")}
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider(c *ui.Context, pop popover) {
	a.nativeVolumeSliderOn(c, pop, a.pal.accent)
}

func (a *app) nativeVolumeSliderOn(c *ui.Context, pop popover, accent ui.Color) {
	const knob, track = 20, 4
	s := ui.SliderBase(c.Key("volume"), &a.volume, 0, 1).Cursor(ui.CursorPointer).Vertical().Size(knob+8, 124).PaddingY(knob / 2).
		Step(0.01).Label("音量")
	s.AutoFocus()
	if s.Changed() {
		a.pl.SetVolume(a.volume)
		a.keepVolume()
	}
	s.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	pressed := s.Pressed()
	v := float32(a.volume)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, ui.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed {
			fill = fill.Mix(ui.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Stroke(k, ui.RGBA(0, 0, 0, 0.08), knob/2, 0.5)
	})
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	// One wheel notch is about 100 DIPs, and should be five percent; a
	// touchpad's finer deltas stay fine.
	a.volume = min(1, max(0, a.volume-float64(ev.DY)/2000))
	a.pl.SetVolume(a.volume)
	a.keepVolume()
	return true
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

func (a *app) muteLabel() string {
	if a.volume == 0 {
		return "取消静音"
	}
	return "静音"
}

// muteButton is the speaker, which mutes and unmutes.
func (a *app) muteButton(c *ui.Context, color ui.Color) {
	label := a.muteLabel()
	b := iconButton(c.Key("mute"), volumeIcon(a.volume), 16, color, label).Tooltip(label)
	b.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 1 {
			a.toggleMute()
			return true
		}
		return false
	})
	if b.Clicked() {
		a.toggleMute()
	}
}

func (a *app) toggleMute() {
	if a.volume > 0 {
		a.mutedFrom, a.volume = a.volume, 0
	} else if a.mutedFrom > 0 {
		a.volume = a.mutedFrom
	} else {
		a.volume = 0.5
	}
	a.pl.SetVolume(a.volume)
	a.keepVolume()
}

// transport is the row of controls: the play mode, previous, play, next.
func (a *app) transport(c *ui.Context, color, dim, on ui.Color, size float32) {
	a.transportRow(c, color, dim, on, size, false)
}

// With no room for a tools column, use the spacer opposite the mode
// button for the queue. The entire transport must fit in 160 points.
func (a *app) transportRow(c *ui.Context, color, dim, on ui.Color, size float32, inlineQueue bool) {
	pl := a.pl
	gap := size * 0.5
	if inlineQueue {
		size, gap = 16, 2
	}
	ui.Row(c).Gap(gap).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		// One button goes through the modes, lit but in order.
		mode := pl.Mode()
		tint := on
		if mode == player.ModeOrder {
			tint = dim
		}
		if iconButton(c.Key("mode"), modeIcon(mode), size*0.62, tint, mode.Name()).Clicked() {
			a.say("mode", pl.CycleMode().Name())
		}
		if iconButton(c.Key("prev"), iconPrev, size*0.85, color, "上一首").Clicked() {
			pl.Prev()
		}
		play := playButton(c.Key("play"), pl.Playing(), size*1.25, color)
		a.playSpot = play.LayoutBounds()
		if a.playFlies != nil {
			a.playFlies(play)
		}
		if play.Clicked() {
			pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, size*0.85, color, "下一首").Clicked() {
			pl.Next()
		}
		// As wide as the mode's button, for play to stay in the middle.
		if inlineQueue {
			a.queueButton(c, dim, 12)
		} else {
			ui.Box(c).Width(size*0.62 + 16).Height(1)
		}
	})
}

// modeIcon is the icon of play mode m.
func modeIcon(m player.PlayMode) *ui.SVG {
	switch m {
	case player.ModeLoop:
		return iconRepeat
	case player.ModeOne:
		return iconRepeat1
	case player.ModeShuffle:
		return iconShuffle
	}
	return iconOrder
}

// barCenteredMiddle is the least middle, controls over the progress, kept
// centered between sides of one width.
const barCenteredMiddle = 400

// The bar of glass floats as a capsule, its corners concentric with those of
// the cover it holds, in the room the bar along the foot takes: pages don't
// change for it.
const (
	glassBarSide  = 14
	glassBarFoot  = 12
	glassBarInset = 12 // around the cover
)

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume. With LiquidGlass, it floats over the
// page as a capsule of glass, which what scrolls under it bends through.
func (a *app) playerBar(c *ui.Context, foreground float32) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes(c)
	liquid := a.settings.playerGlass()
	// Floating is the bar's shape, glass its material: a capsule may be
	// plain, where glass is off or the desktop asks for opaque (#69).
	floats := a.settings.barFloats()
	a.barScrub.lens = liquid && floats
	// Glass shows anything through: what is on it keeps its contrast by
	// being stronger than over the plain page.
	muted, faint, timeInk, track, cover := p.muted, p.faint, p.muted, p.press, float32(8)
	glassH := float32(playerBarHeight - glassBarFoot)
	if liquid {
		muted, faint, timeInk, track = p.text.Alpha(0.84), p.text.Alpha(0.74), p.text.Alpha(0.74), p.text.Alpha(0.22)
	}
	if floats {
		cover = 14
	} else if a.gradientShown() {
		// Docked over a gradient: a plain foot, none of its color in it.
		ui.Box(c.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).
			Background(barBase(p.dark))
	} else {
		// Over the foot of the page: while content is under it, its edge
		// frosts it, with a hairline along the top.
		edge := ui.Box(c.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).
			Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
		edge.Opacity(a.edgeFade(edge, a.underBottom))
	}
	// A record, as it turns.
	spinning := tr != nil && a.spins()
	if spinning {
		cover = 24
	}
	// Budget the room INSIDE the bar, not the window (whose sidebar can
	// grow). The title gets its own share before progress takes the rest.
	ww, _ := c.Size()
	available := ww - a.sideWidth(ww) - 40
	if floats {
		available = ww - a.sideWidth(ww) - 2*glassBarSide - glassBarInset - 20
	}
	compact := available < 840
	// Keep the mode adjacent to transport controls at every window width.
	// Keep the controls centered while leaving room for the title and heart.
	const toolIcon, toolGap = 18, 4
	const toolButton = toolIcon + 16 // icon and the padding of roundButton
	// What the tools draw in their room: 16 in a 2-point stroke (crisp),
	// sharp on a screen at 150 %, as heavy as 18 in 1.75.
	const toolGlyph = 16
	gap := float32(20)
	tools := float32(6*toolButton + 5*toolGap)
	songMin := float32(48 + 12 + 96 + 32 + 4)
	if compact {
		gap = 12
		tools = 3*toolButton + 2*toolGap // the queue, the speaker, the details
		// The song takes what the middle can spare, so its name fits.
		songMin = min(280, max(songMin, available-tools-2*gap-240))
	}
	// Sides of one width keep the controls centered when that leaves the
	// middle a long progress; short of it, the sides keep only what they
	// need and the middle takes the rest, off center but longest.
	middle := min(float32(600), max(available*0.45, barCenteredMiddle))
	centered := available-2*gap-2*max(songMin, tools) >= barCenteredMiddle
	sideGrow := float32(1)
	if centered {
		middle = min(middle, available-2*gap-2*max(songMin, tools))
	} else {
		middle, sideGrow = 160, 0
	}
	// Zoomed in on a small screen, less than all of it fits: the song gives
	// way first, its name and then itself, then the queue and the volume.
	// The controls always show.
	showSong, showName, showTools := true, true, true
	if short := songMin + tools + 2*gap + middle - available; short > 0 {
		const songLeast = 48 + 32 + 4 // the cover and the heart
		if songMin-short < songLeast {
			showTools = false
			tools = toolButton // the details
			short = songMin + tools + 2*gap + middle - available
		}
		songMin = min(songMin, songMin-short)
		showSong = songMin >= songLeast
		showName = songMin >= songLeast+12+56 // three characters of it
		if !showSong {
			songMin, tools = 0, 0
		}
	}
	bar := ui.Row(c).Absolute().Gap(gap).AlignItems(ui.Center)
	a.barBox = bar.LayoutBounds()
	if floats {
		bar.Left(glassBarSide).Right(glassBarSide).Bottom(glassBarFoot).Height(glassH).Padding(0, 20, 0, glassBarInset).
			Radius(glassH/2).Shadow(0, 4, 20, -5, p.cardShade)
		if liquid {
			material := a.barMaterial(p.dark)
			if g, ok := material.(barGlass); ok {
				left, right := songMin, tools
				if centered {
					left = (available - middle - 2*gap) / 2
					right = left
				}
				g.sides = [2]float32{left + glassBarInset, right + 20}
				material = g
			}
			bar.Material(material)
		} else {
			a.plainPane(bar, false)
		}
	} else {
		bar.Left(0).Right(0).Bottom(0).Height(playerBarHeight).PaddingX(20)
	}
	bar.Children(func() {
		// What plays, with the heart.
		ui.Row(c.Key("song-info")).Grow(sideGrow).Basis(0).MinWidth(songMin).Gap(4).AlignItems(ui.Center).Opacity(foreground).Children(func() {
			if !showSong {
				return
			}
			if tr == nil {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(48, 48).Radius(cover).Background(p.hover).Center().Children(func() {
						ui.Icon(c, iconNote).Size(18, 18).TextColor(faint)
					})
					ui.Text(c, "未在播放").FontSize(13).TextColor(muted)
				})
				return
			}
			info := actionBase(c.Key("info")).Grow(1).Gap(12).AlignItems(ui.Center).MinWidth(0).Label("打开正在播放")
			hovered := info.Hovered()
			info.Children(func() {
				art := ui.Box(c).Size(48, 48).Shrink(0).Label("播放栏封面").Cursor(ui.CursorPointer)
				// Its menu makes the cover clickable, which takes the click
				// from info: it opens Now Playing itself.
				a.coverContext(art, tr)
				if art.Clicked() {
					a.nowPlaying = true
				}
				a.barSpot.cover = art.LayoutBounds()
				a.lifted(art)
				art.Children(func() {
					// Another song's comes in over the last one's.
					var shown ui.Element
					if spinning {
						shown = a.barDisc(c, tr, 48, discFrame)
					} else {
						shown = a.cover(c.Key(tr.ID), tr.Album.PicURL, 120, 48, cover)
					}
					shown.Shadow(0, 2, 8, 0, p.cardShade).
						Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Scale: 0.9}, Exit: &ui.Motion{Scale: 0.9}})
					if hovered {
						ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(cover).Center().
							Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
							ui.Icon(c, iconDown).Size(18, 18).Rotate(180)
						})
					}
				})
				if !showName {
					return
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					rate, bits := pl.SourceFormat()
					badge, detail := playerBarStreamMeta(pl.Stream(), rate, bits)
					titleTip := tr.Name
					if detail != "" {
						titleTip += " · " + detail
					}
					line, title := a.marqueeLine(c.Key(tr.ID), "bar-title", tr.Name, 13.5, 600, 0)
					line.Label("播放栏歌名").Tooltip(titleTip).
						Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Y: 10}, Exit: &ui.Motion{Y: -10}})
					a.barSpot.title = title.LayoutBounds()
					if a.npTitleFlying() {
						title.Opacity(0)
					}
					// What it is waiting on shows in place of the artists.
					var sub string
					var tip string
					color := muted
					switch {
					case pl.Loading():
						sub = "正在缓冲…"
					case pl.Err() != "":
						sub, color = pl.Err(), p.accent
					case pl.OutputErr() != nil:
						sub, color = "请重连输出设备", p.accent
						tip = "没有可用的输出设备。请重新连接耳机或音箱，或切换系统音频输出。"
					}
					if sub != "" {
						if tip == "" {
							tip = sub
						}
						ui.Text(c, sub).FontSize(12).TextColor(color).SingleLine().Label(tip).Tooltip(tip)
						return
					}
					artistTip := tr.ArtistNames()
					if detail != "" {
						if artistTip != "" {
							artistTip += " · " + detail
						} else {
							artistTip = detail
						}
					}
					leftW := songMin
					if centered {
						leftW = (available - middle - 2*gap) / 2
					}
					creditW := leftW - (48 + 12 + 32 + 4)
					if badge != "" && creditW >= 164 {
						badgeBg, badgeBorder, badgeFg := p.accent.Alpha(0.12), p.accent.Alpha(0.32), p.accent
						if liquid {
							badgeBg, badgeBorder, badgeFg = p.text.Alpha(0.12), p.text.Alpha(0.24), p.text.Alpha(0.88)
						}
						badgeTip := detail
						if badgeTip == "" {
							badgeTip = badge
						}
						ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
							a.artistLinks(c, tr, muted, p.text).FontSize(12).SingleLine().Label("播放栏歌手").Tooltip(artistTip).Shrink(1).MinWidth(0)
							ui.Box(c.Key("bar-quality")).Height(15).Padding(0, 5).Radius(4).Shrink(0).Center().
								Background(badgeBg).Border(0.5, badgeBorder).Label("音质：" + badge).Tooltip(badgeTip).Children(func() {
								ui.Text(c, badge).FontSize(10.5).FontWeight(600).TextColor(badgeFg).SingleLine()
							})
						})
					} else {
						a.artistLinks(c, tr, muted, p.text).FontSize(12).SingleLine().Shrink(1).MinWidth(0).Label("播放栏歌手").Tooltip(artistTip)
					}
				})
			})
			if info.Clicked() {
				a.nowPlaying = true
			}
			a.likeButton(c.Key("like"), tr, 16, muted).Shrink(0)
		})

		// Controls over the progress.
		ui.Column(c.Key("transport")).Width(middle).Grow(1 - sideGrow).Shrink(0).Gap(0).AlignItems(ui.Stretch).Opacity(foreground).Children(func() {
			a.playFlies = a.lifted
			a.transportRow(c, p.text, muted, p.accent, 21, !showTools)
			a.playFlies = nil
			a.barSpot.play = a.playSpot
			if tr == nil {
				return
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, clock(a.scrubPos(&a.barScrub))).FontSize(10.5).FontFeatures("tnum").TextColor(timeInk).MinWidth(34).Shrink(0).SingleLine().TextAlign(ui.End)
				scrub := a.scrubber(c.Key("bar-scrub"), &a.barScrub, track, p.text.Alpha(0.75), 14, p.accent).Grow(1)
				a.barSpot.scrub = scrub.LayoutBounds()
				a.barSpot.radius, a.barSpot.track, a.barSpot.fill, a.barSpot.smoke = cover, track, p.text.Alpha(0.75), p.accent
				a.lifted(scrub)
				ui.Text(c, clock(pl.Duration())).FontSize(10.5).FontFeatures("tnum").TextColor(timeInk).MinWidth(34).Shrink(0).SingleLine()
			})
		})

		// The floating windows, the volume, and the song's details.
		ui.Row(c.Key("bar-tools")).Grow(sideGrow).Basis(0).MinWidth(tools).Justify(ui.End).AlignItems(ui.Center).Gap(toolGap).Opacity(foreground).Children(func() {
			lines, _ := a.pl.Lyrics()
			hasLyrics := tr != nil && len(lines) > 0
			desk := muted
			if a.settings.DeskLyrics {
				desk = p.accent
			}
			if !compact {
				deskBtn := iconButton(c.Key("desk-lyrics"), crisp(iconSubtitles), toolGlyph, desk, "桌面歌词").Size(toolButton, toolButton)
				if !hasLyrics && !a.settings.DeskLyrics {
					deskBtn.Disabled(true).Tooltip("当前歌曲没有可用歌词")
				}
				a.deskBtn = deskBtn.LayoutBounds()
				if deskBtn.Clicked() {
					a.toggleDeskLyrics()
				}
			}
			// The second line may be either a translation or a reading.
			trans := muted
			under := a.lyricUnder()
			if hasLyrics && under != 0 {
				trans = p.accent
			}
			tip := "歌词：" + lyricUnderLabels[under] + " · 点击切换原文、意译或音译"
			if !hasLyrics {
				tip = "当前歌曲没有可用歌词"
			}
			if !compact && iconButton(c.Key("lyric-trans"), crisp(iconTranslate), toolGlyph, trans, "歌词翻译").Tooltip(tip).Size(toolButton, toolButton).Disabled(!hasLyrics).Clicked() {
				a.toggleLyricTrans()
			}
			if !compact && tr != nil && tr.ProgramID == 0 {
				add := iconButton(c.Key("add-to-playlist"), crisp(iconBarAdd), toolGlyph, muted, "添加到歌单").Size(toolButton, toolButton)
				if add.Clicked() {
					a.addToPlaylistMenu(add, tr)
				}
			}
			if showTools {
				a.queueButton(c, muted, toolGlyph)
				a.volumeButton(c, p.text.Alpha(0.75), toolGlyph)
			}
			if tr != nil && showSong {
				if compact {
					a.songMenuLabeled(c.Key("details"), tr, false, toolGlyph, muted, "歌曲详情", a.compactPlayerActions(false)).Size(toolButton, toolButton)
				} else {
					a.songMenuLabeled(c.Key("details"), tr, false, toolGlyph, muted, "歌曲详情").Size(toolButton, toolButton)
				}
			}
		})
	})
}

// playerBarStreamMeta extracts a compact quality tag (e.g. "无损" / "Hi-Res")
// and a cleanly joined tooltip detail string (without empty double separators)
// from the active stream metadata.
func playerBarStreamMeta(st *model.Stream, rate, bits int) (badge, detail string) {
	if st == nil {
		return "", ""
	}
	tier, _ := qualityTier(st, rate, bits)
	badge = tier
	src := strings.TrimSpace(st.SourceName)
	qual := strings.TrimSpace(st.SourceQuality)
	if badge == "" && qual != "" {
		low := strings.ToLower(qual)
		switch {
		case strings.Contains(low, "hi-res") || strings.Contains(low, "hires"):
			badge = "Hi-Res"
		case strings.Contains(qual, "无损") || strings.Contains(low, "flac") || strings.Contains(low, "wav"):
			badge = "无损"
		case len([]rune(qual)) <= 6:
			badge = qual
		}
	}
	var parts []string
	if src != "" {
		parts = append(parts, src)
	}
	if qual != "" {
		parts = append(parts, qual)
	} else if tier != "" {
		parts = append(parts, tier)
	}
	detail = strings.Join(parts, " · ")
	return badge, detail
}
