package motion

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

// The contract, shared with LyricMotionTest.kt: worked out by hand, and
// never written by a program.
type contract struct {
	Tolerance float64
	Styles    [][3]string
	Resolve   []struct {
		Why   string
		Prefs struct {
			Style, Level, Global    string
			WholeLine, ReduceMotion bool
		}
		Want map[string]any
	}
	Joined [][3]any
	Tracks map[string]trackData
	Cases  []struct {
		Name, Track, Style, Level, Mode string
		WholeLine                       bool
		Points                          []struct {
			At    int
			Why   string
			Frame map[string]any
			Lines map[string]map[string]float64
			Words map[string]map[string]float64
			Next  map[string]any
		}
	}
	Redirect []struct {
		Mode    string
		Elapsed int
		Want    float64
	}
	Fit [][3]float64
}

type trackData struct {
	Plain bool
	Lines []struct {
		At, End int
		Text    string
		Timed   bool
		Words   [][3]any
	}
}

func msec(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func (d trackData) lyrics() []lyrics.Line {
	out := make([]lyrics.Line, len(d.Lines))
	for i, l := range d.Lines {
		o := lyrics.Line{At: msec(l.At), End: msec(l.End), Text: l.Text, Timed: l.Timed}
		if d.Plain {
			o.At, o.End = lyrics.Untimed, lyrics.Untimed
		}
		for _, w := range l.Words {
			o.Words = append(o.Words, lyrics.Word{Text: w[0].(string), Start: msec(int(w[1].(float64))), End: msec(int(w[2].(float64)))})
			o.Text += w[0].(string)
		}
		out[i] = o
	}
	return out
}

func (d trackData) end() int {
	end := 0
	for _, l := range d.Lines {
		end = max(end, l.End)
	}
	return end
}

func load(t testing.TB) contract {
	t.Helper()
	var c contract
	b, err := os.ReadFile("testdata/contract.json")
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func lineValues(p LinePose) map[string]float64 {
	return map[string]float64{"focus": p.Focus, "alpha": p.Alpha, "unsung": p.Unsung, "sung": p.Sung, "lag": p.Lag, "scale": p.Scale, "shift": p.Shift, "slot": p.Slot, "blur": p.Blur}
}

func wordValues(p WordPose) map[string]float64 {
	return map[string]float64{"fill": p.Fill, "band": p.Band, "lift": p.Lift, "scale": p.Scale, "glow": p.Glow, "reach": p.Reach}
}

func TestContract(t *testing.T) {
	data := load(t)
	checked := 0
	for _, c := range data.Cases {
		track := Prepare(data.Tracks[c.Track].lyrics())
		cfg := Config{Style: ParseStyle(c.Style), Level: ParseLevel(c.Level), Mode: Mode(c.Mode), WholeLine: c.WholeLine}
		if c.Mode == "" {
			cfg.Mode = Full
		}
		for _, p := range c.Points {
			at := msec(p.At)
			same := func(what string, want map[string]float64, got map[string]float64) {
				for k, w := range want {
					g, ok := got[k]
					if checked++; !ok || math.Abs(g-w) > data.Tolerance {
						t.Errorf("%s @%d %s.%s = %.9f, want %.9f (%s)", c.Name, p.At, what, k, g, w, p.Why)
					}
				}
			}
			f := track.At(cfg, at)
			frame := map[string]any{"line": float64(f.Line), "anchor": float64(f.Anchor), "from": float64(f.From), "next": float64(f.Next), "reason": string(f.Reason), "quiet": nil}
			if f.Quiet {
				frame["quiet"] = []any{ms(f.QuietFrom), ms(f.QuietTo)}
			}
			n := track.Next(cfg, at)
			next := map[string]any{"moving": n.Moving, "wake": nil}
			if n.Wakes {
				next["wake"] = ms(n.Wake)
			}
			for what, pair := range map[string][2]map[string]any{"frame": {p.Frame, frame}, "next": {p.Next, next}} {
				for k, w := range pair[0] {
					if checked++; !reflect.DeepEqual(pair[1][k], w) {
						t.Errorf("%s @%d %s.%s = %v, want %v (%s)", c.Name, p.At, what, k, pair[1][k], w, p.Why)
					}
				}
			}
			for i, want := range p.Lines {
				var k int
				fmt.Sscan(i, &k)
				same("line "+i, want, lineValues(track.Line(cfg, at, k)))
			}
			for i, want := range p.Words {
				var k, w int
				fmt.Sscanf(i, "%d:%d", &k, &w)
				same("word "+i, want, wordValues(track.Words(cfg, at, k, nil)[w]))
			}
		}
	}
	t.Logf("%d values in %d cases", checked, len(data.Cases))
}

func TestPreferences(t *testing.T) {
	data := load(t)
	for i, s := range data.Styles {
		if g := Styles[i]; string(g.ID) != s[0] || g.Label != s[1] || g.Hint != s[2] || ParseStyle(s[0]) != g.ID {
			t.Errorf("style %d = %v, want %v", i, g, s)
		}
	}
	if len(Styles) != len(data.Styles) {
		t.Errorf("%d styles, want %d", len(Styles), len(data.Styles))
	}
	for _, r := range data.Resolve {
		c := Resolve(Prefs{Style: r.Prefs.Style, Level: r.Prefs.Level, WholeLine: r.Prefs.WholeLine, Global: Mode(r.Prefs.Global), ReduceMotion: r.Prefs.ReduceMotion})
		got := map[string]any{"style": string(c.Style), "level": string(c.Level), "mode": string(c.Mode), "wholeLine": c.WholeLine}
		for k, w := range r.Want {
			if got[k] != w {
				t.Errorf("%s: %s = %v, want %v", r.Why, k, got[k], w)
			}
		}
	}
	for _, r := range data.Redirect {
		if got := Redirect(Config{Style: Lift, Mode: Mode(r.Mode)}, msec(r.Elapsed)); math.Abs(got-r.Want) > data.Tolerance {
			t.Errorf("redirect %s after %d = %v, want %v", r.Mode, r.Elapsed, got, r.Want)
		}
	}
	for _, f := range data.Fit {
		if got := FitScale(f[0], f[1]); math.Abs(got-f[2]) > data.Tolerance {
			t.Errorf("FitScale(%v, %v) = %v, want %v", f[0], f[1], got, f[2])
		}
	}
}

func TestWordsThatMoveTogether(t *testing.T) {
	data := load(t)
	for _, j := range data.Joined {
		if got := joined(j[0].(string), j[1].(string)); got != j[2].(bool) {
			t.Errorf("joined(%q, %q) = %v", j[0], j[1], got)
		}
	}
	track := Prepare(data.Tracks["syllables"].lyrics())
	for w, want := range [][2]int{{0, 3}, {0, 3}, {0, 3}, {0, 3}, {4, 4}} {
		if a, b := track.Group(0, w); a != want[0] || b != want[1] {
			t.Errorf("word %d moves with %d to %d, want %v", w, a, b, want)
		}
	}
}

// each calls f with every track in every style, level and mode.
func each(t *testing.T, f func(t *testing.T, name string, d trackData, track *Track, c Config)) {
	data := load(t)
	for name, d := range data.Tracks {
		track := Prepare(d.lyrics())
		for _, s := range Styles {
			for _, c := range []Config{
				{s.ID, Large, Full, false}, {s.ID, Medium, Full, false}, {s.ID, Small, Full, false},
				{s.ID, Large, Lite, false}, {s.ID, Large, Still, false}, {s.ID, Large, Full, true},
			} {
				f(t, name, d, track, c)
			}
		}
	}
}

// A snapshot is all that shows at a time.
type snapshot struct {
	Frame Frame
	Lines []LinePose
	Words [][]WordPose
}

// take fills s with what shows at a time, using its room again.
func (s *snapshot) take(t *Track, c Config, at time.Duration) *snapshot {
	if s.Lines == nil {
		s.Lines, s.Words = make([]LinePose, len(t.lines)), make([][]WordPose, len(t.lines))
	}
	s.Frame = t.At(c, at)
	for i := range t.lines {
		s.Lines[i], s.Words[i] = t.Line(c, at, i), t.Words(c, at, i, s.Words[i])
	}
	return s
}

func (s *snapshot) equal(o *snapshot) bool {
	return s.Frame == o.Frame && slices.Equal(s.Lines, o.Lines) && slices.EqualFunc(s.Words, o.Words, slices.Equal[[]WordPose])
}

// Every value stays in its range, and the words sung never go back.
func TestBounds(t *testing.T) {
	each(t, func(t *testing.T, name string, d trackData, track *Track, c Config) {
		in := func(at int, what string, v, lo, hi float64) {
			if !(v >= lo-1e-9 && v <= hi+1e-9) {
				t.Fatalf("%s %v @%d: %s = %v, outside %v to %v", name, c, at, what, v, lo, hi)
			}
		}
		sung, s := make([]float64, len(d.Lines)), new(snapshot)
		for at := -500; at < d.end()+1500; at += 3 {
			s.take(track, c, msec(at))
			focus := 0.0
			for i, p := range s.Lines {
				focus += p.Focus
				in(at, "focus", p.Focus, 0, 1)
				in(at, "alpha", p.Alpha, 0, 1)
				in(at, "lag", p.Lag, 0, 1)
				in(at, "scale", p.Scale, 0.84, 1)
				in(at, "shift", p.Shift, -0.25, 0.25)
				in(at, "slot", p.Slot, -1, 2)
				in(at, "blur", p.Blur, 0, 1)
				total := 0.0
				for _, w := range s.Words[i] {
					total += w.Fill
					in(at, "fill", w.Fill, 0, 1)
					in(at, "band", w.Band, 0, 1)
					in(at, "lift", w.Lift, 0, 0.06)
					in(at, "word scale", w.Scale, 1, 1.05)
					in(at, "glow", w.Glow, 0, 1)
					in(at, "reach", w.Reach, 0, 1)
				}
				if total < sung[i]-1e-9 {
					t.Fatalf("%s %v @%d: line %d went back from %v to %v", name, c, at, i, sung[i], total)
				}
				sung[i] = total
			}
			in(at, "focus of all lines", focus, 0, 1)
		}
	})
}

// Moving, nothing seen jumps: but for a word that takes no time, or whose
// time began before the word ahead of it, which lights as it comes.
func TestContinuity(t *testing.T) {
	each(t, func(t *testing.T, name string, d trackData, track *Track, c Config) {
		if c.Mode == Still || c.Style == Classic {
			return
		}
		was, now := new(snapshot).take(track, c, msec(-10)), new(snapshot)
		for at := -9; at < d.end()+1500; at++ {
			now.take(track, c, msec(at))
			near := func(what string, a, b float64) {
				if math.Abs(a-b) > 0.05 {
					t.Fatalf("%s %v @%d: %s jumps from %v to %v", name, c, at, what, a, b)
				}
			}
			for i := range now.Lines {
				a, b := was.Lines[i], now.Lines[i]
				near("focus", a.Focus, b.Focus)
				near("alpha", a.Alpha, b.Alpha)
				near("scale", a.Scale, b.Scale)
				near("shift", a.Shift, b.Shift)
				near("slot", a.Slot, b.Slot)
				near("blur", a.Blur, b.Blur)
				if at-1 >= 0 && was.Frame.Anchor == now.Frame.Anchor {
					near("lag", a.Lag, b.Lag)
				} else if was.Frame.Anchor != now.Frame.Anchor && (a.Lag != 0 || b.Lag < 0.95) {
					t.Fatalf("%s %v @%d: line %d sets out before it arrived, or part of the way: %v, %v", name, c, at, i, a.Lag, b.Lag)
				}
				bandA, bandB := 0.0, 0.0
				for w := range now.Words[i] {
					x, y, own := was.Words[i][w], now.Words[i][w], track.lines[i].words[w]
					bandA, bandB = bandA+x.Band, bandB+y.Band
					near("lift", x.Lift, y.Lift)
					near("glow", x.Glow, y.Glow)
					// A word fills no faster than it is sung.
					if d := own.to - own.from; d > 0 && own.start == own.from {
						near("fill", x.Fill*a.Focus*min(1, d/40), y.Fill*b.Focus*min(1, d/40))
					}
				}
				near("band", bandA, bandB)
			}
			was, now = now, was
		}
	})
}

// Whatever Next says stays still, stays still until it says; and in the
// end nothing asks for frames.
func TestNextIsTrue(t *testing.T) {
	each(t, func(t *testing.T, name string, d trackData, track *Track, c Config) {
		moving := 0
		was, now := new(snapshot).take(track, c, msec(-10)), new(snapshot)
		for at := -10; at < d.end()+1500; at++ {
			n := track.Next(c, msec(at))
			if n.Wakes && n.Wake <= msec(at) {
				t.Fatalf("%s %v @%d: wakes at %v, not after", name, c, at, n.Wake)
			}
			now.take(track, c, msec(at+1))
			if n.Moving {
				moving++
			} else if (!n.Wakes || n.Wake > msec(at+1)) && !was.equal(now) {
				t.Fatalf("%s %v @%d: changes unannounced (%+v)\n%+v\n%+v", name, c, at, n, was, now)
			}
			was, now = now, was
		}
		if n := track.Next(c, msec(d.end()+1500)); n.Moving || n.Wakes {
			t.Errorf("%s %v: still asks for frames when over: %+v", name, c, n)
		}
		if (c.Mode == Still || c.Style == Classic && c.WholeLine) && moving > 0 {
			t.Errorf("%s %v: moves for %d ms", name, c, moving)
		}
	})
}

// Played at any speed, in any steps, a frame is the one a seek shows.
func TestPlayingAndSeekingAgree(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	each(t, func(t *testing.T, name string, d trackData, track *Track, c Config) {
		steps := map[string]func() time.Duration{
			"0.5x":      func() time.Duration { return 16667 * time.Microsecond / 2 },
			"1x":        func() time.Duration { return 16667 * time.Microsecond },
			"2x":        func() time.Duration { return 16667 * time.Microsecond * 2 },
			"irregular": func() time.Duration { return time.Duration(r.Intn(180)-20) * time.Millisecond },
		}
		for speed, step := range steps {
			played := new(snapshot)
			for at, k := time.Duration(0), 0; at < msec(d.end()+800); at, k = at+step(), k+1 {
				played.take(track, c, at)
				if k%7 == 0 && !played.equal(new(snapshot).take(Prepare(d.lyrics()), c, at)) {
					t.Fatalf("%s %v %s @%v: not as a seek there shows", name, c, speed, at)
				}
			}
		}
	})
}

// The words fill as lyrics.SungAt has them, and the lines are lyrics.Index's.
func TestAgreesWithLyrics(t *testing.T) {
	data := load(t)
	for name, d := range data.Tracks {
		lines := d.lyrics()
		if d.Plain || name == "blank" {
			continue
		}
		track, c := Prepare(lines), Config{Style: LineWave, Level: Large, Mode: Full}
		for at := -10; at < d.end()+100; at++ {
			i := lyrics.Index(lines, msec(at))
			if f := track.At(c, msec(at)); f.Line != i {
				t.Fatalf("%s @%d: line %d, want %d", name, at, f.Line, i)
			}
			if i < 0 || !lines[i].Timed {
				continue
			}
			k, f := lyrics.SungAt(lines[i].Words, msec(at))
			for w, p := range track.Words(c, msec(at), i, nil) {
				want := 0.0
				if w < k {
					want = 1
				} else if w == k {
					want = f
				}
				if math.Abs(p.Fill-want) > 1e-9 {
					t.Fatalf("%s @%d: word %d filled %v, want %v", name, at, w, p.Fill, want)
				}
			}
		}
	}
}

// Each style has a motion no other has, and none without full motion.
func TestStylesDiffer(t *testing.T) {
	data := load(t)
	seen := func(c Config) string {
		has := map[string]bool{}
		for _, name := range []string{"words", "held"} {
			track, s := Prepare(data.Tracks[name].lyrics()), new(snapshot)
			for at := 0; at < 8000; at += 5 {
				s.take(track, c, msec(at))
				for i, p := range s.Lines {
					has["shift"] = has["shift"] || p.Shift != 0
					has["slot"] = has["slot"] || p.Slot != 0
					has["wave"] = has["wave"] || p.Lag != s.Lines[0].Lag
					for _, w := range s.Words[i] {
						has["band"] = has["band"] || w.Band > 0
						has["lift"] = has["lift"] || w.Lift > 0
						has["glow"] = has["glow"] || w.Glow > 0
					}
				}
			}
		}
		var out []string
		for _, k := range []string{"band", "lift", "glow", "wave", "slot", "shift"} {
			if has[k] {
				out = append(out, k)
			}
		}
		return strings.Join(out, " ")
	}
	own := map[Style]string{SoftBand: "band", Lift: "lift", Afterglow: "glow", LineWave: "wave", Pair: "slot", Focus: "shift"}
	for s, want := range own {
		if got := seen(Config{Style: s, Level: Small, Mode: Full}); got != want {
			t.Errorf("%s moves by %q, want %q", s, got, want)
		}
		if s == Pair || s == Focus {
			continue // where the lines stand stays, still
		}
		for _, m := range []Mode{Lite, Still} {
			if got := seen(Config{Style: s, Level: Large, Mode: m}); got != "" {
				t.Errorf("%s in %s moves by %q", s, m, got)
			}
		}
	}
}

func TestFramesDoNotAllocate(t *testing.T) {
	track, c := Prepare(load(t).Tracks["words"].lyrics()), Config{Style: Focus, Level: Large, Mode: Full}
	buf := make([]WordPose, 0, 8)
	if n := testing.AllocsPerRun(100, func() {
		track.At(c, msec(3050))
		track.Line(c, msec(3050), 1)
		buf = track.Words(c, msec(3050), 1, buf)
		track.Next(c, msec(3050))
	}); n != 0 {
		t.Errorf("%v allocations a frame", n)
	}
}

var update = flag.Bool("update", false, "write testdata/parity.json, what this end gives, for the other to match")

// parity is a sum of all that shows at a time, each value with a weight of
// its own: what both ends must come to.
func (t *Track) parity(c Config, at time.Duration) float64 {
	sum, k := 0.0, 0
	add := func(vs ...float64) {
		for _, v := range vs {
			k++
			sum += v * float64(k*37%101+1)
		}
	}
	bit := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}
	f, n := t.At(c, at), t.Next(c, at)
	add(float64(f.Line), float64(f.Anchor), float64(f.From), float64(f.Next), bit(f.Quiet), ms(f.QuietFrom), ms(f.QuietTo), bit(n.Moving), bit(n.Wakes), ms(n.Wake))
	for i := range t.lines {
		p := t.Line(c, at, i)
		add(p.Focus, p.Alpha, p.Unsung, p.Sung, p.Lag, p.Scale, p.Shift, p.Slot, p.Blur)
		for _, w := range t.Words(c, at, i, nil) {
			add(w.Fill, w.Band, w.Lift, w.Scale, w.Glow, w.Reach)
		}
	}
	return sum
}

// The other end's numbers are these, in places no one worked out by hand.
// It says the two ends agree, not that either is right: TestContract does.
func TestParity(t *testing.T) {
	data := load(t)
	got := map[string][]float64{}
	for name, d := range data.Tracks {
		track := Prepare(d.lyrics())
		for _, s := range Styles[1:] {
			for _, c := range []Config{{s.ID, Large, Full, false}, {s.ID, Small, Full, false}, {s.ID, Medium, Lite, false}, {s.ID, Large, Still, true}} {
				key := fmt.Sprintf("%s/%s/%s/%s/%v", name, c.Style, c.Level, c.Mode, c.WholeLine)
				for at := -137; at < d.end()+900; at += 311 {
					got[key] = append(got[key], math.Round(track.parity(c, msec(at))*1e5)/1e5)
				}
			}
		}
	}
	const file = "testdata/parity.json"
	if *update {
		b, _ := json.Marshal(got)
		if err := os.WriteFile(file, []byte(strings.ReplaceAll(string(b), "],", "],\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string][]float64{}
	b, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(b, &want)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(want) != len(got) {
		t.Errorf("%d rows, want %d", len(got), len(want))
	}
	for key, row := range got {
		for i, v := range row {
			if i >= len(want[key]) || math.Abs(v-want[key][i]) > 1e-3 {
				t.Errorf("%s @%d: %v is not in %s; if the contract changed, on both ends, run with -update", key, i*311-137, v, file)
				break
			}
		}
	}
}
