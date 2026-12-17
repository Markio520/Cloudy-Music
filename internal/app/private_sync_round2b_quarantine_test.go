package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func round2bLongKeyTrack() model.Track {
	return round2bTrack(strings.Repeat("x", 513))
}

func round2bFindList(lists []model.Playlist, name string) *model.Playlist {
	for i := range lists {
		if lists[i].Name == name {
			return &lists[i]
		}
	}
	return nil
}

// Recent history is not a sync target: after unliking, the stale blocked
// record must go away.
func TestRound2bQuarantineRecentNotTarget(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	tr := round2bLongKeyTrack()
	if _, err := transactLibrary(db, libraryCommand{kind: "play", id: recentCollection, tracks: []model.Track{tr}}); err != nil {
		t.Fatal(err)
	}
	round2Like(t, db, tr)
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("missing quarantine")
	}
	round2Like(t, db, tr)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Errorf("removed from likes but still blocked: %v", err)
	}
}

func TestRound2bQuarantineMetadataRepairClears(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	tr := round2bTrack("repair")
	tr.Name = strings.Repeat("x", 4097)
	round2Like(t, db, tr)
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("expected quarantine")
	}
	round2Like(t, db, tr)
	tr.Name = "valid"
	round2Like(t, db, tr)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatalf("after correction: %v", err)
	}
	if !round2HasKey(round2Changes(t, dev), "repair") {
		t.Fatal("corrected record never reached server")
	}
}

func TestRound2bQuarantineOrderPreserved(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	bad := round2bLongKeyTrack()
	rows := []model.Track{round2bTrack("before"), bad, round2bTrack("after")}
	if _, err := transactLibrary(db, libraryCommand{kind: "create", name: "order", tracks: rows}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		lists, err := syncLibrary(db, dev)
		if err == nil {
			t.Fatal("expected blocked")
		}
		pl := round2bFindList(lists, "order")
		if pl == nil || len(pl.Tracks) != 3 || pl.Tracks[1].SourceKey != bad.SourceKey {
			t.Fatalf("blocked row lost its position (%d)", i)
		}
	}
}

// The liked list is stored in reverse display order; a blocked row keeps its
// place in that display order too.
func TestRound2bQuarantineLikedDisplayOrder(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	normal1 := round2bTrack("n1")
	bad := round2bLongKeyTrack()
	normal2 := round2bTrack("n2")
	round2Like(t, db, normal1)
	round2Like(t, db, bad)
	round2Like(t, db, normal2)
	lists, err := syncLibrary(db, dev)
	if err == nil {
		t.Fatal("expected blocked")
	}
	for _, pl := range lists {
		if pl.ID == likedCollection {
			if len(pl.Tracks) != 3 || pl.Tracks[0].SourceKey != "n2" || pl.Tracks[1].SourceKey != bad.SourceKey || pl.Tracks[2].SourceKey != "n1" {
				t.Fatalf("liked display order changed: %v", []string{pl.Tracks[0].SourceKey, pl.Tracks[1].SourceKey, pl.Tracks[2].SourceKey})
			}
			return
		}
	}
	t.Fatal("missing likes")
}

// The same blocked identity in two lists must not blur their records; fixing
// one list leaves the other prompt intact.
func TestRound2bQuarantinePerPlaylistIsolation(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	bad := round2bLongKeyTrack()
	if _, err := transactLibrary(db, libraryCommand{kind: "create", name: "A", tracks: []model.Track{bad}}); err != nil {
		t.Fatal(err)
	}
	if _, err := transactLibrary(db, libraryCommand{kind: "create", name: "B", tracks: []model.Track{bad, round2bTrack("good")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("expected blocked")
	}
	if got := len(round2State(t, db).Blocked); got != 2 {
		t.Fatalf("expected one blocked record per list, got %d", got)
	}
	var aID int64
	if err := db.QueryRow("SELECT id FROM playlists WHERE name='A'").Scan(&aID); err != nil {
		t.Fatal(err)
	}
	if _, err := transactLibrary(db, libraryCommand{kind: "remove", id: aID, tracks: []model.Track{bad}}); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("list B still blocked should be reported")
	}
	if got := len(round2State(t, db).Blocked); got != 1 || round2State(t, db).Blocked[0].List == "" {
		t.Fatalf("blocked records not per list: %+v", round2State(t, db).Blocked)
	}
	if !round2HasKey(round2Changes(t, dev), "good") {
		t.Fatal("normal record in list B did not sync")
	}
}

func TestRound2bQuarantineRemovedDoesNotReturn(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	bad := round2bLongKeyTrack()
	lists, err := transactLibrary(db, libraryCommand{kind: "create", name: "rm", tracks: []model.Track{bad, round2bTrack("keep")}})
	if err != nil {
		t.Fatal(err)
	}
	_ = lists
	if _, err = syncLibrary(db, dev); err == nil {
		t.Fatal("expected blocked")
	}
	var id int64
	if err := db.QueryRow("SELECT id FROM playlists WHERE name='rm'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err = transactLibrary(db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{bad}}); err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(db, dev); err != nil {
		t.Fatalf("after removing blocked track: %v", err)
	}
	for i := 0; i < 2; i++ {
		lists, err = syncLibrary(db, dev)
		if err != nil {
			t.Fatal(err)
		}
		if pl := round2bFindList(lists, "rm"); pl == nil || len(pl.Tracks) != 1 || pl.Tracks[0].SourceKey != "keep" {
			t.Fatalf("blocked track came back: %+v", pl)
		}
	}
}

func TestRound2bQuarantineNetworkFailureIsNotValidation(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	if _, err := transactLibrary(db, libraryCommand{kind: "create", name: "net", tracks: []model.Track{round2bLongKeyTrack()}}); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("expected blocked")
	}
	broken := dev
	broken.Base = "http://127.0.0.1:1"
	_, err := syncLibrary(db, broken)
	if err == nil {
		t.Fatal("missing network error")
	}
	var blocked *syncBlockedError
	if errors.As(err, &blocked) {
		t.Fatalf("network failure was reported as record validation: %v", err)
	}
}

func TestRound2bQuarantineStoredOriginalData(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	tr := round2bLongKeyTrack()
	tr.Name = "original name"
	tr.CustomLyrics = "line"
	if _, err := transactLibrary(db, libraryCommand{kind: "create", name: "data", tracks: []model.Track{tr}}); err != nil {
		t.Fatal(err)
	}
	lists, err := syncLibrary(db, dev)
	if err == nil {
		t.Fatal("expected blocked")
	}
	pl := round2bFindList(lists, "data")
	if pl == nil || len(pl.Tracks) != 1 || pl.Tracks[0].Name != "original name" || pl.Tracks[0].CustomLyrics != "line" {
		t.Fatalf("quarantined original data lost: %+v", pl)
	}
	raw, _ := json.Marshal(pl.Tracks[0])
	if !strings.Contains(string(raw), "original name") {
		t.Fatal("stored data lost")
	}
}
