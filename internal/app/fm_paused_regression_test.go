package app

import (
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

func TestFMPausedNonFMTrackDoesNotConsumeCandidates(t *testing.T) {
	a := syncTestApp(t)
	dir := t.TempDir()
	for i, name := range []string{"alpha", "beta"} {
		a.lib.tracks = append(a.lib.tracks, model.Track{
			ID:        int64(i + 1),
			Name:      name,
			LocalPath: filepath.Join(dir, name+".wav"),
			Artists:   []model.Artist{{Name: "Artist-" + name}},
		})
	}
	pool := a.fmCandidates(0)
	if len(pool) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(pool))
	}

	// Simulate normal non-FM queue paused on candidate #2 (index 1).
	if !a.pl.Restore(player.Session{Queue: []model.Track{pool[1]}, Order: []int{0}, At: 0}) {
		t.Fatal("failed to restore non-FM paused session")
	}

	a.fmEnsure()
	a.fmEnsure()
	if a.fm.index != 0 || a.fm.seen[trackRecKey(&pool[0])] {
		t.Fatalf("non-FM paused track wrongly consumed candidate 0: index=%d seen0=%v", a.fm.index, a.fm.seen[trackRecKey(&pool[0])])
	}

	// Dislike candidate 0 once -> candidate 1 must still be available and become current!
	a.fmDislikeCurrent()
	cur := a.fmCurrent()
	if cur == nil || !cur.SameRecording(&pool[1]) {
		t.Fatalf("expected second track %s after 1 dislike, got %+v", pool[1].Name, cur)
	}
}

func TestFMFollowsActiveFMQueueAndStopsWhenNormalQueuePlays(t *testing.T) {
	a := syncTestApp(t)
	dir := t.TempDir()
	for i, name := range []string{"t1", "t2", "t3"} {
		a.lib.tracks = append(a.lib.tracks, model.Track{
			ID:        int64(i + 1),
			Name:      name,
			LocalPath: filepath.Join(dir, name+".wav"),
			Artists:   []model.Artist{{Name: "Artist-" + name}},
		})
	}

	// Start FM playback: player now actively follows this FM queue.
	first := a.fmCurrent()
	if first == nil || len(a.fm.queue) != 3 {
		t.Fatalf("expected 3 FM candidates, got %d", len(a.fm.queue))
	}
	second := a.fm.queue[1]
	third := a.fm.queue[2]
	a.fmPlayCurrent()
	if !a.fmPlayerFollowing() {
		t.Fatal("expected player to follow FM queue after fmPlayCurrent")
	}

	// Simulate player bar Next() / natural advance to second track.
	a.pl.Next()
	a.fmEnsure()
	if cur := a.fmCurrent(); cur == nil || !cur.SameRecording(&second) {
		t.Fatalf("FM did not follow active FM queue advance: got %+v want %s", cur, second.Name)
	}
	if !a.fm.seen[trackRecKey(first)] {
		t.Fatal("expected passed FM track to be marked seen")
	}

	// User likes current track -> library revision bumps, current track must be preserved.
	a.library.revision++
	a.fmEnsure()
	if cur := a.fmCurrent(); cur == nil || !cur.SameRecording(&second) {
		t.Fatalf("liking current FM track lost current track: got %+v want %s", cur, second.Name)
	}

	// User switches to a normal queue containing third track -> FM must stop following!
	a.playList([]model.Track{third}, false)
	if a.fmPlayerFollowing() {
		t.Fatal("FM should not claim to follow a non-FM normal queue")
	}
	a.fmEnsure()
	if cur := a.fmCurrent(); cur == nil || !cur.SameRecording(&second) {
		t.Fatalf("normal queue playback wrongly jumped FM past %s to %+v", second.Name, cur)
	}

	// Less-similar artist on second -> moves to third without exhausting.
	a.fmLessArtistCurrent()
	if cur := a.fmCurrent(); cur == nil || !cur.SameRecording(&third) {
		t.Fatalf("expected third track after fmLessArtistCurrent, got %+v", cur)
	}

	// Continuous skip exhausts, then reset restores candidates cleanly.
	a.fmNext()
	if !a.fm.exhausted {
		t.Fatal("expected FM exhausted after skipping last candidate")
	}
	a.fmResetSession()
	if a.fm.exhausted || a.fmCurrent() == nil {
		t.Fatal("expected FM reset to restore candidates")
	}
}
