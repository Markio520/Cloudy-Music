package syncclient

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func limitTrack(key string) model.Track {
	return model.Track{SourceID: "src1", SourceKey: key, Name: key, Duration: 180000}
}

func localKeys(t *testing.T, db *sql.DB, playlist int64) []string {
	t.Helper()
	rows, err := db.Query("SELECT json_extract(CAST(track AS TEXT),'$.name') FROM entries WHERE playlist=? ORDER BY seq", playlist)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// A full account keeps receiving other devices' changes. Its own edits stay
// queued and visible, and are uploaded once there is room again.
func TestFullQuotaStillReceivesChanges(t *testing.T) {
	srv, devA, devB := startLoopbackServer(t)
	dbA, dbB := openTestLibraryDB(t), openTestLibraryDB(t)
	hooks, ctx := testStoreHooks(), context.Background()
	sync := func(db *sql.DB, d cloud.Device) error {
		_, _, err := SyncLibrary(ctx, db, d, hooks)
		return err
	}
	for _, key := range []string{"one", "two"} {
		addTestTrack(t, dbA, LikedCollectionID, limitTrack(key))
	}
	if err := sync(dbA, devA); err != nil {
		t.Fatal(err)
	}
	if err := sync(dbB, devB); err != nil {
		t.Fatal(err)
	}
	// A uploads more before the account is limited; B edits offline.
	addTestTrack(t, dbA, LikedCollectionID, limitTrack("three"))
	if err := sync(dbA, devA); err != nil {
		t.Fatal(err)
	}
	addTestTrack(t, dbB, LikedCollectionID, limitTrack("mine"))
	if _, err := dbB.Exec("DELETE FROM entries WHERE playlist=? AND CAST(track AS TEXT) LIKE '%\"one\"%'", LikedCollectionID); err != nil {
		t.Fatal(err)
	}
	created := createTestPlaylist(t, dbB, "Offline")
	addTestTrack(t, dbB, created, limitTrack("mine"))
	if err := srv.SetUserQuota("admin", 1); err != nil {
		t.Fatal(err)
	}

	want := []string{"mine", "three", "two"}
	for round := range 2 {
		var blocked *SyncBlockedError
		if err := sync(dbB, devB); !errors.As(err, &blocked) || !strings.Contains(blocked.Reason, "容量") {
			t.Fatal("full account not explained", round, err)
		}
		if got := localKeys(t, dbB, LikedCollectionID); !slices.Equal(got, want) {
			t.Fatal("round", round, got)
		}
		if got := localKeys(t, dbB, created); !slices.Equal(got, []string{"mine"}) {
			t.Fatal("new playlist changed", got)
		}
		if PendingSyncCount(dbB, hooks) == 0 {
			t.Fatal("pending edits lost")
		}
	}
	// Nothing may have slipped past the limit.
	if err := sync(dbA, devA); err != nil {
		t.Fatal(err)
	}
	if got := localKeys(t, dbA, LikedCollectionID); !slices.Equal(got, []string{"one", "three", "two"}) {
		t.Fatal("upload passed the limit", got)
	}

	if err := srv.SetUserQuota("admin", 0); err != nil {
		t.Fatal(err)
	}
	if err := sync(dbB, devB); err != nil {
		t.Fatal(err)
	}
	if n := PendingSyncCount(dbB, hooks); n != 0 {
		t.Fatal("still pending", n)
	}
	if err := sync(dbA, devA); err != nil {
		t.Fatal(err)
	}
	if got := localKeys(t, dbA, LikedCollectionID); !slices.Equal(got, want) {
		t.Fatal("late upload", got)
	}
}

// Replaying a long history must not compare every song with every other one.
func TestLongHistoryReplaysWithIndex(t *testing.T) {
	plain := Replica{Lists: map[string]*SharedList{"likes": {Confirmed: true}}}
	fast := Replica{songs: map[string]map[songKey]bool{}, Lists: map[string]*SharedList{"likes": {Confirmed: true}}}
	apply := func(c cloud.Change) { plain.Apply(c); fast.Apply(c) }
	for i := range 600 {
		song := cloud.Song{Source: "s", Key: fmt.Sprint(i % 400)}
		apply(cloud.Change{Kind: "add", List: "likes", Song: song})
		if i%3 == 0 {
			apply(cloud.Change{Kind: "remove", List: "likes", Song: song})
		}
		if i%6 == 0 {
			apply(cloud.Change{Kind: "add", List: "likes", Song: song})
		}
	}
	a, b := plain.Lists["likes"].Songs, fast.Lists["likes"].Songs
	if len(a) == 0 || !slices.EqualFunc(a, b, func(x, y cloud.Song) bool { return x.Key == y.Key }) {
		t.Fatal("index changes the result", len(a), len(b))
	}
}

// A list whose order is too large to send must still show songs that wait for
// room in a full account.
func TestFullQuotaKeepsSongsOfOversizedOrder(t *testing.T) {
	srv, devA, _ := startLoopbackServer(t)
	db, hooks := openTestLibraryDB(t), testStoreHooks()
	list := createTestPlaylist(t, db, "Huge")
	const n = 4500
	if _, err := db.Exec("BEGIN"); err != nil { // one commit: the database has a single connection
		t.Fatal(err)
	}
	for i := range n {
		addTestTrack(t, db, list, limitTrack(fmt.Sprintf("%0490d", i)))
	}
	if _, err := db.Exec("COMMIT"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SyncLibrary(context.Background(), db, devA, hooks); err != nil {
		t.Fatal(err)
	}
	if err := srv.SetUserQuota("admin", 1); err != nil {
		t.Fatal(err)
	}
	// Move the first song to the end, then add one that cannot be uploaded.
	if _, err := db.Exec("UPDATE entries SET seq=(SELECT MAX(seq)+1 FROM entries) WHERE seq=(SELECT MIN(seq) FROM entries WHERE playlist=?)", list); err != nil {
		t.Fatal(err)
	}
	addTestTrack(t, db, list, limitTrack("mine"))
	var blocked *SyncBlockedError
	if _, _, err := SyncLibrary(context.Background(), db, devA, hooks); !errors.As(err, &blocked) {
		t.Fatal("limits not explained", err)
	}
	if got := localKeys(t, db, list); len(got) != n+1 || !slices.Contains(got, "mine") {
		t.Fatal("waiting song disappeared", len(got))
	}
}
