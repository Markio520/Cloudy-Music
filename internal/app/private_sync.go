package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Version 1 checked for a create but still counted earlier orphan adds.
const replicaStateVersion = 2

// The revision, playlist mapping and unacknowledged operations share the
// library transaction. A failed upload can be retried with the same IDs.
type replica struct {
	Reconfirm     bool        `json:",omitempty"`
	NeedsAudit    bool        `json:",omitempty"`
	Scope         *scopeState `json:",omitempty"`
	Library       string
	Revision      int64
	OrderRevision int64 `json:",omitempty"`
	Lists         map[string]*sharedList
	Pending       []cloud.Change
	PendingOrders []cloud.OrderUpdate `json:",omitempty"`
	// Blocked holds local records that cannot enter the sync protocol. They
	// stay in the local library; they are never sent and never block the
	// rest of the queue.
	Blocked []blockedChange `json:",omitempty"`
	// State separates snapshots that know about confirmed creates from the
	// one-time audited state left by older versions.
	State int `json:"state,omitempty"`
}
type blockedChange struct {
	Kind   string
	List   string
	Local  int64 `json:",omitempty"`
	Source string
	Key    string
	Title  string
	Reason string
}
type sharedList struct {
	Local   int64
	Name    string
	Songs   []cloud.Song
	Deleted bool
	// Confirmed is true only after a create for this list was seen from the
	// server (or the server snapshot itself). A plain local mapping is not
	// proof that the playlist exists on the server.
	Confirmed bool `json:"confirmed,omitempty"`
	// Only this replica knows which numeric row originally used an old
	// device-file key. Never upload this association or share it across lists.
	LegacyKeys map[string]string `json:",omitempty"`
}

func shareSong(t model.Track) cloud.Song {
	s := cloud.Song{Source: t.SourceID, Key: t.SourceKey, Title: t.Name, Album: t.Album.Name, Artist: t.ArtistNames(), Duration: t.Duration}
	if t.LocalPath != "" {
		// Device-local files retain an opaque key, never a path or file URL.
		s.Source = "device-file"
		s.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(t.LocalPath+"\x00"+t.Name)))
	} else if s.Source == "" || s.Key == "" {
		// Old numeric identities are stable inside the old library: keep
		// them apart instead of hashing the title into one device-file key.
		if t.ID != 0 || t.ProgramID != 0 {
			s.Source = "legacy-id"
			s.Key = t.IdentityKey()
		}
	}
	return s
}
func sameSharedSong(a, b cloud.Song) bool { return a.Source == b.Source && a.Key == b.Key }
func songIndex(songs []cloud.Song, s cloud.Song) int {
	return slices.IndexFunc(songs, func(x cloud.Song) bool { return sameSharedSong(x, s) })
}

func songKeyString(s cloud.Song) string {
	return model.SourceKey{SourceID: s.Source, Key: s.Key}.String()
}

// trackSongKeys lists every identity a local track is known by for sync
// comparison: its primary (or synthetic device-file) song key plus the
// candidate identities the aggregator already confirmed as the same recording.
func (l *sharedList) trackSongKeys(t model.Track) []string {
	s := shareSong(t)
	out := []string{songKeyString(s)}
	if key := l.LegacyKeys[t.IdentityKey()]; s.Source == "legacy-id" && key != "" {
		out = append(out, songKeyString(cloud.Song{Source: "device-file", Key: key}))
	}
	out = append(out, t.IdentityKeys()...)
	return out
}

func oldNumericKey(title string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("\x00"+title)))
}

// Match only against the pre-exchange snapshot, including pending adds.
// A newly downloaded song with the same title is not evidence of ownership.
// Keep a binding even if its local row is gone: that is an actual removal.
func (l *sharedList) bindNumericRows(tracks []model.Track, remote map[string]bool) map[string]string {
	old := make(map[string]cloud.Song)
	for _, s := range l.Songs {
		if s.Source == "device-file" && s.Key == oldNumericKey(s.Title) {
			old[s.Key] = s
		}
	}
	for id, key := range l.LegacyKeys {
		if _, ok := old[key]; !ok {
			delete(l.LegacyKeys, id)
		} else {
			delete(old, key)
		}
	}
	if len(old) == 0 {
		return nil
	}
	// A receiving device already has the opaque source key on its row.
	for _, t := range tracks {
		if t.SourceID == "device-file" {
			delete(old, t.SourceKey)
		}
	}
	candidates := make(map[string][]cloud.Song)
	for _, t := range tracks {
		if _, hasSource := t.Key(); hasSource || t.LocalPath != "" || (t.ID == 0 && t.ProgramID == 0) {
			continue
		}
		key := oldNumericKey(t.Name)
		if _, ok := old[key]; !ok {
			continue
		}
		s := shareSong(t)
		if l.LegacyKeys[s.Key] == "" && !remote[songKeyString(s)] {
			candidates[key] = append(candidates[key], s)
		}
	}
	var ambiguous map[string]string
	for key, group := range candidates {
		var matches []string
		for _, s := range group {
			id := s.Key
			s.Source, s.Key = "device-file", key
			if s == old[key] {
				matches = append(matches, id)
			}
		}
		if len(matches) == 1 {
			if l.LegacyKeys == nil {
				l.LegacyKeys = make(map[string]string)
			}
			l.LegacyKeys[matches[0]] = key
			continue
		}
		if ambiguous == nil {
			ambiguous = make(map[string]string)
		}
		for _, s := range group {
			ambiguous[s.Key] = key
		}
	}
	return ambiguous
}

