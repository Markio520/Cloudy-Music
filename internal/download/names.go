package download

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// nameBytes is what a file's name without its extension may take. File systems
// on Android and Linux stop at 255 bytes, a Chinese character being three. The
// rest is for what is put around the name later: " (12)" for a second copy and
// the ".pending-1735000000-" Android's media store adds while a file is written.
const nameBytes = 255 - 32

const nameRunes = 120

// room is how much of a name there is space for.
type room struct{ runes, bytes int }

func (r room) fits(s string) bool {
	return len(s) <= r.bytes && utf8.RuneCountInString(s) <= r.runes
}

func (r room) less(s string) room {
	return room{r.runes - utf8.RuneCountInString(s), r.bytes - len(s)}
}

// stemRoom is what a name with extension ext has before it.
func stemRoom(ext string) room {
	return room{nameRunes, nameBytes - max(len(ext), len("lrc")) - 1}
}

// cut keeps what of s fits, never part of a character that is written with
// several code points, as an emoji with a skin tone or a flag is.
func (r room) cut(s string) string {
	if r.fits(s) {
		return s
	}
	end := 0
	for end < len(s) {
		next := end + characterLen(s[end:])
		if !r.fits(s[:next]) {
			break
		}
		end = next
	}
	return strings.TrimRight(s[:end], " .")
}

// nameOf joins an artist and a title. When they are too long together the
// artists give way first, down to a quarter: the title tells songs apart.
func nameOf(artist, title string, r room) string {
	const sep = " - "
	if name := artist + sep + title; r.fits(name) {
		return name
	}
	left := r.less(sep).less(title)
	artist = room{max(left.runes, r.runes/4), max(left.bytes, r.bytes/4)}.cut(artist)
	return artist + sep + r.less(sep).less(artist).cut(title)
}

// characterLen is the length in bytes of the first character of s as a reader
// sees it: a letter and its marks, or an emoji and what modifies or joins it.
func characterLen(s string) int {
	first, n := utf8.DecodeRuneInString(s)
	if isRegional(first) {
		if r, size := utf8.DecodeRuneInString(s[n:]); isRegional(r) {
			n += size
		}
	}
	for n < len(s) {
		r, size := utf8.DecodeRuneInString(s[n:])
		const joiner = '\u200d'
		switch {
		case r == joiner:
			n += size
			if _, after := utf8.DecodeRuneInString(s[n:]); after > 0 {
				n += after
			}
		case unicode.Is(unicode.M, r), // marks and variation selectors
			r >= 0x1F3FB && r <= 0x1F3FF, // skin tones
			r >= 0xE0020 && r <= 0xE007F: // tags, as in the flag of Scotland
			n += size
		default:
			return n
		}
	}
	return n
}

func isRegional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }
