package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

type conflictCopy = syncclient.ConflictCopy

func saveConflictCopyTx(tx *sql.Tx, listID, name, reason string, tracks []model.Track) error {
	return syncclient.SaveConflictCopyTx(tx, listID, name, reason, tracks, persistentTrack)
}

func listConflictCopies(db *sql.DB) ([]conflictCopy, error) {
	return syncclient.ListConflictCopies(db)
}

func restoreConflictCopyTx(db *sql.DB, copyID string) ([]model.Playlist, error) {
	return syncclient.RestoreConflictCopyTx(db, copyID, appSyncStoreHooks())
}

func resetReplicaState(db *sql.DB) error {
	return syncclient.ResetReplicaState(db)
}

func pendingSyncCount(db *sql.DB) int {
	return syncclient.PendingSyncCount(db, appSyncStoreHooks())
}

type localBackupInfo = syncclient.LocalBackupInfo

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sqliteTableExists(db *sql.DB, schema, table string) (bool, error) {
	var name string
	q := "SELECT name FROM sqlite_master WHERE type='table' AND name=?"
	if schema != "" && schema != "main" {
		q = fmt.Sprintf("SELECT name FROM %s.sqlite_master WHERE type='table' AND name=?", schema)
	}
	err := db.QueryRow(q, table).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return name == table, nil
}

func sqliteTableHasColumns(db *sql.DB, table string, required []string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()
	have := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		have[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, col := range required {
		if !have[strings.ToLower(col)] {
			return fmt.Errorf("曲库结构不完整：表 %s 缺少字段 %s", table, col)
		}
	}
	return nil
}

func sqliteForeignKeyCheck(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, schema string) error {
	stmt := "PRAGMA foreign_key_check"
	if schema != "" {
		stmt = fmt.Sprintf("PRAGMA %s.foreign_key_check", schema)
	}
	rows, err := q.Query(stmt)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("曲库外键一致性校验失败")
	}
	return rows.Err()
}

