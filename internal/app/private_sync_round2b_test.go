package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func round2bPair(t *testing.T, s *cloud.Server) cloud.Device {
	t.Helper()
	inv, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	d, err := cloud.Pair(context.Background(), inv)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func round2bTrack(key string) model.Track {
	return model.Track{ID: customsource.GlobalID("demo", key), Name: "example", SourceID: "demo", SourceKey: key}
}

func round2bCountKind(changes []cloud.Change, kind string) int {
	n := 0
	for _, c := range changes {
		if c.Kind == kind {
			n++
		}
	}
	return n
}

func round2bPlaylistCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM playlists WHERE id>0").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 1026-byte name is rejected by the shared protocol. The local playlist and
// its song must survive, the failure must not look like success, and after a
// shorter name the same create is retried before the songs.
func TestRound2bPlaylistCreateTooLongRecovers(t *testing.T) {
	a, aPath := round2DB(t)
	b, _ := round2DB(t)
	s, dev := round2Cloud(t)
	other := round2bPair(t, s)
	name := strings.Repeat("歌", 342)
	made, err := transactLibrary(a, libraryCommand{kind: "create", name: name, tracks: []model.Track{round2bTrack("x")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(a, dev); err == nil {
		t.Fatal("oversized name reported sync success")
	} else {
		var blocked *syncBlockedError
		if !errors.As(err, &blocked) || !strings.Contains(blocked.Reason, "改短") {
			t.Fatalf("blocked reason does not tell the listener to shorten: %v", err)
		}
	}
	if n := round2bCountKind(round2Changes(t, dev), "create"); n != 0 {
		t.Fatalf("server got create for an invalid name: %d", n)
	}
	var stored string
	if err := a.QueryRow("SELECT name FROM playlists WHERE id=?", made[0].ID).Scan(&stored); err != nil || stored != name {
		t.Fatalf("local name was lost: %q %v", stored, err)
	}
	if _, err = transactLibrary(a, libraryCommand{kind: "rename", id: made[0].ID, name: "fixed"}); err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(a, dev); err != nil {
		t.Fatal(err)
	}
	changes := round2Changes(t, dev)
	ci, ai := -1, -1
	for i, c := range changes {
		if c.Kind == "create" && c.Name == "fixed" {
			ci = i
		}
		if c.Kind == "add" && c.Song.Key == "x" {
			ai = i
		}
	}
	if ci < 0 || ai < 0 || ci > ai {
		t.Fatalf("create must precede its song: create=%d add=%d", ci, ai)
	}
	lists, err := syncLibrary(b, other)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, pl := range lists {
		if pl.Name == "fixed" && len(pl.Tracks) == 1 && pl.Tracks[0].SourceKey == "x" {
			found = true
		}
	}
	if !found {
		t.Fatal("second device is missing the repaired playlist")
	}
	before := len(round2Changes(t, dev))
	if _, err = syncLibrary(a, dev); err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(b, other); err != nil {
		t.Fatal(err)
	}
	if len(round2Changes(t, dev)) != before {
		t.Fatal("repeated sync added changes")
	}
	// Restart and sync again: the single entry stays single.
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a2, err := sql.Open("sqlite", aPath)
	if err != nil {
		t.Fatal(err)
	}
	defer a2.Close()
	a2.SetMaxOpenConns(1)
	if _, err = syncLibrary(a2, dev); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := a2.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", made[0].ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("after restart entries=%d err=%v", n, err)
	}
}

func TestRound2bPlaylistRenameTooLongKeepsLocalName(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	made, err := transactLibrary(db, libraryCommand{kind: "create", name: "original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("歌", 342)
	if _, err = transactLibrary(db, libraryCommand{kind: "rename", id: made[0].ID, name: long}); err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(db, dev); err == nil {
		t.Fatal("invalid rename reported success")
	}
	var stored string
	if err := db.QueryRow("SELECT name FROM playlists WHERE id=?", made[0].ID).Scan(&stored); err != nil || stored != long {
		t.Fatalf("local name overwritten by old snapshot: %q %v", stored, err)
	}
	for _, c := range round2Changes(t, dev) {
		if c.Kind == "rename" && c.Name == long {
			t.Fatal("invalid name reached the server")
		}
	}
	if _, err = transactLibrary(db, libraryCommand{kind: "rename", id: made[0].ID, name: "short"}); err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT name FROM playlists WHERE id=?", made[0].ID).Scan(&stored); err != nil || stored != "short" {
		t.Fatalf("fixed name not stored: %q %v", stored, err)
	}
}

func TestRound2bPlaylistNameByteBoundary(t *testing.T) {
	for _, tc := range []struct {
		n       int
		allowed bool
	}{{1024, true}, {1025, false}} {
		db, _ := round2DB(t)
		_, dev := round2Cloud(t)
		name := strings.Repeat("a", tc.n)
		if _, err := transactLibrary(db, libraryCommand{kind: "create", name: name}); err != nil {
			t.Fatal(err)
		}
		_, err := syncLibrary(db, dev)
		if tc.allowed && err != nil {
			t.Fatalf("name of %d bytes rejected: %v", tc.n, err)
		}
		if !tc.allowed && err == nil {
			t.Fatalf("name of %d bytes accepted", tc.n)
		}
		var stored string
		if err := db.QueryRow("SELECT name FROM playlists WHERE id>0").Scan(&stored); err != nil || stored != name {
			t.Fatalf("name changed after sync: %d %v", len(stored), err)
		}
	}
}

func TestRound2bPlaylistCreateLostResponseNoDuplicate(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	if _, err := transactLibrary(db, libraryCommand{kind: "create", name: "lost", tracks: []model.Track{round2bTrack("x")}}); err != nil {
		t.Fatal(err)
	}
	r, _, err := prepareReplica(db, dev.Library)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pending) == 0 {
		t.Fatal("no pending create")
	}
	if _, err = dev.Exchange(context.Background(), cloud.Batch{After: r.Revision, Changes: r.Pending}); err != nil {
		t.Fatal("simulated first submit:", err)
	}
	// Reply lost: the next sync resends the same operation IDs.
	if _, err = syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	changes := round2Changes(t, dev)
	if n := round2bCountKind(changes, "create"); n != 1 {
		t.Fatalf("lost response created duplicates: %d", n)
	}
	if n := round2bCountKind(changes, "add"); n != 1 {
		t.Fatalf("lost response created duplicate adds: %d", n)
	}
}

func round2bServerWithHistory(t *testing.T, ops ...cloud.Change) *cloud.Server {
	t.Helper()
	dir := t.TempDir()
	s, err := cloud.Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", filepath.Join(dir, "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i, op := range ops {
		raw, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO changes(owner,seq,id,data) VALUES('admin',?,?,?)", i+1, op.ID, raw); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s2, err := cloud.Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s2.Close)
	return s2
}

// A state left by the old version can contain a playlist mapping without a
// server create. Audit plus a same-id create must repair it without losing
// the song.
func TestRound2bRecoverPhantomMappingFromOldVersion(t *testing.T) {
	id := cloud.ID()
	srv := round2bServerWithHistory(t, cloud.Change{ID: cloud.ID(), Kind: "add", List: id, Song: cloud.Song{Source: "demo", Key: "x", Title: "example"}})
	dev := round2bPair(t, srv)
	db, _ := round2DB(t)
	res, err := db.Exec("INSERT INTO playlists(name) VALUES(?)", "fixed")
	if err != nil {
		t.Fatal(err)
	}
	lid, _ := res.LastInsertId()
	tr := round2bTrack("x")
	raw, _ := json.Marshal(persistentTrack(tr))
	if _, err = db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", lid, historyKey(&tr), raw); err != nil {
		t.Fatal(err)
	}
	st := replica{Library: dev.Library, Revision: 1, Lists: map[string]*sharedList{
		"likes": {Local: likedCollection, Name: "我喜欢的音乐", Confirmed: true},
		id:      {Local: lid, Name: "fixed", Songs: []cloud.Song{{Source: "demo", Key: "x", Title: "example"}}},
	}}
	data, _ := json.Marshal(st)
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO cloud_state VALUES(1,?)", data); err != nil {
		t.Fatal(err)
	}
	lists, err := syncLibrary(db, dev)
	if err != nil {
		t.Fatal(err)
	}
	created := false
	for _, c := range round2Changes(t, dev) {
		if c.Kind == "create" && c.List == id {
			created = true
		}
	}
	if !created {
		t.Fatal("phantom mapping was not repaired with a create")
	}
	found := false
	for _, pl := range lists {
		if pl.ID == lid && pl.Name == "fixed" && len(pl.Tracks) == 1 && pl.Tracks[0].SourceKey == "x" {
			found = true
		}
	}
	if !found {
		t.Fatal("repair lost the local playlist or song")
	}
}

// A list whose create and delete are both in server history is really gone:
// the audit must not resurrect it.
func TestRound2bServerDeletedPlaylistNotResurrected(t *testing.T) {
	id := cloud.ID()
	srv := round2bServerWithHistory(t,
		cloud.Change{ID: cloud.ID(), Kind: "create", List: id, Name: "gone"},
		cloud.Change{ID: cloud.ID(), Kind: "delete", List: id})
	dev := round2bPair(t, srv)
	db, _ := round2DB(t)
	res, err := db.Exec("INSERT INTO playlists(name) VALUES(?)", "gone")
	if err != nil {
		t.Fatal(err)
	}
	lid, _ := res.LastInsertId()
	st := replica{Library: dev.Library, Revision: 2, Lists: map[string]*sharedList{
		"likes": {Local: likedCollection, Name: "我喜欢的音乐", Confirmed: true},
		id:      {Local: lid, Name: "gone"},
	}}
	data, _ := json.Marshal(st)
	db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
	if _, err = db.Exec("INSERT INTO cloud_state VALUES(1,?)", data); err != nil {
		t.Fatal(err)
	}
	before := len(round2Changes(t, dev))
	if _, err = syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if got := len(round2Changes(t, dev)); got != before {
		t.Fatalf("a server-deleted playlist was recreated: changes %d -> %d", before, got)
	}
	if n := round2bPlaylistCount(t, db); n != 0 {
		t.Fatalf("deleted local mapping must disappear, has %d lists", n)
	}
}
