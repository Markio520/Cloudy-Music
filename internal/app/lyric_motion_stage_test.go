package app

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

var newStyles = []motion.Style{motion.SoftBand, motion.Lift, motion.Afterglow, motion.LineWave, motion.Pair, motion.Focus}

// pickedStyles are the styles to test, or those CLOUDY_MOTION_STYLES names.
func pickedStyles() []motion.Style {
	names := os.Getenv("CLOUDY_MOTION_STYLES")
	if names == "" {
		return newStyles
	}
	var out []motion.Style
	for _, n := range strings.Split(names, ",") {
		out = append(out, motion.Style(n))
	}
	return out
}

// lyricPixels is the lyrics' part of what shows.
func (m *motionRig) lyricPixels() *image.RGBA {
	img := m.tt.Image()
	r := image.Rect(400, 70, img.Rect.Dx(), img.Rect.Dy())
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		copy(out.Pix[y*out.Stride:][:4*r.Dx()], img.Pix[(r.Min.Y+y)*img.Stride+4*r.Min.X:])
	}
	return out
}

// lyricsApart is the most two pictures of a size differ in, and in how many
// pixels.
func lyricsApart(a, b *image.RGBA) (most, n int) {
	if a.Rect != b.Rect {
		return 255, len(a.Pix)
	}
	for i := range a.Pix {
		d := int(a.Pix[i]) - int(b.Pix[i])
		if d = max(d, -d); d > 1 {
			n++
			most = max(most, d)
		}
	}
	return
}

// Playing on to a time in the song and going there at once show the same,
// in mid word, in mid change of line, and back from later.
func TestLyricMotionSeekShowsAsPlayed(t *testing.T) {
	skipSlowVisualInShort(t)
	_, lines := readPreview(t)
	for _, st := range pickedStyles() {
		played, sought := newMotionRig(t, string(st), lines, 880, 580, nil), newMotionRig(t, string(st), lines, 880, 580, nil)
		sought.at(14*time.Second, true)
		sought.tt.Advance(time.Second)
		for _, ms := range []int{1700, 3400, 4900, 7260, 12100} {
			played.at(msOf(ms)-500*time.Millisecond, true)
			played.play(500 * time.Millisecond)
			// Held, both are at the very time: playing, the clock follows
			// the player's a few milliseconds off (lyricClock).
			played.tt.Advance(time.Millisecond)
			played.at(msOf(ms), false)
			played.tt.Advance(time.Millisecond)
			played.at(msOf(ms), false)
			// The jump's own ending aside, held at the time.
			sought.at(msOf(ms), false)
			sought.tt.Advance(time.Second)
			if most, n := lyricsApart(played.lyricPixels(), sought.lyricPixels()); n > 0 {
				if dir := os.Getenv("CLOUDY_MOTION_APART"); dir != "" {
					played.shot(t, filepath.Join(dir, fmt.Sprintf("%s-%d-played.png", st, ms)))
					sought.shot(t, filepath.Join(dir, fmt.Sprintf("%s-%d-sought.png", st, ms)))
				}
				t.Errorf("%s at %d ms: %d values differ, by up to %d", st, ms, n, most)
			}
		}
	}
}

// Paused, in a gap in the singing and after the last word, nothing is drawn
// again; nor while Now Playing is closed.
func TestLyricMotionFramesStop(t *testing.T) {
	skipSlowVisualInShort(t)
	_, lines := readPreview(t)
	for _, st := range newStyles {
		m := newMotionRig(t, string(st), lines, 880, 580, nil)
		s := &m.a.lyricMotion
		// The page's own clock has it painted again now and then.
		quiet := func(what string, from, d time.Duration, playing bool, most int) {
			t.Helper()
			// Past a jump's ending, and the play button's own turning.
			m.at(from-600*time.Millisecond, playing)
			if playing {
				m.play(600 * time.Millisecond)
			} else {
				m.tt.Advance(time.Second)
			}
			was, asked := s.paints, s.asked
			if playing {
				m.play(d)
			} else {
				m.tt.Advance(d)
			}
			if n, asked := s.paints-was, s.asked-asked; n > most || asked > 0 {
				t.Errorf("%s, %s: in %v drawn %d times, want at most %d, of which it asked for %d", st, what, d, n, most, asked)
			}
		}
		quiet("paused in mid word", msOf(3300), 2*time.Second, false, 2)
		quiet("between lines", msOf(12700), 280*time.Millisecond, true, 4)
		quiet("after the last word", msOf(17000), 3*time.Second, true, 16)
		m.at(msOf(3000), true)
		was := s.paints
		m.play(500 * time.Millisecond)
		if n := s.paints - was; n < 25 {
			t.Errorf("%s: drawn %d times in half a second of singing", st, n)
		}
		m.a.nowPlaying = false
		m.at(msOf(3000), true)
		m.tt.Advance(2 * time.Second)
		was = s.paints
		m.play(time.Second)
		if n := s.paints - was; n != 0 {
			t.Errorf("%s: drawn %d times with Now Playing closed", st, n)
		}
	}
}

