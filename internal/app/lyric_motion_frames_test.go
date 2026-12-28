package app

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// previewScript is internal/lyrics/motion/testdata/preview.json: the lyrics
// and scenes both ends' film shows.
type previewScript struct {
	Lines []struct {
		Start, End  int
		Translation string
		Words       []struct {
			Text       string
			Start, End int
		}
	}
	Scenes struct {
		Flow   struct{ FPS, From, To int }
		Events struct {
			FPS, Start int
			Steps      []struct {
				Do     string
				MS, To int
			}
		}
	}
}

func msOf(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func readPreview(t testing.TB) (previewScript, []lyrics.Line) {
	t.Helper()
	b, err := os.ReadFile("../lyrics/motion/testdata/preview.json")
	if err != nil {
		t.Fatal(err)
	}
	var s previewScript
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	var lines []lyrics.Line
	for _, l := range s.Lines {
		line := lyrics.Line{At: msOf(l.Start), End: msOf(l.End), Translation: l.Translation, Timed: true}
		for _, w := range l.Words {
			line.Text += w.Text
			line.Words = append(line.Words, lyrics.Word{Text: w.Text, Start: msOf(w.Start), End: msOf(w.End)})
		}
		lines = append(lines, line)
	}
	return s, lines
}

// motionRig is Now Playing with lines, w by h, in a style, held at a time.
type motionRig struct {
	a   *app
	tt  *ui.Tester
	pos time.Duration
}

func newMotionRig(t testing.TB, style string, lines []lyrics.Line, w, h int, set func(*app)) *motionRig {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	a.settings.LyricMotion = style
	a.nowPlaying = true
	a.pl.Cue([]model.Track{{ID: 1, Name: "晚风", Artists: []model.Artist{{Name: "Cloudy 测试"}}, Duration: 60000}})
	a.pl.SetLyrics(lines)
	motionCover(a, ui.RGB(62, 84, 128))
	if set != nil {
		set(a)
	}
	m := &motionRig{a: a}
	a.pl.HoldPaused(0)
	m.tt = ui.NewTester(a.view, w, h)
	for range 3 {
		m.tt.Advance(time.Second)
	}
	return m
}

// motionCover gives the track a cover in one color.
func motionCover(a *app, col ui.Color) {
	url := "fixture-motion"
	a.pl.Queue()[0].Album.PicURL = url
	a.pl.Current().Album.PicURL = url
	art := &artwork{bmp: solidBitmap(col), tint: col}
	for _, size := range []int{96, 120, 240, 600} {
		key := coverfile.Sized(url, size)
		a.art.art[key], a.art.art[key+"#backdrop"] = art, art
	}
}

// at sets the player at pos, playing or paused, as it would tell the window
// of: a press, or a seek.
func (m *motionRig) at(pos time.Duration, playing bool) {
	m.pos = pos
	if playing {
		m.a.pl.Hold(pos)
	} else {
		m.a.pl.HoldPaused(pos)
	}
	m.tt.Frame()
}

// play plays on for d of the clock, the song at speed, a display's frame at
// a time, drawing only the frames the lyrics ask for.
func (m *motionRig) play(d time.Duration) {
	const frame = time.Second / 60
	for d > 0 {
		step := min(d, frame)
		if d-step < time.Millisecond {
			step = d
		}
		m.pos += step
		m.a.pl.Hold(m.pos)
		m.tt.Advance(step)
		d -= step
	}
}

func (m *motionRig) shot(t testing.TB, path string) {
	t.Helper()
	savePNG(t, path, m.tt.Image())
}

func savePNG(t testing.TB, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

type filmFrame struct {
	File    string `json:"file"`
	WallMS  int    `json:"wall_ms"`
	MediaMS int    `json:"media_ms"`
}

// TestLyricMotionFilm writes the film of each style, and of the classic
// lyrics, as frames of Now Playing itself: CLOUDY_MOTION_FILM is where to,
// and CLOUDY_MOTION_STYLES which, all with none. It draws as the GPU does,
// by the shaders, on the CPU.
func TestLyricMotionFilm(t *testing.T) {
	dir := os.Getenv("CLOUDY_MOTION_FILM")
	if dir == "" {
		t.Skip("set CLOUDY_MOTION_FILM to export the lyric styles' frames")
	}
	const w, h, wide = 880, 580, 640
	sweepShaderAlways = true
	defer func() { sweepShaderAlways = false }()
	script, lines := readPreview(t)
	only := os.Getenv("CLOUDY_MOTION_STYLES")
	for _, st := range motion.Styles {
		if only != "" && !strings.Contains(only, string(st.ID)) {
			continue
		}
		for _, scene := range []string{"flow", "events"} {
			t.Run(string(st.ID)+"/"+scene, func(t *testing.T) {
				out := filepath.Join(dir, string(st.ID), scene)
				tmp := t.TempDir()
				m := newMotionRig(t, string(st.ID), lines, w, h, nil)
				var frames []filmFrame
				fps := script.Scenes.Flow.FPS
				step := time.Second / time.Duration(fps)
				shoot := func(wall, pos time.Duration) {
					name := fmt.Sprintf("%04d", len(frames)+1)
					m.shot(t, filepath.Join(tmp, name+".png"))
					frames = append(frames, filmFrame{name + ".webp", int(wall.Milliseconds()), int(pos.Milliseconds())})
				}
				if scene == "flow" {
					from, to := msOf(script.Scenes.Flow.From), msOf(script.Scenes.Flow.To)
					m.at(from, true)
					shoot(0, from)
					for wall := step; from+wall <= to; wall += step {
						m.play(step)
						shoot(wall, m.pos)
					}
				} else {
					e := script.Scenes.Events
					wall := time.Duration(0)
					m.at(msOf(e.Start), false)
					for _, s := range e.Steps {
						m.a.npScrub.held = s.Do == "drag"
						m.a.npScrub.v = float64(s.To) / 1000
						if s.Do == "cancel" {
							// Dropped, not let go of, which would seek.
							m.a.npScrub.active, m.a.npScrub.v = false, m.pos.Seconds()
						}
						switch s.Do {
						case "seek":
							m.at(msOf(s.To), true)
							continue
						case "play":
							m.at(m.pos, true)
						default:
							m.at(m.pos, false)
						}
						for end := wall + msOf(s.MS); wall+step/2 < end; {
							wall += step
							if s.Do == "play" {
								m.play(step)
							} else {
								m.tt.Advance(step)
							}
							shoot(wall, m.pos)
						}
					}
				}
				if err := os.MkdirAll(out, 0o755); err != nil {
					t.Fatal(err)
				}
				hi := h * wide / w / 2 * 2
				cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-i", filepath.Join(tmp, "%04d.png"), "-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", wide, hi),
					"-c:v", "libwebp", "-quality", "72", "-compression_level", "4", "-f", "image2", filepath.Join(out, "%04d.webp"))
				if b, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, b)
				}
				b, _ := json.Marshal(map[string]any{"platform": "desktop", "style": st.ID, "scene": scene, "fps": fps, "width": wide, "height": hi, "frames": frames})
				if err := os.WriteFile(filepath.Join(out, "manifest.json"), b, 0o644); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// edgeLines are lyrics hard to show: five scripts, one read from the right,
// marks, emoji of many characters, a word cut in two, and lines of many
// rows. Each takes four seconds, a word as long as another.
func edgeLines() []lyrics.Line {
	var out []lyrics.Line
	for i, ws := range [][]string{
		{"夜", "に", "駆", "け", "て", "ゆ", "く"},
		{"사랑", "했던 ", "그날", "처럼 ", "다시"},
		{"يا ", "ليل ", "الصب ", "متى ", "غده"},
		{"Café ", "de ", "nai\u0308ve ", "e\u0301", "toile ", "👩‍🚀", "✨"},
		{"把", "没", "有", "说", "完", "的", "话", "慢", "慢", "写", "进", "明", "天", "清", "晨", "的", "第", "一", "束", "光", "里", "再", "把", "它", "轻", "轻", "寄", "给", "远", "方", "的", "你", "听"},
		{"Somewhere ", "between ", "the ", "ex", "tra", "or", "di", "na", "ry ", "and ", "the ", "every", "day ", "I ", "found ", "you ", "waiting"},
	} {
		at := time.Duration(i) * 5 * time.Second
		l := lyrics.Line{At: at, End: at + 4*time.Second, Timed: true}
		each := 4 * time.Second / time.Duration(len(ws))
		for j, w := range ws {
			l.Text += w
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: at + time.Duration(j)*each, End: at + time.Duration(j+1)*each})
		}
		out = append(out, l)
	}
	return out
}

// TestLyricMotionStills writes each style at chosen times side by side:
// CLOUDY_MOTION_STILLS is where to, CLOUDY_MOTION_AT when, in ms.
func TestLyricMotionStills(t *testing.T) {
	dir := os.Getenv("CLOUDY_MOTION_STILLS")
	if dir == "" {
		t.Skip("set CLOUDY_MOTION_STILLS to export stills of the lyric styles")
	}
	sweepShaderAlways = true
	defer func() { sweepShaderAlways = false }()
	_, lines := readPreview(t)
	if os.Getenv("CLOUDY_MOTION_EDGE") != "" {
		lines = edgeLines()
	}
	at := []int{900, 1700, 3250, 4900}
	if s := os.Getenv("CLOUDY_MOTION_AT"); s != "" {
		at = nil
		for _, f := range strings.Split(s, ",") {
			n := 0
			fmt.Sscan(f, &n)
			at = append(at, n)
		}
	}
	for _, st := range motion.Styles {
		if only := os.Getenv("CLOUDY_MOTION_STYLES"); only != "" && !strings.Contains(only, string(st.ID)) {
			continue
		}
		w, h, scale := 880, 580, 1
		if s := os.Getenv("CLOUDY_MOTION_SIZE"); s != "" {
			fmt.Sscanf(s, "%dx%dx%d", &w, &h, &scale) // of a window, zoomed scale in 100
		}
		m := newMotionRig(t, string(st.ID), lines, w, h, func(a *app) {
			if os.Getenv("CLOUDY_MOTION_BRIGHT") != "" {
				a.settings.Appearance = "light"
				motionCover(a, ui.RGB(250, 246, 226))
			}
		})
		if scale > 1 {
			m.tt.SetScale(float32(scale) / 100)
			m.tt.Advance(time.Second)
		}
		for _, x := range at {
			if d := msOf(x) - m.pos; d < 0 || d > 2*time.Second {
				m.at(msOf(x)-700*time.Millisecond, false)
				m.tt.Advance(time.Second)
			}
			m.at(m.pos, true)
			m.play(msOf(x) - m.pos)
			m.shot(t, filepath.Join(dir, fmt.Sprintf("%05d-%s.png", x, st.ID)))
		}
	}
}
