package library

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// MigrateOptions configures optional hooks for library schema migrations.
type MigrateOptions struct {
	// CoverCleanHook, if non-nil, is called after each cover row update.
	// Returning an error rolls back the migration transaction.
	CoverCleanHook func() error
	// ImportSchemaHook, if non-nil, is called after each v4 entries rebuild step.
	// Returning an error rolls back the migration transaction.
	ImportSchemaHook func() error
	// Backup, if non-nil, overrides the default VACUUM INTO pre-migration backup.
	Backup func(db *sql.DB, target string) error
	// BackfillImportManifest, if non-nil, computes (rev, hash) for an imported
	// playlist during v5 migration. If nil, a built-in default computes the
	// canonical SHA-256 hash from playlist_import and playlist_import_entries.
	BackfillImportManifest func(tx *sql.Tx, playlist int64) (int64, string, error)
}

func defaultMigrationBackup(db *sql.DB, target string) error {
	_, err := db.Exec("VACUUM INTO ?", target)
	return err
}

// Migrate upgrades db from v0/v2/v3/v4 to SchemaVersion (v5), creating a
// pre-migration backup when entries exist and preserving exact rollback
// semantics on failure.
//
// V3 databases written by older builds may still contain signed covers in
// fields such as picURL. No schema change is needed to finish the cleanup.
func Migrate(db *sql.DB, path string, opts *MigrateOptions) (string, error) {
	version, err := Version(db)
	if err != nil {
		return "", err
	}
	if version == SchemaVersion {
		dirty, err := HasTemporaryCovers(db)
		if err != nil || !dirty {
			return "", err
		}
	}
	var entries int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries").Scan(&entries); err != nil {
		return "", err
	}
	if entries == 0 {
		if version < SchemaVersion {
			tx, err := db.Begin()
			if err != nil {
				return "", err
			}
			defer tx.Rollback()
			if err := MigratePlaylistImportSchema(tx, opts); err != nil {
				return "", err
			}
			if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion)); err != nil {
				return "", err
			}
			if err := tx.Commit(); err != nil {
				return "", err
			}
			return "", nil
		}
		_, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion))
		return "", err
	}
	backupFn := defaultMigrationBackup
	var coverHook func() error
	if opts != nil {
		if opts.Backup != nil {
			backupFn = opts.Backup
		}
		coverHook = opts.CoverCleanHook
	}
	backup := path + ".pre-v4-backup-" + time.Now().Format("20060102-150405.000000000") + ".sqlite"
	if err := backupFn(db, backup); err != nil {
		return "", fmt.Errorf("备份本地音乐库失败: %w", err)
	}
	tx, err := db.Begin()
	if err != nil {
		return backup, err
	}
	defer tx.Rollback()
	if version == 0 {
		if err := MigrateIdentityKeys(tx); err != nil {
			return backup, err
		}
	}
	if err := ClearLegacyCoverSignatures(tx, coverHook); err != nil {
		return backup, err
	}
	if err := MigratePlaylistImportSchema(tx, opts); err != nil {
		return backup, err
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion)); err != nil {
		return backup, err
	}
	if err := tx.Commit(); err != nil {
		return backup, err
	}
	return backup, nil
}

// MigratePlaylistImportSchema performs the v4 migration (rebuilding entries
// with the imported column and partial unique index) followed by the v5
// revision/hash migration.
func MigratePlaylistImportSchema(tx *sql.Tx, opts *MigrateOptions) error {
	var importHook func() error
	if opts != nil {
		importHook = opts.ImportSchemaHook
	}
	has, err := TableHasColumn(tx, "entries", "imported")
	if err != nil {
		return err
	}
	if !has {
		steps := []string{
			`CREATE TABLE entries_v4 (
				seq INTEGER PRIMARY KEY,
				playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
				track_key TEXT NOT NULL,
				track BLOB NOT NULL,
				imported INTEGER NOT NULL DEFAULT 0
			)`,
			`INSERT INTO entries_v4(seq,playlist,track_key,track) SELECT seq,playlist,track_key,track FROM entries`,
			`DROP TABLE entries`,
			`ALTER TABLE entries_v4 RENAME TO entries`,
			`CREATE INDEX IF NOT EXISTS playlist_order ON entries(playlist, seq)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS entries_unique ON entries(playlist, track_key) WHERE imported = 0`,
		}
		for _, s := range steps {
			if _, err := tx.Exec(s); err != nil {
				return err
			}
			if importHook != nil {
				if err := importHook(); err != nil {
					return err
				}
			}
		}
	}
	return MigratePlaylistImportRevisionSchema(tx, opts)
}

