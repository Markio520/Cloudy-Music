package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
)

// Choosing how Now Playing's lyrics move (歌词动效), from its tabs and from
// the settings: a pane of the styles, each in small, the one looked at
// moving by a clock of its own. What is chosen shows on Now Playing at once
// and is kept only once saved: closing the pane goes back.

// motionPick is the pane: open or not, what is on trial, and the preview.
type motionPick struct {
	open         bool
	style, level string
	stage        motionStage
	live         motion.Style // the one moving, since since
	since        time.Time
}

// motionDemo are the lyrics of the previews, Cloudy's own: three lines, the
// second ending in a note held, over again every motionDemoLoop. A preview
// plays the second time through, with lines before and after it.
var motionDemo = func() []lyrics.Line {
	var out []lyrics.Line
	add := func(at int, text string, each, last int) {
		l := lyrics.Line{At: msOfMotion(at), Text: text, Timed: true}
		rs := []rune(text)
		for i, r := range rs {
			d := each
			if i == len(rs)-1 {
				d = last
			}
			l.Words = append(l.Words, lyrics.Word{Text: string(r), Start: msOfMotion(at), End: msOfMotion(at + d)})
			at += d
		}
		l.End = msOfMotion(at)
		out = append(out, l)
	}
	for n := range 4 {
		at := n * int(motionDemoLoop/time.Millisecond)
		add(at, "雨停在窗前", 290, 340)
		add(at+1700, "我还在听", 260, 1700)
		add(at+4400, "天快亮了", 300, 500)
	}
	return out
}()

const motionDemoLoop = 6 * time.Second

func msOfMotion(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// motionPose is when in the loop a preview at rest shows its style best.
func motionPose(st motion.Style) time.Duration {
	switch st {
	case motion.Lift:
		return msOfMotion(2380)
	case motion.LineWave:
		return msOfMotion(1700 + 90)
	case motion.Afterglow:
		return msOfMotion(3300)
	}
	return msOfMotion(3000)
}

// openMotionPick opens the pane on what is kept.
func (a *app) openMotionPick() {
	s := &a.settings
	a.motionPick.open, a.motionPick.live = true, ""
	a.motionPick.style, a.motionPick.level = string(motion.ParseStyle(s.LyricMotion)), string(motion.ParseLevel(s.LyricMotionLevel))
	a.redraw()
}

// saveMotionPick keeps what is on trial, if it is not what was kept.
func (a *app) saveMotionPick() {
	s, m := &a.settings, &a.motionPick
	m.open = false
	if string(motion.ParseStyle(s.LyricMotion)) == m.style && string(motion.ParseLevel(s.LyricMotionLevel)) == m.level {
		return
	}
	s.LyricMotion, s.LyricMotionLevel = m.style, m.level
	a.changed()
}

func motionLabel(style string) string {
	id := motion.ParseStyle(style)
	for _, st := range motion.Styles {
		if st.ID == id {
			return st.Label
		}
	}
	return ""
}

// lyricMotionButton names the style of the lyrics by Now Playing's tabs, as
// stageStyleButton does the stage's, and opens the pane.
func (a *app) lyricMotionButton(c *ui.Context) {
	if lines, _ := a.shownLyrics(); a.npPane != paneLyrics || len(lines) == 0 {
		return
	}
	style, _ := a.lyricMotionPrefs()
	b := actionBase(c.Key("lyric-motion")).Padding(6, 10, 6, 14).Radius(999).Gap(4).AlignItems(ui.Center).
		Label("歌词动效").Tooltip("歌词动效")
	bg, fg := ui.Transparent, white.Alpha(0.55)
	if b.Hovered() || b.FocusVisible() {
		bg, fg = white.Alpha(0.06), white.Alpha(0.8)
	}
	b.Background(a.animColor(b, "bg", bg))
	b.Children(func() {
		ui.Text(c, motionLabel(style)).FontSize(13).FontWeight(600).TextColor(fg).SingleLine()
		ui.Icon(c, iconDown).Size(12, 12).TextColor(fg)
	})
	if b.Clicked() {
		a.growFrom("lyric-motion", b, 14)
		a.openMotionPick()
	}
}

// motionNotes say why the style chosen shows less than it could, now.
func (a *app) motionNotes(style motion.Style) []string {
	var out []string
	if style == motion.Classic {
		return nil
	}
	switch a.motion {
	case motionOff:
		out = append(out, "动效已关闭，只保留静态高亮")
	case motionLite:
		out = append(out, "动效为精简，只保留逐词填充")
	}
	byWord := style == motion.SoftBand || style == motion.Lift || style == motion.Afterglow
	lines, _ := a.shownLyrics()
	timed := false
	for i := range lines {
		timed = timed || lines[i].Timed
	}
	switch {
	case a.pl.Current() != nil && len(lines) == 0:
	case len(lines) > 0 && lyrics.IsPlain(lines):
		out = append(out, "当前歌词没有时间，不随播放移动")
	case byWord && a.settings.NpWholeLines:
		out = append(out, "已开启整行亮起，不显示逐词效果")
	case byWord && len(lines) > 0 && !timed:
		out = append(out, "当前歌词只有行级时间，按整行亮起")
	}
	if a.settings.LyricPerspective {
		out = append(out, "透视排版只用于经典")
	}
	return out
}

// motionPickDialog is the pane.
func (a *app) motionPickDialog(c *ui.Context) {
	m := &a.motionPick
	w, _ := c.Size()
	pw := min(736, w-32)
	a.dialog(c, "lyric-motion", 0.18, &m.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(pw).TextColor(ink.text).Label("歌词动效")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "歌词动效", "", func() { m.open = false })
			dialogBody(c).Children(func() {
				a.motionCards(c, ink, pw-56)
				a.motionLevelRow(c, ink)
				if notes := a.motionNotes(motion.Style(m.style)); len(notes) > 0 {
					ui.Text(c.Key("notes"), strings.Join(notes, "；")).FontSize(12.5).TextColor(ink.muted).LineHeight(1.4).Padding(10, 28, 0, 28)
				}
			})
			dialogFooter(c, func() {
				plain := m.style == string(motion.Classic) && m.level == string(motion.Large)
				if settingButton(c.Key("reset"), ink, "恢复默认", nil, plain, false).Clicked() {
					m.style, m.level = string(motion.Classic), string(motion.Large)
				}
				ui.Spacer(c)
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					m.open = false
				}
				if primaryButton(c.Key("save"), "保存", nil, a.pal, false).Clicked() {
					a.saveMotionPick()
				}
			})
		})
	})
	if !m.open && m.stage.laid != nil && a.dialogsUp == 0 {
		m.stage = motionStage{}
	}
}

