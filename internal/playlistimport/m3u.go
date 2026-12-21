package playlistimport

import (
	"strconv"
	"strings"
)

// ParseM3U8 解析 M3U/M3U8 文本（.m3u 与 .m3u8 同一实现）：`#EXTM3U`、
// `#PLAYLIST:歌单名`、`#EXTINF:时长,歌手 - 歌名` 与后面的地址行。
//
// 标题的拆分规则：#EXTINF 的标题按 M3U/ID3 的通用约定读作「歌手 - 歌名」
// （逗号后的文字是 “Artist - Title”），所以 `#EXTINF:-1,周杰伦 - 晴天` 得到
// 歌手=周杰伦、歌名=晴天；`#EXTINF:180,晴天 - 周杰伦` 这类“歌名在前”的写法
// 无法从语法上区分，一律按同一约定解析（不在这个包里猜）。分隔符取第一个
// ` - `/` – `/` — `；没有分隔符时整串就是歌名、歌手为空。
//
// 地址行只被当作文本记在 Raw 里——绝不读取、绝不请求。
func ParseM3U8(input string) (Preview, error) {
	s := normalizeNewlines(input)
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.TrimSpace(s) == "" {
		return Preview{Format: FormatM3U8}, errEmptyInput
	}
	p := Preview{Format: FormatM3U8}
	var pending *Entry
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "#PLAYLIST:"):
			if p.Name == "" {
				p.Name = strings.TrimSpace(line[len("#PLAYLIST:"):])
			}
			continue
		case strings.HasPrefix(upper, "#EXTINF:"):
			if pending != nil {
				// 连续出现 #EXTINF: 而中间无地址行时，保留前一条不丢弃。
				p.Entries = append(p.Entries, *pending)
				pending = nil
			}
			rest := line[len("#EXTINF:"):]
			head, title, hasComma := strings.Cut(rest, ",")
			if !hasComma {
				// 少数导出器写成 `#EXTINF:180 歌手 - 歌名`（没有逗号）。
				if i := strings.Index(rest, " "); i > 0 {
					if _, err := strconv.ParseFloat(rest[:i], 64); err == nil {
						head, title = rest[:i], rest[i+1:]
					}
				}
			}
			// 时长是 head 的第一个字段，其后可能是 tvg-* 属性。
			fields := strings.Fields(head)
			dur := ""
			if len(fields) > 0 {
				dur = fields[0]
			}
			e := &Entry{Title: strings.TrimSpace(title)}
			if n := parseDuration(dur, false, true); n > 0 {
				e.DurationMS = n
			}
			if e.Title != "" {
				var artist string
				artist, e.Title = splitExtinfTitle(e.Title)
				if artist != "" {
					e.Artists = SplitArtists(artist)
				}
			}
			pending = e
			continue
		case strings.HasPrefix(line, "#"):
			// 其他注释（#EXT-X-… 等）忽略。
			continue
		}
		// 非注释行：地址或路径（只存文本）。
		if pending != nil {
			pending.Raw = truncateRunes(line, 160)
			p.Entries = append(p.Entries, *pending)
			pending = nil
			continue
		}
		// 没有 #EXTINF 的地址行：算一条缺标题的条目。
		p.Entries = append(p.Entries, Entry{Raw: truncateRunes(line, 160)})
	}
	if pending != nil {
		// 结尾只有 #EXTINF 没有地址行：仍作为一条条目。
		p.Entries = append(p.Entries, *pending)
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}

// splitExtinfTitle 按常见的 `歌手 - 歌名` 约定拆开 EXTINF 的标题文字。
func splitExtinfTitle(s string) (artist, title string) {
	for _, sep := range []string{" - ", " – ", " — ", "－", " -"} {
		i := strings.Index(s, sep)
		if i <= 0 {
			continue
		}
		a := strings.TrimSpace(s[:i])
		t := strings.TrimSpace(s[i+len(sep):])
		if a == "" || t == "" {
			continue
		}
		return a, t
	}
	return "", strings.TrimSpace(s)
}

// ParseLinks 解析一条条链接的文本（不请求它们）。
func ParseLinks(input string) (Preview, error) {
	s := normalizeNewlines(input)
	p := Preview{Format: FormatLinks}
	p.Links = ExtractLinks(s)
	if len(p.Links) == 0 {
		return p, errNoEntries
	}
	return p, nil
}

