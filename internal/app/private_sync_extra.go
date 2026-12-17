package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
	return len(r.Pending) + len(r.PendingOrders)
}

type localBackupInfo struct {
	Path      string
	Library   string
	Version   int
	Likes     int
	Playlists int
	Tracks    int
	SizeBytes int64
	CreatedAt time.Time
}

func inspectLocalBackup(path string) (localBackupInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return localBackupInfo{}, err
	}
	if st.Size() == 0 {
		return localBackupInfo{}, errors.New("备份文件为空")
	}
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return localBackupInfo{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || !strings.EqualFold(integrity, "ok") {
		return localBackupInfo{}, errors.New("备份文件完整性校验失败")
	}
	ver, err := libraryVersion(db)
	if err != nil {
		return localBackupInfo{}, err
	}
	var likes, playlists, tracks int
	_ = db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", likedCollection).Scan(&likes)
	_ = db.QueryRow("SELECT COUNT(*) FROM playlists WHERE id>0").Scan(&playlists)
	_ = db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist>0 OR playlist=?", likedCollection).Scan(&tracks)
	var libID string
	var raw []byte
	if db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw) == nil {
		var r replica
		if json.Unmarshal(raw, &r) == nil {
			libID = r.Library
		}
	}
	return localBackupInfo{
		Path:      path,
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
// When confirm is true, it takes a fresh backup of the current live library first.
func restoreLocalBackup(dir, backupPath string, confirm bool) (localBackupInfo, error) {
	info, err := inspectLocalBackup(backupPath)
	if err != nil {
		return localBackupInfo{}, err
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
	if _, err := inspectLocalBackup(tmp); err != nil {
		return info, err
	}
	_ = os.Remove(livePath + "-wal")
	_ = os.Remove(livePath + "-shm")
	if err := os.Rename(tmp, livePath); err != nil {
		return info, err
	}
	return info, nil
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
	out, ok, err := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: after, Items: items})
	if err != nil || !ok {
		return extrasSyncResult{After: after, Supported: ok}, err
	}
	res := extrasSyncResult{After: out.After, Supported: true}
	for _, it := range out.Items {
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

func orderListDiffers(l *sharedList, tracks []model.Track) ([]cloud.OrderSong, bool) {
	if l == nil || len(tracks) < 2 || len(l.Songs) < 2 {
		return nil, false
	}
	oldSet := make(map[string]bool, len(l.Songs))
	for _, s := range l.Songs {
		oldSet[s.Source+"\x00"+s.Key] = true
	}
	newSet := make(map[string]bool, len(tracks))
	var full []cloud.OrderSong
	var newOverlap []cloud.OrderSong
	for _, t := range tracks {
		osong, ok := trackOrderSong(t)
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
