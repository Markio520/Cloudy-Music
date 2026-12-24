package app

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
	"github.com/egoist/mygo/ui"
)

// restartCloud is a server that can go back to an older backup, with the two
// devices of one listener.
type restartCloud struct {
	t      *testing.T
	dir    string
	srv    *cloud.Server
	da, db cloud.Device
	snap   string
}

func newRestartCloud(t *testing.T) *restartCloud {
	t.Helper()
	c := &restartCloud{t: t, dir: t.TempDir()}
	c.start()
	c.da, c.db = round2bPair(t, c.srv), round2bPair(t, c.srv)
	return c
}

func (c *restartCloud) start() {
	c.t.Helper()
	srv, err := cloud.Start(c.dir, "127.0.0.1:0", "")
	repairCheck(c.t, err)
	c.srv = srv
	c.t.Cleanup(srv.Close)
	c.da.Base, c.db.Base = srv.Base, srv.Base
}

func (c *restartCloud) backup() {
	c.t.Helper()
	path, err := c.srv.Backup()
	repairCheck(c.t, err)
	c.snap = path
}

func (c *restartCloud) goBack() {
	c.t.Helper()
	c.srv.Close()
	_, err := cloud.RestoreServerBackup(c.dir, c.snap, true)
	repairCheck(c.t, err)
	c.start()
}

func restartStopped(t *testing.T, db *sql.DB, d cloud.Device) {
	t.Helper()
	if _, err := syncLibrary(db, d); !errors.Is(err, syncclient.ErrCursorRollback) {
		t.Fatalf("sync did not stop after the restore: %v", err)
	}
}

func restartSync(t *testing.T, db *sql.DB, d cloud.Device) []model.Playlist {
	t.Helper()
	repairCheck(t, restartReplica(db, d.Library))
	return repairSync(t, db, d)
}

func restartKeys(t *testing.T, rows []model.Playlist, name string, want ...string) {
	t.Helper()
	pl := round2bFindList(rows, name)
	if pl == nil {
		t.Fatalf("playlist %q is missing", name)
	}
	if got := integrationKeys(pl.Tracks); !slices.Equal(got, want) {
		t.Fatalf("%q = %v, want %v", name, got, want)
	}
}

func restartLikes(t *testing.T, rows []model.Playlist, want ...string) {
	t.Helper()
	got := slices.Sorted(slices.Values(integrationLikes(t, rows)))
	if !slices.Equal(got, want) {
		t.Fatalf("likes = %v, want %v", got, want)
	}
}

// What this device did after the backup goes up again, what the cloud got in
// the meantime comes here, and nothing is uploaded twice or removed.
func TestRestartSyncMergesBothSides(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	round2Like(t, a, round2bTrack("before"))
	kept := integrationEdit(t, a, "create", 0, "old name", round2bTrack("one"))
	repairSync(t, a, c.da)
	c.backup()
	round2Like(t, a, round2bTrack("after"))
	integrationEdit(t, a, "add", kept, "", round2bTrack("two"))
	integrationEdit(t, a, "rename", kept, "new name")
	integrationEdit(t, a, "create", 0, "made later", round2bTrack("x"), round2bTrack("y"))
	repairSync(t, a, c.da)

	c.goBack()
	round2Like(t, b, round2bTrack("cloud only"))
	repairSync(t, b, c.db)
	restartStopped(t, a, c.da)
	restartStopped(t, a, c.da)
	before := len(round2Changes(t, c.da))

	rows := restartSync(t, a, c.da)
	restartLikes(t, rows, "after", "before", "cloud only")
	restartKeys(t, rows, "new name", "one", "two")
	restartKeys(t, rows, "made later", "x", "y")
	sent := round2Changes(t, c.da)[before:]
	for kind, want := range map[string]int{"add": 4, "create": 1, "rename": 1, "remove": 0, "delete": 0} {
		if got := round2bCountKind(sent, kind); got != want {
			t.Errorf("sent %d %s, want %d", got, kind, want)
		}
	}
	rows = repairSync(t, b, c.db)
	restartLikes(t, rows, "after", "before", "cloud only")
	restartKeys(t, rows, "new name", "one", "two")
	restartKeys(t, rows, "made later", "x", "y")

	// From here on it is an ordinary sync again, removals included.
	total := len(round2Changes(t, c.da))
	repairSync(t, a, c.da)
	if got := len(round2Changes(t, c.da)); got != total {
		t.Fatalf("a repeated sync sent %d more changes", got-total)
	}
	integrationEdit(t, a, "like", likedCollection, "", round2bTrack("before"))
	repairSync(t, a, c.da)
	restartLikes(t, repairSync(t, b, c.db), "after", "cloud only")
}

