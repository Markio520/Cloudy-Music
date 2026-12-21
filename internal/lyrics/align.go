package lyrics

import (
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Lines of the same song from two sources rarely keep the same times: one
// source's upload may open a second or three later than the other's, and
// NetEase's own word-timed lyrics can start a line two seconds before its
// line-timed ones. Pairing them by time alone, within a second and a half,
// lost most of a song's translations to an offset of that much, and put
// others under the wrong lines past it (#221). They are paired by their
// words instead, where the words are the same, and only the rest by time,
// moved by how far apart the sources run.

// textKey is a line's words as compared across sources: lower case, half
// width, without spaces or punctuation.
func textKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0xff01 && r <= 0xff5e { // full width ASCII
			r -= 0xfee0
		}
		r = unicode.ToLower(r)
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sameWordsReach is how far apart, once moved by the sources' offset, two
// lines of the same words may be and still be the same line: a chorus sung
// again is further.
const sameWordsReach = 5 * time.Second

// align pairs each line of from with a line of to, or -1: by their words
// where they are the same, then by time, moved by the offset between the
// two. A line of to is paired once at most. matched counts the lines
// paired by their words, of those of from with any.
func align(to, from []Line) (pair []int, matched, worded int) {
	pair = make([]int, len(from))
	for i := range pair {
		pair[i] = -1
	}
	toByKey := make(map[string][]int, len(to))
	sorted := true
	for j, l := range to {
		if j > 0 && to[j].At < to[j-1].At {
			sorted = false
		}
		if k := textKey(l.Text); k != "" {
			toByKey[k] = append(toByKey[k], j)
		}
	}
	fromKeys := make([]string, len(from))
	fromCount := make(map[string]int, len(from))
	for i, l := range from {
		fromKeys[i] = textKey(l.Text)
		fromCount[fromKeys[i]]++
	}
	// The offset, from the lines sung once in each.
	var gaps []time.Duration
	for i, k := range fromKeys {
		if k == "" || fromCount[k] != 1 {
			continue
		}
		if js := toByKey[k]; len(js) == 1 {
			gaps = append(gaps, to[js[0]].At-from[i].At)
		}
	}
	var offset time.Duration
	if len(gaps) > 0 {
		slices.Sort(gaps)
		offset = gaps[len(gaps)/2]
	}
	taken := make([]bool, len(to))
	for i, k := range fromKeys {
		if k == "" {
			continue
		}
		worded++
		target := from[i].At + offset
		best, bestGap := -1, sameWordsReach
		for _, j := range toByKey[k] {
			if taken[j] {
				continue
			}
			gap := to[j].At - target
			if gap < 0 {
				gap = -gap
			}
			if gap < bestGap {
				best, bestGap = j, gap
			}
		}
		if best >= 0 {
			pair[i], taken[best] = best, true
			matched++
		}
	}
	const timeReach = 1500 * time.Millisecond
	for i := range from {
		if pair[i] >= 0 {
			continue
		}
		target := from[i].At + offset
		lo, hi := 0, len(to)
		if sorted {
			lo = sort.Search(len(to), func(j int) bool { return to[j].At > target-timeReach })
			hi = sort.Search(len(to), func(j int) bool { return to[j].At >= target+timeReach })
		}
		best, bestGap := -1, timeReach
		for j := lo; j < hi; j++ {
			if taken[j] {
				continue
			}
			gap := to[j].At - target
			if gap < 0 {
				gap = -gap
			}
			if gap < bestGap {
				best, bestGap = j, gap
			}
		}
		if best >= 0 {
			pair[i], taken[best] = best, true
		}
	}
	return pair, matched, worded
}

// Agrees reports whether more, lyrics found elsewhere, are of the song
// from has the lyrics of: a third of from's lines at least are found in
// them. Ones that are not, of another song or another version, would show
// the wrong words and take NetEase's translations to the wrong lines.
// Without lines of from to go by, they are taken as they are.
func Agrees(more, from []Line) bool {
	_, matched, worded := align(more, from)
	return worded < 6 || matched*3 >= worded
}
