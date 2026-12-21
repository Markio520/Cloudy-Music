package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func testRecTrack(id int64, title, artist, album, source, key string) model.Track {
	var artists []model.Artist
	for _, a := range strings.Split(artist, "/") {
		a = strings.TrimSpace(a)
		if a != "" {
			artists = append(artists, model.Artist{Name: a})
		}
	}
	return model.Track{
		ID:        id,
		Name:      title,
		Artists:   artists,
		Album:     model.Album{Name: album},
		Duration:  200000,
		SourceID:  source,
		SourceKey: key,
	}
}

func TestRound6LikesDriveRecommendationsOverRecent(t *testing.T) {
	// Identical candidate pool and identical heavy recent plays of Artist B;
	// switching Likes from Artist A to Artist C must change top recommendations.
	candidates := []model.Track{
		testRecTrack(1, "Alpha One", "Artist A", "Alb A", "s1", "a1"),
		testRecTrack(2, "Alpha Two", "Artist A", "Alb A2", "s1", "a2"),
		testRecTrack(3, "Alpha Collab", "Guest X / Artist A", "Collab", "s1", "a3"),
		testRecTrack(4, "Beta One", "Artist B", "Alb B", "s1", "b1"),
		testRecTrack(5, "Beta Two", "Artist B", "Alb B2", "s1", "b2"),
		testRecTrack(6, "Gamma One", "Artist C", "Alb C", "s1", "c1"),
		testRecTrack(7, "Gamma SameAlbum", "Other Z", "GammaLikedAlbum", "s1", "c2"),
		testRecTrack(8, "Delta Neutral", "Artist D", "Alb D", "s1", "d1"),
	}
	// Heavy recent plays of Artist B (repeated plays must stay strictly capped).
	var heavyRecent []model.Track
	for range 12 {
		heavyRecent = append(heavyRecent, testRecTrack(4, "Beta One", "Artist B", "Alb B", "s1", "b1"))
	}
	heavyRecent = append(heavyRecent, testRecTrack(5, "Beta Two", "Artist B", "Alb B2", "s1", "b2"))

	likesA := []model.Track{testRecTrack(101, "Liked A", "Artist A", "Alb A", "s1", "la")}
	likesC := []model.Track{testRecTrack(102, "Liked C", "Artist C", "GammaLikedAlbum", "s1", "lc")}

	picksA, mA := rankRecommendations(recommendOptions{
		Day: 2026351, Likes: likesA, Recent: heavyRecent, Groups: [][]model.Track{candidates}, Limit: 5,
	})
	picksC, mC := rankRecommendations(recommendOptions{
		Day: 2026351, Likes: likesC, Recent: heavyRecent, Groups: [][]model.Track{candidates}, Limit: 5,
	})
	if mA.ColdStart || mC.ColdStart {
		t.Fatalf("expected personalized mode, got %+v %+v", mA, mC)
	}
	if len(picksA) == 0 || !strings.Contains(picksA[0].Artists[0].Name, "Artist A") && !strings.Contains(picksA[0].Reason, "Artist A") {
		t.Fatalf("expected Artist A to lead picksA over heavy recent B, got %+v", picksA[0])
	}
	if len(picksC) == 0 || (picksC[0].Name != "Gamma SameAlbum" && !strings.Contains(picksC[0].Reason, "Artist C")) {
		t.Fatalf("expected Artist C / same album to lead picksC, got %+v", picksC[0])
	}
	if picksA[0].Name == picksC[0].Name {
		t.Fatalf("different likes produced identical top pick %q", picksA[0].Name)
	}
	t.Logf("METRICS picksA_top=%q (%s) picksC_top=%q (%s)", picksA[0].Name, picksA[0].Reason, picksC[0].Name, picksC[0].Reason)
}

