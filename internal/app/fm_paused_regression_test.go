package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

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

func TestFMEmptyLibraryVsFailedVsExhaustedAndUpcomingClick(t *testing.T) {
	// 1. Empty library (never listened) must NOT say "本轮已听完" or show "重置本次已听".
	a := syncTestApp(t)
	a.settings = defaultSettings()
	a.route = route{page: pageFM}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.fmPage(c)
		a.libraryDialog(c)
		a.paneToasts(c)
	}, 1100, 760)
	tt.Frame()
	if !tt.HasText("还没有可播放的歌曲") || !tt.HasText("添加文件夹") || !tt.HasText("导入音源") {
		t.Fatalf("empty FM missing onboarding state: %v", tt.Texts())
	}
	if tt.HasText("本轮已听完") || tt.HasText("重置本次已听") {
		t.Fatalf("empty FM falsely showed exhausted state: %v", tt.Texts())
	}

	// 2. Failed remote fetch shows error + Retry button.
	a.fm.err = "网络超时"
	tt.Frame()
	if !tt.HasText("暂时无法获取推荐歌曲") || !tt.HasText("重试") {
		t.Fatalf("failed FM missing retry UI: %v", tt.Texts())
	}

	// 3. Populated FM: "少听这位歌手" replaces trash-labeled button, offers undo, and clicking upcoming track plays it.
	a.fm.err = ""
	dir := t.TempDir()
	for i, spec := range []struct{ title, artist string }{
		{"Song One", "Singer Alpha"},
		{"Song Two", "Singer Beta"},
		{"Song Three", "Singer Gamma"},
	} {
		a.lib.tracks = append(a.lib.tracks, model.Track{
			ID:        int64(i + 1),
			Name:      spec.title,
			LocalPath: filepath.Join(dir, spec.title+".flac"),
			Artists:   []model.Artist{{Name: spec.artist}},
		})
	}
	a.fm.lastLibRev = -1
	a.fm.exhausted = false
	tt.Frame()

	if !tt.HasText("少听这位歌手") || tt.HasText("减少类似推荐") {
		t.Fatalf("expected updated less-artist label, got %v", tt.Texts())
	}
	if len(a.fm.queue) < 3 {
		t.Fatalf("expected 3 FM tracks, got %d", len(a.fm.queue))
	}
	target := a.fm.queue[2]
	if err := tt.Click(target.Name); err != nil {
		t.Fatalf("clicking upcoming FM track failed: %v", err)
	}
	tt.Frame()
	if cur := a.fmCurrent(); cur == nil || !cur.SameRecording(&target) {
		t.Fatalf("expected FM to jump to %q, got %+v", target.Name, cur)
	}

	// Clicking "少听这位歌手" records disliked artist and displays an undo toast.
	dislikedNorm := normText(target.Artists[0].Name)
	if err := tt.Click("少听这位歌手"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Contains(a.settings.DislikedArtists, dislikedNorm) {
		t.Fatalf("expected %q in DislikedArtists: %v", dislikedNorm, a.settings.DislikedArtists)
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("expected undo toast button after 少听这位歌手: %v (%v)", err, tt.Texts())
	}
	tt.Frame()
	if slices.Contains(a.settings.DislikedArtists, dislikedNorm) {
		t.Fatalf("undo did not remove %q from DislikedArtists: %v", dislikedNorm, a.settings.DislikedArtists)
	}
}
