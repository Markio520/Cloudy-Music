package syncclient

import (
	"bytes"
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

const (
	// LikedCollectionID is the reserved SQLite playlist ID for "Liked Songs".
	LikedCollectionID int64 = -1
	// RecentCollectionID is the reserved SQLite playlist ID for "Recently Played".
	RecentCollectionID int64 = -2
	// ReplicaStateVersion is the v2 replica format (confirmed creates).
	ReplicaStateVersion = 2
)

var (
	// ErrCursorRollback indicates the server's sync cursor is behind the local replica's confirmed revision.
	ErrCursorRollback = cloud.ErrCursorRollback
	// ErrScopeDamaged indicates the persisted local sync scope or playlist mapping is corrupted.
	ErrScopeDamaged = errors.New("本地同步范围记录损坏，已停止同步")
	// ErrReconfirmRequired indicates the user must reconfirm sync scope before syncing after a backup restore.
	ErrReconfirmRequired = errors.New("恢复备份后请先确认同步范围")
)

// Replica holds the client-side private-cloud sync state persisted in SQLite
// table cloud_state.
type Replica struct {
	Reconfirm      bool        `json:",omitempty"`
	NeedsAuditFlag bool        `json:"NeedsAudit,omitempty"`
	Scope          *ScopeState `json:",omitempty"`
	Library        string
	Revision       int64
	OrderRevision  int64 `json:",omitempty"`
	Lists          map[string]*SharedList
	Pending        []cloud.Change
	PendingOrders  []cloud.OrderUpdate `json:",omitempty"`
	// Rejoin marks a replica that starts over against the whole server history,
	// see RestartReplica. It is cleared once both sides are merged.
	Rejoin bool `json:",omitempty"`
	// Blocked holds local records that cannot enter the sync protocol. They
	// stay in the local library; they are never sent and never block the
	// rest of the queue.
	Blocked []BlockedChange `json:",omitempty"`
	// State separates snapshots that know about confirmed creates from the
	// one-time audited state left by older versions.
	State int `json:"state,omitempty"`

	// songs speeds up duplicate and removal lookups while a long history is replayed.
	songs map[string]map[songKey]int
	// quotaFull is set when the server refused this round's uploads for lack of
	// space. Pending work is kept and only remote changes are merged.
	quotaFull bool
	// reordered holds, per list whose order the server changed during this
	// sync, the songs that order names.
	reordered map[string]map[string]bool
}

type songKey struct{ Source, Key string }

// BlockedChange records a local operation quarantined from sync.
type BlockedChange struct {
	Kind   string
	List   string
	Local  int64 `json:",omitempty"`
	Source string
	Key    string
	Title  string
	Reason string
}

// SharedList maps one cloud playlist ID to its local SQLite playlist ID and
// last confirmed song projection.
type SharedList struct {
	Local   int64
	Name    string
	Songs   []cloud.Song
	Deleted bool
	// Confirmed is true only after a create for this list was seen from the
	// server (or the server snapshot itself).
	Confirmed bool `json:"confirmed,omitempty"`
	// Leaving is set while the local row of a deleted list still exists.
	Leaving bool `json:"leaving,omitempty"`
	// LegacyKeys records local-only bindings from numeric rows to old
	// device-file keys. Never uploaded or shared across lists.
	LegacyKeys map[string]string `json:",omitempty"`
}

// Held reports whether local changes stay here because the server is full or
// they cannot enter the sync protocol.
func (r *Replica) Held() bool { return r.quotaFull || len(r.Blocked) > 0 }

// SyncBlockedError reports that some local records could not be expressed in
// the sync protocol while the rest of the queue synced.
type SyncBlockedError struct {
	Count  int
	Reason string
}

func (e *SyncBlockedError) Error() string {
	s := fmt.Sprintf("有 %d 条本地记录无法同步，已保留在本地", e.Count)
	if e.Reason != "" {
		s += "：" + e.Reason
	}
	return s
}

// ConflictCopy is a preserved local playlist snapshot created when a playlist
// with local edits was deleted on another device.
type ConflictCopy struct {
	ID        string
	ListID    string
	Name      string
	CreatedAt int64
	Reason    string
	Tracks    []model.Track
}

// LocalBackupInfo describes a verified local SQLite library backup.
type LocalBackupInfo struct {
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

// StoreHooks decouples syncclient from app-specific SQLite row readers and
// playlist-import storage details.
type StoreHooks struct {
	ReadPlaylists      func(tx *sql.Tx) ([]model.Playlist, error)
	TrackKey           func(t *model.Track) string
	CleanTrack         func(t model.Track) model.Track
	IsImportedPlaylist func(tx *sql.Tx, localID int64) (bool, error)
	// MergeImportedOrder also tells which local row each row is, -1 for none.
	MergeImportedOrder func(local []model.Track, gone []bool, merged []model.Track, ordered func(model.Track) bool) ([]model.Track, []int)
	// RelinkImportedSeq is told, by its old one, the new number of each row of
	// the list written again.
	RelinkImportedSeq func(tx *sql.Tx, localID int64, moved map[int64]int64) error
}

func (h StoreHooks) trackKey(t *model.Track) string {
	if h.TrackKey != nil {
		return h.TrackKey(t)
	}
	if t == nil {
		return ""
	}
	return t.IdentityKey()
}

func (h StoreHooks) cleanTrack(t model.Track) model.Track {
	if h.CleanTrack != nil {
		return h.CleanTrack(t)
	}
	return t
}

func (h StoreHooks) cleanTracks(tracks []model.Track) []model.Track {
	out := make([]model.Track, len(tracks))
	for i, t := range tracks {
		out[i] = h.cleanTrack(t)
	}
	return out
}

// ShareSong converts a local track into a wire-safe cloud.Song without leaking
// local file paths or URLs.
func ShareSong(t model.Track) cloud.Song {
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
	return s.PortableMetadata()
}

// SameSharedSong reports whether a and b refer to the same cloud song key.
func SameSharedSong(a, b cloud.Song) bool { return a.Source == b.Source && a.Key == b.Key }

// SongIndex returns the index of s in songs, or -1 if absent.
func SongIndex(songs []cloud.Song, s cloud.Song) int {
	return slices.IndexFunc(songs, func(x cloud.Song) bool { return SameSharedSong(x, s) })
}

// SongKeyString formats s as a canonical source key string.
func SongKeyString(s cloud.Song) string {
	return model.SourceKey{SourceID: s.Source, Key: s.Key}.String()
}

// OldNumericKey computes the legacy title-only device-file key.
func OldNumericKey(title string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("\x00"+title)))
}

// TrackSongKeys lists every identity a local track is known by for sync
// comparison.
func (l *SharedList) TrackSongKeys(t model.Track) []string {
	s := ShareSong(t)
	out := []string{SongKeyString(s)}
	if key := l.LegacyKeys[t.IdentityKey()]; s.Source == "legacy-id" && key != "" {
		out = append(out, SongKeyString(cloud.Song{Source: "device-file", Key: key}))
	}
	out = append(out, t.IdentityKeys()...)
	return out
}