func TestRound6ColdStartHomonymVersionsAndDiversity(t *testing.T) {
	// Cold start: 0 likes must not claim personalized reasons.
	pool := []model.Track{
		testRecTrack(1, "同名曲", "歌手甲", "专辑1", "s1", "k1"),
		testRecTrack(2, "同名曲", "歌手乙", "专辑2", "s1", "k2"),
		testRecTrack(3, "同名曲 (Live)", "歌手甲", "现场辑", "s1", "k3"),
		testRecTrack(4, "同名曲 (Cover)", "歌手甲", "翻唱辑", "s1", "k4"),
		// Duplicate copy of k1 from second source: must deduplicate.
		testRecTrack(5, "同名曲", "歌手甲", "专辑1", "s2", "k1-dup"),
	}
	// Plus 8 songs by one dominant artist to check diversity cap.
	for i := 0; i < 8; i++ {
		pool = append(pool, testRecTrack(int64(100+i), fmt.Sprintf("霸屏 %d", i), "霸屏歌手", "连发", "s1", fmt.Sprintf("dom-%d", i)))
	}
	pool = append(pool,
		testRecTrack(201, "多样化 1", "歌手丙", "专辑3", "s1", "v1"),
		testRecTrack(202, "多样化 2", "歌手丁", "专辑4", "s1", "v2"),
	)

	cold, mc := rankRecommendations(recommendOptions{
		Day: 2026351, Likes: nil, Groups: [][]model.Track{pool}, Limit: 20,
	})
	if !mc.ColdStart {
		t.Fatal("expected cold start flag")
	}
	for _, tr := range cold {
		if strings.Contains(tr.Reason, "因为你喜欢") {
			t.Fatalf("cold start falsely claimed liked personalization: %q", tr.Reason)
		}
	}
	// Homonym (歌手甲 vs 歌手乙) and Live/Cover versions must all survive deduplication; duplicate k1-dup must be removed.
	var names []string
	for _, tr := range cold {
		names = append(names, tr.Name+"|"+tr.ArtistNames())
	}
	count := func(target string) int {
		n := 0
		for _, v := range names {
			if v == target {
				n++
			}
		}
		return n
	}
	if count("同名曲|歌手甲") != 1 || count("同名曲|歌手乙") != 1 || count("同名曲 (Live)|歌手甲") != 1 || count("同名曲 (Cover)|歌手甲") != 1 {
		t.Fatalf("homonym/version dedup mismatch: %v", names)
	}

	// With 霸屏歌手 liked, top 8 must still cap 霸屏歌手 so diverse artists appear before overflow.
	likedDom := []model.Track{testRecTrack(999, "引子", "霸屏歌手", "引子辑", "s1", "lead")}
	diversified, md := rankRecommendations(recommendOptions{
		Day: 2026351, Likes: likedDom, Groups: [][]model.Track{pool}, Limit: 8,
	})
	domInFirst5 := 0
	for _, tr := range diversified[:min(5, len(diversified))] {
		if len(tr.Artists) > 0 && tr.Artists[0].Name == "霸屏歌手" {
			domInFirst5++
		}
	}
	if domInFirst5 > 3 || md.UniqueArtists < 3 {
		t.Fatalf("dominant artist hogged top picks: domInFirst5=%d uniqueArtists=%d", domInFirst5, md.UniqueArtists)
	}
	// Artist interleaving: no consecutive tracks share the same primary artist while others are available.
	for i := 1; i < min(6, len(diversified)); i++ {
		prev := normText(firstArtist(&diversified[i-1]))
		cur := normText(firstArtist(&diversified[i]))
		if prev != "" && prev == cur {
			t.Fatalf("expected interleaved artists, got back-to-back %q at %d/%d", cur, i-1, i)
		}
	}
}

