package app

import (
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Valid remote metadata can arrive while an offline device has the same
// recording quarantined. Keep its local data once and advance the cursor.
func TestRepairQuarantineCollision(t *testing.T) {
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	s, da := round2Cloud(t)
	db := round2bPair(t, s)
	good := round2bTrack("shared")
	bad := good
	bad.Name = strings.Repeat("x", 4097)
	bad.CustomLyrics = "offline"
	round2Like(t, b, bad)
	if _, e := syncLibrary(b, db); e == nil {
		t.Fatal("expected quarantine")
	}
	round2Like(t, a, good)
	repairSync(t, a, da)
	repairSync(t, b, db)
	round2Like(t, a, round2bTrack("next"))
	repairSync(t, a, da)
	for range 2 {
		got := round2bFindList(repairSync(t, b, db), "我喜欢的音乐")
		if got == nil || len(got.Tracks) != 2 || got.Tracks[0].SourceKey != "next" || got.Tracks[1].CustomLyrics != "offline" || round2State(t, b).Revision != 2 {
			t.Fatal("lost or duplicated a song")
		}
	}
	round2Like(t, b, bad)
	repairSync(t, b, db)
	repairSync(t, a, da)
	if round2LikedN(t, a) != 1 || round2LikedN(t, b) != 1 {
		t.Fatal("unlike did not propagate")
	}
}

// Playlist membership does not share a local lyric override or pinned source.
func TestRepairPlaylistMetadata(t *testing.T) {
	a, _ := round2DB(t)
	_, d := round2Cloud(t)
	x, y := round2bAliasTracks()
	x.PinnedSource = x.SourceID
	x.CustomLyrics = "first"
	z := x
	z.PinnedSource = y.SourceID
	z.CustomLyrics = "second"
	for _, tr := range []model.Track{x, z} {
		_, err := transactLibrary(a, libraryCommand{kind: "create", name: tr.CustomLyrics, tracks: []model.Track{tr}})
		repairCheck(t, err)
	}
	round2Like(t, a, y)
	for range 2 {
		lists := repairSync(t, a, d)
		for _, tr := range []model.Track{x, z} {
			p := round2bFindList(lists, tr.CustomLyrics)
			if p == nil || len(p.Tracks) != 1 || p.Tracks[0].CustomLyrics != tr.CustomLyrics || p.Tracks[0].PinnedSource != tr.PinnedSource {
				t.Fatal("playlist overrides crossed lists")
			}
		}
		if p := round2bFindList(lists, "我喜欢的音乐"); p == nil || len(p.Tracks) != 1 || p.Tracks[0].SourceKey != y.SourceKey || p.Tracks[0].CustomLyrics != "" {
			t.Fatal("likes inherited a playlist's overrides")
		}
	}
}
