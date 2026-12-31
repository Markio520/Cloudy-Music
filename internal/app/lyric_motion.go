package app

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 歌词动效: Now Playing's lyrics in the styles of package lyrics/motion,
// beside the classic ones (timedLines), which stay as they are. The package
// says how each line and word shows at a time in the song
// (docs/architecture/lyric-motion.md); here its shares and ems become
// places, sizes and light.
//
// All lines are laid out once, at one size. The view is built only as the
// line changes: its elements hold the lines' room, and take the pointer and
// the keyboard. What moves is painted over them by one drawing (paint), in
// frames that only paint, from the time in the song alone.

const (
	motionPadX   = 12 // about a line, in its box, as the classic lines have
	motionPadY   = 10
	motionSubGap = 6   // between a line and its translation
	motionSub    = 0.6 // a translation's light, of its line's: under that of ink sung in any style
	motionEdge   = 24  // what lines fade within by the pane's top and foot
	motionAnchor = 0.3 // how far down the pane the line sung is read
	motionClose  = 0.4 // how much closer, in ems, a line comes to the one it leaves in a wave
	motionSeat   = 0.6 // how far off, in ems, Pair's lines leave to and come from
)

// motionLook is what the lines' layout depends on.
type motionLook struct {
	width, size          float32
	family               string
	center, trans, roman bool
	weight               int
	lineHeight, subSize  float32
	sparse               bool // a preview's lines, set close
}

// motionLine is a line of lyrics laid out: its room is h high, from top.
type motionLine struct {
	text   *sweepLayout
	ink    *motionInk // where its words are, found as it is first lit
	sub    *ui.TextLayout
	subH   float32
	top, h float32
	blank  bool
	right  bool    // set from the right, as Arabic is
	hover  float32 // how far lit under the pointer
}

// motionShown is how the lyrics last showed, which a jump starts from.
type motionShown struct {
	ok     bool
	at     time.Time
	pos    time.Duration
	view   float32 // how far down the lines the reading was
	browse bool
	style  motion.Style
}

// motionStage is lyrics laid out to be painted in a style: Now Playing's,
// and a preview's.
type motionStage struct {
	from  *lyrics.Line // the lyrics it is of, with n
	n     int
	lines []lyrics.Line
	track *motion.Track
	look  motionLook
	laid  []motionLine
	total float32

	words []motion.WordPose // reused from frame to frame
	last  motionShown
	// off is how far off its place the view was after a jump, at offAt,
	// going back to none (motion.Redirect).
	off   float32
	offAt time.Time
	// open is how far Pair is opened to all lines, for the listener to look
	// through them, on its way since openAt from openFrom.
	open, openFrom float32
	openAt         time.Time
	openTo         bool

	on      bool    // Now Playing shows it, not the classic lyrics
	win     ui.Rect // the pane as built last
	layouts int     // how often the lines were laid out, for the tests
	paints  int     // and painted
	asked   int     // and asked for the next frame, rather than one at a time
}

// take has the stage show lines, from their beginning if they are others.
func (s *motionStage) take(lines []lyrics.Line) {
	var from *lyrics.Line
	if len(lines) > 0 {
		from = &lines[0]
	}
	if s.track != nil && s.from == from && s.n == len(lines) {
		return
	}
	*s = motionStage{from: from, n: len(lines), lines: lines, track: motion.Prepare(lines), words: s.words, on: s.on, win: s.win, layouts: s.layouts, paints: s.paints, asked: s.asked}
}