func (r *replica) apply(c cloud.Change) {
	l := r.Lists[c.List]
	if l == nil {
		if c.Kind == "create" {
			r.Lists[c.List] = &sharedList{Name: c.Name, Confirmed: true}
		}
		return
	}
	if l.Deleted || (!l.Confirmed && c.List != "likes" && c.Kind != "create") {
		return
	}
	switch c.Kind {
	case "create":
		l.Confirmed = true
		if c.Name != "" {
			l.Name = c.Name
		}
	case "rename":
		l.Name = c.Name
	case "delete":
		l.Deleted = true
		l.Songs = nil
	case "add":
		if songIndex(l.Songs, c.Song) < 0 {
			l.Songs = append(l.Songs, c.Song)
		}
	case "remove":
		if i := songIndex(l.Songs, c.Song); i >= 0 {
			l.Songs = slices.Delete(l.Songs, i, i+1)
		}
	}
}
func (r *replica) block(c cloud.Change, err error) {
	for i := range r.Blocked {
		b := &r.Blocked[i]
		if b.Kind == c.Kind && b.List == c.List && b.Source == c.Song.Source && b.Key == c.Song.Key {
			b.Reason = err.Error()
			b.Title = c.Song.Title
			return
		}
	}
	r.Blocked = append(r.Blocked, blockedChange{Kind: c.Kind, List: c.List, Source: c.Song.Source, Key: c.Song.Key, Title: c.Song.Title, Reason: err.Error()})
}

// queue admits one change only if it is valid for the shared protocol. It
// reports whether the change entered Pending; a rejected change gets a
// blocked record so the caller can tell the listener what to fix.
func (r *replica) queue(kind, id, name string, s cloud.Song) bool {
	c := cloud.Change{ID: cloud.ID(), Kind: kind, List: id, Name: name, Song: s}
	if err := cloud.ValidateChange(c); err != nil {
		r.block(c, err)
		return false
	}
	r.Pending = append(r.Pending, c)
	return true
}

func (r *replica) hasPendingCreate(list string) bool {
	for _, op := range r.Pending {
		if op.Kind == "create" && op.List == list {
			return true
		}
	}
	return false
}

func (r *replica) markBlockLocal(kind, list string, local int64) {
	for i := range r.Blocked {
		if r.Blocked[i].Kind == kind && r.Blocked[i].List == list {
			r.Blocked[i].Local = local
		}
	}
}

// quarantinePending moves invalid changes that older versions already queued
// into Blocked. The failed operations remain recorded with their reason; the
// rest of the queue is free to sync. New changes go through queue's check.
func (r *replica) quarantinePending() int {
	if len(r.Pending) == 0 {
		return 0
	}
	kept := make([]cloud.Change, 0, len(r.Pending))
	n := 0
	for _, op := range r.Pending {
		if err := cloud.ValidateChange(op); err != nil {
			r.block(op, err)
			n++
			continue
		}
		kept = append(kept, op)
	}
	r.Pending = kept
	return n
}

