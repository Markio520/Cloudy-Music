package playlistimport

import (
	"encoding/csv"
	"strconv"
	"strings"
)

// CSV 表头里的列名（已去掉空白、下划线和括号后比较）。中英文字段都认。
var csvColumns = map[string]string{
	"歌名": "title", "歌曲名": "title", "歌曲": "title", "曲名": "title", "标题": "title",
	"title": "title", "name": "title", "song": "title", "songname": "title", "曲目名称": "title",
	"歌手": "artists", "艺人": "artists", "演唱者": "artists", "艺术家": "artists",
	"artist": "artists", "artists": "artists", "singer": "artists", "singers": "artists",
	"专辑": "album", "专辑名": "album", "专辑名称": "album", "album": "album",
	"时长": "duration", "时长ms": "duration_ms", "时长秒": "duration_s",
	"duration": "duration", "durationms": "duration_ms", "durations": "duration_s",
	"时间": "duration", "长度": "duration", "time": "duration", "length": "duration",
	"平台": "source", "来源": "source", "source": "source", "platform": "source", "sourceid": "source",
	"曲目id": "key", "曲目键": "key", "key": "key", "trackid": "key", "songid": "key",
	"sourcekey": "key", "sourcekeyid": "key",
	"歌单名": "playlist", "歌单": "playlist", "playlist": "playlist", "playlistname": "playlist",
}

func normHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "\ufeff", "")
	repl := strings.NewReplacer(" ", "", "\t", "", "_", "", "-", "", "（", "", "）", "", "(", "", ")", "")
	return repl.Replace(s)
}

// ParseCSV 解析 CSV：首行是表头（中英文字段都认），也有 BOM、CRLF、带引号字段。
// 没有可认出的表头时按「歌名, 歌手, 专辑, 时长」的列位置解析并加一条警告。
func ParseCSV(input string) (Preview, error) {
	s := normalizeNewlines(input)
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.TrimSpace(s) == "" {
		return Preview{Format: FormatCSV}, errEmptyInput
	}
	r := csv.NewReader(strings.NewReader(s))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return Preview{Format: FormatCSV}, err
	}
	if len(rows) == 0 {
		return Preview{Format: FormatCSV}, errEmptyInput
	}
	p := Preview{Format: FormatCSV}
	header := make(map[string]int)
	for i, f := range rows[0] {
		if col, ok := csvColumns[normHeader(f)]; ok {
			if _, seen := header[col]; !seen {
				header[col] = i
			}
		}
	}
	start := 1
	if len(header) == 0 {
		// 无表头：按位置。第一行也是数据。
		header["title"], header["artists"], header["album"], header["duration"] = 0, 1, 2, 3
		start = 0
		p.Warnings = append(p.Warnings, "CSV 没有表头，按 歌名, 歌手, 专辑, 时长 的列序解析")
	}
	if _, ok := header["title"]; !ok {
		// 表头在，但没有歌名列。
		return p, errNoEntries
	}
	at := func(row []string, col string) string {
		i, ok := header[col]
		if !ok || i < 0 || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	for n := start; n < len(rows); n++ {
		row := rows[n]
		if len(row) == 1 && strings.TrimSpace(row[0]) == "" {
			continue
		}
		e := Entry{
			Pos:       len(p.Entries) + 1,
			Title:     at(row, "title"),
			Album:     at(row, "album"),
			SourceID:  at(row, "source"),
			SourceKey: at(row, "key"),
			Raw:       truncateRunes(strings.Join(row, ","), 160),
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
	annotate(&p)
	return p, nil
}

// parseDuration 解析时长：mm:ss / h:mm:ss，带 ms/毫秒 后缀，带 s/秒 后缀，
// 或裸数字（>=10000 当毫秒，否则当秒）。
func parseDuration(s string, forceMS, forceS bool) int64 {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) > 3 {
			return 0
		}
		var total float64
		for _, part := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return 0
			}
			total = total*60 + v
		}
		return int64(total * 1000)
	}
	unit := ""
	switch {
	case strings.HasSuffix(s, "ms"):
		s, unit = strings.TrimSuffix(s, "ms"), "ms"
	case strings.HasSuffix(s, "毫秒"):
		s, unit = strings.TrimSuffix(s, "毫秒"), "ms"
	case strings.HasSuffix(s, "秒"):
		s, unit = strings.TrimSuffix(s, "秒"), "s"
	case strings.HasSuffix(s, "s"):
		s, unit = strings.TrimSuffix(s, "s"), "s"
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 {
		return 0
	}
	switch {
	case unit == "ms" || forceMS:
		return int64(v)
	case unit == "s" || forceS:
		return int64(v * 1000)
	case v >= 10000:
		return int64(v) // 裸数字大：毫秒
	default:
		return int64(v * 1000) // 裸数字小：秒
	}
}

// looksLikeCSV 判断首行是不是 CSV 表头（含已知列名，且有分隔符）。
func looksLikeCSV(s string) bool {
	line := strings.SplitN(strings.TrimSpace(s), "\n", 2)[0]
	if !strings.ContainsAny(line, ",\t") {
		return false
	}
	r := csv.NewReader(strings.NewReader(line))
	r.FieldsPerRecord = -1
	fields, err := r.Read()
	if err != nil {
		fields = strings.Split(strings.ReplaceAll(line, "\t", ","), ",")
	}
	for _, f := range fields {
		if _, ok := csvColumns[normHeader(f)]; ok {
			return true
		}
	}
	return false
}

// annotate 给解析结果算重复项和缺项。条目本身一条都不删。
func annotate(p *Preview) {
	first := map[string]int{} // 键 -> 首次出现的位置
	group := map[string]int{} // 键 -> p.Duplicates 的下标
	for i := range p.Entries {
		e := &p.Entries[i]
		e.Pos = i + 1
		if strings.TrimSpace(e.Title) == "" {
			p.Missing = append(p.Missing, Missing{Pos: e.Pos, Reason: "无标题", Raw: e.Raw})
			continue
		}
		key := Fold(e.Title) + "\x00" + strings.Join(foldAll(e.Artists), "\x00")
		pos, ok := first[key]
		if !ok {
			first[key] = e.Pos
			continue
		}
		j, ok := group[key]
		if !ok {
			group[key] = len(p.Duplicates)
			p.Duplicates = append(p.Duplicates, Duplicate{
				Title: e.Title, Artists: e.Artists,
				Positions: []int{pos, e.Pos}, Count: 1,
			})
			continue
		}
		d := &p.Duplicates[j]
		d.Positions = append(d.Positions, e.Pos)
		d.Count = len(d.Positions) - 1
	}
}

func foldAll(ns []string) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = Fold(n)
	}
	return out
}
