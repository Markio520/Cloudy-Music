package app

import (
	"errors"
	"strings"
	"testing"
)

// A blocked local add is already satisfied once another device uploads the
// same recording through a known candidate alias. The stale blocked record
// must clear in the same sync that merges the valid alias, not keep reporting
// a failure forever and block the user's next normal sync result.
func TestRound2FinalQuarantineAliasClears(t *testing.T) {
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	s, da := round2Cloud(t)
	db := round2bPair(t, s)
	x, y := round2bAliasTracks()
	bad := y
	bad.Name = strings.Repeat("x", 4097)
	round2Like(t, b, bad)
	_, e := syncLibrary(b, db)
	var blocked *syncBlockedError
	if !errors.As(e, &blocked) {
		t.Fatalf("expected a blocked add before the alias exists: %v", e)
	}
	round2Like(t, a, x)
	if _, e = syncLibrary(a, da); e != nil {
		t.Fatal(e)
	}
	if _, e = syncLibrary(b, db); e != nil {
		t.Fatalf("candidate alias satisfied the local add but sync still reports: %v", e)
	}
	if n := round2LikedN(t, b); n != 1 {
		t.Fatalf("candidate alias did not merge the local add: %d/1", n)
	}
	if bs := round2State(t, b).Blocked; len(bs) != 0 {
		t.Fatalf("stale blocked record remains after candidate alias merge: %+v", bs)
	}
	if _, e = syncLibrary(b, db); e != nil {
		t.Fatalf("a settled sync still reports blocked: %v", e)
	}
}
