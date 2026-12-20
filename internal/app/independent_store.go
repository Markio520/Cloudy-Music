package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"slices"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Two built-in lists live alongside the listener's playlists, whose IDs
// SQLite assigns from 1. A song can be in each list only once.
const (
	likedCollection  int64 = -1
	recentCollection int64 = -2
)

// Restore already runs inside its own transaction and needs the plain schema.
const librarySchema = libraryPragmas + libraryTables
const libraryPragmas = `
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=1500;`
const libraryTables = `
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

type libraryCommand struct {
	scopePending bool
	scopeChoice  *libraryScope
	scopeLibrary string
	scopeOut     libraryScope
	device       privatecloud.Device
	ctx          context.Context
	kind         string
	id           int64
	name         string
	tracks       []model.Track
	conflictID   string
	cloudGen     int
	relinkTarget model.Track
	restoreDir   string
	restorePath  string
	restoreSHA   string
	pendingOut   int
	conflictsOut []conflictCopy
	noticeOut    string
	importCmd    *playlistImportCommand
}

// libraryRows returns all lists at startup, or just the changed list on a
// write. The UI keeps the old slices until a transaction has committed.
func libraryRows(tx *sql.Tx, id int64) ([]model.Playlist, error) {
	query := "SELECT p.id,p.name,e.track FROM playlists p LEFT JOIN entries e ON p.id=e.playlist"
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
		var name string
		var data []byte
		if err := rows.Scan(&listID, &name, &data); err != nil {
			return nil, err
		}
		if len(lists) == 0 || lists[len(lists)-1].ID != listID {
			lists = append(lists, model.Playlist{ID: listID, Name: name})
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

// transactLibrary applies one gesture, including all songs of a new list,
// atomically. Toggles read the database so two fast presses cancel out even
// when the main thread hasn't yet seen the first update.
func transactLibrary(db *sql.DB, c libraryCommand) ([]model.Playlist, error) {
	if c.kind == "sync" {
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		return syncLibraryCtx(ctx, db, c.device)
	}
	if c.kind == "switch_library" {
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		return switchLibraryCtx(ctx, db, c.device)
	}
	if c.kind == "restore_backup" {
		if _, err := restoreLocalBackupOnDB(db, c.restoreDir, c.restorePath, c.restoreSHA); err != nil {
			return nil, err
		}
		tx, err := db.Begin()
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		return libraryRows(tx, 0)
	}
	if c.kind == "restore_conflict" {
		return restoreConflictCopyTx(db, c.conflictID)
	}
	if c.kind == "dismiss_conflict" {
		if _, err := db.Exec("DELETE FROM conflict_copies WHERE id=?", c.conflictID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id := c.id
	if c.kind == "load" {
		return libraryRows(tx, 0)
	}
	if c.kind == "reload_all" {
		return libraryRows(tx, 0)
	}
	if c.kind == "playlist_import" {
		lists, err := transactPlaylistImport(tx, c.importCmd)
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return lists, nil
	}
	if c.kind == "create" {
		r, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", c.name)
		if err != nil {
			return nil, err
		}
		id, err = r.LastInsertId()
		if err != nil {
			return nil, err
		}
	}
	switch c.kind {
	case "rename":
		_, err = tx.Exec("UPDATE playlists SET name=? WHERE id=? AND id>0", c.name, id)
	case "delete":
		_, err = tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", id)
	case "reorder":
		if _, err = tx.Exec("DELETE FROM entries WHERE playlist=?", id); err != nil {
			return nil, err
		}
		imported := 0
		if yes, ierr := playlistImportIsImported(tx, id); ierr != nil {
			return nil, ierr
		} else if yes {
			imported = 1
		}
		hasImported, herr := tableHasColumn(tx, "entries", "imported")
		if herr != nil {
			return nil, herr
		}
		order := slices.Clone(c.tracks)
		if id < 0 {
			slices.Reverse(order)
		}
		for i := range order {
			t := order[i]
			b, err := json.Marshal(persistentTrack(t))
			if err != nil {
				return nil, err
			}
			if hasImported {
				_, err = tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", id, historyKey(&t), b, imported)
			} else {
				_, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, historyKey(&t), b)
			}
			if err != nil {
				return nil, err
			}
		}
	case "relink":
		if len(c.tracks) == 1 {
			oldTrack := c.tracks[0]
			newTrack := persistentTrack(c.relinkTarget)
			rows, qErr := tx.Query("SELECT seq,playlist,track FROM entries")
			if qErr != nil {
				return nil, qErr
			}
			type rowEdit struct {
				seq      int64
				playlist int64
				cur      model.Track
			}
			var edits []rowEdit
			for rows.Next() {
				var seq, pid int64
				var raw []byte
				if sErr := rows.Scan(&seq, &pid, &raw); sErr != nil {
					rows.Close()
					return nil, sErr
				}
				var cur model.Track
				if json.Unmarshal(raw, &cur) == nil && cur.SameRecording(&oldTrack) {
					edits = append(edits, rowEdit{seq: seq, playlist: pid, cur: cur})
				}
			}
			if rErr := rows.Err(); rErr != nil {
				rows.Close()
				return nil, rErr
			}
			rows.Close()
			newKey := historyKey(&newTrack)
			for _, ed := range edits {
				merged := mergeRelinkTrack(ed.cur, newTrack)
				var dupSeq int64
				var dupRaw []byte
				dupErr := tx.QueryRow("SELECT seq,track FROM entries WHERE playlist=? AND track_key=? AND seq<>?", ed.playlist, newKey, ed.seq).Scan(&dupSeq, &dupRaw)
				if dupErr == nil {
					var dupTrack model.Track
					if json.Unmarshal(dupRaw, &dupTrack) == nil {
						preserved := mergeRelinkTrack(ed.cur, dupTrack)
						if pb, mErr := json.Marshal(preserved); mErr == nil {
							if _, err = tx.Exec("UPDATE entries SET track=? WHERE seq=?", pb, dupSeq); err != nil {
								return nil, err
							}
						}
					}
					_, err = tx.Exec("DELETE FROM entries WHERE seq=?", ed.seq)
				} else if errors.Is(dupErr, sql.ErrNoRows) {
					b, mErr := json.Marshal(merged)
					if mErr != nil {
						return nil, mErr
					}
					_, err = tx.Exec("UPDATE entries SET track_key=?, track=? WHERE seq=?", newKey, b, ed.seq)
				} else {
					return nil, dupErr
				}
				if err != nil {
					return nil, err
				}
			}
			id = 0
		}
	case "merge_recent":
		// Insert remote history entries into recentCollection without losing local metadata.
		for i := len(c.tracks) - 1; i >= 0; i-- {
			t := c.tracks[i]
			exists, eErr := libraryIdentityExists(tx, recentCollection, &t)
			if eErr != nil {
				return nil, eErr
			}
			if exists {
				continue
			}
			b, mErr := json.Marshal(persistentTrack(t))
			if mErr != nil {
				return nil, mErr
			}
			if _, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", recentCollection, historyKey(&t), b); err != nil {
				return nil, err
			}
		}
		_, err = tx.Exec("DELETE FROM entries WHERE seq IN (SELECT seq FROM entries WHERE playlist=? ORDER BY seq DESC LIMIT -1 OFFSET ?)", recentCollection, historyLimit)
		id = recentCollection
	case "clear_recent":
		_, err = tx.Exec("DELETE FROM entries WHERE playlist=?", recentCollection)
		id = recentCollection
	case "like", "play", "remove", "add", "create":
		for i := range c.tracks {
			t := c.tracks[i]
			key := historyKey(&t)
			if c.kind == "like" || c.kind == "remove" || c.kind == "play" {
				n, err := deleteLibraryIdentities(tx, id, &t)
				if err != nil {
					return nil, err
				}
				if c.kind == "remove" || c.kind == "like" && n > 0 {
					continue
				}
			}
			if c.kind == "add" || c.kind == "create" || c.kind == "like" {
				exists, err := libraryIdentityExists(tx, id, &t)
				if err != nil {
					return nil, err
				}
				if exists {
					continue
				}
			}
			b, err := json.Marshal(persistentTrack(t))
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, key, b); err != nil {
				return nil, err
			}
		}
		if c.kind == "play" {
			_, err = tx.Exec("DELETE FROM entries WHERE seq IN (SELECT seq FROM entries WHERE playlist=? ORDER BY seq DESC LIMIT -1 OFFSET ?)", id, historyLimit)
		}
	default:
		return nil, errors.New("unknown library operation")
	}
	if err != nil {
		return nil, err
	}
	// Starting music is the common write. Send just the new track back
	// instead of decoding hundreds of songs and their lyrics on each play.
	if c.kind == "play" {
		return nil, tx.Commit()
	}
	lists, err := libraryRows(tx, id)
	if err != nil {
		return nil, err
	}
	if len(lists) == 0 && c.kind != "delete" {
		return nil, sql.ErrNoRows
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return lists, nil
}

// mergeRelinkTrack keeps per-row user overrides (custom lyrics, local path,
// and valid pinned source) when relinking an entry to a new target recording.
func mergeRelinkTrack(existing, target model.Track) model.Track {
	merged := persistentTrack(target)
	if merged.CustomLyrics == "" && existing.CustomLyrics != "" {
		merged.CustomLyrics = existing.CustomLyrics
	}
	if merged.LocalPath == "" && existing.LocalPath != "" {
		merged.LocalPath = existing.LocalPath
	}
	if existing.PinnedSource != "" && merged.PinnedSource == "" {
		if merged.SourceID == existing.PinnedSource {
			merged.PinnedSource = existing.PinnedSource
		} else {
			for _, cand := range merged.Candidates {
				if cand.SourceID == existing.PinnedSource {
					merged.PinnedSource = existing.PinnedSource
					break
				}
			}
		}
	}
	return merged
}

// SQLite ignores foreign_keys changes inside a transaction. Pin one
// connection, configure it first, then commit all tables, indexes and
// built-in playlists together. Version migration owns a separate transaction.
func initializeLibrarySchema(db *sql.DB) error {
	if _, err := libraryVersion(db); err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, libraryPragmas); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(libraryTables); err != nil {
		return err
	}
	return tx.Commit()
}

// A single writer reads and commits in gesture order, never blocking a
// frame on SQLite. Sync network exchanges run off the writer loop so slow
// networks never stall local writes; the final merge preserves edits made
// while the network exchange was in flight.
func runLibrary(path string, commands <-chan libraryCommand, done chan<- struct{}, deliver func(libraryCommand, []model.Playlist, error)) {
	defer close(done)
	db, err := sql.Open("sqlite", path)
	if err == nil {
		defer db.Close()
		db.SetMaxOpenConns(1)
		if err = initializeLibrarySchema(db); err == nil {
			_, err = migrateLibrary(db, path)
		}
	}
	if err != nil {
		deliver(libraryCommand{kind: "load"}, nil, err)
		return
	}

	send := deliver
	deliver = func(c libraryCommand, lists []model.Playlist, err error) {
		switch c.kind {
		case "load", "restore_backup", "switch_library", "sync", "reload_all":
			c.scopeLibrary, c.scopeOut, c.scopePending = readScopeState(db)
		}
		send(c, lists, err)
	}
	type asyncSyncDone struct {
		cmd  libraryCommand
		plan *syncPlan
		err  error
	}
	type asyncExtrasDone struct {
		cmd   libraryCommand
		plan  *syncPlan
		lists []model.Playlist
		out   playlistImportSyncOutcome
	}
	syncDoneCh := make(chan asyncSyncDone, 1)
	extrasDoneCh := make(chan asyncExtrasDone, 1)
	var syncInFlight bool
	var extrasInFlight bool
	var writeGen int64

	finishSync := func(res asyncSyncDone) {
		c := res.cmd
		var lists []model.Playlist
		err := res.err
		if err == nil && c.ctx != nil {
			err = c.ctx.Err()
		}
		if err == nil && res.plan != nil {
			lists, err = commitSyncPlan(db, res.plan, writeGen != res.plan.prepGen)
		}
		// 导入清单的网络交换放到写入协程之外：写入协程只取快照和提交。
		// 交换期间本协程继续处理本地写库（喜欢、歌单等），不被慢网挡住；
		// 结果经 extrasDoneCh 回到本协程，在写入协程里提交后再交付。
		if err == nil && res.plan != nil && !extrasInFlight {
			if local, ok := playlistImportSyncSnapshot(db, res.plan); ok {
				ctx := c.ctx
				if ctx == nil {
					ctx = context.Background()
				}
				extrasInFlight = true
				go func() {
					out := playlistImportSyncNetwork(ctx, res.plan, local)
					extrasDoneCh <- asyncExtrasDone{cmd: c, plan: res.plan, lists: lists, out: out}
				}()
				return
			}
		}
		syncInFlight = false
		c.pendingOut = pendingSyncCount(db)
		c.noticeOut = playlistImportSyncNotice(db)
		if copies, cErr := listConflictCopies(db); cErr == nil {
			c.conflictsOut = copies
		}
		deliver(c, lists, err)
	}

	finishExtras := func(res asyncExtrasDone) {
		extrasInFlight = false
		syncInFlight = false
		lists := res.lists
		// The core transaction has committed. Discard a late optional
		// manifest, but still deliver the committed lists and any denial.
		if (res.cmd.ctx == nil || res.cmd.ctx.Err() == nil) && res.plan != nil && res.plan.r != nil {
			lists, _ = playlistImportSyncCommit(db, res.plan, res.out, lists)
		}
		// 等网络这段时间里可能有本地写库：交付前重新读当前列表，不能拿
		// commit 时的旧快照覆盖用户后来的操作。
		if fresh, ferr := libraryAllRows(db); ferr == nil && fresh != nil {
			lists = fresh
		}
		c := res.cmd
		c.pendingOut = pendingSyncCount(db)
		c.noticeOut = playlistImportSyncNotice(db)
		if copies, cErr := listConflictCopies(db); cErr == nil {
			c.conflictsOut = copies
		}
		deliver(c, lists, res.out.authErr)
	}

	startAsyncSync := func(c libraryCommand) {
		if syncInFlight {
			deliver(c, nil, errors.New("已有同步任务正在进行"))
			return
		}
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		if err := ctx.Err(); err != nil {
			c.pendingOut = pendingSyncCount(db)
			deliver(c, nil, err)
			return
		}
		plan, err := prepareScopedSyncPlan(db, c.device, c.kind == "switch_library", writeGen, c.scopeChoice)
		if err != nil {
			c.pendingOut = pendingSyncCount(db)
			deliver(c, nil, err)
			return
		}
		if plan.needAudit {
			// Rare one-time v1->v2 migration audit: run synchronously before exchange.
			if aErr := auditReplicaCtx(ctx, db, c.device); aErr != nil {
				c.pendingOut = pendingSyncCount(db)
				deliver(c, nil, aErr)
				return
			}
			plan, err = prepareScopedSyncPlan(db, c.device, false, writeGen, c.scopeChoice)
			if err != nil {
				c.pendingOut = pendingSyncCount(db)
				deliver(c, nil, err)
				return
			}
		}
		syncInFlight = true
		go func() {
			exErr := executeSyncPlan(ctx, plan)
			syncDoneCh <- asyncSyncDone{cmd: c, plan: plan, err: exErr}
		}()
		// Allow fast local exchanges (even under heavy CPU contention) to preserve
		// strict gesture order while ensuring slow or stalled networks never block
		// subsequent local writes.
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case res := <-syncDoneCh:
			timer.Stop()
			finishSync(res)
		case <-timer.C:
		}
	}

	cmdCh := commands
	for cmdCh != nil || syncInFlight || extrasInFlight {
		select {
		case res := <-syncDoneCh:
			finishSync(res)
		case res := <-extrasDoneCh:
			finishExtras(res)
		case c, ok := <-cmdCh:
			if !ok {
				cmdCh = nil
				continue
			}
			if c.kind == "sync" || c.kind == "switch_library" {
				startAsyncSync(c)
				continue
			}
			lists, err := transactLibrary(db, c)
			if err == nil && c.kind != "load" && c.kind != "reload_all" && c.kind != "play" {
				writeGen++
			}
			c.pendingOut = pendingSyncCount(db)
			if copies, cErr := listConflictCopies(db); cErr == nil {
				c.conflictsOut = copies
			}
			deliver(c, lists, err)
			if c.kind == "load" && err != nil {
				return
			}
		}
	}
}

// libraryAllRows 在写入协程里读一份当前全部歌单（只读事务，读不出就报错）。
func libraryAllRows(db *sql.DB) ([]model.Playlist, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return libraryRows(tx, 0)
}
