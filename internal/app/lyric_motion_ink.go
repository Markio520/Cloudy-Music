package app

import (
	"math"
	"sort"
	"sync"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
)

// How the ink of a line lit word by word is painted in the styles of
// lyrics/motion. The line is laid out once; each row of it is cut into as
// few pieces as show it, and each painted from that one layout: whole in one
// light, or by a shader with the edge of the singing and what the style adds
// about it. Nothing is painted outside the glyphs.

// An inkSeg is a run of a word's ink on a row, as a sweepSeg, and how much
// of the word's ink is read before it.
type inkSeg struct {
	word        int
	x0, x1      float32
	before, all float32
	dir         float32 // 1 read to the right, -1 to the left
	emoji       bool    // in colors of its own, which a shader leaves
}

// An inkRow is a row of a line: its ink from left to right, and the way all
// of it is read, 0 for both ways mixed.
type inkRow struct {
	y0, y1 float32
	dir    float32
	segs   []inkSeg
}

// An inkGroup is what a word is raised with: the middle of its baseline, and
// its width; none with width 0, which stays where it is.
type inkGroup struct{ x, y, w float32 }

// motionInk is where the ink of a line's words is.
type motionInk struct {
	rows   []inkRow
	groups []inkGroup // by the first word of each
	first  []int      // the group of each word
}

// scriptDir is the way text is read, by its first letter that tells: 1 to the
// right, -1 to the left, 0 with none that does.
func scriptDir(s string) float32 {
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko):
			return -1
		case unicode.IsLetter(r):
			return 1
		}
	}
	return 0
}

// hasEmoji reports whether s may be drawn in colors of its own.
func hasEmoji(s string) bool {
	for _, r := range s {
		if r == 0xfe0f || r >= 0x1f000 && r < 0x20000 || r >= 0x2600 && r < 0x27c0 {
			return true
		}
	}
	return false
}

// inkOf finds the ink of line i, laid out as l, of font.
func inkOf(l *sweepLayout, words []lyrics.Word, track *motion.Track, i int, font ui.Font) *motionInk {
	l.measure(words)
	k := &motionInk{rows: make([]inkRow, len(l.rows)), groups: make([]inkGroup, len(words)), first: make([]int, len(words))}
	for r, row := range l.rows {
		k.rows[r] = inkRow{y0: row.y0, y1: row.y1}
	}
	line := scriptDir(l.key.text)
	if line == 0 {
		line = 1
	}
	for w, segs := range l.words {
		dir := scriptDir(words[w].Text)
		if dir == 0 {
			dir = line
		}
		all := float32(0)
		for _, s := range segs {
			all += s.x1 - s.x0
		}
		// Read from the row above to the one below, and each its own way.
		before := float32(0)
		for a := 0; a < len(segs); {
			b := a
			for b < len(segs) && segs[b].row == segs[a].row {
				b++
			}
			for n := a; n < b; n++ {
				s := segs[n]
				if dir < 0 {
					s = segs[a+b-1-n]
				}
				k.rows[s.row].segs = append(k.rows[s.row].segs, inkSeg{word: w, x0: s.x0, x1: s.x1, before: before, all: all, dir: dir, emoji: hasEmoji(words[w].Text)})
				before += s.x1 - s.x0
			}
			a = b
		}
	}
	mixed := false
	for r := range k.rows {
		row := &k.rows[r]
		sort.SliceStable(row.segs, func(a, b int) bool { return row.segs[a].x0 < row.segs[b].x0 })
		for n, s := range row.segs {
			if n == 0 {
				row.dir = s.dir
			} else if s.dir != row.dir || float32(s.word-row.segs[n-1].word)*row.dir < 0 {
				row.dir = 0
				mixed = true
				break
			}
		}
	}
	m := font.Metrics()
	for w := range words {
		k.first[w], _ = track.Group(i, w)
	}
	if mixed {
		return k // where a word begins and ends is no one place: none is raised
	}
	const none, split = -1, -2
	at := make([]int, len(words))
	for w := range at {
		at[w] = none
	}
	for r, row := range k.rows {
		for _, s := range row.segs {
			g := k.first[s.word]
			switch at[g] {
			case none:
				at[g] = r
				k.groups[g] = inkGroup{x: s.x0, y: (row.y0+row.y1)/2 + (m.Ascent-m.Descent)/2, w: s.x1 - s.x0}
			case r:
				k.groups[g].w = s.x1 - k.groups[g].x
			default:
				at[g], k.groups[g] = split, inkGroup{} // broken over two rows
			}
		}
	}
	for g := range k.groups {
		k.groups[g].x += k.groups[g].w / 2
	}
	return k
}

