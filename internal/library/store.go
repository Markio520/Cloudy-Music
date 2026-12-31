package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Rows returns all playlists (when id == 0) or a single playlist in tx.
// Built-in collections (id < 0) are returned newest-first.
func Rows(tx *sql.Tx, id int64) ([]model.Playlist, error) {
	query := "SELECT p.id,p.name,e.track,i.playlist IS NOT NULL FROM playlists p LEFT JOIN playlist_import i ON i.playlist=p.id LEFT JOIN entries e ON p.id=e.playlist"
	var args []any
	if id != 0 {
		query += " WHERE p.id=?"
		args = append(args, id)
	}
	rows, err := tx.Query(query+" ORDER BY p.id DESC,e.seq ASC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lists []model.Playlist
	for rows.Next() {
		var listID int64
		var imported bool
		var name string
		var data []byte
		if err := rows.Scan(&listID, &name, &data, &imported); err != nil {
			return nil, err
		}
		if len(lists) == 0 || lists[len(lists)-1].ID != listID {
			lists = append(lists, model.Playlist{ID: listID, Name: name, Imported: imported})
		}
		if data != nil {
			var t model.Track
			if err := json.Unmarshal(data, &t); err != nil {
				return nil, err
			}
			pl := &lists[len(lists)-1]
			pl.Tracks = append(pl.Tracks, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range lists {
		pl := &lists[i]
		if pl.ID < 0 {
			slices.Reverse(pl.Tracks)
		}
		pl.TrackCount = len(pl.Tracks)
		if pl.TrackCount > 0 {
			pl.CoverURL = pl.Tracks[0].Album.PicURL
		}
	}
	return lists, nil
}

// AllRows reads a consistent snapshot of all playlists from db in a read-only
// transaction.
func AllRows(db *sql.DB) ([]model.Playlist, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return Rows(tx, 0)
}

// IsImportedPlaylist reports whether playlist has a row in playlist_import.
func IsImportedPlaylist(tx *sql.Tx, playlist int64) (bool, error) {
	ok, err := tableExists(tx, "playlist_import")
	if err != nil || !ok {
		return false, err
	}
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM playlist_import WHERE playlist=?", playlist).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// CreatePlaylist inserts a new user playlist and returns its assigned ID.
func CreatePlaylist(tx *sql.Tx, name string) (int64, error) {
	r, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", name)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// RenamePlaylist renames a user playlist (id > 0).
func RenamePlaylist(tx *sql.Tx, id int64, name string) error {
	_, err := tx.Exec("UPDATE playlists SET name=? WHERE id=? AND id>0", name, id)
	return err
}

// DeletePlaylist deletes a user playlist (id > 0), cleaning up associated
// playlist_import_candidates rows (which have no foreign-key cascade) in the
// same transaction before deleting the playlist.
func DeletePlaylist(tx *sql.Tx, id int64) error {
	if id <= 0 {
		return nil
	}
	if ok, err := tableExists(tx, "playlist_import_candidates"); err != nil {
		return err
	} else if ok {
		if _, err := tx.Exec("DELETE FROM playlist_import_candidates WHERE playlist=?", id); err != nil {
			return err
		}
	}
	_, err := tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", id)
	return err
}

// ReorderPlaylist replaces all entries of playlist id with tracks in the given
// display order (reversed on disk for built-in collections where id < 0).
func ReorderPlaylist(tx *sql.Tx, id int64, tracks []model.Track) error {
	if _, err := tx.Exec("DELETE FROM entries WHERE playlist=?", id); err != nil {
		return err
	}
	if len(tracks) == 0 {
		return nil
	}
	imported := 0
	if yes, err := IsImportedPlaylist(tx, id); err != nil {
		return err
	} else if yes {
		imported = 1
	}
	hasImported, err := TableHasColumn(tx, "entries", "imported")
	if err != nil {
		return err
	}
	order := slices.Clone(tracks)
	if id < 0 {
		slices.Reverse(order)
	}
	var stmt *sql.Stmt
	if hasImported {
		stmt, err = tx.Prepare("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,?) ON CONFLICT DO NOTHING")
	} else {
		stmt, err = tx.Prepare("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING")
	}
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range order {
		t := order[i]
		b, err := json.Marshal(PersistentTrack(t))
		if err != nil {
			return err
		}
		if hasImported {
			_, err = stmt.Exec(id, t.IdentityKey(), b, imported)
		} else {
			_, err = stmt.Exec(id, t.IdentityKey(), b)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// RelinkTrack rewrites every entry matching oldTrack across all playlists to
// target while preserving per-row user overrides and imported repetitions.
func RelinkTrack(tx *sql.Tx, oldTrack, target model.Track) error {
	newTrack := PersistentTrack(target)
	newKey := newTrack.IdentityKey()
	if newKey == "" {
		return errors.New("无法识别要换到的歌曲")
	}
	hasImported, err := TableHasColumn(tx, "entries", "imported")
	if err != nil {
		return err
	}
	colExpr := "0"
	if hasImported {
		colExpr = "imported"
	}
	keys := oldTrack.IdentityKeys()
	needFullScan := len(keys) == 0
	if !needFullScan {
		var dummy int
		err := tx.QueryRow("SELECT 1 FROM entries WHERE track_key='' LIMIT 1").Scan(&dummy)
		if err == nil {
			needFullScan = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	var rows *sql.Rows
	if needFullScan {
		rows, err = tx.Query("SELECT seq,playlist,track," + colExpr + " FROM entries")
	} else {
		placeholders := strings.Repeat("?,", len(keys))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]any, len(keys))
		for i, k := range keys {
			args[i] = k
		}
		rows, err = tx.Query("SELECT seq,playlist,track,"+colExpr+" FROM entries WHERE track_key IN ("+placeholders+")", args...)
	}
	if err != nil {
		return err
	}
	type rowEdit struct {
		seq      int64
		playlist int64
		cur      model.Track
		imported bool
	}
	var edits []rowEdit
	for rows.Next() {
		var seq, pid int64
		var raw []byte
		var imported bool
		if sErr := rows.Scan(&seq, &pid, &raw, &imported); sErr != nil {
			rows.Close()
			return sErr
		}
		var cur model.Track
		if json.Unmarshal(raw, &cur) == nil && cur.SameRecording(&oldTrack) {
			edits = append(edits, rowEdit{seq: seq, playlist: pid, cur: cur, imported: imported})
		}
	}
	if rErr := rows.Err(); rErr != nil {
		rows.Close()
		return rErr
	}
	rows.Close()
	for _, ed := range edits {
		var dupSeq int64
		var dupRaw []byte
		// Imported rows are positional. Repeated tracks can have distinct
		// overrides and their entry_seq links must keep pointing at each row.
		dupErr := sql.ErrNoRows
		if !ed.imported {
			dupErr = tx.QueryRow("SELECT seq,track FROM entries WHERE playlist=? AND track_key=? AND seq<>?", ed.playlist, newKey, ed.seq).Scan(&dupSeq, &dupRaw)
		}
		if dupErr == nil {
			var dupTrack model.Track
			if err := json.Unmarshal(dupRaw, &dupTrack); err != nil {
				return err
			}
			if !dupTrack.SameRecording(&newTrack) {
				return errors.New("歌单中已有的歌曲标识不一致")
			}
			pb, err := json.Marshal(MergeRelinkTrack(ed.cur, dupTrack))
			if err != nil {
				return err
			}
			if _, err = tx.Exec("UPDATE entries SET track=? WHERE seq=?", pb, dupSeq); err != nil {
				return err
			}
			if _, err = tx.Exec("DELETE FROM entries WHERE seq=?", ed.seq); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(dupErr, sql.ErrNoRows) {
			return dupErr
		}
		b, err := json.Marshal(MergeRelinkTrack(ed.cur, newTrack))
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE entries SET track_key=?, track=? WHERE seq=?", newKey, b, ed.seq); err != nil {
			return err
		}
	}
	return nil
}

// playlistIndex is an in-memory index of a single playlist's entries built from
// one table scan so batch mutations (ApplyTrackMutation, MergeRecent) run in O(N+M)
// instead of O(N*M).
type playlistIndex struct {
	byKey   map[string][]int64
	seqKeys map[int64][]string
}

func loadPlaylistIndex(tx *sql.Tx, playlist int64) (*playlistIndex, error) {
	rows, err := tx.Query("SELECT seq, track_key, track FROM entries WHERE playlist=?", playlist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &playlistIndex{
		byKey:   make(map[string][]int64),
		seqKeys: make(map[int64][]string),
	}
	for rows.Next() {
		var seq int64
		var key string
		var raw []byte
		if err := rows.Scan(&seq, &key, &raw); err != nil {
			return nil, err
		}
		var stored model.Track
		var keys []string
		if json.Unmarshal(raw, &stored) == nil {
			keys = stored.IdentityKeys()
		}
		if len(keys) == 0 && key != "" {
			keys = []string{key}
		}
		idx.addKeys(seq, keys)
	}
	return idx, rows.Err()
}

func (idx *playlistIndex) addKeys(seq int64, keys []string) {
	if len(keys) == 0 {
		return
	}
	idx.seqKeys[seq] = keys
	for _, k := range keys {
		idx.byKey[k] = append(idx.byKey[k], seq)
	}
}

func (idx *playlistIndex) addTrack(seq int64, t *model.Track, fallbackKey string) {
	keys := t.IdentityKeys()
	if len(keys) == 0 && fallbackKey != "" {
		keys = []string{fallbackKey}
	}
	idx.addKeys(seq, keys)
}

func (idx *playlistIndex) exists(t *model.Track) bool {
	for _, k := range t.IdentityKeys() {
		if len(idx.byKey[k]) > 0 {
			return true
		}
	}
	return false
}

func (idx *playlistIndex) matchingSeqs(t *model.Track) []int64 {
	var seqs []int64
	for _, k := range t.IdentityKeys() {
		for _, seq := range idx.byKey[k] {
			if !slices.Contains(seqs, seq) {
				seqs = append(seqs, seq)
			}
		}
	}
	return seqs
}

func (idx *playlistIndex) removeSeq(seq int64) {
	keys, ok := idx.seqKeys[seq]
	if !ok {
		return
	}
	delete(idx.seqKeys, seq)
	for _, k := range keys {
		list := idx.byKey[k]
		for i, s := range list {
			if s == seq {
				list = append(list[:i], list[i+1:]...)
				break
			}
		}
		if len(list) == 0 {
			delete(idx.byKey, k)
		} else {
			idx.byKey[k] = list
		}
	}
}

// RestoreRecent keeps plays since the clear ahead of restored history.
func RestoreRecent(tx *sql.Tx, previous []model.Track, limit int) error {
	lists, err := Rows(tx, RecentCollection)
	if err != nil {
		return err
	}
	if len(lists) == 0 {
		return sql.ErrNoRows
	}
	current := lists[0].Tracks
	seen := make(map[string]bool, len(current))
	for i := range current {
		MarkIdentity(seen, &current[i])
	}
	for i := range previous {
		if len(current) >= limit {
			break
		}
		if !IdentitySeen(seen, &previous[i]) {
			current = append(current, previous[i])
			MarkIdentity(seen, &previous[i])
		}
	}
	return ReorderPlaylist(tx, RecentCollection, current)
}

// MergeRecent adds another device's history to RecentCollection. The sync
// protocol carries no play times, so remote songs go behind the local ones:
// what was just heard here stays first, and a full history loses nothing.
func MergeRecent(tx *sql.Tx, tracks []model.Track, historyLimit int) error {
	if historyLimit <= 0 {
		historyLimit = DefaultHistoryLimit
	}
	return RestoreRecent(tx, tracks, historyLimit)
}

// ClearRecent deletes all entries from RecentCollection.
func ClearRecent(tx *sql.Tx) error {
	_, err := tx.Exec("DELETE FROM entries WHERE playlist=?", RecentCollection)
	return err
}

// ApplyTrackMutation applies one of "like", "play", "remove", "add", or
// "create" track mutations to playlist id inside tx.
func ApplyTrackMutation(tx *sql.Tx, kind string, id int64, tracks []model.Track, historyLimit int) error {
	if historyLimit <= 0 {
		historyLimit = DefaultHistoryLimit
	}
	if len(tracks) > 0 {
		idx, err := loadPlaylistIndex(tx, id)
		if err != nil {
			return err
		}
		hasImported := false
		imported := 0
		if kind == "add" {
			hasImported, err = TableHasColumn(tx, "entries", "imported")
			if err != nil {
				return err
			}
			if hasImported {
				if yes, err := IsImportedPlaylist(tx, id); err != nil {
					return err
				} else if yes {
					imported = 1
				}
			}
		}
		for i := range tracks {
			t := tracks[i]
			key := t.IdentityKey()
			if kind == "like" || kind == "remove" || kind == "play" {
				seqs := idx.matchingSeqs(&t)
				var deleted int64
				for _, seq := range seqs {
					res, err := tx.Exec("DELETE FROM entries WHERE seq=?", seq)
					if err != nil {
						return err
					}
					n, err := res.RowsAffected()
					if err != nil {
						return err
					}
					deleted += n
					idx.removeSeq(seq)
				}
				if kind == "remove" || (kind == "like" && deleted > 0) {
					continue
				}
				// For "like" with deleted == 0, matchingSeqs already proved no
				// matching recording exists in the playlist, so skip any second lookup.
			} else if kind == "add" || kind == "create" {
				if idx.exists(&t) {
					continue
				}
			}
			b, err := json.Marshal(PersistentTrack(t))
			if err != nil {
				return err
			}
			var res sql.Result
			if kind == "add" && hasImported {
				res, err = tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", id, key, b, imported)
			} else {
				res, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, key, b)
			}
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				if seq, err := res.LastInsertId(); err == nil {
					idx.addTrack(seq, &t, key)
				}
			}
		}
	}
	if kind == "play" {
		_, err := tx.Exec("DELETE FROM entries WHERE seq IN (SELECT seq FROM entries WHERE playlist=? ORDER BY seq DESC LIMIT -1 OFFSET ?)", id, historyLimit)
		return err
	}
	return nil
}

// DismissConflictCopy removes a stored conflict copy by ID.
func DismissConflictCopy(db *sql.DB, conflictID string) error {
	_, err := db.Exec("DELETE FROM conflict_copies WHERE id=?", conflictID)
	return err
}

// BackupOptions configures optional validation and retention hooks for Backup.
type BackupOptions struct {
	// Validate, if non-nil, inspects the staged snapshot file before promoting it
	// into the backups directory. If nil, IntegrityCheck and Version are run.
	Validate func(tmpPath string) error
	// Prune, if non-nil, is called with dir after the backup file is promoted.
	Prune func(dir string)
}

// Backup takes a consistent SQLite snapshot of dir/library.sqlite into
// dir/backups/library-<timestamp>.sqlite using VACUUM INTO, rejecting
// snapshots that still contain temporary signed cover URLs or fail validation.
func Backup(dir string, opts *BackupOptions) (string, error) {
	srcPath := filepath.Join(dir, "library.sqlite")
	if _, err := os.Stat(srcPath); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "backups")
	if err := os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", SQLiteDSN(srcPath, false))
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		return "", err
	}
	path := filepath.Join(target, "library-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
	if _, err := Version(db); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	tmp := filepath.Join(stage, "library.sqlite")
	if _, err = db.Exec("VACUUM INTO ?", tmp); err != nil {
		return "", err
	}
	snapshot, err := sql.Open("sqlite", SQLiteDSN(tmp, true))
	if err != nil {
		return "", err
	}
	snapshot.SetMaxOpenConns(1)
	dirty, err := HasTemporaryCovers(snapshot)
	if err == nil && (opts == nil || opts.Validate == nil) {
		err = IntegrityCheck(snapshot)
	}
	closeErr := snapshot.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if dirty {
		return "", fmt.Errorf("曲库封面尚未完成清理，已取消备份")
	}
	if opts != nil && opts.Validate != nil {
		if err := opts.Validate(tmp); err != nil {
			return "", err
		}
	}
	if err = os.Rename(tmp, path); err != nil {
		return "", err
	}
	if opts != nil && opts.Prune != nil {
		opts.Prune(dir)
	}
	return path, nil
}

type tableSnapshot struct {
	cols []string
	rows [][]any
}

func readTableSnapshot(tx *sql.Tx, table string) (*tableSnapshot, error) {
	ok, err := tableExists(tx, table)
	if err != nil || !ok {
		return nil, err
	}
	cols, err := tableColumns(tx, table)
	if err != nil || len(cols) == 0 {
		return nil, err
	}
	var qb strings.Builder
	qb.WriteString("SELECT ")
	for i, c := range cols {
		if i > 0 {
			qb.WriteByte(',')
		}
		qb.WriteByte('"')
		qb.WriteString(c)
		qb.WriteByte('"')
	}
	qb.WriteString(` FROM "`)
	qb.WriteString(table)
	qb.WriteByte('"')
	rows, err := tx.Query(qb.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	snap := &tableSnapshot{cols: cols}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				vals[i] = append([]byte(nil), b...)
			}
		}
		snap.rows = append(snap.rows, vals)
	}
	return snap, rows.Err()
}

func writeTableSnapshot(tx *sql.Tx, table string, snap *tableSnapshot) error {
	if snap == nil || len(snap.rows) == 0 {
		return nil
	}
	ok, err := tableExists(tx, table)
	if err != nil || !ok {
		return err
	}
	dstCols, err := tableColumns(tx, table)
	if err != nil {
		return err
	}
	dstSet := make(map[string]bool, len(dstCols))
	for _, c := range dstCols {
		dstSet[c] = true
	}
	var commonCols []string
	var srcIdx []int
	for i, c := range snap.cols {
		if dstSet[c] {
			commonCols = append(commonCols, c)
			srcIdx = append(srcIdx, i)
		}
	}
	if len(commonCols) == 0 {
		return nil
	}
	var qb strings.Builder
	qb.WriteString(`INSERT INTO "`)
	qb.WriteString(table)
	qb.WriteString(`"(`)
	for i, c := range commonCols {
		if i > 0 {
			qb.WriteByte(',')
		}
		qb.WriteByte('"')
		qb.WriteString(c)
		qb.WriteByte('"')
	}
	qb.WriteString(") VALUES(")
	for i := range commonCols {
		if i > 0 {
			qb.WriteByte(',')
		}
		qb.WriteByte('?')
	}
	qb.WriteByte(')')
	stmt, err := tx.Prepare(qb.String())
	if err != nil {
		return err
	}
	defer stmt.Close()
	args := make([]any, len(srcIdx))
	for _, row := range snap.rows {
		for i, idx := range srcIdx {
			args[i] = row[idx]
		}
		if _, err := stmt.Exec(args...); err != nil {
			return err
		}
	}
	return nil
}

// RestoreSnapshot validates backupPath and atomically replaces the library
// contents in db with the backup snapshot, preserving entries.imported (including
// duplicate tracks in imported playlists) as well as playlist_import*,
// playlist_import_sync_state, and conflict_copies when present.
func RestoreSnapshot(db *sql.DB, backupPath string) error {
	if _, err := os.Stat(backupPath); err != nil {
		return err
	}
	src, err := sql.Open("sqlite", SQLiteDSN(backupPath, true))
	if err != nil {
		return err
	}
	src.SetMaxOpenConns(1)

	type savedPlaylist struct {
		id   int64
		name string
	}
	type savedEntry struct {
		seq      int64
		playlist int64
		trackKey string
		track    []byte
		imported int
	}

	var playlists []savedPlaylist
	var entries []savedEntry
	extraNames := []string{
		"playlist_import",
		"playlist_import_entries",
		"playlist_import_candidates",
		"playlist_import_sync_state",
		"conflict_copies",
	}
	extras := make(map[string]*tableSnapshot, len(extraNames))

	readErr := func() error {
		defer src.Close()
		if err := IntegrityCheck(src); err != nil {
			return err
		}
		if _, err := Version(src); err != nil {
			return err
		}
		srcTx, err := src.Begin()
		if err != nil {
			return err
		}
		defer srcTx.Rollback()

		pRows, err := srcTx.Query("SELECT id, name FROM playlists ORDER BY id ASC")
		if err != nil {
			return err
		}
		for pRows.Next() {
			var sp savedPlaylist
			if err := pRows.Scan(&sp.id, &sp.name); err != nil {
				pRows.Close()
				return err
			}
			playlists = append(playlists, sp)
		}
		if err := pRows.Err(); err != nil {
			pRows.Close()
			return err
		}
		pRows.Close()

		srcHasImported, err := TableHasColumn(srcTx, "entries", "imported")
		if err != nil {
			return err
		}
		var eRows *sql.Rows
		if srcHasImported {
			eRows, err = srcTx.Query("SELECT seq, playlist, track_key, track, imported FROM entries ORDER BY seq ASC")
		} else {
			eRows, err = srcTx.Query("SELECT seq, playlist, track_key, track FROM entries ORDER BY seq ASC")
		}
		if err != nil {
			return err
		}
		for eRows.Next() {
			var se savedEntry
			var raw []byte
			if srcHasImported {
				err = eRows.Scan(&se.seq, &se.playlist, &se.trackKey, &raw, &se.imported)
			} else {
				err = eRows.Scan(&se.seq, &se.playlist, &se.trackKey, &raw)
			}
			if err != nil {
				eRows.Close()
				return err
			}
			se.track = append([]byte(nil), raw...)
			entries = append(entries, se)
		}
		if err := eRows.Err(); err != nil {
			eRows.Close()
			return err
		}
		eRows.Close()

		for _, name := range extraNames {
			snap, err := readTableSnapshot(srcTx, name)
			if err != nil {
				return err
			}
			extras[name] = snap
		}
		return nil
	}()
	if readErr != nil {
		return readErr
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Clear tables in FK-safe order.
	for _, tbl := range []string{
		"playlist_import_candidates",
		"playlist_import_entries",
		"playlist_import",
		"playlist_import_sync_state",
		"conflict_copies",
	} {
		if ok, err := tableExists(tx, tbl); err != nil {
			return err
		} else if ok {
			if _, err := tx.Exec(`DELETE FROM "` + tbl + `"`); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec("DELETE FROM entries"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM playlists WHERE id > 0"); err != nil {
		return err
	}

	for _, pl := range playlists {
		if pl.id > 0 {
			if _, err := tx.Exec("INSERT INTO playlists(id, name) VALUES(?, ?)", pl.id, pl.name); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec("INSERT OR IGNORE INTO playlists(id, name) VALUES(?, ?)", pl.id, pl.name); err != nil {
				return err
			}
		}
	}

	// Restore playlist_import before entries so metadata is in place.
	if err := writeTableSnapshot(tx, "playlist_import", extras["playlist_import"]); err != nil {
		return err
	}

	dstHasImported, err := TableHasColumn(tx, "entries", "imported")
	if err != nil {
		return err
	}
	var entryStmt *sql.Stmt
	if dstHasImported {
		entryStmt, err = tx.Prepare("INSERT INTO entries(seq, playlist, track_key, track, imported) VALUES(?, ?, ?, ?, ?)")
	} else {
		entryStmt, err = tx.Prepare("INSERT INTO entries(seq, playlist, track_key, track) VALUES(?, ?, ?, ?) ON CONFLICT DO NOTHING")
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if dstHasImported {
			_, err = entryStmt.Exec(e.seq, e.playlist, e.trackKey, e.track, e.imported)
		} else {
			_, err = entryStmt.Exec(e.seq, e.playlist, e.trackKey, e.track)
		}
		if err != nil {
			entryStmt.Close()
			return err
		}
	}
	if err := entryStmt.Close(); err != nil {
		return err
	}

	for _, tbl := range []string{
		"playlist_import_entries",
		"playlist_import_candidates",
		"playlist_import_sync_state",
		"conflict_copies",
	} {
		if err := writeTableSnapshot(tx, tbl, extras[tbl]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RestoreRemoved inserts a missing track beside its closest surviving neighbour.
// Read the current order inside the write transaction so later edits survive.
func RestoreRemoved(tx *sql.Tx, id int64, track model.Track, original []model.Track) error {
	lists, err := Rows(tx, id)
	if err != nil {
		return err
	}
	if len(lists) == 0 {
		return sql.ErrNoRows
	}
	current := lists[0].Tracks
	index := func(list []model.Track, t model.Track) int {
		return slices.IndexFunc(list, func(x model.Track) bool { return x.SameRecording(&t) })
	}
	if index(current, track) >= 0 {
		return nil
	}
	at := index(original, track)
	if at < 0 {
		return sql.ErrNoRows
	}
	put := restoreAt(current, original, at)
	return ReorderPlaylist(tx, id, slices.Insert(current, put, track))
}

// restoreAt is where in current the row of original at at belongs: beside its
// closest surviving neighbour.
func restoreAt(current, original []model.Track, at int) int {
	// A neighbour repeated in the list is found by which copy it is.
	near := func(i int) int {
		nth, last := 0, -1
		for j := range i {
			if original[j].SameRecording(&original[i]) {
				nth++
			}
		}
		for j := range current {
			if current[j].SameRecording(&original[i]) {
				if last = j; nth == 0 {
					break
				}
				nth--
			}
		}
		return last
	}
	put := min(at, len(current))
	for d := 1; d < len(original); d++ {
		if at-d >= 0 {
			if i := near(at - d); i >= 0 {
				put = i + 1
				break
			}
		}
		if at+d < len(original) {
			if i := near(at + d); i >= 0 {
				put = i
				break
			}
		}
	}
	return put
}