func (r *replica) capture(lists []model.Playlist) {
	defer r.holdPaused()()
	// Compare against the projection including any previous unacknowledged
	// edits. Never treat an empty, newly paired device as a request to erase.
	previousBlocked := r.Blocked
	r.Blocked = nil
	before := r.Lists
	r.Lists = make(map[string]*sharedList)
	for k, l := range before {
		cp := *l
		cp.Songs = slices.Clone(l.Songs)
		r.Lists[k] = &cp
	}
	// An old client may have queued songs before a rejected create.
	// Recompute those edits from the local list after its create instead.
	kept := r.Pending[:0]
	for _, op := range r.Pending {
		if l := r.Lists[op.List]; op.List != "likes" && op.Kind != "create" && (l == nil || !l.Confirmed) {
			continue
		}
		kept = append(kept, op)
		r.apply(op)
	}
	r.Pending = kept
	keptOrders := r.PendingOrders[:0]
	for _, u := range r.PendingOrders {
		if l := r.Lists[u.List]; l != nil && !l.Deleted && (u.List == "likes" || l.Confirmed) {
			reorderSharedList(l, u.Songs)
			keptOrders = append(keptOrders, u)
		}
	}
	r.PendingOrders = keptOrders
	seen := map[string]bool{}
	for _, pl := range lists {
		if pl.ID == recentCollection || !r.scope().allows(pl.ID == likedCollection) {
			continue
		}
		id := ""
		tombstone := false
		for k, l := range r.Lists {
			if l.Local != pl.ID {
				continue
			}
			if l.Deleted {
				tombstone = true
				continue
			}
			id = k
			break
		}
		if tombstone {
			continue
		}
		created := false
		if id == "" {
			// Keep the same list id across retries of a rejected create.
			for _, b := range previousBlocked {
				if b.Kind == "create" && b.Local == pl.ID && b.List != "" {
					id = b.List
					break
				}
			}
			if id == "" {
				id = cloud.ID()
			}
			if !r.queue("create", id, pl.Name, cloud.Song{}) {
				r.markBlockLocal("create", id, pl.ID)
				continue
			}
			before[id] = &sharedList{Local: pl.ID, Name: pl.Name}
			r.Lists[id] = before[id]
			seen[id] = true
			created = true
		} else {
			seen[id] = true
			l := r.Lists[id]
			if id != "likes" && !l.Confirmed && !r.hasPendingCreate(id) {
				// A mapping without a confirmed create is a state left by an
				// older version. Repair it by sending create for the same
				// stable id (server history was audited first).
				if !r.queue("create", id, pl.Name, cloud.Song{}) {
					r.markBlockLocal("create", id, pl.ID)
					continue
				}
				created = true
			}
		}
		old := r.Lists[id]
		if old == nil {
			continue
		}
		if !created && old.Name != pl.Name && pl.ID > 0 {
			r.queue("rename", id, pl.Name, cloud.Song{})
		}
		tracks := pl.Tracks
		if pl.ID == likedCollection {
			tracks = slices.Clone(tracks)
			slices.Reverse(tracks)
		}
		remote := make(map[string]bool, len(old.Songs))
		for _, s := range old.Songs {
			remote[songKeyString(s)] = true
		}
		present := make(map[string]bool, len(tracks))
		ambiguous := old.bindNumericRows(tracks, remote)
		// Persist the local bindings, but never the unacknowledged projection.
		before[id].LegacyKeys = old.LegacyKeys
		for _, t := range tracks {
			matched := false
			for _, key := range old.trackSongKeys(t) {
				present[key] = true
				matched = matched || remote[key]
			}
			if key := ambiguous[t.IdentityKey()]; !matched && key != "" {
				present[songKeyString(cloud.Song{Source: "device-file", Key: key})] = true
				r.block(cloud.Change{Kind: "legacy", List: id, Song: shareSong(t)}, errors.New("无法确认旧曲库中的同名曲目，请核对后再同步"))
				continue
			}
			if !matched {
				r.queue("add", id, "", shareSong(t))
			}
		}
		for _, s := range old.Songs {
			if !present[songKeyString(s)] {
				r.queue("remove", id, "", cloud.Song{Source: s.Source, Key: s.Key})
			}
		}
		if !created && (id == "likes" || old.Confirmed) {
			if fullOrder, changed := orderListDiffers(old, tracks); changed {
				r.PendingOrders = slices.DeleteFunc(r.PendingOrders, func(u cloud.OrderUpdate) bool { return u.List == id })
				r.PendingOrders = append(r.PendingOrders, cloud.OrderUpdate{
					ID:          cloud.ID(),
					List:        id,
					BaseVersion: r.cursor(id == "likes").Orders,
					Songs:       fullOrder,
				})
			}
		}
	}
	for k, l := range r.Lists {
		if r.scope().allows(false) && !l.Deleted && !seen[k] && l.Local > 0 {
			if !l.Confirmed {
				delete(before, k)
				continue
			}
			r.PendingOrders = slices.DeleteFunc(r.PendingOrders, func(u cloud.OrderUpdate) bool { return u.List == k })
			r.queue("delete", k, "", cloud.Song{})
		}
	}
	r.Lists = before
}
func saveReplica(tx *sql.Tx, r *replica) error {
	return saveReplicaSlot(tx, r, 1)
}
func saveReplicaSlot(tx *sql.Tx, r *replica, slot int) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR REPLACE INTO cloud_state VALUES(?,?)", slot, data)
	return err
}