func inspectLocalBackup(path string) (localBackupInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return localBackupInfo{}, err
	}
	if st.IsDir() || st.Size() == 0 {
		return localBackupInfo{}, errors.New("备份文件为空或无效")
	}
	sum, err := fileSHA256(path)
	if err != nil {
		return localBackupInfo{}, err
	}
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return localBackupInfo{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.Exec("PRAGMA busy_timeout=3000")

	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || !strings.EqualFold(integrity, "ok") {
		return localBackupInfo{}, errors.New("备份文件完整性校验失败")
	}
	ver, err := libraryVersion(db)
	if err != nil {
		return localBackupInfo{}, err
	}
	for _, layout := range restorePlaylistLayout(ver) {
		table, cols := layout.name, strings.Split(layout.columns, ",")
		ok, err := sqliteTableExists(db, "main", table)
		if err != nil {
			return localBackupInfo{}, err
		}
		if !ok {
			return localBackupInfo{}, fmt.Errorf("不是有效的 Cloudy 音乐库：缺少表 %s", table)
		}
		if err := sqliteTableHasColumns(db, table, cols); err != nil {
			return localBackupInfo{}, err
		}
	}
	if err := sqliteForeignKeyCheck(db, ""); err != nil {
		return localBackupInfo{}, err
	}
	var likes, playlists, tracks int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", likedCollection).Scan(&likes); err != nil {
		return localBackupInfo{}, fmt.Errorf("读取收藏数量失败: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM playlists WHERE id>0").Scan(&playlists); err != nil {
		return localBackupInfo{}, fmt.Errorf("读取歌单数量失败: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist>0 OR playlist=?", likedCollection).Scan(&tracks); err != nil {
		return localBackupInfo{}, fmt.Errorf("读取曲目数量失败: %w", err)
	}
	// Verify every persisted track entry is valid JSON decodable into model.Track.
	entryRows, err := db.Query("SELECT track FROM entries")
	if err != nil {
		return localBackupInfo{}, fmt.Errorf("校验曲目记录失败: %w", err)
	}
	for entryRows.Next() {
		var raw []byte
		if err := entryRows.Scan(&raw); err != nil {
			entryRows.Close()
			return localBackupInfo{}, fmt.Errorf("读取曲目记录失败: %w", err)
		}
		var tr model.Track
		if err := json.Unmarshal(raw, &tr); err != nil {
			entryRows.Close()
			return localBackupInfo{}, fmt.Errorf("曲目记录已损坏，无法解码: %w", err)
		}
	}
	if err := entryRows.Err(); err != nil {
		entryRows.Close()
		return localBackupInfo{}, err
	}
	entryRows.Close()

	var libID string
	if hasCloud, err := sqliteTableExists(db, "main", "cloud_state"); err != nil {
		return localBackupInfo{}, err
	} else if hasCloud {
		var raw []byte
		err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
		if err == nil {
			var r replica
			if err := json.Unmarshal(raw, &r); err != nil {
				return localBackupInfo{}, fmt.Errorf("云端同步状态损坏: %w", err)
			}
			if err := validateReplicaListMap(&r); err != nil {
				return localBackupInfo{}, err
			}
			libID = r.Library
		} else if !errors.Is(err, sql.ErrNoRows) {
			return localBackupInfo{}, fmt.Errorf("读取云端同步状态失败: %w", err)
		}
	}
	if hasConflicts, err := sqliteTableExists(db, "main", "conflict_copies"); err != nil {
		return localBackupInfo{}, err
	} else if hasConflicts {
		cRows, err := db.Query("SELECT tracks FROM conflict_copies")
		if err != nil {
			return localBackupInfo{}, fmt.Errorf("校验冲突副本失败: %w", err)
		}
		for cRows.Next() {
			var raw []byte
			if err := cRows.Scan(&raw); err != nil {
				cRows.Close()
				return localBackupInfo{}, err
			}
			var trs []model.Track
			if err := json.Unmarshal(raw, &trs); err != nil {
				cRows.Close()
				return localBackupInfo{}, fmt.Errorf("冲突副本数据损坏: %w", err)
			}
		}
		if err := cRows.Err(); err != nil {
			cRows.Close()
			return localBackupInfo{}, err
		}
		cRows.Close()
	}

	return localBackupInfo{
		Path:      path,
		SHA256:    sum,
		Library:   libID,
		Version:   ver,
		Likes:     likes,
		Playlists: playlists,
		Tracks:    tracks,
		SizeBytes: st.Size(),
		CreatedAt: st.ModTime(),
	}, nil
}

func listLocalBackups(dir string) ([]localBackupInfo, error) {
	target := filepath.Join(dir, "backups")
	entries, err := os.ReadDir(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []localBackupInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "library-") || !strings.HasSuffix(e.Name(), ".sqlite") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, localBackupInfo{
			Path:      filepath.Join(target, e.Name()),
			SizeBytes: info.Size(),
			CreatedAt: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].Path > out[j].Path
	})
	return out, nil
}

func pruneLocalBackups(dir string, keep int) {
	if keep <= 0 {
		return
	}
	list, err := listLocalBackups(dir)
	if err != nil || len(list) <= keep {
		return
	}
	for _, item := range list[keep:] {
		_ = os.Remove(item.Path)
	}
}

// restoreLocalBackup previews or safely restores a backup onto dir/library.sqlite.
// When confirm is false, it returns the verified preview without modifying live files.
// When confirm is true, it takes a fresh backup of the current live library first
// and restores inside a SQLite transaction without touching active WAL/SHM files.
func restoreLocalBackup(dir, backupPath string, confirm bool) (localBackupInfo, error) {
	return restoreLocalBackupExpected(dir, backupPath, "", confirm)
}

