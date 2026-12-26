package app

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo"
)

func TestLazySessionWriterKeepsRestoredState(t *testing.T) {
	a := newTestApp()
	a.savedSession = "restored"
	a.resume.saved = "position"
	session, resume := a.writer().Wait()
	if session != a.savedSession || resume != a.resume.saved {
		t.Fatal("lost restored state before first write")
	}
}

func TestShortListDuration(t *testing.T) {
	for duration, want := range map[time.Duration]string{
		100 * time.Millisecond: "1 秒", 20 * time.Second: "20 秒", 59 * time.Second: "59 秒",
		time.Minute: "1 分钟", 3 * time.Minute: "3 分钟", time.Hour: "1 小时 0 分钟",
	} {
		if got := longTime(duration); got != want {
			t.Errorf("%v: %s, want %s", duration, got, want)
		}
	}
}

func TestMenuNavigationYieldedOnlyWhileEditing(t *testing.T) {
	a := newTestApp()
	items := []*mygo.MenuItem{
		{Accelerator: "CmdOrCtrl+Left"}, {Accelerator: "CmdOrCtrl+Right"}, {Accelerator: "CmdOrCtrl+,"},
	}
	a.keys.items = items
	check := func(arrows, settings bool) {
		t.Helper()
		a.syncMenuKeys()
		if items[0].IsEnabled() != arrows || items[1].IsEnabled() != arrows || items[2].IsEnabled() != settings {
			t.Fatalf("editing=%t paused=%t", a.editing, a.keys.paused)
		}
	}
	check(true, true)
	a.editing = true
	check(false, true)
	a.keys.paused = true
	check(false, false)
	a.keys.paused = false
	check(false, true)
	a.editing = false
	check(true, true)
}

func TestWakeKeepsPausedTrackAndRefreshesDiscovery(t *testing.T) {
	a := playerBarLayoutApp()
	a.outputList.at = time.Now()
	a.privateCloud.localServer.checkedAt = time.Now()
	before := a.pl.Current()
	a.refreshAfterWake()
	if before == nil || a.pl.Current() != before || a.pl.Playing() ||
		!a.outputList.at.IsZero() || !a.privateCloud.localServer.checkedAt.IsZero() {
		t.Fatal("wake changed playback or left the device list stale")
	}
}

func TestPlayingRowHonorsFileAndSourceIdentity(t *testing.T) {
	a := &app{}
	a.shownTracks = []model.Track{{ID: 1, LocalPath: "a.wav"}, {ID: 1, LocalPath: "b.wav"}, {ID: 1, SourceID: "radio", SourceKey: "one"}}
	a.trackRow = []int{1, 3, 4}
	cur := a.shownTracks[1]
	if a.playingTrackRow(&cur) != 3 {
		t.Fatal("located a different file")
	}
	a.shownTracks[1], a.shownTracks[2] = a.shownTracks[2], a.shownTracks[1]
	if a.playingTrackRow(&cur) != 4 {
		t.Fatal("cached a stale position after reordering")
	}
	if a.playingTrackRow(&a.shownTracks[1]) != 3 {
		t.Fatal("source track confused with a file")
	}
	if a.playingTrackRow(&model.Track{ID: 1, SourceID: "another"}) != -1 {
		t.Fatal("located an unrelated track")
	}
}

func BenchmarkLocatePlaying50k(b *testing.B) {
	a := catalogFixture(50000)
	a.shownTracks = a.lib.tracks
	a.trackRow = make([]int, len(a.shownTracks))
	last := len(a.shownTracks) - 1
	a.trackRow[last] = last + 1
	cur := &a.shownTracks[last]
	b.Run("scan", func(b *testing.B) {
		for range b.N {
			hit := -1
			for i, tr := range a.shownTracks {
				if tr.ID == cur.ID {
					hit = a.trackRow[i]
					break
				}
			}
			if hit != last+1 {
				b.Fatal(hit)
			}
		}
	})
	b.Run("same-list", func(b *testing.B) {
		if a.playingTrackRow(cur) != last+1 {
			b.Fatal("not found")
		}
		b.ResetTimer()
		for range b.N {
			if a.playingTrackRow(cur) != last+1 {
				b.Fatal("lost")
			}
		}
	})
}
