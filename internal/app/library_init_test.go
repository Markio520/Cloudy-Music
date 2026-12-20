package app

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

func initFixtureDB(t testing.TB, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	return db
}

func TestLibraryInitRollbackAndRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	db := initFixtureDB(t, path)
	// The collision occurs after several tables and an index would already
	// have been committed by a plain multi-statement Exec.
	_, err := db.Exec(`PRAGMA user_version=3;
 CREATE TABLE fixture(marker TEXT);
 INSERT INTO fixture VALUES('preserve');
 CREATE INDEX playlist_import_entries ON fixture(marker);`)
	repairCheck(t, err)
	if err := initializeLibrarySchema(db); err == nil {
		t.Fatal("schema collision ignored")
	}
	repairCheck(t, db.Close())

	db = initFixtureDB(t, path)
	defer db.Close()
	check := func(query string, want int) {
		t.Helper()
		var got int
		repairCheck(t, db.QueryRow(query).Scan(&got))
		if got != want {
			t.Fatalf("%s: got %d, want %d", query, got, want)
		}
	}
	check("SELECT COUNT(*) FROM sqlite_master WHERE name NOT IN ('fixture','playlist_import_entries')", 0)
	check("SELECT COUNT(*) FROM fixture WHERE marker='preserve'", 1)
	check("PRAGMA user_version", 3)
	_, err = db.Exec("DROP INDEX playlist_import_entries")
	repairCheck(t, err)
	repairCheck(t, initializeLibrarySchema(db))
	check("PRAGMA user_version", 3)
	_, err = migrateLibrary(db, path)
	repairCheck(t, err)
	repairCheck(t, initializeLibrarySchema(db))
	check("PRAGMA user_version", librarySchemaVersion)
	check("PRAGMA foreign_keys", 1)
	check("PRAGMA busy_timeout", 1500)
	check("SELECT COUNT(*) FROM playlists WHERE id IN (-1,-2)", 2)
	check("SELECT COUNT(*) FROM fixture WHERE marker='preserve'", 1)
	if _, err = db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(999,'orphan','{}')"); err == nil {
		t.Fatal("orphan entry accepted")
	}
	_, err = db.Exec("INSERT INTO playlists(id,name) VALUES(999,'test'); INSERT INTO entries(playlist,track_key,track) VALUES(999,'ok','{}'); DELETE FROM playlists WHERE id=999")
	repairCheck(t, err)
	check("SELECT COUNT(*) FROM entries", 0)
}

func TestLibraryInitRejectsFutureVersionBeforeDDL(t *testing.T) {
	db := initFixtureDB(t, filepath.Join(t.TempDir(), "future.sqlite"))
	defer db.Close()
	_, err := db.Exec("PRAGMA user_version=999")
	repairCheck(t, err)
	if err := initializeLibrarySchema(db); err == nil {
		t.Fatal("unsupported version accepted")
	}
	var count, version int
	repairCheck(t, db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&count))
	repairCheck(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	if count != 0 || version != 999 {
		t.Fatalf("changed future database: %d objects, version %d", count, version)
	}
}

func TestLibraryInitRestoreTransaction(t *testing.T) {
	db := initFixtureDB(t, filepath.Join(t.TempDir(), "restore.sqlite"))
	defer db.Close()
	tx, err := db.Begin()
	repairCheck(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(librarySchema)
	repairCheck(t, err)
	repairCheck(t, tx.Rollback())
	var count int
	repairCheck(t, db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&count))
	if count != 0 {
		t.Fatal("schema escaped the restore transaction")
	}
}

// Include the unchanged empty-library migration on both sides. Use a new
// file for each iteration so that IF NOT EXISTS cannot mask DDL costs.
func BenchmarkLibraryInitCold(b *testing.B) {
	for _, tc := range []struct {
		name string
		init func(*sql.DB) error
	}{
		{"autocommit", func(db *sql.DB) error {
			if _, err := libraryVersion(db); err != nil {
				return err
			}
			_, err := db.Exec(librarySchema)
			return err
		}},
		{"transaction", initializeLibrarySchema},
	} {
		b.Run(tc.name, func(b *testing.B) {
			dir := b.TempDir()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				path := filepath.Join(dir, fmt.Sprintf("%d.sqlite", i))
				db := initFixtureDB(b, path)
				if err := tc.init(db); err != nil {
					db.Close()
					b.Fatal(err)
				}
				_, err := migrateLibrary(db, path)
				closeErr := db.Close()
				if err != nil {
					b.Fatal(err)
				}
				if closeErr != nil {
					b.Fatal(closeErr)
				}
			}
		})
	}
}
