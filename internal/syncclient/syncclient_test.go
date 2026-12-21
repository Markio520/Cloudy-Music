package syncclient

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	_ "modernc.org/sqlite"
)

func openTestLibraryDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	schema := `
		CREATE TABLE playlists (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
		CREATE TABLE entries (
			seq INTEGER PRIMARY KEY AUTOINCREMENT,
			playlist INTEGER NOT NULL,
			track_key TEXT NOT NULL,
			track BLOB NOT NULL,
			imported INTEGER NOT NULL DEFAULT 0,
			UNIQUE(playlist, track_key)
		);
		INSERT OR IGNORE INTO playlists(id,name) VALUES(-1,'我喜欢的音乐'),(-2,'最近播放');
	`
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func testStoreHooks() StoreHooks {
	return StoreHooks{
		ReadPlaylists: func(tx *sql.Tx) ([]model.Playlist, error) {
			rows, err := tx.Query("SELECT id,name FROM playlists ORDER BY id")
			if err != nil {
				return nil, err
			}
			var lists []model.Playlist
			for rows.Next() {
				var p model.Playlist
				if err := rows.Scan(&p.ID, &p.Name); err != nil {
					rows.Close()
					return nil, err
				}
				lists = append(lists, p)
			}
			rows.Close()
			for i := range lists {
				order := "ASC"
				if lists[i].ID < 0 {
					order = "DESC"
				}
				erows, err := tx.Query("SELECT track FROM entries WHERE playlist=? ORDER BY seq "+order, lists[i].ID)
				if err != nil {
					return nil, err
				}
				for erows.Next() {
					var raw []byte
					if err := erows.Scan(&raw); err != nil {
						erows.Close()
						return nil, err
					}
					var tr model.Track
					if err := json.Unmarshal(raw, &tr); err != nil {
						erows.Close()
						return nil, err
					}
					lists[i].Tracks = append(lists[i].Tracks, tr)
				}
				erows.Close()
			}
			return lists, nil
		},
		TrackKey: func(t *model.Track) string {
			return t.IdentityKey()
		},
		CleanTrack: func(t model.Track) model.Track {
			return t
		},
	}
}

func addTestTrack(t *testing.T, db *sql.DB, playlistID int64, tr model.Track) {
	t.Helper()
	raw, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", playlistID, tr.IdentityKey(), raw); err != nil {
		t.Fatal(err)
	}
}

