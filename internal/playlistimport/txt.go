package playlistimport

import (
	"regexp"
	"strings"
	"unicode"
)

var txtCountLineRe = regexp.MustCompile(`^共\s*\d+\s*首`)

// isTXTHeaderLine 判断一行是不是导出文本里的“标题行”（歌曲列表 / 共 N 首 等）。
// 这种行不是曲目：跳过并记 Warning。
func isTXTHeaderLine(s string) bool {
	l := strings.TrimSpace(s)
	if l == "" {
		return false
	}
	low := strings.ToLower(l)
	for _, kw := range []string{
		"歌曲列表", "曲目列表", "歌单列表", "歌单名称", "歌单名", "播放列表",
		"音乐列表", "歌曲清单", "曲目清单", "playlist name", "track list", "tracklist",
	} {
		if strings.HasPrefix(low, kw) {
			return true
		}
	}
	return txtCountLineRe.MatchString(l)
}

// collapseSpaces 折叠行内多余空白（空格/制表符都变成一个空格）。
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// txtHasSeparator 看一行里有没有「歌名 - 歌手」这类分隔符。
func txtHasSeparator(s string) bool {
	if strings.Contains(s, "\t") {
		return true
	}
	n := strings.ToLower(collapseSpaces(s))
	if strings.Contains(n, " by ") {
		return true
	}
	for _, sep := range []string{" - ", " – ", " — "} {
		if strings.Contains(n, sep) {
			return true
		}
	}
	return false
}

// looksLikeTXT 判断一段纯文本是不是导出歌单 TXT：每行「歌名 - 歌手」之类。
// 带编号的旧式分享文案（“1. 歌名 - 歌手”）仍按 FormatShare 处理，保持兼容。
func looksLikeTXT(s string) bool {
	lines := nonEmptyLines(s)
	if len(lines) == 0 {
		return false
	}
	// 带链接或分享引子的文本仍归分享文本（旧行为），不当 TXT。
	if len(ExtractLinks(s)) > 0 {
		return false
	}
	sawHeader, hasSep, numbered := false, false, false
	for _, raw := range lines {
		l := strings.TrimSpace(raw)
		if l == "" {
			continue
		}
		if isTXTHeaderLine(l) {
			sawHeader = true
			continue
		}
		if isSharePreamble(l) {
			return false
		}
		if t := trimTXTNumberPrefix(l); t != l {
			numbered = true
			l = t
		}
		if txtHasSeparator(l) {
			hasSep = true
		}
	}
	if sawHeader && hasSep {
		return true
	}
	return hasSep && !numbered
}

// trimTXTNumberPrefix 去掉行首编号：`1.`、`1、`、`1)`、`01 ` 等。
// 空格形式的编号只在剩余文本还有分隔符时才认（避免把“1984 年”当成编号）。
func trimTXTNumberPrefix(s string) string {
	r := []rune(s)
	i := 0
	for i < len(r) && r[i] >= '0' && r[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(r) {
		return s
	}
	switch r[i] {
	case '.', '、', ')', '）', ':', '：', '．':
		return strings.TrimSpace(string(r[i+1:]))
	}
	if unicode.IsSpace(r[i]) {
		rest := strings.TrimSpace(string(r[i+1:]))
		if txtHasSeparator(rest) {
			return rest
		}
	}
	return s
}

// splitTXTLine 拆一行 TXT：歌名在前，歌手在后。
// 支持 `歌名 - 歌手`、`歌名 – 歌手`、`歌名 — 歌手`、`歌名\t歌手`、`歌名 by 歌手`。
// 不做“歌手 - 歌名”的猜测（那是 M3U 的约定，TXT 导出用歌名在前的常见写法）。
func splitTXTLine(line string) (string, []string) {
	if i := strings.Index(line, "\t"); i > 0 {
		title := collapseSpaces(line[:i])
		rest := collapseSpaces(line[i+1:])
		if rest == "" {
			return title, nil
		}
		return title, SplitArtists(rest)
	}
	norm := collapseSpaces(line)
	low := strings.ToLower(norm)
	if i := strings.Index(low, " by "); i > 0 {
		title := strings.TrimSpace(norm[:i])
		rest := strings.TrimSpace(norm[i+len(" by "):])
		if rest == "" {
			return title, nil
		}
		return title, SplitArtists(rest)
	}
	for _, sep := range []string{" - ", " – ", " — "} {
		if i := strings.Index(norm, sep); i > 0 {
			title := strings.TrimSpace(norm[:i])
			rest := strings.TrimSpace(norm[i+len(sep):])
			if rest == "" {
				return title, nil
			}
			return title, SplitArtists(rest)
		}
	}
	return norm, nil
}

// ParseTXT 解析从其他音乐平台导出的 TXT 歌单：逐行「歌名 - 歌手」，
// 可选行首编号；明显的标题行（“歌曲列表”“共 N 首”）跳过并记 Warning；
// 空行忽略；行内多余空白折叠；无歌手时 Artists 为空；保留原序与重复。
func ParseTXT(input string) (Preview, error) {
	s := normalizeNewlines(input)
	s = strings.TrimPrefix(s, "\ufeff")
	p := Preview{Format: FormatTXT}
	if strings.TrimSpace(s) == "" {
		return p, errEmptyInput
	}
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if isTXTHeaderLine(line) {
			p.Warnings = append(p.Warnings, "跳过标题行: "+truncateRunes(line, 60))
			continue
		}
		text := trimTXTNumberPrefix(line)
		if strings.TrimSpace(text) == "" {
			continue
		}
		title, artists := splitTXTLine(text)
		e := Entry{Title: title, Artists: artists, Raw: truncateRunes(line, 160)}
		p.Entries = append(p.Entries, e)
	}
	if len(p.Entries) == 0 {
		return p, errNoEntries
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}
