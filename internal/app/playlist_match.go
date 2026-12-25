package app

import (
	"context"
	"sync"
	"sync/atomic"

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

func foldSet(ns []string) []string   { return playlistimport.FoldSet(ns) }
func sameFoldSet(a, b []string) bool { return playlistimport.SameFoldSet(a, b) }
func versionKey(s string) string     { return playlistimport.VersionKey(s) }

func toImportCandidate(c playlistImportCandidate) playlistimport.MatchCandidate {
	return playlistimport.MatchCandidate{
		Idx:        c.Idx,
		SourceID:   c.SourceID,
		SourceKey:  c.SourceKey,
		Title:      c.Title,
		Artists:    c.Artists,
		Album:      c.Album,
		DurationMS: c.DurationMS,
		Playable:   c.Playable,
		Score:      c.Score,
	}
}

func fromImportCandidate(c playlistimport.MatchCandidate) playlistImportCandidate {
	return playlistImportCandidate{
		Idx:        c.Idx,
		SourceID:   c.SourceID,
		SourceKey:  c.SourceKey,
		Title:      c.Title,
		Artists:    c.Artists,
		Album:      c.Album,
		DurationMS: c.DurationMS,
		Playable:   c.Playable,
		Score:      c.Score,
	}
}

func toImportCandidates(cs []playlistImportCandidate) []playlistimport.MatchCandidate {
	out := make([]playlistimport.MatchCandidate, len(cs))
	for i, c := range cs {
		out[i] = toImportCandidate(c)
	}
	return out
}

func fromImportCandidates(cs []playlistimport.MatchCandidate) []playlistImportCandidate {
	if len(cs) == 0 {
		return nil
	}
	out := make([]playlistImportCandidate, len(cs))
	for i, c := range cs {
		out[i] = fromImportCandidate(c)
	}
	return out
}

// playlistImportSourceOrder 是听者配置的音源顺序（runtimeConfig 的 Sources
// 次序，含已启用音源包的子源）。并列时靠前的音源先选：同分候选不能只按
// SourceID 的字典序决定。
func (a *app) playlistImportSourceOrder() map[string]int {
	return customsource.SourceOrder(a.sources.runtimeConfig())
}

func playlistImportSourceRank(order map[string]int, sourceID string) int {
	return playlistimport.SourceRank(order, sourceID)
}

// playlistImportScore 给一个候选打分；ok=false 表示这条候选必须拒绝
// （同名异人、不同版本、时长差出 2 秒）。
func playlistImportScore(e playlistimport.Entry, c playlistImportCandidate) (int, bool) {
	return playlistimport.ScoreCandidate(e, toImportCandidate(c))
}

// playlistImportCandidatesFromHits 把 customsource 的搜索结果转成候选列表。
// 一个合并结果可能带着多个来源的候选；每个来源+键只算一条。
func playlistImportCandidatesFromHits(hits []customsource.Track) []playlistImportCandidate {
	var raw []playlistimport.MatchCandidate
	for _, h := range hits {
		if h.Preview || h.Title == "" {
			continue
		}
		mt := model.FromSourceTrack(h)
		catalogPlayable := mt.Playable()
		pairs := h.Candidates
		if len(pairs) == 0 {
			pairs = []customsource.Candidate{{SourceID: h.SourceID, Key: h.Key}}
		}
		for _, c := range pairs {
			raw = append(raw, playlistimport.MatchCandidate{
				SourceID: c.SourceID, SourceKey: c.Key,
				Title: h.Title, Artists: h.Artists, Album: h.Album, DurationMS: h.DurationMS,
				Playable: catalogPlayable,
			})
		}
	}
	return fromImportCandidates(playlistimport.DedupCandidates(raw))
}

// playlistImportClassify 决定一条导入条目的状态：唯一可信 → matched；
// 多个不同录音或证据不足 → pending；找不到 → unmatched。绝不取搜索首项
// 充数。
func playlistImportClassify(e playlistimport.Entry, hits []customsource.Track, srcOrder map[string]int) (string, []playlistImportCandidate) {
	status, accepted := playlistimport.Classify(e, toImportCandidates(playlistImportCandidatesFromHits(hits)), srcOrder)
	return status, fromImportCandidates(accepted)
}

// playlistImportChosen 从一次分类的候选里给出自动选择：最高分那一条。
func playlistImportChosen(status string, candidates []playlistImportCandidate) (source, key string, playable bool) {
	return playlistimport.Chosen(status, toImportCandidates(candidates))
}

// playlistImportQuery 是向来源发出的查询文本：歌曲名 + 第一歌手。
func playlistImportQuery(e playlistimport.Entry) string {
	return playlistimport.QueryText(e)
}

// playlistImportMatchPlan 是主线程采集的匹配快照：后台只读它，不再访问
// app 的可变曲库、配置或导入状态。
type playlistImportMatchPlan struct {
	gen, cloudGen int
	playlist      int64
	positions     []int
	entries       map[int]playlistimport.Entry
	order         map[string]int
	local         map[int][]customsource.Track
	search        func(context.Context, string) ([]customsource.Track, error)
	calls         *atomic.Int32
}

// playlistImportBuildPlan 在主线程采集一次匹配所需的全部快照：条目、来源
// 顺序、本地命中与搜索函数（测试注入的 search 或已启用来源的 Manager）。
func (a *app) playlistImportBuildPlan(positions []int) *playlistImportMatchPlan {
	s := &a.playlistImport
	if s.playlistID == 0 {
		return nil
	}
	plan := &playlistImportMatchPlan{
		gen: s.gen, cloudGen: a.privateCloud.gen, playlist: s.playlistID,
		positions: append([]int(nil), positions...),
		entries:   map[int]playlistimport.Entry{},
		order:     a.playlistImportSourceOrder(),
		local:     map[int][]customsource.Track{},
		calls:     &atomic.Int32{},
	}
	rowsByPos := make(map[int]playlistImportRow, len(s.rows))
	for _, r := range s.rows {
		rowsByPos[r.Pos] = r
	}
	localByTitle := a.playlistImportLocalIndex(s.playlistID)
	for _, pos := range positions {
		r, ok := rowsByPos[pos]
		if !ok {
			continue
		}
		e := playlistimport.Entry{Pos: r.Pos, Title: r.Title, Artists: append([]string(nil), r.Artists...),
			Album: r.Album, DurationMS: r.DurationMS, SourceID: r.SourceID, SourceKey: r.SourceKey}
		plan.entries[pos] = e
		if key := playlistimport.TitleKey(e.Title); key != "" {
			if hits := localByTitle[key]; len(hits) > 0 {
				plan.local[pos] = hits
			}
		}
	}
	search := s.search
	if search == nil {
		if m := a.pl.CustomSources.Load(); m != nil {
			search = m.Search
		}
	}
	if search == nil {
		return nil
	}
	calls := plan.calls
	plan.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		calls.Add(1)
		return search(ctx, q)
	}
	return plan
}