// lay lays the lines out as look says, unless they are, and reports whether
// it did.
func (s *motionStage) lay(look motionLook) bool {
	if s.look == look && s.laid != nil || look.width <= 0 {
		return false
	}
	s.look = look
	s.layouts++
	s.laid = make([]motionLine, len(s.lines))
	font := s.font()
	shape := ui.TextShape{Width: look.width}
	if look.center {
		shape.Align = ui.Center
	}
	padY, gap := s.pads()
	top := float32(0)
	for i, l := range s.lines {
		ln := &s.laid[i]
		ln.top = top
		if strings.TrimSpace(l.Text) == "" {
			ln.blank = true
			continue
		}
		words := l.Words
		if !l.Timed || len(words) == 0 {
			words = []lyrics.Word{{Text: l.Text}}
		}
		spacing := float32(npLyricSpacing)
		if look.sparse {
			spacing *= look.size / 30
		}
		ln.text = shapeSweep(words, font, look.width, spacing, look.center)
		ln.right = !look.center && scriptDir(l.Text) < 0
		sub := ""
		if look.trans && l.Translation != "" {
			sub = l.Translation
		} else if look.roman {
			sub = l.Roman
		}
		ln.h = ln.text.h + 2*padY
		if sub != "" {
			ln.sub = ui.ShapeRichTextWith([]ui.Span{{Text: sub}}, ui.Font{Family: look.family, Size: look.subSize, Weight: 600}, shape)
			_, ln.subH = ln.sub.Size()
			ln.h += motionSubGap + ln.subH
		}
		top += ln.h + gap
	}
	s.total = max(0, top-gap)
	// Laid out anew, they show where they belong.
	s.off, s.last.ok = 0, false
	return true
}

func (s *motionStage) font() ui.Font {
	return ui.Font{Family: s.look.family, Size: s.look.size, Weight: s.look.weight, LineHeight: s.look.lineHeight}
}

// pads are the room over and under a line in its box, and between boxes.
func (s *motionStage) pads() (padY, gap float32) {
	if s.look.sparse {
		return s.look.size * 0.16, 0
	}
	return motionPadY, interludeGap
}

// dot is how wide the dots of a break are, and room what they take.
func (s *motionStage) dots() (dot, room float32) {
	st := linesStyle{size: s.look.size}
	_, gap := s.pads()
	return interludeDot(st), interludeHeight(st) + gap
}

// motionView is where the reading is in the lines laid out, at a time.
type motionView struct {
	frame      motion.Frame
	fc         motion.FrameContext
	anchorPose motion.LinePose
	pos        time.Duration
	// view is how far down the lines the reading goes to, and way how far
	// before it it comes from: a line shows Lag of way lower.
	view, way float32
	// A break's dots stand before line dots, or none, -1: open so far, and
	// lit from from until to.
	dots     int
	open     float32
	from, to time.Duration
	stirs    bool // what the dots open and close in is under way
}

// breakTime is how long the dots take to open and to close.
func breakTime(cfg motion.Config) time.Duration {
	switch cfg.Mode {
	case motion.Still:
		return 0
	case motion.Lite:
		return 160 * time.Millisecond
	}
	return 360 * time.Millisecond
}

func partOf(d, whole time.Duration) float32 {
	if d >= whole {
		return 1
	}
	return ease01(float32(d) / float32(whole))
}

// place is how far down the pane line i is read, and view how far down the
// lines that is, with the pane high high and focus over the first line.
func (s *motionStage) place(cfg motion.Config, i int, high, focus float32) float32 {
	need := s.laid[i].h
	if cfg.Style == motion.Pair {
		if n := s.after(i); n >= 0 {
			_, gap := s.pads()
			// With the next, or without where they have not the room.
			if both := need + gap + s.laid[n].h; both <= high {
				need = both
			}
		}
	}
	return min(focus, max(0, high-need))
}

// after is the next line with text, or -1.
func (s *motionStage) after(i int) int {
	for n := i + 1; n < len(s.laid); n++ {
		if !s.laid[n].blank {
			return n
		}
	}
	return -1
}