// validateReplicaListMap rejects a damaged replica before any code dereferences
// a playlist mapping. A JSON null entry decodes to a nil *sharedList and
// would otherwise panic in capture. Every state version goes through this.
func validateReplicaListMap(r *replica) error {
	if r == nil || r.Lists == nil {
		return errors.New("本地歌单映射损坏：缺少歌单映射")
	}
	if err := r.checkScope(); err != nil {
		return err
	}
	for id, l := range r.Lists {
		if l == nil {
			return fmt.Errorf("本地歌单映射损坏：歌单 %q 的映射为空", id)
		}
	}
	return nil
}

// Replay only the confirmed prefix. Later edits must pass through the usual
// exchange so that a remote addition isn't mistaken for a local removal.
func auditReplicaState(db *sql.DB, d cloud.Device) error {
	return auditReplicaCtx(context.Background(), db, d)
}
func auditReplicaCtx(parent context.Context, db *sql.DB, d cloud.Device) error {
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return err
	}
	var raw []byte
	err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var r replica
	if json.Unmarshal(raw, &r) != nil {
		return errors.New("本地曲库与云端不匹配")
	}
	if err := validateReplicaListMap(&r); err != nil {
		return err
	}
	if r.Library != d.Library || r.Lists["likes"] == nil || r.Revision < 0 || r.State > scopedReplicaVersion {
		return errors.New("本地曲库与云端不匹配")
	}
	if !r.needsAudit() {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	history := replica{Lists: map[string]*sharedList{"likes": {Confirmed: true}}}
	for history.Revision < r.Revision {
		out, err := d.Exchange(ctx, cloud.Batch{After: history.Revision})
		if err != nil {
			return err
		}
		if len(out.Changes) == 0 {
			return errors.New("云端历史短于本地同步版本")
		}
		for _, op := range out.Changes {
			if history.Revision == r.Revision {
				break
			}
			history.apply(op)
			history.Revision++
		}
	}
	for id, l := range r.Lists {
		if l == nil {
			return errors.New("本地歌单映射损坏")
		}
		if l.Deleted {
			continue
		}
		if h := history.Lists[id]; h != nil {
			h.Local = l.Local
			r.Lists[id] = h
		} else {
			// Keep the stable mapping, not the orphan actions before create.
			l.Confirmed = false
			l.Songs = nil
		}
	}
	r.NeedsAudit = false
	if r.Scope == nil {
		r.State = replicaStateVersion
	}
	data, err := json.Marshal(&r)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE cloud_state SET data=? WHERE id=1", data)
	return err
}

func prepareReplica(db *sql.DB, library string) (*replica, []model.Playlist, error) {
	return prepareScopedReplica(db, library, nil, false)
}

func prepareScopedReplica(db *sql.DB, library string, choice *libraryScope, switching bool) (*replica, []model.Playlist, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	_, err = tx.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)")
	if err != nil {
		return nil, nil, err
	}
	r := &replica{Library: library, State: replicaStateVersion, Lists: map[string]*sharedList{"likes": {Local: likedCollection, Name: "我喜欢的音乐", Confirmed: true}}}
	// A switch keeps id=1 untouched until the new library commits. Row 2
	// journals the target's operation IDs across lost replies and restarts.
	slot := 1
	if switching {
		slot = 2
	}
	var raw []byte
	err = tx.QueryRow("SELECT data FROM cloud_state WHERE id=?", slot).Scan(&raw)
	if err == nil {
		var prior *replica
		if json.Unmarshal(raw, &prior) != nil || prior == nil {
			return nil, nil, errors.New("本地曲库与云端不匹配")
		}
		if !switching || prior.Library == library {
			r = prior
		}
		if err := validateReplicaListMap(r); err != nil {
			return nil, nil, err
		}
		if r.Library != library || r.Lists["likes"] == nil {
			return nil, nil, errors.New("本地曲库与云端不匹配")
		}
		r.Lists["likes"].Confirmed = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}
	if err := r.selectScope(choice); err != nil {
		return nil, nil, err
	}
	r.quarantinePending()
	lists, err := libraryRows(tx, 0)
	if err != nil {
		return nil, nil, err
	}
	r.capture(lists)
	if err = saveReplicaSlot(tx, r, slot); err != nil {
		return nil, nil, err
	}
	return r, lists, tx.Commit()
}

