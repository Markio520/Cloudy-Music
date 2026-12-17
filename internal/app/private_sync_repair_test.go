package app

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func repairCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func repairSync(t *testing.T, db *sql.DB, d cloud.Device) []model.Playlist {
	t.Helper()
	rows, err := syncLibrary(db, d)
	repairCheck(t, err)
	return rows
}

// An old orphan add is invisible to new peers. A blocked repair must retain
// both the original and offline additions, then resend them after create.
func TestRepairOrphanPlaylist(t *testing.T) {
	for _, version := range []int{0, 1} {
		for _, long := range []bool{true, false} {
			id := cloud.ID()
			old, fresh := round2bTrack("old"), round2bTrack("fresh")
			orphan := cloud.Change{ID: cloud.ID(), List: id, Kind: "add", Song: shareSong(old)}
			history := []cloud.Change{orphan}
			if version == 1 && !long {
				history = append(history, cloud.Change{ID: cloud.ID(), List: id, Kind: "create", Name: "short"})
			}
			srv := round2bServerWithHistory(t, history...)
			a, _ := round2DB(t)
			b, _ := round2DB(t)
			da, db := round2bPair(t, srv), round2bPair(t, srv)
			name := "short"
			if long {
				name = strings.Repeat("字", 342)
			}
			made, e := transactLibrary(a, libraryCommand{kind: "create", name: name, tracks: []model.Track{old, fresh}})
			repairCheck(t, e)
			lid := made[0].ID
			_, e = a.Exec("CREATE TABLE cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
			repairCheck(t, e)
			r := replica{Library: da.Library, Revision: int64(len(history)), State: version, Lists: map[string]*sharedList{
				"likes": {Local: likedCollection}, id: {Local: lid, Name: name, Confirmed: len(history) > 1, Songs: []cloud.Song{orphan.Song}},
			}}
			if long {
				r.Pending = []cloud.Change{{ID: cloud.ID(), Kind: "add", Song: shareSong(fresh), List: id}}
			}
			round2StateWrite(t, a, r)
			if long {
				_, e = syncLibrary(a, da)
				var blocked *syncBlockedError
				if !errors.As(e, &blocked) {
					t.Fatalf("missing create failure: %v", e)
				}
				var count int
				repairCheck(t, a.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", lid).Scan(&count))
				if count != 2 || len(round2Changes(t, da)) != 1 {
					t.Errorf("v%d blocked repair lost rows or sent a dependent add: %d", version, count)
				}
				_, e = transactLibrary(a, libraryCommand{kind: "rename", id: lid, name: "short"})
				repairCheck(t, e)
			}
			for range 2 {
				repairSync(t, a, da)
				got := round2bFindList(repairSync(t, b, db), "short")
				if got == nil || len(got.Tracks) != 2 || got.Tracks[0].SourceKey != "old" || got.Tracks[1].SourceKey != "fresh" {
					t.Errorf("v%d long=%v: remote list is incomplete or out of order", version, long)
				}
			}
			if ops := round2Changes(t, da); len(ops) != 4 || ops[1].Kind != "create" || ops[2].Kind != "add" || ops[3].Kind != "add" {
				t.Errorf("v%d long=%v: invalid repair log of %d changes", version, long, len(ops))
			}
		}
	}
}

// Pairing with a different library must not consume the real library's one-time audit.
func TestRepairRejectForeignAudit(t *testing.T) {
	_, d := round2Cloud(t)
	_, other := round2Cloud(t)
	a, _ := round2DB(t)
	_, e := a.Exec("CREATE TABLE cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
	repairCheck(t, e)
	round2StateWrite(t, a, replica{Library: d.Library, Lists: map[string]*sharedList{"likes": {Local: likedCollection}}})
	if _, e = syncLibrary(a, other); e == nil || round2State(t, a).State != 0 {
		t.Fatal("foreign sync modified the old snapshot")
	}
	repairSync(t, a, d)
}

// An unlike at an old cursor must not reinsert the remote song just because its original title had a line break.
func TestRepairLegacyUnlike(t *testing.T) {
	op := round2bLegacyAdd("key", "old\ntitle")
	srv := round2bServerWithHistory(t, op)
	d := round2bPair(t, srv)
	db, _ := round2DB(t)
	_, err := db.Exec("CREATE TABLE cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
	repairCheck(t, err)
	round2StateWrite(t, db, replica{Library: d.Library, Revision: 1, Lists: map[string]*sharedList{
		"likes": {Local: likedCollection, Songs: []cloud.Song{op.Song}},
	}})
	repairSync(t, db, d)
	if round2LikedN(t, db) != 0 || round2bCountKind(round2Changes(t, d), "remove") != 1 {
		t.Fatal("unlike not committed")
	}
}