func (s *motionStage) viewAt(cfg motion.Config, pos time.Duration, high, focus float32) motionView {
	v := motionView{frame: s.track.At(cfg, pos), pos: pos, dots: -1}
	f := v.frame
	if f.Anchor < 0 {
		return v
	}
	v.fc = s.track.FrameContextAt(cfg, pos)
	v.anchorPose = v.fc.Line(f.Anchor)
	of := func(i int) float32 { return focus + s.laid[i].top - s.place(cfg, i, high, focus) }
	v.view = of(f.Anchor)
	from := of(f.From)
	whole := breakTime(cfg)
	if f.Quiet {
		since := pos - f.QuietFrom
		v.dots, v.open, v.from, v.to = f.Next, partOf(since, whole), f.QuietFrom, f.QuietTo
		if f.Line < 0 {
			v.dots = f.Anchor
		}
		v.stirs = since < whole
		// The reading goes on to them.
		if cfg.Style != motion.Pair && f.Line >= 0 {
			v.view = lerp(v.view, s.laid[v.dots].top, v.open)
		}
	} else if f.Line >= 0 {
		// They close up as the line they stood for begins.
		at := s.lines[f.Line].At
		if since := pos - at; since < whole {
			if b := s.track.At(cfg, at-time.Millisecond); b.Quiet {
				v.dots, v.open, v.from, v.to, v.stirs = f.Line, 1-partOf(since, whole), b.QuietFrom, b.QuietTo, true
			}
		}
		if f.From != f.Anchor && cfg.Style != motion.Pair {
			if b := s.track.At(cfg, at-time.Millisecond); b.Quiet {
				from = s.laid[f.Anchor].top
			}
		}
	}
	v.way = v.view - from
	return v
}

// motionPaint is what a stage is painted with, but for the time in the song.
type motionPaint struct {
	box ui.Rect // the pane
	// focus is the room over the first line, which the reading place is at.
	focus   float32
	scroll  float32 // how far the lines are scrolled, while browse
	browse  bool    // the listener looks through them: they stay
	playing bool
	speed   float64
	rate    float32 // the most frames a second lighting words takes
	edges   bool    // lines fade by the pane's top and foot
	blur    float32 // how far out of focus lines go, in DIPs
	demo    bool    // a preview: the time in it goes round, which is no jump
	rest    float32 // how large lines not sung are, of the style's, or 0 for that
}

// paint paints the lines as cfg has them at pos in the song, and asks for
// the next frame, if there is one.
func (s *motionStage) paint(p *ui.Painter, cfg motion.Config, pos time.Duration, o motionPaint) {
	s.paints++
	if len(s.laid) == 0 {
		return
	}
	now := p.Now()
	v := s.viewAt(cfg, pos, o.box.H, o.focus)
	if v.frame.Anchor < 0 {
		return
	}
	lag := float32(v.anchorPose.Lag)
	view := v.view - v.way*lag
	if o.browse {
		view = o.scroll
	}
	moving, off := false, float32(0)
	if !o.demo {
		moving = s.redirect(cfg, v, view, now, o)
		if off = s.off * float32(motion.Redirect(cfg, now.Sub(s.offAt))); off != 0 {
			moving = true
		}
		s.last = motionShown{ok: true, at: now, pos: pos, view: view + off, browse: o.browse, style: cfg.Style}
	}

	start, end := 0, len(s.laid)
	if cfg.Style != motion.Pair && len(s.laid) > 0 {
		size := s.look.size
		_, room := s.dots()
		base := o.focus - v.view - off
		if o.browse {
			base = o.focus - o.scroll - off
		}
		minDelta := base - size
		maxDelta := base + size
		if v.dots >= 0 {
			maxDelta += v.open * room
		}
		if !o.browse {
			if v.way > 0 {
				maxDelta += v.way + motionClose*size
			} else {
				minDelta += v.way
			}
		}
		start = sort.Search(len(s.laid), func(i int) bool { return s.laid[i].top+s.laid[i].h >= -maxDelta })
		end = sort.Search(len(s.laid), func(i int) bool { return s.laid[i].top > o.box.H-minDelta })
	}
	for i := start; i < end; i++ {
		s.paintLine(p, cfg, v, i, off, o)
	}
	s.paintDots(p, cfg, v, off, o)
	s.schedule(p, cfg, v, moving, o)
}

