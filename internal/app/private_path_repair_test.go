package app

import (
	"errors"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// The client must quarantine device paths and the server must reject them
// independently, while a normal colon-bearing key still syncs.
func TestRepairDevicePaths(t *testing.T) {
	db, _ := round2DB(t)
	_, d := round2Cloud(t)
	paths := []string{"D:/audio/one.wav", "/storage/music/two.wav", "//nas/share/song", "file:/home/test.wav"}
	for _, path := range paths {
		tr := round2bTrack(path)
		round2Like(t, db, tr)
		for _, song := range []cloud.Song{{Source: "demo", Key: path}, {Source: path, Key: "example"}} {
			op := cloud.Change{ID: cloud.ID(), List: "likes", Kind: "add", Song: song}
			if _, e := d.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{op}}); !errors.Is(e, cloud.ErrInvalidChange) {
				t.Error("server accepted path or returned wrong error")
			}
		}
	}
	round2Like(t, db, round2bTrack("catalog:123"))
	_, e := syncLibrary(db, d)
	var blocked *syncBlockedError
	if !errors.As(e, &blocked) || blocked.Count != len(paths) || round2LikedN(t, db) != len(paths)+1 {
		t.Error("paths not isolated locally")
	}
	if changes := round2Changes(t, d); len(changes) != 1 || changes[0].Song.Key != "catalog:123" {
		t.Fatal("wrong cloud contents")
	}
}