func createTestPlaylist(t *testing.T, db *sql.DB, name string) int64 {
	t.Helper()
	res, err := db.Exec("INSERT INTO playlists(name) VALUES(?)", name)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func startLoopbackServer(t *testing.T) (*cloud.Server, cloud.Device, cloud.Device) {
	t.Helper()
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	invA, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	devA, err := cloud.Pair(context.Background(), invA)
	if err != nil {
		t.Fatal(err)
	}
	invB, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	devB, err := cloud.Pair(context.Background(), invB)
	if err != nil {
		t.Fatal(err)
	}
	return srv, devA, devB
}

func TestScopeSelectionAndRestoreIntersection(t *testing.T) {
	if SelectedScope(true, true) != ScopeBoth || SelectedScope(true, false) != ScopeLikes ||
		SelectedScope(false, true) != ScopePlaylists || SelectedScope(false, false) != ScopeNeither {
		t.Fatalf("SelectedScope mapping mismatch")
	}
	if !ScopeLikes.Allows(true) || ScopeLikes.Allows(false) {
		t.Fatalf("ScopeLikes.Allows mismatch")
	}
	if ScopePlaylists.Allows(true) || !ScopePlaylists.Allows(false) {
		t.Fatalf("ScopePlaylists.Allows mismatch")
	}
	if ScopeNeither.Label() == "" || ScopeBoth.Label() == "" {
		t.Fatalf("expected non-empty labels")
	}

	cur := &Replica{
		Library: "lib-1", State: ReplicaStateVersion, Revision: 5, OrderRevision: 2,
		Lists: map[string]*SharedList{"likes": {Local: LikedCollectionID, Confirmed: true}},
	}
	onlyLikes := ScopeLikes
	if err := cur.SelectScope(&onlyLikes); err != nil {
		t.Fatal(err)
	}
	saved := &Replica{
		Library: "lib-1", State: ReplicaStateVersion, Revision: 3, OrderRevision: 1,
		Lists: map[string]*SharedList{"likes": {Local: LikedCollectionID, Confirmed: true}},
	}
	onlyLists := ScopePlaylists
	if err := saved.SelectScope(&onlyLists); err != nil {
		t.Fatal(err)
	}
	merged, err := ComputeRestoredScope(cur, saved)
	if err != nil {
		t.Fatalf("ComputeRestoredScope failed: %v", err)
	}
	if merged.ScopeChoice() != ScopeNeither {
		t.Fatalf("intersection of likes & playlists should be ScopeNeither, got %v", merged.ScopeChoice())
	}

	other := &Replica{
		Library: "lib-2", State: ReplicaStateVersion,
		Lists: map[string]*SharedList{"likes": {Local: LikedCollectionID, Confirmed: true}},
	}
	if _, err := ComputeRestoredScope(cur, other); err == nil {
		t.Fatalf("expected library mismatch error")
	}
}

func TestTwoDeviceSyncConflictCopyAndRevocation(t *testing.T) {
	srv, devA, devB := startLoopbackServer(t)
	dbA := openTestLibraryDB(t)
	dbB := openTestLibraryDB(t)
	hooks := testStoreHooks()
	ctx := context.Background()

	s1 := model.Track{SourceID: "src1", SourceKey: "k1", Name: "Song One", Duration: 180000}
	s2 := model.Track{SourceID: "src1", SourceKey: "k2", Name: "Song Two", Duration: 210000}
	s3 := model.Track{SourceID: "src1", SourceKey: "k3", Name: "Song Three", Duration: 240000}

	addTestTrack(t, dbA, LikedCollectionID, s1)
	plA := createTestPlaylist(t, dbA, "Road Trip")
	addTestTrack(t, dbA, plA, s1)
	addTestTrack(t, dbA, plA, s2)

	// Device A uploads initial state.
	if _, _, err := SyncLibrary(ctx, dbA, devA, hooks); err != nil {
		t.Fatalf("Device A sync failed: %v", err)
	}

	// Device B syncs and receives likes + Road Trip.
	listsB, _, err := SyncLibrary(ctx, dbB, devB, hooks)
	if err != nil {
		t.Fatalf("Device B sync failed: %v", err)
	}
	var plB int64
	for _, pl := range listsB {
		if pl.Name == "Road Trip" {
			plB = pl.ID
			if len(pl.Tracks) != 2 {
				t.Fatalf("expected 2 tracks in Road Trip on B, got %d", len(pl.Tracks))
			}
		}
	}
	if plB == 0 {
		t.Fatalf("Device B did not receive Road Trip playlist")
	}

	// Device B deletes Road Trip and syncs.
	if _, err := dbB.Exec("DELETE FROM entries WHERE playlist=?", plB); err != nil {
		t.Fatal(err)
	}
	if _, err := dbB.Exec("DELETE FROM playlists WHERE id=?", plB); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SyncLibrary(ctx, dbB, devB, hooks); err != nil {
		t.Fatalf("Device B delete sync failed: %v", err)
	}

	// Meanwhile Device A adds Song Three locally to Road Trip, then syncs.
	addTestTrack(t, dbA, plA, s3)
	if _, _, err := SyncLibrary(ctx, dbA, devA, hooks); err != nil {
		t.Fatalf("Device A conflict sync failed: %v", err)
	}

	// Device A must preserve a conflict copy of its local Road Trip edits.
	copies, err := ListConflictCopies(dbA)
	if err != nil {
		t.Fatalf("ListConflictCopies failed: %v", err)
	}
	if len(copies) != 1 || copies[0].Name != "Road Trip" || len(copies[0].Tracks) != 3 {
		t.Fatalf("unexpected conflict copies: %+v", copies)
	}

	// Restoring the conflict copy recreates the playlist and removes the copy.
	restoredLists, err := RestoreConflictCopyTx(dbA, copies[0].ID, hooks)
	if err != nil {
		t.Fatalf("RestoreConflictCopyTx failed: %v", err)
	}
	foundRestored := false
	for _, pl := range restoredLists {
		if pl.Name == "Road Trip（冲突恢复）" && len(pl.Tracks) == 3 {
			foundRestored = true
		}
	}
	if !foundRestored {
		t.Fatalf("restored conflict playlist not found in %+v", restoredLists)
	}

	// Revoking Device B must fail with cloud.ErrUnauthorized.
	devs, err := srv.Devices()
	if err != nil || len(devs) < 2 {
		t.Fatalf("Devices() failed: len=%d err=%v", len(devs), err)
	}
	if err := srv.Revoke(devs[1]); err != nil {
		t.Fatalf("Revoke failed: %v", err)
	}
	_, _, err = SyncLibrary(ctx, dbB, devB, hooks)
	if !errors.Is(err, cloud.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized after revoke, got %v", err)
	}
}

func TestPartialScopeSyncIsolation(t *testing.T) {
	_, devA, devB := startLoopbackServer(t)
	dbA := openTestLibraryDB(t)
	dbB := openTestLibraryDB(t)
	hooks := testStoreHooks()
	ctx := context.Background()

	s1 := model.Track{SourceID: "src1", SourceKey: "a1", Name: "Alpha"}
	s2 := model.Track{SourceID: "src1", SourceKey: "b2", Name: "Beta"}
	addTestTrack(t, dbA, LikedCollectionID, s1)
	plA := createTestPlaylist(t, dbA, "Local Only List")
	addTestTrack(t, dbA, plA, s2)

	// Device A opts into ScopeLikes only.
	onlyLikes := ScopeLikes
	planA, err := PreparePlan(dbA, devA, false, 0, &onlyLikes, hooks)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExecutePlan(ctx, planA); err != nil {
		t.Fatal(err)
	}
	if _, err := CommitPlan(dbA, planA, false, hooks); err != nil {
		t.Fatal(err)
	}
	lib, scope := ReadLibraryScope(dbA)
	if lib != devA.Library || scope != ScopeLikes {
		t.Fatalf("ReadLibraryScope = (%q, %v), want (%q, ScopeLikes)", lib, scope, devA.Library)
	}

	// Device B syncs both and should see the liked song, NOT "Local Only List".
	listsB, _, err := SyncLibrary(ctx, dbB, devB, hooks)
	if err != nil {
		t.Fatal(err)
	}
	for _, pl := range listsB {
		if pl.Name == "Local Only List" {
			t.Fatalf("paused playlist scope leaked to server")
		}
		if pl.ID == LikedCollectionID && len(pl.Tracks) != 1 {
			t.Fatalf("expected 1 liked song on B, got %d", len(pl.Tracks))
		}
	}
}

func TestPlaylistImportManifestMergeAndConflict(t *testing.T) {
	liV1A := cloud.PlaylistImportList{
		Kind: "m3u", Platform: "local", OriginID: "o1", Rev: 1,
		Entries: []cloud.PlaylistImportEntry{{Pos: 1, Title: "Track A", Artists: []string{"Art"}}},
	}
	liV1B := cloud.PlaylistImportList{
		Kind: "m3u", Platform: "local", OriginID: "o1", Rev: 1,
		Entries: []cloud.PlaylistImportEntry{{Pos: 1, Title: "Track B", Artists: []string{"Art"}}},
	}
	liV2 := cloud.PlaylistImportList{
		Kind: "m3u", Platform: "local", OriginID: "o2", Rev: 2,
		Entries: []cloud.PlaylistImportEntry{{Pos: 1, Title: "Track V2", Artists: []string{"Art"}}},
	}
	liV1Old := cloud.PlaylistImportList{
		Kind: "m3u", Platform: "local", OriginID: "o2", Rev: 1,
		Entries: []cloud.PlaylistImportEntry{{Pos: 1, Title: "Track V1", Artists: []string{"Art"}}},
	}

	local := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{
		"list-conflict": liV1A,
		"list-newer":    liV2,
	}}
	remote := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{
		"list-conflict": liV1B,
		"list-newer":    liV1Old,
	}}
	merged, conflicts := PlaylistImportExtraMerge(local, remote)
	if len(conflicts) != 1 || conflicts[0].ListID != "list-conflict" {
		t.Fatalf("expected 1 conflict on list-conflict, got %+v", conflicts)
	}
	// On conflict, upload preserves remote entry to avoid ping-pong overwrite.
	if merged.Lists["list-conflict"].Entries[0].Title != "Track B" {
		t.Fatalf("conflict entry should keep remote on wire, got %+v", merged.Lists["list-conflict"])
	}
	if merged.Lists["list-newer"].Rev != 2 {
		t.Fatalf("higher local rev should win, got %+v", merged.Lists["list-newer"])
	}
	if PlaylistImportSyncTextOK("C:\\secret\\path.mp3", 128) || PlaylistImportSyncTextOK("file:///etc/passwd", 128) {
		t.Fatalf("expected path/file URL rejected by PlaylistImportSyncTextOK")
	}
	if !PlaylistImportSyncTextOK("normal-source-key_123", 128) {
		t.Fatalf("expected normal key accepted")
	}
}

