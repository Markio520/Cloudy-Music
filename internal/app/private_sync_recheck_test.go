package app

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Two unrelated legacy numeric records that only share a title must both
// survive a first sync. Old numeric identities are not title identities.
func TestRound2FinalLegacyHomonymSurvives(t *testing.T) {
	a, aPath := round2DB(t)
	b, _ := round2DB(t)
	s, da := round2Cloud(t)
	db := round2bPair(t, s)
	one := model.Track{ID: 901, Name: "Home", Artists: []model.Artist{{Name: "Alpha"}}, Duration: 99100, CustomLyrics: "lyrics-one", PinnedSource: "pinned-one"}
	two := model.Track{ID: 902, Name: "Home", Artists: []model.Artist{{Name: "Beta"}}, Duration: 170250, CustomLyrics: "lyrics-two", PinnedSource: "pinned-two"}
	normal := round2bTrack("normal")
	for _, tr := range []model.Track{one, two, normal} {
		round2Like(t, a, tr)
	}
	if got := round2LikedN(t, a); got != 3 {
		t.Fatalf("fixture: %d/3 likes", got)
	}
	if _, err := syncLibrary(a, da); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	if got := round2LikedN(t, a); got != 3 {
		t.Fatalf("after first sync local keeps %d/3", got)
	}
	if _, err := syncLibrary(b, db); err != nil {
		t.Fatalf("peer sync: %v", err)
	}
	if got := round2LikedN(t, b); got != 3 {
		t.Fatalf("peer keeps %d/3", got)
	}
	lists, err := syncLibrary(a, da)
	if err != nil {
		t.Fatal(err)
	}
	found := map[int64]bool{}
	for _, pl := range lists {
		if pl.ID != likedCollection {
			continue
		}
		for _, tr := range pl.Tracks {
			if tr.ID == 901 || tr.ID == 902 {
				found[tr.ID] = true
				want := "lyrics-one"
				if tr.ID == 902 {
					want = "lyrics-two"
				}
				if tr.CustomLyrics != want || tr.PinnedSource == "" {
					t.Fatalf("legacy track %d lost local fields: %q pin=%q", tr.ID, tr.CustomLyrics, tr.PinnedSource)
				}
			}
		}
	}
	if !found[901] || !found[902] {
		t.Fatalf("legacy homonyms missing from local list: %+v", found)
	}
	before := len(round2Changes(t, da))
	for range 2 {
		if _, err = syncLibrary(a, da); err != nil {
			t.Fatal(err)
		}
		if _, err = syncLibrary(b, db); err != nil {
			t.Fatal(err)
		}
		if round2LikedN(t, a) != 3 || round2LikedN(t, b) != 3 {
			t.Fatalf("repeat sync changed counts: %d %d", round2LikedN(t, a), round2LikedN(t, b))
		}
	}
	if got := len(round2Changes(t, da)); got != before {
		t.Fatalf("repeat sync added changes: %d -> %d", before, got)
	}
	// Restart, then unlike one legacy record without touching its namesake.
	repairCheck(t, a.Close())
	a, err = sql.Open("sqlite", aPath)
	repairCheck(t, err)
	a.SetMaxOpenConns(1)
	defer a.Close()
	if _, err = syncLibrary(a, da); err != nil {
		t.Fatal(err)
	}
	round2Like(t, a, one)
	if got := round2LikedN(t, a); got != 2 {
		t.Fatalf("unlike one legacy record left %d/2", got)
	}
	if _, err = syncLibrary(a, da); err != nil {
		t.Fatal(err)
	}
	if _, err = syncLibrary(b, db); err != nil {
		t.Fatal(err)
	}
	if got := round2LikedN(t, b); got != 2 {
		t.Fatalf("peer after unlike %d/2", got)
	}
	var gone, left, normalLeft int
	repairCheck(t, a.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=-1 AND json_extract(track,'$.id')=901").Scan(&gone))
	repairCheck(t, a.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=-1 AND json_extract(track,'$.id')=902").Scan(&left))
	repairCheck(t, a.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=-1 AND json_extract(track,'$.sourceKey')='normal'").Scan(&normalLeft))
	if gone != 0 || left != 1 || normalLeft != 1 {
		t.Fatalf("unlike touched wrong row: gone=%d left=%d normal=%d", gone, left, normalLeft)
	}
}

// A v0 database with two unrelated numeric-only records survives migration,
// reopening and repeated sync without collapsing.
func TestRound2FinalLegacyV0KeepsBoth(t *testing.T) {
	a, path := round2DB(t)
	for _, row := range []struct{ key, raw string }{
		{"901/0", `{"id":901,"name":"Home","ar":[{"name":"Alpha"}],"dt":99100,"customLyrics":"first"}`},
		{"902/0", `{"id":902,"name":"Home","ar":[{"name":"Beta"}],"dt":170250,"customLyrics":"second"}`},
	} {
		_, e := a.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(-1,?,?)", row.key, []byte(row.raw))
		repairCheck(t, e)
	}
	_, e := migrateLibrary(a, path)
	repairCheck(t, e)
	repairCheck(t, a.Close())
	a, e = sql.Open("sqlite", path)
	repairCheck(t, e)
	defer a.Close()
	a.SetMaxOpenConns(1)
	if round2LikedN(t, a) != 2 {
		t.Fatal("migration lost records before sync")
	}
	_, d := round2Cloud(t)
	for range 2 {
		_, e = syncLibrary(a, d)
		var blocked *syncBlockedError
		if e != nil && !errors.As(e, &blocked) {
			t.Fatal(e)
		}
		if n := round2LikedN(t, a); n != 2 {
			t.Fatalf("v0 migration + reopening kept both tracks, sync changed count from 2 to %d; error=%v", n, e)
		}
		var distinct int
		repairCheck(t, a.QueryRow("SELECT COUNT(DISTINCT json_extract(track,'$.id')) FROM entries WHERE playlist=-1").Scan(&distinct))
		if distinct != 2 {
			t.Fatal("lost one of the distinct identities")
		}
	}
}