// redirect sees to what the time in the song does not tell: a jump, and the
// listener taking the lines and letting go of them. What shows goes to its
// place from where it was (off), from the latest only. It reports whether
// Pair still opens or closes.
func (s *motionStage) redirect(cfg motion.Config, v motionView, view float32, now time.Time, o motionPaint) bool {
	if l := s.last; l.ok {
		jumped := l.browse != o.browse
		if !o.browse && !jumped {
			gone := time.Duration(0)
			if o.playing {
				gone = time.Duration(float64(now.Sub(l.at)) * o.speed)
			}
			d := v.pos - l.pos - gone
			jumped = d > 120*time.Millisecond || d < -120*time.Millisecond
		}
		if jumped && l.style == cfg.Style {
			s.off, s.offAt = l.view-view, now
			// From afar, only the last of the way.
			if most := o.box.H * 0.6; abs32(s.off) > most {
				s.off = float32(math.Copysign(float64(o.box.H*0.25), float64(s.off)))
			}
			if cfg.Style == motion.Pair {
				s.off = 0
				if !o.browse && !l.browse {
					s.off = max(-1, min(l.view-view, 1)) * s.look.size * motionSeat
				}
			}
		} else if l.style != cfg.Style {
			s.off = 0
		}
	}
	if want := o.browse && cfg.Style == motion.Pair; want != s.openTo {
		s.openTo, s.openFrom, s.openAt = want, s.open, now
	}
	whole := breakTime(cfg) * 2 / 3
	s.open = lerp(s.openFrom, b2f(s.openTo), partOf(now.Sub(s.openAt), whole))
	return s.open != b2f(s.openTo)
}

// posed is how line i shows: its box's top in the pane, its size about what
// point of the box, its light and how far out of focus it is.
type posed struct {
	motion.LinePose
	y       float32
	originY float32
	shown   bool
}

func (s *motionStage) pose(cfg motion.Config, v motionView, i int, off float32, o motionPaint) posed {
	ln := &s.laid[i]
	if ln.blank {
		return posed{}
	}
	q := posed{LinePose: v.fc.Line(i), originY: 0.5, shown: true}
	if o.rest > 0 {
		q.Scale *= float64(lerp(o.rest, 1, float32(q.Focus)))
	}
	size := s.look.size
	_, room := s.dots()
	low := float32(0)
	if v.dots >= 0 && i >= v.dots {
		low = v.open * room
	}
	list := o.focus + ln.top + low + float32(q.Shift)*size - v.view
	if o.browse {
		list = o.focus + ln.top + low + float32(q.Shift)*size - o.scroll
	} else {
		late := v.way * float32(q.Lag)
		if cfg.Style == motion.LineWave && i < v.frame.Anchor {
			// However far it goes, the line sung comes no closer to those it
			// leaves than this.
			late = min(late, v.way*float32(v.anchorPose.Lag)+motionClose*size)
		}
		list += late
	}
	q.y = list - off
	if cfg.Style != motion.Pair {
		return q
	}
	// Two places: the main line's, and the next one's under it.
	f := v.frame
	_, gap := s.pads()
	at := s.place(cfg, f.Anchor, o.box.H, o.focus)
	if f.From != f.Anchor {
		at = lerp(at, s.place(cfg, f.From, o.box.H, o.focus), float32(v.anchorPose.Lag))
	}
	over := s.laid[f.Anchor].h
	if i == f.Anchor && f.From != f.Anchor {
		over = s.laid[f.From].h
	}
	slot, seat := float32(q.Slot), float32(0)
	switch {
	case slot <= 0:
		seat = slot * motionSeat * size
	case slot <= 1:
		seat = slot * (over + gap)
	default:
		seat = over + gap + (slot-1)*motionSeat*size
	}
	if i != f.Anchor && i == f.Next && f.From != f.Anchor {
		// Under the main line while that is still on its way up, not across.
		seat += max(0, float32(v.anchorPose.Slot)) * (s.laid[f.From].h + gap)
	}
	pair := at + seat + low - off
	if i == f.Next && f.Next >= 0 && at+over+gap+ln.h > o.box.H {
		q.Alpha = 0 // no room for it
	}
	q.originY = 0
	if s.open > 0 {
		q.y = lerp(pair, list, s.open)
		rest := 0.5
		if i == f.Next || i == f.Anchor {
			rest = 0.62
		}
		q.Alpha = max(q.Alpha, rest*float64(s.open))
	} else {
		q.y = pair
	}
	return q
}

