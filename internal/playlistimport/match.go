package playlistimport

import (
	"sort"
	"strings"
)

// 导入条目的四种匹配状态。
const (
	StatusMatched     = "matched"
	StatusPending     = "pending"
	StatusUnmatched   = "unmatched"
	StatusQueryFailed = "query_failed"
)

// MatchDurationSlackMS 是条目与候选之间允许的最大时长差（毫秒）。
const MatchDurationSlackMS int64 = 2000

// MatchCandidate 是匹配到的一个来源候选。
type MatchCandidate struct {
	Idx        int
	SourceID   string
	SourceKey  string
	Title      string
	Artists    []string
	Album      string
	DurationMS int64
	Playable   bool
	Score      int
}

// FoldSet 把一组名称归一化、去重并排序，用于无序集合比较。
func FoldSet(ns []string) []string {
	out := make([]string, 0, len(ns))
	seen := map[string]bool{}
	for _, n := range ns {
		f := Fold(n)
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SameFoldSet 判断两组名称在归一化去重后是否完全一致。
func SameFoldSet(a, b []string) bool {
	return equalStrings(FoldSet(a), FoldSet(b))
}

// VersionKey 返回标题中提取的规范化版本标记键。
func VersionKey(s string) string { return strings.Join(VersionTags(s), ",") }

// SourceRank 返回音源在配置顺序中的名次；未出现在配置中的排在最后。
func SourceRank(order map[string]int, sourceID string) int {
	if r, ok := order[sourceID]; ok {
		return r
	}
	return len(order) + 1
}

// TitleKey 是按歌名找候选用的键：全半角、大小写、空格和繁简都不区分。
func TitleKey(title string) string { return matchFold(title) }

// ScoreCandidate 给一个候选打分；ok=false 表示这条候选必须拒绝
// （同名异人、不同版本、时长差出 2 秒）。
func ScoreCandidate(e Entry, c MatchCandidate) (int, bool) {
	if t := matchFold(e.Title); t == "" || t != matchFold(c.Title) {
		return 0, false
	}
	if VersionKey(e.Title) != VersionKey(c.Title) {
		return 0, false
	}
	credit := compareArtists(e.Artists, c.Artists)
	if credit == creditDifferent {
		return 0, false
	}
	if e.DurationMS > 0 && c.DurationMS > 0 {
		d := e.DurationMS - c.DurationMS
		if d < -MatchDurationSlackMS || d > MatchDurationSlackMS {
			return 0, false
		}
	}
	if e.SourceID != "" && e.SourceKey != "" && strings.EqualFold(e.SourceID, c.SourceID) && e.SourceKey == c.SourceKey {
		return 1000, true
	}
	score := 50
	switch credit {
	case creditSame:
		score += 20
	case creditPartial:
		score += 5
	}
	if e.Album != "" && c.Album != "" && matchFold(e.Album) == matchFold(c.Album) {
		score += 10
	}
	if e.DurationMS > 0 && c.DurationMS > 0 {
		score += 20
	}
	return score, true
}

// DedupCandidates 按 SourceID + SourceKey 去重候选，并跳过缺标题或缺失来源键的项。
func DedupCandidates(candidates []MatchCandidate) []MatchCandidate {
	var out []MatchCandidate
	seen := map[string]bool{}
	for _, c := range candidates {
		if c.Title == "" || c.SourceID == "" || c.SourceKey == "" {
			continue
		}
		k := c.SourceID + "\x00" + c.SourceKey
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c)
	}
	return out
}

// Classify 决定一条导入条目的状态：唯一可信 → StatusMatched；
// 多个不同录音或证据不足 → StatusPending；找不到 → StatusUnmatched。
// 绝不取搜索首项充数。
func Classify(e Entry, candidates []MatchCandidate, srcOrder map[string]int) (string, []MatchCandidate) {
	if strings.TrimSpace(e.Title) == "" {
		return StatusUnmatched, nil
	}
	var accepted []MatchCandidate
	for _, c := range DedupCandidates(candidates) {
		score, ok := ScoreCandidate(e, c)
		if !ok {
			continue
		}
		c.Score = score
		accepted = append(accepted, c)
	}
	if len(accepted) == 0 {
		return StatusUnmatched, nil
	}
	sort.SliceStable(accepted, func(i, j int) bool {
		if accepted[i].Score != accepted[j].Score {
			return accepted[i].Score > accepted[j].Score
		}
		if ri, rj := SourceRank(srcOrder, accepted[i].SourceID), SourceRank(srcOrder, accepted[j].SourceID); ri != rj {
			return ri < rj
		}
		if accepted[i].SourceID != accepted[j].SourceID {
			return accepted[i].SourceID < accepted[j].SourceID
		}
		return accepted[i].SourceKey < accepted[j].SourceKey
	})
	// 同源稳定键是最强证据：命中即 matched。
	if accepted[0].Score >= 1000 {
		for i := range accepted {
			accepted[i].Idx = i
		}
		return StatusMatched, accepted
	}
	// 按录音分组（标题 + 全部歌手 + 版本 + 专辑 + 时长 2 秒容差）：不同组 =
	// 多个不同录音。空专辑/无时长的来源合并到同一组：证据不足再交给下面。
	type recGroup struct {
		baseKey   string
		album     string
		durations []int64
	}
	var groups []recGroup
	for _, c := range accepted {
		baseKey := matchFold(c.Title) + "\x00" + lettersOnly(artistKeys(c.Artists)) + "\x00" + VersionKey(c.Title)
		alb := matchFold(c.Album)
		placed := false
		for i := range groups {
			g := &groups[i]
			if g.baseKey != baseKey {
				continue
			}
			if g.album != "" && alb != "" && g.album != alb {
				continue
			}
			durOK := true
			if c.DurationMS > 0 {
				for _, d0 := range g.durations {
					delta := c.DurationMS - d0
					if delta < -MatchDurationSlackMS || delta > MatchDurationSlackMS {
						durOK = false
						break
					}
				}
			}
			if !durOK {
				continue
			}
			if g.album == "" && alb != "" {
				g.album = alb
			}
			if c.DurationMS > 0 {
				g.durations = append(g.durations, c.DurationMS)
			}
			placed = true
			break
		}
		if !placed {
			var durs []int64
			if c.DurationMS > 0 {
				durs = []int64{c.DurationMS}
			}
			groups = append(groups, recGroup{baseKey: baseKey, album: alb, durations: durs})
		}
	}
	if len(groups) != 1 {
		for i := range accepted {
			accepted[i].Idx = i
		}
		return StatusPending, accepted
	}
	// 唯一一个录音，但歌手的证据要在两边都有（否则只是同名，交用户确认）。
	// 只对上一部分歌手时，还要时长也对得上。
	strong := true
	for _, c := range accepted {
		switch compareArtists(e.Artists, c.Artists) {
		case creditSame:
		case creditPartial:
			strong = strong && e.DurationMS > 0 && c.DurationMS > 0
		default:
			strong = false
		}
	}
	for i := range accepted {
		accepted[i].Idx = i
	}
	if !strong {
		return StatusPending, accepted
	}
	return StatusMatched, accepted
}

// Chosen 从一次分类的候选里给出自动选择：最高分那一条。
func Chosen(status string, candidates []MatchCandidate) (sourceID, sourceKey string, playable bool) {
	if status != StatusMatched || len(candidates) == 0 {
		return "", "", false
	}
	return candidates[0].SourceID, candidates[0].SourceKey, candidates[0].Playable
}

// QueryText 生成向来源发出的查询文本：歌曲名 + 第一歌手。
func QueryText(e Entry) string {
	if len(e.Artists) > 0 && strings.TrimSpace(e.Artists[0]) != "" {
		return strings.TrimSpace(e.Title) + " " + strings.TrimSpace(e.Artists[0])
	}
	return strings.TrimSpace(e.Title)
}
