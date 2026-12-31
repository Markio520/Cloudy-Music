package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// Two built-in lists live alongside the listener's playlists, whose IDs
// SQLite assigns from 1. A song can be in each list only once.
const (
	likedCollection  int64 = library.LikedCollection
	recentCollection int64 = library.RecentCollection
)

// Restore already runs inside its own transaction and needs the plain schema.
const librarySchema = library.Schema
const libraryPragmas = library.Pragmas
const libraryTables = library.Tables

type libraryCommand struct {
	scopePending bool
	scopeChoice  *libraryScope
	scopeLibrary string
	scopeOut     libraryScope
	device       privatecloud.Device
	ctx          context.Context
	kind         string
	restart      bool // merge with the whole cloud history again before syncing
	id           int64
	name         string
	tracks       []model.Track
	original     []model.Track
	rows         []int                 // a drag, as the row of original each place now holds; a removal of copies, the rows of original to take out
	gone         *[]library.RemovedRow // out: what a removal by row took out, kept to put one back
	drag         uint64                // UI sequence only; original remains the transaction precondition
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
	silent       bool
	autoPoll     bool
	held         bool // changes wait here (cloud full or unsyncable); only look for remote ones
	remoteNew    bool // the probe found remote changes
	retrying     bool // the last sync left something waiting here
	manifestHeld bool // out: the import manifests could not be exchanged
	backupDir    string
	noOpOut      bool
}