// The lines are laid out once for a song, in any style, and again for
// another width.
func TestLyricMotionLaysOutOnce(t *testing.T) {
	_, lines := readPreview(t)
	m := newMotionRig(t, "focus", lines, 880, 580, nil)
	s := &m.a.lyricMotion
	was := s.layouts
	m.at(0, true)
	m.play(3 * time.Second)
	m.at(msOf(9000), true)
	for _, st := range newStyles {
		m.a.settings.LyricMotion = string(st)
		m.at(m.pos, true)
		m.play(200 * time.Millisecond)
	}
	if s.layouts != was {
		t.Errorf("laid out %d times playing on", s.layouts-was)
	}
	m.tt.SetSize(1000, 580)
	m.tt.Frame()
	m.tt.Advance(time.Second)
	if s.layouts == was {
		t.Error("not laid out for another width")
	}
}

// Settings from before the styles, and with one not known, show the classic
// lyrics, and keep what they had.
func TestLyricMotionOldSettings(t *testing.T) {
	_, lines := readPreview(t)
	old := defaultSettings()
	if err := json.Unmarshal([]byte(`{"npWholeLines":true,"lyricBlur":false,"lyricScale":1.3,"lyricPerspective":true,"lyricTilt":0.2,"lyricShift":{"1":300},"lyricMotion":"from-2031","lyricMotionLevel":"HUGE"}`), &old); err != nil {
		t.Fatal(err)
	}
	m := newMotionRig(t, "", lines, 880, 580, func(a *app) { a.settings = old })
	m.at(msOf(1700), true)
	if m.a.lyricMotion.on || m.a.lyricMotion.paints > 0 {
		t.Error("a style not known shows as one of the new")
	}
	b, err := json.Marshal(m.a.settings)
	if err != nil {
		t.Fatal(err)
	}
	var kept settings
	if err := json.Unmarshal(b, &kept); err != nil {
		t.Fatal(err)
	}
	if kept.LyricMotion != "from-2031" || kept.LyricMotionLevel != "HUGE" || !kept.NpWholeLines || kept.LyricBlur || kept.LyricScale != 1.3 || !kept.LyricPerspective || kept.LyricTilt != 0.2 || kept.LyricShift[1] != 300 {
		t.Errorf("settings changed: %+v", kept)
	}
	// Opened and saved untouched, they are still as they were.
	m.a.openMotionPick()
	m.a.saveMotionPick()
	if m.a.settings.LyricMotion != "from-2031" {
		t.Errorf("the style became %q untouched", m.a.settings.LyricMotion)
	}
	var none settings
	b, _ = json.Marshal(none)
	if s := string(b); strings.Contains(s, "lyricMotion\"") || strings.Contains(s, "lyricMotionLevel") {
		t.Error("a style is written before one is chosen")
	}
}

// plainPanes has the panes without glass, slow to paint with no GPU.
func plainPanes(a *app) {
	a.settings.LiquidGlass, a.settings.GlobalGlass, a.settings.GlassPanels = false, false, false
}

