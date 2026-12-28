package app

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
)

// The lyric styles let a line go through a long break just when the three
// dots show (interludeAfterLine): the two keep one set of times.
func TestLyricMotionKeepsTheDotsTimes(t *testing.T) {
	sec := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	for _, lines := range [][]lyrics.Line{
		{{At: sec(4), End: sec(6), Text: "a"}, {At: sec(10), End: sec(11), Text: "b"}, {At: sec(15.1), End: sec(16), Text: "c"}},
		{{At: sec(3.9), End: sec(3), Text: "a"}, {At: sec(8), End: sec(20), Text: "b"}, {At: sec(12), End: sec(13), Text: "c"}, {At: sec(40), Text: "d"}},
	} {
		track := motion.Prepare(lines)
		c := motion.Config{Style: motion.Lift, Level: motion.Large, Mode: motion.Full}
		for pos := time.Duration(0); pos < sec(45); pos += 50 * time.Millisecond {
			next, from, to := interludeAfterLine(lines, lyrics.Index(lines, pos))
			dots := next >= 0 && pos >= from && pos < to
			f := track.At(c, pos)
			if f.Quiet != dots || dots && (f.Next != next || f.QuietFrom != from || f.QuietTo != to) {
				t.Fatalf("at %v: %+v, the dots show %v before line %d from %v to %v", pos, f, dots, next, from, to)
			}
		}
	}
}
