package app

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// Version 1 checked for a create but still counted earlier orphan adds.
const replicaStateVersion = syncclient.ReplicaStateVersion

// The revision, playlist mapping and unacknowledged operations share the
// library transaction. A failed upload can be retried with the same IDs.
type replica syncclient.Replica
type blockedChange = syncclient.BlockedChange
type sharedList = syncclient.SharedList
type syncBlockedError = syncclient.SyncBlockedError

func appSyncStoreHooks() syncclient.StoreHooks {
	return syncclient.StoreHooks{
		ReadPlaylists:      func(tx *sql.Tx) ([]model.Playlist, error) { return libraryRows(tx, 0) },
		TrackKey:           historyKey,
		CleanTrack:         persistentTrack,
		IsImportedPlaylist: playlistImportIsImported,
		MergeImportedOrder: playlistImportSyncOrder,
		RelinkImportedSeq:  func(tx *sql.Tx, id int64) error { return playlistImportRelinkTx(tx, id, true) },
	}
}

func shareSong(t model.Track) cloud.Song             { return syncclient.ShareSong(t) }
func sameSharedSong(a, b cloud.Song) bool            { return syncclient.SameSharedSong(a, b) }
func songIndex(songs []cloud.Song, s cloud.Song) int { return syncclient.SongIndex(songs, s) }
func songKeyString(s cloud.Song) string              { return syncclient.SongKeyString(s) }
func oldNumericKey(title string) string              { return syncclient.OldNumericKey(title) }

func (r *replica) apply(c cloud.Change)            { (*syncclient.Replica)(r).Apply(c) }
func (r *replica) block(c cloud.Change, err error) { (*syncclient.Replica)(r).Block(c, err) }
func (r *replica) queue(kind, id, name string, s cloud.Song) bool {
	return (*syncclient.Replica)(r).Queue(kind, id, name, s)
}
func (r *replica) hasPendingCreate(list string) bool {
	return (*syncclient.Replica)(r).HasPendingCreate(list)
}
func (r *replica) markBlockLocal(kind, list string, local int64) {
	(*syncclient.Replica)(r).MarkBlockLocal(kind, list, local)
}
func (r *replica) quarantinePending() int         { return (*syncclient.Replica)(r).QuarantinePending() }
func (r *replica) capture(lists []model.Playlist) { (*syncclient.Replica)(r).Capture(lists) }

func saveReplica(tx *sql.Tx, r *replica) error { return (*syncclient.Replica)(r).Save(tx) }
func saveReplicaSlot(tx *sql.Tx, r *replica, slot int) error {
	return (*syncclient.Replica)(r).SaveSlot(tx, slot)
}
func validateReplicaListMap(r *replica) error { return (*syncclient.Replica)(r).ValidateListMap() }

func auditReplicaState(db *sql.DB, d cloud.Device) error {
	return auditReplicaCtx(context.Background(), db, d)
}

func auditReplicaCtx(parent context.Context, db *sql.DB, d cloud.Device) error {
	return syncclient.AuditReplica(parent, db, d)
}

func prepareReplica(db *sql.DB, library string) (*replica, []model.Playlist, error) {
	return prepareScopedReplica(db, library, nil, false)
}

func prepareScopedReplica(db *sql.DB, library string, choice *libraryScope, switching bool) (*replica, []model.Playlist, error) {
	var sc *syncclient.LibraryScope
	if choice != nil {
		v := syncclient.LibraryScope(*choice)
		sc = &v
	}
	r, lists, err := syncclient.PrepareReplica(db, library, sc, switching, appSyncStoreHooks())
	return (*replica)(r), lists, err
}

// restartReplica also reads the import manifests anew: the server may have
// lost the ones this device uploaded.
func restartReplica(db *sql.DB, library string) error {
	if err := syncclient.RestartReplica(db, library, appSyncStoreHooks()); err != nil {
		return err
	}
	_, err := db.Exec(`DELETE FROM playlist_import_sync_state WHERE k=?`, playlistImportCursorInitKey)
	return err
}

// syncPlan holds the state shared across the 3 phases of a library sync:
// Phase 1 (local prepare in SQLite), Phase 2 (network exchange off the writer),
// and Phase 3 (atomic merge & commit in SQLite preserving concurrent local edits).
type syncPlan struct {
	parent           context.Context
	orderUnavailable bool
	switchLib        bool
	device           cloud.Device
	r                *replica
	prepLists        []model.Playlist
	conflictedLocal  map[string]bool
	needAudit        bool
	prepGen          int64
}