// libraryRows returns all lists at startup, or just the changed list on a
// write. The UI keeps the old slices until a transaction has committed.
func libraryRows(tx *sql.Tx, id int64) ([]model.Playlist, error) {
	return library.Rows(tx, id)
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
		if err := library.DismissConflictCopy(db, c.conflictID); err != nil {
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
		id, err = library.CreatePlaylist(tx, c.name)
		if err != nil {
			return nil, err
		}
	}
	switch c.kind {
	case "rename":
		err = library.RenamePlaylist(tx, id, c.name)
	case "delete":
		err = library.DeletePlaylist(tx, id)
	case "undo_remove":
		if c.gone == nil || len(*c.gone) != 1 || len(c.rows) != 1 {
			err = library.RestoreRemoved(tx, id, c.tracks[0], c.original)
			break
		}
		if err = playlistImportRelinkTx(tx, id, false); err == nil {
			err = library.RestorePlaylistRow(tx, id, c.original, c.rows[0], (*c.gone)[0])
		}
	case "reorder":
		if c.rows == nil {
			err = library.ReorderPlaylistSnapshot(tx, id, c.original, c.tracks)
			break
		}
		// The links move with their rows, so they have to be right first.
		if err = playlistImportRelinkTx(tx, id, false); err == nil {
			err = library.ReorderPlaylistRows(tx, id, c.original, c.rows)
		}
	case "relink":
		if len(c.tracks) == 1 {
			err = playlistImportFollowRelinkTx(tx, func() error {
				return library.RelinkTrack(tx, c.tracks[0], c.relinkTarget)
			})
			id = 0
		}
	case "undo_recent":
		id = recentCollection
		err = library.RestoreRecent(tx, c.tracks, historyLimit)
	case "merge_recent":
		err = library.MergeRecent(tx, c.tracks, historyLimit)
		id = recentCollection
	case "clear_recent":
		if c.original != nil {
			current, err := libraryRows(tx, recentCollection)
			if err != nil {
				return nil, err
			}
			if len(current) != 1 || !sameTrackSnapshot(current[0].Tracks, c.original) {
				return nil, errors.New("history changed")
			}
		}
		err = library.ClearRecent(tx)
		id = recentCollection
	case "like", "play", "remove", "add", "create":
		if c.kind == "remove" && c.rows != nil {
			// Only these rows: other copies of their songs stay.
			var gone []library.RemovedRow
			if err = playlistImportRelinkTx(tx, id, false); err == nil {
				gone, err = library.RemovePlaylistRows(tx, id, c.original, c.rows)
			}
			if c.gone != nil {
				*c.gone = gone
			}
			break
		}
		err = library.ApplyTrackMutation(tx, c.kind, id, c.tracks, historyLimit)
	default:
		return nil, errors.New("unknown library operation")
	}
	if err != nil {
		return nil, err
	}
	switch c.kind {
	case "remove", "undo_remove", "reorder", "add":
		// Row numbers in entries are reused: refresh the import links here.
		if err := playlistImportRelinkTx(tx, id, false); err != nil {
			return nil, err
		}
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
	return library.MergeRelinkTrack(existing, target)
}

// SQLite ignores foreign_keys changes inside a transaction. Pin one
// connection, configure it first, then commit all tables, indexes and
// built-in playlists together. Version migration owns a separate transaction.
func initializeLibrarySchema(db *sql.DB) error {
	return library.InitializeSchema(db)
}

// backupLibrary takes a consistent SQLite snapshot of dir/library.sqlite into
// dir/backups, validating integrity and pruning old backups.
func backupLibrary(dir string) (string, error) {
	return library.Backup(dir, &library.BackupOptions{
		Validate: func(tmp string) error {
			_, err := inspectLocalBackup(tmp)
			return err
		},
		Prune: func(d string) {
			pruneLocalBackups(d, 10)
		},
	})
}

// backupAutoLibrary writes a decoupled automatic-sync backup into
// dir/backups/autosync-<ts>.sqlite and prunes only autosync-*.sqlite files,
// never crowding out or deleting the listener's manual library-*.sqlite backups.
func backupAutoLibrary(dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	target := filepath.Join(dir, "backups")
	if err := os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	livePath := filepath.Join(dir, "library.sqlite")
	if _, err := os.Stat(livePath); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", livePath)
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		return "", err
	}
	if _, err := library.Version(db); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".autosnapshot-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	tmp := filepath.Join(stage, "autosync.sqlite")
	if _, err := db.Exec("VACUUM INTO ?", tmp); err != nil {
		return "", err
	}
	snapshot, err := sql.Open("sqlite", tmp)
	if err != nil {
		return "", err
	}
	dirty, err := library.HasTemporaryCovers(snapshot)
	closeErr := snapshot.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if dirty {
		return "", fmt.Errorf("曲库封面尚未完成清理，已取消自动备份")
	}
	if _, err := inspectLocalBackup(tmp); err != nil {
		return "", err
	}
	path := filepath.Join(target, "autosync-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	pruneAutoBackups(dir, 5)
	return path, nil
}

// removeStaleStages deletes the working copies that a backup or a restore left
// in dir when the program was ended halfway. None of them was ever in use.
func removeStaleStages(dir string, before time.Time) {
	for _, pattern := range []string{".snapshot-*", ".autosnapshot-*", ".restore-*"} {
		names, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, name := range names {
			if info, err := os.Lstat(name); err == nil && info.IsDir() && info.ModTime().Before(before) {
				_ = os.RemoveAll(name)
			}
		}
	}
}

func pruneAutoBackups(dir string, keep int) {
	if keep <= 0 {
		return
	}
	target := filepath.Join(dir, "backups")
	entries, err := os.ReadDir(target)
	if err != nil {
		return
	}
	var list []localBackupInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "autosync-") || !strings.HasSuffix(e.Name(), ".sqlite") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, localBackupInfo{
			Path:      filepath.Join(target, e.Name()),
			SizeBytes: info.Size(),
			CreatedAt: info.ModTime(),
		})
	}
	if len(list) <= keep {
		return
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].Path > list[j].Path
	})
	for _, item := range list[keep:] {
		_ = os.Remove(item.Path)
	}
}

type autoPollProbe struct {
	device       privatecloud.Device
	prepGen      int64
	r            *syncclient.Replica
	piAfter      int64
	allowLists   bool
	changesAfter int64
	ordersAfter  int64
}

// held skips the local changes that wait for space or cannot be synced, so
// polling still notices other devices without uploading the same things again.
func prepareAutoPollProbe(db *sql.DB, d privatecloud.Device, writeGen int64, held bool) *autoPollProbe {
	var raw []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw); err != nil {
		return nil
	}
	var r syncclient.Replica
	if json.Unmarshal(raw, &r) != nil {
		return nil
	}
	if r.Library != d.Library || r.Lists["likes"] == nil || r.Revision < 0 || r.State > syncclient.ScopedReplicaVersion {
		return nil
	}
	if r.Reconfirm || r.NeedsAudit() || r.ValidateListMap() != nil {
		return nil
	}
	if !held && (len(r.Pending) > 0 || len(r.PendingOrders) > 0 || len(r.Blocked) > 0) {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return nil
	}
	lists, err := libraryRows(tx, 0)
	_ = tx.Rollback()
	if err != nil {
		return nil
	}
	r.Capture(lists)
	r.HoldPaused()
	if !held && (len(r.Pending) > 0 || len(r.PendingOrders) > 0 || len(r.Blocked) > 0) {
		return nil
	}
	var piAfter int64
	allowLists := r.ScopeChoice().Allows(false)
	if allowLists {
		cur := readPlaylistImportCursor(db)
		ready := cur.init && cur.library == d.Library
		if ready {
			localPI, err := playlistImportExtraLocal(db, (*replica)(&r))
			ready = err == nil && playlistImportExtraHash(localPI) == cur.localHash
		}
		if !ready && !held {
			return nil
		}
		// A manifest still waiting to be uploaded goes with the next retry.
		allowLists = ready
		piAfter = cur.after
	}
	start := r.StartCursor()
	return &autoPollProbe{
		device:       d,
		prepGen:      writeGen,
		r:            &r,
		piAfter:      piAfter,
		allowLists:   allowLists,
		changesAfter: start.Changes,
		ordersAfter:  start.Orders,
	}
}

