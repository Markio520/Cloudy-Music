package playlistimport

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// JSON 里歌单名的候选字段（已按 normHeader 预归一：小写、去掉空格/下划线/括号）。
var jsonNameKeys = []string{
	"name", "title", "playlistname", "listname",
	"歌单名", "歌单名称", "名称", "标题",
}

// JSON 里曲目数组的候选字段，按优先级排列。
var jsonTrackKeys = []string{
	"tracks", "songs", "items", "list", "entries", "tracklist", "songlist",
	"tracklistitems", "songitems", "trackslist", "musiclist", "曲目", "歌曲",
	"歌曲列表", "曲目列表", "列表",
	"data", "playlist", "result", "body", "response",
}

// 每项曲目的字段别名。键都经过 normHeader 归一。
var (
	jsonTitleKeys = []string{
		"title", "name", "songname", "song", "trackname", "track", "songtitle", "tracktitle",
		"歌曲名", "歌曲名称", "歌名", "曲名", "曲目名称", "标题", "音乐标题", "音乐名",
	}
	jsonArtistKeys = []string{
		"artists", "artist", "ar", "singer", "singers", "artistname", "artistnames",
		"歌手", "歌手名", "歌手名称", "艺人", "演唱者", "艺术家", "表演者",
	}
	jsonAlbumKeys = []string{
		"album", "al", "albumname", "albumtitle", "专辑", "专辑名", "专辑名称",
	}
	jsonSourceKeys = []string{
		"source", "sourceid", "platform", "vendor", "service", "平台", "来源",
	}
	jsonKeyKeys = []string{
		"sourcekey", "trackid", "songid", "id", "key", "songmid", "mid", "trackuri", "uri",
	}
)

// jsonDurAlias 是时长字段别名；forceMS 表示这个字段的单位明确是毫秒。
type jsonDurAlias struct {
	key     string
	forceMS bool
}

var jsonDurationKeys = []jsonDurAlias{
	{"durationms", true}, {"durationinmillis", true}, {"durationinmilliseconds", true},
	{"trackduration", true}, {"dt", true}, {"milliseconds", true},
	{"duration", false}, {"interval", false}, {"length", false}, {"time", false},
	{"时长", false}, {"歌曲时长", false},
}