func (s *motionStage) paintLine(p *ui.Painter, cfg motion.Config, v motionView, i int, off float32, o motionPaint) {
	ln := &s.laid[i]
	q := s.pose(cfg, v, i, off, o)
	if !q.shown || q.y > o.box.H || q.y+ln.h < 0 {
		return
	}
	light := float32(q.Alpha)
	if ln.hover > 0 {
		light = max(light, 0.62*ln.hover)
	}
	if o.edges {
		light *= lineEdge(ui.Rect{Y: q.y, H: ln.h}, ui.Rect{H: o.box.H}, 0, 0)
	}
	if o.demo {
		// So small a pane has no room to fade in: a line goes as it leaves.
		light *= ease01((min(q.y+ln.h, o.box.H) - max(q.y, 0)) / ln.h)
	}
	if light < 0.004 {
		return
	}
	box := ui.Rect{X: o.box.X, Y: o.box.Y + q.y, W: s.look.width + 2*motionPadX, H: ln.h}
	if ln.hover > 0 {
		p.Fill(box, white.Alpha(0.06*ln.hover), 14)
	}
	padY, _ := s.pads()
	x, y := box.X+motionPadX, box.Y+padY
	draw := func(light float32, taps []ui.Point) {
		s.paintText(p, cfg, v, i, x, y, light, q, o, taps)
		if ln.sub != nil {
			paintSoftTaps(p, ln.sub, x, y+ln.text.h+motionSubGap, light*motionSub, float32(q.Blur)*o.blur, taps)
		}
	}
	if scale := float32(q.Scale); scale != 1 {
		at := draw
		ox := box.X + motionPadX
		if s.look.center {
			ox = box.X + box.W/2
		} else if ln.right {
			ox = box.X + box.W - motionPadX
		}
		oy := box.Y + box.H*q.originY
		if q.originY == 0 {
			oy = y
		}
		draw = func(light float32, taps []ui.Point) {
			p.Transform(ui.Scaling(scale, scale), ox, oy, func() { at(light, taps) })
		}
	}
	if !o.edges || q.y >= motionEdge && q.y+ln.h <= o.box.H-motionEdge {
		draw(light, softTaps[:])
		return
	}
	// By the pane's top and foot it fades within, for a row not to be cut
	// through: in strips, each fainter. When blur is active on an edge-clipped
	// line, use fewer strips and a 4-tap blur kernel to avoid 7×12 TextLayout
	// redraw amplification while keeping the fade smooth and uniform.
	n, taps := 6, softTaps[:]
	if float32(q.Blur)*o.blur*p.Scale() >= 0.35 {
		n, taps = 3, softTapsEdge[:]
	}
	strip := func(y, h, light float32) {
		if y < q.y+ln.h && y+h > q.y {
			p.Clip(ui.Rect{X: o.box.X, Y: o.box.Y + y, W: o.box.W, H: h}, 0, func() { draw(light, taps) })
		}
	}
	high := min(motionEdge, o.box.H/4) / float32(n)
	for i := range n {
		at := (float32(i) + 0.5) / float32(n)
		strip(float32(i)*high, high, light*ease01(at))
		strip(o.box.H-float32(i+1)*high, high, light*ease01(at))
	}
	strip(float32(n)*high, o.box.H-2*float32(n)*high, light)
}

// paintText paints line i with its corner at (x, y): in one light, or lit as
// far as it is sung.
func (s *motionStage) paintText(p *ui.Painter, cfg motion.Config, v motionView, i int, x, y, light float32, q posed, o motionPaint, taps []ui.Point) {
	ln := &s.laid[i]
	focus := float32(q.Focus)
	if focus <= 0 || q.Unsung == q.Sung {
		paintSoftTaps(p, ln.text.layout, x, y, light*lerp(1, float32(q.Sung), focus), float32(q.Blur)*o.blur, taps)
		return
	}
	s.words = v.fc.Words(i, s.words)
	if ln.ink == nil {
		ln.ink = inkOf(ln.text, s.lines[i].Words, s.track, i, s.font())
	}
	paintInk(p, ln.text, ln.ink, x, y, inkLight{
		dim:  light * lerp(1, float32(q.Unsung), focus),
		sung: light * lerp(1, float32(q.Sung), focus),
		peak: light,
	}, s.words)
}

