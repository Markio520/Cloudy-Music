package playlistimport

import (
	"encoding/csv"
	"strconv"
	"strings"
)

// CSV 表头里的列名（已去掉空白、下划线和括号后比较）。中英文字段都认。
var csvColumns = map[string]string{
	"歌名": "title", "歌曲名": "title", "歌曲": "title", "曲名": "title", "标题": "title",
	"歌曲名称": "title", "音乐名": "title", "音乐标题": "title", "曲目": "title",
	"title": "title", "name": "title", "song": "title", "songname": "title", "曲目名称": "title",
	"trackname": "title", "tracktitle": "title", "songtitle": "title",

	"歌手": "artists", "艺人": "artists", "演唱者": "artists", "艺术家": "artists",
	"歌手名": "artists", "歌手名称": "artists", "表演者": "artists",
	"artist": "artists", "artists": "artists", "singer": "artists", "singers": "artists",
	"artistname": "artists", "artistnames": "artists", "artistnamelist": "artists",

	"专辑": "album", "专辑名": "album", "专辑名称": "album", "album": "album",
	"albumname": "album", "albumtitle": "album",

	"时长": "duration", "时长ms": "duration_ms", "时长秒": "duration_s",
	"歌曲时长": "duration", "时长毫秒": "duration_ms",
	"duration": "duration", "durationms": "duration_ms", "durations": "duration_s",
	"durationinmillis": "duration_ms", "durationinmilliseconds": "duration_ms",
	"时间": "duration", "长度": "duration", "time": "duration", "length": "duration",

	"平台": "source", "来源": "source", "source": "source", "platform": "source", "sourceid": "source",

	"曲目id": "key", "曲目键": "key", "key": "key", "trackid": "key", "songid": "key",
	"sourcekey": "key", "sourcekeyid": "key", "trackuri": "key", "uri": "key", "id": "key",

	"歌单名": "playlist", "歌单": "playlist", "歌单名称": "playlist",
	"playlist": "playlist", "playlistname": "playlist",

	"路径": "path", "文件": "path", "path": "path", "file": "path", "filename": "path",

	// 明确忽略的列：序号、曲序、封面、试听地址等——它们不参与解析，也不当表头用。
	"序号": "ignore", "曲序": "ignore", "顺序": "ignore", "编号": "ignore", "排名": "ignore",
	"#": "ignore", "no": "ignore", "index": "ignore", "tracknumber": "ignore",
	"trackno": "ignore", "track": "ignore", "position": "ignore", "pos": "ignore",
	"封面": "ignore", "专辑封面": "ignore", "cover": "ignore", "coverurl": "ignore",
	"链接": "ignore", "歌曲链接": "ignore", "url": "ignore", "trackurl": "ignore",
	"试听地址": "ignore", "地址": "ignore", "音频": "ignore",
}

var normHeaderReplacer = strings.NewReplacer(
	"\ufeff", "",
	" ", "",
	"\t", "",
	"_", "",
	"-", "",
	"（", "",
	"）", "",
	"(", "",
	")", "",
)

func normHeader(s string) string {
	return normHeaderReplacer.Replace(strings.ToLower(strings.TrimSpace(s)))
}

// isFiniteNonNeg reports whether v is a finite, non-negative IEEE-754 float64
// without importing math (which is outside the pure-parse whitelist).
func isFiniteNonNeg(v float64) bool {
	return v >= 0 && v-v == 0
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
	if err := tableToPreview(&p, rows, tableOptions{
		rawSep:       ",",
		skipBlankRow: false,
		unquote:      true,
		noHeaderWarn: "CSV 没有表头，按 歌名, 歌手, 专辑, 时长 的列序解析",
	}); err != nil {
		return p, err
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}

// parseDuration 解析时长：mm:ss / h:mm:ss，带 ms/毫秒 后缀，带 s/秒 后缀，
// 或裸数字（>=10000 当毫秒，否则当秒）。拦截 NaN/Inf/负数与溢出，并四舍五入到毫秒。
func parseDuration(s string, forceMS, forceS bool) int64 {
	const maxDurationMS = 1e15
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
			if err != nil || !isFiniteNonNeg(v) {
				return 0
			}
			total = total*60 + v
		}
		ms := total * 1000
		if !isFiniteNonNeg(ms) || ms > maxDurationMS {
			return 0
		}
		return int64(ms + 0.5)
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
	if err != nil || !isFiniteNonNeg(v) {
		return 0
	}
	var ms float64
	switch {
	case unit == "ms" || forceMS:
		ms = v
	case unit == "s" || forceS:
		ms = v * 1000
	case v >= 10000:
		ms = v // 裸数字大：毫秒
	default:
		ms = v * 1000 // 裸数字小：秒
	}
	if !isFiniteNonNeg(ms) || ms > maxDurationMS {
		return 0
	}
	return int64(ms + 0.5)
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
		key := Fold(e.Title) + "\x00" + strings.Join(FoldSet(e.Artists), "\x00")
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
