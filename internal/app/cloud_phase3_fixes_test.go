package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func TestPlainRowMenuSiblingsAccessibility(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	enabled := true
	menuClicks := 0
	rowLabel := "1. Demo Source"
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		c.Root().Background(a.pal.bg)
		k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true}
		k.group("音源", func() {
			k.rowOf(settingRow{
				label: rowLabel,
				desc:  "https://example.invalid",
				keep:  true,
				menu: func() [][]menuAction {
					return [][]menuAction{{{label: "编辑音源…", do: func() { menuClicks++ }}}}
				},
			}, func() {
				settingSwitch(c.Key("sw-demo"), &enabled).Label("音源开关 " + rowLabel)
			})
		})
		a.menuOverlay(c)
	}, 640, 320)
	settle(tt)

	// Sibling switch must be reachable and clickable without opening the row menu.
	if err := tt.Click("音源开关 " + rowLabel); err != nil {
		t.Fatalf("click sibling switch failed: %v", err)
	}
	settle(tt)
	if enabled {
		t.Fatal("sibling switch did not toggle")
	}
	if a.menu.open {
		t.Fatal("clicking sibling switch unexpectedly opened row menu")
	}

	// Sibling "更多操作" button must be reachable and open the menu.
	if err := tt.Click("更多操作 " + rowLabel); err != nil {
		t.Fatalf("click sibling more button failed: %v", err)
	}
	settle(tt)
	if !a.menu.open || !tt.HasText("编辑音源…") {
		t.Fatalf("more button did not open menu: open=%v texts=%v", a.menu.open, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	a.menu.closedAt = time.Now().Add(-time.Second)

	// Clicking and right-clicking the lead action label must also open the menu.
	for _, fn := range []func(string) error{tt.Click, tt.RightClick} {
		if err := fn(rowLabel); err != nil {
			t.Fatalf("row label action failed: %v", err)
		}
		settle(tt)
		if !a.menu.open || !tt.HasText("编辑音源…") {
			t.Fatalf("row label did not open menu")
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		a.menu.closedAt = time.Now().Add(-time.Second)
	}
}

func TestConfirmRemoteResumeDelegatesToTrackFromCloudSong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()

	// Two remote songs with equal Key length must NOT collide on Track.ID.
	s1 := cloud.Song{Source: "srcA", Key: "k1", Title: "Alpha", Artist: "Art1", Album: "Alb1", Duration: 120000}
	s2 := cloud.Song{Source: "srcA", Key: "k2", Title: "Beta", Artist: "Art2", Album: "Alb2", Duration: 150000}

	a.confirmRemoteResume(cloud.ProgressExtra{Song: s1, PositionMS: 1000})
	cur1 := a.pl.Current()
	if cur1 == nil {
		t.Fatal("expected current track after confirmRemoteResume(s1)")
	}
	a.confirmRemoteResume(cloud.ProgressExtra{Song: s2, PositionMS: 2000})
	cur2 := a.pl.Current()
	if cur2 == nil {
		t.Fatal("expected current track after confirmRemoteResume(s2)")
	}
	if cur1.ID == cur2.ID {
		t.Fatalf("equal-length keys collided on ID=%d", cur1.ID)
	}
	if cur1.ID != customsource.GlobalID(s1.Source, s1.Key) {
		t.Fatalf("cur1.ID = %d, want GlobalID %d", cur1.ID, customsource.GlobalID(s1.Source, s1.Key))
	}
	if len(cur2.Candidates) != 1 || cur2.PinnedSource != s2.Source {
		t.Fatalf("expected Candidates and PinnedSource populated, got %+v", *cur2)
	}

	// A song present only in a local playlist must resolve to that local track.
	localTrack := model.Track{
		ID:        987654,
		Name:      "Playlist Track",
		SourceID:  "srcP",
		SourceKey: "pk",
		Album:     model.Album{Name: "Local Album", PicURL: "https://img.example/cover.jpg"},
	}
	a.library.lists = []model.Playlist{{ID: 10, Name: "Mine", Tracks: []model.Track{localTrack}}}
	a.confirmRemoteResume(cloud.ProgressExtra{
		Song:       cloud.Song{Source: "srcP", Key: "pk", Title: "Playlist Track"},
		PositionMS: 500,
	})
	cur3 := a.pl.Current()
	if cur3 == nil || cur3.ID != localTrack.ID || cur3.Album.PicURL != localTrack.Album.PicURL {
		t.Fatalf("confirmRemoteResume did not match local playlist track: got %+v", cur3)
	}
}

func TestResetDisconnectedPreservesHostFields(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	calledPost := false
	s := privateCloudState{
		mode:            2,
		gen:             7,
		server:          srv,
		localServer:     localCloudServer{online: true, dir: "/srv/data"},
		conflictCopies:  []conflictCopy{{ID: "cp-1", Name: "Conflict"}},
		dataDirOverride: "/tmp/override",
		postOverride:    func(func()) { calledPost = true },
		device:          cloud.Device{Base: "https://cloud.invalid", Token: "tok", Library: "lib"},
		pendingBind:     true,
		revoked:         true,
		lastError:       "old error",
		summary:         "10 首收藏",
		restore:         &firstRestore{library: "lib"},
		autoSyncQueued:  true,
		busy:            true,
	}

	s.resetDisconnected(1)

	if s.mode != 1 {
		t.Fatalf("mode = %d, want 1", s.mode)
	}
	if s.gen != 8 {
		t.Fatalf("gen = %d, want 8", s.gen)
	}
	if s.server != srv {
		t.Fatal("server handle was lost")
	}
	if !s.localServer.online || s.localServer.dir != "/srv/data" {
		t.Fatalf("localServer was lost: %+v", s.localServer)
	}
	if len(s.conflictCopies) != 1 || s.conflictCopies[0].ID != "cp-1" {
		t.Fatalf("conflictCopies was lost: %+v", s.conflictCopies)
	}
	if s.dataDirOverride != "/tmp/override" {
		t.Fatalf("dataDirOverride was lost: %q", s.dataDirOverride)
	}
	if s.postOverride == nil {
		t.Fatal("postOverride was lost")
	}
	s.postOverride(func() {})
	if !calledPost {
		t.Fatal("postOverride did not invoke preserved closure")
	}
	if s.device.Token != "" || s.pendingBind || s.revoked || s.lastError != "" || s.summary != "" || s.restore != nil || s.autoSyncQueued || s.busy {
		t.Fatalf("connection state not cleared: %+v", s)
	}
}

func TestRestoreConflictTriggersAutoSync(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "library.sqlite")
	a := newTestApp()
	a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
	a.settings.setAutoSyncChoice(true)
	a.privateCloud.dataDirOverride = dir
	a.privateCloud.device = cloud.Device{Base: "http://127.0.0.1:1", Token: "tok", Library: "lib-1"}

	posts := make(chan func(), 16)
	a.privateCloud.postOverride = func(fn func()) { posts <- fn }

	a.startLibrary(dbPath, func(fn func()) { posts <- fn })
	t.Cleanup(func() {
		a.privateCloud.stopAutoTimers()
		a.flushLibrary()
	})
	// Drain initial "load".
	wait(t, posts, "initial load")()

	// Seed a conflict copy in the SQLite DB.
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS conflict_copies (
		id TEXT PRIMARY KEY, list_id TEXT NOT NULL, name TEXT NOT NULL,
		created_at INTEGER NOT NULL, reason TEXT NOT NULL, tracks BLOB NOT NULL)`); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	tracksJSON, _ := json.Marshal([]model.Track{{SourceID: "s1", SourceKey: "k1", Name: "Song"}})
	if _, err := db.Exec("INSERT INTO conflict_copies(id,list_id,name,created_at,reason,tracks) VALUES(?,?,?,?,?,?)",
		"copy-1", "list-1", "Saved List", time.Now().Unix(), "deleted remotely", tracksJSON); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	// Trigger restore_conflict and verify debounced auto-sync is scheduled.
	a.changeLibrary(libraryCommand{kind: "restore_conflict", conflictID: "copy-1"})
	wait(t, posts, "restore_conflict")()

	if a.privateCloud.autoSyncTimer == nil {
		t.Fatal("expected debounced auto-sync timer to be scheduled after restore_conflict")
	}
	a.privateCloud.stopAutoTimers()
}

func TestPermanentSyncErrorsSkipAutoSyncRetry(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "library.sqlite")

	// Server returning a rolled-back cursor triggers syncclient.ErrCursorRollback.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/sync":
			_ = json.NewEncoder(w).Encode(cloud.Batch{After: 1})
		case "/v1/order":
			_ = json.NewEncoder(w).Encode(cloud.OrderBatch{After: 0})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	a := newTestApp()
	a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
	a.settings.setAutoSyncChoice(true)
	a.privateCloud.dataDirOverride = dir
	dev := cloud.Device{Base: srv.URL, Token: cloud.ID(), Library: cloud.ID()}
	a.privateCloud.device = dev

	posts := make(chan func(), 16)
	a.privateCloud.postOverride = func(fn func()) { posts <- fn }

	a.startLibrary(dbPath, func(fn func()) { posts <- fn })
	t.Cleanup(func() {
		a.privateCloud.stopAutoTimers()
		a.flushLibrary()
	})
	wait(t, posts, "initial load")()

	// Seed cloud_state with Revision=5 so server's After=1 causes ErrCursorRollback.
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	raw, _ := json.Marshal(&syncclient.Replica{
		Library:  dev.Library,
		State:    syncclient.ScopedReplicaVersion,
		Revision: 5,
		Scope: &syncclient.ScopeState{
			Choice:    syncclient.ScopeLikes,
			Likes:     syncclient.CategoryCursor{Changes: 1},
			Playlists: syncclient.CategoryCursor{Changes: 5},
		},
		Lists: map[string]*syncclient.SharedList{"likes": {Local: syncclient.LikedCollectionID, Confirmed: true}},
	})
	if _, err := db.Exec("INSERT OR REPLACE INTO cloud_state(id,data) VALUES(1,?)", raw); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	a.privateCloud.busy, a.privateCloud.syncing = true, true
	a.changeLibrary(libraryCommand{kind: "sync", device: dev, cloudGen: a.privateCloud.gen})
	wait(t, posts, "sync rollback")()

	if a.privateCloud.autoSyncTimer != nil {
		t.Fatal("permanent ErrCursorRollback must NOT schedule autoSyncTimer retry")
	}
	if !strings.Contains(a.privateCloud.lastError, "已保留本地数据") {
		t.Fatalf("expected 3-part error message mentioning preserved local data, got %q", a.privateCloud.lastError)
	}
}

func TestSubmitAccountValidationSetsLastError(t *testing.T) {
	a := newTestApp()
	a.privateCloud.account = accountForm{
		mode:     accountRegistration,
		user:     "alice",
		password: "password1234",
		repeat:   "different1234",
	}
	a.submitAccount(t.TempDir())
	if !strings.Contains(a.privateCloud.lastError, "不一致") {
		t.Fatalf("expected password mismatch inline error, got %q", a.privateCloud.lastError)
	}

	a.privateCloud.lastError = ""
	a.privateCloud.account.password = "short"
	a.privateCloud.account.repeat = "short"
	a.submitAccount(t.TempDir())
	if !strings.Contains(a.privateCloud.lastError, "8") {
		t.Fatalf("expected short password inline error, got %q", a.privateCloud.lastError)
	}
}

func TestCloudInvitationDialogQRLabel(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open = true
	a.settingsView.tab = settingsMyAccount
	a.privateCloud.device = cloud.Device{Base: "https://cloud.example", Token: "tok", Library: "lib-1"}
	code, err := qr.Encode("https://cloud.example#123456", qr.M)
	if err != nil {
		t.Fatal(err)
	}
	a.privateCloud.own = ownDeviceState{
		pairing: cloud.Pairing{
			Code:    "123456",
			Link:    "https://cloud.example#123456",
			Expires: time.Now().Add(5 * time.Minute).Unix(),
		},
		qr: code,
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		c.Root().Background(a.pal.bg)
		a.cloudInvitationDialog(c)
	}, 640, 540)
	settle(tt)
	if _, ok := tt.Find("设备配对二维码"); !ok {
		t.Fatalf("expected QR box label '设备配对二维码' in accessibility tree")
	}
}