// inkLight is the light of a line's ink: not sung, sung, and at the height
// of what a style adds.
type inkLight struct{ dim, sung, peak float32 }

// An inkPiece is a part of a row painted at one go: from x0 to x1, lit as
// far as edge the way dir says, softly over feather; with a band of light
// about the edge or a glow about glowX, within the ink from lo to hi.
type inkPiece struct {
	x0, x1        float32
	edge, feather float32
	dir           float32
	lo, hi        float32
	band          float32
	glow          float32
	glowX, glowR  float32
	plain         bool // in one light, flat
	flat          float32
}

// at is the light of the piece at x, as motionShader has it.
func (c *inkPiece) at(x, size float32, l inkLight) float32 {
	d := (c.edge - x) * c.dir
	a := lerp(l.dim, l.sung, clamp01(d/c.feather+0.5))
	if x >= c.lo && x <= c.hi {
		if c.band > 0 {
			b := 1 - d/(motion.BandBack*size)
			if d < 0 {
				b = 1 + d/(motion.BandFront*size)
			}
			a += (l.peak - a) * ease01(b) * c.band
		}
		if c.glow > 0 && d > 0 {
			a += (l.peak - a) * ease01(1-abs32(x-c.glowX)/max(c.glowR, 0.01)) * c.glow
		}
	}
	return a
}

func ease01(x float32) float32 {
	x = clamp01(x)
	return x * x * (3 - 2*x)
}

var motionShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Edge float
var Feather float
var Dir float
var Dim float
var Sung float
var Peak float
var Ink vec2
var Band float
var Reach vec2
var Glow float
var GlowAt vec2