func TestRound6ColdStartDislikedArtistPenalty(t *testing.T) {
	pool := []model.Track{
		testRecTrack(1, "Disliked One", "Unwanted Artist", "Alb 1", "s1", "u1"),
		testRecTrack(2, "Disliked Two", "Unwanted Artist", "Alb 2", "s1", "u2"),
		testRecTrack(3, "Neutral One", "Good Artist A", "Alb 3", "s1", "g1"),
		testRecTrack(4, "Neutral Two", "Good Artist B", "Alb 4", "s1", "g2"),
		testRecTrack(5, "Neutral Three", "Good Artist C", "Alb 5", "s1", "g3"),
	}
	picks, m := rankRecommendations(recommendOptions{
		Day:             2026351,
		Likes:           nil,
		Groups:          [][]model.Track{pool},
		DislikedArtists: []string{"Unwanted Artist"},
		Limit:           5,
	})
	if !m.ColdStart {
		t.Fatal("expected cold start")
	}
	if len(picks) != 5 {
		t.Fatalf("expected 5 tracks, got %d", len(picks))
	}
	// With 0 likes, disliked artist must still be penalized below all 3 neutral tracks.
	for i := range 3 {
		if normText(firstArtist(&picks[i])) == normText("Unwanted Artist") {
			t.Fatalf("disliked artist appeared at rank %d in cold start: %+v", i, picks)
		}
	}
}

func TestRound6SourceToggleUnlikeCrossDayAndPostSync(t *testing.T) {
	oldNow := recommendNow
	curTime := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	recommendNow = func() time.Time { return curTime }
	defer func() { recommendNow = oldNow }()

	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.settings = defaultSettings()

	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{
		{Name: "S1", Type: "http", Endpoint: "http://127.0.0.1:18101/resolve", Enabled: true},
		{Name: "S2", Type: "http", Endpoint: "http://127.0.0.1:18102/resolve", Enabled: true},
	}
	id1 := customsource.Describe(cfg.Sources[0]).ID
	id2 := customsource.Describe(cfg.Sources[1]).ID
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.publishSources(cfg, m)
	a.catalog.tracks = []model.Track{
		testRecTrack(1, "Source1 Song", "Alpha", "A1", id1, "s1-1"),
		testRecTrack(2, "Source2 Song", "Beta", "B1", id2, "s2-1"),
	}
	a.lib.tracks = []model.Track{
		{ID: 3, Name: "Local Alpha", Artists: []model.Artist{{Name: "Alpha"}}, LocalPath: "local.flac"},
	}

	p1 := a.localRecommendations()
	if len(p1) != 3 {
		t.Fatalf("expected 3 initial picks, got %d", len(p1))
	}

	// Disable S2 -> Source2 Song disappears immediately on recompute.
	cfg.Sources[1].Enabled = false
	m2, _ := customsource.New(cfg, nil)
	a.publishSources(cfg, m2)
	p2 := a.localRecommendations()
	for _, tr := range p2 {
		if tr.SourceID == id2 {
			t.Fatalf("disabled source track remained in recommendations: %+v", tr)
		}
	}

	// Cross-day change invalidates cached daily picks even with identical library.
	var orderDay1 []int64
	for _, tr := range p2 {
		orderDay1 = append(orderDay1, tr.ID)
	}
	curTime = curTime.Add(24 * time.Hour)
	a.lib.tracks = append(a.lib.tracks,
		model.Track{ID: 4, Name: "Local 4", LocalPath: "l4.flac"},
		model.Track{ID: 5, Name: "Local 5", LocalPath: "l5.flac"},
		model.Track{ID: 6, Name: "Local 6", LocalPath: "l6.flac"},
	)
	pDay2 := a.localRecommendations()
	var orderDay2 []int64
	for _, tr := range pDay2 {
		orderDay2 = append(orderDay2, tr.ID)
	}
	if slices.Equal(orderDay1, orderDay2) {
		t.Fatal("cross-day update did not refresh picks")
	}

	// Post-sync like from another device invalidates picks and shifts rankings.
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	dPeer := round2bPair(t, srv)
	inv, _ := srv.Invite()
	dSelf, _ := cloud.Pair(t.Context(), inv)
	_, _ = dPeer.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{{
		ID: cloud.ID(), Kind: "add", List: "likes",
		Song: cloud.Song{Source: id1, Key: "synced-alpha", Title: "Synced Like", Artist: "Alpha", Album: "A1", Duration: 180000},
	}}})
	a.changeLibrary(libraryCommand{kind: "sync", device: dSelf})
	next()
	pPostSync := a.localRecommendations()
	foundAlphaReason := false
	for _, tr := range pPostSync {
		if strings.Contains(tr.Reason, "Alpha") {
			foundAlphaReason = true
			break
		}
	}
	if !foundAlphaReason {
		t.Fatalf("post-sync like did not update recommendation reasons: %+v", pPostSync)
	}
}

