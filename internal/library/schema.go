package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

var sqliteURIEscaper = strings.NewReplacer(
	"%", "%25",
	"?", "%3F",
	"#", "%23",
)

// SQLiteDSN builds a URI-safe modernc.org/sqlite DSN for path, properly
// escaping %, ?, and # so filenames containing those characters open reliably
// across platforms. Read-write DSNs bind foreign_keys(1) and busy_timeout(1500)
// on every connection; read-only DSNs bind mode=ro and busy_timeout(1500).
func SQLiteDSN(path string, readOnly bool) string {
	if path == ":memory:" {
		if readOnly {
			return "file::memory:?mode=ro&_pragma=foreign_keys(1)&_pragma=busy_timeout(1500)"
		}
		return "file::memory:?_pragma=foreign_keys(1)&_pragma=busy_timeout(1500)"
	}
	p := filepath.ToSlash(path)
	escaped := sqliteURIEscaper.Replace(p)
	var uri string
	switch {
	case strings.HasPrefix(escaped, "//"):
		uri = "file:" + escaped
	case strings.HasPrefix(escaped, "/"):
		uri = "file://" + escaped
	case len(escaped) >= 2 && escaped[1] == ':' && ((escaped[0] >= 'a' && escaped[0] <= 'z') || (escaped[0] >= 'A' && escaped[0] <= 'Z')):
		uri = "file:///" + escaped
	default:
		uri = "file:" + escaped
	}
	if readOnly {
		return uri + "?mode=ro&_pragma=busy_timeout(1500)"
	}
	return uri + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(1500)"
}

// Two built-in lists live alongside the listener's playlists, whose IDs
// SQLite assigns from 1. A song can be in each list only once.
const (
	LikedCollection     int64 = -1
	RecentCollection    int64 = -2
	DefaultHistoryLimit       = 500
)

// SchemaVersion is the persisted library identity schema version stored in
// SQLite's PRAGMA user_version.
//
//   - v2: track_key migrated from numeric id/program to stable source identity (sourceId + key)
//   - v3: legacy temporary cover signatures cleared from entries.track
//   - v4: entries rebuilt with imported column + partial unique index; playlist_import* tables added
//   - v5: sync_rev / sync_hash added to playlist_import; playlist_import_sync_state table added
const SchemaVersion = 5

// Schema is the full DDL (pragmas + tables) used to bootstrap a fresh library DB.
const Schema = Pragmas + Tables

// Pragmas configures foreign keys and busy timeout on a SQLite connection.
const Pragmas = `
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=1500;`

// Tables defines all library SQLite tables, indexes, and built-in playlists.
// Restore runs inside its own transaction and needs the plain tables without pragmas.
const Tables = `
CREATE TABLE IF NOT EXISTS playlists (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS entries (
  seq INTEGER PRIMARY KEY,
  playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  track_key TEXT NOT NULL,
  track BLOB NOT NULL,
  UNIQUE(playlist, track_key)
);
CREATE INDEX IF NOT EXISTS playlist_order ON entries(playlist, seq);
CREATE TABLE IF NOT EXISTS conflict_copies (
  id TEXT PRIMARY KEY,
  list_id TEXT NOT NULL,
  name TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  reason TEXT NOT NULL,
  tracks BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS playlist_import (
  playlist INTEGER PRIMARY KEY REFERENCES playlists(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL DEFAULT '',
  origin_id TEXT NOT NULL DEFAULT '',
  imported_at INTEGER NOT NULL DEFAULT 0,
  sync_rev INTEGER NOT NULL DEFAULT 0,
  sync_hash TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS playlist_import_entries (
  playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  pos INTEGER NOT NULL,
  entry_seq INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL DEFAULT '',
  artists TEXT NOT NULL DEFAULT '',
  album TEXT NOT NULL DEFAULT '',
  duration_ms INTEGER NOT NULL DEFAULT 0,
  source_id TEXT NOT NULL DEFAULT '',
  source_key TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'unmatched',
  locked INTEGER NOT NULL DEFAULT 0,
  chosen_source_id TEXT NOT NULL DEFAULT '',
  chosen_source_key TEXT NOT NULL DEFAULT '',
  playable INTEGER NOT NULL DEFAULT 0,
  manual INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (playlist, pos)
);
CREATE TABLE IF NOT EXISTS playlist_import_candidates (
  playlist INTEGER NOT NULL,
  pos INTEGER NOT NULL,
  idx INTEGER NOT NULL,
  source_id TEXT NOT NULL,
  source_key TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  artists TEXT NOT NULL DEFAULT '',
  album TEXT NOT NULL DEFAULT '',
  duration_ms INTEGER NOT NULL DEFAULT 0,
  playable INTEGER NOT NULL DEFAULT 0,
  score INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (playlist, pos, idx)
);
CREATE TABLE IF NOT EXISTS playlist_import_sync_state (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL DEFAULT ''
);
INSERT OR IGNORE INTO playlists(id,name) VALUES(-1,'我喜欢的音乐'),(-2,'最近播放');`

// Version reads PRAGMA user_version and rejects unsupported future/unknown versions.
// Check before initializing any tables, including on the worker startup path.
func Version(db *sql.DB) (int, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version != 0 && version != 2 && version != 3 && version != 4 && version != SchemaVersion {
		return 0, fmt.Errorf("不支持的本地音乐库版本 %d", version)
	}
	return version, nil
}

// InitializeSchema pins one connection, configures foreign_keys/busy_timeout
// outside a transaction, then commits all tables, indexes, and built-in
// playlists together. Version migration owns a separate transaction.
func InitializeSchema(db *sql.DB) error {
	if _, err := Version(db); err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, Pragmas); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(Tables); err != nil {
		return err
	}
	return tx.Commit()
}

// Open opens a SQLite library database at path with a single connection,
// URI-safe pragma binding, and ensures the base schema is initialized.
func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", SQLiteDSN(path, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := InitializeSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// tableExists reports whether table exists in sqlite_master within tx.
func tableExists(tx *sql.Tx, table string) (bool, error) {
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// tableColumns returns the ordered column names of table in tx.
func tableColumns(tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

// TableHasColumn reports whether table in the current transaction has column.
func TableHasColumn(tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// IntegrityCheck runs SQLite's PRAGMA integrity_check and returns an error if
// the result is not "ok".
func IntegrityCheck(db *sql.DB) error {
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || !strings.EqualFold(integrity, "ok") {
		if err != nil {
			return fmt.Errorf("备份文件完整性校验失败: %w", err)
		}
		return errors.New("备份文件完整性校验失败")
	}
	return nil
}
