package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Use the same three phases as the library worker, with a deterministic slot
// for a local edit after the network reply but before SQLite commit.
func integrationSync(t *testing.T, db *sql.DB, d cloud.Device, choice *libraryScope, switchLib bool, edit func()) []model.Playlist {
	t.Helper()
	p, err := prepareScopedSyncPlan(db, d, switchLib, 0, choice)
	repairCheck(t, err)
	repairCheck(t, executeSyncPlan(t.Context(), p))
	if edit != nil {
		edit()
	}
	rows, err := commitSyncPlan(db, p, edit != nil)
	repairCheck(t, err)
	rows, err = syncPlaylistImportExtras(t.Context(), db, p, rows)
	repairCheck(t, err)
	return rows
}

func integrationEdit(t *testing.T, db *sql.DB, kind string, id int64, name string, tracks ...model.Track) int64 {
	t.Helper()
	rows, err := transactLibrary(db, libraryCommand{kind: kind, id: id, name: name, tracks: tracks})
	repairCheck(t, err)
	if kind == "create" {
		return rows[0].ID
	}
	return id
}

func integrationLikes(t *testing.T, rows []model.Playlist) []string {
	t.Helper()
	for _, pl := range rows {
		if pl.ID == likedCollection {
			return integrationKeys(pl.Tracks)
		}
	}
	t.Fatal("sync did not return the full local library")
	return nil
}

func integrationKeys(tracks []model.Track) []string {
	keys := make([]string, len(tracks))
	for i, tr := range tracks {
		keys[i] = tr.SourceKey
	}
	return keys
}

// A full page belonging only to the other scope must not end pagination.
// The order endpoint returns only each list's latest snapshot, so versions
// deliberately have gaps and the likes order is on the second page.
func TestScopeIntegrationPagedCatchup(t *testing.T) {
	srv, writer := round2Cloud(t)
	const n = 102
	var ops []cloud.Change
	add := func(id, key string) {
		ops = append(ops, cloud.Change{ID: cloud.ID(), Kind: "add", List: id, Song: shareSong(round2bTrack(key))})
	}
	for i := range n {
		add("likes", fmt.Sprintf("f%d", i))
	}
	var orders []cloud.OrderUpdate
	order := func(id, a, b string) {
		orders = append(orders, cloud.OrderUpdate{ID: cloud.ID(), List: id, Songs: []cloud.OrderSong{{Source: "demo", Key: a}, {Source: "demo", Key: b}}})
	}
	for i := range n {
		id := cloud.ID()
		ops = append(ops, cloud.Change{ID: cloud.ID(), Kind: "create", List: id, Name: fmt.Sprintf("list%d", i)})
		add(id, "a")
		add(id, "b")
		order(id, "a", "b")
		order(id, "b", "a")
	}
	order("likes", "f1", "f0")
	for batch := range slices.Chunk(ops, 100) {
		_, err := writer.Exchange(t.Context(), cloud.Batch{Changes: batch})
		repairCheck(t, err)
	}
	for batch := range slices.Chunk(orders, 64) {
		_, supported, err := writer.ExchangeOrder(t.Context(), cloud.OrderBatch{Updates: batch})
		repairCheck(t, err)
		if !supported {
			t.Fatal("order endpoint unavailable")
		}
	}
	for _, tc := range []struct {
		name  string
		first libraryScope
	}{{"likes", scopeLikes}, {"playlists", scopePlaylists}, {"neither", scopeNeither}} {
		t.Run(tc.name, func(t *testing.T) {
			db, path := round2DB(t)
			dev := round2bPair(t, srv)
			integrationSync(t, db, dev, &tc.first, false, nil)
			repairCheck(t, db.Close())
			db, err := sql.Open("sqlite", path)
			repairCheck(t, err)
			db.SetMaxOpenConns(1)
			defer db.Close()
			check := func(rows []model.Playlist, likes, lists bool) {
				t.Helper()
				keys := integrationLikes(t, rows)
				if likes {
					if len(keys) != n || keys[n-2] != "f0" || keys[n-1] != "f1" {
						t.Fatalf("wrong favorites count/order: %v", keys)
					}
				} else if len(keys) != 0 {
					t.Fatal("received unselected favorites")
				}
				count := 0
				for _, pl := range rows {
					if pl.ID <= 0 {
						continue
					}
					count++
					if !slices.Equal(integrationKeys(pl.Tracks), []string{"b", "a"}) {
						t.Fatalf("order lost: %s", pl.Name)
					}
				}
				if lists && count != n || !lists && count != 0 {
					t.Fatalf("received %d playlists (enabled=%t)", count, lists)
				}
			}
			check(integrationSync(t, db, dev, nil, false, nil), tc.first == scopeLikes, tc.first == scopePlaylists)
			both := libraryScope(scopeBoth)
			check(integrationSync(t, db, dev, &both, false, nil), true, true)
			check(integrationSync(t, db, dev, nil, false, nil), true, true)
			if got := len(round2Changes(t, writer)); got != len(ops) {
				t.Fatalf("catch-up generated %d spurious changes", got-len(ops))
			}
		})
	}
}