func restoreLocalBackupExpected(dir, backupPath, expectedSHA string, confirm bool) (localBackupInfo, error) {
	info, err := inspectLocalBackup(backupPath)
	if err != nil {
		return localBackupInfo{}, err
	}
	if expectedSHA != "" && info.SHA256 != expectedSHA {
		return localBackupInfo{}, errors.New("备份文件在预览后已发生变化，请重新检查并预览")
	}
	livePath := filepath.Join(dir, "library.sqlite")
	if cur, err := inspectLocalBackup(livePath); err == nil {
		if cur.Library != "" && info.Library != "" && cur.Library != info.Library {
			return info, errors.New("备份属于另一云端库，已拒绝直接覆盖")
		}
	}
	if !confirm {
		return info, nil
	}
	if _, err := os.Stat(livePath); err == nil {
		if _, err := backupLibrary(dir); err != nil {
			return info, fmt.Errorf("恢复前备份当前曲库失败，已中止: %w", err)
		}
	}
	stage, err := os.MkdirTemp(dir, ".restore-")
	if err != nil {
		return info, err
	}
	defer os.RemoveAll(stage)
	tmp := filepath.Join(stage, "library.sqlite")
	srcDB, err := sql.Open("sqlite", backupPath+"?mode=ro")
	if err != nil {
		return info, err
	}
	_, vacErr := srcDB.Exec("VACUUM INTO ?", tmp)
	_ = srcDB.Close()
	if vacErr != nil {
		return info, vacErr
	}
	stagedInfo, err := inspectLocalBackup(tmp)
	if err != nil {
		return info, err
	}
	liveDB, err := sql.Open("sqlite", livePath)
	if err != nil {
		return info, err
	}
	liveDB.SetMaxOpenConns(1)
	verified, applyErr := applyStagedBackupVerified(liveDB, tmp, stagedInfo.Version)
	closeErr := liveDB.Close()
	if applyErr != nil {
		return info, applyErr
	}
	if closeErr != nil {
		return info, closeErr
	}
	verified.Path = livePath
	if st, err := os.Stat(livePath); err == nil {
		verified.SizeBytes = st.Size()
		verified.CreatedAt = st.ModTime()
	}
	if sum, err := fileSHA256(livePath); err == nil {
		verified.SHA256 = sum
	}
	return verified, nil
}

func restoreLocalBackupOnDB(db *sql.DB, dir, backupPath, expectedSHA string) (localBackupInfo, error) {
	info, err := inspectLocalBackup(backupPath)
	if err != nil {
		return localBackupInfo{}, err
	}
	if expectedSHA != "" && info.SHA256 != expectedSHA {
		return localBackupInfo{}, errors.New("备份文件在预览后已发生变化，请重新检查并预览")
	}
	livePath := filepath.Join(dir, "library.sqlite")
	if cur, err := inspectLocalBackup(livePath); err == nil {
		if cur.Library != "" && info.Library != "" && cur.Library != info.Library {
			return info, errors.New("备份属于另一云端库，已拒绝直接覆盖")
		}
	}
	if _, err := os.Stat(livePath); err == nil {
		if _, err := backupLibrary(dir); err != nil {
			return info, fmt.Errorf("恢复前备份当前曲库失败，已中止: %w", err)
		}
	}
	stage, err := os.MkdirTemp(dir, ".restore-")
	if err != nil {
		return info, err
	}
	defer os.RemoveAll(stage)
	tmp := filepath.Join(stage, "library.sqlite")
	srcDB, err := sql.Open("sqlite", backupPath+"?mode=ro")
	if err != nil {
		return info, err
	}
	_, vacErr := srcDB.Exec("VACUUM INTO ?", tmp)
	_ = srcDB.Close()
	if vacErr != nil {
		return info, vacErr
	}
	stagedInfo, err := inspectLocalBackup(tmp)
	if err != nil {
		return info, err
	}
	// Verify integrity inside the transaction BEFORE Commit so restore never
	// fails after mutating disk and leaves memory/disk split-brained.
	verified, err := applyStagedBackupVerified(db, tmp, stagedInfo.Version)
	if err != nil {
		return info, err
	}
	verified.Path = livePath
	verified.SHA256 = stagedInfo.SHA256
	if st, err := os.Stat(livePath); err == nil {
		verified.SizeBytes = st.Size()
		verified.CreatedAt = st.ModTime()
	}
	return verified, nil
}

