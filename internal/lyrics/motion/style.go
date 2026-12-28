// Package motion is the timing contract of Now Playing's lyric styles: for
// lyrics, a media time, a style and a level, what each line and word shows
// in that frame, as shares and ems, without pixels, colors or glyphs. The
// Android app has the same functions in Kotlin (LyricMotion.kt), checked
// against the same testdata; docs/architecture/lyric-motion.md tells what
// the values mean and how each end draws them.
//
// Everything is a function of the media time alone: a frame reached by
// playing and by seeking is the same.
package motion

import (
	"strings"
	"time"
)

// A Style is a lyric style, by the name both ends keep it under.
type Style string

const (
	Classic   Style = "classic"   // each end's own lyrics from before these styles
	SoftBand  Style = "soft-band" // L01 柔光跟唱
	Lift      Style = "lift"      // L02 轻抬
	Afterglow Style = "afterglow" // L03 余韵
	LineWave  Style = "line-wave" // L04 行间波浪
	Pair      Style = "pair"      // L05 双行接唱
	Focus     Style = "focus"     // L06 聚焦
)

// A StyleInfo names a style to the listener.
type StyleInfo struct {
	ID          Style
	Label, Hint string
}

// Styles are the styles in the order they are offered.
var Styles = []StyleInfo{
	{Classic, "经典", "沿用原来的歌词效果"},
	{SoftBand, "柔光跟唱", "一条柔光在字里随歌声走过"},
	{Lift, "轻抬", "唱到的词轻轻抬起再落回"},
	{Afterglow, "余韵", "长音在字里慢慢亮开再收拢"},
	{LineWave, "行间波浪", "换句时各行依次跟上"},
	{Pair, "双行接唱", "只看这一句和下一句"},
	{Focus, "聚焦", "当前句最清晰，远处渐淡"},
}

// ParseStyle reads a style as kept: Classic for none or one not known, as
// one from a later version.
func ParseStyle(s string) Style {
	for _, i := range Styles {
		if string(i.ID) == s {
			return i.ID
		}
	}
	return Classic
}

// A Level is how strong a style is.
type Level string

const (
	Off    Level = "off"
	Small  Level = "small"
	Medium Level = "medium"
	Large  Level = "large"
)

// ParseLevel reads a level as kept, in either case, as Android keeps its
// own in capitals: Large for none or one not known, as Android always has.
func ParseLevel(s string) Level {
	switch l := Level(strings.ToLower(s)); l {
	case Off, Small, Medium:
		return l
	}
	return Large
}

// A Mode is how much moves.
type Mode string

const (
	Full  Mode = "full"
	Lite  Mode = "lite"  // short, plain changes of line; the words still fill
	Still Mode = "still" // nothing between one state and the next
)

// Prefs are the listener's choices as kept, and the system's.
type Prefs struct {
	Style, Level string
	WholeLine    bool // 整行亮起
	Global       Mode // the app's own: 完整, 精简, 关闭
	// ReduceMotion is the system asking for less motion, unless the
	// listener has the app ignore it.
	ReduceMotion bool
}

// A Config is what Prefs come to. Prefs themselves are never changed by it.
type Config struct {
	Style     Style
	Level     Level
	Mode      Mode
	WholeLine bool
}

// Resolve settles the preferences: the system's reduced motion and the
// app's motion off come first, then the app's 精简 and the level off, which
// both leave the plain fill; 整行亮起 takes the words' effects away in any.
func Resolve(p Prefs) Config {
	c := Config{Style: ParseStyle(p.Style), Level: ParseLevel(p.Level), Mode: Full, WholeLine: p.WholeLine}
	switch {
	case p.ReduceMotion || p.Global == Still:
		c.Mode = Still
	case p.Global == Lite || c.Level == Off:
		c.Mode = Lite
	}
	return c
}

// amount is how far between a style's least and most its level is.
func (c Config) amount() float64 {
	if c.Mode != Full {
		return 0
	}
	switch c.Level {
	case Large:
		return 1
	case Medium:
		return 0.5
	}
	return 0
}

// change is how long, in ms, a change of line takes where the next leaves
// it the time, and how much later each line farther off sets out.
func (c Config) change() (length, step float64) {
	if c.Style == Classic || c.Mode == Still {
		return 0, 0
	}
	if c.Mode == Lite {
		return 160, 0
	}
	switch c.Style {
	case Afterglow:
		return 300, 0
	case LineWave:
		return 360, 12 + 16*c.amount()
	case Pair:
		return 360, 0
	case Focus:
		return 480, 0
	}
	return 240, 0
}

// Redirect is how much is left, elapsed after a jump in the media time, of
// how far off what showed was from where the contract puts it: 1 at once,
// then 0. It runs on the frame clock, as nothing in the media time tells of
// a jump. A jump during another starts it again from what shows.
func Redirect(c Config, elapsed time.Duration) float64 {
	length := 240.0
	switch {
	case c.Mode == Still || c.Style == Classic:
		return 0
	case c.Mode == Lite:
		length = 120
	}
	return 1 - smooth(ms(elapsed)/length)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func clamp01(x float64) float64 { return min(max(x, 0), 1) }

// smooth eases x from 0 to 1, still at both ends.
func smooth(x float64) float64 {
	x = clamp01(x)
	return x * x * (3 - 2*x)
}

// eased is how far on something is, after t of length: over at once with none.
func eased(t, length float64) float64 {
	if t >= length {
		return 1
	}
	return smooth(t / length)
}

func mix(a, b, t float64) float64 { return a + (b-a)*t }
