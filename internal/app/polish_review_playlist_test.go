package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestPolishReviewRejectedDrag(t *testing.T) {
	a := &app{}
	pl := model.Playlist{ID: 1, Tracks: []model.Track{{ID: 1}, {ID: 2}}}
	a.songDrag = songDrag{on: true, pid: pl.ID, id: 1, ids: []int64{1}, from: 0, slot: 1}
	a.dropSongs(&pl)
	if a.toast == "" || pl.Tracks[0].ID != 1 || pl.Tracks[1].ID != 2 {
		t.Fatalf("unavailable library: toast=%q, displayed order=%d,%d", a.toast, pl.Tracks[0].ID, pl.Tracks[1].ID)
	}
}

func TestPolishReviewPlaylistEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fixture.sqlite")
	db, err := library.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := library.Migrate(db, path, nil); err != nil {
		t.Fatal(err)
	}
	a := model.Track{ID: 1, Name: "同名", SourceID: "fixture", SourceKey: "a"}
	b := model.Track{ID: 2, Name: "同名", SourceID: "fixture", SourceKey: "b"}
	c := model.Track{ID: 3, Name: "同名", SourceID: "fixture", SourceKey: "c"}
	for _, tc := range []struct {
		name string
		kind string
		row  model.Track
		want []string
	}{
		{"added", "add", c, []string{"a", "b", "c"}},
		{"removed", "remove", a, []string{"b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write := func(cmd libraryCommand) model.Playlist {
				t.Helper()
				lists, err := transactLibrary(db, cmd)
				if err != nil || len(lists) != 1 {
					t.Fatalf("%s: %v lists=%d", cmd.kind, err, len(lists))
				}
				return lists[0]
			}
			pl := write(libraryCommand{kind: "create", name: tc.name, tracks: []model.Track{a, b}})
			check := func(want []string) {
				t.Helper()
				lists, err := library.AllRows(db)
				if err != nil {
					t.Fatal(err)
				}
				for _, list := range lists {
					if list.ID == pl.ID {
						var got []string
						for _, row := range list.Tracks {
							got = append(got, row.SourceKey)
						}
						if !slices.Equal(got, want) {
							t.Fatalf("persistent order %v, want %v", got, want)
						}
						return
					}
				}
				t.Fatal("missing playlist")
			}
			write(libraryCommand{kind: tc.kind, id: pl.ID, tracks: []model.Track{tc.row}})
			check(tc.want)
			// The drag used the last UI snapshot, before the earlier edit reached the screen.
			_, err := transactLibrary(db, libraryCommand{kind: "reorder", id: pl.ID, tracks: []model.Track{b, a}, original: pl.Tracks})
			if err == nil {
				t.Error("stale reorder accepted")
			}
			check(tc.want)
		})
	}
}
