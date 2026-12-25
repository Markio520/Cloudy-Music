package playlistimport

import (
	"sort"
	"strings"
)

// 版本标记：live / cover / instrumental / remix / remaster / preview 等。
// 匹配时它们必须一致：不同版本不得当成原版。
var versionWords = map[string]string{
	"live": "live", "现场": "live", "現場": "live", "现场版": "live", "演唱会": "live", "演唱會": "live", "演唱会版": "live",
	"cover": "cover", "翻唱": "cover", "翻唱版": "cover",
	"instrumental": "instrumental", "inst": "instrumental", "伴奏": "instrumental", "伴奏版": "instrumental",
	"纯音乐": "instrumental", "純音樂": "instrumental", "karaoke": "instrumental", "卡拉ok": "instrumental",
	"remix": "remix", "混音": "remix", "混音版": "remix", "dj版": "remix", "dj": "remix",
	"remaster": "remaster", "remastered": "remaster", "重制": "remaster", "重製": "remaster", "重制版": "remaster", "重製版": "remaster",
	"preview": "preview", "试听": "preview", "試聽": "preview", "试听版": "preview", "片段": "preview",
	"acoustic": "acoustic", "不插电": "acoustic", "不插電": "acoustic",
	"demo": "demo",
}

// VersionTags 找出标题里的版本词，返回规范化的标记（去重、排序）。
func VersionTags(s string) []string {
	low := strings.ToLower(narrow(s))
	seen := map[string]bool{}
	// 英文词按词边界看（live 不能匹配 deliver）。
	tokens := strings.FieldsFunc(low, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	for _, tok := range tokens {
		if tag, ok := versionWords[tok]; ok {
			seen[tag] = true
		}
	}
	// 中文词按包含匹配。
	for word, tag := range versionWords {
		if hasCJK(word) && strings.Contains(low, word) {
			seen[tag] = true
		}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func hasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

// BaseTitle 去掉标题里的版本括注，留下干净的曲名，便于比较。
// 例如 "晴天 (Live)" → "晴天"。
func BaseTitle(s string) string {
	t := strings.TrimSpace(s)
	for _, pair := range [][2]string{{"(", ")"}, {"（", "）"}, {"[", "]"}, {"【", "】"}} {
		if i := strings.Index(t, pair[0]); i > 0 {
			if j := strings.LastIndex(t, pair[1]); j > i {
				inner := strings.ToLower(t[i+len(pair[0]) : j])
				if len(VersionTags(inner)) > 0 {
					t = strings.TrimSpace(t[:i])
				}
			}
		}
	}
	return t
}