// ParseJSON 解析从其他平台导出的 JSON 歌单。支持顶层数组、
// `{"name":..,"tracks":[..]}` 与 `{"playlist":{"name":..,"tracks":[..]}}` 等常见形状。
func ParseJSON(input string) (Preview, error) {
	s := strings.TrimPrefix(normalizeNewlines(input), "\ufeff")
	p := Preview{Format: FormatJSON}
	if strings.TrimSpace(s) == "" {
		return p, errEmptyInput
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return p, err
	}
	if m, ok := root.(map[string]any); ok && m["format"] == ExportFormatName {
		return parseOwnJSON(s)
	}
	name, items := jsonFindTracks(root, 0)
	if items == nil {
		return p, errNoEntries
	}
	p.Name = strings.TrimSpace(name)
	skipped := 0
	for _, item := range items {
		e, ok := entryFromJSONItem(item)
		if !ok {
			skipped++
			continue
		}
		p.Entries = append(p.Entries, e)
	}
	if skipped > 0 {
		p.Warnings = append(p.Warnings, "JSON 里有 "+itoa(skipped)+" 项不是曲目对象，已跳过")
	}
	if len(p.Entries) == 0 {
		return p, errNoEntries
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}

// ExportFormatName 是本应用导出的 JSON 歌单里 format 的值。
const ExportFormatName = "cloudy-playlist"

// ExportVersion 是本应用导出的 JSON 歌单版本。
const ExportVersion = 1

// ExportDocument 是本应用导出的 JSON 歌单。导入时逐字段还原，不走别名猜测。
type ExportDocument struct {
	Format  string        `json:"format"`
	Version int           `json:"version"`
	Name    string        `json:"name"`
	Tracks  []ExportTrack `json:"tracks"`
}

// ExportTrack 是导出歌单里的一首歌。Path 是可带走的相对路径，可空。
type ExportTrack struct {
	Title      string   `json:"title"`
	Artists    []string `json:"artists,omitempty"`
	Album      string   `json:"album,omitempty"`
	DurationMS int64    `json:"durationMs,omitempty"`
	SourceID   string   `json:"sourceId,omitempty"`
	SourceKey  string   `json:"sourceKey,omitempty"`
	Path       string   `json:"path,omitempty"`
}

func parseOwnJSON(s string) (Preview, error) {
	p := Preview{Format: FormatJSON}
	var doc ExportDocument
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		return p, err
	}
	if doc.Version > ExportVersion {
		return p, errors.New("这份歌单由更新的版本导出，请先升级")
	}
	p.Name = strings.TrimSpace(doc.Name)
	for _, t := range doc.Tracks {
		e := Entry{
			Title: strings.TrimSpace(t.Title), Artists: t.Artists, Album: strings.TrimSpace(t.Album),
			DurationMS: max(t.DurationMS, 0), SourceID: t.SourceID, SourceKey: t.SourceKey, Path: t.Path,
		}
		if raw, err := json.Marshal(t); err == nil {
			e.Raw = truncateRunes(string(raw), 160)
		}
		p.Entries = append(p.Entries, e)
	}
	if len(p.Entries) == 0 {
		return p, errNoEntries
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}

// jsonFindTracks 在任意 JSON 形状里找到曲目数组和歌单名。
func jsonFindTracks(v any, depth int) (string, []any) {
	if depth > 4 {
		return "", nil
	}
	switch t := v.(type) {
	case []any:
		return "", t
	case map[string]any:
		norm := jsonNormMap(t)
		name := ""
		for _, k := range jsonNameKeys {
			if s := jsonScalar(norm[k]); s != "" {
				name = s
				break
			}
		}
		for _, k := range jsonTrackKeys {
			child, ok := norm[k]
			if !ok {
				continue
			}
			if arr, ok := child.([]any); ok {
				return name, arr
			}
			if m, ok := child.(map[string]any); ok {
				n2, arr := jsonFindTracks(m, depth+1)
				if arr != nil {
					if name == "" {
						name = n2
					}
					return name, arr
				}
			}
		}
		// 兜底：认不出的导出格式，取第一个元素是对象的数组字段（键名排序保证确定性）。
		keys := make([]string, 0, len(norm))
		for k := range norm {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			arr, ok := norm[k].([]any)
			if !ok || len(arr) == 0 {
				continue
			}
			if _, ok := arr[0].(map[string]any); ok {
				return name, arr
			}
		}
	}
	return "", nil
}

// jsonNormMap 把一层的键归一，方便按别名取值。按原键排序，保证重复归一时结果确定。
func jsonNormMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		nk := normHeader(k)
		if _, seen := out[nk]; !seen {
			out[nk] = m[k]
		}
	}
	return out
}