// Choosing a style shows it at once, leaves the player alone, and is kept
// only when saved.
func TestLyricMotionPick(t *testing.T) {
	skipSlowVisualInShort(t)
	_, lines := readPreview(t)
	m := newMotionRig(t, "", lines, 880, 580, plainPanes)
	a := m.a
	m.at(msOf(3000), true)
	m.tt.Move(600, 400)
	m.tt.Frame()
	same := func(when string) {
		t.Helper()
		if a.pl.Position() != msOf(3000) || !a.pl.Playing() || len(a.pl.Queue()) != 1 || a.pl.Current().ID != 1 {
			t.Errorf("%s: the player is at %v, playing %v", when, a.pl.Position(), a.pl.Playing())
		}
	}
	click := func(s string) {
		t.Helper()
		if err := m.tt.Click(s); err != nil {
			t.Fatal(err)
		}
		m.tt.Advance(400 * time.Millisecond)
	}
	click("歌词动效")
	click("轻抬，唱到的词轻轻抬起再落回")
	if a.lyricMotionConfig().Style != motion.Lift || !a.lyricMotion.on {
		t.Error("the style chosen does not show at once")
	}
	if a.settings.LyricMotion != "" {
		t.Errorf("kept as %q before it is saved", a.settings.LyricMotion)
	}
	same("trying")
	click("取消")
	if a.lyricMotionConfig().Style != motion.Classic || a.lyricMotion.on {
		t.Error("canceled, it stays")
	}
	click("歌词动效")
	click("聚焦，当前句最清晰，远处渐淡")
	click("中")
	click("保存")
	if a.settings.LyricMotion != "focus" || a.settings.LyricMotionLevel != "medium" || a.motionPick.open {
		t.Errorf("saved as %q %q, open %v", a.settings.LyricMotion, a.settings.LyricMotionLevel, a.motionPick.open)
	}
	click("歌词动效")
	click("恢复默认")
	click("保存")
	if a.settings.LyricMotion != "classic" || a.settings.LyricMotionLevel != "large" {
		t.Errorf("reset to %q %q", a.settings.LyricMotion, a.settings.LyricMotionLevel)
	}
	same("after")
	// By the keyboard: Escape leaves it, as canceling does.
	click("歌词动效")
	a.motionPick.style = "pair"
	m.tt.Key(0, ui.KeyEscape)
	m.tt.Advance(time.Second)
	if a.motionPick.open || a.lyricMotionConfig().Style != motion.Classic {
		t.Error("Escape does not cancel")
	}
}

// Only the preview looked at moves, and none with motion off.
func TestLyricMotionPreviewClock(t *testing.T) {
	for _, off := range []bool{false, true} {
		m := newMotionRig(t, "lift", nil, 880, 580, func(a *app) {
			plainPanes(a)
			if off {
				a.settings.Motion = "off"
			}
		})
		m.a.openMotionPick()
		m.tt.Frame()
		m.tt.Advance(time.Second)
		s := &m.a.motionPick.stage
		was := s.paints
		m.tt.Advance(2 * time.Second)
		// Its card alone is drawn again: a frame's worth of all is 7.
		n := s.paints - was
		if off && n > 14 {
			t.Errorf("motion off: previews drawn %d times", n)
		}
		if !off && (n < 60 || n > 200) {
			t.Errorf("previews drawn %d times in 2 s", n)
		}
	}
}

// The listener scrolling takes the lines: they stay through a change of line
// and of style, then follow again.
func TestLyricMotionBrowse(t *testing.T) {
	skipSlowVisualInShort(t)
	_, lines := readPreview(t)
	for _, st := range newStyles {
		m := newMotionRig(t, string(st), lines, 880, 580, nil)
		a := m.a
		m.at(msOf(3000), true)
		m.play(100 * time.Millisecond)
		m.tt.Scroll(640, 300, 0, 260)
		m.tt.Frame()
		held := a.lyricScroll.Y
		if !a.lyricMotion.last.browse {
			t.Errorf("%s: scrolling does not take the lines", st)
		}
		m.tt.Move(5, 5)
		m.at(m.pos, true)
		m.play(2200 * time.Millisecond) // past the next line
		if a.lyricScroll.Y != held {
			t.Errorf("%s: the lines went from %v to %v under the listener", st, held, a.lyricScroll.Y)
		}
		next := newStyles[0]
		if st == next {
			next = motion.Focus
		}
		a.settings.LyricMotion = string(next)
		m.at(m.pos, true)
		if a.lyricScroll.Y != held {
			t.Errorf("%s: another style moved the lines from %v to %v", st, held, a.lyricScroll.Y)
		}
		a.settings.LyricMotion = string(st)
		m.at(m.pos, true)
		m.play(lyricHold)
		if a.lyricMotion.last.browse {
			t.Errorf("%s: the lines do not follow again", st)
		}
	}
}