func verifyRestoredTx(tx *sql.Tx) (localBackupInfo, error) {
	if err := sqliteForeignKeyCheck(tx, "main"); err != nil {
		return localBackupInfo{}, err
	}
	var likes, playlists, tracks int
	if err := tx.QueryRow("SELECT COUNT(*) FROM main.entries WHERE playlist=?", likedCollection).Scan(&likes); err != nil {
		return localBackupInfo{}, fmt.Errorf("校验收藏数量失败: %w", err)
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM main.playlists WHERE id>0").Scan(&playlists); err != nil {
		return localBackupInfo{}, fmt.Errorf("校验歌单数量失败: %w", err)
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM main.entries WHERE playlist>0 OR playlist=?", likedCollection).Scan(&tracks); err != nil {
		return localBackupInfo{}, fmt.Errorf("校验曲目数量失败: %w", err)
	}
	entryRows, err := tx.Query("SELECT track FROM main.entries")
	if err != nil {
		return localBackupInfo{}, fmt.Errorf("校验曲目记录失败: %w", err)
	}
	for entryRows.Next() {
		var raw []byte
		if err := entryRows.Scan(&raw); err != nil {
			entryRows.Close()
			return localBackupInfo{}, fmt.Errorf("读取曲目记录失败: %w", err)
		}
		var tr model.Track
		if err := json.Unmarshal(raw, &tr); err != nil {
			entryRows.Close()
			return localBackupInfo{}, fmt.Errorf("曲目记录已损坏，无法解码: %w", err)
		}
	}
	if err := entryRows.Err(); err != nil {
		entryRows.Close()
		return localBackupInfo{}, err
	}
	entryRows.Close()

	var libID string
	var rawCloud []byte
	err = tx.QueryRow("SELECT data FROM main.cloud_state WHERE id=1").Scan(&rawCloud)
	if err == nil {
		var r replica
		if err := json.Unmarshal(rawCloud, &r); err != nil {
			return localBackupInfo{}, fmt.Errorf("云端同步状态损坏: %w", err)
		}
		if err := validateReplicaListMap(&r); err != nil {
			return localBackupInfo{}, err
		}
		libID = r.Library
	} else if !errors.Is(err, sql.ErrNoRows) {
		return localBackupInfo{}, fmt.Errorf("读取云端同步状态失败: %w", err)
	}
	cRows, err := tx.Query("SELECT tracks FROM main.conflict_copies")
	if err != nil {
		return localBackupInfo{}, fmt.Errorf("校验冲突副本失败: %w", err)
	}
	for cRows.Next() {
		var raw []byte
		if err := cRows.Scan(&raw); err != nil {
			cRows.Close()
			return localBackupInfo{}, err
		}
		var trs []model.Track
		if err := json.Unmarshal(raw, &trs); err != nil {
			cRows.Close()
			return localBackupInfo{}, fmt.Errorf("冲突副本数据损坏: %w", err)
		}
	}
	if err := cRows.Err(); err != nil {
		cRows.Close()
		return localBackupInfo{}, err
	}
	cRows.Close()
	return localBackupInfo{
		Library:   libID,
		Version:   librarySchemaVersion,
		Likes:     likes,
		Playlists: playlists,
		Tracks:    tracks,
	}, nil
}

func applyStagedBackupToDB(db *sql.DB, stagedPath string, version int) error {
	_, err := applyStagedBackupVerified(db, stagedPath, version)
	return err
}

