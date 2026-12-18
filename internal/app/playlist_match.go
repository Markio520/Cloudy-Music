package app

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// playlistImportConcurrency 是在途搜索的上限。
const playlistImportConcurrency = 4

// playlistImportOutcome 是一条条目的匹配结果。
type playlistImportOutcome struct {
	Pos             int
	Status          string
	Candidates      []playlistImportCandidate
	ChosenSourceID  string
	ChosenSourceKey string
	Playable        bool
}

func foldSet(ns []string) []string {
	out := make([]string, 0, len(ns))
	seen := map[string]bool{}
	for _, n := range ns {
		f := playlistimport.Fold(n)
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func sameFoldSet(a, b []string) bool {
	fa, fb := foldSet(a), foldSet(b)
	if len(fa) != len(fb) {
		return false
	}
	for i := range fa {
		if fa[i] != fb[i] {
			return false
		}
	}
	return true
}

func versionKey(s string) string { return strings.Join(playlistimport.VersionTags(s), ",") }

// playlistImportSourceOrder 是听者配置的音源顺序（runtimeConfig 的 Sources
// 次序，含已启用音源包的子源）。并列时靠前的音源先选：同分候选不能只按
// SourceID 的字典序决定。
func (a *app) playlistImportSourceOrder() map[string]int {
	order := map[string]int{}
	for i, spec := range a.sources.runtimeConfig().Sources {
		if id := customsource.Describe(spec).ID; id != "" {
			if _, seen := order[id]; !seen {
				order[id] = i
			}
		}
	}
	return order
}

func playlistImportSourceRank(order map[string]int, sourceID string) int {
	if r, ok := order[sourceID]; ok {
		return r
	}
	return len(order) + 1
}

// playlistImportScore 给一个候选打分；ok=false 表示这条候选必须拒绝
// （同名异人、不同版本、时长差出 2 秒）。
func playlistImportScore(e playlistimport.Entry, c playlistImportCandidate) (int, bool) {
	if playlistimport.Fold(e.Title) == "" || playlistimport.Fold(e.Title) != playlistimport.Fold(c.Title) {
		return 0, false
	}
	if versionKey(e.Title) != versionKey(c.Title) {
		return 0, false
	}
	if len(e.Artists) > 0 && len(c.Artists) > 0 && !sameFoldSet(e.Artists, c.Artists) {
		return 0, false
	}
	if e.DurationMS > 0 && c.DurationMS > 0 {
		d := e.DurationMS - c.DurationMS
		if d < -2000 || d > 2000 {
			return 0, false
		}
	}
	if e.SourceID != "" && e.SourceKey != "" && strings.EqualFold(e.SourceID, c.SourceID) && e.SourceKey == c.SourceKey {
		return 1000, true
	}
	score := 50
	if len(e.Artists) > 0 && len(c.Artists) > 0 {
		score += 20
	}
	if e.Album != "" && c.Album != "" && playlistimport.Fold(e.Album) == playlistimport.Fold(c.Album) {
		score += 10
	}
	if e.DurationMS > 0 && c.DurationMS > 0 {
		score += 20
	}
	return score, true
}

// playlistImportCandidatesFromHits 把 customsource 的搜索结果转成候选列表。
// 一个合并结果可能带着多个来源的候选；每个来源+键只算一条。
func playlistImportCandidatesFromHits(hits []customsource.Track) []playlistImportCandidate {
	var out []playlistImportCandidate
	seen := map[string]bool{}
	for _, h := range hits {
		if h.Preview || h.Title == "" {
			continue
		}
		mt := model.FromSourceTrack(h)
		playable := mt.Playable()
		pairs := h.Candidates
		if len(pairs) == 0 {
			pairs = []customsource.Candidate{{SourceID: h.SourceID, Key: h.Key}}
		}
		for _, c := range pairs {
			if c.SourceID == "" || c.Key == "" {
				continue
			}
			k := c.SourceID + "\x00" + c.Key
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, playlistImportCandidate{
				SourceID: c.SourceID, SourceKey: c.Key,
				Title: h.Title, Artists: h.Artists, Album: h.Album, DurationMS: h.DurationMS,
				Playable: playable,
			})
		}
	}
	return out
}

// playlistImportClassify 决定一条导入条目的状态：唯一可信 → matched；
// 多个不同录音或证据不足 → pending；找不到 → unmatched。绝不取搜索首项
// 充数。
func playlistImportClassify(e playlistimport.Entry, hits []customsource.Track, srcOrder map[string]int) (string, []playlistImportCandidate) {
	if strings.TrimSpace(e.Title) == "" {
		return playlistImportUnmatched, nil
	}
	var accepted []playlistImportCandidate
	for _, c := range playlistImportCandidatesFromHits(hits) {
		score, ok := playlistImportScore(e, c)
		if !ok {
			continue
		}
		c.Score = score
		accepted = append(accepted, c)
	}
	if len(accepted) == 0 {
		return playlistImportUnmatched, nil
	}
	sort.SliceStable(accepted, func(i, j int) bool {
		if accepted[i].Score != accepted[j].Score {
			return accepted[i].Score > accepted[j].Score
		}
		if ri, rj := playlistImportSourceRank(srcOrder, accepted[i].SourceID), playlistImportSourceRank(srcOrder, accepted[j].SourceID); ri != rj {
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
		return playlistImportMatched, accepted
	}
	// 按录音分组（标题 + 全部歌手 + 版本 + 专辑 + 时长 2 秒档）：不同组 =
	// 多个不同录音。空专辑/无时长的来源合并到同一组：证据不足再交给下面。
	groups := map[string][]playlistImportCandidate{}
	var order []string
	for _, c := range accepted {
		k := playlistimport.Fold(c.Title) + "\x00" + strings.Join(foldSet(c.Artists), "\x00") + "\x00" +
			versionKey(c.Title) + "\x00" + playlistimport.Fold(c.Album) + "\x00" + strconv.FormatInt(c.DurationMS/2000, 10)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c)
	}
	if len(order) != 1 {
		for i := range accepted {
			accepted[i].Idx = i
		}
		return playlistImportPending, accepted
	}
	// 唯一一个录音，但歌手的证据要在两边都有（否则只是同名，交用户确认）。
	strong := len(e.Artists) > 0
	for _, c := range accepted {
		if len(c.Artists) == 0 || !sameFoldSet(e.Artists, c.Artists) {
			strong = false
		}
	}
	for i := range accepted {
		accepted[i].Idx = i
	}
	if !strong {
		return playlistImportPending, accepted
	}
	return playlistImportMatched, accepted
}

// playlistImportChosen 从一次分类的候选里给出自动选择：最高分那一条。
func playlistImportChosen(status string, candidates []playlistImportCandidate) (source, key string, playable bool) {
	if status != playlistImportMatched || len(candidates) == 0 {
		return "", "", false
	}
	return candidates[0].SourceID, candidates[0].SourceKey, candidates[0].Playable
}

// playlistImportQuery 是向来源发出的查询文本：歌曲名 + 第一歌手。
func playlistImportQuery(e playlistimport.Entry) string {
	if len(e.Artists) > 0 && strings.TrimSpace(e.Artists[0]) != "" {
		return strings.TrimSpace(e.Title) + " " + strings.TrimSpace(e.Artists[0])
	}
	return strings.TrimSpace(e.Title)
}

// playlistImportSearchFn 用当前已启用的音源搜索。a.playlistImport.search
// 可以替换它（测试）；默认走 a.pl.CustomSources（只有启用的来源在里面）。
func (a *app) playlistImportSearchFn(ctx context.Context, query string) ([]customsource.Track, error) {
	s := &a.playlistImport
	if s.search != nil {
		s.searchCalls++
		return s.search(ctx, query)
	}
	m := a.pl.CustomSources.Load()
	if m == nil {
		return nil, errPlaylistImportNoSource
	}
	s.searchCalls++
	return m.Search(ctx, query)
}

// playlistImportHasSources 说明是否有可查询的来源（有测试搜索注入或已启用的
// 来源 Manager）。没有时连一次请求都不发，条目保持未匹配。
func (a *app) playlistImportHasSources() bool {
	if a.playlistImport.search != nil {
		return true
	}
	return a.pl.CustomSources.Load() != nil
}

var errPlaylistImportNoSource = &playlistImportNoSourceError{}

type playlistImportNoSourceError struct{}

func (*playlistImportNoSourceError) Error() string { return "没有已启用的音源" }

// playlistImportLocalHits 是“先本地”的那一步：用已有曲库（喜欢的歌、歌单、
// 最近播放）里同样带稳定来源键的曲目当候选，不发任何网络请求。
func (a *app) playlistImportLocalHits(playlist int64, e playlistimport.Entry) []customsource.Track {
	var out []customsource.Track
	seen := map[string]bool{}
	add := func(t model.Track) {
		if t.SourceID == "" || t.SourceKey == "" {
			return
		}
		k := t.SourceID + "\x00" + t.SourceKey
		if seen[k] {
			return
		}
		seen[k] = true
		var artists []string
		for _, ar := range t.Artists {
			artists = append(artists, ar.Name)
		}
		out = append(out, customsource.Track{
			ID: t.ID, SourceID: t.SourceID, Key: t.SourceKey, Title: t.Name,
			Artists: artists, Album: t.Album.Name, DurationMS: t.Duration,
		})
	}
	for _, t := range a.localLikes() {
		add(t)
	}
	for _, pl := range a.localPlaylists() {
		if pl.ID == playlist {
			continue // 被匹配的导入歌单自己不算“已有曲库”
		}
		for _, t := range pl.Tracks {
			add(t)
		}
	}
	for _, t := range a.localRecent() {
		add(t)
	}
	return out
}

// playlistImportMatchOutcomes 同步跑一批条目的匹配：先本地，再网络；并发
// 受限、同查询去重、可取消（ctx）。它不写库——调用方拿结果走 playlist_import 事务。
func (a *app) playlistImportMatchOutcomes(ctx context.Context, playlist int64, rows []playlistImportRow, positions []int) []playlistImportOutcome {
	_ = playlist
	byPos := map[int]playlistimport.Entry{}
	for _, pos := range positions {
		for _, r := range rows {
			if r.Pos != pos {
				continue
			}
			byPos[pos] = playlistimport.Entry{Pos: r.Pos, Title: r.Title, Artists: r.Artists, Album: r.Album,
				DurationMS: r.DurationMS, SourceID: r.SourceID, SourceKey: r.SourceKey}
		}
	}
	results := make([]playlistImportOutcome, len(positions))
	done := make([]bool, len(positions))
	order := a.playlistImportSourceOrder()
	// 先本地：已有曲库里能唯一确认的，就不再发网络请求。
	for i, pos := range positions {
		e := byPos[pos]
		if st, cands := playlistImportClassify(e, a.playlistImportLocalHits(playlist, e), order); st == playlistImportMatched {
			cs, ck, playable := playlistImportChosen(st, cands)
			results[i] = playlistImportOutcome{Pos: pos, Status: st, Candidates: cands,
				ChosenSourceID: cs, ChosenSourceKey: ck, Playable: playable}
			done[i] = true
		}
	}
	queries := map[string]bool{}
	for i, pos := range positions {
		if !done[i] {
			queries[playlistImportQuery(byPos[pos])] = true
		}
	}
	// 并发上限 + 同查询只搜一次。
	type reply struct {
		hits []customsource.Track
		err  error
	}
	replies := map[string]reply{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, playlistImportConcurrency)
	for q := range queries {
		wg.Add(1)
		go func(q string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			hits, err := a.playlistImportSearchFn(ctx, q)
			mu.Lock()
			replies[q] = reply{hits: hits, err: err}
			mu.Unlock()
		}(q)
	}
	wg.Wait()
	for i, pos := range positions {
		if done[i] {
			continue
		}
		e := byPos[pos]
		r := replies[playlistImportQuery(e)]
		if r.err != nil {
			results[i] = playlistImportOutcome{Pos: pos, Status: playlistImportQueryFailed}
			continue
		}
		status, candidates := playlistImportClassify(e, r.hits, order)
		cs, ck, playable := playlistImportChosen(status, candidates)
		results[i] = playlistImportOutcome{Pos: pos, Status: status, Candidates: candidates,
			ChosenSourceID: cs, ChosenSourceKey: ck, Playable: playable}
	}
	return results
}