// Another song, or another version of its lyrics, shows its own from the
// first frame, in place.
func TestLyricMotionChangesSong(t *testing.T) {
	_, lines := readPreview(t)
	m := newMotionRig(t, "lift", lines, 880, 580, nil)
	m.at(msOf(13500), true)
	m.tt.Advance(time.Second)
	other := []lyrics.Line{{At: 0, End: 4 * time.Second, Text: "新的一首"}, {At: 5 * time.Second, End: 9 * time.Second, Text: "第二句"}}
	m.a.pl.Cue([]model.Track{{ID: 2, Name: "另一首", Duration: 60000}})
	m.a.pl.SetLyrics(other)
	m.at(msOf(100), true)
	s := &m.a.lyricMotion
	if s.n != 2 || len(s.laid) != 2 || s.off != 0 || m.a.lyricScroll.Y != 0 {
		t.Errorf("the first frame has %d lines, off %v, scrolled %v", s.n, s.off, m.a.lyricScroll.Y)
	}
	version := append([]lyrics.Line{{At: 0, End: time.Second, Text: "别的版本"}}, other[1:]...)
	m.a.pl.SetLyrics(version)
	m.at(msOf(100), true)
	if s.lines[0].Text != "别的版本" || s.off != 0 {
		t.Errorf("another version shows %q, off %v", s.lines[0].Text, s.off)
	}
	m.a.pl.SetLyrics(nil)
	m.at(msOf(200), true)
	was := s.paints
	m.tt.Advance(time.Second)
	if s.paints != was {
		t.Error("drawn with no lyrics")
	}
}

// A jump ends from where the lines showed, once, and jumps on the way do not
// add up.
func TestLyricMotionJumpsEndOnce(t *testing.T) {
	_, lines := readPreview(t)
	for _, st := range newStyles {
		m := newMotionRig(t, string(st), lines, 880, 580, nil)
		s := &m.a.lyricMotion
		for i, ms := range []int{5000, 14000, 1500, 9000, 13200} {
			m.at(msOf(ms), false)
			m.tt.Advance(30 * time.Millisecond)
			if abs32(s.off) > s.win.H {
				t.Errorf("%s, jump %d: %v off, more than the pane", st, i, s.off)
			}
		}
		m.tt.Advance(300 * time.Millisecond)
		was := s.paints
		m.tt.Advance(400 * time.Millisecond)
		if n := s.paints - was; n > 1 {
			t.Errorf("%s: drawn %d times after the last jump ended", st, n)
		}
	}
}

// Words are lit the way they are read, whole characters at a time, and only
// those with a place of their own are raised.
func TestMotionInk(t *testing.T) {
	font := ui.Font{Size: 30, Weight: 800, LineHeight: 1.25}
	ink := func(width float32, texts ...string) (*motionInk, []lyrics.Word) {
		ws := sweepWords(texts...)
		text := ""
		for _, w := range ws {
			text += w.Text
		}
		line := lyrics.Line{End: 20 * time.Second, Text: text, Timed: true, Words: ws}
		return inkOf(shapeSweep(ws, font, width, 0, false), ws, motion.Prepare([]lyrics.Line{line}), 0, font), ws
	}
	k, _ := ink(600, "سلام ", "يا ", "صديقي")
	if len(k.rows) != 1 || k.rows[0].dir != -1 {
		t.Fatalf("Arabic reads %+v", k.rows)
	}
	segs := k.rows[0].segs
	if segs[0].word != 2 || segs[len(segs)-1].word != 0 {
		t.Errorf("Arabic words from the left: %+v", segs)
	}
	c := pieceOf(&k.rows[0], 0, len(segs), 30, inkLight{0.4, 1, 1}, []motion.WordPose{{Fill: 1}, {Fill: 0.5}, {}})
	if c.dir != -1 || c.at(segs[len(segs)-1].x0+2, 30, inkLight{0.4, 1, 1}) < 0.99 || c.at(segs[0].x0+2, 30, inkLight{0.4, 1, 1}) > 0.41 {
		t.Errorf("Arabic is lit from the left: %+v", c)
	}
	k, _ = ink(600, "Say ", "سلام ", "to ", "me")
	if k.rows[0].dir != 0 {
		t.Error("both ways at once pass for one")
	}
	for _, g := range k.groups {
		if g.w > 0 {
			t.Error("a word is raised in a line read both ways")
		}
	}
	k, _ = ink(600, "to", "night, ", "愛", "👩‍🚀")
	if k.first[1] != 0 || k.groups[0].w <= 0 || k.groups[1].w != 0 {
		t.Errorf("tonight is raised in parts: %+v", k.groups)
	}
	// A mark sung after its letter takes the whole letter.
	k, _ = ink(600, "e", "\u0301", "a")
	if n := len(k.rows[0].segs); n == 0 {
		t.Error("no ink")
	}
	// A line of many rows keeps all its words.
	k, ws := ink(150, "one ", "two ", "three ", "four ", "five ", "six ", "seven")
	n := 0
	for _, r := range k.rows {
		n += len(r.segs)
	}
	if len(k.rows) < 3 || n != len(ws) {
		t.Errorf("%d words in %d rows of %d words", n, len(k.rows), len(ws))
	}
}

