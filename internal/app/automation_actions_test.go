package app

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/netease"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// The commands the MCP server learns from hello are the ones
// automationAction carries out: a command added to one and not the other
// would be offered and refused, or work unannounced.
func TestAutomationActionsListed(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "automation.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Carried out by the socket itself, after fetching off the main thread.
	handled := []string{"play_files", "search", "play_song", "play_playlist"}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "automationAction" {
			continue
		}
		// The cases of its outer switch, not those inside one case.
		for _, s := range fn.Body.List {
			sw, ok := s.(*ast.SwitchStmt)
			if !ok {
				continue
			}
			for _, c := range sw.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok {
						name, _ := strconv.Unquote(lit.Value)
						handled = append(handled, name)
					}
				}
			}
		}
	}
	var listed []string
	for _, a := range automationActions {
		if a.About == "" || slices.Contains(listed, a.Name) {
			t.Errorf("%q is listed twice or without a description", a.Name)
		}
		listed = append(listed, a.Name)
	}
	slices.Sort(handled)
	slices.Sort(listed)
	if !slices.Equal(handled, listed) {
		t.Fatalf("automationAction handles %v\nautomationActions lists %v", handled, listed)
	}
}

// Setting the heart twice keeps the same edit, and a refusal restores it for both the player and MCP.
func TestAutomationSetLiked(t *testing.T) {
	old := likeSong
	defer func() { likeSong = old }()
	type call struct {
		id   int64
		like bool
	}
	calls := make(chan call, 2)
	likeSong = func(id int64, like bool) error { calls <- call{id, like}; return nil }
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	tr := netease.Track{ID: 7, LocalPath: "matched.mp3"}
	a.pl.Cue([]netease.Track{tr})
	for _, like := range []bool{true, false} {
		req := automationRequest{Action: "set_liked", ID: tr.ID, Enabled: &like}
		for range 2 {
			if err := a.automationAction(req); err != nil {
				t.Fatal(err)
			}
			if s := a.automationState(); !s.CanLike || s.Liked != like || a.isLiked(&tr) != like {
				t.Fatalf("set_liked(%t): can_like=%t, liked=%t, heart=%t", like, s.CanLike, s.Liked, a.isLiked(&tr))
			}
		}
		flushTestLike(a, tr.ID)
		if got := wait(t, calls, "the heart edit"); got != (call{tr.ID, like}) {
			t.Fatalf("wrong NetEase request: %+v", got)
		}
		var err error
		if !like {
			err = errors.New("offline")
		}
		a.likeAnswered(a.accountGen, tr.ID, like, err)
	}
	if !a.automationState().Liked || !a.isLiked(&tr) || len(a.likeEdits) != 0 {
		t.Fatal("the refused unlike did not restore the heart")
	}
}

// A stale or incomplete request, a missing account or an unmatched file must not edit a heart or open login.
func TestAutomationLikeGuards(t *testing.T) {
	a := newTestApp()
	req := automationRequest{Action: "set_liked", ID: 7, Enabled: new(true)}
	reject := func(canLike bool) {
		t.Helper()
		if s := a.automationState(); s.CanLike != canLike || s.Liked {
			t.Fatalf("can_like=%t, liked=%t", s.CanLike, s.Liked)
		}
		if a.automationAction(req) == nil || a.login.open || len(a.likeEdits) != 0 {
			t.Fatalf("unsafe heart request: %+v", req)
		}
	}
	a.profile = &netease.Profile{UserID: 1}
	reject(false)
	a.pl.Cue([]netease.Track{{ID: -7, LocalPath: "unknown.mp3"}})
	reject(false)
	a.pl.Cue([]netease.Track{{ID: 8}})
	reject(true) // song changed since the caller read track.id
	req.ID = 0
	reject(true)
	req.ID, req.Enabled = 8, nil
	reject(true)
	req.Enabled = new(true)
	a.profile = nil
	reject(false)
}

// Old clients cannot invoke a removed service directly or navigate to one of its pages.
func TestAutomationIndependentCommands(t *testing.T) {
	old := independent
	independent = true
	defer func() { independent = old }()
	a := newTestApp()
	for _, name := range []string{"play_playlist", "open_song_recognition", "close_song_recognition", "together_open", "together_create", "together_join", "together_leave"} {
		if _, err := a.automate(automationRequest{Action: name}); err == nil || !strings.Contains(err.Error(), "unknown application action") || strings.Contains(automationActionNames(), name) {
			t.Errorf("%s is still available: %v", name, err)
		}
	}
	for _, page := range []string{"album", "user", "fm", "cloud", "podcast", "podcasts", "artist", "charts"} {
		if _, err := automationRoute(page, 123, ""); err == nil || slices.Contains(automationPageNames(), page) {
			t.Errorf("unexpected route %q", page)
		}
	}
	if _, err := automationRoute("playlist", likedCollection, ""); err != nil {
		t.Fatal(err)
	}
	if err := a.automationAction(automationRequest{Action: "navigate", Page: "playlist", ID: 123}); err == nil {
		t.Fatal("opened a playlist outside the local library")
	}
}

// Echoing the exact ID of a file can change its local heart without login or rounding.
func TestAutomationIndependentLike(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	const id int64 = -4000000000000000001
	a.pl.Cue([]netease.Track{{ID: id, Name: "sample", LocalPath: "sample.wav"}})
	req := automationRequest{Action: "set_liked", Enabled: new(true), Args: map[string]any{"id": strconv.FormatInt(id, 10)}}
	req.ID = id + 1
	if a.automationAction(req) == nil {
		t.Fatal("accepted conflicting IDs")
	}
	req.ID = 0
	for _, enabled := range []bool{true, false} {
		req.Enabled = &enabled
		if err := a.automationAction(req); err != nil {
			t.Fatal(err)
		}
		next()
		if s := a.automationState(); !s.CanLike || s.Liked != enabled || s.SignedIn || a.login.open {
			t.Fatalf("set_liked(%t): can_like=%t liked=%t signed_in=%t", enabled, s.CanLike, s.Liked, s.SignedIn)
		}
	}
}

// The mode follows the player in both directions and invalid commands leave it alone.
func TestAutomationPlayMode(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 7}, {ID: 8}})
	set := func(mode any) error {
		return a.automationAction(automationRequest{Action: "set_play_mode", Args: map[string]any{"mode": mode}})
	}
	for _, tc := range []struct {
		name string
		mode player.PlayMode
	}{{"shuffle", player.ModeShuffle}, {"order", player.ModeOrder}, {"one", player.ModeOne}, {"loop", player.ModeLoop}} {
		if err := set(tc.name); err != nil {
			t.Fatal(err)
		}
		if s := a.automationState(); a.pl.Mode() != tc.mode || s.PlayMode != tc.name || s.Track.ID != 7 {
			t.Fatalf("set %q: mode=%v, play_mode=%q, track=%v", tc.name, a.pl.Mode(), s.PlayMode, s.Track)
		}
	}
	a.pl.CycleMode()
	for _, invalid := range []any{nil, "", "repeat", 1} {
		if set(invalid) == nil || a.automationState().PlayMode != "one" {
			t.Fatalf("bad mode %v accepted or changed single repeat", invalid)
		}
	}
}