// Reconcile one playlist at a time. The local row owns its lyrics and
// playback choice. Multiple confirmed aliases may refer to this same row.
func (l *sharedList) mergePlaylistSongs(local []model.Track, blocked []blockedChange) []model.Track {
	byKey := make(map[string]*model.Track, len(local))
	for i := range local {
		for _, k := range l.trackSongKeys(local[i]) {
			byKey[k] = &local[i]
		}
	}
	// Ambiguous old entries remain in the snapshot. Keep the local rows
	// below without introducing a third, synthetic copy from the server.
	held := make(map[string]bool)
	for _, b := range blocked {
		if b.Kind == "legacy" {
			held[oldNumericKey(b.Title)] = true
		}
	}
	server := make([]model.Track, 0, len(l.Songs))
	positions := make(map[*model.Track]int)
	for _, s := range l.Songs {
		if s.Source == "device-file" && held[s.Key] {
			continue
		}
		if t := byKey[songKeyString(s)]; t != nil {
			if _, seen := positions[t]; !seen {
				positions[t] = len(server)
				server = append(server, *t)
			}
			continue
		}
		server = append(server, model.Track{
			ID: customsource.GlobalID(s.Source, s.Key), SourceID: s.Source, SourceKey: s.Key,
			Name: s.Title, Duration: s.Duration, Album: model.Album{Name: s.Album},
			Artists:    []model.Artist{{Name: s.Artist}},
			Candidates: []customsource.Candidate{{SourceID: s.Source, Key: s.Key}}, PinnedSource: s.Source,
		})
	}
	if len(blocked) == 0 {
		return server
	}
	// Reinsert only rows missing on the server, after their previous neighbour.
	gaps := make([][]model.Track, len(server)+1)
	gap := 0
	for i := range local {
		t := &local[i]
		if pos, ok := positions[t]; ok {
			gap = pos + 1
			continue
		}
		if slices.ContainsFunc(blocked, func(b blockedChange) bool {
			return (b.Kind == "add" || b.Kind == "legacy") && byKey[songKeyString(cloud.Song{Source: b.Source, Key: b.Key})] == t
		}) {
			gaps[gap] = append(gaps[gap], *t)
		}
	}
	out := make([]model.Track, 0, len(server)+len(blocked))
	for i, rows := range gaps {
		out = append(out, rows...)
		if i < len(server) {
			out = append(out, server[i])
		}
	}
	return out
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

func prepareSyncPlan(db *sql.DB, d cloud.Device, switchLib bool, prepGen int64) (*syncPlan, error) {
	return prepareScopedSyncPlan(db, d, switchLib, prepGen, nil)
}

func prepareScopedSyncPlan(db *sql.DB, d cloud.Device, switchLib bool, prepGen int64, choice *libraryScope) (*syncPlan, error) {
	// Check whether cloud_state requires a one-time v1->v2 network audit before prepareReplica.
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return nil, err
	}
	var raw []byte
	err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
	if err == nil {
		var r replica
		if json.Unmarshal(raw, &r) != nil {
			return nil, errors.New("本地曲库与云端不匹配")
		}
		if err := validateReplicaListMap(&r); err != nil {
			return nil, err
		}
		if r.Library == d.Library {
			switchLib = false
		}
		if !switchLib && (r.Library != d.Library || r.Lists["likes"] == nil || r.Revision < 0 || r.State > scopedReplicaVersion) {
			return nil, errors.New("本地曲库与云端不匹配")
		}
		if !switchLib && r.Reconfirm && choice == nil {
			return nil, errors.New("恢复备份后请先确认同步范围")
		}
		if !switchLib && r.needsAudit() {
			// Persist the permission change before any online audit or
			// automatic retry. A denied upload must stay denied offline.
			if choice != nil {
				if err := r.selectScope(choice); err != nil {
					return nil, err
				}
				data, err := json.Marshal(&r)
				if err != nil {
					return nil, err
				}
				if _, err = db.Exec("UPDATE cloud_state SET data=? WHERE id=1", data); err != nil {
					return nil, err
				}
			}
			return &syncPlan{
				device:    d,
				needAudit: true,
				prepGen:   prepGen,
			}, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	r, lists, err := prepareScopedReplica(db, d.Library, choice, switchLib)
	if err != nil {
		return nil, err
	}
	conflictedLocal := collectConflictedLists(r)
	return &syncPlan{
		switchLib:       switchLib,
		device:          d,
		r:               r,
		prepLists:       lists,
		conflictedLocal: conflictedLocal,
		prepGen:         prepGen,
	}, nil
}

func collectConflictedLists(r *replica) map[string]bool {
	conflictedLocal := make(map[string]bool)
	if r == nil {
		return conflictedLocal
	}
	for _, op := range r.Pending {
		if op.List != "likes" && (op.Kind == "add" || op.Kind == "remove" || op.Kind == "rename") {
			conflictedLocal[op.List] = true
		}
	}
	for _, u := range r.PendingOrders {
		if u.List != "likes" {
			conflictedLocal[u.List] = true
		}
	}
	for _, b := range r.Blocked {
		if b.List != "likes" {
			conflictedLocal[b.List] = true
		}
	}
	return conflictedLocal
}

func executeSyncPlan(parent context.Context, plan *syncPlan) error {
	plan.parent = parent
	if err := parent.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	d := plan.device
	if plan.switchLib {
		// Check authorization before transmitting any local changes.
		if _, err := d.Exchange(ctx, cloud.Batch{}); err != nil {
			return err
		}
	}
	r := plan.r
	if r.scope() == scopeNeither {
		if plan.switchLib {
			return nil
		}
		_, err := d.Exchange(ctx, cloud.Batch{After: r.Revision})
		return err
	}
	defer r.holdPaused()()
	cursor := r.startCursor()
	awaiting := make(map[string]bool, len(r.Pending))
	for _, op := range r.Pending {
		awaiting[op.ID] = true
	}
	for {
		n := min(100, len(r.Pending))
		before := cursor.Changes
		out, err := d.Exchange(ctx, cloud.Batch{After: cursor.Changes, Changes: r.Pending[:n]})
		if err != nil {
			return err
		}
		for i, op := range out.Changes {
			likes := op.List == "likes"
			if !r.scope().allows(likes) || before+int64(i)+1 <= r.cursor(likes).Changes {
				continue
			}
			r.apply(op)
			delete(awaiting, op.ID)
		}
		r.Pending = r.Pending[n:]
		cursor.Changes = out.After
		if out.After == before && len(out.Changes) == 0 {
			if len(r.Pending) == 0 {
				break
			}
			return errors.New("同步没有进展，请稍后重试")
		}
		if len(r.Pending) == 0 && len(out.Changes) < 100 {
			break
		}
	}
	if len(awaiting) > 0 {
		return errors.New("云端尚未确认本地更改")
	}
	for {
		n := min(64, len(r.PendingOrders))
		var batch []cloud.OrderUpdate
		if n > 0 {
			batch = r.PendingOrders[:n]
		}
		orderOut, supported, err := d.ExchangeOrder(ctx, cloud.OrderBatch{After: cursor.Orders, Updates: batch})
		if err != nil {
			return err
		}
		if !supported {
			plan.orderUnavailable = true
			break
		}
		for _, rec := range orderOut.Records {
			likes := rec.List == "likes"
			if !r.scope().allows(likes) || r.Scope != nil && rec.Version <= r.cursor(likes).Orders {
				continue
			}
			if l := r.Lists[rec.List]; l != nil && !l.Deleted {
				reorderSharedList(l, rec.Songs)
			}
		}
		r.PendingOrders = r.PendingOrders[n:]
		cursor.Orders = orderOut.After
		if len(r.PendingOrders) == 0 && len(orderOut.Records) < 100 {
			break
		}
	}
	if cursor.Changes < r.Revision || !plan.orderUnavailable && cursor.Orders < r.OrderRevision {
		return errors.New("云端同步版本早于本机，已保留原数据")
	}
	r.advanceScope(cursor, !plan.orderUnavailable)
	return nil
}

func commitSyncPlan(db *sql.DB, plan *syncPlan, concurrentEdits bool) ([]model.Playlist, error) {
	r := plan.r
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS conflict_copies (
		id TEXT PRIMARY KEY, list_id TEXT NOT NULL, name TEXT NOT NULL,
		created_at INTEGER NOT NULL, reason TEXT NOT NULL, tracks BLOB NOT NULL)`); err != nil {
		return nil, err
	}

	prepByLocal := map[int64]*model.Playlist{}
	for i := range plan.prepLists {
		prepByLocal[plan.prepLists[i].ID] = &plan.prepLists[i]
	}
	curByLocal := prepByLocal
	if concurrentEdits {
		curLists, err := libraryRows(tx, 0)
		if err != nil {
			return nil, err
		}
		curByLocal = map[int64]*model.Playlist{}
		for i := range curLists {
			curByLocal[curLists[i].ID] = &curLists[i]
		}
	}

	blockedRename := map[string]bool{}
	for _, b := range r.Blocked {
		if b.Kind == "rename" {
			blockedRename[b.List] = true
		}
	}
	blockedHere := map[string][]blockedChange{}
	for _, b := range r.Blocked {
		blockedHere[b.List] = append(blockedHere[b.List], b)
	}

	for id, l := range r.Lists {
		if !r.scope().allows(id == "likes") {
			continue
		}
		if l.Deleted {
			if pl := curByLocal[l.Local]; pl != nil {
				changedDuringFlight := false
				if concurrentEdits {
					if prep := prepByLocal[l.Local]; prep == nil || prep.Name != pl.Name || !slices.EqualFunc(prep.Tracks, pl.Tracks, func(x, y model.Track) bool { return historyKey(&x) == historyKey(&y) }) {
						changedDuringFlight = true
					}
				}
				if plan.conflictedLocal[id] || changedDuringFlight {
					if err := saveConflictCopyTx(tx, id, pl.Name, "歌单在另一台设备被删除，已保留本地编辑副本", pl.Tracks); err != nil {
						return nil, err
					}
				}
			}
			if _, err = tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", l.Local); err != nil {
				return nil, err
			}
			continue
		}
		if !l.Confirmed && id != "likes" {
			continue
		}
		if concurrentEdits && l.Local > 0 && curByLocal[l.Local] == nil {
			// Deleted locally while sync was in flight; honor local deletion so next sync uploads it.
			continue
		}
		if l.Local == 0 {
			x, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", l.Name)
			if err != nil {
				return nil, err
			}
			if l.Local, err = x.LastInsertId(); err != nil {
				return nil, err
			}
		} else if !blockedRename[id] {
			targetName := l.Name
			if concurrentEdits {
				if cur, prep := curByLocal[l.Local], prepByLocal[l.Local]; cur != nil && prep != nil && cur.Name != prep.Name {
					targetName = cur.Name
				}
			}
			if _, err = tx.Exec("UPDATE playlists SET name=? WHERE id=?", targetName, l.Local); err != nil {
				return nil, err
			}
		}
		importedPlaylist := false
		if yes, ierr := playlistImportIsImported(tx, l.Local); ierr == nil && yes {
			importedPlaylist = true
		}
		if _, err = tx.Exec("DELETE FROM entries WHERE playlist=?", l.Local); err != nil {
			return nil, err
		}
		var localOrder []model.Track
		if pl := curByLocal[l.Local]; pl != nil {
			localOrder = pl.Tracks
			if l.Local < 0 {
				localOrder = slices.Clone(pl.Tracks)
				slices.Reverse(localOrder)
			}
		}
		view := l
		if plan.orderUnavailable {
			for _, u := range r.PendingOrders {
				if u.List == id {
					projected := *l
					reorderSharedList(&projected, u.Songs)
					view = &projected
				}
			}
		}
		final := view.mergePlaylistSongs(localOrder, blockedHere[id])
		if concurrentEdits {
			final = preserveConcurrentTrackEdits(final, prepByLocal[l.Local], curByLocal[l.Local], l.Local < 0)
		}
		// An imported playlist may hold the same recording more than once
		// (the cloud song list cannot: OrderUpdate rejects duplicate keys).
		// Keep the local order whole, duplicates included; append whatever
		// the cloud has that local lacks.
		if importedPlaylist {
			final = playlistImportSyncFinal(localOrder, final)
		}
		for _, t := range final {
			raw, err := json.Marshal(persistentTrack(t))
			if err != nil {
				return nil, err
			}
			if importedPlaylist {
				// imported=1 so the partial unique index lets the duplicates
				// through; the plain (imported=0) index still guards the rest.
				_, err = tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,1)", l.Local, historyKey(&t), raw)
			} else {
				_, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", l.Local, historyKey(&t), raw)
			}
			if err != nil {
				return nil, err
			}
		}
		if importedPlaylist {
			playlistImportRelinkEntrySeq(tx, l.Local)
		}
	}

	r.Blocked = slices.DeleteFunc(r.Blocked, func(b blockedChange) bool {
		if !r.scope().allows(b.List == "likes") {
			return false
		}
		l := r.Lists[b.List]
		if l == nil {
			return false
		}
		if l.Deleted {
			return true
		}
		if b.Kind != "add" {
			return false
		}
		if songIndex(l.Songs, cloud.Song{Source: b.Source, Key: b.Key}) >= 0 {
			return true
		}
		if pl := curByLocal[l.Local]; pl != nil {
			for i := range pl.Tracks {
				keys := l.trackSongKeys(pl.Tracks[i])
				if !slices.Contains(keys, songKeyString(cloud.Song{Source: b.Source, Key: b.Key})) {
					continue
				}
				for _, s := range l.Songs {
					if slices.Contains(keys, songKeyString(s)) {
						return true
					}
				}
			}
		}
		return false
	})
	if plan.switchLib {
		if _, err = tx.Exec("DELETE FROM cloud_state WHERE id=2"); err != nil {
			return nil, err
		}
	}
	r.Reconfirm = false
	if err = saveReplica(tx, r); err != nil {
		return nil, err
	}
	updated, err := libraryRows(tx, 0)
	if err != nil {
		return nil, err
	}
	if plan.parent != nil && plan.parent.Err() != nil {
		return nil, plan.parent.Err()
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	defer r.holdPaused()()
	if len(r.Blocked) > 0 {
		return updated, &syncBlockedError{Count: len(r.Blocked), Reason: r.Blocked[0].Reason}
	}
	return updated, nil
}

func preserveConcurrentTrackEdits(merged []model.Track, prep, cur *model.Playlist, reverseOrder bool) []model.Track {
	if cur == nil {
		return merged
	}
	prepKeys := make(map[string]bool)
	if prep != nil {
		for i := range prep.Tracks {
			prepKeys[historyKey(&prep.Tracks[i])] = true
		}
	}
	curTracks := cur.Tracks
	if reverseOrder {
		curTracks = slices.Clone(cur.Tracks)
		slices.Reverse(curTracks)
	}
	curKeys := make(map[string]bool, len(curTracks))
	for i := range curTracks {
		curKeys[historyKey(&curTracks[i])] = true
	}
	// Drop tracks that existed before sync and were removed locally while sync was in flight.
	out := make([]model.Track, 0, len(merged)+4)
	seen := make(map[string]bool, len(merged)+4)
	for _, t := range merged {
		k := historyKey(&t)
		if prepKeys[k] && !curKeys[k] {
			continue
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	// Preserve tracks newly added locally while sync was in flight.
	for _, t := range curTracks {
		k := historyKey(&t)
		if !prepKeys[k] && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	// Preserve the listener's reorder only when the relative order of
	// surviving local tracks changed. Leave remote-only additions in place.
	if prep != nil {
		pos := make(map[string]int, len(prep.Tracks))
		for i, tr := range prep.Tracks {
			pos[historyKey(&tr)] = i
		}
		reordered, last := false, -1
		for _, tr := range cur.Tracks {
			if i, ok := pos[historyKey(&tr)]; ok {
				if i < last {
					reordered = true
					break
				}
				last = i
			}
		}
		if reordered {
			byKey := make(map[string]model.Track, len(out))
			for _, tr := range out {
				byKey[historyKey(&tr)] = tr
			}
			next := 0
			for _, tr := range curTracks {
				key := historyKey(&tr)
				if mergedTrack, ok := byKey[key]; ok {
					for next < len(out) && !curKeys[historyKey(&out[next])] {
						next++
					}
					if next == len(out) {
						break
					}
					out[next] = mergedTrack
					next++
					delete(byKey, key)
				}
			}
		}
	}
	return out
}

// syncLibrary runs only on the serialized library worker. Network operations
// hold no SQLite transaction. The final merge and cursor advance are atomic.
func syncLibrary(db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	return syncLibraryCtx(context.Background(), db, d)
}

func syncLibraryCtx(parent context.Context, db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	if err := auditReplicaCtx(parent, db, d); err != nil {
		return nil, err
	}
	plan, err := prepareSyncPlan(db, d, false, 0)
	if err != nil {
		return nil, err
	}
	if err := executeSyncPlan(parent, plan); err != nil {
		return nil, err
	}
	lists, err := commitSyncPlan(db, plan, false)
	var blocked *syncBlockedError
	if err != nil && !errors.As(err, &blocked) {
		return lists, err
	}
	lists, authErr := syncPlaylistImportExtras(parent, db, plan, lists)
	if authErr != nil {
		return lists, authErr
	}
	return lists, err
}

// switchLibraryCtx switches the local library binding to a new remote library d.
// It verifies connectivity and authorization against d before uploading anything,
// and never clears or alters the active cloud_state row until the final atomic commit.
func switchLibraryCtx(parent context.Context, db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	plan, err := prepareSyncPlan(db, d, true, 0)
	if err != nil {
		return nil, err
	}
	if plan.needAudit {
		return syncLibraryCtx(parent, db, d)
	}
	if err := executeSyncPlan(parent, plan); err != nil {
		return nil, err
	}
	lists, err := commitSyncPlan(db, plan, false)
	var blocked *syncBlockedError
	if err != nil && !errors.As(err, &blocked) {
		return lists, err
	}
	lists, authErr := syncPlaylistImportExtras(parent, db, plan, lists)
	if authErr != nil {
		return lists, authErr
	}
	return lists, err
}

// syncBlockedError says some local records cannot be expressed in the sync
// protocol. They stay in the local library; the rest of the queue synced.
type syncBlockedError struct {
	Count  int
	Reason string
}

func (e *syncBlockedError) Error() string {
	s := fmt.Sprintf("有 %d 条本地记录无法同步，已保留在本地", e.Count)
	if e.Reason != "" {
		s += "：" + e.Reason
	}
	return s
}
