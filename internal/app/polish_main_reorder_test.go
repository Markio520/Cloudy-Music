package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestPolishMainLoginVisibility(t *testing.T) {
	for _, os := range []string{"windows", "linux", "darwin"} {
		for bits := 0; bits < 16; bits++ {
			got := restoreLoginWindow(os, bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0)
			if got != (os != "darwin" && bits == 1) {
				t.Errorf("platform %s, flags %04b, visible %t", os, bits, got)
			}
		}
	}
}

func TestPolishMainReorderKeepsRecentMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.sqlite")
	db, err := library.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := library.Migrate(db, path, nil); err != nil {
		t.Fatal(err)
	}
	a := model.Track{ID: 11, Name: "甲", SourceID: "fixture", SourceKey: "a"}
	b := model.Track{ID: 12, Name: "乙", SourceID: "fixture", SourceKey: "b"}
	lists, err := transactLibrary(db, libraryCommand{kind: "create", name: "合成歌单", tracks: []model.Track{a, b}})
	if err != nil || len(lists) != 1 {
		t.Fatalf("create: %v", err)
	}
	cmd := libraryCommand{kind: "reorder", id: lists[0].ID, original: lists[0].Tracks}
	for _, order := range [][]model.Track{{a, a}, {b}, {b, a, b}} {
		cmd.tracks = order
		if _, err := transactLibrary(db, cmd); !errors.Is(err, library.ErrPlaylistChanged) {
			t.Fatalf("accepted invalid permutation (%d): %v", len(order), err)
		}
	}
	a.Name = "旧标题"
	cmd.tracks = []model.Track{b, a}
	got, err := transactLibrary(db, cmd)
	if err != nil || got[0].Tracks[0].Name != "乙" || got[0].Tracks[1].Name != "甲" {
		t.Fatalf("metadata overwritten: %+v %v", got, err)
	}
	if _, err := transactLibrary(db, cmd); !errors.Is(err, library.ErrPlaylistChanged) {
		t.Fatalf("accepted a drag based on an obsolete order: %v", err)
	}
}

func TestPolishMainReorderFailureRestoresCommittedRows(t *testing.T) {
	original := []model.Track{{ID: 1}, {ID: 2}}
	dragged := []model.Track{{ID: 2}, {ID: 1}}
	saved := []model.Track{{ID: 1}, {ID: 2}, {ID: 3}}
	cmd := libraryCommand{kind: "reorder", id: 17, tracks: dragged, original: original}
	for _, test := range []struct {
		name                  string
		displayed, read, want []model.Track
	}{
		{"conflict", dragged, saved, saved},
		{"read error", dragged, nil, original},
		{"newer rows", saved, nil, saved},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := &app{}
			a.library.lists = []model.Playlist{{ID: cmd.id, Tracks: test.displayed}}
			a.plView.matched = true
			var lists []model.Playlist
			var err error = errors.New("disk full")
			if test.read != nil {
				lists = []model.Playlist{{ID: cmd.id, Tracks: test.read}}
				err = library.ErrPlaylistChanged
			}
			a.rejectPlaylistReorder(cmd, lists, err)
			if !sameTrackSnapshot(a.library.lists[0].Tracks, test.want) || a.plView.matched || a.toast == "" {
				t.Fatalf("invalid rollback: %v %s", a.library.lists[0].Tracks, a.toast)
			}
			if strings.Contains(a.toast, "磁盘") != (test.read == nil) {
				t.Fatalf("wrong guidance: %s", a.toast)
			}
		})
	}
}