func applyStagedBackupVerified(db *sql.DB, stagedPath string, version int) (localBackupInfo, error) {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return localBackupInfo{}, err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(context.Background(), "PRAGMA busy_timeout=5000"); err != nil {
		return localBackupInfo{}, err
	}
	if _, err := conn.ExecContext(context.Background(), "PRAGMA foreign_keys=OFF"); err != nil {
		return localBackupInfo{}, err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA foreign_keys=ON")
	}()

	if _, err := conn.ExecContext(context.Background(), "ATTACH DATABASE ? AS restore_src", stagedPath); err != nil {
		return localBackupInfo{}, err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "DETACH DATABASE restore_src")
	}()

	tx, err := conn.BeginTx(context.Background(), nil)
	if err != nil {
		return localBackupInfo{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(librarySchema); err != nil {
		return localBackupInfo{}, err
	}
	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return localBackupInfo{}, err
	}
	// Lock the destination before inspecting its current authorization.
	// Never restore an unconfirmed switch from a snapshot.
	if _, err = tx.Exec("DELETE FROM main.cloud_state WHERE id!=1"); err != nil {
		return localBackupInfo{}, err
	}
	r, err := restoredScope(tx)
	if err != nil {
		return localBackupInfo{}, err
	}
	for _, table := range []string{"playlist_import_candidates", "playlist_import_entries", "playlist_import", "playlist_import_sync_state", "entries", "playlists", "cloud_state", "conflict_copies"} {
		if _, err := tx.Exec("DELETE FROM main." + table); err != nil {
			return localBackupInfo{}, err
		}
	}
	if err := restorePlaylistTables(tx, version); err != nil {
		return localBackupInfo{}, err
	}
	if err := skipUsedPlaylistIDs(tx, r); err != nil {
		return localBackupInfo{}, err
	}
	if r != nil {
		if err := saveReplica(tx, r); err != nil {
			return localBackupInfo{}, err
		}
	}
	var hasConflicts bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM restore_src.sqlite_master WHERE type='table' AND name='conflict_copies')").Scan(&hasConflicts); err != nil {
		return localBackupInfo{}, err
	}
	if hasConflicts {
		if _, err := tx.Exec("INSERT INTO main.conflict_copies(id,list_id,name,created_at,reason,tracks) SELECT id,list_id,name,created_at,reason,tracks FROM restore_src.conflict_copies"); err != nil {
			return localBackupInfo{}, err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA main.user_version = %d", librarySchemaVersion)); err != nil {
		return localBackupInfo{}, err
	}
	verified, err := verifyRestoredTx(tx)
	if err != nil {
		return localBackupInfo{}, fmt.Errorf("恢复前校验曲库失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return localBackupInfo{}, err
	}
	return verified, nil
}

// skipUsedPlaylistIDs keeps SQLite from handing a restored library a playlist
// id the backup had already used: only the surviving playlists come back, so
// the counter would otherwise fall behind the ids in the sync records. The
// records of deleted playlists also stop pointing at a local id.
func skipUsedPlaylistIDs(tx *sql.Tx, r *replica) error {
	var top int64
	var counted bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM restore_src.sqlite_master WHERE name='sqlite_sequence')").Scan(&counted); err != nil {
		return err
	}
	if counted {
		if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM restore_src.sqlite_sequence WHERE name='playlists'").Scan(&top); err != nil {
			return err
		}
	}
	if r != nil {
		for _, l := range r.Lists {
			top = max(top, l.Local)
			if l.Deleted && !l.Leaving {
				l.Local = 0
			}
		}
	}
	res, err := tx.Exec("UPDATE main.sqlite_sequence SET seq=MAX(seq,?) WHERE name='playlists'", top)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	_, err = tx.Exec("INSERT INTO main.sqlite_sequence(name,seq) VALUES('playlists',?)", top)
	return err
}

// Both scopes must allow a category. Cursors and pending operations must
// come from the same snapshot as their local playlist rows.
func restoredScope(tx *sql.Tx) (*replica, error) {
	read := func(query string) (*replica, error) {
		var raw []byte
		err := tx.QueryRow(query).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var r replica
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		if err := validateReplicaListMap(&r); err != nil {
			return nil, err
		}
		if r.Lists["likes"] == nil || r.Revision < 0 || r.OrderRevision < 0 {
			return nil, errors.New("同步状态不完整，恢复已中止")
		}
		return &r, nil
	}
	current, err := read("SELECT data FROM main.cloud_state WHERE id=1")
	if err != nil {
		return nil, err
	}
	var hasCloud bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM restore_src.sqlite_master WHERE type='table' AND name='cloud_state')").Scan(&hasCloud); err != nil {
		return nil, err
	}
	var saved *replica
	if hasCloud {
		saved, err = read("SELECT data FROM restore_src.cloud_state WHERE id=1")
		if err != nil {
			return nil, err
		}
	}
	res, err := syncclient.ComputeRestoredScope((*syncclient.Replica)(current), (*syncclient.Replica)(saved))
	return (*replica)(res), err
}