// With no GPU the lines show as the shader has them, in flat slices.
func TestMotionInkWithoutShader(t *testing.T) {
	_, lines := readPreview(t)
	for _, st := range []motion.Style{motion.SoftBand, motion.Afterglow, motion.Lift} {
		var shots [2]*image.RGBA
		for i, shaded := range []bool{false, true} {
			sweepShaderAlways = shaded
			m := newMotionRig(t, string(st), lines, 880, 580, func(a *app) { a.settings.NpLight = false })
			m.at(msOf(6500), false)
			m.tt.Advance(time.Second)
			shots[i] = m.lyricPixels()
		}
		sweepShaderAlways = false
		if most, n := lyricsApart(shots[0], shots[1]); most > 60 || n > 6000 {
			t.Errorf("%s: %d values differ, by up to %d", st, n, most)
		}
	}
}

// Whole lines, motion off and lite, a level off, and lyrics timed by line
// show what the contract leaves of a style.
func TestLyricMotionLess(t *testing.T) {
	_, lines := readPreview(t)
	byLine := append([]lyrics.Line(nil), lines...)
	for i := range byLine {
		byLine[i].Timed = false
	}
	for _, tc := range []struct {
		name  string
		lines []lyrics.Line
		set   func(*app)
		mode  motion.Mode
		notes int
		most  int // drawn in half a second within a word held
	}{
		{"full", lines, func(*app) {}, motion.Full, 0, 40},
		{"whole", lines, func(a *app) { a.settings.NpWholeLines = true }, motion.Full, 1, 3},
		{"by line", byLine, func(*app) {}, motion.Full, 1, 3},
		{"lite", lines, func(a *app) { a.settings.Motion = "lite" }, motion.Lite, 1, 40},
		{"off", lines, func(a *app) { a.settings.Motion = "off" }, motion.Still, 1, 3},
		{"level off", lines, func(a *app) { a.settings.LyricMotionLevel = "off" }, motion.Lite, 0, 40},
	} {
		m := newMotionRig(t, "lift", tc.lines, 880, 580, tc.set)
		m.at(msOf(3300), true)
		m.tt.Advance(time.Second)
		m.at(msOf(3300), true)
		was := m.a.lyricMotion.paints
		m.play(500 * time.Millisecond)
		n := m.a.lyricMotion.paints - was
		if got := m.a.lyricMotionConfig(); got.Mode != tc.mode || got.Style != motion.Lift || m.a.settings.LyricMotion != "lift" {
			t.Errorf("%s: %+v", tc.name, got)
		}
		if notes := m.a.motionNotes(motion.Lift); len(notes) != tc.notes {
			t.Errorf("%s: told %q", tc.name, notes)
		}
		if n > tc.most {
			t.Errorf("%s: drawn %d times, want at most %d", tc.name, n, tc.most)
		}
	}
}

// Pair takes clicks on the two lines it shows alone; a line clicked is gone
// to, by its own shift.
func TestLyricMotionPairClicks(t *testing.T) {
	_, lines := readPreview(t)
	m := newMotionRig(t, "pair", lines, 880, 580, func(a *app) { a.settings.LyricShift = map[int64]int{1: 200} })
	m.at(msOf(5000), true)
	m.tt.Advance(time.Second)
	if _, ok := m.tt.Find("晚风轻轻吹过窗台"); ok {
		t.Error("a line not shown can be found")
	}
	if err := m.tt.Click("快快快跑过这条街"); err != nil {
		t.Fatal(err)
	}
	if got := m.a.pl.Position(); got != msOf(7000) {
		t.Errorf("went to %v, want 7 s", got)
	}
}