// Two devices stopped by the same restore must not end up with two copies of a
// playlist both of them had.
func TestRestartSyncBothDevices(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	c.backup()
	integrationEdit(t, a, "create", 0, "shared", round2bTrack("one"), round2bTrack("two"))
	repairSync(t, a, c.da)
	repairSync(t, b, c.db)
	c.goBack()
	restartStopped(t, a, c.da)
	restartStopped(t, b, c.db)
	restartSync(t, a, c.da)
	restartSync(t, b, c.db)
	for _, rows := range [][]model.Playlist{repairSync(t, a, c.da), repairSync(t, b, c.db)} {
		restartKeys(t, rows, "shared", "one", "two")
	}
	if round2bPlaylistCount(t, a) != 1 || round2bPlaylistCount(t, b) != 1 {
		t.Fatal("playlist was duplicated")
	}
}

// Songs and playlists removed here while sync was stopped stay removed.
func TestRestartSyncKeepsLocalRemovals(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	round2Like(t, a, round2bTrack("gone"))
	round2Like(t, a, round2bTrack("stays"))
	id := integrationEdit(t, a, "create", 0, "mix", round2bTrack("one"), round2bTrack("two"))
	dropped := integrationEdit(t, a, "create", 0, "dropped", round2bTrack("z"))
	repairSync(t, a, c.da)
	c.backup()
	round2Like(t, a, round2bTrack("after"))
	repairSync(t, a, c.da)
	c.goBack()
	restartStopped(t, a, c.da)
	round2Like(t, a, round2bTrack("gone"))
	integrationEdit(t, a, "remove", id, "", round2bTrack("one"))
	integrationEdit(t, a, "delete", dropped, "")
	rows := restartSync(t, a, c.da)
	restartLikes(t, rows, "after", "stays")
	restartKeys(t, rows, "mix", "two")
	b, _ := round2DB(t)
	rows = repairSync(t, b, c.db)
	restartLikes(t, rows, "after", "stays")
	restartKeys(t, rows, "mix", "two")
	if round2bFindList(rows, "dropped") != nil {
		t.Fatal("a playlist deleted here came back")
	}
}