func toSyncClientPlan(p *syncPlan) *syncclient.Plan {
	if p == nil {
		return nil
	}
	return &syncclient.Plan{
		Parent:           p.parent,
		OrderUnavailable: p.orderUnavailable,
		SwitchLib:        p.switchLib,
		Device:           p.device,
		Replica:          (*syncclient.Replica)(p.r),
		PrepLists:        p.prepLists,
		ConflictedLocal:  p.conflictedLocal,
		NeedAudit:        p.needAudit,
		PrepGen:          p.prepGen,
	}
}

func fromSyncClientPlan(p *syncclient.Plan) *syncPlan {
	if p == nil {
		return nil
	}
	return &syncPlan{
		parent:           p.Parent,
		orderUnavailable: p.OrderUnavailable,
		switchLib:        p.SwitchLib,
		device:           p.Device,
		r:                (*replica)(p.Replica),
		prepLists:        p.PrepLists,
		conflictedLocal:  p.ConflictedLocal,
		needAudit:        p.NeedAudit,
		prepGen:          p.PrepGen,
	}
}

func prepareSyncPlan(db *sql.DB, d cloud.Device, switchLib bool, prepGen int64) (*syncPlan, error) {
	return prepareScopedSyncPlan(db, d, switchLib, prepGen, nil)
}

func prepareScopedSyncPlan(db *sql.DB, d cloud.Device, switchLib bool, prepGen int64, choice *libraryScope) (*syncPlan, error) {
	var sc *syncclient.LibraryScope
	if choice != nil {
		v := syncclient.LibraryScope(*choice)
		sc = &v
	}
	p, err := syncclient.PreparePlan(db, d, switchLib, prepGen, sc, appSyncStoreHooks())
	if err != nil {
		return nil, err
	}
	return fromSyncClientPlan(p), nil
}

func collectConflictedLists(r *replica) map[string]bool {
	return (*syncclient.Replica)(r).CollectConflictedLists()
}

func executeSyncPlan(parent context.Context, plan *syncPlan) error {
	cp := toSyncClientPlan(plan)
	err := syncclient.ExecutePlan(parent, cp)
	if plan != nil && cp != nil {
		plan.parent = cp.Parent
		plan.orderUnavailable = cp.OrderUnavailable
	}
	return err
}

func commitSyncPlan(db *sql.DB, plan *syncPlan, concurrentEdits bool) ([]model.Playlist, error) {
	return syncclient.CommitPlan(db, toSyncClientPlan(plan), concurrentEdits, appSyncStoreHooks())
}

func preserveConcurrentTrackEdits(merged []model.Track, prep, cur *model.Playlist, reverseOrder bool) []model.Track {
	return syncclient.PreserveConcurrentTrackEdits(merged, prep, cur, reverseOrder, historyKey)
}

// syncLibrary runs only on the serialized library worker. Network operations
// hold no SQLite transaction. The final merge and cursor advance are atomic.
func syncLibrary(db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	return syncLibraryCtx(context.Background(), db, d)
}

func syncLibraryCtx(parent context.Context, db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	lists, cp, err := syncclient.SyncLibrary(parent, db, d, appSyncStoreHooks())
	var blocked *syncBlockedError
	if err != nil && !errors.As(err, &blocked) {
		return lists, err
	}
	lists, authErr := syncPlaylistImportExtras(parent, db, fromSyncClientPlan(cp), lists)
	if authErr != nil {
		return lists, authErr
	}
	return lists, err
}

// switchLibraryCtx switches the local library binding to a new remote library d.
// It verifies connectivity and authorization against d before uploading anything,
// and never clears or alters the active cloud_state row until the final atomic commit.
func switchLibraryCtx(parent context.Context, db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	lists, cp, err := syncclient.SwitchLibrary(parent, db, d, appSyncStoreHooks())
	var blocked *syncBlockedError
	if err != nil && !errors.As(err, &blocked) {
		return lists, err
	}
	lists, authErr := syncPlaylistImportExtras(parent, db, fromSyncClientPlan(cp), lists)
	if authErr != nil {
		return lists, authErr
	}
	return lists, err
}
