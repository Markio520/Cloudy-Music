package motion

import (
	"math"
	"time"
)

// How the soft band (SoftBand) lies about where the singing is, in ems: a
// short front, a longer back.
const (
	BandFront = 0.18
	BandBack  = 0.55
)

// waveReach is how many lines off the wave (LineWave) still falls behind.
const waveReach = 4

// handShare is the share of a change of line in which the light passes.
const handShare = 0.45

// A LinePose is how a line shows. Alpha is its light as a whole, and Focus
// how much of its light comes from being sung, so that ink sung as far as
// fill has
//
//	Alpha * mix(1, mix(Unsung, Sung, fill), Focus)
type LinePose struct {
	Focus        float64
	Alpha        float64
	Unsung, Sung float64
	// Lag is how much of the way from Frame.From's place to Frame.Anchor's
	// the line has still to go, 1 to 0.
	Lag float64
	// Scale is its size, of the size all lines are laid out at.
	Scale float64
	// Shift is how far down it stands off its place, in ems.
	Shift float64
	// Slot is its place in Pair: 0 the main line's, 1 the next's under it,
	// -1 and 2 where lines leave to and come from. 0 in the others.
	Slot float64
	// Blur is how far out of focus it may be, 0 to 1, where the listener
	// has blur on.
	Blur float64
}

// turn is a change of line at a time: which stop it goes to, for how long
// it has, and how lit the one before still was.
type turn struct {
	k            int
	since        float64
	length, step float64
	before       float64 // light of the stop before as it began
	lit          float64 // light of stop k, less as a break shows
}

func (t *Track) turnAt(c Config, pos float64) turn {
	u := turn{k: t.stopAt(pos)}
	if u.k < 0 {
		return u
	}
	at := t.lines[t.stops[u.k]].at
	u.since = pos - at
	u.length, u.step = c.change()
	quiet := u.length
	if u.k+1 < len(t.stops) {
		// Over well before the next begins, however soon that is.
		room, whole := 0.6*(t.lines[t.stops[u.k+1]].at-at), u.length+waveReach*u.step
		if whole > room {
			u.length, u.step = u.length*room/whole, u.step*room/whole
		}
	}
	if u.k > 0 {
		if _, _, ok := t.quietAfter(u.k - 1); !ok {
			u.before = 1
		}
	}
	u.lit = 1
	if from, _, ok := t.quietAfter(u.k); ok && pos >= from {
		u.lit = 1 - eased(pos-from, quiet)
	}
	return u
}

// hand is how far the light has passed from the stop before to this.
func (u turn) hand() float64 { return eased(u.since, handShare*u.length) }

// rest is how line i shows with the reading at stop k for good, lit as far
// as lit.
func (t *Track) rest(c Config, i, k int, lit float64) LinePose {
	a := t.stops[k]
	p := LinePose{Scale: 1, Unsung: 1, Sung: 1}
	if i == a {
		p.Alpha = mix(0.62, 1, lit)
		return p
	}
	next := k+1 < len(t.stops) && t.stops[k+1] == i
	d, side := i-a, 1.0
	if d < 0 {
		d, side = -d, -1
	}
	if next || k > 0 && t.stops[k-1] == i {
		d = 1
	}
	step := func(vs ...float64) float64 { return vs[min(d, len(vs))-1] }
	n := c.amount()
	switch c.Style {
	case LineWave:
		p.Alpha = step(0.5, 0.42, 0.34)
	case Pair:
		p.Scale = 0.92 - 0.08*n
		switch {
		case next:
			p.Slot = 1
		case i < a:
			p.Slot = -1
		default:
			p.Slot = 2
		}
	case Focus:
		p.Alpha = step(0.62, 0.46, 0.34, 0.26)
		p.Scale = 0.94 - 0.06*n - 0.04*step(0, 1)
		p.Shift = side * (0.12 + 0.13*n)
		p.Blur = step(0, 0.4, 0.7, 1)
	default:
		p.Alpha = 0.5
	}
	if next {
		p.Alpha = 0.62
	}
	return p
}

// FrameContext caches per-frame turn state at a playback position so querying
// Line and Words across many lines avoids repeating turnAt binary searches.
type FrameContext struct {
	track *Track
	cfg   Config
	at    float64
	u     turn
	hand  float64
	plain bool
}

// FrameContextAt prepares per-frame turn state for querying multiple lines at pos.
func (t *Track) FrameContextAt(c Config, pos time.Duration) FrameContext {
	at := ms(pos)
	fc := FrameContext{
		track: t,
		cfg:   c,
		at:    at,
		plain: len(t.stops) == 0 || t.plain,
	}
	if !fc.plain {
		fc.u = t.turnAt(c, at)
		if fc.u.k >= 0 {
			fc.hand = fc.u.hand()
		}
	}
	return fc
}