func ease(x float) float {
	t := clamp(x, 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := (Edge - pos.x) * Dir
	a := mix(Dim, Sung, clamp(d/Feather+0.5, 0.0, 1.0))
	if pos.x >= Ink.x && pos.x <= Ink.y {
		if Band > 0.0 {
			b := 1.0 - d/Reach.y
			if d < 0.0 {
				b = 1.0 + d/Reach.x
			}
			a += (Peak - a) * ease(b) * Band
		}
		if Glow > 0.0 && d > 0.0 {
			a += (Peak - a) * ease(1.0-abs(pos.x-GlowAt.x)/GlowAt.y) * Glow
		}
	}
	return vec4(a, a, a, a)
}
`)
})

// motionUniforms are motionShader's variables, and the values it is drawn
// with, set anew for each piece: drawing copies them.
var motionUniforms = sync.OnceValue(func() (u struct {
	v                                                                   *shader.Values
	edge, feather, dir, dim, sung, peak, ink, band, reach, glow, glowAt shader.Uniform
}) {
	s := motionShader()
	u.v = s.NewValues()
	u.edge, u.feather, u.dir = s.Uniform("Edge"), s.Uniform("Feather"), s.Uniform("Dir")
	u.dim, u.sung, u.peak = s.Uniform("Dim"), s.Uniform("Sung"), s.Uniform("Peak")
	u.ink, u.band, u.reach = s.Uniform("Ink"), s.Uniform("Band"), s.Uniform("Reach")
	u.glow, u.glowAt = s.Uniform("Glow"), s.Uniform("GlowAt")
	return u
})

// inkSlices is how many flat slices show a piece where shaders are slow.
const inkSlices = 12

// paintInk paints a line lit word by word, laid out as l, with its corner at
// (x, y), as poses has its words.
func paintInk(p *ui.Painter, l *sweepLayout, k *motionInk, x, y float32, light inkLight, poses []motion.WordPose) {
	size := l.key.size
	for r := range k.rows {
		row := &k.rows[r]
		// From halfway to the row above to halfway to the one below, for the
		// glyphs reaching past their row to be whole.
		top, foot := row.y0-size, row.y1+size
		if r > 0 {
			top = (k.rows[r-1].y1 + row.y0) / 2
		}
		if r+1 < len(k.rows) {
			foot = (row.y1 + k.rows[r+1].y0) / 2
		}
		for a := 0; a < len(row.segs); {
			b := pieceEnd(row, k, a, poses)
			c := pieceOf(row, a, b, size, light, poses)
			c.x0, c.x1 = row.segs[a].x0-size, row.segs[b-1].x1+size
			if a > 0 {
				c.x0 = (row.segs[a-1].x1 + row.segs[a].x0) / 2
			}
			if b < len(row.segs) {
				c.x1 = (row.segs[b-1].x1 + row.segs[b].x0) / 2
			}
			draw := func() {
				paintPiece(p, l, &c, x, y, ui.Rect{X: x + c.x0, Y: y + top, W: c.x1 - c.x0, H: foot - top}, light)
			}
			g, pose := k.groups[k.first[row.segs[a].word]], poses[row.segs[a].word]
			if g.w > 0 && raised(pose) {
				s := float32(motion.FitScale(pose.Scale, float64(g.w/size)))
				p.Transform(ui.Scaling(s, s).Then(ui.Translation(0, -float32(pose.Lift)*size)), x+g.x, y+g.y, draw)
			} else {
				draw()
			}
			a = b
		}
	}
}

func raised(w motion.WordPose) bool { return w.Lift > 0 || w.Scale > 1 }

// segFill is how far across s its word, filled as far as fill, is sung.
func segFill(s *inkSeg, fill float64) float32 {
	return clamp01((float32(fill)*s.all - s.before) / max(s.x1-s.x0, 0.01))
}

// pieceEnd returns where the piece of row from segment a ends: the farthest
// it can be painted at one go.
func pieceEnd(row *inkRow, k *motionInk, a int, poses []motion.WordPose) int {
	type state struct {
		group int
		fill  float32
		lit   bool // with a band or a glow of its own
	}
	of := func(s *inkSeg) state {
		w := poses[s.word]
		st := state{group: -1, fill: segFill(s, w.Fill), lit: w.Band > 0 || w.Glow > 0}
		if raised(w) && k.groups[k.first[s.word]].w > 0 {
			st.group = k.first[s.word]
		}
		return st
	}
	was := of(&row.segs[a])
	lit, emoji := was.lit, row.segs[a].emoji
	b := a + 1
	for ; b < len(row.segs); b++ {
		s := &row.segs[b]
		st := of(s)
		same := !lit && !st.lit && st.fill == was.fill && (st.fill == 0 || st.fill == 1)
		if st.group != was.group || !same && (row.dir == 0 || emoji || s.emoji || lit && st.lit) {
			break
		}
		was, lit, emoji = st, lit || st.lit, emoji || s.emoji
	}
	return b
}

// pieceOf is how segments a to b of row are lit.
func pieceOf(row *inkRow, a, b int, size float32, light inkLight, poses []motion.WordPose) inkPiece {
	c := inkPiece{dir: row.segs[a].dir, feather: 0.5}
	c.edge = -1e6 * c.dir
	some, all := false, true
	for n := a; n < b; n++ {
		s := &row.segs[n]
		w := &poses[s.word]
		f := segFill(s, w.Fill)
		if f < 1 {
			all = false
		}
		start, at := s.x0, s.x0+f*(s.x1-s.x0)
		if c.dir < 0 {
			start, at = s.x1, s.x1-f*(s.x1-s.x0)
		}
		if f > 0 {
			some = true
			if (at-c.edge)*c.dir > 0 {
				c.edge = at
				c.feather = sweepEdge(size, max(0, min(at-s.x0, s.x1-at)))
			}
		}
		if s.emoji {
			// Its colors take one light: that of how far it is sung.
			if b == a+1 {
				c.plain, c.flat = true, lerp(light.dim, light.sung, f)
			}
			continue
		}
		// The band goes with the singing, where that is; the glow is in
		// what is sung.
		if got := float32(w.Fill) * s.all; w.Band > 0 && got >= s.before && got <= s.before+s.x1-s.x0+0.01 {
			c.band, c.lo, c.hi = float32(w.Band), s.x0, s.x1
			c.edge = at
		}
		if w.Glow > 0 && f > 0 {
			c.glow, c.lo, c.hi = float32(w.Glow), s.x0, s.x1
			c.glowX, c.glowR = (start+at)/2, max(float32(w.Reach)*abs32(at-start)/2, 0.01)
		}
	}
	if !c.plain && c.band == 0 && c.glow == 0 {
		if !some {
			c.plain, c.flat = true, light.dim
		} else if all {
			c.plain, c.flat = true, light.sung
		}
	}
	return c
}

// paintPiece paints c, the part in box of the line laid out as l at (x, y).
func paintPiece(p *ui.Painter, l *sweepLayout, c *inkPiece, x, y float32, box ui.Rect, light inkLight) {
	size := l.key.size
	text := func(a float32) { p.TextLayout(l.layout, x, y, white.Alpha(a)) }
	if c.plain {
		p.Clip(box, 0, func() { text(c.flat) })
		return
	}
	if p.Accelerated() || sweepShaderAlways {
		u := motionUniforms()
		u.v.Float(u.edge, c.edge).Float(u.feather, c.feather).Float(u.dir, c.dir).
			Float(u.dim, light.dim).Float(u.sung, light.sung).Float(u.peak, light.peak).
			Vec2(u.ink, c.lo, c.hi).Float(u.band, c.band).Vec2(u.reach, motion.BandFront*size, motion.BandBack*size).
			Float(u.glow, c.glow).Vec2(u.glowAt, c.glowX, max(c.glowR, 0.01))
		p.Clip(box, 0, func() {
			motionShader().Fill(p, ui.Rect{X: x, Y: y, W: max(l.w, 1), H: max(l.h, 1)}, shader.Options{Values: u.v}, func() { text(1) })
		})
		return
	}
	// Without a GPU: what changes across the piece in a few flat slices.
	lo, hi := c.edge-c.feather/2, c.edge+c.feather/2
	if c.band > 0 {
		front, back := float32(motion.BandFront)*size, float32(motion.BandBack)*size
		if c.dir < 0 {
			front, back = back, front
		}
		lo, hi = min(lo, max(c.lo, c.edge-back)), max(hi, min(c.hi, c.edge+front))
	}
	if c.glow > 0 {
		lo, hi = min(lo, max(c.lo, c.glowX-c.glowR)), max(hi, min(c.hi, c.glowX+c.glowR))
	}
	lo, hi = max(c.x0, min(lo, c.x1)), min(c.x1, max(hi, c.x0))
	slice := func(x0, x1 float32) {
		if x1-x0 > 0.01 {
			p.Clip(ui.Rect{X: x + x0, Y: box.Y, W: x1 - x0, H: box.H}, 0, func() { text(c.at((x0+x1)/2, size, light)) })
		}
	}
	slice(c.x0, lo)
	n := int(math.Ceil(float64(min(inkSlices, max((hi-lo)*p.Scale(), 1)))))
	for i := range n {
		slice(lerp(lo, hi, float32(i)/float32(n)), lerp(lo, hi, float32(i+1)/float32(n)))
	}
	slice(hi, c.x1)
}
