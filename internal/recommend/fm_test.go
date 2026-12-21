package recommend

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func fmLocalTracks(names ...string) []model.Track {
	out := make([]model.Track, 0, len(names))
	for i, name := range names {
		out = append(out, model.Track{
			ID:        int64(i + 1),
			Name:      name,
			LocalPath: fmt.Sprintf("%s.wav", name),
			Artists:   []model.Artist{{Name: "Artist-" + name}},
		})
	}
	return out
}

func fmInput(tracks []model.Track, libRev, srcRev int, dislikedTracks, dislikedArtists []string, pq []model.Track, cur *model.Track) FMEnsureInput {
	return FMEnsureInput{
		Daily: DailyInput{
			Day:             2026351,
			Groups:          [][]model.Track{tracks},
			EnabledSources:  map[string]bool{},
			StrictLossless:  true,
			DislikedTracks:  dislikedTracks,
			DislikedArtists: dislikedArtists,
		},
		LibRev:        libRev,
		SrcRev:        srcRev,
		PlayerQueue:   pq,
		PlayerCurrent: cur,
	}
}

func TestFMNormalPausedTrackDoesNotConsumeCandidates(t *testing.T) {
	tracks := fmLocalTracks("alpha", "beta")
	var fm FMState
	pool := fm.Candidates(DailyInput{
		Day:            2026351,
		Groups:         [][]model.Track{tracks},
		EnabledSources: map[string]bool{},
		StrictLossless: true,
	}, 0)
	if len(pool) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(pool))
	}

	// Simulate normal non-FM queue paused on candidate #2.
	nonFMQueue := []model.Track{pool[1]}
	in := fmInput(tracks, 1, 1, nil, nil, nonFMQueue, &pool[1])
	fm.Ensure(in)
	fm.Ensure(in)

	if fm.Index != 0 || fm.Seen[TrackRecKey(&pool[0])] {
		t.Fatalf("non-FM paused track wrongly consumed candidate 0: index=%d seen0=%v", fm.Index, fm.Seen[TrackRecKey(&pool[0])])
	}

	// Dislike candidate 0 -> candidate 1 must still be available and become current.
	disliked, _, added := fm.DislikeCurrent(nil, 500)
	if !added {
		t.Fatal("expected dislike to record track")
	}
	fm.Ensure(fmInput(tracks, 1, 1, disliked, nil, nonFMQueue, &pool[1]))
	cur := fm.Current()
	if cur == nil || !cur.SameRecording(&pool[1]) {
		t.Fatalf("expected second track %s after 1 dislike, got %+v", pool[1].Name, cur)
	}
}

func TestFMFollowsActiveQueueAndStopsOnNormalQueue(t *testing.T) {
	tracks := fmLocalTracks("t1", "t2", "t3")
	var fm FMState
	fm.Ensure(fmInput(tracks, 1, 1, nil, nil, nil, nil))
	first := fm.Current()
	if first == nil || len(fm.Queue) != 3 {
		t.Fatalf("expected 3 FM candidates, got %d", len(fm.Queue))
	}
	second := fm.Queue[1]
	third := fm.Queue[2]

	// Start FM playback.
	toggle, pq := fm.PlayCurrent(nil, nil)
	if toggle || len(pq) != 3 {
		t.Fatalf("expected PlayCurrent to return 3 tracks without toggle, got toggle=%v len=%d", toggle, len(pq))
	}
	if !fm.IsFollowing(pq) {
		t.Fatal("expected FM to follow active FM queue")
	}

	// Pressing play again while following current track toggles play/pause.
	if toggle, _ := fm.PlayCurrent(pq, first); !toggle {
		t.Fatal("expected PlayCurrent on active current track to toggle")
	}

	// Player advances to second track -> SyncWithPlayer follows and marks first seen.
	fm.Ensure(fmInput(tracks, 1, 1, nil, nil, pq, &second))
	if cur := fm.Current(); cur == nil || !cur.SameRecording(&second) {
		t.Fatalf("FM did not follow active queue advance: got %+v want %s", cur, second.Name)
	}
	if !fm.Seen[TrackRecKey(first)] {
		t.Fatal("expected passed FM track to be marked seen")
	}

	// Library revision bumps (e.g. user liked current track) -> current track is preserved.
	fm.Ensure(fmInput(tracks, 2, 1, nil, nil, pq, &second))
	if cur := fm.Current(); cur == nil || !cur.SameRecording(&second) {
		t.Fatalf("liking current track lost current track: got %+v want %s", cur, second.Name)
	}

	// Player switches to a normal queue containing third track -> FM stops following.
	normalQueue := []model.Track{third}
	if fm.IsFollowing(normalQueue) {
		t.Fatal("FM should stop following when player switches to normal queue")
	}
	fm.Ensure(fmInput(tracks, 2, 1, nil, nil, normalQueue, &third))
	if cur := fm.Current(); cur == nil || !cur.SameRecording(&second) {
		t.Fatalf("normal queue playback wrongly jumped FM past %s to %+v", second.Name, cur)
	}

	// Less-artist on second -> moves to third without exhausting.
	dislikedArtists, artNorm, _, added := fm.LessArtistCurrent(nil)
	if !added || artNorm == "" {
		t.Fatal("expected LessArtistCurrent to record normalized artist")
	}
	fm.Ensure(fmInput(tracks, 2, 1, nil, dislikedArtists, normalQueue, &third))
	if cur := fm.Current(); cur == nil || !cur.SameRecording(&third) {
		t.Fatalf("expected third track after LessArtistCurrent, got %+v", cur)
	}

	// Skipping last track exhausts FM, then ResetSession restores candidates.
	nextTracks, needSearch := fm.Next(fmInput(tracks, 2, 1, nil, dislikedArtists, normalQueue, &third))
	if len(nextTracks) != 0 || !needSearch || !fm.Exhausted {
		t.Fatalf("expected FM exhaustion on last skip: tracks=%d needSearch=%v exhausted=%v", len(nextTracks), needSearch, fm.Exhausted)
	}
	fm.ResetSession()
	fm.Ensure(fmInput(tracks, 2, 1, nil, dislikedArtists, nil, nil))
	if fm.Exhausted || fm.Current() == nil {
		t.Fatal("expected ResetSession to restore FM candidates")
	}
}