func TestScopeIntegrationManifestIsolation(t *testing.T) {
	f := newPlaylistImportSyncFixture(t, "repeat")
	repairSync(t, f.a, f.devA)
	asOf := time.Now().Unix()
	snapshot := func() cloud.ExtrasBatch {
		t.Helper()
		start := time.Now().Unix()
		out, ok, err := f.devA.ExchangeExtras(t.Context(), cloud.ExtrasBatch{})
		end := time.Now().Unix()
		repairCheck(t, err)
		if !ok || playlistImportExtraFromItems(out.Items) == nil {
			t.Fatal("missing import manifest")
		}
		// The loopback server calculates Age at read time, in whole seconds.
		// Check each response against its request window, then compare both
		// snapshots at the same instant, including the original UpdatedAt.
		for i, item := range out.Items {
			lo, hi := max(0, start-item.UpdatedAt), max(0, end-item.UpdatedAt)
			if item.Age < lo || item.Age > hi {
				t.Fatalf("%s age %d outside request window [%d, %d]", item.Kind, item.Age, lo, hi)
			}
			out.Items[i].Age = max(0, asOf-item.UpdatedAt)
		}
		return out
	}
	before := snapshot()
	target, err := url.Parse(f.devB.Base)
	repairCheck(t, err)
	proxy := httputil.NewSingleHostReverseProxy(target)
	var requests atomic.Int32
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/extras") {
			requests.Add(1)
		}
		proxy.ServeHTTP(w, r)
	}))
	defer front.Close()
	dev := f.devB
	dev.Base = front.URL
	likes, both := libraryScope(scopeLikes), libraryScope(scopeBoth)
	round2Like(t, f.b, round2bTrack("local"))
	rows := integrationSync(t, f.b, dev, &likes, false, nil)
	if requests.Load() != 0 || round2bFindList(rows, "Imported") != nil || !reflect.DeepEqual(before, snapshot()) {
		t.Fatal("likes-only sync exchanged, applied or modified an import manifest")
	}
	rows = integrationSync(t, f.b, dev, &both, false, nil)
	pl := round2bFindList(rows, "Imported")
	if requests.Load() == 0 || pl == nil || playlistImportSyncCount(t, f.b, pl.ID) != len(f.entries) || !slices.Equal(playlistImportSyncTrackNames(pl.Tracks), playlistImportSyncWantNames(f.entries)) {
		t.Fatal("catch-up lost duplicate import rows, order or relinking")
	}
}