// BindNumericRows matches legacy numeric rows against pre-exchange device-file
// keys without misbinding newly downloaded tracks of the same title.
func (l *SharedList) BindNumericRows(tracks []model.Track, remote map[string]bool) map[string]string {
	old := make(map[string]cloud.Song)
	for _, s := range l.Songs {
		if s.Source == "device-file" && s.Key == OldNumericKey(s.Title) {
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
		key := OldNumericKey(t.Name)
		if _, ok := old[key]; !ok {
			continue
		}
		s := ShareSong(t)
		if l.LegacyKeys[s.Key] == "" && !remote[SongKeyString(s)] {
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

// songIndex returns the index of s in l.Songs, or -1 if absent.
// When r.songs is active it uses the per-list map index instead of scanning.
func (r *Replica) songIndex(id string, l *SharedList, s cloud.Song) int {
	if r.songs == nil {
		return SongIndex(l.Songs, s)
	}
	idxMap := r.songs[id]
	if idxMap == nil {
		idxMap = make(map[songKey]int, len(l.Songs))
		for i, have := range l.Songs {
			idxMap[songKey{have.Source, have.Key}] = i
		}
		r.songs[id] = idxMap
	}
	if i, ok := idxMap[songKey{s.Source, s.Key}]; ok {
		return i
	}
	return -1
}

// Apply folds one confirmed cloud change into the replica projection.
func (r *Replica) Apply(c cloud.Change) {
	l := r.Lists[c.List]
	if l == nil {
		if c.Kind == "create" {
			r.Lists[c.List] = &SharedList{Name: c.Name, Confirmed: true}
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
		if r.songs != nil {
			delete(r.songs, c.List)
		}
	case "add":
		if r.songIndex(c.List, l, c.Song) < 0 {
			idx := len(l.Songs)
			l.Songs = append(l.Songs, c.Song)
			if r.songs != nil {
				r.songs[c.List][songKey{c.Song.Source, c.Song.Key}] = idx
			}
		}
	case "remove":
		if i := r.songIndex(c.List, l, c.Song); i >= 0 {
			l.Songs = slices.Delete(l.Songs, i, i+1)
			if r.songs != nil {
				idxMap := r.songs[c.List]
				delete(idxMap, songKey{c.Song.Source, c.Song.Key})
				for j := i; j < len(l.Songs); j++ {
					idxMap[songKey{l.Songs[j].Source, l.Songs[j].Key}] = j
				}
			}
		}
	}
}

// Block records a local change that failed protocol validation.
func (r *Replica) Block(c cloud.Change, err error) {
	for i := range r.Blocked {
		b := &r.Blocked[i]
		if b.Kind == c.Kind && b.List == c.List && b.Source == c.Song.Source && b.Key == c.Song.Key {
			b.Reason = err.Error()
			b.Title = c.Song.Title
			return
		}
	}
	r.Blocked = append(r.Blocked, BlockedChange{Kind: c.Kind, List: c.List, Source: c.Song.Source, Key: c.Song.Key, Title: c.Song.Title, Reason: err.Error()})
}

// Queue validates and appends one local change to Pending, or quarantines it
// into Blocked if invalid.
func (r *Replica) Queue(kind, id, name string, s cloud.Song) bool {
	c := cloud.Change{ID: cloud.ID(), Kind: kind, List: id, Name: name, Song: s}
	if err := cloud.ValidateChange(c); err != nil {
		r.Block(c, err)
		return false
	}
	r.Pending = append(r.Pending, c)
	return true
}

// HasPendingCreate reports whether Pending already contains a create for list.
func (r *Replica) HasPendingCreate(list string) bool {
	for _, op := range r.Pending {
		if op.Kind == "create" && op.List == list {
			return true
		}
	}
	return false
}

// MarkBlockLocal annotates blocked changes matching (kind, list) with local ID.
func (r *Replica) MarkBlockLocal(kind, list string, local int64) {
	for i := range r.Blocked {
		if r.Blocked[i].Kind == kind && r.Blocked[i].List == list {
			r.Blocked[i].Local = local
		}
	}
}

// QuarantinePending moves invalid legacy pending changes into Blocked.
func (r *Replica) QuarantinePending() int {
	if len(r.Pending) == 0 {
		return 0
	}
	kept := make([]cloud.Change, 0, len(r.Pending))
	n := 0
	for _, op := range r.Pending {
		if err := cloud.ValidateChange(op); err != nil {
			r.Block(op, err)
			n++
			continue
		}
		kept = append(kept, op)
	}
	r.Pending = kept
	return n
}

// Capture diffs the current local playlists against the projected replica
// state and queues pending changes and order updates for active scopes.
func (r *Replica) Capture(lists []model.Playlist) {
	defer r.HoldPaused()()
	previousBlocked := r.Blocked
	r.Blocked = nil
	before := r.Lists
	r.Lists = make(map[string]*SharedList)
	for k, l := range before {
		if l.Deleted && !l.Leaving {
			// The local row went with the deletion. A new playlist may get
			// the same id (after a restore into a fresh library), so the
			// marker must not point at a local playlist any more.
			l.Local = 0
		}
		cp := *l
		cp.Songs = slices.Clone(l.Songs)
		r.Lists[k] = &cp
	}
	if len(r.Pending) > 1 {
		r.songs = make(map[string]map[songKey]int)
	}
	kept := r.Pending[:0]
	for _, op := range r.Pending {
		if l := r.Lists[op.List]; op.List != "likes" && op.Kind != "create" && (l == nil || !l.Confirmed) {
			continue
		}
		kept = append(kept, op)
		r.Apply(op)
	}
	r.songs = nil
	r.Pending = kept
	keptOrders := r.PendingOrders[:0]
	for _, u := range r.PendingOrders {
		if l := r.Lists[u.List]; l != nil && !l.Deleted && (u.List == "likes" || l.Confirmed) && orderUpdateSize(u) <= maxOrderBatchBytes {
			ReorderSharedList(l, u.Songs)
			keptOrders = append(keptOrders, u)
		}
	}
	r.PendingOrders = keptOrders
	seen := map[string]bool{}
	for _, pl := range lists {
		if pl.ID == RecentCollectionID || !r.ScopeChoice().Allows(pl.ID == LikedCollectionID) {
			continue
		}
		id := ""
		leaving := false
		for k, l := range r.Lists {
			if l.Local != pl.ID {
				continue
			}
			if l.Deleted {
				leaving = true
				continue
			}
			id = k
			break
		}
		if leaving {
			continue
		}
		created := false
		if id == "" {
			for _, b := range previousBlocked {
				if b.Kind == "create" && b.Local == pl.ID && b.List != "" {
					id = b.List
					break
				}
			}
			if id == "" {
				id = cloud.ID()
			}
			if !r.Queue("create", id, pl.Name, cloud.Song{}) {
				r.MarkBlockLocal("create", id, pl.ID)
				continue
			}
			before[id] = &SharedList{Local: pl.ID, Name: pl.Name}
			r.Lists[id] = before[id]
			seen[id] = true
			created = true
		} else {
			seen[id] = true
			l := r.Lists[id]
			if id != "likes" && !l.Confirmed && !r.HasPendingCreate(id) {
				if !r.Queue("create", id, pl.Name, cloud.Song{}) {
					r.MarkBlockLocal("create", id, pl.ID)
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
			r.Queue("rename", id, pl.Name, cloud.Song{})
		}
		tracks := pl.Tracks
		if pl.ID == LikedCollectionID {
			tracks = slices.Clone(tracks)
			slices.Reverse(tracks)
		}
		remote := make(map[string]bool, len(old.Songs))
		for _, s := range old.Songs {
			remote[SongKeyString(s)] = true
		}
		present := make(map[string]bool, len(tracks))
		queued := len(r.Pending)
		ambiguous := old.BindNumericRows(tracks, remote)
		before[id].LegacyKeys = old.LegacyKeys
		for _, t := range tracks {
			matched := false
			for _, key := range old.TrackSongKeys(t) {
				present[key] = true
				matched = matched || remote[key]
			}
			if key := ambiguous[t.IdentityKey()]; !matched && key != "" {
				present[SongKeyString(cloud.Song{Source: "device-file", Key: key})] = true
				r.Block(cloud.Change{Kind: "legacy", List: id, Song: ShareSong(t)}, errors.New("无法确认旧曲库中的同名曲目，请核对后再同步"))
				continue
			}
			if !matched {
				r.Queue("add", id, "", ShareSong(t))
			}
		}
		for _, s := range old.Songs {
			if !present[SongKeyString(s)] {
				r.Queue("remove", id, "", cloud.Song{Source: s.Source, Key: s.Key})
			}
		}
		if !created && (id == "likes" || old.Confirmed) {
			if pl.Imported {
				// Matching replaces a song in place, but the protocol can only
				// remove one and append another: compare with that result.
				cp := *old
				old = &cp
				work := slices.Clone(old.Songs)
				deleted := make([]bool, len(work))
				pos := make(map[songKey]int, len(work)+len(r.Pending[queued:]))
				for i, s := range work {
					k := songKey{s.Source, s.Key}
					if _, exists := pos[k]; !exists {
						pos[k] = i
					}
				}
				for _, op := range r.Pending[queued:] {
					k := songKey{op.Song.Source, op.Song.Key}
					switch op.Kind {
					case "add":
						if _, exists := pos[k]; !exists {
							pos[k] = len(work)
							work = append(work, op.Song)
							deleted = append(deleted, false)
						}
					case "remove":
						if i, exists := pos[k]; exists {
							deleted[i] = true
							delete(pos, k)
						}
					}
				}
				next := make([]cloud.Song, 0, len(pos))
				for i, s := range work {
					if !deleted[i] {
						next = append(next, s)
					}
				}
				old.Songs = next
			}
			if fullOrder, changed := OrderListDiffers(old, tracks); changed {
				r.PendingOrders = slices.DeleteFunc(r.PendingOrders, func(u cloud.OrderUpdate) bool { return u.List == id })
				u := cloud.OrderUpdate{
					ID:          cloud.ID(),
					List:        id,
					BaseVersion: r.Cursor(id == "likes").Orders,
					Songs:       fullOrder,
				}
				if orderUpdateSize(u) > maxOrderBatchBytes {
					r.Block(cloud.Change{Kind: "order", List: id, Song: cloud.Song{Title: pl.Name}},
						fmt.Errorf("歌单「%s」太大，歌曲顺序无法同步", pl.Name))
				} else {
					r.PendingOrders = append(r.PendingOrders, u)
				}
			}
		}
	}
	for k, l := range r.Lists {
		if r.ScopeChoice().Allows(false) && !l.Deleted && !seen[k] && l.Local > 0 {
			if !l.Confirmed {
				delete(before, k)
				continue
			}
			r.PendingOrders = slices.DeleteFunc(r.PendingOrders, func(u cloud.OrderUpdate) bool { return u.List == k })
			r.Queue("delete", k, "", cloud.Song{})
		}
	}
	r.Lists = before
}

// ValidateListMap rejects a damaged replica before any code dereferences a
// playlist mapping.
func (r *Replica) ValidateListMap() error {
	if r == nil || r.Lists == nil {
		return fmt.Errorf("%w：缺少歌单映射", ErrScopeDamaged)
	}
	if err := r.CheckScope(); err != nil {
		return err
	}
	for id, l := range r.Lists {
		if l == nil {
			return fmt.Errorf("%w：歌单 %q 的映射为空", ErrScopeDamaged, id)
		}
	}
	return nil
}

// Save writes r to cloud_state slot 1.
func (r *Replica) Save(tx *sql.Tx) error { return r.SaveSlot(tx, 1) }

// SaveSlot writes r to cloud_state at the specified slot (1=active, 2=switch journal).
func (r *Replica) SaveSlot(tx *sql.Tx, slot int) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR REPLACE INTO cloud_state VALUES(?,?)", slot, data)
	return err
}

// listMapSlot is the first cloud_state row holding the playlist mapping of a
// library this device used before. Rows 1 and 2 are the active state and the
// switch journal.
const listMapSlot = 3

// listMap remembers which local playlist belongs to which cloud playlist, so
// returning to a library continues with the same playlists instead of
// uploading and downloading them all as new ones.
type listMap struct {
	Library string
	Lists   map[string]*SharedList
}

func readListMaps(tx *sql.Tx) (map[int]listMap, error) {
	rows, err := tx.Query("SELECT id,data FROM cloud_state WHERE id>=? ORDER BY id", listMapSlot)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]listMap{}
	for rows.Next() {
		var id int
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var m listMap
		_ = json.Unmarshal(raw, &m) // an unreadable row is simply overwritten
		out[id] = m
	}
	return out, rows.Err()
}

// saveListMap keeps the mapping of the library being left (still in slot 1).
func saveListMap(tx *sql.Tx) error {
	var raw []byte
	err := tx.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var old Replica
	if json.Unmarshal(raw, &old) != nil || old.Library == "" {
		return nil
	}
	m := listMap{Library: old.Library, Lists: map[string]*SharedList{}}
	for id, l := range old.Lists {
		if l != nil && id != "likes" && l.Confirmed && !l.Deleted && l.Local > 0 {
			m.Lists[id] = &SharedList{Local: l.Local, Name: l.Name}
		}
	}
	saved, err := readListMaps(tx)
	if err != nil {
		return err
	}
	slot := listMapSlot
	for id, s := range saved {
		if s.Library == m.Library {
			slot = id
			break
		}
		slot = max(slot, id+1)
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR REPLACE INTO cloud_state VALUES(?,?)", slot, data)
	return err
}

// resumeListMap links r to the playlists it shared with this library before.
// Only the link is reused: songs start from nothing, so the first exchange
// merges both sides and never deletes songs on either.
func (r *Replica) resumeListMap(tx *sql.Tx, lists []model.Playlist) error {
	saved, err := readListMaps(tx)
	if err != nil {
		return err
	}
	here := make(map[int64]bool, len(lists))
	for _, pl := range lists {
		here[pl.ID] = true
	}
	for _, m := range saved {
		if m.Library != r.Library {
			continue
		}
		for id, l := range m.Lists {
			if l != nil && l.Local > 0 && here[l.Local] && r.Lists[id] == nil {
				r.Lists[id] = &SharedList{Local: l.Local, Name: l.Name, Confirmed: true}
			}
		}
	}
	return nil
}

// dropMissingLists forgets the playlists a failed switch had linked or queued
// and that were deleted here since. A switch never deletes on either side: what
// the target library has of them simply comes back.
func (r *Replica) dropMissingLists(lists []model.Playlist) {
	here := make(map[int64]bool, len(lists))
	for _, pl := range lists {
		here[pl.ID] = true
	}
	gone := map[string]bool{}
	for id, l := range r.Lists {
		if id != "likes" && !l.Deleted && l.Local > 0 && !here[l.Local] {
			gone[id] = true
			delete(r.Lists, id)
		}
	}
	r.Pending = slices.DeleteFunc(r.Pending, func(op cloud.Change) bool { return gone[op.List] })
	r.PendingOrders = slices.DeleteFunc(r.PendingOrders, func(u cloud.OrderUpdate) bool { return gone[u.List] })
}

// dropRemovals takes back what a failed switch had queued and was removed here
// since: neither the song nor its removal belongs in the target library.
func (r *Replica) dropRemovals() {
	removed := map[string]bool{}
	for _, op := range r.Pending {
		if op.Kind == "remove" {
			removed[op.List+"\x00"+SongKeyString(op.Song)] = true
		}
	}
	r.Pending = slices.DeleteFunc(r.Pending, func(op cloud.Change) bool {
		return op.Kind == "delete" || (op.Kind == "remove" || op.Kind == "add") && removed[op.List+"\x00"+SongKeyString(op.Song)]
	})
}

// CollectConflictedLists returns the set of non-likes cloud list IDs that have
// pending edits, order updates, or blocked changes.
func (r *Replica) CollectConflictedLists() map[string]bool {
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

// MergePlaylistSongs reconciles a server song projection with local track rows
// and quarantined blocked records.
func (l *SharedList) MergePlaylistSongs(local []model.Track, blocked []BlockedChange) []model.Track {
	byKey := make(map[string]*model.Track, len(local))
	for i := range local {
		for _, k := range l.TrackSongKeys(local[i]) {
			byKey[k] = &local[i]
		}
	}
	held := make(map[string]bool)
	for _, b := range blocked {
		if b.Kind == "legacy" {
			held[OldNumericKey(b.Title)] = true
		}
	}
	server := make([]model.Track, 0, len(l.Songs))
	positions := make(map[*model.Track]int)
	for _, s := range l.Songs {
		if s.Source == "device-file" && held[s.Key] {
			continue
		}
		if t := byKey[SongKeyString(s)]; t != nil {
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
	blockedTracks := make(map[*model.Track]bool, len(blocked))
	for _, b := range blocked {
		if b.Kind == "add" || b.Kind == "legacy" {
			if t := byKey[SongKeyString(cloud.Song{Source: b.Source, Key: b.Key})]; t != nil {
				blockedTracks[t] = true
			}
		}
	}
	gaps := make([][]model.Track, len(server)+1)
	gap := 0
	for i := range local {
		t := &local[i]
		if pos, ok := positions[t]; ok {
			gap = pos + 1
			continue
		}
		if blockedTracks[t] {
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

// entrySeqs are the numbers of a playlist's rows, in their stored order.
func entrySeqs(tx *sql.Tx, playlist int64) ([]int64, error) {
	rows, err := tx.Query("SELECT seq FROM entries WHERE playlist=? ORDER BY seq", playlist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var seq int64
		if err := rows.Scan(&seq); err != nil {
			return nil, err
		}
		out = append(out, seq)
	}
	return out, rows.Err()
}

// goneFrom marks the local rows whose song is gone from the merged list, that
// is, removed on another device. Rows known to the cloud under another key of
// the same recording stay.
func (l *SharedList) goneFrom(local, merged []model.Track, hooks StoreHooks) []bool {
	keep := make(map[string]bool, len(l.Songs)+len(merged))
	for _, s := range l.Songs {
		keep[SongKeyString(s)] = true
	}
	inMerged := make(map[string]bool, len(merged))
	for i := range merged {
		inMerged[hooks.trackKey(&merged[i])] = true
	}
	gone := make([]bool, len(local))
	for i := range local {
		gone[i] = !inMerged[hooks.trackKey(&local[i])] && !slices.ContainsFunc(l.TrackSongKeys(local[i]), func(k string) bool { return keep[k] })
	}
	return gone
}

// alignTo orders the shared songs as tracks are.
func (l *SharedList) alignTo(tracks []model.Track) {
	byKey := make(map[string]cloud.Song, len(l.Songs))
	for _, s := range l.Songs {
		byKey[SongKeyString(s)] = s
	}
	order := make([]cloud.OrderSong, 0, len(tracks))
	for _, t := range tracks {
		for _, k := range l.TrackSongKeys(t) {
			if s, ok := byKey[k]; ok {
				order = append(order, cloud.OrderSong{Source: s.Source, Key: s.Key})
				break
			}
		}
	}
	ReorderSharedList(l, order)
}

// TrackOrderSong converts a model.Track into a protocol-safe OrderSong if valid.
func TrackOrderSong(t model.Track) (cloud.OrderSong, bool) {
	s := ShareSong(t)
	if s.Source == "" || s.Key == "" {
		return cloud.OrderSong{}, false
	}
	op := cloud.OrderUpdate{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{{Source: s.Source, Key: s.Key}}}
	if op.Validate() != nil {
		return cloud.OrderSong{}, false
	}
	return cloud.OrderSong{Source: s.Source, Key: s.Key}, true
}

// ReorderSharedList applies a remote order snapshot to l.Songs, keeping any
// songs not mentioned in remote in their relative tail order.
func ReorderSharedList(l *SharedList, remote []cloud.OrderSong) {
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

// FilterOrderSongs filters songs to those present in keep ("source\x00key").
func FilterOrderSongs(songs []cloud.OrderSong, keep map[string]bool) []cloud.OrderSong {
	out := make([]cloud.OrderSong, 0, len(songs))
	for _, s := range songs {
		if keep[s.Source+"\x00"+s.Key] {
			out = append(out, s)
		}
	}
	return out
}

// HasSameOrderPrefix reports whether a and b have identical length and elements.
func HasSameOrderPrefix(a, b []cloud.OrderSong) bool {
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

// BuildSafeExtraSong strips local paths, URLs, and credentials before opt-in
// extras upload.
func BuildSafeExtraSong(t model.Track) (cloud.Song, bool) {
	s := ShareSong(t)
	if s.Source == "" || s.Key == "" {
		return cloud.Song{}, false
	}
	if err := cloud.ValidateChange(cloud.Change{ID: cloud.ID(), Kind: "add", List: "likes", Song: s}); err != nil {
		return cloud.Song{}, false
	}
	return s, true
}

// ResolvedOrderSong resolves a track to its confirmed server identity in l.
func (l *SharedList) ResolvedOrderSong(t model.Track, byKey map[string]cloud.Song) (cloud.OrderSong, bool) {
	if l != nil && len(byKey) > 0 {
		for _, k := range l.TrackSongKeys(t) {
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
	return TrackOrderSong(t)
}

// OrderListDiffers reports whether tracks' relative order differs from l.Songs
// on their overlapping songs, returning the full local order if so.
func OrderListDiffers(l *SharedList, tracks []model.Track) ([]cloud.OrderSong, bool) {
	if l == nil || len(tracks) < 2 || len(l.Songs) < 2 {
		return nil, false
	}
	oldSet := make(map[string]bool, len(l.Songs))
	oldByKey := make(map[string]cloud.Song, len(l.Songs))
	for _, s := range l.Songs {
		oldSet[s.Source+"\x00"+s.Key] = true
		oldByKey[SongKeyString(s)] = s
	}
	newSet := make(map[string]bool, len(tracks))
	var full []cloud.OrderSong
	var newOverlap []cloud.OrderSong
	for _, t := range tracks {
		osong, ok := l.ResolvedOrderSong(t, oldByKey)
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

// PreserveConcurrentTrackEdits reapplies local additions, removals, and
// reorders made while a sync was in flight.
func PreserveConcurrentTrackEdits(merged []model.Track, prep, cur *model.Playlist, reverseOrder bool, trackKey func(*model.Track) string) []model.Track {
	if cur == nil {
		return merged
	}
	keyOf := trackKey
	if keyOf == nil {
		keyOf = func(t *model.Track) string { return t.IdentityKey() }
	}
	prepKeys := make(map[string]bool)
	if prep != nil {
		for i := range prep.Tracks {
			prepKeys[keyOf(&prep.Tracks[i])] = true
		}
	}
	curTracks := cur.Tracks
	if reverseOrder {
		curTracks = slices.Clone(cur.Tracks)
		slices.Reverse(curTracks)
	}
	curKeys := make(map[string]bool, len(curTracks))
	for i := range curTracks {
		curKeys[keyOf(&curTracks[i])] = true
	}
	out := make([]model.Track, 0, len(merged)+4)
	seen := make(map[string]bool, len(merged)+4)
	for _, t := range merged {
		k := keyOf(&t)
		if prepKeys[k] && !curKeys[k] {
			continue
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	for _, t := range curTracks {
		k := keyOf(&t)
		if !prepKeys[k] && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	if prep != nil {
		pos := make(map[string]int, len(prep.Tracks))
		for i, tr := range prep.Tracks {
			pos[keyOf(&tr)] = i
		}
		reordered, last := false, -1
		for _, tr := range cur.Tracks {
			if i, ok := pos[keyOf(&tr)]; ok {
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
				byKey[keyOf(&tr)] = tr
			}
			next := 0
			for _, tr := range curTracks {
				key := keyOf(&tr)
				if mergedTrack, ok := byKey[key]; ok {
					for next < len(out) && !curKeys[keyOf(&out[next])] {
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

// Plan holds state shared across the 3 phases of a library sync:
// Phase 1 (PreparePlan in SQLite), Phase 2 (ExecutePlan over network), and
// Phase 3 (CommitPlan atomic merge in SQLite).
type Plan struct {
	Parent           context.Context
	OrderUnavailable bool
	SwitchLib        bool
	Device           cloud.Device
	Replica          *Replica
	PrepLists        []model.Playlist
	ConflictedLocal  map[string]bool
	NeedAudit        bool
	PrepGen          int64
}

// NewHistory returns an empty replica that replays a long change log quickly.
func NewHistory() *Replica {
	return &Replica{songs: map[string]map[songKey]int{}, Lists: map[string]*SharedList{"likes": {Confirmed: true}}}
}

// Audit upgrades a legacy v1 replica to v2. Only Replay uses the network, and
// it does not touch the database.
type Audit struct {
	raw []byte
	r   Replica
}

// AuditReplica replays the confirmed server prefix to upgrade legacy v1
// replicas to v2 before normal sync exchange.
func AuditReplica(parent context.Context, db *sql.DB, d cloud.Device) error {
	a, err := PrepareAudit(db, d)
	if a == nil || err != nil {
		return err
	}
	if err := a.Replay(parent, d); err != nil {
		return err
	}
	return a.Save(parent, db)
}

// PrepareAudit reads the replica to upgrade, or nil when there is none.
func PrepareAudit(db *sql.DB, d cloud.Device) (*Audit, error) {
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return nil, err
	}
	a := &Audit{}
	err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&a.raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := &a.r
	if json.Unmarshal(a.raw, r) != nil {
		return nil, errors.New("本地曲库与云端不匹配")
	}
	if err := r.ValidateListMap(); err != nil {
		return nil, err
	}
	if r.Library != d.Library || r.Lists["likes"] == nil || r.Revision < 0 || r.State > ScopedReplicaVersion {
		return nil, errors.New("本地曲库与云端不匹配")
	}
	if !r.NeedsAudit() {
		return nil, nil
	}
	return a, nil
}

// Replay reads the server's history up to the replica's revision.
func (a *Audit) Replay(ctx context.Context, d cloud.Device) error {
	r := &a.r
	if r.Rejoin {
		return r.replayRejoin(ctx, d)
	}
	history := NewHistory() // each request has its own timeout
	for history.Revision < r.Revision {
		out, err := d.Exchange(ctx, cloud.Batch{After: history.Revision})
		if err != nil {
			return err
		}
		if len(out.Changes) == 0 {
			return fmt.Errorf("%w：云端历史短于本地同步版本", ErrCursorRollback)
		}
		for _, op := range out.Changes {
			if history.Revision == r.Revision {
				break
			}
			history.Apply(op)
			history.Revision++
		}
	}
	for id, l := range r.Lists {
		if l == nil {
			return fmt.Errorf("%w：本地歌单映射损坏", ErrScopeDamaged)
		}
		if l.Deleted {
			continue
		}
		if h := history.Lists[id]; h != nil {
			h.Local = l.Local
			h.Leaving = h.Deleted // its local row goes when this sync commits
			r.Lists[id] = h
		} else {
			l.Confirmed = false
			l.Songs = nil
		}
	}
	r.NeedsAuditFlag = false
	if r.Scope == nil {
		r.State = ReplicaStateVersion
	}
	return nil
}

// Save stores the upgraded replica unless the stored one changed meanwhile,
// for example because a backup was restored.
func (a *Audit) Save(ctx context.Context, db *sql.DB) error {
	data, err := json.Marshal(&a.r)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var now []byte
	if err := tx.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&now); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !bytes.Equal(now, a.raw) {
		return errors.New("本地同步记录刚有变化，请重新同步")
	}
	if _, err := tx.Exec("UPDATE cloud_state SET data=? WHERE id=1", data); err != nil {
		return err
	}
	return tx.Commit()
}

// PrepareReplica reads or initializes the replica in SQLite, captures local
// changes, and journals the pending operations before any network exchange.
func PrepareReplica(db *sql.DB, library string, choice *LibraryScope, switching bool, hooks StoreHooks) (*Replica, []model.Playlist, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return nil, nil, err
	}
	r := &Replica{Library: library, State: ReplicaStateVersion, Lists: map[string]*SharedList{"likes": {Local: LikedCollectionID, Name: "我喜欢的音乐", Confirmed: true}}}
	slot := 1
	if switching {
		slot = 2
	}
	resumed := false // retrying a switch to this same library
	var raw []byte
	err = tx.QueryRow("SELECT data FROM cloud_state WHERE id=?", slot).Scan(&raw)
	if err == nil {
		var prior *Replica
		if json.Unmarshal(raw, &prior) != nil || prior == nil {
			return nil, nil, errors.New("本地曲库与云端不匹配")
		}
		if !switching || prior.Library == library {
			r, resumed = prior, switching
		}
		if err := r.ValidateListMap(); err != nil {
			return nil, nil, err
		}
		if r.Library != library || r.Lists["likes"] == nil {
			return nil, nil, errors.New("本地曲库与云端不匹配")
		}
		r.Lists["likes"].Confirmed = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}
	if err := r.SelectScope(choice); err != nil {
		return nil, nil, err
	}
	r.QuarantinePending()
	lists, err := hooks.ReadPlaylists(tx)
	if err != nil {
		return nil, nil, err
	}
	if resumed {
		r.dropMissingLists(lists)
	} else if switching {
		if err := r.resumeListMap(tx, lists); err != nil {
			return nil, nil, err
		}
	}
	queued := make(map[string]bool, len(r.Pending))
	for _, op := range r.Pending {
		queued[op.ID] = true
	}
	r.Capture(lists)
	if resumed {
		r.dropRemovals()
	} else if r.Rejoin {
		r.keepBothSides(queued)
	}
	if err = r.SaveSlot(tx, slot); err != nil {
		return nil, nil, err
	}
	return r, lists, tx.Commit()
}

// PreparePlan runs Phase 1 of library sync in SQLite.
func PreparePlan(db *sql.DB, d cloud.Device, switchLib bool, prepGen int64, choice *LibraryScope, hooks StoreHooks) (*Plan, error) {
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		return nil, err
	}
	var raw []byte
	err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
	if err == nil {
		var r Replica
		if json.Unmarshal(raw, &r) != nil {
			return nil, errors.New("本地曲库与云端不匹配")
		}
		if err := r.ValidateListMap(); err != nil {
			return nil, err
		}
		if r.Library == d.Library {
			switchLib = false
		}
		if !switchLib && (r.Library != d.Library || r.Lists["likes"] == nil || r.Revision < 0 || r.State > ScopedReplicaVersion) {
			return nil, errors.New("本地曲库与云端不匹配")
		}
		if !switchLib && r.Reconfirm && choice == nil {
			return nil, ErrReconfirmRequired
		}
		if !switchLib && r.NeedsAudit() {
			if choice != nil {
				if err := r.SelectScope(choice); err != nil {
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
			return &Plan{
				Device:    d,
				NeedAudit: true,
				PrepGen:   prepGen,
			}, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	r, lists, err := PrepareReplica(db, d.Library, choice, switchLib, hooks)
	if err != nil {
		return nil, err
	}
	return &Plan{
		SwitchLib:       switchLib,
		Device:          d,
		Replica:         r,
		PrepLists:       lists,
		ConflictedLocal: r.CollectConflictedLists(),
		PrepGen:         prepGen,
	}, nil
}

// ExecutePlan runs Phase 2 of library sync (network exchange off the DB writer).
func ExecutePlan(parent context.Context, plan *Plan) error {
	plan.Parent = parent
	if err := parent.Err(); err != nil {
		return err
	}
	// No limit for the whole run: a first sync may need hundreds of requests.
	// Each request has its own timeout and every page must make progress.
	ctx := parent

	d := plan.Device
	if plan.SwitchLib {
		// Check authorization before transmitting any local changes.
		if _, err := d.Exchange(ctx, cloud.Batch{}); err != nil {
			return err
		}
	}
	r := plan.Replica
	if r.ScopeChoice() == ScopeNeither {
		if plan.SwitchLib {
			return nil
		}
		_, err := d.Exchange(ctx, cloud.Batch{After: r.Revision})
		return err
	}
	defer r.HoldPaused()()
	r.songs = make(map[string]map[songKey]int)
	defer func() { r.songs = nil }()
	cursor := r.StartCursor()
	awaiting := make(map[string]bool, len(r.Pending))
	for _, op := range r.Pending {
		awaiting[op.ID] = true
	}
	r.quotaFull = false
	for {
		uploads := r.Pending
		if r.quotaFull {
			uploads = nil
		}
		n := min(100, len(uploads))
		before := cursor.Changes
		out, err := d.Exchange(ctx, cloud.Batch{After: cursor.Changes, Changes: uploads[:n]})
		if n > 0 && errors.Is(err, cloud.ErrStorageFull) {
			r.quotaFull = true
			continue
		}
		if err != nil {
			return err
		}
		for i, op := range out.Changes {
			likes := op.List == "likes"
			if !r.ScopeChoice().Allows(likes) || before+int64(i)+1 <= r.Cursor(likes).Changes {
				continue
			}
			r.Apply(op)
			delete(awaiting, op.ID)
		}
		r.Pending = r.Pending[n:]
		left := len(uploads) - n
		cursor.Changes = out.After
		if out.After == before && len(out.Changes) == 0 {
			if left == 0 {
				break
			}
			return errors.New("同步没有进展，请稍后重试")
		}
		if left == 0 && len(out.Changes) < 100 {
			break
		}
	}
	if r.quotaFull {
		// Operations another device already confirmed need no second upload.
		r.Pending = slices.DeleteFunc(r.Pending, func(op cloud.Change) bool { return !awaiting[op.ID] })
	} else if len(awaiting) > 0 {
		return errors.New("云端尚未确认本地更改")
	}
	for {
		uploads := r.PendingOrders
		if r.quotaFull {
			uploads = nil
		}
		n := orderBatchLen(uploads)
		before := cursor.Orders
		var batch []cloud.OrderUpdate
		if n > 0 {
			batch = uploads[:n]
		}
		orderOut, supported, err := d.ExchangeOrder(ctx, cloud.OrderBatch{After: cursor.Orders, Updates: batch})
		if n > 0 && errors.Is(err, cloud.ErrStorageFull) {
			r.quotaFull = true
			continue
		}
		if err != nil {
			return err
		}
		if !supported {
			plan.OrderUnavailable = true
			break
		}
		for _, rec := range orderOut.Records {
			likes := rec.List == "likes"
			if !r.ScopeChoice().Allows(likes) || r.Scope != nil && rec.Version <= r.Cursor(likes).Orders {
				continue
			}
			if l := r.Lists[rec.List]; l != nil && !l.Deleted {
				ReorderSharedList(l, rec.Songs)
				if r.reordered == nil {
					r.reordered = map[string]map[string]bool{}
				}
				named := make(map[string]bool, len(rec.Songs))
				for _, s := range rec.Songs {
					named[SongKeyString(cloud.Song{Source: s.Source, Key: s.Key})] = true
				}
				r.reordered[rec.List] = named
			}
		}
		r.PendingOrders = r.PendingOrders[n:]
		left := len(uploads) - n
		cursor.Orders = orderOut.After
		if orderOut.After == before && len(orderOut.Records) == 0 {
			if left == 0 {
				break
			}
			return errors.New("顺序同步没有进展，请稍后重试")
		}
		if left == 0 && len(orderOut.Records) < 100 {
			break
		}
		if n == 0 && orderOut.After <= before {
			return errors.New("顺序同步没有进展，请稍后重试")
		}
	}
	if cursor.Changes < r.Revision || !plan.OrderUnavailable && cursor.Orders < r.OrderRevision {
		return ErrCursorRollback
	}
	r.AdvanceScope(cursor, !plan.OrderUnavailable)
	return nil
}

// SaveConflictCopyTx persists a conflict copy inside an existing transaction.
func SaveConflictCopyTx(tx *sql.Tx, listID, name, reason string, tracks []model.Track, clean func(model.Track) model.Track) error {
	if len(tracks) == 0 && name == "" {
		return nil
	}
	safe := tracks
	if clean != nil {
		safe = make([]model.Track, len(tracks))
		for i, t := range tracks {
			safe[i] = clean(t)
		}
	}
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

// ListConflictCopies lists preserved local conflict copies newest-first.
func ListConflictCopies(db *sql.DB) ([]ConflictCopy, error) {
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
	var out []ConflictCopy
	for rows.Next() {
		var c ConflictCopy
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

// RestoreConflictCopyTx recreates a conflict copy as a new local playlist and
// removes the conflict copy record atomically.
func RestoreConflictCopyTx(db *sql.DB, copyID string, hooks StoreHooks) ([]model.Playlist, error) {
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
		b, err := json.Marshal(hooks.cleanTrack(t))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", pid, hooks.trackKey(&t), b); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec("DELETE FROM conflict_copies WHERE id=?", copyID); err != nil {
		return nil, err
	}
	lists, err := hooks.ReadPlaylists(tx)
	if err != nil {
		return nil, err
	}
	return lists, tx.Commit()
}

// ResetReplicaState clears all rows from cloud_state.
func ResetReplicaState(db *sql.DB) error {
	_, err := db.Exec("DELETE FROM cloud_state")
	return err
}

// cloneForCount returns a shallow-safe deep copy of the fields mutated by
// Capture and HoldPaused so PendingCountFromLists does not mutate the receiver.
func (r *Replica) cloneForCount() *Replica {
	cp := *r
	if r.Scope != nil {
		sc := *r.Scope
		cp.Scope = &sc
	}
	cp.Lists = make(map[string]*SharedList, len(r.Lists))
	for k, l := range r.Lists {
		if l == nil {
			continue
		}
		lcp := *l
		lcp.Songs = slices.Clone(l.Songs)
		if l.LegacyKeys != nil {
			lcp.LegacyKeys = make(map[string]string, len(l.LegacyKeys))
			for lk, lv := range l.LegacyKeys {
				lcp.LegacyKeys[lk] = lv
			}
		}
		cp.Lists[k] = &lcp
	}
	cp.Pending = slices.Clone(r.Pending)
	cp.PendingOrders = slices.Clone(r.PendingOrders)
	cp.Blocked = slices.Clone(r.Blocked)
	cp.songs = nil
	cp.reordered = nil
	return &cp
}

// PendingCountFromLists computes the number of active pending changes and
// order updates against an already-loaded playlist snapshot without re-reading
// SQLite. The receiver is not mutated.
func (r *Replica) PendingCountFromLists(lists []model.Playlist) int {
	if r == nil {
		return 0
	}
	if err := r.ValidateListMap(); err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	cp := r.cloneForCount()
	cp.Capture(lists)
	cp.HoldPaused()
	return len(cp.Pending) + len(cp.PendingOrders)
}

// PendingSyncCount returns the number of active pending changes and order
// updates that would be uploaded on the next sync.
func PendingSyncCount(db *sql.DB, hooks StoreHooks) int {
	var raw []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw); err != nil {
		return 0
	}
	var r Replica
	if json.Unmarshal(raw, &r) != nil {
		return 0
	}
	if err := r.ValidateListMap(); err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	tx, err := db.Begin()
	if err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	lists, err := hooks.ReadPlaylists(tx)
	_ = tx.Rollback()
	if err != nil {
		return len(r.Pending) + len(r.PendingOrders)
	}
	r.Capture(lists)
	r.HoldPaused()
	return len(r.Pending) + len(r.PendingOrders)
}

// withPending returns the lists as they look with this device's own pending
// changes, leaving the confirmed lists untouched.
func (r *Replica) withPending() map[string]*SharedList {
	p := Replica{Lists: make(map[string]*SharedList, len(r.Lists))}
	for id, l := range r.Lists {
		cp := *l
		cp.Songs = slices.Clone(l.Songs)
		p.Lists[id] = &cp
	}
	for _, op := range r.Pending {
		if p.Lists[op.List] != nil {
			p.Apply(op)
		}
	}
	return p.Lists
}

func tracksUnchanged(localOrder, final []model.Track, from []int, importedPlaylist bool, hooks StoreHooks) bool {
	if len(localOrder) != len(final) {
		return false
	}
	if importedPlaylist && from != nil && len(from) != len(final) {
		return false
	}
	for i := range final {
		if importedPlaylist && from != nil && from[i] != i {
			return false
		}
		a, b := &localOrder[i], &final[i]
		if hooks.trackKey(a) != hooks.trackKey(b) {
			return false
		}
		if a.Name != b.Name || a.SourceID != b.SourceID || a.SourceKey != b.SourceKey ||
			a.LocalPath != b.LocalPath || a.CustomLyrics != b.CustomLyrics || a.PinnedSource != b.PinnedSource {
			return false
		}
	}
	return true
}

func insertPlaylistEntries(tx *sql.Tx, playlist int64, final []model.Track, from []int, oldSeqs []int64, localLen int, importedPlaylist bool, moved map[int64]int64, hooks StoreHooks) error {
	query := "INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING"
	if importedPlaylist {
		query = "INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,1)"
	}
	stmt, err := tx.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, t := range final {
		raw, err := json.Marshal(hooks.cleanTrack(t))
		if err != nil {
			return err
		}
		res, err := stmt.Exec(playlist, hooks.trackKey(&t), raw)
		if err != nil {
			return err
		}
		if importedPlaylist && i < len(from) && from[i] >= 0 && len(oldSeqs) == localLen && from[i] < len(oldSeqs) {
			newSeq, err := res.LastInsertId()
			if err != nil {
				return err
			}
			moved[oldSeqs[from[i]]] = newSeq
		}
	}
	return nil
}

// CommitPlan runs Phase 3 of library sync (atomic SQLite merge and cursor advance).
func CommitPlan(db *sql.DB, plan *Plan, concurrentEdits bool, hooks StoreHooks) ([]model.Playlist, error) {
	r := plan.Replica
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
	for i := range plan.PrepLists {
		prepByLocal[plan.PrepLists[i].ID] = &plan.PrepLists[i]
	}
	curByLocal := prepByLocal
	if concurrentEdits {
		curLists, err := hooks.ReadPlaylists(tx)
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
	blockedHere := map[string][]BlockedChange{}
	for _, b := range r.Blocked {
		blockedHere[b.List] = append(blockedHere[b.List], b)
	}

	views := r.Lists
	if r.quotaFull {
		views = r.withPending()
	}
	for id, l := range r.Lists {
		if !r.ScopeChoice().Allows(id == "likes") {
			continue
		}
		wanted := views[id]
		if !l.Deleted && wanted.Deleted {
			continue // deleted here, not yet accepted by the server
		}
		if l.Deleted {
			if pl := curByLocal[l.Local]; pl != nil {
				changedDuringFlight := false
				if concurrentEdits {
					if prep := prepByLocal[l.Local]; prep == nil || prep.Name != pl.Name || !slices.EqualFunc(prep.Tracks, pl.Tracks, func(x, y model.Track) bool { return hooks.trackKey(&x) == hooks.trackKey(&y) }) {
						changedDuringFlight = true
					}
				}
				if plan.ConflictedLocal[id] || changedDuringFlight {
					if err := SaveConflictCopyTx(tx, id, pl.Name, "歌单在另一台设备被删除，已保留本地编辑副本", pl.Tracks, hooks.CleanTrack); err != nil {
						return nil, err
					}
				}
			}
			if _, err = tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", l.Local); err != nil {
				return nil, err
			}
			l.Local, l.Leaving = 0, false
			continue
		}
		if !l.Confirmed && id != "likes" {
			continue
		}
		if concurrentEdits && l.Local > 0 && curByLocal[l.Local] == nil {
			continue
		}
		newlyCreated := l.Local == 0
		if newlyCreated {
			x, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", l.Name)
			if err != nil {
				return nil, err
			}
			if l.Local, err = x.LastInsertId(); err != nil {
				return nil, err
			}
		} else if !blockedRename[id] && l.Local > 0 {
			targetName := wanted.Name
			if concurrentEdits {
				if cur, prep := curByLocal[l.Local], prepByLocal[l.Local]; cur != nil && prep != nil && cur.Name != prep.Name {
					targetName = cur.Name
				}
			}
			if cur := curByLocal[l.Local]; cur == nil || cur.Name != targetName {
				if _, err = tx.Exec("UPDATE playlists SET name=? WHERE id=? AND id>0", targetName, l.Local); err != nil {
					return nil, err
				}
			}
		}
		importedPlaylist := false
		if hooks.IsImportedPlaylist != nil {
			if yes, ierr := hooks.IsImportedPlaylist(tx, l.Local); ierr == nil && yes {
				importedPlaylist = true
			}
		}
		var localOrder []model.Track
		if pl := curByLocal[l.Local]; pl != nil {
			localOrder = pl.Tracks
			if l.Local < 0 {
				localOrder = slices.Clone(pl.Tracks)
				slices.Reverse(localOrder)
			}
		}
		view := wanted
		if plan.OrderUnavailable || r.quotaFull {
			for _, u := range r.PendingOrders {
				if u.List == id {
					projected := *view
					ReorderSharedList(&projected, u.Songs)
					view = &projected
				}
			}
		}
		if slices.ContainsFunc(blockedHere[id], func(b BlockedChange) bool { return b.Kind == "order" }) {
			// The order could not be sent: keep the listener's own.
			projected := *wanted
			projected.alignTo(localOrder)
			view = &projected
		}
		final := view.MergePlaylistSongs(localOrder, blockedHere[id])
		if concurrentEdits {
			final = PreserveConcurrentTrackEdits(final, prepByLocal[l.Local], curByLocal[l.Local], l.Local < 0, hooks.trackKey)
		}
		var from []int
		if importedPlaylist && hooks.MergeImportedOrder != nil {
			var ordered func(model.Track) bool // nil: the server's order did not change
			if named := r.reordered[id]; named != nil {
				ordered = func(t model.Track) bool {
					return slices.ContainsFunc(l.TrackSongKeys(t), func(k string) bool { return named[k] })
				}
			}
			final, from = hooks.MergeImportedOrder(localOrder, wanted.goneFrom(localOrder, final, hooks), final, ordered)
			if !concurrentEdits {
				// The kept local order is what the next sync compares with.
				l.alignTo(final)
			}
		}
		if !newlyCreated && curByLocal[l.Local] != nil && tracksUnchanged(localOrder, final, from, importedPlaylist, hooks) {
			continue
		}
		var oldSeqs []int64 // of the rows of localOrder
		if importedPlaylist && !newlyCreated {
			if oldSeqs, err = entrySeqs(tx, l.Local); err != nil {
				return nil, err
			}
		}
		moved := make(map[int64]int64, len(oldSeqs))
		if !newlyCreated {
			if _, err = tx.Exec("DELETE FROM entries WHERE playlist=?", l.Local); err != nil {
				return nil, err
			}
		}
		if len(final) > 0 {
			if err := insertPlaylistEntries(tx, l.Local, final, from, oldSeqs, len(localOrder), importedPlaylist, moved, hooks); err != nil {
				return nil, err
			}
		}
		if importedPlaylist && hooks.RelinkImportedSeq != nil {
			if err := hooks.RelinkImportedSeq(tx, l.Local, moved); err != nil {
				return nil, err
			}
		}
	}

	if len(r.Blocked) > 0 {
		blockedAddKeys := make(map[string]map[string]bool)
		for _, b := range r.Blocked {
			if b.Kind != "add" || !r.ScopeChoice().Allows(b.List == "likes") {
				continue
			}
			l := r.Lists[b.List]
			if l == nil || l.Deleted {
				continue
			}
			set := blockedAddKeys[b.List]
			if set == nil {
				set = make(map[string]bool)
				blockedAddKeys[b.List] = set
			}
			set[SongKeyString(cloud.Song{Source: b.Source, Key: b.Key})] = true
		}
		listSongSet := make(map[string]map[string]bool, len(blockedAddKeys))
		resolvedBlocked := make(map[string]map[string]bool)
		for listID, bSet := range blockedAddKeys {
			l := r.Lists[listID]
			songSet := make(map[string]bool, len(l.Songs))
			for _, s := range l.Songs {
				songSet[SongKeyString(s)] = true
			}
			listSongSet[listID] = songSet
			needTrackScan := false
			for bk := range bSet {
				if !songSet[bk] {
					needTrackScan = true
					break
				}
			}
			if !needTrackScan {
				continue
			}
			if pl := curByLocal[l.Local]; pl != nil {
				for i := range pl.Tracks {
					keys := l.TrackSongKeys(pl.Tracks[i])
					inServer := false
					for _, k := range keys {
						if songSet[k] {
							inServer = true
							break
						}
					}
					if !inServer {
						continue
					}
					for _, k := range keys {
						if bSet[k] {
							if resolvedBlocked[listID] == nil {
								resolvedBlocked[listID] = make(map[string]bool)
							}
							resolvedBlocked[listID][k] = true
						}
					}
				}
			}
		}
		r.Blocked = slices.DeleteFunc(r.Blocked, func(b BlockedChange) bool {
			if !r.ScopeChoice().Allows(b.List == "likes") {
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
			bk := SongKeyString(cloud.Song{Source: b.Source, Key: b.Key})
			return listSongSet[b.List][bk] || resolvedBlocked[b.List][bk]
		})
	}
	if plan.SwitchLib {
		if err := saveListMap(tx); err != nil {
			return nil, err
		}
		if _, err = tx.Exec("DELETE FROM cloud_state WHERE id=2"); err != nil {
			return nil, err
		}
	}
	r.Reconfirm, r.Rejoin = false, false
	if err = r.Save(tx); err != nil {
		return nil, err
	}
	updated, err := hooks.ReadPlaylists(tx)
	if err != nil {
		return nil, err
	}
	if plan.Parent != nil && plan.Parent.Err() != nil {
		return nil, plan.Parent.Err()
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	defer r.HoldPaused()()
	if waiting := len(r.Pending) + len(r.PendingOrders); r.quotaFull && waiting > 0 {
		return updated, &SyncBlockedError{Count: waiting, Reason: "私人云容量已满，其他设备的更新已正常收取。删除歌曲不会腾出空间，请联系管理员调高容量"}
	}
	if len(r.Blocked) > 0 {
		return updated, &SyncBlockedError{Count: len(r.Blocked), Reason: r.Blocked[0].Reason}
	}
	return updated, nil
}

// SyncLibrary runs audit, prepare, network exchange, and commit synchronously.
func SyncLibrary(parent context.Context, db *sql.DB, d cloud.Device, hooks StoreHooks) ([]model.Playlist, *Plan, error) {
	if err := AuditReplica(parent, db, d); err != nil {
		return nil, nil, err
	}
	plan, err := PreparePlan(db, d, false, 0, nil, hooks)
	if err != nil {
		return nil, nil, err
	}
	if err := ExecutePlan(parent, plan); err != nil {
		return nil, plan, err
	}
	lists, err := CommitPlan(db, plan, false, hooks)
	return lists, plan, err
}

// SwitchLibrary binds the local SQLite database to a new remote library d.
func SwitchLibrary(parent context.Context, db *sql.DB, d cloud.Device, hooks StoreHooks) ([]model.Playlist, *Plan, error) {
	plan, err := PreparePlan(db, d, true, 0, nil, hooks)
	if err != nil {
		return nil, nil, err
	}
	if plan.NeedAudit {
		return SyncLibrary(parent, db, d, hooks)
	}
	if err := ExecutePlan(parent, plan); err != nil {
		return nil, plan, err
	}
	lists, err := CommitPlan(db, plan, false, hooks)
	return lists, plan, err
}
