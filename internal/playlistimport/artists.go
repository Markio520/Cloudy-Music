package playlistimport

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// artistNamesWithSeparators 是名字里本来就带分隔符的歌手，拆分时整体保留。
// 长的在前，避免先认出短的一段。
var artistNamesWithSeparators = []string{
	"crosby, stills, nash & young", "crosby, stills & nash",
	"dimitri vegas & like mike", "emerson, lake & palmer",
	"blood, sweat & tears", "derek & the dominos", "earth, wind & fire",
	"peter, paul & mary", "angus & julia stone", "belle & sebastian",
	"simon & garfunkel", "kool & the gang", "tyler, the creator",
	"tyler,the creator", "mumford & sons", "above & beyond", "hall & oates",
	"m/a/r/r/s", "iron & wine", "ac/dc", "au/ra", "k/da", "w&w",
}

// lowerASCII 只改 ASCII 字母，字节位置与原文一一对应。
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func isASCIIWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

// protectedArtist 返回 low[i:] 开头那个受保护名字的长度，没有则为 0。
func protectedArtist(low string, i int) int {
	if i > 0 && isASCIIWord(low[i-1]) {
		return 0
	}
	for _, name := range artistNamesWithSeparators {
		if end := i + len(name); strings.HasPrefix(low[i:], name) && (end == len(low) || !isASCIIWord(low[end])) {
			return len(name)
		}
	}
	return 0
}

// SplitArtists 把一串歌手名拆成数组。顿号、分号、逗号总是分隔符；“/” 和 “&”
// 要两侧都有空格，或挨着中日韩文字才算（“周杰伦/费玉清” 拆，“AC/DC” 不拆）。
func SplitArtists(s string) []string {
	low := lowerASCII(s)
	var out []string
	from := 0
	add := func(to int) {
		if name := strings.TrimSpace(s[from:to]); name != "" {
			out = append(out, name)
		}
	}
	for i := 0; i < len(s); {
		if n := protectedArtist(low, i); n > 0 {
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if splitsArtists(r, s[:i], s[i+size:]) {
			add(i)
			from = i + size
		}
		i += size
	}
	add(len(s))
	return out
}

func splitsArtists(r rune, before, after string) bool {
	switch r {
	case '、', ';', '；', '，', ',':
		return true
	case '/', '&', '／', '＆':
	default:
		return false
	}
	prev, next := lastRune(before), firstRune(after)
	if unicode.IsSpace(prev) && unicode.IsSpace(next) {
		return true
	}
	return isCJK(lastRune(strings.TrimSpace(before))) || isCJK(firstRune(strings.TrimSpace(after)))
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// unknownArtists 是各处用来占位的「没有歌手」，匹配时当作没写。
var unknownArtists = []string{"未知歌手", "未知艺术家", "<unknown>", "unknownartist", "unknown"}

// artistKeys 是比较用的歌手名：归一、去重、排序，占位名不算。
func artistKeys(names []string) []string {
	var out []string
	for _, n := range names {
		if k := matchFold(n); k != "" && !slices.Contains(unknownArtists, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// artistCredit 说明两组歌手名的关系。
type artistCredit int

const (
	creditUnknown   artistCredit = iota // 至少一边没写歌手
	creditDifferent                     // 不是同一批人
	creditPartial                       // 一边只写了另一边的一部分人
	creditSame
)

// compareArtists 按拆开后的整名比较，不做包含判断（“IU” 不是 “Liu”）。
func compareArtists(a, b []string) artistCredit {
	ka, kb := artistKeys(a), artistKeys(b)
	if len(ka) == 0 || len(kb) == 0 {
		return creditUnknown
	}
	// 两边拆法不同（“AC” “DC” 与 “AC/DC”）时，连起来一样也算同一批人。
	if la := lettersOnly(a); slices.Equal(ka, kb) || la != "" && la == lettersOnly(b) {
		return creditSame
	}
	if len(ka) > len(kb) {
		ka, kb = kb, ka
	}
	for _, k := range ka {
		if !slices.Contains(kb, k) {
			return creditDifferent
		}
	}
	return creditPartial
}

func lettersOnly(names []string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, matchFold(strings.Join(names, "")))
}

func firstRune(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }
func lastRune(s string) rune  { r, _ := utf8.DecodeLastRuneInString(s); return r }
