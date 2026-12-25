package playlistimport

import "strings"

// tableOptions 控制「二维表 → 预览」的细节（CSV 与 XLSX 共用）。
type tableOptions struct {
	rawSep       string // 拼 Raw 用的分隔符
	skipBlankRow bool   // 整行全空时直接跳过（表格文件里的空行）
	noHeaderWarn string // 没有可识别表头时的警告文案
	unquote      bool   // 去掉导出时为防表格公式加的单引号，见 QuoteCSVText
}

// tableToPreview 把已经读成二维表的行转成条目：首行若是可识别表头就按表头取列，
// 否则按位置「歌名, 歌手, 专辑, 时长」。
//
// 条目一条都不删：没有标题的行会由 annotate 记成 Missing。
func tableToPreview(p *Preview, rows [][]string, opt tableOptions) error {
	if len(rows) == 0 {
		return errEmptyInput
	}
	header := make(map[string]int)
	for i, f := range rows[0] {
		col, ok := csvColumns[normHeader(f)]
		if !ok || col == "ignore" {
			continue
		}
		if _, seen := header[col]; !seen {
			header[col] = i
		}
	}
	start := 1
	if len(header) == 0 {
		// 无表头：按位置。第一行也是数据。
		header["title"], header["artists"], header["album"], header["duration"] = 0, 1, 2, 3
		start = 0
		if opt.noHeaderWarn != "" {
			p.Warnings = append(p.Warnings, opt.noHeaderWarn)
		}
	}
	if _, ok := header["title"]; !ok {
		// 表头在，但没有歌名列。
		return errNoEntries
	}
	at := func(row []string, col string) string {
		i, ok := header[col]
		if !ok || i < 0 || i >= len(row) {
			return ""
		}
		v := strings.TrimSpace(row[i])
		if rest, ok := strings.CutPrefix(v, "'"); ok && opt.unquote && startsFormula(rest) {
			return strings.TrimSpace(rest)
		}
		return v
	}
	for n := start; n < len(rows); n++ {
		row := rows[n]
		if len(row) == 0 {
			continue
		}
		if len(row) == 1 && strings.TrimSpace(row[0]) == "" {
			continue
		}
		if opt.skipBlankRow && rowBlank(row) {
			continue
		}
		e := Entry{
			Pos:       len(p.Entries) + 1,
			Title:     at(row, "title"),
			Album:     at(row, "album"),
			SourceID:  at(row, "source"),
			SourceKey: at(row, "key"),
			Path:      at(row, "path"),
			Raw:       truncateRunes(strings.Join(row, opt.rawSep), 160),
		}
		if a := at(row, "artists"); a != "" {
			e.Artists = SplitArtists(a)
		}
		if d := at(row, "duration"); d != "" {
			e.DurationMS = parseDuration(d, false, false)
		} else if d := at(row, "duration_ms"); d != "" {
			e.DurationMS = parseDuration(d, true, false)
		} else if d := at(row, "duration_s"); d != "" {
			e.DurationMS = parseDuration(d, false, true)
		}
		if name := at(row, "playlist"); name != "" && p.Name == "" {
			p.Name = name
		}
		p.Entries = append(p.Entries, e)
	}
	return nil
}

// rowBlank 判断整行是不是全空。
func rowBlank(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// startsFormula 判断表格软件会不会把这格当公式。
func startsFormula(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && strings.IndexByte("=+-@", s[0]) >= 0
}

// QuoteCSVText 给会被表格当成公式的文字前面加一个单引号，导入 CSV 时去掉。
func QuoteCSVText(s string) string {
	if startsFormula(s) {
		return "'" + s
	}
	return s
}
