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
	Library  string
	Revision int64
	Lists    map[string]*sharedList
	Pending  []cloud.Change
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
func trackSongKeys(t model.Track) []string {
	out := []string{songKeyString(shareSong(t))}
	out = append(out, t.IdentityKeys()...)
	return out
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
	seen := map[string]bool{}
	for _, pl := range lists {
		if pl.ID == recentCollection {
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
		for _, t := range tracks {
			matched := false
			for _, key := range trackSongKeys(t) {
				present[key] = true
				matched = matched || remote[key]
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
	}
	for k, l := range r.Lists {
		if !l.Deleted && !seen[k] && l.Local > 0 {
			if !l.Confirmed {
				delete(before, k)
				continue
			}
			r.queue("delete", k, "", cloud.Song{})
		}
	}
	r.Lists = before
}
func saveReplica(tx *sql.Tx, r *replica) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR REPLACE INTO cloud_state VALUES(1,?)", data)
	return err
}

// validateReplicaListMap rejects a damaged replica before any code dereferences
// a playlist mapping. A JSON null entry decodes to a nil *sharedList and
// would otherwise panic in capture. Every state version goes through this.
func validateReplicaListMap(r *replica) error {
	if r == nil || r.Lists == nil {
		return errors.New("本地歌单映射损坏：缺少歌单映射")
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
	if r.Library != d.Library || r.Lists["likes"] == nil || r.Revision < 0 || r.State > replicaStateVersion {
		return errors.New("本地曲库与云端不匹配")
	}
	if r.State == replicaStateVersion {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	r.State = replicaStateVersion
	data, err := json.Marshal(&r)
	if err != nil {
		return err
	}
	_, err = db.Exec("UPDATE cloud_state SET data=? WHERE id=1", data)
	return err
}

func prepareReplica(db *sql.DB, library string) (*replica, []model.Playlist, error) {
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
	var raw []byte
	err = tx.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
	if err == nil {
		if json.Unmarshal(raw, &r) != nil || r == nil {
			return nil, nil, errors.New("本地曲库与云端不匹配")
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
	r.quarantinePending()
	lists, err := libraryRows(tx, 0)
	if err != nil {
		return nil, nil, err
	}
	r.capture(lists)
	if err = saveReplica(tx, r); err != nil {
		return nil, nil, err
	}
	return r, lists, tx.Commit()
}

// Reconcile one playlist at a time. The local row owns its lyrics and
// playback choice. Multiple confirmed aliases may refer to this same row.
func mergePlaylistSongs(songs []cloud.Song, local []model.Track, blocked []blockedChange) []model.Track {
	byKey := make(map[string]*model.Track, len(local))
	for i := range local {
		for _, k := range trackSongKeys(local[i]) {
			byKey[k] = &local[i]
		}
	}
	server := make([]model.Track, 0, len(songs))
	positions := make(map[*model.Track]int)
	for _, s := range songs {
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
			return b.Kind == "add" && byKey[songKeyString(cloud.Song{Source: b.Source, Key: b.Key})] == t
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

// syncLibrary runs only on the serialized library worker. Network operations
// hold no SQLite transaction. The final merge and cursor advance are atomic.
func syncLibrary(db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
	if err := auditReplicaState(db, d); err != nil {
		return nil, err
	}
	r, lists, err := prepareReplica(db, d.Library)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	awaiting := make(map[string]bool)
	for _, op := range r.Pending {
		awaiting[op.ID] = true
	}
	for {
		n := min(100, len(r.Pending))
		before := r.Revision
		out, err := d.Exchange(ctx, cloud.Batch{After: r.Revision, Changes: r.Pending[:n]})
		if err != nil {
			return nil, err
		}
		for _, op := range out.Changes {
			r.apply(op)
			delete(awaiting, op.ID)
		}
		r.Pending = r.Pending[n:]
		r.Revision = out.After
		if out.After == before && len(out.Changes) == 0 {
			if len(r.Pending) == 0 {
				break
			}
			return nil, errors.New("同步没有进展，请稍后重试")
		}
		if len(r.Pending) == 0 && len(out.Changes) < 100 {
			break
		}
	}
	if len(awaiting) > 0 {
		return nil, errors.New("云端尚未确认本地更改")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	byLocal := map[int64]*model.Playlist{}
	for i := range lists {
		byLocal[lists[i].ID] = &lists[i]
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
		if l.Deleted {
			if _, err = tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", l.Local); err != nil {
				return nil, err
			}
			continue
		}
		// No confirmed snapshot exists for a rejected create. Its local
		// name and entries are the only copy, including any offline edits.
		if !l.Confirmed && id != "likes" {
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
			if _, err = tx.Exec("UPDATE playlists SET name=? WHERE id=?", l.Name, l.Local); err != nil {
				return nil, err
			}
		}
		if _, err = tx.Exec("DELETE FROM entries WHERE playlist=?", l.Local); err != nil {
			return nil, err
		}
		var localOrder []model.Track
		if pl := byLocal[l.Local]; pl != nil {
			localOrder = pl.Tracks
			if l.Local < 0 {
				localOrder = slices.Clone(pl.Tracks)
				slices.Reverse(localOrder)
			}
		}
		final := mergePlaylistSongs(l.Songs, localOrder, blockedHere[id])
		for _, t := range final {
			raw, err := json.Marshal(persistentTrack(t))
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", l.Local, historyKey(&t), raw); err != nil {
				return nil, err
			}
		}
	}
	// A concurrent valid add can satisfy a previously blocked local add.
	r.Blocked = slices.DeleteFunc(r.Blocked, func(b blockedChange) bool {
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
		// The server snapshot carries only one source identity. A local
		// track whose candidate list knows the blocked identity as the same
		// recording was satisfied by that valid alias and must clear too.
		if pl := byLocal[l.Local]; pl != nil {
			for i := range pl.Tracks {
				keys := trackSongKeys(pl.Tracks[i])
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
	if err = saveReplica(tx, r); err != nil {
		return nil, err
	}
	updated, err := libraryRows(tx, 0)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if len(r.Blocked) > 0 {
		return updated, &syncBlockedError{Count: len(r.Blocked), Reason: r.Blocked[0].Reason}
	}
	return updated, nil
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
