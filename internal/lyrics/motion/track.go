package motion

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

// A break in the singing long enough to tell of, as the desktop's three
// dots have it (interludeAfterLine): longer than breakLeast after a line's
// end, from breakAfter past it.
const (
	breakLeast = 4000.0
	breakAfter = 1000.0
)

// A word is when a word is sung, in ms: from until to, until starting the
// next at the latest. start and end are its own times, which its fill goes by.
type word struct {
	from, to, start, end float64
	after                int     // the next word that takes any time, or -1
	band                 float64 // the soft band as the word begins (bandAt)
	// The words that must move as one with it, and when they are sung.
	first, last int
	gFrom, gTo  float64
}

type line struct {
	at, end float64
	timed   bool
	words   []word
}

// A Track is a song's lyrics made ready to ask of. It depends on the lyrics
// alone, not on the style, and never changes: keep one for as long as the
// lyrics are the same.
type Track struct {
	plain bool
	lines []line
	// stops are the lines the reading goes to, in order: those with text,
	// the last of those starting at once, as lyrics.Index has it.
	stops []int
}

// Prepare makes lines, sorted by time as this package's parsers leave them,
// ready.
func Prepare(lines []lyrics.Line) *Track {
	t := &Track{plain: lyrics.IsPlain(lines), lines: make([]line, len(lines))}
	at := math.Inf(-1)
	var blanks []int
	for i, l := range lines {
		at = max(at, ms(l.At))
		t.lines[i] = line{at: at, end: max(ms(l.End), at), timed: l.Timed && len(l.Words) > 0, words: prepareWords(l.Words)}
		if strings.TrimSpace(l.Text) == "" {
			blanks = append(blanks, i)
			continue
		}
		if n := len(t.stops); n > 0 && t.lines[t.stops[n-1]].at == at {
			t.stops[n-1] = i
			continue
		}
		t.stops = append(t.stops, i)
	}
	// A line of no text ends the one before it.
	for _, b := range blanks {
		if k := t.stopAt(t.lines[b].at); k >= 0 && t.stops[k] < b {
			l := &t.lines[t.stops[k]]
			l.end = min(l.end, t.lines[b].at)
		}
	}
	return t
}

func prepareWords(ws []lyrics.Word) []word {
	out := make([]word, len(ws))
	from := math.Inf(-1)
	for i, w := range ws {
		from = max(from, ms(w.Start))
		out[i] = word{from: from, start: ms(w.Start), end: ms(lyrics.SungEnd(ws, i)), after: -1}
	}
	first, last := 0, -1
	for i := range out {
		w := &out[i]
		w.to = max(w.end, w.from)
		if i+1 < len(out) {
			w.to = min(w.to, out[i+1].from)
		}
		if w.to > w.from {
			if last >= 0 {
				out[last].after = i
				w.band = out[last].bandAt(w.from - out[last].from)
			}
			last = i
		}
		if i > 0 && !joined(ws[i-1].Text, ws[i].Text) {
			first = i
		}
		for j := first; j <= i; j++ {
			out[j].first, out[j].last, out[j].gFrom, out[j].gTo = first, i, out[first].from, w.to
		}
	}
	return out
}

// apart are the scripts whose characters stand on their own, or are written
// without spaces between words: they may move one by one.
var apart = []*unicode.RangeTable{
	unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo,
	unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar,
}

// joined reports whether b, sung after a, cannot move without it: the rest
// of a word, of joined-up writing, of a character or an emoji, or the
// punctuation after it.
func joined(a, b string) bool {
	x, _ := utf8.DecodeLastRuneInString(a)
	y, _ := utf8.DecodeRuneInString(b)
	if a == "" || b == "" {
		return false
	}
	const zwj = '\u200d'
	switch {
	case x == zwj || y == zwj || unicode.IsMark(y) || y >= 0x1f3fb && y <= 0x1f3ff:
		return true
	case unicode.IsSpace(x) || unicode.IsSpace(y):
		return false
	case strings.IndexFunc(strings.TrimSpace(b), func(r rune) bool { return !unicode.IsPunct(r) }) < 0:
		return true
	case unicode.In(x, apart...) || unicode.In(y, apart...):
		return false
	}
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }
	return (inWord(x) || x == '\'' || x == '’') && inWord(y)
}

// Group returns the first and the last word of line i that word w moves as
// one with: itself, mostly.
func (t *Track) Group(i, w int) (first, last int) {
	g := t.lines[i].words[w]
	return g.first, g.last
}

// stopAt is which of the stops the reading is at, -1 before the first.
func (t *Track) stopAt(pos float64) int {
	return sort.Search(len(t.stops), func(k int) bool { return t.lines[t.stops[k]].at > pos }) - 1
}

// quietAfter is the break after stop k, -1 for the intro.
func (t *Track) quietAfter(k int) (from, to float64, ok bool) {
	if t.plain || k+1 >= len(t.stops) {
		return 0, 0, false
	}
	to = t.lines[t.stops[k+1]].at
	if k < 0 {
		return 0, to, to >= breakLeast
	}
	end := t.lines[t.stops[k]].end
	return end + breakAfter, to, to-end > breakLeast
}

// A Reason is why words do not light one by one.
type Reason string

const (
	ByWord     Reason = ""            // they do
	Empty      Reason = "empty"       // no lyrics
	Plain      Reason = "plain"       // no times at all
	LineTiming Reason = "line-timing" // the line's time is known, its words' only guessed
	WholeLine  Reason = "whole-line"  // the listener chose 整行亮起
)

func (t *Track) reason(c Config, i int) Reason {
	switch {
	case i < 0:
		return Empty
	case t.plain:
		return Plain
	case c.WholeLine:
		return WholeLine
	case !t.lines[i].timed:
		return LineTiming
	}
	return ByWord
}

// A Frame is where the reading is.
type Frame struct {
	// Line is the line sung, or last sung; -1 before the first, and for
	// lyrics without times.
	Line int
	// Anchor is the line at the reading place: Line, or the first to come.
	// From is the one there before, which it travels from (LinePose.Lag).
	Anchor, From int
	Next         int // the line to come, or -1
	Reason       Reason
	// Quiet is whether a long break shows, from QuietFrom until QuietTo.
	Quiet              bool
	QuietFrom, QuietTo time.Duration
}

// At returns where the reading is at pos, the player's position with the
// listener's shift added, below 0 if it comes to that.
func (t *Track) At(c Config, pos time.Duration) Frame {
	f := Frame{Line: -1, Anchor: -1, From: -1, Next: -1}
	if len(t.stops) == 0 || t.plain {
		f.Reason = Empty
		if t.plain && len(t.stops) > 0 {
			f.Reason = Plain
		}
		return f
	}
	k := t.stopAt(ms(pos))
	if k >= 0 {
		f.Line = t.stops[k]
	}
	f.Anchor, f.From = t.stops[max(k, 0)], t.stops[max(k-1, 0)]
	if k+1 < len(t.stops) {
		f.Next = t.stops[k+1]
	}
	f.Reason = t.reason(c, f.Anchor)
	if from, to, ok := t.quietAfter(k); ok && ms(pos) >= from {
		f.Quiet, f.QuietFrom, f.QuietTo = true, dur(from), dur(to)
	}
	return f
}

func dur(ms float64) time.Duration { return time.Duration(math.Round(ms * float64(time.Millisecond))) }