// entryFromJSONItem 把一项曲目转成 Entry。
func entryFromJSONItem(item any) (Entry, bool) {
	switch t := item.(type) {
	case string:
		// 纯字符串数组：按 TXT 的「歌名 - 歌手」约定拆。
		text := collapseSpaces(t)
		if text == "" {
			return Entry{}, false
		}
		e := readTextLine(text)
		e.Raw = truncateRunes(text, 160)
		return e, true
	case map[string]any:
		norm := jsonNormMap(t)
		// Spotify API 的 saved-tracks 项是 {"added_at":..., "track": {...}} 包一层。
		if sub, ok := norm["track"].(map[string]any); ok {
			hasTitle := false
			for _, k := range jsonTitleKeys {
				if jsonScalar(norm[k]) != "" {
					hasTitle = true
					break
				}
			}
			if !hasTitle {
				norm = jsonNormMap(sub)
			}
		}
		e := Entry{}
		for _, k := range jsonTitleKeys {
			if s := jsonScalar(norm[k]); s != "" {
				e.Title = collapseSpaces(s)
				break
			}
		}
		for _, k := range jsonArtistKeys {
			if v, ok := norm[k]; ok {
				if artists := jsonArtists(v); len(artists) > 0 {
					e.Artists = artists
					break
				}
			}
		}
		for _, k := range jsonAlbumKeys {
			if s := jsonAlbum(norm[k]); s != "" {
				e.Album = collapseSpaces(s)
				break
			}
		}
		for _, a := range jsonDurationKeys {
			v, ok := norm[a.key]
			if !ok {
				continue
			}
			if ms := jsonDuration(v, a.forceMS); ms > 0 {
				e.DurationMS = ms
				break
			}
		}
		for _, k := range jsonSourceKeys {
			if s := jsonScalar(norm[k]); s != "" {
				e.SourceID = strings.TrimSpace(s)
				break
			}
		}
		for _, k := range jsonKeyKeys {
			if s := jsonScalar(norm[k]); s != "" {
				e.SourceKey = strings.TrimSpace(s)
				break
			}
		}
		if raw, err := json.Marshal(item); err == nil {
			e.Raw = truncateRunes(string(raw), 160)
		}
		return e, true
	}
	return Entry{}, false
}

// jsonScalar 把 JSON 标量转成字符串（对象/数组返回空）。
func jsonScalar(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return t.String()
	case float64:
		return trimFloat(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return ""
}

// jsonArtists 处理歌手字段：字符串、字符串数组、{"name":..}、[{"name":..}]。
func jsonArtists(v any) []string {
	switch t := v.(type) {
	case string:
		return SplitArtists(t)
	case map[string]any:
		norm := jsonNormMap(t)
		for _, k := range jsonArtistKeys {
			if s := jsonScalar(norm[k]); s != "" {
				return SplitArtists(s)
			}
		}
		if s := jsonScalar(norm["name"]); s != "" {
			return []string{s}
		}
	case []any:
		var out []string
		for _, el := range t {
			switch e := el.(type) {
			case string:
				out = append(out, splitArtistElement(e)...)
			case map[string]any:
				norm := jsonNormMap(e)
				if s := jsonScalar(norm["name"]); s != "" {
					out = append(out, s)
					continue
				}
				for _, k := range jsonArtistKeys {
					if s := jsonScalar(norm[k]); s != "" {
						out = append(out, s)
						break
					}
				}
			}
		}
		return out
	}
	return nil
}

// splitArtistElement 拆数组里的一个歌手字符串。数组元素本身已经是“一个歌手”，
// 所以只按中文顿号/分号这类强分隔符拆，不按 `/` 和 `&`（AC/DC、Simon & Garfunkel）。
func splitArtistElement(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if !strings.ContainsAny(s, "、;；") {
		return []string{s}
	}
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return r == '、' || r == ';' || r == '；'
	}) {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// jsonAlbum 处理专辑字段：字符串或 {"name":..}/{"albumName":..}。
func jsonAlbum(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		norm := jsonNormMap(t)
		for _, k := range jsonAlbumKeys {
			if s := jsonScalar(norm[k]); s != "" {
				return s
			}
		}
		if s := jsonScalar(norm["name"]); s != "" {
			return s
		}
	}
	return ""
}

// jsonDuration 解析时长字段：数字（毫秒/秒）或 "mm:ss" 字符串。
func jsonDuration(v any, forceMS bool) int64 {
	switch t := v.(type) {
	case json.Number:
		return parseDuration(t.String(), forceMS, false)
	case float64:
		return parseDuration(trimFloat(t), forceMS, false)
	case string:
		return parseDuration(t, forceMS, false)
	}
	return 0
}
