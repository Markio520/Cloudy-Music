package app

import (
	"database/sql"

	"github.com/Markio520/Cloudy-Music/internal/library"
)

// librarySchemaVersion is the persisted library identity schema version stored
// in SQLite's PRAGMA user_version (delegated to internal/library).
const librarySchemaVersion = library.SchemaVersion

// libraryMigrationHook is a package-internal test fault-injection hook called
// after each cover cleanup row update. Nil in normal execution.
var libraryMigrationHook func() error

// libraryImportMigrationHook is a package-internal test fault-injection hook
// for the v4 entries table rebuild steps. Nil in normal execution.
var libraryImportMigrationHook func() error

// libraryMigrationBackup performs the pre-migration backup via VACUUM INTO.
// Tests may replace it to verify backup failure aborts before a transaction.
var libraryMigrationBackup = func(db *sql.DB, target string) error {
	_, err := db.Exec("VACUUM INTO ?", target)
	return err
}

func libraryMigrateOptions() *library.MigrateOptions {
	return &library.MigrateOptions{
		CoverCleanHook:   libraryMigrationHook,
		ImportSchemaHook: libraryImportMigrationHook,
		Backup:           libraryMigrationBackup,
		BackfillImportManifest: func(tx *sql.Tx, id int64) (int64, string, error) {
			li, err := playlistImportListOfTx(tx, id)
			if err != nil {
				return 0, "", err
			}
			rev, hash, err := playlistImportManifestOf(tx, id)
			if err != nil {
				return 0, "", err
			}
			if rev < 1 {
				rev = 1
			}
			if hash == "" {
				hash = playlistImportListHash(li)
			}
			return rev, hash, nil
		},
	}
}

// Check before initializing any tables, including on the worker startup path.
func libraryVersion(db *sql.DB) (int, error) {
	return library.Version(db)
}

// V3 databases written by older builds may still contain signed covers in
// fields such as picURL. No schema change is needed to finish the cleanup.
func migrateLibrary(db *sql.DB, path string) (string, error) {
	return library.Migrate(db, path, libraryMigrateOptions())
}

func migratePlaylistImportSchema(tx *sql.Tx) error {
	return library.MigratePlaylistImportSchema(tx, libraryMigrateOptions())
}

func migratePlaylistImportRevisionSchema(tx *sql.Tx) error {
	return library.MigratePlaylistImportRevisionSchema(tx, libraryMigrateOptions())
}

func tableHasColumn(tx *sql.Tx, table, column string) (bool, error) {
	return library.TableHasColumn(tx, table, column)
}

func migrateIdentityKeys(tx *sql.Tx) error {
	return library.MigrateIdentityKeys(tx)
}

func clearLegacyCoverSignature(data []byte) ([]byte, error) {
	return library.ClearLegacyCoverSignature(data)
}

func hasTemporaryCovers(db *sql.DB) (bool, error) {
	return library.HasTemporaryCovers(db)
}

func clearLegacyCoverSignatures(tx *sql.Tx) error {
	return library.ClearLegacyCoverSignatures(tx, libraryMigrationHook)
}