// A paused list stays editable. Both the local-only write made during a
// likes sync and the remote order/deletion must be reconciled on resumption.
func TestScopeIntegrationPauseAndEdit(t *testing.T) {
	srv, da := round2Cloud(t)
	da2 := round2bPair(t, srv)
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	first, second := round2bTrack("first"), round2bTrack("second")
	keep := integrationEdit(t, a, "create", 0, "Keep", first, second)
	gone := integrationEdit(t, a, "create", 0, "Gone", first)
	repairSync(t, a, da)
	original := repairSync(t, b, da2)
	localKeep := round2bFindList(original, "Keep").ID
	localGone := round2bFindList(original, "Gone").ID
	likes, both := libraryScope(scopeLikes), libraryScope(scopeBoth)
	integrationSync(t, b, da2, &likes, false, nil)
	integrationEdit(t, a, "reorder", keep, "", second, first)
	integrationEdit(t, a, "rename", keep, "Updated")
	integrationEdit(t, a, "delete", gone, "")
	round2Like(t, a, round2bTrack("active"))
	repairSync(t, a, da)
	count := len(round2Changes(t, da))
	integrationEdit(t, b, "add", localGone, "", round2bTrack("recover"))
	integrationSync(t, b, da2, nil, false, func() { integrationEdit(t, b, "add", localKeep, "", round2bTrack("offline")) })
	held := integrationSync(t, b, da2, nil, false, nil)
	check := func(lists []model.Playlist, name string, id int64, want ...string) {
		t.Helper()
		p := round2bFindList(lists, name)
		if p == nil || p.ID != id || !slices.Equal(integrationKeys(p.Tracks), want) {
			t.Fatalf("%q: want local id %d with %v, got %+v", name, id, want, p)
		}
	}
	check(held, "Keep", localKeep, "first", "second", "offline")
	check(held, "Gone", localGone, "first", "recover")
	if len(round2Changes(t, da)) != count || !slices.Equal(integrationLikes(t, held), []string{"active"}) {
		t.Fatal("paused edits uploaded, or likes did not advance")
	}
	resumed := integrationSync(t, b, da2, &both, false, nil)
	check(resumed, "Updated", localKeep, "second", "first", "offline")
	if round2bFindList(resumed, "Gone") != nil {
		t.Fatal("remote tombstone lost")
	}
	check(repairSync(t, a, da), "Updated", keep, "second", "first", "offline")
	integrationSync(t, b, da2, nil, false, nil)
	copies, err := listConflictCopies(b)
	repairCheck(t, err)
	if len(copies) != 1 || copies[0].Name != "Gone" || !slices.Equal(integrationKeys(copies[0].Tracks), []string{"first", "recover"}) {
		t.Fatalf("local edit to deleted list not recoverable exactly once: %+v", copies)
	}
}

// Simulate loss of the local commit after the server accepted the create.
// The next likes-only run can advance its cursor beyond those pending IDs.
func TestScopeIntegrationUncommittedCreate(t *testing.T) {
	for _, switching := range []bool{false, true} {
		t.Run(fmt.Sprintf("switch=%t", switching), func(t *testing.T) {
			_, dev := round2Cloud(t)
			db, path := round2DB(t)
			id := integrationEdit(t, db, "create", 0, "Interrupted", round2bTrack("before"))
			var original string
			if switching {
				_, old := round2Cloud(t)
				original = old.Library
				repairSync(t, db, old)
			}
			p, err := prepareScopedSyncPlan(db, dev, switching, 0, nil)
			repairCheck(t, err)
			repairCheck(t, executeSyncPlan(t.Context(), p))
			repairCheck(t, db.Close())
			db, err = sql.Open("sqlite", path)
			repairCheck(t, err)
			db.SetMaxOpenConns(1)
			defer db.Close()
			if switching && round2State(t, db).Library != original {
				t.Fatal("uncommitted switch replaced the active binding")
			}
			likes, both := libraryScope(scopeLikes), libraryScope(scopeBoth)
			round2Like(t, db, round2bTrack("like"))
			integrationSync(t, db, dev, &likes, switching, nil)
			integrationEdit(t, db, "add", id, "", round2bTrack("after"))
			integrationSync(t, db, dev, nil, false, nil)
			if ops := round2Changes(t, dev); len(ops) != 3 || round2HasKey(ops, "after") {
				t.Fatal("paused retry leaked new edit")
			}
			integrationSync(t, db, dev, &both, false, nil)
			rows := integrationSync(t, db, dev, nil, false, nil)
			pl := round2bFindList(rows, "Interrupted")
			ops := round2Changes(t, dev)
			if round2bCountKind(ops, "create") != 1 || len(ops) != 4 || pl == nil || pl.ID != id || !slices.Equal(integrationKeys(pl.Tracks), []string{"before", "after"}) {
				t.Fatalf("retry duplicated or lost a change: %+v", ops)
			}
		})
	}
}