func TestFMEmptyLibraryVsSourceErrorVsExhaustedVsLoading(t *testing.T) {
	var fm FMState

	// 1. Empty library (never listened) -> FMStatusEmpty, NOT FMStatusExhausted.
	fm.Ensure(fmInput(nil, 1, 1, nil, nil, nil, nil))
	if got := fm.Status(false, false); got != FMStatusEmpty {
		t.Fatalf("empty library status = %v, want FMStatusEmpty", got)
	}

	// 2. Loading states override empty/error.
	if got := fm.Status(true, false); got != FMStatusLoading {
		t.Fatalf("sourcesLoading status = %v, want FMStatusLoading", got)
	}
	if got := fm.Status(false, true); got != FMStatusLoading {
		t.Fatalf("catalogListing with 0 seen status = %v, want FMStatusLoading", got)
	}

	// 3. Source error -> FMStatusError.
	fm.Err = "网络超时"
	if got := fm.Status(false, false); got != FMStatusError {
		t.Fatalf("error status = %v, want FMStatusError", got)
	}

	// 4. Ready state when tracks are present.
	fm.Retry()
	tracks := fmLocalTracks("s1", "s2")
	fm.Ensure(fmInput(tracks, 1, 1, nil, nil, nil, nil))
	if got := fm.Status(false, false); got != FMStatusReady {
		t.Fatalf("populated status = %v, want FMStatusReady", got)
	}

	// 5. Exhausted after listening through all tracks -> FMStatusExhausted.
	fm.Next(fmInput(tracks, 1, 1, nil, nil, nil, nil))
	fm.Next(fmInput(tracks, 1, 1, nil, nil, nil, nil))
	if got := fm.Status(false, false); got != FMStatusExhausted {
		t.Fatalf("exhausted status = %v, want FMStatusExhausted", got)
	}
}

func TestFMJumpToUpcomingAndDislikeCap(t *testing.T) {
	tracks := fmLocalTracks("a", "b", "c", "d", "e")
	var fm FMState
	fm.Ensure(fmInput(tracks, 1, 1, nil, nil, nil, nil))

	up := fm.Upcoming(3)
	if len(up) != 3 {
		t.Fatalf("expected 3 upcoming tracks, got %d", len(up))
	}

	target := fm.Queue[2]
	q0 := fm.Queue[0]
	q1 := fm.Queue[1]
	played := fm.JumpTo(2)
	if len(played) != 3 || !played[0].SameRecording(&target) {
		t.Fatalf("unexpected JumpTo result: len=%d", len(played))
	}
	if !fm.Seen[TrackRecKey(&q0)] || !fm.Seen[TrackRecKey(&q1)] || !fm.Seen[TrackRecKey(&target)] {
		t.Fatal("JumpTo must mark skipped and target tracks seen")
	}

	// Dislike cap enforcement.
	existing := []string{"k1", "k2"}
	updated, rk, added := fm.DislikeCurrent(existing, 2)
	if !added || len(updated) != 2 || updated[1] != rk {
		t.Fatalf("unexpected capped dislikes: %v (rk=%q added=%v)", updated, rk, added)
	}
	// Duplicate dislike does not re-add.
	_, _, addedAgain := fm.DislikeCurrent(updated, 2)
	if addedAgain {
		t.Fatal("duplicate dislike should return added=false")
	}
}

