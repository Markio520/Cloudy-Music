package app

import (
	"bytes"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func round2bLegacyAdd(key, title string) cloud.Change {
	return cloud.Change{ID: cloud.ID(), Kind: "add", List: "likes", Song: cloud.Song{Source: "demo", Key: key, Title: title, Artist: "singer", Album: "record", Duration: 1000}}
}

// An old server row with a newline in a plain title must replay: the two
// records arrive, the cursor advances, later normal records still sync and a
// restart does not repeat them.
func TestRound2bLegacyReplayThroughSync(t *testing.T) {
	srv := round2bServerWithHistory(t,
		round2bLegacyAdd("one", "first\nsecond"),
		round2bLegacyAdd("two", "example"))
	dev := round2bPair(t, srv)
	db, path := round2DB(t)
	for i := 0; i < 2; i++ {
		if _, err := syncLibrary(db, dev); err != nil {
			t.Fatalf("sync %d: %v", i, err)
		}
	}
	if n := round2LikedN(t, db); n != 2 {
		t.Fatalf("legacy title blocked the history: %d/2", n)
	}
	if got := round2State(t, db).Revision; got != 2 {
		t.Fatalf("cursor %d", got)
	}
	var raw []byte
	if err := db.QueryRow("SELECT track FROM entries WHERE playlist=-1 AND track_key LIKE ?", "%one%").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("first second")) || bytes.Contains(raw, []byte(`first\nsecond`)) {
		t.Fatalf("title not normalized in stored track: %s", raw)
	}

	round2Like(t, db, model.Track{ID: 2001, Name: "later", SourceID: "demo", SourceKey: "later"})
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if n := round2LikedN(t, db); n != 3 {
		t.Fatalf("later normal record did not arrive: %d", n)
	}
	if got := round2State(t, db).Revision; got != 3 {
		t.Fatalf("cursor after later record %d", got)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db2, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	db2.SetMaxOpenConns(1)
	if _, err := syncLibrary(db2, dev); err != nil {
		t.Fatal(err)
	}
	if n := round2LikedN(t, db2); n != 3 {
		t.Fatalf("restart duplicated records: %d", n)
	}
}

func TestRound2bLegacyReplayPaginationBoundary(t *testing.T) {
	ops := make([]cloud.Change, 100)
	for i := range ops {
		ops[i] = round2bLegacyAdd(fmt.Sprintf("k%d", i), fmt.Sprintf("t%d\nline", i))
	}
	srv := round2bServerWithHistory(t, ops...)
	dev := round2bPair(t, srv)
	db, _ := round2DB(t)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if n := round2LikedN(t, db); n != 100 {
		t.Fatalf("100-item page: %d", n)
	}
	round2Like(t, db, model.Track{ID: 3001, Name: "next", SourceID: "demo", SourceKey: "next"})
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if n := round2LikedN(t, db); n != 101 {
		t.Fatalf("after next page: %d", n)
	}
}

// A record that cannot be normalized must stop the cursor instead of being
// skipped silently.
func TestRound2bLegacyReplayUnrecoverableKeepsCursor(t *testing.T) {
	bad := round2bLegacyAdd("bad", "ok")
	bad.Song.Key = "a\x00b"
	srv := round2bServerWithHistory(t, bad)
	dev := round2bPair(t, srv)
	db, _ := round2DB(t)
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("unrecoverable legacy record was skipped silently")
	} else if !strings.Contains(err.Error(), "历史") {
		t.Fatalf("error not diagnostic: %v", err)
	}
	if got := round2State(t, db).Revision; got != 0 {
		t.Fatalf("cursor advanced over a bad record: %d", got)
	}
	if n := round2LikedN(t, db); n != 0 {
		t.Fatalf("bad record was applied: %d", n)
	}
}

// New writes stay strict: a newline title is rejected, not normalized.
func TestRound2bNewWriteStillRejectsControlCharacters(t *testing.T) {
	c := round2bLegacyAdd("new", "a\nb")
	if err := cloud.ValidateChange(c); err == nil {
		t.Fatal("new write with newline title accepted")
	}
}