func (a *app) motionLevelRow(c *ui.Context, ink paneInk) {
	m := &a.motionPick
	levels := []motion.Level{motion.Off, motion.Small, motion.Medium, motion.Large}
	at := 0
	for i, l := range levels {
		if string(l) == m.level {
			at = i
		}
	}
	row := ui.Row(c.Key("level")).Padding(14, 28, 0, 28).Gap(12).AlignItems(ui.Center)
	if m.style == string(motion.Classic) {
		row.Opacity(0.4) // it has none
	}
	row.Children(func() {
		ui.Text(c, "强度").FontSize(14).FontWeight(500).Grow(1)
		if a.segmentedNamed(c.Key("levels"), "歌词动效强度", &at, "关闭", "小", "中", "大") {
			m.level = string(levels[at])
		}
	})
}

// motionCards are the styles, each in small over its name and what it does.
func (a *app) motionCards(c *ui.Context, ink paneInk, room float32) {
	m := &a.motionPick
	const gap = 10
	cols := max(2, min(4, int((room+gap)/(150+gap))))
	wide := float32(int((room - 2 - gap*float32(cols-1)) / float32(cols))) // the pane's border takes some
	m.stage.take(motionDemo)
	size := min(18, wide/8.6)
	m.stage.lay(motionLook{width: wide - 2*motionPadX, size: size, family: a.lyricFamily(), weight: 800, lineHeight: 1.25, sparse: true})
	live := motion.Style(m.style)
	ui.Row(c.Key("styles")).Wrap().Gap(gap).Padding(2, 28, 0, 28).Label("歌词动效样式").Children(func() {
		for _, st := range motion.Styles {
			chosen := string(st.ID) == m.style
			b := actionBase(c.Key(string(st.ID))).Column().AlignItems(ui.Stretch).Width(wide).Radius(14).Label(st.Label + "，" + st.Hint)
			if b.Hovered() || b.FocusVisible() {
				live = st.ID
			}
			line, thick := ink.line, float32(1)
			if chosen {
				line, thick = a.pal.accent, 2
			}
			b.Children(func() {
				ui.Box(c.Key("preview")).Height(88).Radius(14).Background(ui.Hex("#262a33")).Border(thick, line).PassThrough().Scale(1, 1+1e-6).
					Draw(func(p *ui.Painter, r ui.Rect) { a.paintMotionDemo(p, r, st.ID) })
				ui.Column(c).Padding(7, 4, 6, 4).Gap(2).AlignItems(ui.Start).Children(func() {
					ui.Text(c, st.Label).FontSize(13).FontWeight(600).TextColor(ink.text).SingleLine()
					ui.Text(c, st.Hint).FontSize(11.5).TextColor(ink.muted).LineHeight(1.35)
				})
			})
			if b.Clicked() {
				m.style = string(st.ID)
			}
		}
	})
	if live != m.live {
		m.live, m.since = live, c.Now()
	}
}

// paintMotionDemo paints the preview of a style in r: moving, if it is the
// one looked at, else at rest where it shows best.
func (a *app) paintMotionDemo(p *ui.Painter, r ui.Rect, st motion.Style) {
	m := &a.motionPick
	cfg := a.motionConfigOf(string(st), m.level, false)
	o := motionPaint{box: r, focus: r.H * 0.34, speed: 1, rate: sweepFPS, demo: true}
	if st == motion.Classic {
		// Its own fill and short change of line, its lines smaller beside
		// the one sung.
		cfg = motion.Config{Style: motion.SoftBand, Level: motion.Large, Mode: motion.Lite}
		if a.motion == motionOff {
			cfg.Mode = motion.Still
		}
		o.rest = npLineRest
	}
	at := motionPose(st)
	if st == m.live && cfg.Mode != motion.Still && m.open {
		o.playing = true
		at = p.Now().Sub(m.since) % motionDemoLoop
	}
	if !a.settings.PowerSaver {
		o.blur = 6 * m.stage.look.size / 30
	}
	p.Clip(r, 12, func() { m.stage.paint(p, cfg, motionDemoLoop+at, o) })
}
