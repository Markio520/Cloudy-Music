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
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type conflictCopy struct {
	ID        string
	ListID    string
	Name      string
	CreatedAt int64
	Reason    string
	Tracks    []model.Track
}

func saveConflictCopyTx(tx *sql.Tx, listID, name, reason string, tracks []model.Track) error {
	if len(tracks) == 0 && name == "" {
		return nil
	}
	safe := persistentTracks(tracks)
	raw, err := json.Marshal(safe)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		"INSERT INTO conflict_copies(id,list_id,name,created_at,reason,tracks) VALUES(?,?,?,?,?,?)",
		cloud.ID()[:24], listID, name, time.Now().Unix(), reason, raw,
	)
	return err
}

func listConflictCopies(db *sql.DB) ([]conflictCopy, error) {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS conflict_copies (
		id TEXT PRIMARY KEY, list_id TEXT NOT NULL, name TEXT NOT NULL,
		created_at INTEGER NOT NULL, reason TEXT NOT NULL, tracks BLOB NOT NULL)`); err != nil {
		return nil, err
	}
	rows, err := db.Query("SELECT id,list_id,name,created_at,reason,tracks FROM conflict_copies ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []conflictCopy
	for rows.Next() {
		var c conflictCopy
		var raw []byte
		if err := rows.Scan(&c.ID, &c.ListID, &c.Name, &c.CreatedAt, &c.Reason, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &c.Tracks); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func restoreConflictCopyTx(db *sql.DB, copyID string) ([]model.Playlist, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var name string
	var raw []byte
	if err := tx.QueryRow("SELECT name,tracks FROM conflict_copies WHERE id=?", copyID).Scan(&name, &raw); err != nil {
		return nil, err
	}
	var tracks []model.Track
	if err := json.Unmarshal(raw, &tracks); err != nil {
		return nil, err
	}
	restoredName := name + "（冲突恢复）"
	res, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", restoredName)
	if err != nil {
		return nil, err
	}
	pid, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	for _, t := range tracks {
		b, err := json.Marshal(persistentTrack(t))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", pid, historyKey(&t), b); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec("DELETE FROM conflict_copies WHERE id=?", copyID); err != nil {
		return nil, err
	}
	lists, err := libraryRows(tx, 0)
	if err != nil {
		return nil, err
	}
	return lists, tx.Commit()
}

func resetReplicaState(db *sql.DB) error {
	_, err := db.Exec("DELETE FROM cloud_state")
	return err
}

func pendingSyncCount(db *sql.DB) int {
	var raw []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw); err != nil {
		return 0
	}
	var r replica
	if json.Unmarshal(raw, &r) != nil {
		return 0
	}
	if err := validateReplicaListMap(&r); err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	tx, err := db.Begin()
	if err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	lists, err := libraryRows(tx, 0)
	_ = tx.Rollback()
	if err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	r.capture(lists)
	r.holdPaused()
	return len(r.Pending) + len(r.PendingOrders)
}

type localBackupInfo struct {
	Path      string
	SHA256    string
	Library   string
	Version   int
	Likes     int
	Playlists int
	Tracks    int
	SizeBytes int64
	CreatedAt time.Time
}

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
	applyErr := applyStagedBackupToDB(liveDB, tmp, stagedInfo.Version)
	closeErr := liveDB.Close()
	if applyErr != nil {
		return info, applyErr
	}
	if closeErr != nil {
		return info, closeErr
	}
	verified, err := inspectLocalBackup(livePath)
	if err != nil {
		return info, fmt.Errorf("恢复后校验曲库失败: %w", err)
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
	if err := applyStagedBackupToDB(db, tmp, stagedInfo.Version); err != nil {
		return info, err
	}
	verified, err := inspectLocalBackup(livePath)
	if err != nil {
		return info, fmt.Errorf("恢复后校验曲库失败: %w", err)
	}
	return verified, nil
}

func applyStagedBackupToDB(db *sql.DB, stagedPath string, version int) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(context.Background(), "PRAGMA busy_timeout=5000"); err != nil {
		return err
	}
	if _, err := conn.ExecContext(context.Background(), "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA foreign_keys=ON")
	}()

	if _, err := conn.ExecContext(context.Background(), "ATTACH DATABASE ? AS restore_src", stagedPath); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "DETACH DATABASE restore_src")
	}()

	tx, err := conn.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(librarySchema); err != nil {
		return err
	}
	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return err
	}
	// Lock the destination before inspecting its current authorization.
	// Never restore an unconfirmed switch from a snapshot.
	if _, err = tx.Exec("DELETE FROM main.cloud_state WHERE id!=1"); err != nil {
		return err
	}
	r, err := restoredScope(tx)
	if err != nil {
		return err
	}
	for _, table := range []string{"playlist_import_candidates", "playlist_import_entries", "playlist_import", "playlist_import_sync_state", "entries", "playlists", "cloud_state", "conflict_copies"} {
		if _, err := tx.Exec("DELETE FROM main." + table); err != nil {
			return err
		}
	}
	if r != nil {
		if err := saveReplica(tx, r); err != nil {
			return err
		}
	}
	if err := restorePlaylistTables(tx, version); err != nil {
		return err
	}
	var hasConflicts bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM restore_src.sqlite_master WHERE type='table' AND name='conflict_copies')").Scan(&hasConflicts); err != nil {
		return err
	}
	if hasConflicts {
		if _, err := tx.Exec("INSERT INTO main.conflict_copies(id,list_id,name,created_at,reason,tracks) SELECT id,list_id,name,created_at,reason,tracks FROM restore_src.conflict_copies"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA main.user_version = %d", librarySchemaVersion)); err != nil {
		return err
	}
	if err := sqliteForeignKeyCheck(tx, "main"); err != nil {
		return err
	}
	return tx.Commit()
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
	if current == nil && saved == nil {
		return nil, nil
	}
	choice := scopeNeither
	if saved == nil {
		// Never automatically upload an unbound snapshot via the old device.
		saved = &replica{State: replicaStateVersion, Lists: map[string]*sharedList{"likes": {Local: likedCollection, Confirmed: true}}}
	} else if current != nil && current.Library != "" && saved.Library != "" {
		if current.Library != saved.Library {
			return nil, errors.New("备份属于另一云端库，已拒绝直接覆盖")
		}
		a, b := current.scope(), saved.scope()
		choice = selectedScope(a.allows(true) && b.allows(true), a.allows(false) && b.allows(false))
	}
	saved.Reconfirm = saved.Reconfirm || current == nil || current.Reconfirm || saved.Library == "" || current.Library == ""
	if err := saved.selectScope(&choice); err != nil {
		return nil, err
	}
	return saved, nil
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
	s := shareSong(t)
	if s.Source == "" || s.Key == "" {
		return cloud.OrderSong{}, false
	}
	op := cloud.OrderUpdate{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{{Source: s.Source, Key: s.Key}}}
	if op.Validate() != nil {
		return cloud.OrderSong{}, false
	}
	return cloud.OrderSong{Source: s.Source, Key: s.Key}, true
}

func reorderSharedList(l *sharedList, remote []cloud.OrderSong) {
	if l == nil || len(remote) == 0 || len(l.Songs) < 2 {
		return
	}
	byKey := make(map[string]cloud.Song, len(l.Songs))
	for _, s := range l.Songs {
		byKey[s.Source+"\x00"+s.Key] = s
	}
	reordered := make([]cloud.Song, 0, len(l.Songs))
	used := make(map[string]bool, len(l.Songs))
	for _, rs := range remote {
		k := rs.Source + "\x00" + rs.Key
		if s, ok := byKey[k]; ok && !used[k] {
			reordered = append(reordered, s)
			used[k] = true
		}
	}
	for _, s := range l.Songs {
		k := s.Source + "\x00" + s.Key
		if !used[k] {
			reordered = append(reordered, s)
		}
	}
	l.Songs = reordered
}

func filterOrderSongs(songs []cloud.OrderSong, keep map[string]bool) []cloud.OrderSong {
	out := make([]cloud.OrderSong, 0, len(songs))
	for _, s := range songs {
		if keep[s.Source+"\x00"+s.Key] {
			out = append(out, s)
		}
	}
	return out
}

func hasSameOrderPrefix(a, b []cloud.OrderSong) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// buildSafeExtraSong strips local paths, URLs, and credentials before opt-in extras upload.
func buildSafeExtraSong(t model.Track) (cloud.Song, bool) {
	s := shareSong(t)
	if s.Source == "" || s.Key == "" {
		return cloud.Song{}, false
	}
	if err := cloud.ValidateChange(cloud.Change{ID: cloud.ID(), Kind: "add", List: "likes", Song: s}); err != nil {
		return cloud.Song{}, false
	}
	return s, true
}

type extrasSyncResult struct {
	After       int64
	History     *cloud.HistoryExtra
	Progress    *cloud.ProgressExtra
	Queue       *cloud.QueueExtra
	LyricOffset *cloud.LyricOffsetExtra
	Supported   bool
}

func exchangeCloudExtras(ctx context.Context, d cloud.Device, after int64, items []cloud.ExtraItem) (extrasSyncResult, error) {
	return exchangeCloudExtrasSince(ctx, d, after, items, nil)
}

func exchangeCloudExtrasSince(ctx context.Context, d cloud.Device, after int64, items []cloud.ExtraItem, cursors map[string]int64) (extrasSyncResult, error) {
	out, ok, err := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: after, Items: items})
	if err != nil || !ok {
		return extrasSyncResult{After: after, Supported: ok}, err
	}
	res := extrasSyncResult{After: out.After, Supported: true}
	for _, it := range out.Items {
		// A newly enabled kind can rewind the shared cursor. Replaying an
		// already applied item would discard edits deferred during catch-up.
		if cursor, active := cursors[it.Kind]; active && it.Version <= cursor {
			continue
		}
		switch it.Kind {
		case "history":
			var h cloud.HistoryExtra
			if json.Unmarshal(it.Payload, &h) == nil {
				res.History = &h
			}
		case "progress":
			var p cloud.ProgressExtra
			if json.Unmarshal(it.Payload, &p) == nil {
				res.Progress = &p
			}
		case "queue":
			var q cloud.QueueExtra
			if json.Unmarshal(it.Payload, &q) == nil {
				res.Queue = &q
			}
		case "lyric_offset":
			var l cloud.LyricOffsetExtra
			if json.Unmarshal(it.Payload, &l) == nil {
				res.LyricOffset = &l
			}
		}
	}
	return res, nil
}

// resolvedOrderSong resolves a track to the confirmed server identity in l
// (reusing LegacyKeys / existing server song identity when present).
func (l *sharedList) resolvedOrderSong(t model.Track, byKey map[string]cloud.Song) (cloud.OrderSong, bool) {
	if l != nil && len(byKey) > 0 {
		for _, k := range l.trackSongKeys(t) {
			if s, ok := byKey[k]; ok {
				op := cloud.OrderUpdate{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{{Source: s.Source, Key: s.Key}}}
				if op.Validate() == nil {
					return cloud.OrderSong{Source: s.Source, Key: s.Key}, true
				}
			}
		}
	}
	if l != nil && len(l.LegacyKeys) > 0 {
		if key := l.LegacyKeys[t.IdentityKey()]; key != "" {
			osong := cloud.OrderSong{Source: "device-file", Key: key}
			op := cloud.OrderUpdate{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{osong}}
			if op.Validate() == nil {
				return osong, true
			}
		}
	}
	return trackOrderSong(t)
}

func orderListDiffers(l *sharedList, tracks []model.Track) ([]cloud.OrderSong, bool) {
	if l == nil || len(tracks) < 2 || len(l.Songs) < 2 {
		return nil, false
	}
	oldSet := make(map[string]bool, len(l.Songs))
	oldByKey := make(map[string]cloud.Song, len(l.Songs))
	for _, s := range l.Songs {
		oldSet[s.Source+"\x00"+s.Key] = true
		oldByKey[songKeyString(s)] = s
	}
	newSet := make(map[string]bool, len(tracks))
	var full []cloud.OrderSong
	var newOverlap []cloud.OrderSong
	for _, t := range tracks {
		osong, ok := l.resolvedOrderSong(t, oldByKey)
		if !ok {
			continue
		}
		k := osong.Source + "\x00" + osong.Key
		if !newSet[k] {
			newSet[k] = true
			full = append(full, osong)
			if oldSet[k] {
				newOverlap = append(newOverlap, osong)
			}
		}
	}
	if len(newOverlap) < 2 {
		return nil, false
	}
	var oldOverlap []cloud.OrderSong
	for _, s := range l.Songs {
		k := s.Source + "\x00" + s.Key
		if newSet[k] {
			oldOverlap = append(oldOverlap, cloud.OrderSong{Source: s.Source, Key: s.Key})
		}
	}
	if len(oldOverlap) != len(newOverlap) || slices.Equal(oldOverlap, newOverlap) {
		return nil, false
	}
	return full, true
}