// MigratePlaylistImportRevisionSchema performs the idempotent v5 migration:
// adding sync_rev / sync_hash columns to playlist_import, creating
// playlist_import_sync_state, and backfilling rev=1 + content hash for
// existing v4 imported playlists.
func MigratePlaylistImportRevisionSchema(tx *sql.Tx, opts *MigrateOptions) error {
	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='playlist_import'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS playlist_import_sync_state (
		k TEXT PRIMARY KEY,
		v TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return err
	}
	has, err := TableHasColumn(tx, "playlist_import", "sync_rev")
	if err != nil {
		return err
	}
	if !has {
		if _, err := tx.Exec("ALTER TABLE playlist_import ADD COLUMN sync_rev INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	has, err = TableHasColumn(tx, "playlist_import", "sync_hash")
	if err != nil {
		return err
	}
	if !has {
		if _, err := tx.Exec("ALTER TABLE playlist_import ADD COLUMN sync_hash TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	rows, err := tx.Query("SELECT playlist FROM playlist_import WHERE sync_rev <= 0 OR sync_hash = '' ORDER BY playlist")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	backfill := defaultBackfillImportManifest
	if opts != nil && opts.BackfillImportManifest != nil {
		backfill = opts.BackfillImportManifest
	}
	for _, id := range ids {
		rev, hash, err := backfill(tx, id)
		if err != nil {
			return err
		}
		if rev < 1 {
			rev = 1
		}
		if _, err := tx.Exec("UPDATE playlist_import SET sync_rev=?, sync_hash=? WHERE playlist=?", rev, hash, id); err != nil {
			return err
		}
	}
	return nil
}

type importHashEntry struct {
	Pos        int      `json:"pos"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists"`
	Album      string   `json:"album"`
	DurationMS int64    `json:"durationMs"`
	SourceID   string   `json:"sourceId"`
	SourceKey  string   `json:"sourceKey"`
}

type importHashList struct {
	Kind     string            `json:"kind"`
	Platform string            `json:"platform"`
	OriginID string            `json:"originId"`
	Entries  []importHashEntry `json:"entries"`
}

func defaultBackfillImportManifest(tx *sql.Tx, playlist int64) (int64, string, error) {
	var kind, platform, originID, hash string
	var rev int64
	err := tx.QueryRow("SELECT kind,platform,origin_id,sync_rev,sync_hash FROM playlist_import WHERE playlist=?", playlist).
		Scan(&kind, &platform, &originID, &rev, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	if rev < 1 {
		rev = 1
	}
	if hash != "" {
		return rev, hash, nil
	}
	var entries []importHashEntry
	var hasEntriesTable int
	if err := tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='playlist_import_entries'").Scan(&hasEntriesTable); err != nil {
		return 0, "", err
	}
	if hasEntriesTable > 0 {
		rows, err := tx.Query("SELECT pos,title,artists,album,duration_ms,source_id,source_key FROM playlist_import_entries WHERE playlist=? ORDER BY pos ASC", playlist)
		if err != nil {
			return 0, "", err
		}
		defer rows.Close()
		for rows.Next() {
			var e importHashEntry
			var artistsRaw string
			if err := rows.Scan(&e.Pos, &e.Title, &artistsRaw, &e.Album, &e.DurationMS, &e.SourceID, &e.SourceKey); err != nil {
				return 0, "", err
			}
			_ = json.Unmarshal([]byte(artistsRaw), &e.Artists)
			if e.Artists == nil {
				e.Artists = []string{}
			}
			entries = append(entries, e)
		}
		if err := rows.Err(); err != nil {
			return 0, "", err
		}
	}
	if entries == nil {
		entries = []importHashEntry{}
	}
	raw, _ := json.Marshal(importHashList{
		Kind:     kind,
		Platform: platform,
		OriginID: originID,
		Entries:  entries,
	})
	sum := sha256.Sum256(raw)
	return rev, hex.EncodeToString(sum[:]), nil
}

// MigrateIdentityKeys upgrades v0 numeric track_keys to stable IdentityKey
// values, keeping the earlier seq row on conflict and preventing chain-conflict
// or deleted-row replay from accidentally deleting valid tracks.
func MigrateIdentityKeys(tx *sql.Tx) error {
	type entry struct {
		seq       int64
		playlist  int64
		key       string
		newKey    string
		trackData []byte
	}
	rows, err := tx.Query("SELECT seq, playlist, track_key, track FROM entries ORDER BY seq")
	if err != nil {
		return err
	}
	var entries []entry
	targetKeyBySeq := make(map[int64]string)
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.seq, &e.playlist, &e.key, &e.trackData); err != nil {
			rows.Close()
			return err
		}
		var t model.Track
		if json.Unmarshal(e.trackData, &t) == nil {
			if k := t.IdentityKey(); k != "" {
				e.newKey = k
			}
		}
		if e.newKey == "" {
			e.newKey = e.key
		}
		targetKeyBySeq[e.seq] = e.newKey
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	deleted := make(map[int64]bool)
	for i := range entries {
		e := &entries[i]
		if deleted[e.seq] {
			continue
		}
		if e.newKey == e.key {
			continue
		}
		var otherSeq int64
		err := tx.QueryRow("SELECT seq FROM entries WHERE playlist=? AND track_key=? AND seq<>? LIMIT 1", e.playlist, e.newKey, e.seq).Scan(&otherSeq)
		if err == nil {
			if target, known := targetKeyBySeq[otherSeq]; known && target != e.newKey {
				// Transient chain collision: otherSeq has a different final key
				// and has not migrated yet. Park it on a temporary key instead of
				// deleting a legitimate song.
				tmpKey := fmt.Sprintf("__cloudy_mig_%d", otherSeq)
				if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", tmpKey, otherSeq); err != nil {
					return err
				}
				if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", e.newKey, e.seq); err != nil {
					return err
				}
				continue
			}
			if otherSeq < e.seq {
				if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", e.seq); err != nil {
					return err
				}
				deleted[e.seq] = true
			} else {
				if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", otherSeq); err != nil {
					return err
				}
				deleted[otherSeq] = true
				if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", e.newKey, e.seq); err != nil {
					return err
				}
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", e.newKey, e.seq); err != nil {
			return err
		}
	}
	return nil
}

func marshalCoverJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

type coverJSONMember struct {
	name  string
	value json.RawMessage
}

func decodeCoverJSONObject(data []byte) ([]coverJSONMember, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("封面字段不是 JSON 对象")
	}
	var members []coverJSONMember
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, ok := tok.(string)
		if !ok {
			return nil, errors.New("封面字段名不是字符串")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, coverJSONMember{name: name, value: value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return nil, errors.New("封面字段后有多余 JSON")
		}
		return nil, err
	}
	return members, nil
}

func encodeCoverJSONObject(members []coverJSONMember) ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, m := range members {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := marshalCoverJSON(m.name)
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(m.value)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// ClearLegacyCoverSignature rewrites short-lived signed cover URLs in raw
// track JSON while preserving duplicate members, source order, and unknown
// fields verbatim. Returns (nil, nil) if no change is needed.
func ClearLegacyCoverSignature(data []byte) ([]byte, error) {
	top, err := decodeCoverJSONObject(data)
	if err != nil {
		return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
	}
	changed := false
	for i := range top {
		if !strings.EqualFold(top[i].name, "al") {
			continue
		}
		if bytes.Equal(bytes.TrimSpace(top[i].value), []byte("null")) {
			continue
		}
		album, err := decodeCoverJSONObject(top[i].value)
		if err != nil {
			return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
		}
		updated := false
		for j := range album {
			if !strings.EqualFold(album[j].name, "picUrl") {
				continue
			}
			var pic string
			if err := json.Unmarshal(album[j].value, &pic); err != nil {
				return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
			}
			if !TemporaryCoverURL(pic) {
				continue
			}
			var t model.Track
			if err := json.Unmarshal(data, &t); err != nil {
				return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
			}
			t.Album.PicURL = pic
			next, err := json.Marshal(PersistentTrack(t).Album.PicURL)
			if err != nil {
				return nil, err
			}
			album[j].value = next
			updated = true
		}
		if updated {
			value, err := encodeCoverJSONObject(album)
			if err != nil {
				return nil, err
			}
			top[i].value = value
			changed = true
		}
	}
	if !changed {
		return nil, nil
	}
	return encodeCoverJSONObject(top)
}

type coverUpdate struct {
	seq  int64
	data []byte
}

// mayHaveTemporaryCover is a fast byte pre-filter for HasTemporaryCovers:
// only rows containing both "http" (case-insensitive) and "?" or "@" (or their
// JSON unicode escapes) can possibly hold a signed/authenticated HTTP cover URL.
func mayHaveTemporaryCover(raw []byte) bool {
	hasMark := bytes.IndexByte(raw, '?') >= 0 || bytes.IndexByte(raw, '@') >= 0 ||
		bytes.Contains(raw, []byte(`\u003f`)) || bytes.Contains(raw, []byte(`\u003F`)) ||
		bytes.Contains(raw, []byte(`\u0040`))
	if !hasMark {
		return false
	}
	if bytes.Contains(raw, []byte("http")) {
		return true
	}
	for i := 0; i+4 <= len(raw); i++ {
		if (raw[i]|0x20) == 'h' && (raw[i+1]|0x20) == 't' && (raw[i+2]|0x20) == 't' && (raw[i+3]|0x20) == 'p' {
			return true
		}
	}
	return false
}

// HasTemporaryCovers reports whether any entry in db still contains a
// temporary signed cover URL.
func HasTemporaryCovers(db *sql.DB) (bool, error) {
	changes, err := coverUpdates(db, true)
	return len(changes) > 0, err
}

func coverUpdates(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, firstOnly bool) ([]coverUpdate, error) {
	rows, err := q.Query("SELECT seq, track FROM entries ORDER BY seq")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var changes []coverUpdate
	for rows.Next() {
		var seq int64
		var raw []byte
		if err := rows.Scan(&seq, &raw); err != nil {
			return nil, err
		}
		if firstOnly && !mayHaveTemporaryCover(raw) {
			continue
		}
		next, err := ClearLegacyCoverSignature(raw)
		if err != nil {
			return nil, fmt.Errorf("无法检查曲库封面数据: %w", err)
		}
		if next != nil {
			changes = append(changes, coverUpdate{seq, next})
			if firstOnly {
				break
			}
		}
	}
	return changes, rows.Err()
}

// ClearLegacyCoverSignatures rewrites all entries in tx that still have
// temporary signed cover URLs, calling hook (if non-nil) after each row.
func ClearLegacyCoverSignatures(tx *sql.Tx, hook func() error) error {
	changes, err := coverUpdates(tx, false)
	if err != nil {
		return err
	}
	for _, r := range changes {
		if _, err := tx.Exec("UPDATE entries SET track=? WHERE seq=?", r.data, r.seq); err != nil {
			return err
		}
		if hook != nil {
			if err := hook(); err != nil {
				return err
			}
		}
	}
	return nil
}