// softTaps are where a line out of focus is painted again, faintly, about
// its place, in shares of how far out of focus it is.
var softTaps = func() (out [12]ui.Point) {
	for i := range out {
		r, a := math.Sqrt((float64(i)+0.5)/float64(len(out))), float64(i)*2.39996
		out[i] = ui.Point{X: float32(r * math.Cos(a)), Y: float32(r * math.Sin(a))}
	}
	return
}()

// softTapsEdge is a lighter 4-tap kernel used for blurred lines clipped by
// the top/bottom edge fade band.
var softTapsEdge = func() (out [4]ui.Point) {
	for i := range out {
		r, a := math.Sqrt((float64(i)+0.5)/float64(len(out))), float64(i)*2.39996
		out[i] = ui.Point{X: float32(r * math.Cos(a)), Y: float32(r * math.Sin(a))}
	}
	return
}()

// paintSoft paints text in white of light, out of focus by blur, in DIPs:
// again and again about its place, which takes no picture of it, for a blur
// as slight as these.
func paintSoft(p *ui.Painter, l *ui.TextLayout, x, y, light, blur float32) {
	paintSoftTaps(p, l, x, y, light, blur, softTaps[:])
}

func paintSoftTaps(p *ui.Painter, l *ui.TextLayout, x, y, light, blur float32, taps []ui.Point) {
	if light < 0.004 {
		return
	}
	if blur*p.Scale() < 0.35 || len(taps) == 0 {
		p.TextLayout(l, x, y, white.Alpha(light))
		return
	}
	// Each a share that adds up to light where all lie over each other.
	each := 1 - float32(math.Pow(float64(1-min(light, 0.98)), 1/float64(len(taps))))
	for _, t := range taps {
		p.TextLayout(l, x+t.X*blur, y+t.Y*blur, white.Alpha(each))
	}
}

// paintDots paints the three dots of a break, each lighting through its
// third of it, all breathing with full motion.
func (s *motionStage) paintDots(p *ui.Painter, cfg motion.Config, v motionView, off float32, o motionPaint) {
	if v.dots < 0 || v.open < 0.01 {
		return
	}
	dot, room := s.dots()
	y := o.focus + s.laid[v.dots].top - v.view
	if o.browse {
		y = o.focus + s.laid[v.dots].top - o.scroll
	}
	if cfg.Style == motion.Pair && s.open < 1 {
		f := v.frame
		pair := s.place(cfg, f.Anchor, o.box.H, o.focus)
		if f.Line >= 0 && v.frame.Quiet {
			_, gap := s.pads()
			pair += s.laid[f.Anchor].h + gap
		}
		y = lerp(pair, y, s.open)
	}
	y += o.box.Y - off + room*v.open/2
	if y < o.box.Y || y > o.box.Y+o.box.H {
		return
	}
	size := dot * (0.6 + 0.4*v.open)
	if cfg.Mode == motion.Full {
		// By the time in the song: paused, they hold their breath.
		size *= 1 + 0.06*float32(math.Sin(2*math.Pi*float64(v.pos)/float64(2*interludeBreath)))
	}
	wide := dot * (3 + 2*0.9)
	x := o.box.X + motionPadX
	if s.look.center {
		x = o.box.X + motionPadX + (s.look.width-wide)/2
	}
	done := float32(1)
	if v.to > v.from {
		done = clamp01(float32(v.pos-v.from) / float32(v.to-v.from))
	}
	for i := range 3 {
		lit := interludeLit(done, i)
		if cfg.Mode == motion.Still {
			lit = b2f(done*3 >= float32(i))
		}
		cx := x + dot/2 + float32(i)*dot*1.9
		p.Fill(ui.Rect{X: cx - size/2, Y: y - size/2, W: size, H: size}, white.Alpha((0.28+0.72*lit)*v.open), size/2)
	}
}

// dotsRate is how many frames a second the dots of a break take.
const dotsRate = 30

