package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Reproduce the on-wire format used before a numeric track had its own key.
func oldNumericAdd(tr model.Track, list string) cloud.Change {
	return cloud.Change{ID: cloud.ID(), Kind: "add", List: list, Song: cloud.Song{
		Source: "device-file", Key: fmt.Sprintf("%x", sha256.Sum256([]byte("\x00"+tr.Name))),
		Title: tr.Name, Artist: tr.ArtistNames(), Album: tr.Album.Name, Duration: tr.Duration,
	}}
}

func seedNumericSnapshot(t *testing.T, db *sql.DB, d cloud.Device, rev int64, likes []cloud.Song, pending ...cloud.Change) {
	t.Helper()
	_, err := db.Exec("CREATE TABLE cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
	repairCheck(t, err)
	round2StateWrite(t, db, replica{Library: d.Library, State: replicaStateVersion, Revision: rev, Pending: pending, Lists: map[string]*sharedList{
		"likes": {Local: likedCollection, Confirmed: true, Name: "我喜欢的音乐", Songs: likes},
	}})
}

// A peer's confirmed unlike must not be reversed by an idle upgrade, in either sync order.
func TestNumericUpgradeUnlike(t *testing.T) {
	for _, first := range []bool{false, true} {
		tr := model.Track{ID: 901, Name: "Home", Duration: 99000, CustomLyrics: "A"}
		op := oldNumericAdd(tr, "likes")
		s := round2bServerWithHistory(t, op)
		da, db := round2bPair(t, s), round2bPair(t, s)
		a, _ := round2DB(t)
		b, _ := round2DB(t)
		round2Like(t, a, tr)
		seedNumericSnapshot(t, a, da, 1, []cloud.Song{op.Song})
		received := round2bFindList(repairSync(t, b, db), "我喜欢的音乐").Tracks[0]
		round2Like(t, b, received)
		if first {
			repairSync(t, a, da)
		}
		repairSync(t, b, db)
		repairSync(t, a, da)
		repairSync(t, b, db)
		ops := round2Changes(t, da)
		if round2LikedN(t, a) != 0 || round2LikedN(t, b) != 0 || len(ops) != 2 || ops[1].Kind != "remove" || ops[1].Song.Key != op.Song.Key {
			t.Fatalf("idle sync resurrected a favourite: original first=%v A=%d B=%d ops=%d", first, round2LikedN(t, a), round2LikedN(t, b), len(ops))
		}
	}
}

// Retrying a previously accepted old add must keep its operation ID, order and overrides even across restart.
func TestNumericUpgradePending(t *testing.T) {
	tr := model.Track{ID: 901, Name: "Home", Duration: 99000, CustomLyrics: "manual", PinnedSource: "local-choice"}
	op := oldNumericAdd(tr, "likes")
	a, path := round2DB(t)
	s, d := round2Cloud(t)
	round2Like(t, a, tr)
	seedNumericSnapshot(t, a, d, 0, nil, op)
	_, e := d.Exchange(context.Background(), cloud.Batch{Changes: []cloud.Change{op}})
	repairCheck(t, e)
	b, _ := round2DB(t)
	peer := round2bPair(t, s)
	repairSync(t, b, peer)
	round2Like(t, b, round2bTrack("later"))
	repairSync(t, b, peer)
	repairCheck(t, a.Close())
	a, e = sql.Open("sqlite", path)
	repairCheck(t, e)
	defer a.Close()
	a.SetMaxOpenConns(1)
	for range 2 {
		rows := round2bFindList(repairSync(t, a, d), "我喜欢的音乐").Tracks
		if len(rows) != 2 || rows[0].SourceKey != "later" || rows[1].ID != 901 || rows[1].CustomLyrics != "manual" || rows[1].PinnedSource != "local-choice" {
			t.Fatal("lost order or local metadata after retry")
		}
	}
	ops := round2Changes(t, d)
	if len(ops) != 2 || ops[0].ID != op.ID {
		t.Fatalf("retry replaced an existing add: %d operations", len(ops))
	}
}

// The legacy binding belongs to one playlist and must not transfer to a new namesake after the original is removed.
func TestNumericUpgradePlaylist(t *testing.T) {
	one := model.Track{ID: 901, Name: "Home", Duration: 99000, CustomLyrics: "first"}
	two := model.Track{ID: 902, Name: "Home", Duration: 170000, CustomLyrics: "second"}
	id := cloud.ID()
	op := oldNumericAdd(one, id)
	srv := round2bServerWithHistory(t, cloud.Change{ID: cloud.ID(), Kind: "create", Name: "list", List: id}, op)
	d := round2bPair(t, srv)
	a, _ := round2DB(t)
	made, err := transactLibrary(a, libraryCommand{kind: "create", name: "list", tracks: []model.Track{one, two}})
	repairCheck(t, err)
	lid := made[0].ID
	seedNumericSnapshot(t, a, d, 2, nil)
	st := round2State(t, a)
	st.Lists[id] = &sharedList{Local: lid, Name: "list", Confirmed: true, Songs: []cloud.Song{op.Song}}
	round2StateWrite(t, a, st)
	round2Like(t, a, one)
	for range 2 {
		rows := round2bFindList(repairSync(t, a, d), "list").Tracks
		if len(rows) != 2 || rows[0].ID != 901 || rows[1].ID != 902 || rows[1].CustomLyrics != "second" {
			t.Fatal("distinct namesakes were changed")
		}
	}
	if n := len(round2Changes(t, d)); n != 4 {
		t.Fatalf("expected two old ops and two independent new adds, got %d", n)
	}
	_, err = transactLibrary(a, libraryCommand{kind: "remove", id: lid, tracks: []model.Track{one}})
	repairCheck(t, err)
	rows := round2bFindList(repairSync(t, a, d), "list").Tracks
	ops := round2Changes(t, d)
	if len(rows) != 1 || rows[0].ID != 902 || len(ops) != 5 || ops[4].Kind != "remove" || ops[4].Song.Key != op.Song.Key || round2LikedN(t, a) != 1 {
		t.Fatal("wrong identity removed")
	}
}

// A separately confirmed numeric recording cannot claim its namesake's older opaque key.
func TestNumericUpgradeAlreadyPaired(t *testing.T) {
	one := model.Track{ID: 901, Name: "Home", Duration: 99000}
	two := one
	two.ID = 902
	old := oldNumericAdd(one, "likes")
	newer := cloud.Change{ID: cloud.ID(), List: "likes", Kind: "add", Song: shareSong(two)}
	srv := round2bServerWithHistory(t, old, newer)
	d := round2bPair(t, srv)
	a, _ := round2DB(t)
	round2Like(t, a, one)
	round2Like(t, a, two)
	seedNumericSnapshot(t, a, d, 2, []cloud.Song{old.Song, newer.Song})
	repairSync(t, a, d)
	round2Like(t, a, one)
	rows := round2bFindList(repairSync(t, a, d), "我喜欢的音乐").Tracks
	ops := round2Changes(t, d)
	if len(rows) != 1 || rows[0].ID != two.ID || len(ops) != 3 || ops[2].Kind != "remove" || ops[2].Song.Key != old.Song.Key {
		t.Fatal("a known numeric key was rebound to another recording")
	}
}

// Two indistinguishable old candidates must stay local until the ambiguity is resolved, without blocking unrelated uploads.
func TestNumericUpgradeAmbiguous(t *testing.T) {
	x := model.Track{ID: 101, Name: "One", Duration: 71000}
	y := x
	y.ID = 102
	op := oldNumericAdd(x, "likes")
	srv := round2bServerWithHistory(t, op)
	d := round2bPair(t, srv)
	a, _ := round2DB(t)
	round2Like(t, a, x)
	round2Like(t, a, y)
	round2Like(t, a, round2bTrack("safe"))
	seedNumericSnapshot(t, a, d, 1, []cloud.Song{op.Song})
	for range 2 {
		_, err := syncLibrary(a, d)
		var blocked *syncBlockedError
		ops := round2Changes(t, d)
		if !errors.As(err, &blocked) || round2LikedN(t, a) != 3 || len(ops) != 2 || ops[1].Song.Key != "safe" {
			t.Fatalf("ambiguous match: rows=%d ops=%d err=%v", round2LikedN(t, a), len(ops), err)
		}
	}
	round2Like(t, a, y)
	repairSync(t, a, d)
	if round2LikedN(t, a) != 2 || len(round2Changes(t, d)) != 2 {
		t.Fatal("resolution edited the server")
	}
}