func TestFMSearchGenerationCancellationAndCooldown(t *testing.T) {
	var fm FMState
	t0 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	if !fm.CanStartSearch(t0, 30*time.Second) {
		t.Fatal("expected initial search to be allowed")
	}

	ctx, cancel := context.WithCancel(context.Background())
	gen := fm.BeginSearch(t0, cancel)
	if !fm.Searching || gen != 1 {
		t.Fatalf("unexpected BeginSearch state: searching=%v gen=%d", fm.Searching, gen)
	}
	if fm.CanStartSearch(t0.Add(time.Minute), 30*time.Second) {
		t.Fatal("should not start another search while searching")
	}

	// Cancel search invalidates gen and cancels context.
	fm.CancelSearch()
	if ctx.Err() == nil || fm.Searching || fm.Gen == gen {
		t.Fatal("CancelSearch did not cancel context or advance generation")
	}
	// Late callback with old gen must be ignored.
	if fm.FinishSearch(gen, "stale error") {
		t.Fatal("stale FinishSearch should return false")
	}
	if fm.Err != "" {
		t.Fatalf("stale FinishSearch mutated Err: %q", fm.Err)
	}

	// Cooldown blocks immediate re-search until Retry or 30s elapsed.
	if fm.CanStartSearch(t0.Add(10*time.Second), 30*time.Second) {
		t.Fatal("cooldown should block search after 10s")
	}
	if !fm.CanStartSearch(t0.Add(30*time.Second), 30*time.Second) {
		t.Fatal("search should be allowed after 30s cooldown")
	}

	// Retry clears cooldown immediately.
	fm.Retry()
	if !fm.CanStartSearch(t0.Add(1*time.Second), 30*time.Second) {
		t.Fatal("Retry should clear search cooldown")
	}
}

func TestFMSourcesChangedLocalVsMixed(t *testing.T) {
	localTrack := model.Track{Name: "Local", LocalPath: "fixture.flac"}
	remoteTrack := model.Track{Name: "Remote", SourceID: "retired"}

	// Local-only queue keeps following and preserves local current track.
	localFM := FMState{
		Active:      true,
		PlayerQueue: []model.Track{localTrack},
		Queue:       []model.Track{localTrack, remoteTrack},
	}
	localFM.SourcesChanged()
	if !localFM.Active || len(localFM.PlayerQueue) != 1 || len(localFM.Queue) != 1 || localFM.Queue[0].LocalPath != "fixture.flac" {
		t.Fatalf("local-only FM should preserve follow and local track: %+v", localFM)
	}

	// Mixed queue detaches following.
	mixedFM := FMState{
		Active:      true,
		PlayerQueue: []model.Track{localTrack, remoteTrack},
		Queue:       []model.Track{remoteTrack},
	}
	mixedFM.SourcesChanged()
	if mixedFM.Active || mixedFM.PlayerQueue != nil || mixedFM.Queue != nil {
		t.Fatalf("mixed FM should detach and clear remote queue: %+v", mixedFM)
	}
}

func TestFMPickSearchArtistAndMergeCatalogTracks(t *testing.T) {
	likes := []model.Track{
		{Artists: []model.Artist{{Name: "未知歌手"}}},
		{Artists: []model.Artist{{Name: "   "}}},
		{Artists: []model.Artist{{Name: " 周杰伦 "}}},
	}
	if got := PickSearchArtist(likes); got != "周杰伦" {
		t.Fatalf("PickSearchArtist = %q, want 周杰伦", got)
	}

	existing := []model.Track{makeTestTrack(1, "A", "Art", "Alb", "s1", "k1")}
	incoming := []model.Track{
		makeTestTrack(1, "A", "Art", "Alb", "s1", "k1"),
		makeTestTrack(2, "B", "Art", "Alb", "s1", "k2"),
	}
	merged, added := MergeCatalogTracks(existing, incoming)
	if !added || len(merged) != 2 || !slices.Equal([]int64{merged[0].ID, merged[1].ID}, []int64{1, 2}) {
		t.Fatalf("unexpected MergeCatalogTracks result: added=%v len=%d", added, len(merged))
	}
	_, added2 := MergeCatalogTracks(merged, incoming)
	if added2 {
		t.Fatal("duplicate merge should report added=false")
	}
}
