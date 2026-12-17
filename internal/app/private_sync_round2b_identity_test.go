package app

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func round2bAliasTracks() (model.Track, model.Track) {
	x := round2bTrack("x")
	y := round2bTrack("y")
	y.SourceID = "another"
	y.ID = customsource.GlobalID(y.SourceID, y.SourceKey)
	x.Candidates = []customsource.Candidate{{SourceID: x.SourceID, Key: x.SourceKey}, {SourceID: y.SourceID, Key: y.SourceKey}}
	y.Candidates = []customsource.Candidate{x.Candidates[1], x.Candidates[0]}
	return x, y
}

// Two devices who saved overlapping candidate sets with different primary
// sources converge to one row each; both orders work and idle syncs loop no
// add/remove changes.
func TestRound2bTwoDeviceCandidateIdentityConverges(t *testing.T) {
	a, aPath := round2DB(t)
	b, _ := round2DB(t)
	s, d := round2Cloud(t)
	other := round2bPair(t, s)
	x, y := round2bAliasTracks()
	round2Like(t, a, x)
	round2Like(t, b, y)
	if _, err := syncLibrary(a, d); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(b, other); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(a, d); err != nil {
		t.Fatal(err)
	}
	if n, m := round2LikedN(t, a), round2LikedN(t, b); n != 1 || m != 1 {
		t.Fatalf("same recording, different primary: A=%d B=%d", n, m)
	}
	for i := 0; i < 3; i++ {
		if _, err := syncLibrary(a, d); err != nil {
			t.Fatal(err)
		}
		if _, err := syncLibrary(b, other); err != nil {
			t.Fatal(err)
		}
	}
	if n, m := round2LikedN(t, a), round2LikedN(t, b); n != 1 || m != 1 {
		t.Fatalf("idle sync loop changed counts: A=%d B=%d", n, m)
	}
	rows, err := a.Query("SELECT track FROM entries WHERE playlist=-1")
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			t.Fatal(err)
		}
		var tr model.Track
		if json.Unmarshal(data, &tr) != nil || len(tr.Candidates) != 2 {
			t.Fatalf("candidate metadata was not preserved: %s", data)
		}
	} else {
		t.Fatal("no liked row")
	}
	rows.Close()
	// Restart keeps the convergence.
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a2, err := sql.Open("sqlite", aPath)
	if err != nil {
		t.Fatal(err)
	}
	defer a2.Close()
	a2.SetMaxOpenConns(1)
	if _, err := syncLibrary(a2, d); err != nil {
		t.Fatal(err)
	}
	if n := round2LikedN(t, a2); n != 1 {
		t.Fatalf("after restart A=%d", n)
	}
}

// Unlike after convergence removes every confirmed alias; re-liking from the
// other device comes back.
func TestRound2bTwoDeviceUnlikeAndRelike(t *testing.T) {
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	s, d := round2Cloud(t)
	other := round2bPair(t, s)
	x, y := round2bAliasTracks()
	round2Like(t, a, x)
	round2Like(t, b, y)
	for _, f := range []func() error{
		func() error { _, err := syncLibrary(a, d); return err },
		func() error { _, err := syncLibrary(b, other); return err },
		func() error { _, err := syncLibrary(a, d); return err },
	} {
		if err := f(); err != nil {
			t.Fatal(err)
		}
	}
	round2Like(t, a, x) // second click removes
	if _, err := syncLibrary(a, d); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(b, other); err != nil {
		t.Fatal(err)
	}
	if n, m := round2LikedN(t, a), round2LikedN(t, b); n != 0 || m != 0 {
		t.Fatalf("unlike did not reach both aliases: A=%d B=%d", n, m)
	}
	round2Like(t, b, y)
	if _, err := syncLibrary(b, other); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(a, d); err != nil {
		t.Fatal(err)
	}
	if n, m := round2LikedN(t, a), round2LikedN(t, b); n != 1 || m != 1 {
		t.Fatalf("re-like did not come back: A=%d B=%d", n, m)
	}
}

func TestRound2bTwoDeviceSameSourceDifferentKeyNoMerge(t *testing.T) {
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	s, d := round2Cloud(t)
	other := round2bPair(t, s)
	one := model.Track{ID: 101, Name: "same name", SourceID: "demo", SourceKey: "one"}
	two := model.Track{ID: 102, Name: "same name", SourceID: "demo", SourceKey: "two"}
	round2Like(t, a, one)
	round2Like(t, b, two)
	if _, err := syncLibrary(a, d); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(b, other); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(a, d); err != nil {
		t.Fatal(err)
	}
	if n, m := round2LikedN(t, a), round2LikedN(t, b); n != 2 || m != 2 {
		t.Fatalf("unrelated same-source keys were merged: A=%d B=%d", n, m)
	}
}

// A third device with no candidate information cannot know the two adds are
// one recording: this is the documented limit, not a silent merge by title.
func TestRound2bThirdDeviceWithoutCandidatesStaysTwo(t *testing.T) {
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	s, d := round2Cloud(t)
	other := round2bPair(t, s)
	x, y := round2bAliasTracks()
	round2Like(t, a, x)
	round2Like(t, b, y)
	repairSync(t, a, d)
	repairSync(t, b, other)
	repairSync(t, a, d)
	third := round2bPair(t, s)
	c, _ := round2DB(t)
	if _, err := syncLibrary(c, third); err != nil {
		t.Fatal(err)
	}
	if n := round2LikedN(t, c); n != 2 {
		t.Fatalf("without candidate links, want both independent rows, got %d", n)
	}
}