// Pair's lines never lie across each other as they change.
func TestLyricMotionPairKeepsApart(t *testing.T) {
	_, lines := readPreview(t)
	m := newMotionRig(t, "pair", lines, 880, 580, nil)
	s, cfg := &m.a.lyricMotion, m.a.lyricMotionConfig()
	o := motionPaint{box: ui.Rect{W: 400, H: s.win.H}, focus: s.win.H * motionAnchor}
	for pos := time.Duration(0); pos < 16*time.Second; pos += 8 * time.Millisecond {
		v := s.viewAt(cfg, pos, o.box.H, o.focus)
		f := v.frame
		if f.Next < 0 || f.Line < 0 {
			continue
		}
		main, next := s.pose(cfg, v, f.Line, 0, o), s.pose(cfg, v, f.Next, 0, o)
		if next.Alpha > 0.02 && next.y < main.y+s.laid[f.Line].h-1 {
			t.Fatalf("at %v the next line is at %v, the main one's foot at %v", pos, next.y, main.y+s.laid[f.Line].h)
		}
	}
}

// Lines change places without the text of one lying on another's, lines of
// many rows too.
func TestLyricMotionLinesKeepApart(t *testing.T) {
	_, short := readPreview(t)
	for name, lines := range map[string][]lyrics.Line{"preview": short, "edge": edgeLines()} {
		for _, st := range newStyles {
			if st == motion.Pair {
				continue // its own test
			}
			m := newMotionRig(t, string(st), lines, 880, 580, nil)
			s, cfg := &m.a.lyricMotion, m.a.lyricMotionConfig()
			o := motionPaint{box: ui.Rect{W: 400, H: s.win.H}, focus: s.win.H * motionAnchor}
			padY, _ := s.pads()
			least, at, which := float32(1e9), time.Duration(0), 0
			for pos := time.Duration(0); pos < 30*time.Second; pos += 8 * time.Millisecond {
				v := s.viewAt(cfg, pos, o.box.H, o.focus)
				if v.frame.Anchor < 0 {
					continue
				}
				foot := float32(-1e9)
				for i := range s.laid {
					q := s.pose(cfg, v, i, 0, o)
					if d := q.y + padY - foot; i > 0 && d < least {
						least, at, which = d, pos, i
					}
					foot = q.y + s.laid[i].h - padY
				}
			}
			if least < 0 {
				t.Errorf("%s, %s: at %v line %d lies %v on the one before", name, st, at, which, -least)
			}
			t.Logf("%s, %s: %v apart at least", name, st, least)
		}
	}
}

// Through a break the dots stand where the next line comes, which they give
// their place without a jump.
func TestLyricMotionDots(t *testing.T) {
	lines := []lyrics.Line{{At: 6 * time.Second, End: 8 * time.Second, Text: "一"}, {At: 20 * time.Second, End: 22 * time.Second, Text: "二"}, {At: 23 * time.Second, End: 25 * time.Second, Text: "三"}}
	for _, st := range newStyles {
		m := newMotionRig(t, string(st), lines, 880, 580, nil)
		s, cfg := &m.a.lyricMotion, m.a.lyricMotionConfig()
		o := motionPaint{box: ui.Rect{W: 400, H: s.win.H}, focus: s.win.H * motionAnchor}
		last := float32(0)
		for pos := msOf(8500); pos < msOf(21000); pos += 8 * time.Millisecond {
			v := s.viewAt(cfg, pos, o.box.H, o.focus)
			q := s.pose(cfg, v, 1, 0, o)
			if last != 0 && abs32(q.y-last) > 12 {
				t.Fatalf("%s at %v: the next line went from %v to %v", st, pos, last, q.y)
			}
			last = q.y
			if quiet := pos >= msOf(9000) && pos < msOf(20000); quiet != (v.dots == 1 && v.frame.Quiet) {
				t.Fatalf("%s at %v: dots %d", st, pos, v.dots)
			}
		}
		// Paused, they rest.
		m.at(msOf(15000), false)
		m.tt.Advance(time.Second)
		was := s.paints
		m.tt.Advance(time.Second)
		if n := s.paints - was; n > 1 {
			t.Errorf("%s: the dots of a song paused are drawn %d times a second", st, n)
		}
	}
}