// A connection lost halfway leaves a library that can simply try again.
func TestRestartSyncRetriesAfterLostConnection(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	round2Like(t, a, round2bTrack("before"))
	repairSync(t, a, c.da)
	c.backup()
	round2Like(t, a, round2bTrack("after"))
	integrationEdit(t, a, "create", 0, "later", round2bTrack("x"))
	repairSync(t, a, c.da)
	c.goBack()
	b, _ := round2DB(t)
	round2Like(t, b, round2bTrack("cloud only"))
	repairSync(t, b, c.db)
	restartStopped(t, a, c.da)

	target, err := url.Parse(c.da.Base)
	repairCheck(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)
	var calls, allowed atomic.Int64
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > allowed.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		forward.ServeHTTP(w, r)
	}))
	defer gate.Close()
	broken := c.da
	broken.Base = gate.URL
	repairCheck(t, restartReplica(a, c.da.Library))
	failed := 0
	for n := range int64(12) {
		calls.Store(0)
		allowed.Store(n)
		if _, err := syncLibrary(a, broken); err == nil {
			break
		}
		failed++
		if n := round2LikedN(t, a); n < 2 {
			t.Fatalf("lost songs while retrying: %d", n)
		}
	}
	if failed < 2 {
		t.Fatalf("the connection was only lost %d times", failed)
	}
	restartLikes(t, repairSync(t, a, c.da), "after", "before", "cloud only")
	rows := repairSync(t, b, c.db)
	restartLikes(t, rows, "after", "before", "cloud only")
	restartKeys(t, rows, "later", "x")
	changes := round2Changes(t, c.da)
	if round2bCountKind(changes, "add") != 4 || round2bCountKind(changes, "create") != 1 || round2bCountKind(changes, "remove") != 0 {
		t.Fatalf("retrying sent changes twice: %d", len(changes))
	}
}

// Playlists paused during the restart are merged when they are turned on again.
func TestRestartSyncPausedPlaylistsMergeLater(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	id := integrationEdit(t, a, "create", 0, "mix", round2bTrack("one"))
	repairSync(t, a, c.da)
	c.backup()
	integrationEdit(t, a, "add", id, "", round2bTrack("two"))
	round2Like(t, a, round2bTrack("after"))
	likes, both := scopeLikes, scopeBoth
	repairSync(t, a, c.da)
	integrationSync(t, a, c.da, &likes, false, nil)
	c.goBack()
	pl := round2bFindList(repairSync(t, b, c.db), "mix")
	integrationEdit(t, b, "add", pl.ID, "", round2bTrack("cloud only"))
	repairSync(t, b, c.db)
	restartStopped(t, a, c.da)

	rows := restartSync(t, a, c.da)
	restartLikes(t, rows, "after")
	restartKeys(t, rows, "mix", "one", "two")
	if round2State(t, a).Scope.Choice != syncclient.ScopeLikes {
		t.Fatal("restart changed the sync scope")
	}
	rows = integrationSync(t, a, c.da, &both, false, nil)
	rows = repairSync(t, b, c.db)
	mix := round2bFindList(rows, "mix")
	if mix == nil || len(mix.Tracks) != 3 {
		t.Fatalf("other device: %v", rows)
	}
	mix = round2bFindList(repairSync(t, a, c.da), "mix")
	if got := slices.Sorted(slices.Values(integrationKeys(mix.Tracks))); !slices.Equal(got, []string{"cloud only", "one", "two"}) {
		t.Fatalf("this device: %v", got)
	}
}

// A playlist the cloud has deleted but this device still has goes up as a new
// one: starting over deletes nothing.
func TestRestartSyncKeepsPlaylistDeletedInCloud(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	integrationEdit(t, a, "create", 0, "mix", round2bTrack("one"))
	repairSync(t, a, c.da)
	c.backup()
	round2Like(t, a, round2bTrack("after"))
	repairSync(t, a, c.da)
	c.goBack()
	pl := round2bFindList(repairSync(t, b, c.db), "mix")
	integrationEdit(t, b, "delete", pl.ID, "")
	repairSync(t, b, c.db)
	restartStopped(t, a, c.da)
	restartKeys(t, restartSync(t, a, c.da), "mix", "one")
	restartKeys(t, repairSync(t, a, c.da), "mix", "one")
	restartKeys(t, repairSync(t, b, c.db), "mix", "one")
}