// Both preview and restore must recognize the same snapshot layout.
// v4 allowed duplicate imported tracks. v5 added manifest revisions and
// a sync cursor. Never derive destination identifiers from the backup.
type restoreTable struct{ name, columns string }

func restorePlaylistLayout(version int) []restoreTable {
	tables := []restoreTable{{"playlists", "id,name"}, {"entries", "seq,playlist,track_key,track"}}
	if version < 4 {
		return tables
	}
	tables[1].columns += ",imported"
	manifest := "playlist,kind,platform,origin_id,imported_at"
	if version >= 5 {
		manifest += ",sync_rev,sync_hash"
	}
	tables = append(tables,
		restoreTable{"playlist_import", manifest},
		restoreTable{"playlist_import_entries", "playlist,pos,entry_seq,title,artists,album,duration_ms,source_id,source_key,status,locked,chosen_source_id,chosen_source_key,playable,manual"},
		restoreTable{"playlist_import_candidates", "playlist,pos,idx,source_id,source_key,title,artists,album,duration_ms,playable,score"},
	)
	if version >= 5 {
		tables = append(tables, restoreTable{"playlist_import_sync_state", "k,v"})
	}
	return tables
}

func restorePlaylistTables(tx *sql.Tx, version int) error {
	if err := migratePlaylistImportSchema(tx); err != nil {
		return err
	}
	for _, table := range restorePlaylistLayout(version) {
		stmt := "INSERT INTO main." + table.name + "(" + table.columns + ") SELECT " + table.columns + " FROM restore_src." + table.name
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO main.playlists(id,name) VALUES(-1,'我喜欢的音乐'),(-2,'最近播放')"); err != nil {
		return err
	}
	if version == 0 {
		if err := migrateIdentityKeys(tx); err != nil {
			return err
		}
	}
	if err := clearLegacyCoverSignatures(tx); err != nil {
		return err
	}
	if version == 4 {
		return migratePlaylistImportRevisionSchema(tx)
	}
	return nil
}

// trackOrderSong converts a model.Track into a protocol-safe OrderSong if valid.
func trackOrderSong(t model.Track) (cloud.OrderSong, bool) {
	return syncclient.TrackOrderSong(t)
}

func reorderSharedList(l *sharedList, remote []cloud.OrderSong) {
	syncclient.ReorderSharedList(l, remote)
}

func filterOrderSongs(songs []cloud.OrderSong, keep map[string]bool) []cloud.OrderSong {
	return syncclient.FilterOrderSongs(songs, keep)
}

func hasSameOrderPrefix(a, b []cloud.OrderSong) bool {
	return syncclient.HasSameOrderPrefix(a, b)
}

// buildSafeExtraSong strips local paths, URLs, and credentials before opt-in extras upload.
func buildSafeExtraSong(t model.Track) (cloud.Song, bool) {
	return syncclient.BuildSafeExtraSong(t)
}

type extrasSyncResult = syncclient.ExtrasSyncResult

func exchangeCloudExtras(ctx context.Context, d cloud.Device, after int64, items []cloud.ExtraItem) (extrasSyncResult, error) {
	return syncclient.ExchangeExtras(ctx, d, after, items)
}

func exchangeCloudExtrasSince(ctx context.Context, d cloud.Device, after int64, items []cloud.ExtraItem, cursors map[string]int64) (extrasSyncResult, error) {
	return syncclient.ExchangeExtrasSince(ctx, d, after, items, cursors)
}

func orderListDiffers(l *sharedList, tracks []model.Track) ([]cloud.OrderSong, bool) {
	return syncclient.OrderListDiffers(l, tracks)
}
