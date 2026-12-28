package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Queue both drags before the UI receives either result. The second
// command's original order is only a preview until the first commit.
func TestPolishDesktopQueuedReorderFailures(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second string
		want          []int64
	}{
		{"both rejected without readback", "failed", "failed", []int64{1, 2, 3, 4, 5}},
		{"first committed", "saved", "failed", []int64{2, 1, 3, 4, 5}},
		{"both committed", "saved", "saved", []int64{1, 3, 2, 4, 5}},
		{"first read back", "read", "failed", []int64{4, 1, 2, 3, 5}},
		{"latest read back", "failed", "read", []int64{4, 1, 2, 3, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := orderTestApp(t)
			for _, id := range []int64{1, 2} {
				a.songDrag = songDrag{on: true, pid: 10, from: 0, slot: int(id), id: id, ids: []int64{id}}
				a.dropSongs(a.localPlaylist(10))
			}
			if len(a.library.commands) != 2 || !slices.Equal(listed(a), []int64{1, 3, 2, 4, 5}) {
				t.Fatalf("two previews: %v", listed(a))
			}
			first, second := <-a.library.commands, <-a.library.commands
			finish := func(c libraryCommand, result string) {
				switch result {
				case "saved":
					a.applyLibraryWrite(c, []model.Playlist{{ID: 10, Tracks: c.tracks}})
				case "read":
					a.rejectPlaylistReorder(c, []model.Playlist{{ID: 10, Tracks: []model.Track{{ID: 4}, {ID: 1}, {ID: 2}, {ID: 3}, {ID: 5}}}}, errors.New("conflict"))
				default:
					a.rejectPlaylistReorder(c, nil, errors.New("write and read failed"))
				}
			}
			finish(first, tc.first)
			if !slices.Equal(listed(a), []int64{1, 3, 2, 4, 5}) {
				t.Errorf("first result replaced the newer preview: %v", listed(a))
			}
			finish(second, tc.second)
			if len(a.library.previews) != 0 {
				t.Error("settled drag still retains the playlist")
			}
			if !slices.Equal(listed(a), tc.want) {
				t.Errorf("final order %v, want %v", listed(a), tc.want)
			}
			finish(first, "read")
			finish(first, "saved")
			if !slices.Equal(listed(a), tc.want) {
				t.Errorf("late callback overwrote final order: %v", listed(a))
			}
		})
	}
}

func TestPolishDesktopReorderBusyAndLate(t *testing.T) {
	a := orderTestApp(t)
	a.library.commands = make(chan libraryCommand, 1)
	drop := func(id int64) {
		a.songDrag = songDrag{on: true, pid: 10, from: 0, slot: 1, id: id, ids: []int64{id}}
		a.dropSongs(a.localPlaylist(10))
	}
	drop(1)
	drop(2) // queue full; this drag must not supersede the accepted one
	if !slices.Equal(listed(a), []int64{2, 1, 3, 4, 5}) || len(a.library.commands) != 1 {
		t.Fatalf("busy: %v", listed(a))
	}
	first := <-a.library.commands
	a.rejectPlaylistReorder(first, nil, errors.New("offline"))
	if !slices.Equal(listed(a), []int64{1, 2, 3, 4, 5}) {
		t.Fatalf("lost baseline: %v", listed(a))
	}
	drop(1)
	if len(a.library.commands) != 1 {
		t.Fatal("retry was not queued")
	}
	retry := <-a.library.commands
	a.applyLibraryWrite(first, []model.Playlist{{ID: 10, Tracks: first.original}})
	if !slices.Equal(listed(a), []int64{2, 1, 3, 4, 5}) {
		t.Fatalf("late reply replaced retry: %v", listed(a))
	}
	a.rejectPlaylistReorder(retry, nil, errors.New("offline"))
	if !slices.Equal(listed(a), []int64{1, 2, 3, 4, 5}) || len(a.library.previews) != 0 {
		t.Fatalf("retry rollback: %v", listed(a))
	}
}
