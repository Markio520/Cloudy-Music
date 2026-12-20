package app

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Emulate a v1 server at the HTTP boundary. Everything except the optional
// order endpoint is served by the real temporary loopback server.
func scopeWithoutOrder(t *testing.T, d cloud.Device) cloud.Device {
	t.Helper()
	u, err := url.Parse(d.Base)
	repairCheck(t, err)
	proxy := httputil.NewSingleHostReverseProxy(u)
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/order" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(p.Close)
	d.Base = p.URL
	return d
}

func TestScopeLegacyOrderKeepsLocalEdit(t *testing.T) {
	srv, dev := round2Cloud(t)
	old := scopeWithoutOrder(t, dev)
	db, _ := round2DB(t)
	x, y := round2bTrack("x"), round2bTrack("y")
	id := integrationEdit(t, db, "create", 0, "Legacy", x, y)
	repairSync(t, db, old)
	likes, both := scopeLikes, scopeBoth
	integrationSync(t, db, old, &likes, false, nil)
	integrationEdit(t, db, "reorder", id, "", y, x)
	plan, err := prepareScopedSyncPlan(db, old, false, 0, &both)
	repairCheck(t, err)
	if len(plan.r.PendingOrders) != 1 {
		t.Fatal("expected one queued local order")
	}
	pendingID := plan.r.PendingOrders[0].ID
	repairCheck(t, executeSyncPlan(t.Context(), plan))
	rows, err := commitSyncPlan(db, plan, false)
	repairCheck(t, err)
	check := func(rows []model.Playlist) {
		t.Helper()
		pl := round2bFindList(rows, "Legacy")
		if pl == nil || !slices.Equal(integrationKeys(pl.Tracks), []string{"y", "x"}) {
			t.Fatal("server without order support reset local order")
		}
		pending := round2State(t, db).PendingOrders
		if len(pending) != 1 || pending[0].ID != pendingID {
			t.Fatal("unconfirmed order lost its original operation ID")
		}
	}
	check(rows)
	round2Like(t, db, round2bTrack("new-like"))
	check(integrationSync(t, db, old, nil, false, nil))
	if !round2HasKey(round2Changes(t, dev), "new-like") {
		t.Fatal("unavailable order endpoint blocked main sync")
	}
	// Upgrade: send the pending order once. A fresh device must see it.
	integrationSync(t, db, dev, nil, false, nil)
	integrationSync(t, db, dev, nil, false, nil)
	if len(round2State(t, db).PendingOrders) != 0 {
		t.Fatal("confirmed order still queued")
	}
	out, ok, err := dev.ExchangeOrder(t.Context(), cloud.OrderBatch{})
	repairCheck(t, err)
	if !ok || out.After != 1 {
		t.Fatalf("expected one order operation after upgrade, got version %d", out.After)
	}
	peer, _ := round2DB(t)
	pl := round2bFindList(repairSync(t, peer, round2bPair(t, srv)), "Legacy")
	if pl == nil || !slices.Equal(integrationKeys(pl.Tracks), []string{"y", "x"}) {
		t.Fatal("the peer did not receive the preserved order")
	}
}

// The missing endpoint must neither block main sync nor falsely advance a
// lagging category's order cursor to the other category's high-water mark.
func TestScopeLegacyOrderSplitCursors(t *testing.T) {
	srv, dev := round2Cloud(t)
	writer := round2bPair(t, srv)
	db, _ := round2DB(t)
	x, y := round2bTrack("x"), round2bTrack("y")
	id := integrationEdit(t, db, "create", 0, "Mixed", x, y)
	lists, both := scopePlaylists, scopeBoth
	integrationSync(t, db, dev, &lists, false, nil)
	_, err := writer.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{
		{ID: cloud.ID(), Kind: "add", List: "likes", Song: shareSong(x)},
		{ID: cloud.ID(), Kind: "add", List: "likes", Song: shareSong(y)},
	}})
	repairCheck(t, err)
	_, ok, err := writer.ExchangeOrder(t.Context(), cloud.OrderBatch{Updates: []cloud.OrderUpdate{{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{{Source: "demo", Key: "y"}, {Source: "demo", Key: "x"}}}}})
	repairCheck(t, err)
	if !ok {
		t.Fatal("expected a capable fixture")
	}
	integrationEdit(t, db, "reorder", id, "", y, x)
	integrationSync(t, db, dev, nil, false, nil)
	before := round2State(t, db)
	if before.cursor(true).Orders != 0 || before.cursor(false).Orders != 2 {
		t.Fatal("fixture did not produce distinct order cursors")
	}
	old := scopeWithoutOrder(t, dev)
	round2Like(t, db, round2bTrack("mine"))
	rows := integrationSync(t, db, old, &both, false, nil)
	if len(integrationLikes(t, rows)) != 3 || !round2HasKey(round2Changes(t, writer), "mine") {
		t.Fatal("favorites did not merge without order support")
	}
	after := round2State(t, db)
	if after.cursor(true).Orders != 0 || after.cursor(false).Orders != 2 {
		t.Fatal("unsupported order exchange advanced or rewound a cursor")
	}
	rows = integrationSync(t, db, dev, nil, false, nil)
	if keys := integrationLikes(t, rows); !slices.Equal(keys, []string{"mine", "x", "y"}) {
		t.Fatalf("catch-up skipped the earlier favorites order: %v", keys)
	}
}

// A re-like changes insertion order without creating a new order snapshot.
// Rewinding to catch up playlists must not reapply the old favorites order.
func TestScopeCatchupDoesNotReplayOrder(t *testing.T) {
	_, d := round2Cloud(t)
	db, _ := round2DB(t)
	change := func(kind, key string) cloud.Change {
		return cloud.Change{ID: cloud.ID(), Kind: kind, List: "likes", Song: shareSong(round2bTrack(key))}
	}
	_, err := d.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{change("add", "a"), change("add", "b")}})
	repairCheck(t, err)
	_, ok, err := d.ExchangeOrder(t.Context(), cloud.OrderBatch{Updates: []cloud.OrderUpdate{{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{{Source: "demo", Key: "b"}, {Source: "demo", Key: "a"}}}}})
	repairCheck(t, err)
	if !ok {
		t.Fatal("expected a capable fixture")
	}
	likes, both := scopeLikes, scopeBoth
	r := integrationSync(t, db, d, &likes, false, nil)
	if !slices.Equal(integrationLikes(t, r), []string{"a", "b"}) {
		t.Fatal("bad initial ordering")
	}
	_, err = d.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{change("remove", "b"), change("add", "b")}})
	repairCheck(t, err)
	r = integrationSync(t, db, d, nil, false, nil)
	if !slices.Equal(integrationLikes(t, r), []string{"b", "a"}) {
		t.Fatal("re-like not applied")
	}
	r = integrationSync(t, db, d, &both, false, nil)
	if !slices.Equal(integrationLikes(t, r), []string{"b", "a"}) {
		t.Fatal("already applied order replayed")
	}
}
