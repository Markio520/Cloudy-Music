package app

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func restoreScopeFixture(t *testing.T, db *sql.DB, lib string, choice libraryScope) {
	t.Helper()
	_, err := db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
	repairCheck(t, err)
	r := replica{State: replicaStateVersion, Library: lib, Revision: 7, OrderRevision: 4, Lists: map[string]*sharedList{"likes": {Local: likedCollection, Confirmed: true}}}
	repairCheck(t, r.selectScope(&choice))
	if r.Scope != nil {
		r.Scope.Likes = categoryCursor{Changes: 2, Orders: 1}
	}
	round2StateWrite(t, db, r)
}

func TestLocalRestoreScopeIntersection(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		current, saved, want libraryScope
	}{
		{"v2 snapshot", scopeLikes, scopeBoth, scopeLikes},
		{"resume old cursor", scopeBoth, scopePlaylists, scopePlaylists},
		{"opposite", scopeLikes, scopePlaylists, scopeNeither},
		{"live pause", scopeNeither, scopeBoth, scopeNeither},
		{"snapshot pause", scopeBoth, scopeNeither, scopeNeither},
		{"fresh local", 0, scopePlaylists, scopeNeither},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, path := round2DB(t)
			lib := cloud.ID()
			if tc.current != 0 {
				restoreScopeFixture(t, db, lib, tc.current)
			}
			src, srcpath := round2DB(t)
			restoreScopeFixture(t, src, lib, tc.saved)
			saved := round2State(t, src)
			_, err := src.Exec("INSERT INTO cloud_state SELECT 2,data FROM cloud_state WHERE id=1")
			repairCheck(t, err)
			snap, err := backupLibrary(filepath.Dir(srcpath))
			repairCheck(t, err)
			_, err = restoreLocalBackupOnDB(db, filepath.Dir(path), snap, "")
			repairCheck(t, err)
			got := round2State(t, db)
			if got.Library != lib || got.scope() != tc.want || got.cursor(true) != saved.cursor(true) || got.cursor(false) != saved.cursor(false) {
				t.Fatalf("scope %d want %d, cursors %+v %+v", got.scope(), tc.want, got.cursor(true), got.cursor(false))
			}
			if got.Reconfirm != (tc.current == 0) {
				t.Fatal("incorrect re-confirmation policy")
			}
			if tc.current == 0 {
				_, _, pending := readScopeState(db)
				if !pending {
					t.Fatal("reconnect possible without confirmation")
				}
				if _, err := prepareSyncPlan(db, cloud.Device{Library: lib}, false, 0); err == nil {
					t.Fatal("automatically resumed after recovery")
				}
				_, err = restoreLocalBackupOnDB(db, filepath.Dir(path), snap, "")
				repairCheck(t, err)
				if !round2State(t, db).Reconfirm {
					t.Fatal("second restore bypassed approval")
				}
			}
			var n int
			repairCheck(t, db.QueryRow("SELECT count(*) FROM cloud_state WHERE id!=1").Scan(&n))
			if n != 0 {
				t.Fatal("stale switch or permission journal imported")
			}
		})
	}
}

func TestLocalRestoreScopeUnboundSnapshot(t *testing.T) {
	db, path := round2DB(t)
	_, dev := round2Cloud(t)
	repairSync(t, db, dev)
	src, srcpath := round2DB(t)
	round2Like(t, src, round2bTrack("local-only"))
	snap, err := backupLibrary(filepath.Dir(srcpath))
	repairCheck(t, err)
	_, err = restoreLocalBackup(filepath.Dir(path), snap, true)
	repairCheck(t, err)
	if round2LikedN(t, db) != 1 {
		t.Fatal("local tracks missing")
	}
	lib, scope := readLibraryScope(db)
	if lib != "" || scope != scopeNeither {
		t.Fatal("restored library is not paused and unbound")
	}
	if _, err := syncLibrary(db, dev); err == nil || len(round2Changes(t, dev)) != 0 {
		t.Fatal("automatic retry reached old library")
	}
	repairCheck(t, db.Close())
	reopened, err := sql.Open("sqlite", path)
	repairCheck(t, err)
	defer reopened.Close()
	a := newTestApp()
	a.privateCloud.device = dev
	a.library.scopeLibrary, a.library.scope, a.library.scopePending = readScopeState(reopened)
	if !a.restoreNeedsSwitch() {
		t.Fatal("first preview did not offer to replace the unbound replica")
	}
	choice := scopePlaylists
	plan, err := prepareScopedSyncPlan(reopened, dev, a.restoreNeedsSwitch(), 0, &choice)
	repairCheck(t, err)
	if !plan.switchLib || plan.r.scope() != choice || len(round2Changes(t, dev)) != 0 {
		t.Fatal("first confirmation changed scope or uploaded during preparation")
	}
}