// schedule asks for the next frame there is something new in.
func (s *motionStage) schedule(p *ui.Painter, cfg motion.Config, v motionView, moving bool, o motionPaint) {
	if moving {
		p.AnimationFrame() // paused too: what a jump leaves ends
	}
	if !o.playing || o.speed <= 0 {
		s.asked += int(b2f(moving))
		return
	}
	next := s.track.Next(cfg, v.pos)
	if moving || v.stirs || next.Moving || v.dots >= 0 && cfg.Mode != motion.Still {
		s.asked++
	}
	switch {
	case moving:
	case v.stirs || next.Moving && s.changing(cfg, v):
		p.AnimationFrame()
	case next.Moving:
		p.AnimationFrameRate(o.rate)
	case v.dots >= 0 && cfg.Mode != motion.Still:
		p.AnimationFrameRate(min(dotsRate, o.rate))
	}
	wake := func(at time.Duration) {
		p.After(time.Duration(float64(at-v.pos)/o.speed) + time.Millisecond)
	}
	if !next.Moving && next.Wakes {
		wake(next.Wake)
	}
	if v.dots >= 0 && cfg.Mode == motion.Still {
		third := (v.to - v.from) / 3
		for i := range 3 {
			if at := v.from + time.Duration(i)*third; at > v.pos {
				wake(at)
				break
			}
		}
	}
}

// changing reports whether the lines are on their way to their places.
func (s *motionStage) changing(cfg motion.Config, v motionView) bool {
	f := v.frame
	if v.anchorPose.Lag > 0 {
		return true
	}
	// The farthest of a wave comes last.
	return cfg.Style == motion.LineWave && f.Line >= 0 && v.pos-s.lines[f.Line].At < 480*time.Millisecond
}

// lyricMotionPrefs are the style and level chosen, or on trial.
func (a *app) lyricMotionPrefs() (style, level string) {
	if a.motionPick.open {
		return a.motionPick.style, a.motionPick.level
	}
	return a.settings.LyricMotion, a.settings.LyricMotionLevel
}

func (a *app) lyricMotionConfig() motion.Config {
	style, level := a.lyricMotionPrefs()
	return a.motionConfigOf(style, level, a.settings.NpWholeLines)
}

func (a *app) motionConfigOf(style, level string, whole bool) motion.Config {
	pr := motion.Prefs{Style: style, Level: level, WholeLine: whole, Global: motion.Full}
	switch a.motion {
	case motionOff: // of the app's, or the system's unless ignored (motionLevel)
		pr.Global = motion.Still
	case motionLite:
		pr.Global = motion.Lite
	}
	return motion.Resolve(pr)
}

// leaveMotion goes back to the classic lyrics, whose lines begin at the
// pane's top.
func (a *app) leaveMotion() {
	s := &a.lyricMotion
	if !s.on {
		return
	}
	s.on = false
	a.lyricScroll.Y = max(0, a.lyricScroll.Y-s.win.H*motionAnchor)
	a.lyricGlide.on, a.lyricGlide.pending, a.lyricGlide.set, a.lyricGlide.reflowed = false, false, a.lyricScroll.Y, true
	a.lyricAt = -2
	s.laid, s.look = nil, motionLook{}
}

