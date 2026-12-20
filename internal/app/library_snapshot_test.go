package app

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestLibrarySnapshotBorrowAndOrder(t *testing.T) {
	var l localLibrary
	if len(l.snapshot()) != 0 {
		t.Fatal("empty library returned entries")
	}
	// Spare capacity must not permit the combined snapshot to overwrite
	// another reader's slice of the same backing array.
	backing := []download.Item{{Path: "B"}, {Path: "A"}, {Path: "reserved"}}
	live := backing[:2]
	offline := []download.Item{{Path: "D"}, {Path: "C"}, {Path: "spare"}}[:2]
	l.items = live
	if got := l.snapshot(); len(got) != 2 || cap(got) != len(got) || &got[0] != &live[0] {
		t.Fatal("visible-only snapshot copied entries")
	}
	l.items, l.offline = nil, offline
	if got := l.snapshot(); len(got) != 2 || cap(got) != len(got) || &got[0] != &offline[0] {
		t.Fatal("offline-only snapshot copied entries")
	}
	l.items = live
	combined := l.snapshot()
	want := slices.Concat(live, offline)
	if !reflect.DeepEqual(combined, want) || backing[2].Path != "reserved" || &combined[0] == &live[0] {
		t.Fatal("combined snapshot must own its array and preserve visible then offline order")
	}
}

func TestLibrarySnapshotCoverChanges(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(dir, "settings.json")
	a.dl.index = filepath.Join(dir, "downloads.json")
	a.lib.index, a.lib.indexLoaded = filepath.Join(dir, "local-music.json"), true
	song := filepath.Join(dir, "独立 曲目.flac")
	orig := filepath.Join(dir, "embedded.jpg")
	a.setLibrary([]download.Item{{Path: song, Track: model.Track{Name: "track", Album: model.Album{PicURL: orig}}}})
	key := ownSongKey(song)
	before := a.lib.snapshot()
	repairCheck(t, a.setOwnCover(key, song, testPNG(t), ".png"))
	after := a.lib.snapshot()
	own := after[0].Track.Album.PicURL
	if filepath.Dir(own) != a.ownCoversDir() || a.lib.tracks[0].Album.PicURL != own {
		t.Fatal("chosen cover not published")
	}
	if before[0].Track.Album.PicURL != orig {
		t.Error("cover edit mutated an outstanding snapshot")
	}
	a.resetOwnCover(key, song)
	if after[0].Track.Album.PicURL != own {
		t.Error("cover reset mutated an outstanding snapshot")
	}
	if a.lib.snapshot()[0].Track.Album.PicURL != orig || a.lib.tracks[0].Album.PicURL != orig {
		t.Fatal("original cover not restored")
	}
	saved, err := a.libraryStore().Load()
	repairCheck(t, err)
	if len(saved) != 1 || saved[0].Track.Album.PicURL != orig {
		t.Fatal("index did not persist restored cover")
	}
}

func TestLibrarySnapshotOfflineFiltering(t *testing.T) {
	dir := t.TempDir()
	missing, live := filepath.Join(dir, "移动音乐"), filepath.Join(dir, "移动音乐副本")
	unavailable := []download.Item{
		{Path: filepath.Join(missing, "B.flac")},
		{Path: filepath.Join(missing, "nested", "A.flac")},
	}
	scan := func(dirs []string, index []download.Item, wantLive, wantOffline []download.Item) {
		t.Helper()
		original := slices.Clone(index)
		var offline []download.Item
		visible, err := scanLibraryWithOffline(dirs, index, filepath.Join(dir, "art"), &offline, nil)
		if (err != nil) != (len(wantOffline) > 0) {
			t.Fatalf("unexpected scan error: %v", err)
		}
		if !reflect.DeepEqual(original, index) {
			t.Fatal("scan mutated its input snapshot")
		}
		if len(visible) != len(wantLive) || len(offline) != len(wantOffline) ||
			!reflect.DeepEqual(slices.Concat(visible, offline), slices.Concat(wantLive, wantOffline)) {
			t.Fatal("incorrect visible or retained records")
		}
		if len(offline) > 0 && len(offline) == len(index) && &offline[0] != &index[0] {
			t.Fatal("fully disconnected scan copied the entire index")
		}
	}
	scan([]string{missing}, unavailable, nil, unavailable)
	repairCheck(t, os.Mkdir(live, 0700))
	song := filepath.Join(live, "present.flac")
	repairCheck(t, os.WriteFile(song, []byte("cached metadata fixture"), 0600))
	info, err := os.Stat(song)
	repairCheck(t, err)
	cached := download.Item{Path: song, Track: model.Track{Name: "cached"}, Size: info.Size(), At: info.ModTime(), Numbered: true, Keyed: true, Grouped: true}
	deleted := download.Item{Path: filepath.Join(live, "deleted.flac")}
	excluded := download.Item{Path: filepath.Join(dir, "removed-root", "old.flac")}
	index := []download.Item{deleted, unavailable[0], cached, excluded, unavailable[1], unavailable[0]}
	scan([]string{missing, live}, index, []download.Item{cached}, unavailable)
	repairCheck(t, os.Remove(song))
	scan([]string{missing, live}, index, nil, unavailable)
	scan([]string{live}, index, nil, nil)
}
