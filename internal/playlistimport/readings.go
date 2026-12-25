package playlistimport

import "strings"

// maxReadings 限制一行文字的其他读法数量，避免一行连字符很多时翻倍。
const maxReadings = 8

var spacedDashes = []string{" - ", " – ", " — ", "－"}

// alternateReadings 列出 text 除 title/artists 之外的读法：两种先后顺序、
// 没有空格的连字符、“ by ”，以及整行都是歌名。没有任何分隔符时返回 nil。
func alternateReadings(text, title string, artists []string) []Reading {
	text = strings.TrimSpace(text)
	var out []Reading
	add := func(t, a string) {
		r := Reading{Title: collapseSpaces(t), Artists: SplitArtists(a)}
		if r.Title == "" || len(out) >= maxReadings || sameReading(r, Reading{Title: title, Artists: artists}) {
			return
		}
		for _, have := range out {
			if sameReading(r, have) {
				return
			}
		}
		out = append(out, r)
	}
	both := func(i, size int) {
		left, right := strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+size:])
		if left != "" && right != "" {
			add(left, right)
			add(right, left)
		}
	}
	found := false
	at := func(i, size int) {
		if i > 0 {
			found = true
			both(i, size)
		}
	}
	at(strings.Index(text, "\t"), 1)
	for _, sep := range spacedDashes {
		at(strings.Index(text, sep), len(sep))
		at(strings.LastIndex(text, sep), len(sep))
	}
	if !found {
		if i := strings.Index(lowerASCII(text), " by "); i > 0 {
			found = true
			add(text[:i], text[i+len(" by "):])
		}
	}
	if !found {
		for i, r := range text {
			if r == '-' || r == '–' || r == '—' {
				at(i, len(string(r)))
			}
		}
	}
	if found {
		add(text, "")
	}
	return out
}

func sameReading(a, b Reading) bool {
	return a.Title == b.Title && equalStrings(a.Artists, b.Artists)
}

// readTextLine 把一行「歌名 - 歌手」读成条目，并附上其他读法。
func readTextLine(text string) Entry {
	e := Entry{}
	e.Title, e.Artists = splitTXTLine(text)
	e.Alternates = alternateReadings(text, e.Title, e.Artists)
	return e
}