func TestScopeIntegrationSwitchPreservesRemoteLikes(t *testing.T) {
	_, oldDev := round2Cloud(t)
	target, writer := round2Cloud(t)
	local, _ := round2DB(t)
	peer, _ := round2DB(t)
	round2Like(t, local, round2bTrack("here"))
	integrationEdit(t, local, "create", 0, "Private", round2bTrack("unselected"))
	repairSync(t, local, oldDev)
	round2Like(t, peer, round2bTrack("there"))
	repairSync(t, peer, writer)
	likes := libraryScope(scopeLikes)
	next := round2bPair(t, target)
	integrationSync(t, local, next, &likes, true, nil)
	rows := integrationSync(t, local, next, nil, false, nil)
	if round2bFindList(rows, "Private") == nil {
		t.Fatal("local unselected playlist lost on switch")
	}
	for _, r := range [][]model.Playlist{rows, repairSync(t, peer, writer)} {
		keys := integrationLikes(t, r)
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"here", "there"}) {
			t.Fatalf("switch did not merge both favorites: %v", keys)
		}
	}
	ops := round2Changes(t, writer)
	if len(ops) != 2 || round2bCountKind(ops, "add") != 2 || round2HasKey(ops, "unselected") {
		t.Fatal("switch issued a removal or uploaded unselected data")
	}
}

// A delivered but uncommitted order must keep its operation ID across a
// pause. Reissuing it with a fresh ID would override the newer peer order.
func TestScopeIntegrationUncommittedOrder(t *testing.T) {
	srv, writer := round2Cloud(t)
	reader := round2bPair(t, srv)
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	x, y, z := round2bTrack("x"), round2bTrack("y"), round2bTrack("z")
	id := integrationEdit(t, a, "create", 0, "Mix", x, y, z)
	repairSync(t, a, writer)
	peer := round2bFindList(repairSync(t, b, reader), "Mix")
	if peer == nil {
		t.Fatal("missing initial playlist")
	}
	integrationEdit(t, b, "reorder", peer.ID, "", y, x, z)
	p, err := prepareScopedSyncPlan(b, reader, false, 0, nil)
	repairCheck(t, err)
	repairCheck(t, executeSyncPlan(t.Context(), p))
	check := func(rows []model.Playlist, keys ...string) {
		t.Helper()
		pl := round2bFindList(rows, "Mix")
		if pl == nil || !slices.Equal(integrationKeys(pl.Tracks), keys) {
			t.Fatalf("expected Mix order %v, got %+v", keys, pl)
		}
	}
	check(repairSync(t, a, writer), "y", "x", "z")
	integrationEdit(t, a, "reorder", id, "", z, x, y)
	repairSync(t, a, writer)
	likes, both := libraryScope(scopeLikes), libraryScope(scopeBoth)
	check(integrationSync(t, b, reader, &likes, false, nil), "y", "x", "z")
	check(integrationSync(t, b, reader, &both, false, nil), "z", "x", "y")
	out, ok, err := writer.ExchangeOrder(t.Context(), cloud.OrderBatch{})
	repairCheck(t, err)
	if !ok || out.After != 2 {
		t.Fatalf("stale order was republished, revision %d", out.After)
	}
}