// playlistImportHasSources 说明是否有可查询的来源（有测试搜索注入或已启用的
// 来源 Manager）。没有时连一次请求都不发，条目保持未匹配。
func (a *app) playlistImportHasSources() bool {
	if a.playlistImport.search != nil {
		return true
	}
	return a.pl.CustomSources.Load() != nil
}

// playlistImportLocalIndex 单次扫描已有曲库（喜欢的歌、其他歌单、最近播放）
// 并按规范化歌名建倒排索引，将匹配计划构建复杂度从 O(N×M) 降至 O(N+M)。
// 占位曲（来源 playlist-import）不是可播放来源，必须排除。
func (a *app) playlistImportLocalIndex(playlist int64) map[string][]customsource.Track {
	index := make(map[string][]customsource.Track)
	seen := make(map[string]bool)
	add := func(t model.Track) {
		if t.SourceID == "" || t.SourceKey == "" || t.SourceID == playlistImportSourceID {
			return
		}
		titleKey := playlistimport.TitleKey(t.Name)
		if titleKey == "" {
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
		index[titleKey] = append(index[titleKey], customsource.Track{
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
	return index
}

// playlistImportLocalHits 是“先本地”的单条查询入口（保留给直接调用方与测试）。
func (a *app) playlistImportLocalHits(playlist int64, e playlistimport.Entry) []customsource.Track {
	key := playlistimport.TitleKey(e.Title)
	if key == "" {
		return nil
	}
	return a.playlistImportLocalIndex(playlist)[key]
}

// playlistImportMatchOutcomes 跑一批条目的匹配：先本地，再网络；并发受限、
// 同查询去重、可取消（ctx）。只读 plan 快照，不碰 app 状态，也不写库。
// 取消（ctx 结束）时不产出结果。
func (a *app) playlistImportMatchOutcomes(ctx context.Context, plan *playlistImportMatchPlan) []playlistImportOutcome {
	if plan == nil {
		return nil
	}
	results := make([]playlistImportOutcome, len(plan.positions))
	done := make([]bool, len(plan.positions))
	// 先本地：已有曲库里能唯一确认的，就不再发网络请求。
	for i, pos := range plan.positions {
		e, ok := plan.entries[pos]
		if !ok {
			done[i] = true
			results[i] = playlistImportOutcome{Pos: pos, Status: playlistImportUnmatched}
			continue
		}
		if st, cands := playlistImportClassify(e, plan.local[pos], plan.order); st == playlistImportMatched {
			cs, ck, playable := playlistImportChosen(st, cands)
			results[i] = playlistImportOutcome{Pos: pos, Status: st, Candidates: cands,
				ChosenSourceID: cs, ChosenSourceKey: ck, Playable: playable}
			done[i] = true
		}
	}
	queries := map[string]bool{}
	var queryList []string
	for i, pos := range plan.positions {
		if done[i] {
			continue
		}
		q := playlistImportQuery(plan.entries[pos])
		if !queries[q] {
			queries[q] = true
			queryList = append(queryList, q)
		}
	}
	type reply struct {
		hits []customsource.Track
		err  error
	}
	replies := make(map[string]reply, len(queryList))
	if len(queryList) > 0 && ctx.Err() == nil {
		// 固定数量的 worker 从队列取查询，而不是每条查询起一个等信号量的协程。
		var mu sync.Mutex
		var wg sync.WaitGroup
		jobs := make(chan string, len(queryList))
		for _, q := range queryList {
			jobs <- q
		}
		close(jobs)
		workers := min(playlistImportConcurrency, len(queryList))
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for q := range jobs {
					if ctx.Err() != nil {
						return
					}
					hits, err := plan.search(ctx, q)
					mu.Lock()
					replies[q] = reply{hits: hits, err: err}
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
	}
	if ctx.Err() != nil {
		return nil
	}
	for i, pos := range plan.positions {
		if done[i] {
			continue
		}
		e := plan.entries[pos]
		r := replies[playlistImportQuery(e)]
		if r.err != nil {
			results[i] = playlistImportOutcome{Pos: pos, Status: playlistImportQueryFailed}
			continue
		}
		status, candidates := playlistImportClassify(e, r.hits, plan.order)
		cs, ck, playable := playlistImportChosen(status, candidates)
		results[i] = playlistImportOutcome{Pos: pos, Status: status, Candidates: candidates,
			ChosenSourceID: cs, ChosenSourceKey: ck, Playable: playable}
	}
	return results
}