// Line returns how line i shows in this frame context.
func (fc FrameContext) Line(i int) LinePose {
	if fc.plain {
		return LinePose{Alpha: 1, Scale: 1, Unsung: 1, Sung: 1}
	}
	t, c, u := fc.track, fc.cfg, fc.u
	p := t.rest(c, i, max(u.k, 0), u.lit)
	if u.k >= 0 {
		was := t.rest(c, i, max(u.k-1, 0), u.before)
		hand := fc.hand
		e := t.travel(c, u, i)
		ink := e
		switch {
		case i == t.stops[u.k]:
			ink, p.Focus = hand, hand*u.lit
		case u.k > 0 && i == t.stops[u.k-1]:
			ink, p.Focus = hand, (1-hand)*u.before
		case c.Style == Pair:
			// The next comes in once its place is free.
			ink = eased(u.since-0.4*u.length, 0.6*u.length)
		}
		p.Alpha = mix(was.Alpha, p.Alpha, ink)
		p.Scale = mix(was.Scale, p.Scale, e)
		p.Shift = mix(was.Shift, p.Shift, e)
		p.Slot = mix(was.Slot, p.Slot, e)
		p.Blur = mix(was.Blur, p.Blur, e)
		if u.k > 0 {
			p.Lag = 1 - e
		}
	}
	if t.reason(c, i) == ByWord {
		p.Unsung, p.Sung = c.tone()
	}
	return p
}

// Line returns how line i shows at pos.
func (t *Track) Line(c Config, pos time.Duration, i int) LinePose {
	return t.FrameContextAt(c, pos).Line(i)
}

// travel is how far line i is on its way in a change of line.
func (t *Track) travel(c Config, u turn, i int) float64 {
	if c.Style != LineWave || c.Mode != Full {
		return eased(u.since, u.length)
	}
	d := i - t.stops[u.k]
	if d < 0 {
		d = -d
	}
	// Off at once and slowing: the lines arrive, one after another.
	x := u.since - u.step*float64(min(d, waveReach))
	if x >= u.length {
		return 1
	}
	return 1 - math.Pow(1-clamp01(x/u.length), 3)
}

// tone is the light of a line's ink not sung and sung. Where a highlight
// goes over the ink sung, it leaves room for it.
func (c Config) tone() (unsung, sung float64) {
	if c.Mode == Full {
		switch c.Style {
		case SoftBand:
			return 0.46, 0.72
		case Afterglow:
			return 0.44, 0.70
		}
	}
	return 0.46, 1
}

// A WordPose is how a word of a line shows.
type WordPose struct {
	// Fill is how much of its ink is sung, along the way it is read.
	Fill float64
	// Band is how strong the soft band is about Fill, 0 for none, within
	// the word's ink (SoftBand).
	Band float64
	// Lift is how far it is raised, in ems, and Scale its size, about the
	// middle of its baseline (Lift). FitScale keeps a wide one in its place.
	Lift, Scale float64
	// Glow is how strong the light within its sung ink is, and Reach how
	// far it goes, of half the ink sung, from the middle of that (Afterglow).
	Glow, Reach float64
}

// FitScale is the scale to draw words width ems wide at, for one of scale:
// no more than 0.06 em past either end, short of the words beside them.
func FitScale(scale, width float64) float64 {
	if width <= 0 {
		return 1
	}
	return min(scale, 1+0.12/width)
}

// Words returns how the words of line i show in this frame context, in dst if
// it is long enough.
func (fc FrameContext) Words(i int, dst []WordPose) []WordPose {
	t, c, at, u := fc.track, fc.cfg, fc.at, fc.u
	ws := t.lines[i].words
	if cap(dst) < len(ws) {
		dst = make([]WordPose, len(ws))
	}
	dst = dst[:len(ws)]
	line := -1
	if !fc.plain && u.k >= 0 {
		line = t.stops[u.k]
	}
	live, light := false, 0.0
	if t.reason(c, i) == ByWord && u.k >= 0 {
		if i == line {
			live, light = true, u.lit
		} else if u.k > 0 && i == t.stops[u.k-1] && fc.hand < 1 {
			live, light = true, (1-fc.hand)*u.before
		}
	}
	for w := range dst {
		p := WordPose{Scale: 1}
		switch {
		case live:
			p.Fill = fill(c, ws, w, at)
			if c.Mode == Full {
				c.decorate(&p, ws, w, at, light)
			}
		case i <= line:
			p.Fill = 1
		}
		dst[w] = p
	}
	return dst
}

// Words returns how the words of line i show at pos, in dst if it is long
// enough. They matter only while the line's Focus is above 0.
func (t *Track) Words(c Config, pos time.Duration, i int, dst []WordPose) []WordPose {
	return t.FrameContextAt(c, pos).Words(i, dst)
}

// fill is lyrics.SungAt, asked of a word.
func fill(c Config, ws []word, i int, at float64) float64 {
	w := ws[i]
	switch {
	case at < w.from:
		return 0
	case c.Mode == Still, i+1 < len(ws) && at >= ws[i+1].from, at >= w.end, w.end <= w.start:
		return 1
	}
	return (at - w.start) / (w.end - w.start)
}

const (
	bandRise = 80.0
	bandTail = 180.0
)