func TestRestoreSnapshotRecheckAndProfileHelpers(t *testing.T) {
	_, devA, devB := startLoopbackServer(t)
	ctx := context.Background()

	// Seed profile and history extra on Device A.
	fp := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	prof, err := devA.SaveProfile(ctx, cloud.Profile{
		Preferences: &cloud.Preferences{Appearance: "dark", Motion: "lite"},
		Sources:     []cloud.ProfileSource{{ID: "pack-1", Fingerprint: fp, Enabled: true}},
	})
	if err != nil {
		t.Fatalf("SaveProfile failed: %v", err)
	}
	if got := MatchingProfilePacks(&prof, []sourcepack.Entry{{ID: "pack-1", Fingerprint: fp}}); got != 1 {
		t.Fatalf("MatchingProfilePacks = %d, want 1", got)
	}
	histPayload, _ := json.Marshal(cloud.HistoryExtra{
		Songs: []cloud.Song{{Source: "src1", Key: "h1", Title: "Hist 1"}},
	})
	if _, ok, err := devA.ExchangeExtras(ctx, cloud.ExtrasBatch{
		Items: []cloud.ExtraItem{{Kind: "history", UpdatedAt: time.Now().Unix(), Payload: histPayload}},
	}); err != nil || !ok {
		t.Fatalf("ExchangeExtras seed failed: ok=%v err=%v", ok, err)
	}

	// Device B previews.
	snap, err := ReadRestoreSnapshot(ctx, devB, nil)
	if err != nil {
		t.Fatalf("ReadRestoreSnapshot failed: %v", err)
	}
	if snap.Profile == nil || snap.Extra.History == nil {
		t.Fatalf("expected both profile and history in preview: %+v", snap)
	}

	// Device A updates preferences while Device B had both history & preferences selected.
	prof.Preferences = &cloud.Preferences{Appearance: "light", Motion: "full"}
	if _, err := devA.SaveProfile(ctx, prof); err != nil {
		t.Fatalf("SaveProfile update failed: %v", err)
	}

	_, nextSel, notice, err := RecheckRestoreSnapshot(ctx, devB, *snap, RestoreSelection{
		History:     true,
		Preferences: true,
	})
	if err != nil {
		t.Fatalf("RecheckRestoreSnapshot failed: %v", err)
	}
	if notice == "" {
		t.Fatalf("expected notice for changed preferences")
	}
	if nextSel.Preferences {
		t.Fatalf("changed preferences should be deselected")
	}
	if !nextSel.History {
		t.Fatalf("unchanged history should remain selected")
	}
}