// A translation is never brighter than the words sung over it.
func TestLyricMotionTranslationIsDimmer(t *testing.T) {
	_, lines := readPreview(t)
	track := motion.Prepare(lines)
	for _, st := range newStyles {
		for _, l := range []motion.Level{motion.Off, motion.Small, motion.Medium, motion.Large} {
			cfg := motion.Resolve(motion.Prefs{Style: string(st), Level: string(l), Global: motion.Full})
			for pos := time.Duration(0); pos < 16*time.Second; pos += 40 * time.Millisecond {
				for i := range lines {
					if q := track.Line(cfg, pos, i); motionSub > 1+(q.Sung-1)*q.Focus {
						t.Fatalf("%s at %v: a translation at %v of its line, words sung at %v", st, pos, motionSub, q.Sung)
					}
				}
			}
		}
	}
}

// BenchmarkLyricFrame is a frame of a word being sung, in each style and the
// classic one, the view built once and only painted since.
func BenchmarkLyricFrame(b *testing.B) {
	_, lines := readPreview(b)
	for _, st := range motion.Styles {
		b.Run(string(st.ID), func(b *testing.B) {
			m := newMotionRig(b, string(st.ID), lines, 880, 580, func(a *app) { a.settings.NpLight = false })
			m.at(msOf(9000), true)
			m.tt.Advance(time.Second)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				m.a.pl.Hold(msOf(9000 + i*16%2800))
				m.tt.Advance(17 * time.Millisecond)
			}
		})
	}
}

// Twice as fast, a song is no row of jumps; its lyrics shifted late begin
// before it does; and a loop going round to its start is a jump, once.
func TestLyricMotionSpeedShiftAndLoop(t *testing.T) {
	skipSlowVisualInShort(t)
	_, lines := readPreview(t)
	for _, st := range newStyles {
		m := newMotionRig(t, string(st), lines, 880, 580, nil)
		s := &m.a.lyricMotion
		m.a.pl.HoldSpeed(2)
		m.at(msOf(4000), true)
		m.tt.Advance(time.Millisecond)
		s.off = 0
		for range 90 {
			m.pos += 2 * time.Second / 60
			m.a.pl.Hold(m.pos)
			m.tt.Advance(time.Second / 60)
			if s.off != 0 {
				t.Fatalf("%s: twice as fast, %v passes for a jump", st, m.pos)
			}
		}
		if d := s.last.pos - m.pos; d < -80*time.Millisecond || d > 80*time.Millisecond {
			t.Errorf("%s: twice as fast, the lyrics are at %v, the song at %v", st, s.last.pos, m.pos)
		}
		m.a.pl.HoldSpeed(1)

		m.at(msOf(9000), true)
		m.play(400 * time.Millisecond)
		m.at(msOf(5000), true) // B goes round to A
		if st != motion.Pair && s.off == 0 {
			t.Errorf("%s: going round shows no ending", st)
		}
		m.play(300 * time.Millisecond)
		if s.last.view != s.viewAt(m.a.lyricMotionConfig(), s.last.pos, s.win.H, s.win.H*motionAnchor).view {
			t.Errorf("%s: gone round, the lines are not at their place", st)
		}

		m.a.settings.LyricShift = map[int64]int{1: -500}
		m.at(msOf(300), false)
		m.tt.Advance(time.Second)
		if s.last.pos != msOf(-200) {
			t.Errorf("%s: 300 ms in, 500 ms late, the lyrics are at %v", st, s.last.pos)
		}
	}
}

// The pane is worked by the keyboard alone: Tab to a style, and Enter.
func TestLyricMotionPickByKeyboard(t *testing.T) {
	_, lines := readPreview(t)
	m := newMotionRig(t, "", lines, 880, 580, plainPanes)
	m.a.openMotionPick()
	m.tt.Frame()
	m.tt.Advance(400 * time.Millisecond)
	for range 12 {
		m.tt.Key(0, ui.KeyTab)
		m.tt.Key(0, ui.KeyEnter)
		m.tt.Advance(50 * time.Millisecond)
		if !m.a.motionPick.open {
			t.Fatal("closed before a style was reached")
		}
		if m.a.motionPick.style == "lift" {
			return
		}
	}
	t.Errorf("Tab and Enter reach %q", m.a.motionPick.style)
}