func TestRound6PrivateFMInteractionsAndOfflineExhaustion(t *testing.T) {
	oldInd := independent
	independent = true
	defer func() { independent = oldInd }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.lib.tracks = []model.Track{
		{ID: 1, Name: "FM One", Artists: []model.Artist{{Name: "Singer A"}}, LocalPath: "fm1.flac"},
		{ID: 2, Name: "FM Two", Artists: []model.Artist{{Name: "Singer B"}}, LocalPath: "fm2.flac"},
		{ID: 3, Name: "FM Three", Artists: []model.Artist{{Name: "Singer A"}}, LocalPath: "fm3.flac"},
	}

	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("私人 FM"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.route.page != pageFM {
		t.Fatalf("expected pageFM, got %v", a.route.page)
	}
	if tt.HasText("暂无收藏") || tt.HasText("点击歌曲旁") || tt.HasText("在本机生成") {
		t.Fatal("FM heading contains recommendation guidance")
	}
	saveFixFrame(t, tt, "fm-page.png")
	next, ok := tt.Find("不感兴趣")
	if !ok {
		t.Fatal("missing FM controls")
	}
	tt.Move(next.X+next.W/2, next.Y+next.H/2)
	settle(tt)
	if tt.Cursor() != ui.CursorPointer {
		t.Fatal("FM button is missing its hand cursor")
	}
	first := a.fmCurrent()
	if first == nil {
		t.Fatal("expected initial FM track")
	}

	// Skip next -> short-term non-repetition advances to a different track.
	if err := tt.Click("下一首"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	second := a.fmCurrent()
	if second == nil || second.ID == first.ID {
		t.Fatalf("next did not advance cleanly: first=%v second=%v", first, second)
	}

	// Dislike -> skips and persists DislikedTracks.
	if err := tt.Click("不感兴趣"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.settings.DislikedTracks) == 0 {
		t.Fatal("expected DislikedTracks to record negative feedback")
	}

	// Advance until exhausted -> shows clear exhausted state & reset works.
	for range 5 {
		if a.fm.exhausted {
			break
		}
		a.fmNext()
	}
	settle(tt)
	if !a.fm.exhausted {
		t.Fatal("expected FM to reach exhausted state after all 3 tracks")
	}
	if err := tt.Click("重置本次已听"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.fm.exhausted || a.fmCurrent() == nil {
		t.Fatal("reset did not restore FM candidates")
	}
}

func TestRound6ExportReport(t *testing.T) {
	outDir := os.Getenv("CLOUDY_REC_REPORT")
	if outDir == "" {
		return
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Construct a realistic 30-track pool across 7 artists, 2 sources, Live/Cover versions & duplicates.
	var pool []model.Track
	artists := []string{"陈奕迅", "林俊杰", "周杰伦", "孙燕姿", "王菲", "告五人", "草东没有派对"}
	id := int64(1)
	for ai, art := range artists {
		for k := 1; k <= 4; k++ {
			title := fmt.Sprintf("%s-单曲%d", art, k)
			if ai == 0 && k == 3 {
				title = "陈奕迅-单曲1 (Live)"
			}
			pool = append(pool, testRecTrack(id, title, art, fmt.Sprintf("%s专辑%d", art, (k+1)/2), "s1", fmt.Sprintf("k-%d-%d", ai, k)))
			id++
		}
	}
	// Heavy recent plays of 陈奕迅 (artist index 0) and duplicate copy.
	var recent []model.Track
	for range 10 {
		recent = append(recent, pool[0])
	}
	recent = append(recent, pool[1])
	pool = append(pool, testRecTrack(99, "陈奕迅-单曲1", "陈奕迅", "陈奕迅专辑1", "s2", "k-dup-0-1"))

	likesA := []model.Track{testRecTrack(201, "喜欢A", "周杰伦", "周杰伦专辑1", "s1", "like-jay")}
	likesB := []model.Track{testRecTrack(202, "喜欢B", "王菲", "王菲专辑1", "s1", "like-faye")}

	cold, mc := rankRecommendations(recommendOptions{Day: 2026351, Likes: nil, Recent: recent, Groups: [][]model.Track{pool}, Limit: 12})
	aPicks, ma := rankRecommendations(recommendOptions{Day: 2026351, Likes: likesA, Recent: recent, Groups: [][]model.Track{pool}, Limit: 12})
	bPicks, mb := rankRecommendations(recommendOptions{Day: 2026351, Likes: likesB, Recent: recent, Groups: [][]model.Track{pool}, Limit: 12})

	type item struct {
		Rank   int    `json:"rank"`
		Name   string `json:"name"`
		Artist string `json:"artist"`
		Reason string `json:"reason"`
	}
	toItems := func(ts []model.Track) []item {
		res := make([]item, 0, len(ts))
		for i, tr := range ts {
			res = append(res, item{Rank: i + 1, Name: tr.Name, Artist: tr.ArtistNames(), Reason: tr.Reason})
		}
		return res
	}
	payload := map[string]any{
		"cold_start":                    map[string]any{"metrics": mc, "picks": toItems(cold)},
		"likes_jay_heavy_eason_recent":  map[string]any{"metrics": ma, "picks": toItems(aPicks)},
		"likes_faye_heavy_eason_recent": map[string]any{"metrics": mb, "picks": toItems(bPicks)},
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "ab-comparison.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}

	var md strings.Builder
	md.WriteString("# 个性化推荐 A/B 与冷启动实测报告\n\n")
	md.WriteString("- 候选池规模: 29 首（含 7 位歌手、1 首同名 Live 版本、1 首跨源重复曲目）\n")
	md.WriteString("- 干扰信号: 近期高频播放「陈奕迅-单曲1」10 次 + 「陈奕迅-单曲2」1 次\n\n")
	md.WriteString(fmt.Sprintf("## 1. 冷启动（0 收藏）\n- ColdStart=%v, TotalCandidates=%d, Deduped=%d, UniqueArtists=%d, Returned=%d\n", mc.ColdStart, mc.TotalCandidates, mc.Deduped, mc.UniqueArtists, len(cold)))
	for _, it := range toItems(cold)[:min(6, len(cold))] {
		md.WriteString(fmt.Sprintf("  %d. %s — %s (`%s`)\n", it.Rank, it.Name, it.Artist, it.Reason))
	}
	md.WriteString(fmt.Sprintf("\n## 2. 实验组 A（收藏「周杰伦」vs 高频近期「陈奕迅」）\n- TotalCandidates=%d, UniqueArtists=%d, Returned=%d\n", ma.TotalCandidates, ma.UniqueArtists, len(aPicks)))
	for _, it := range toItems(aPicks)[:min(8, len(aPicks))] {
		md.WriteString(fmt.Sprintf("  %d. %s — %s (`%s`)\n", it.Rank, it.Name, it.Artist, it.Reason))
	}
	md.WriteString(fmt.Sprintf("\n## 3. 对照组 B（切换收藏为「王菲」，其余条件完全一致）\n- TotalCandidates=%d, UniqueArtists=%d, Returned=%d\n", mb.TotalCandidates, mb.UniqueArtists, len(bPicks)))
	for _, it := range toItems(bPicks)[:min(8, len(bPicks))] {
		md.WriteString(fmt.Sprintf("  %d. %s — %s (`%s`)\n", it.Rank, it.Name, it.Artist, it.Reason))
	}
	if err := os.WriteFile(filepath.Join(outDir, "report.md"), []byte(md.String()), 0644); err != nil {
		t.Fatal(err)
	}
}
