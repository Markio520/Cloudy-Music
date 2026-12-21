package recommend

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func makeTestTrack(id int64, title, artist, album, source, key string) model.Track {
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

func TestDailySeedDeterministicAndNowFallback(t *testing.T) {
	ts := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	seed := DailySeed(ts)
	if seed != 2026*1000+ts.YearDay() {
		t.Fatalf("unexpected seed: %d", seed)
	}
	pool := []model.Track{
		makeTestTrack(1, "One", "Artist A", "Alb 1", "s1", "k1"),
		makeTestTrack(2, "Two", "Artist B", "Alb 2", "s1", "k2"),
		makeTestTrack(3, "Three", "Artist C", "Alb 3", "s1", "k3"),
	}
	byDay := RankDailyTracks(DailyInput{Day: seed, Groups: [][]model.Track{pool}, Limit: 3})
	byNow := RankDailyTracks(DailyInput{Now: ts, Groups: [][]model.Track{pool}, Limit: 3})
	if len(byDay) != 3 || len(byNow) != 3 {
		t.Fatalf("expected 3 tracks, got %d / %d", len(byDay), len(byNow))
	}
	for i := range byDay {
		if byDay[i].ID != byNow[i].ID {
			t.Fatalf("Now fallback diverged at %d: %d vs %d", i, byDay[i].ID, byNow[i].ID)
		}
	}
}

func TestDailyRotationStableAndChangesAcrossDays(t *testing.T) {
	var tracks []model.Track
	artists := []string{"Artist A", "Artist B", "Artist C", "Artist D"}
	for i := range 48 {
		tracks = append(tracks, model.Track{
			ID:        int64(i + 1),
			Name:      fmt.Sprintf("Song %d", i+1),
			Artists:   []model.Artist{{Name: artists[i%len(artists)]}},
			Album:     model.Album{Name: fmt.Sprintf("Album %d", i%6)},
			LocalPath: fmt.Sprintf("track-%d.flac", i),
		})
	}
	ids := func(day int, likes, recent []model.Track) []int64 {
		var out []int64
		for _, tr := range RankDailyTracks(DailyInput{
			Day:            day,
			Likes:          likes,
			Recent:         recent,
			Groups:         [][]model.Track{tracks},
			StrictLossless: true,
			Limit:          30,
		}) {
			out = append(out, tr.ID)
		}
		return out
	}

	// Cold start rotation.
	d1 := ids(150, nil, nil)
	if len(d1) != 30 || !slices.Equal(d1, ids(150, nil, nil)) || slices.Equal(d1, ids(151, nil, nil)) {
		t.Fatal("cold-start daily rotation is missing or unstable")
	}

	// Personalized rotation with likes + recent.
	likes := []model.Track{{
		ID:        999,
		Name:      "Seed Like",
		Artists:   []model.Artist{{Name: "Artist A"}},
		Album:     model.Album{Name: "Album 0"},
		LocalPath: "seed.flac",
	}}
	p1 := ids(2026350, likes, tracks[:6])
	if !slices.Equal(p1, ids(2026350, likes, tracks[:6])) {
		t.Fatal("personalized same-day picks must be deterministic")
	}
	rotated := false
	for d := 2026351; d <= 2026355; d++ {
		if !slices.Equal(p1, ids(d, likes, tracks[:6])) {
			rotated = true
			break
		}
	}
	if !rotated {
		t.Fatal("personalized daily picks did not rotate across days")
	}
}

func TestLikesDriveRecommendationsOverHeavyRecent(t *testing.T) {
	candidates := []model.Track{
		makeTestTrack(1, "Alpha One", "Artist A", "Alb A", "s1", "a1"),
		makeTestTrack(2, "Alpha Two", "Artist A", "Alb A2", "s1", "a2"),
		makeTestTrack(3, "Alpha Collab", "Guest X / Artist A", "Collab", "s1", "a3"),
		makeTestTrack(4, "Beta One", "Artist B", "Alb B", "s1", "b1"),
		makeTestTrack(5, "Beta Two", "Artist B", "Alb B2", "s1", "b2"),
		makeTestTrack(6, "Gamma One", "Artist C", "Alb C", "s1", "c1"),
		makeTestTrack(7, "Gamma SameAlbum", "Other Z", "GammaLikedAlbum", "s1", "c2"),
		makeTestTrack(8, "Delta Neutral", "Artist D", "Alb D", "s1", "d1"),
	}
	var heavyRecent []model.Track
	for range 12 {
		heavyRecent = append(heavyRecent, makeTestTrack(4, "Beta One", "Artist B", "Alb B", "s1", "b1"))
	}
	heavyRecent = append(heavyRecent, makeTestTrack(5, "Beta Two", "Artist B", "Alb B2", "s1", "b2"))

	likesA := []model.Track{makeTestTrack(101, "Liked A", "Artist A", "Alb A", "s1", "la")}
	likesC := []model.Track{makeTestTrack(102, "Liked C", "Artist C", "GammaLikedAlbum", "s1", "lc")}

	picksA, mA := RankDaily(DailyInput{
		Day: 2026351, Likes: likesA, Recent: heavyRecent, Groups: [][]model.Track{candidates}, Limit: 5,
	})
	picksC, mC := RankDaily(DailyInput{
		Day: 2026351, Likes: likesC, Recent: heavyRecent, Groups: [][]model.Track{candidates}, Limit: 5,
	})
	if mA.ColdStart || mC.ColdStart {
		t.Fatalf("expected personalized mode, got %+v %+v", mA, mC)
	}
	if len(picksA) == 0 || (!strings.Contains(picksA[0].Artists[0].Name, "Artist A") && !strings.Contains(picksA[0].Reason, "Artist A")) {
		t.Fatalf("expected Artist A to lead picksA over heavy recent B, got %+v", picksA[0])
	}
	if len(picksC) == 0 || (picksC[0].Name != "Gamma SameAlbum" && !strings.Contains(picksC[0].Reason, "Artist C")) {
		t.Fatalf("expected Artist C / same album to lead picksC, got %+v", picksC[0])
	}
	if picksA[0].Name == picksC[0].Name {
		t.Fatalf("different likes produced identical top pick %q", picksA[0].Name)
	}
}

func TestColdStartHomonymVersionsAndDiversity(t *testing.T) {
	pool := []model.Track{
		makeTestTrack(1, "同名曲", "歌手甲", "专辑1", "s1", "k1"),
		makeTestTrack(2, "同名曲", "歌手乙", "专辑2", "s1", "k2"),
		makeTestTrack(3, "同名曲 (Live)", "歌手甲", "现场辑", "s1", "k3"),
		makeTestTrack(4, "同名曲 (Cover)", "歌手甲", "翻唱辑", "s1", "k4"),
		// Duplicate copy of k1 from second source: must deduplicate.
		makeTestTrack(5, "同名曲", "歌手甲", "专辑1", "s2", "k1-dup"),
	}
	for i := range 8 {
		pool = append(pool, makeTestTrack(int64(100+i), fmt.Sprintf("霸屏 %d", i), "霸屏歌手", "连发", "s1", fmt.Sprintf("dom-%d", i)))
	}
	pool = append(pool,
		makeTestTrack(201, "多样化 1", "歌手丙", "专辑3", "s1", "v1"),
		makeTestTrack(202, "多样化 2", "歌手丁", "专辑4", "s1", "v2"),
	)

	cold, mc := RankDaily(DailyInput{Day: 2026351, Groups: [][]model.Track{pool}, Limit: 20})
	if !mc.ColdStart {
		t.Fatal("expected cold start flag")
	}
	for _, tr := range cold {
		if strings.Contains(tr.Reason, "因为你喜欢") {
			t.Fatalf("cold start falsely claimed personalization: %q", tr.Reason)
		}
	}
	counts := make(map[string]int)
	for _, tr := range cold {
		counts[tr.Name+"|"+tr.ArtistNames()]++
	}
	for _, want := range []string{"同名曲|歌手甲", "同名曲|歌手乙", "同名曲 (Live)|歌手甲", "同名曲 (Cover)|歌手甲"} {
		if counts[want] != 1 {
			t.Fatalf("homonym/version dedup mismatch for %q: count=%d", want, counts[want])
		}
	}

	likedDom := []model.Track{makeTestTrack(999, "引子", "霸屏歌手", "引子辑", "s1", "lead")}
	diversified, md := RankDaily(DailyInput{Day: 2026351, Likes: likedDom, Groups: [][]model.Track{pool}, Limit: 8})
	domInFirst5 := 0
	for _, tr := range diversified[:min(5, len(diversified))] {
		if len(tr.Artists) > 0 && tr.Artists[0].Name == "霸屏歌手" {
			domInFirst5++
		}
	}
	if domInFirst5 > 3 || md.UniqueArtists < 3 {
		t.Fatalf("dominant artist hogged top picks: domInFirst5=%d uniqueArtists=%d", domInFirst5, md.UniqueArtists)
	}
	for i := 1; i < min(6, len(diversified)); i++ {
		prev := NormText(diversified[i-1].Artists[0].Name)
		cur := NormText(diversified[i].Artists[0].Name)
		if prev != "" && prev == cur {
			t.Fatalf("expected interleaved artists, got back-to-back %q at %d/%d", cur, i-1, i)
		}
	}
}

func TestNegativeFeedbackDislikedTracksAndArtists(t *testing.T) {
	t1 := makeTestTrack(1, "Disliked Track", "Good Artist A", "Alb 1", "s1", "u1")
	t2 := makeTestTrack(2, "Bad Artist One", "Unwanted Artist", "Alb 2", "s1", "u2")
	t3 := makeTestTrack(3, "Bad Artist Two", "Unwanted Artist", "Alb 3", "s1", "u3")
	t4 := makeTestTrack(4, "Neutral One", "Good Artist B", "Alb 4", "s1", "g1")
	t5 := makeTestTrack(5, "Neutral Two", "Good Artist C", "Alb 5", "s1", "g2")
	t6 := makeTestTrack(6, "Excluded Session", "Good Artist D", "Alb 6", "s1", "g3")

	picks, m := RankDaily(DailyInput{
		Day:             2026351,
		Groups:          [][]model.Track{{t1, t2, t3, t4, t5, t6}},
		DislikedTracks:  []string{TrackRecKey(&t1)},
		DislikedArtists: []string{"Unwanted Artist"},
		ExcludeKeys:     map[string]bool{TrackRecKey(&t6): true},
		Limit:           10,
	})
	if !m.ColdStart {
		t.Fatal("expected cold start")
	}
	if len(picks) != 4 {
		t.Fatalf("expected 4 tracks after exclusions, got %d", len(picks))
	}
	for _, tr := range picks {
		if tr.ID == t1.ID || tr.ID == t6.ID {
			t.Fatalf("excluded/disliked track leaked into picks: %+v", tr)
		}
	}
	// Neutral tracks must rank ahead of disliked artist even in cold start.
	for i := range 2 {
		if NormText(picks[i].Artists[0].Name) == NormText("Unwanted Artist") {
			t.Fatalf("disliked artist appeared at rank %d: %+v", i, picks)
		}
	}
}

func TestSourceAvailabilityAndLosslessPreference(t *testing.T) {
	flac := model.Track{ID: 1, Name: "FLAC", LocalPath: "a.flac"}
	wav := model.Track{ID: 2, Name: "WAV", LocalPath: "b.wav"}
	mp3 := model.Track{ID: 3, Name: "MP3", LocalPath: "c.mp3"}
	txt := model.Track{ID: 4, Name: "TXT", LocalPath: "d.txt"}
	remoteEnabled := model.Track{ID: 5, Name: "R1", SourceID: "s1", SourceKey: "k1"}
	remoteDisabled := model.Track{ID: 6, Name: "R2", SourceID: "s2", SourceKey: "k2"}
	pinnedDisabled := model.Track{ID: 7, Name: "R3", SourceID: "s1", PinnedSource: "s2", SourceKey: "k3"}
	candEnabled := model.Track{ID: 8, Name: "R4", SourceID: "s2", SourceKey: "k4", Candidates: []customsource.Candidate{{SourceID: "s1", Key: "k4"}}}
	deviceFile := model.Track{ID: 9, Name: "Dev", SourceID: "device-file", SourceKey: "k5"}
	legacyID := model.Track{ID: 10, Name: "Legacy", SourceID: "legacy-id", SourceKey: "k6"}

	enabled := map[string]bool{"s1": true}

	if !IsPlayableCandidate(&flac, enabled, true) || !IsPlayableCandidate(&wav, enabled, true) {
		t.Fatal("lossless local files should be playable in strict lossless mode")
	}
	if IsPlayableCandidate(&mp3, enabled, true) {
		t.Fatal("mp3 should be rejected in strict lossless mode")
	}
	if !IsPlayableCandidate(&mp3, enabled, false) {
		t.Fatal("mp3 should be playable when strict lossless is false")
	}
	if IsPlayableCandidate(&txt, enabled, false) {
		t.Fatal("non-audio file should never be playable")
	}
	if !IsPlayableCandidate(&remoteEnabled, enabled, true) {
		t.Fatal("enabled remote source should be playable")
	}
	if IsPlayableCandidate(&remoteDisabled, enabled, true) {
		t.Fatal("disabled remote source should be rejected")
	}
	if IsPlayableCandidate(&pinnedDisabled, enabled, true) {
		t.Fatal("disabled pinned source should be rejected")
	}
	if !IsPlayableCandidate(&candEnabled, enabled, true) {
		t.Fatal("track with enabled candidate source should be playable")
	}
	if IsPlayableCandidate(&deviceFile, enabled, false) || IsPlayableCandidate(&legacyID, enabled, false) {
		t.Fatal("device-file and legacy-id without LocalPath should be rejected")
	}
	if !IsPlayableCandidate(&remoteDisabled, nil, true) {
		t.Fatal("nil enabled map should accept remote tracks")
	}
}

func TestNormalizationAndVersionHelpers(t *testing.T) {
	if got := NormText("  周杰伦 · Jay-Chou_（Live） "); got != "周杰伦jaychou(live)" {
		t.Fatalf("unexpected NormText: %q", got)
	}
	cases := []struct {
		name string
		tag  string
	}{
		{"Song (Live)", "live"},
		{"Song 翻唱", "cover"},
		{"Song DJ Remix", "remix"},
		{"Song 不插电", "acoustic"},
		{"Song (伴奏)", "inst"},
		{"Song", "original"},
	}
	for _, tc := range cases {
		tr := &model.Track{Name: tc.name}
		if got := TrackVersionTag(tr); got != tc.tag {
			t.Fatalf("TrackVersionTag(%q) = %q, want %q", tc.name, got, tc.tag)
		}
	}
	emptyTitle := &model.Track{ID: 42, SourceID: "s1", SourceKey: "k42"}
	if got := TrackRecKey(emptyTitle); !strings.HasPrefix(got, "id:") {
		t.Fatalf("expected id: fallback for empty title, got %q", got)
	}
}

func BenchmarkRankDaily(b *testing.B) {
	const total = 500
	pool := make([]model.Track, 0, total)
	for i := range total {
		art := fmt.Sprintf("Artist %d", i%40)
		alb := fmt.Sprintf("Album %d", i%80)
		pool = append(pool, makeTestTrack(int64(i+1), fmt.Sprintf("Track %d", i+1), art, alb, "s1", fmt.Sprintf("k-%d", i+1)))
	}
	likes := pool[:10]
	recent := pool[10:40]
	in := DailyInput{
		Day:             2026351,
		Likes:           likes,
		Recent:          recent,
		Groups:          [][]model.Track{pool},
		EnabledSources:  map[string]bool{"s1": true},
		DislikedArtists: []string{"Artist 39"},
		Limit:           30,
	}
	b.ResetTimer()
	for range b.N {
		tracks, _ := RankDaily(in)
		if len(tracks) != 30 {
			b.Fatalf("expected 30 tracks, got %d", len(tracks))
		}
	}
}