// bandAt is how strong the soft band is after the first of w, of the most it
// gets: on its way from what the word before left of it to its own in w,
// hardly any in the shortest, then going, past the end of w. It takes as long
// to get there in any word, so that one short word among long ones is no blink.
func (w word) bandAt(since float64) float64 {
	d := w.to - w.from
	on := mix(w.band, smooth(d/160), smooth(min(since, d)/bandRise))
	if since > d {
		on *= 1 - eased(since-d, bandTail)
	}
	return on
}

// liftTimes is how long words sung for d take to rise and to fall.
func liftTimes(d float64) (up, down float64) {
	return min(120, 0.4*d), min(max(0.5*d, 80), 180)
}

// glowTimes is how long a note of d opens, how long it is held, at most 6 s,
// and how long the light takes to go after it.
func glowTimes(d float64) (open, held, after float64) {
	held = min(d, 6000)
	return min(0.4*held, 800), held, min(max(0.35*held, 160), 700)
}

// decorate adds what the style does to word i.
func (c Config) decorate(p *WordPose, ws []word, i int, at, light float64) {
	w := ws[i]
	switch c.Style {
	case SoftBand:
		if w.to <= w.from || at < w.from || w.after >= 0 && at >= ws[w.after].from {
			return
		}
		p.Band = light * (0.6 + 0.4*c.amount()) * w.bandAt(at-w.from)
	case Lift:
		d := w.gTo - w.gFrom
		if d <= 0 || at < w.gFrom {
			return
		}
		up, down := liftTimes(d)
		on := light * smooth(d/240)
		if at < w.gTo {
			on *= eased(at-w.gFrom, up)
		} else {
			on *= 1 - eased(at-w.gTo, down)
		}
		n := c.amount()
		p.Lift, p.Scale = on*(0.03+0.03*n), 1+on*(0.02+0.03*n)
	case Afterglow:
		d := w.to - w.from
		if d <= 0 || at < w.from {
			return
		}
		open, held, after := glowTimes(d)
		// A light touch on any word; the whole of it on notes held.
		most := light * (0.5 + 0.5*c.amount()) * (0.2*smooth(d/300) + 0.8*smooth((d-400)/1000))
		switch x := at - w.from; {
		case x < open:
			e := smooth(x / open)
			p.Glow, p.Reach = most*e, e
		case x < held:
			e := smooth((x - open) / (held - open))
			p.Glow, p.Reach = most*mix(1, 0.25, e), mix(1, 0.4, e)
		case x < held+after:
			p.Glow, p.Reach = most*0.25*(1-smooth((x-held)/after)), 0.4
		}
	}
}

// A Schedule is when the lyrics have to be drawn again while they play.
type Schedule struct {
	// Moving says something changes from this moment on: the next frame too.
	Moving bool
	// Wakes says something changes at Wake at the latest, a media time
	// after this one. Not Moving, nothing does before it; with neither,
	// nothing ever does.
	Wakes bool
	Wake  time.Duration
}

// Next returns when, playing on from pos, there is something new to draw.
// Paused there never is. The dots of a break, which each end draws in its
// own way, are not in it, but for their coming and going.
func (t *Track) Next(c Config, pos time.Duration) Schedule {
	var s Schedule
	if len(t.stops) == 0 || t.plain {
		return s
	}
	at, wake := ms(pos), math.Inf(1)
	during := func(from, to float64) {
		if at < from && to >= from {
			wake = min(wake, from)
		} else if at < to {
			s.Moving = true
		}
	}
	u := t.turnAt(c, at)
	if u.k >= 0 {
		from := t.lines[t.stops[u.k]].at
		during(from, from+u.length+waveReach*u.step)
	}
	if u.k+1 < len(t.stops) {
		during(t.lines[t.stops[u.k+1]].at, math.Inf(1))
	}
	if from, _, ok := t.quietAfter(u.k); ok {
		length, _ := c.change()
		if u.k < 0 {
			length = 0
		}
		during(from, from+length)
	}
	if u.k >= 0 && t.reason(c, t.stops[u.k]) == ByWord {
		ws := t.lines[t.stops[u.k]].words
		for i, w := range ws {
			if c.Mode == Still {
				during(w.from, w.from)
				continue
			}
			during(w.from, w.to)
			if c.Mode != Full {
				continue
			}
			if c.Style == Lift && i == w.last && w.gTo > w.gFrom {
				up, down := liftTimes(w.gTo - w.gFrom)
				during(w.gFrom, w.gFrom+up)
				during(w.gTo, w.gTo+down)
			}
			if w.to <= w.from {
				continue
			}
			switch c.Style {
			case SoftBand:
				to := w.to + bandTail
				if w.after >= 0 {
					to = min(to, ws[w.after].from)
				}
				during(w.to, to)
			case Afterglow:
				_, held, after := glowTimes(w.to - w.from)
				during(w.from+held, w.from+held+after)
			}
		}
	}
	if s.Wakes = !math.IsInf(wake, 1); s.Wakes {
		s.Wake = dur(wake)
	}
	return s
}