func executeAutoPollProbe(parent context.Context, probe *autoPollProbe) (needsFull bool, nextPIAfter int64, err error) {
	if err := parent.Err(); err != nil {
		return false, 0, err
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	r := probe.r
	d := probe.device
	if r.ScopeChoice() == syncclient.ScopeNeither {
		_, err := d.Exchange(ctx, privatecloud.Batch{After: r.Revision})
		return false, probe.piAfter, err
	}
	out, err := d.Exchange(ctx, privatecloud.Batch{After: probe.changesAfter})
	if err != nil {
		return false, 0, err
	}
	if out.After < r.Revision {
		return true, 0, nil
	}
	for i, op := range out.Changes {
		likes := op.List == "likes"
		if r.ScopeChoice().Allows(likes) && probe.changesAfter+int64(i)+1 > r.Cursor(likes).Changes {
			return true, 0, nil
		}
	}
	orderOut, supported, err := d.ExchangeOrder(ctx, privatecloud.OrderBatch{After: probe.ordersAfter})
	if err != nil {
		return false, 0, err
	}
	if supported {
		if orderOut.After < r.OrderRevision {
			return true, 0, nil
		}
		for _, rec := range orderOut.Records {
			likes := rec.List == "likes"
			if r.ScopeChoice().Allows(likes) && (r.Scope == nil || rec.Version > r.Cursor(likes).Orders) {
				return true, 0, nil
			}
		}
	}
	nextPIAfter = probe.piAfter
	if probe.allowLists {
		batch, exSupported, exErr := d.ExchangeExtras(ctx, privatecloud.ExtrasBatch{After: probe.piAfter})
		if errors.Is(exErr, privatecloud.ErrUnauthorized) {
			return false, 0, exErr
		}
		if exErr == nil && exSupported {
			if playlistImportExtraFromItems(batch.Items) != nil {
				return true, 0, nil
			}
			if batch.After > nextPIAfter {
				nextPIAfter = batch.After
			}
		}
	}
	return false, nextPIAfter, nil
}

// A single writer reads and commits in gesture order, never blocking a
// frame on SQLite. Sync network exchanges run off the writer loop so slow
// networks never stall local writes; the final merge preserves edits made
// while the network exchange was in flight.
func runLibrary(path string, commands <-chan libraryCommand, done chan<- struct{}, deliver func(libraryCommand, []model.Playlist, error)) {
	defer close(done)
	removeStaleStages(filepath.Dir(path), time.Now().Add(-24*time.Hour))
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
	type asyncProbeDone struct {
		cmd         libraryCommand
		probe       *autoPollProbe
		needsFull   bool
		nextPIAfter int64
		err         error
	}
	type asyncExtrasDone struct {
		cmd       libraryCommand
		plan      *syncPlan
		lists     []model.Playlist
		out       playlistImportSyncOutcome
		err       error // the sync committed, but some local changes stay here
		commitGen int64
	}
	type asyncAuditDone struct {
		cmd   libraryCommand
		audit *syncclient.Audit
		err   error
	}
	auditDoneCh := make(chan asyncAuditDone, 1)
	syncDoneCh := make(chan asyncSyncDone, 1)
	probeDoneCh := make(chan asyncProbeDone, 1)
	extrasDoneCh := make(chan asyncExtrasDone, 1)
	var syncInFlight bool
	var extrasInFlight bool
	var writeGen int64

	// Counting decodes the whole library: only after an edit that is synced,
	// and once for a run of them. Playing a song is not one.
	pending, recount := 0, true
	countPending := func() int {
		pending, recount = pendingSyncCount(db), false
		return pending
	}

	// Conflict copies only change on startup, sync commit, backup restore, or
	// explicit conflict copy restore/dismiss — never on track switches ("play").
	var cachedConflicts []conflictCopy
	refreshConflicts := func() []conflictCopy {
		if copies, cErr := listConflictCopies(db); cErr == nil {
			cachedConflicts = copies
		}
		return cachedConflicts
	}

	finishSync := func(res asyncSyncDone) {
		c := res.cmd
		var lists []model.Playlist
		err := res.err
		if err == nil && c.ctx != nil {
			err = c.ctx.Err()
		}
		var blocked *syncBlockedError
		committed := false
		if err == nil && res.plan != nil {
			lists, err = commitSyncPlan(db, res.plan, writeGen != res.plan.prepGen)
			committed = err == nil || errors.As(err, &blocked)
		}
		if committed {
			refreshConflicts()
		}
		// 导入清单的网络交换放到写入协程之外：写入协程只取快照和提交。
		// 交换期间本协程继续处理本地写库（喜欢、歌单等），不被慢网挡住；
		// 结果经 extrasDoneCh 回到本协程，在写入协程里提交后再交付。
		// 只是部分本地内容传不上去时，歌单已经提交，清单照常交换。
		if committed && res.plan != nil && !extrasInFlight {
			if snap, ok := playlistImportSyncSnapshotWithCursor(db, res.plan); ok {
				ctx := c.ctx
				if ctx == nil {
					ctx = context.Background()
				}
				extrasInFlight = true
				commitGen := writeGen
				go func() {
					out := playlistImportSyncNetworkWithCursor(ctx, res.plan, snap)
					extrasDoneCh <- asyncExtrasDone{cmd: c, plan: res.plan, lists: lists, out: out, err: err, commitGen: commitGen}
				}()
				return
			}
		}
		syncInFlight = false
		if committed && res.plan != nil && res.plan.r != nil {
			pending, recount = (*syncclient.Replica)(res.plan.r).PendingCountFromLists(lists), false
			c.pendingOut = pending
		} else {
			c.pendingOut = countPending()
		}
		c.noticeOut = playlistImportSyncNotice(db)
		c.conflictsOut = cachedConflicts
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
		if writeGen == res.commitGen && res.plan != nil && res.plan.r != nil && lists != nil {
			pending, recount = (*syncclient.Replica)(res.plan.r).PendingCountFromLists(lists), false
			c.pendingOut = pending
		} else {
			c.pendingOut = countPending()
		}
		c.noticeOut = playlistImportSyncNotice(db)
		c.conflictsOut = cachedConflicts
		err := res.err
		if res.out.authErr != nil {
			err = res.out.authErr
		}
		c.manifestHeld = res.out.attempted && !res.out.updateCursor
		deliver(c, lists, err)
	}

	startFullAsyncSync := func(c libraryCommand) {
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		if err := ctx.Err(); err != nil {
			syncInFlight = false
			c.pendingOut = countPending()
			c.conflictsOut = cachedConflicts
			deliver(c, nil, err)
			return
		}
		plan, err := prepareScopedSyncPlan(db, c.device, c.kind == "switch_library", writeGen, c.scopeChoice)
		if err != nil {
			syncInFlight = false
			c.pendingOut = countPending()
			c.conflictsOut = cachedConflicts
			deliver(c, nil, err)
			return
		}
		if plan.needAudit {
			// Rare one-time v1->v2 migration audit. It reads the whole history,
			// so only its short database steps run here.
			audit, aErr := syncclient.PrepareAudit(db, c.device)
			if aErr != nil || audit == nil {
				if aErr == nil {
					aErr = errors.New("本地同步记录刚有变化，请重新同步")
				}
				syncInFlight = false
				c.pendingOut = countPending()
				c.conflictsOut = cachedConflicts
				deliver(c, nil, aErr)
				return
			}
			syncInFlight = true
			go func() {
				auditDoneCh <- asyncAuditDone{cmd: c, audit: audit, err: audit.Replay(ctx, c.device)}
			}()
			return
		}
		syncInFlight = true
		go func() {
			replica := (*syncclient.Replica)(plan.r)
			start := replica.StartCursor()
			exErr := executeSyncPlan(ctx, plan)
			// A retry that neither sent nor received anything must not push
			// the useful backups out.
			idle := (replica.Held() || c.retrying) && replica.StartCursor() == start && !c.remoteNew
			if exErr == nil && !idle && c.silent && c.backupDir != "" {
				// Decoupled auto-sync backup only right before committing actual changes.
				_, _ = backupAutoLibrary(c.backupDir)
			}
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

	finishAudit := func(res asyncAuditDone) {
		c := res.cmd
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		err := res.err
		if err == nil {
			err = res.audit.Save(ctx, db)
		}
		if err != nil {
			syncInFlight = false
			c.pendingOut = countPending()
			c.conflictsOut = cachedConflicts
			deliver(c, nil, err)
			return
		}
		startFullAsyncSync(c)
	}

	finishProbe := func(res asyncProbeDone) {
		c := res.cmd
		err := res.err
		if err == nil && c.ctx != nil {
			err = c.ctx.Err()
		}
		if err != nil {
			syncInFlight = false
			c.pendingOut = countPending()
			c.noticeOut = playlistImportSyncNotice(db)
			c.conflictsOut = cachedConflicts
			deliver(c, nil, err)
			return
		}
		if res.needsFull || (res.probe != nil && writeGen != res.probe.prepGen) {
			c.remoteNew = res.needsFull
			startFullAsyncSync(c)
			return
		}
		if res.probe != nil && res.probe.allowLists && res.nextPIAfter > res.probe.piAfter {
			updatePlaylistImportCursorAfter(db, res.nextPIAfter)
		}
		syncInFlight = false
		c.noOpOut = true
		if !c.held {
			pending = 0
		}
		c.pendingOut = pending
		c.noticeOut = playlistImportSyncNotice(db)
		c.conflictsOut = cachedConflicts
		deliver(c, nil, nil)
	}

	startAsyncSync := func(c libraryCommand) {
		if syncInFlight {
			c.conflictsOut = cachedConflicts
			deliver(c, nil, errors.New("已有同步任务正在进行"))
			return
		}
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		if err := ctx.Err(); err != nil {
			c.pendingOut = countPending()
			c.conflictsOut = cachedConflicts
			deliver(c, nil, err)
			return
		}
		if c.restart {
			if err := restartReplica(db, c.device.Library); err != nil {
				c.pendingOut = countPending()
				c.conflictsOut = cachedConflicts
				deliver(c, nil, err)
				return
			}
		}
		if c.autoPoll && c.kind == "sync" && c.scopeChoice == nil {
			if probe := prepareAutoPollProbe(db, c.device, writeGen, c.held); probe != nil {
				syncInFlight = true
				go func() {
					needsFull, nextAfter, pErr := executeAutoPollProbe(ctx, probe)
					probeDoneCh <- asyncProbeDone{cmd: c, probe: probe, needsFull: needsFull, nextPIAfter: nextAfter, err: pErr}
				}()
				timer := time.NewTimer(200 * time.Millisecond)
				select {
				case res := <-probeDoneCh:
					timer.Stop()
					finishProbe(res)
				case <-timer.C:
				}
				return
			}
		}
		startFullAsyncSync(c)
	}

	cmdCh := commands
	for cmdCh != nil || syncInFlight || extrasInFlight {
		select {
		case res := <-probeDoneCh:
			finishProbe(res)
		case res := <-auditDoneCh:
			finishAudit(res)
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
			if err != nil && c.kind == "reorder" {
				// Return the committed order with the error, before processing
				// the next command. A failed write never starts an auto-sync.
				if tx, readErr := db.Begin(); readErr == nil {
					lists, _ = libraryRows(tx, c.id)
					tx.Rollback()
				}
			}
			if err == nil && c.kind != "load" && c.kind != "reload_all" && c.kind != "play" {
				writeGen++
			}
			switch c.kind {
			case "play", "undo_recent", "merge_recent", "clear_recent":
			default:
				recount = true
			}
			if recount && len(cmdCh) == 0 {
				countPending()
			}
			c.pendingOut = pending
			switch c.kind {
			case "load", "reload_all", "restore_backup", "restore_conflict", "dismiss_conflict":
				refreshConflicts()
			}
			c.conflictsOut = cachedConflicts
			deliver(c, lists, err)
			if c.kind == "load" && err != nil {
				return
			}
		}
	}
}

// libraryAllRows 在写入协程里读一份当前全部歌单（只读事务，读不出就报错）。
func libraryAllRows(db *sql.DB) ([]model.Playlist, error) {
	return library.AllRows(db)
}