// ParseShare 解析自由文本的分享文案：每行一条“歌名 - 歌手”，前面可有
// “1. ”编号；文案里出现的链接只记在 Links 里，绝不请求。
func ParseShare(input string) (Preview, error) {
	s := normalizeNewlines(input)
	p := Preview{Format: FormatShare}
	p.Links = ExtractLinks(s)
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(strings.TrimSpace(raw))
		if line == "" {
			continue
		}
		if len(ExtractLinks(line)) > 0 && strings.TrimSpace(stripLinks(line)) == "" {
			continue // 纯链接行不是曲目
		}
		text := strings.TrimSpace(stripLinks(line))
		text = strings.TrimSpace(trimNumberPrefix(text))
		if text == "" {
			continue
		}
		if isSharePreamble(text) {
			if n := shareName(text); n != "" && p.Name == "" {
				p.Name = n
			}
			continue
		}
		e := Entry{Raw: truncateRunes(line, 160)}
		title, artists := splitShareLine(text)
		e.Title, e.Artists = title, artists
		p.Entries = append(p.Entries, e)
	}
	if p.Name == "" {
		p.Name = shareName(preambleText(s))
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}

// splitShareLine 拆一行“歌名 - 歌手” / “《歌名》歌手” / “歌名\t歌手”。
func splitShareLine(s string) (string, []string) {
	if i := strings.Index(s, "《"); i >= 0 {
		if j := strings.Index(s[i+len("《"):], "》"); j >= 0 {
			title := strings.TrimSpace(s[i+len("《") : i+len("《")+j])
			rest := strings.TrimSpace(s[i+len("《")+j+len("》"):])
			rest = strings.TrimLeft(rest, " -—–")
			if rest != "" {
				return title, SplitArtists(rest)
			}
			return title, nil
		}
	}
	for _, sep := range []string{"\t", " - ", " – ", " — ", "－"} {
		if i := strings.Index(s, sep); i > 0 {
			return strings.TrimSpace(s[:i]), SplitArtists(strings.TrimSpace(s[i+len(sep):]))
		}
	}
	return strings.TrimSpace(s), nil
}

// trimNumberPrefix 去掉“1. ”“2、”“3)”这样的行首编号。
func trimNumberPrefix(s string) string {
	r := []rune(s)
	i := 0
	for i < len(r) && r[i] >= '0' && r[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(r) {
		return s
	}
	switch r[i] {
	case '.', '、', ')', '）', ':':
		return strings.TrimSpace(string(r[i+1:]))
	}
	return s
}

// isSharePreamble 判断一行是不是分享文案的引子（“分享歌单…”“歌单：…”）。
// 仅匹配结构化的分享引语前缀，避免误杀标题里恰好含“分享/歌单/playlist”的真实曲目行。
func isSharePreamble(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "share playlist") || strings.HasPrefix(low, "shared playlist") ||
		strings.HasPrefix(low, "playlist:") || strings.HasPrefix(low, "playlist：") ||
		strings.HasPrefix(low, "playlist name") {
		return true
	}
	for _, prefix := range []string{"歌单", "播放清单"} {
		if rest, ok := strings.CutPrefix(low, prefix); ok {
			if rest == "" {
				return true
			}
			for _, mark := range []string{":", "：", "名", "名称", "《", "「", "“", "\"", " "} {
				if strings.HasPrefix(rest, mark) {
					return true
				}
			}
		}
	}
	if strings.HasPrefix(low, "分享") || strings.HasPrefix(low, "我分享") || strings.HasPrefix(low, "给你分享") || strings.HasPrefix(low, "来自") {
		for _, kw := range []string{"歌单", "播放清单", "playlist", "创建的", "给你", ":", "："} {
			if strings.Contains(low, kw) {
				return true
			}
		}
	}
	return false
}

var shareNameReplacer = strings.NewReplacer("：", ":", "《", "", "》", "", "「", "", "」", "", "\"", "", "“", "", "”", "")

// shareName 从分享文案的引子里取歌单名。
func shareName(s string) string {
	t := shareNameReplacer.Replace(s)
	if i := strings.Index(t, ":"); i >= 0 {
		name := strings.TrimSpace(t[i+1:])
		if name != "" && len([]rune(name)) <= 80 {
			return name
		}
	}
	return ""
}

func preambleText(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}

// stripLinks 去掉文本里的链接（只留文本）。
func stripLinks(s string) string {
	out := s
	for _, l := range ExtractLinks(s) {
		out = strings.ReplaceAll(out, l.URL, " ")
	}
	return out
}
