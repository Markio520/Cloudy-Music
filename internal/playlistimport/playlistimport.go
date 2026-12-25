// Package playlistimport 把用户提供的歌单文件/文本（CSV、XLSX、JSON、TXT、
// M3U/M3U8、分享文本、链接文本）解析成一份可预览的导入结果。
//
// 这个包是纯的：它不读文件、不发网络请求、不执行任何命令。所有输入都只是
// 数据——里面的路径、URL 或 shell 片段都按原样当作文本处理。
package playlistimport

import (
	"errors"
	"strings"
	"unicode"

	"github.com/Markio520/Cloudy-Music/internal/hanzi"
)

// Format 是输入文本的形式。
type Format string

const (
	FormatCSV   Format = "csv"
	FormatXLSX  Format = "xlsx"
	FormatJSON  Format = "json"
	FormatTXT   Format = "txt"
	FormatM3U8  Format = "m3u8"
	FormatShare Format = "share"
	FormatLinks Format = "links"
)

// Entry 是一条原始曲目。Pos 从 1 开始，按输入中的原序排列。
type Entry struct {
	Pos        int      `json:"pos"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists,omitempty"`
	Album      string   `json:"album,omitempty"`
	DurationMS int64    `json:"durationMs,omitempty"`
	SourceID   string   `json:"sourceId,omitempty"`  // 平台名（可空）
	SourceKey  string   `json:"sourceKey,omitempty"` // 原平台曲目 id（可空）
	Raw        string   `json:"raw,omitempty"`       // 原文截断
	// Path 是文件里写的地址或相对路径原文，只用来和本地歌曲的文件名比对，
	// 绝不读取、绝不请求。
	Path string `json:"path,omitempty"`
	// Alternates 是同一行文字的其他读法（歌手在前、整行都是歌名等）。
	// 解析时不猜，匹配曲库时逐个打分，见 MatchLibrary。
	Alternates []Reading `json:"alternates,omitempty"`
}

// Reading 是一行文字的一种「歌名 + 歌手」读法。
type Reading struct {
	Title   string   `json:"title"`
	Artists []string `json:"artists,omitempty"`
}

// Duplicate 是一组相同的原始条目（按原序位置报告，条目本身不删）。
type Duplicate struct {
	Title     string   `json:"title"`
	Artists   []string `json:"artists,omitempty"`
	Positions []int    `json:"positions"` // 全部出现的位置，原序 1 起
	Count     int      `json:"count"`     // 多出来的出现次数 = len(Positions)-1
}

// Missing 是没有标题的条目（仍占据它的原序位置）。
type Missing struct {
	Pos    int    `json:"pos"`
	Reason string `json:"reason"`
	Raw    string `json:"raw,omitempty"`
}

// Link 是一条从文本里认出的链接。这里只做识别，绝不请求它。
type Link struct {
	URL      string `json:"url"`
	Platform string `json:"platform,omitempty"`
	Kind     string `json:"kind,omitempty"`
	ID       string `json:"id,omitempty"`
}

// Preview 是导入前的预览，确认之前不会写库。
type Preview struct {
	Name       string      `json:"name"`
	Format     Format      `json:"format"`
	Entries    []Entry     `json:"entries"`
	Duplicates []Duplicate `json:"duplicates,omitempty"`
	Missing    []Missing   `json:"missing,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
	Links      []Link      `json:"links,omitempty"`
	// Platform is the platform a link preview came from (netease, qq, ...).
	Platform string `json:"platform,omitempty"`
	// Total 是来源声明的总曲数（只有桥接读取才知道，未知为 0）。
	Total int `json:"total,omitempty"`
	// Partial 说明来源只返回了一部分曲目（此时 LimitNote 写明实取数与限制）。
	Partial   bool   `json:"partial,omitempty"`
	LimitNote string `json:"limitNote,omitempty"`
}

// Count 是解析出的曲目条数（含缺标题的行）。
func (p Preview) Count() int { return len(p.Entries) }

// DuplicateCount 是多出来的重复出现次数。
func (p Preview) DuplicateCount() int {
	n := 0
	for _, d := range p.Duplicates {
		n += d.Count
	}
	return n
}

// MissingCount 是没有标题的条目数。
func (p Preview) MissingCount() int { return len(p.Missing) }

// Parse 按内容判断格式，解析成预览。
func Parse(input string) (Preview, error) {
	switch Detect(input) {
	case FormatM3U8:
		return ParseM3U8(input)
	case FormatJSON:
		return ParseJSON(input)
	case FormatTXT:
		return ParseTXT(input)
	case FormatLinks:
		return ParseLinks(input)
	case FormatCSV:
		return ParseCSV(input)
	default:
		return ParseShare(input)
	}
}

// ParseWithName 同 Parse；预览没有名字时用 name（例如所选文件名）。
func ParseWithName(input, name string) (Preview, error) {
	p, err := Parse(input)
	if err == nil && strings.TrimSpace(p.Name) == "" {
		p.Name = strings.TrimSpace(name)
	}
	return p, err
}

// Detect 按内容判断格式：M3U8 → JSON → 纯链接 → CSV → TXT → 分享文本。
func Detect(input string) Format {
	s := strings.TrimSpace(normalizeNewlines(input))
	if s == "" {
		return FormatCSV
	}
	if s[0] == '{' || s[0] == '[' {
		return FormatJSON
	}
	head := s
	if len(head) > 4096 {
		head = head[:4096]
	}
	if hasPrefixFold(head, "#EXTM3U") || hasPrefixFold(head, "#EXTINF") || containsLinePrefixFold(head, "#EXTINF") {
		return FormatM3U8
	}
	lines := nonEmptyLines(s)
	if len(lines) > 0 {
		allLinks := true
		for _, line := range lines {
			if len(ExtractLinks(line)) == 0 {
				allLinks = false
				break
			}
		}
		if allLinks {
			return FormatLinks
		}
	}
	if looksLikeCSV(s) {
		return FormatCSV
	}
	if looksLikeTXT(s) {
		return FormatTXT
	}
	return FormatShare
}

func containsLinePrefixFold(s, prefix string) bool {
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			return false
		}
		s = s[i+1:]
		if hasPrefixFold(s, prefix) {
			return true
		}
	}
	return false
}

func normalizeNewlines(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// truncateRunes 把原文截断到 n 个 rune。
func truncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// narrow 把全角字母、数字和标点变成半角。
func narrow(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			return r - 0xfee0
		}
		return r
	}, s)
}

// matchFold 是匹配用的归一化：Fold 之外繁体、简体也当作一样。
func matchFold(s string) string { return hanzi.Simplify(Fold(s)) }

// Fold 归一化比较用的文本：NFKC（在全角/半角归一里手写）、小写、去掉空白。
func Fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\u3000' || unicode.IsSpace(r):
			continue
		case r >= '！' && r <= '～':
			r -= 0xfee0
		case r == '　':
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

var errEmptyInput = errors.New("空输入")
var errNoEntries = errors.New("没有可导入的曲目")