// An imported playlist keeps its order and gets its import list back.
func TestRestartSyncImportedPlaylist(t *testing.T) {
	c := newRestartCloud(t)
	a, pa := round2DB(t)
	b, pb := round2DB(t)
	_, err := migrateLibrary(a, pa)
	repairCheck(t, err)
	_, err = migrateLibrary(b, pb)
	repairCheck(t, err)
	repairSync(t, a, c.da)
	c.backup()
	playlistImportRevSave(t, a, &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv"}, playlistImportRevStars)
	want := playlistImportSyncTrackNames(round2bFindList(repairSync(t, a, c.da), "Imported").Tracks)
	c.goBack()
	restartStopped(t, a, c.da)
	restartSync(t, a, c.da)
	for i, rows := range [][]model.Playlist{repairSync(t, b, c.db), repairSync(t, a, c.da)} {
		pl := round2bFindList(rows, "Imported")
		if pl == nil || !slices.Equal(playlistImportSyncTrackNames(pl.Tracks), want) {
			t.Fatalf("device %d lost the order: %v", i, pl)
		}
		db := []*sql.DB{b, a}[i]
		if n := playlistImportSyncCount(t, db, pl.ID); n != 4 {
			t.Fatalf("device %d has %d import rows", i, n)
		}
	}
}

// Restarting needs a library that belongs to this cloud.
func TestRestartSyncRejectsOtherLibrary(t *testing.T) {
	c := newRestartCloud(t)
	a, _ := round2DB(t)
	round2Like(t, a, round2bTrack("one"))
	repairSync(t, a, c.da)
	before := round2State(t, a)
	if err := restartReplica(a, cloud.ID()); err == nil {
		t.Fatal("restarted against another library")
	}
	if r := round2State(t, a); r.Revision != before.Revision || r.Rejoin {
		t.Fatal("a refused restart changed the sync state")
	}
}

// The button takes the place of "sync now" only while sync is stopped, asks
// first, and goes away once both sides are merged.
func TestRestartSyncButton(t *testing.T) {
	c := newRestartCloud(t)
	dir := t.TempDir()
	settings := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	settings.setAutoSyncChoice(false)
	h := newAutoSyncHarness(t, dir, settings, c.da, false)
	like := func(key string) {
		h.read(func(a *app) bool {
			a.library.commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack(key)}}
			return true
		})
		h.wait(key, func(a *app) bool { return slices.Contains(integrationKeys(a.library.likes.Tracks), key) })
	}
	syncNow := func() {
		h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
		h.wait("sync", func(a *app) bool { return !a.privateCloud.busy })
	}
	like("before")
	syncNow()
	c.backup()
	like("after")
	syncNow()
	c.goBack()
	h.read(func(a *app) bool { a.privateCloud.device = c.da; return true })
	syncNow()

	show := func(a *app) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			c.Root().Background(a.pal.bg)
			k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}
			k.group("同步", func() { a.cloudSyncRows(k, dir) })
		}, 690, 950)
		settle(tt)
		return tt
	}
	h.read(func(a *app) bool {
		if !a.privateCloud.rolledBack || a.privateCloud.lastError == "" {
			t.Fatalf("not stopped: %q", a.privateCloud.lastError)
		}
		tt := show(a)
		saveFixFrame(t, tt, "restart-sync.png")
		if err := tt.Click("重新开始同步"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		saveFixFrame(t, tt, "restart-sync-confirm.png")
		if a.privateCloud.busy {
			t.Fatal("started without asking")
		}
		if err := tt.Click("确认重新开始同步"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		return true
	})
	h.wait("restart", func(a *app) bool { return !a.privateCloud.busy && !a.privateCloud.rolledBack })
	h.read(func(a *app) bool {
		if a.privateCloud.lastError != "" || len(a.library.likes.Tracks) != 2 {
			t.Fatalf("restart failed: %q", a.privateCloud.lastError)
		}
		if err := show(a).Click("重新开始同步"); err == nil {
			t.Fatal("the button stayed after a successful sync")
		}
		return true
	})
	if !serverHasLiked(t, c.da, "after") {
		t.Fatal("the song liked after the backup did not go up again")
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "*", "*.sqlite"))
	if len(backups) == 0 {
		t.Fatal("no local backup was made")
	}
}