// motionLyrics shows lines, which have times, in the style chosen.
func (a *app) motionLyrics(c *ui.Context, tr *model.Track, lines []lyrics.Line, h float32, cfg motion.Config) {
	pl, s, g := a.pl, &a.lyricMotion, &a.lyricGlide
	shift := a.lyricShift(tr.ID)
	pos := pl.Position() + shift
	if cur := lyrics.Index(lines, pos); pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack = tr.ID
		a.lyricScroll, *g = ui.ScrollState{}, lyricGlide{}
	}
	other := s.track != nil && (s.from != &lines[0] || s.n != len(lines))
	s.take(lines)
	if other {
		// Another version: at its place at once, not where the last was.
		g.took, g.reflowed = time.Time{}, true
	}

	center := a.more.npPortrait
	scroll := ui.Scroll(c.Key("lyrics")).Grow(1).MinHeight(0).TrackScroll(&a.lyricScroll).Padding(0, 8, 0, 0)
	box := scroll.LayoutBounds()
	win := ui.Rect{X: a.more.npPaneW, W: box.W, H: box.H}
	if center && box.H > 0 {
		win.H = max(1, min(box.H, h-npPortraitFoot-box.Y))
	}
	moved := win != s.win
	if moved || box.H <= 0 {
		// Laid out anew by the next frame, which moves the offset.
		s.win = win
		g.reflowed = true
		c.AnimationFrame()
	}
	if box.H <= 0 {
		return
	}
	size := 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW)
	s.lay(motionLook{width: box.W - 8 - 2*motionPadX, size: size, family: a.lyricFamily(), center: center,
		trans: a.settings.LyricTrans, roman: a.settings.LyricRoman, weight: 800, lineHeight: 1.25, subSize: max(13, size*(17.0/30.0))})
	focus := win.H * motionAnchor
	if !s.on {
		// From the classic lyrics, which begin at the pane's top.
		s.on, s.last.ok = true, false
		if !g.took.IsZero() {
			a.lyricScroll.Y += focus
		}
		g.on, g.pending, g.reflowed = false, false, true
	}

	// The listener scrolling takes the lines, for a while (lyricHold).
	switch {
	case g.reflowed:
		g.set = a.lyricScroll.Y
	case a.lyricScroll.Y != g.set:
		g.set, g.took = a.lyricScroll.Y, c.Now()
	}
	g.reflowed = moved
	browse := g.holding(c, scroll)
	v := s.viewAt(cfg, pos, win.H, focus)
	if !browse && v.frame.Anchor >= 0 {
		a.lyricScroll.Y = max(0, v.view)
		g.set = a.lyricScroll.Y
	}
	if v.frame.Quiet || v.frame.Next >= 0 && pl.Playing() {
		if from := s.quietFrom(cfg, v); from > pos {
			c.After(from - pos + 20*time.Millisecond)
		}
	}

	o := motionPaint{focus: focus, browse: browse, playing: pl.Playing(), speed: pl.Speed(), rate: a.sweepRate(), edges: true}
	if a.settings.LyricBlur && !a.settings.PowerSaver {
		o.blur = 6 * clamp01(float32(a.settings.LyricBlurLevel)) * size / 30
	}
	_, gap := s.pads()
	_, room := s.dots()
	foot := max(0, win.H-focus)
	scroll.Children(func() {
		// Keep a non-identity world transform on the motion lyrics column so
		// mygo uses grayscale glyph masks consistently for plain segments, CPU
		// fallback slices, and ShaderFill (preventing Windows ClearType jumps).
		lines := ui.Column(c.Key("motion")).Gap(gap).Padding(focus, 0, foot, 0).Scale(1, 1+1e-6)
		lines.Draw(func(p *ui.Painter, r ui.Rect) {
			o := o
			o.scroll = a.lyricScroll.Y
			o.box = ui.Rect{X: r.X, Y: r.Y + o.scroll, W: r.W, H: win.H}
			s.paint(p, cfg, a.lyricNow(p.Now(), pl), o)
		})
		lines.Children(func() {
			for i := range s.laid {
				ln := &s.laid[i]
				if ln.blank {
					continue
				}
				if v.frame.Quiet && i == v.dots {
					ui.Box(c.Key(interludeKey(i))).Height(room - gap)
				}
				if cfg.Style == motion.Pair && !browse && i != v.frame.Anchor && i != v.frame.Next {
					// Not shown: nothing to click.
					ln.hover = 0
					ui.Box(c.Key(i)).Height(ln.h)
					continue
				}
				line := actionBase(c.Key(i)).Height(ln.h).Radius(14).Label(s.lines[i].Text)
				lit := b2f(line.Hovered() || line.FocusVisible())
				if a.motion != motionOff {
					lit = line.AnimateTo("lit", lit, motionHover)
				}
				ln.hover = lit
				if line.Clicked() {
					g.took = time.Time{}
					pl.Seek(s.lines[i].At - shift)
					c.AnimationFrame()
				}
			}
		})
	})
}

// quietFrom is when the break after the line of v begins to show, or 0.
func (s *motionStage) quietFrom(cfg motion.Config, v motionView) time.Duration {
	if v.frame.Next < 0 {
		return 0
	}
	if b := s.track.At(cfg, s.lines[v.frame.Next].At-time.Millisecond); b.Quiet {
		return b.QuietFrom
	}
	return 0
}