func TestRestoreSwitchPreview(t *testing.T) {
	a := newTestApp()
	a.privateCloud.device.Library = "target"
	a.library.scopePending, a.library.scope = true, scopeBoth
	if a.restoreNeedsSwitch() {
		t.Fatal("fresh install prompted for a switch")
	}
	a.library.scopeLibrary, a.library.scope = "target", scopeNeither
	if a.restoreNeedsSwitch() {
		t.Fatal("same library prompted for a switch")
	}
	a.library.scopeLibrary = "other"
	if !a.restoreNeedsSwitch() {
		t.Fatal("new pairing did not prompt before replacing another library")
	}
}

func TestLocalRestoreScopeImport(t *testing.T) {
	for _, version := range []int{4, 5} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			db, path := round2DB(t)
			_, err := migrateLibrary(db, path)
			repairCheck(t, err)
			src, srcPath := round2DB(t)
			_, err = migrateLibrary(src, srcPath)
			repairCheck(t, err)
			cmd := &playlistImportCommand{Op: "create", Name: "Saved", Kind: "csv"}
			playlistImportRevSave(t, src, cmd, playlistImportRevStars)
			rev, hash, err := playlistImportManifestOf(src, cmd.Playlist)
			repairCheck(t, err)
			_, err = src.Exec("INSERT INTO playlist_import_candidates(playlist,pos,idx,source_id,source_key) VALUES(?,0,90,'demo','test')", cmd.Playlist)
			repairCheck(t, err)
			if version == 4 {
				_, err = src.Exec("ALTER TABLE playlist_import DROP COLUMN sync_rev;ALTER TABLE playlist_import DROP COLUMN sync_hash;DROP TABLE playlist_import_sync_state;PRAGMA user_version=4")
			} else {
				_, err = src.Exec("INSERT INTO playlist_import_sync_state VALUES('saved','1')")
			}
			repairCheck(t, err)
			snap, err := backupLibrary(filepath.Dir(srcPath))
			repairCheck(t, err)
			playlistImportRevSave(t, db, &playlistImportCommand{Op: "create", Name: "Current", Kind: "csv"}, playlistImportRevMoonSun)
			_, err = db.Exec("INSERT INTO playlist_import_sync_state VALUES('local','1')")
			repairCheck(t, err)
			_, err = restoreLocalBackupOnDB(db, filepath.Dir(path), snap, "")
			repairCheck(t, err)
			gotRev, gotHash, err := playlistImportManifestOf(db, cmd.Playlist)
			repairCheck(t, err)
			if gotRev != rev || gotHash != hash {
				t.Fatal("incorrect manifest")
			}
			for sql, want := range map[string]int{
				"SELECT count(*) FROM entries WHERE imported=1":                           4,
				"SELECT count(*) FROM playlist_import_entries":                            4,
				"SELECT count(*) FROM playlist_import_candidates WHERE source_key='test'": 1,
				"SELECT count(*) FROM playlist_import_sync_state WHERE k='local'":         0,
				"SELECT count(*) FROM playlist_import_sync_state WHERE k='saved'":         version - 4,
				"PRAGMA user_version": librarySchemaVersion,
			} {
				var n int
				repairCheck(t, db.QueryRow(sql).Scan(&n))
				if n != want {
					t.Errorf("%s got %d want %d", sql, n, want)
				}
			}
		})
	}
}

func TestLocalRestoreScopeRollback(t *testing.T) {
	db, path := round2DB(t)
	src, srcPath := round2DB(t)
	lib := cloud.ID()
	restoreScopeFixture(t, db, lib, scopeLikes)
	restoreScopeFixture(t, src, lib, scopePlaylists)
	round2Like(t, db, round2bTrack("keep"))
	_, err := migrateLibrary(src, srcPath)
	repairCheck(t, err)
	_, err = src.Exec("DROP TABLE playlist_import_entries")
	repairCheck(t, err)
	if _, err := inspectLocalBackup(srcPath); err == nil {
		t.Fatal("incomplete v5 snapshot passed preview")
	}
	if err := applyStagedBackupToDB(db, srcPath, 5); err == nil {
		t.Fatal("incomplete v5 database accepted")
	}
	id, scope := readLibraryScope(db)
	if id != lib || scope != scopeLikes || round2LikedN(t, db) != 1 {
		t.Fatal("failed restore changed the live state")
	}
	_, err = backupLibrary(filepath.Dir(path))
	repairCheck(t, err)
}
