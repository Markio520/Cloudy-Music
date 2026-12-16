package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"slices"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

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
}
type blockedChange struct {
	Kind   string
	List   string
	Source string
	Key    string
	Title  string
	Reason string
	// Sticky marks a change that was already in an old Pending queue: it has
	// no current local row to keep it company, so it is not pruned.
	Sticky bool
}
type sharedList struct {
	Local   int64
	Name    string
	Songs   []cloud.Song
	Deleted bool
}

func shareSong(t model.Track) cloud.Song {
	s := cloud.Song{Source: t.SourceID, Key: t.SourceKey, Title: t.Name, Album: t.Album.Name, Artist: t.ArtistNames(), Duration: t.Duration}
	if t.LocalPath != "" || s.Source == "" || s.Key == "" {
		// Device-local files retain an opaque key, never a path or file URL.
		s.Source = "device-file"
		s.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(t.LocalPath+"\x00"+t.Name)))
	}
	return s
}
func sameSharedSong(a, b cloud.Song) bool { return a.Source == b.Source && a.Key == b.Key }
func songIndex(songs []cloud.Song, s cloud.Song) int {
	return slices.IndexFunc(songs, func(x cloud.Song) bool { return sameSharedSong(x, s) })
}
func (r *replica) apply(c cloud.Change) {
	l := r.Lists[c.List]
	if l == nil {
		if c.Kind == "create" {
			r.Lists[c.List] = &sharedList{Name: c.Name}
		}
		return
	}
	if l.Deleted {
		return
	}
	switch c.Kind {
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
			return
		}
	}
	r.Blocked = append(r.Blocked, blockedChange{Kind: c.Kind, List: c.List, Source: c.Song.Source, Key: c.Song.Key, Title: c.Song.Title, Reason: err.Error()})
}

func (r *replica) queue(kind, id, name string, s cloud.Song) {
	c := cloud.Change{ID: cloud.ID(), Kind: kind, List: id, Name: name, Song: s}
	if err := cloud.ValidateChange(c); err != nil {
		r.block(c, err)
		return
	}
	r.Pending = append(r.Pending, c)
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
			for i := range r.Blocked {
				if r.Blocked[i].Source == op.Song.Source && r.Blocked[i].Key == op.Song.Key && r.Blocked[i].Kind == op.Kind {
					r.Blocked[i].Sticky = true
				}
			}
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
	before := r.Lists
	r.Lists = make(map[string]*sharedList)
	for k, l := range before {
		cp := *l
		cp.Songs = slices.Clone(l.Songs)
		r.Lists[k] = &cp
	}
	for _, op := range r.Pending {
		r.apply(op)
	}
	seen := map[string]bool{}
	for _, pl := range lists {
		if pl.ID == recentCollection {
			continue
		}
		id := ""
		for k, l := range r.Lists {
			if l.Local == pl.ID && !l.Deleted {
				id = k
				break
			}
		}
		if id == "" {
			id = cloud.ID()
			r.queue("create", id, pl.Name, cloud.Song{})
			before[id] = &sharedList{Local: pl.ID, Name: pl.Name}
			r.Lists[id] = before[id]
		}
		seen[id] = true
		old := r.Lists[id]
		if old.Name != pl.Name && pl.ID > 0 {
			r.queue("rename", id, pl.Name, cloud.Song{})
		}
		tracks := pl.Tracks
		if pl.ID == likedCollection {
			tracks = slices.Clone(tracks)
			slices.Reverse(tracks)
		}
		var now []cloud.Song
		for _, t := range tracks {
			s := shareSong(t)
			now = append(now, s)
			if songIndex(old.Songs, s) < 0 {
				r.queue("add", id, "", s)
			}
		}
		for _, s := range old.Songs {
			if songIndex(now, s) < 0 {
				r.queue("remove", id, "", s)
			}
		}
	}
	for k, l := range r.Lists {
		if !l.Deleted && !seen[k] && l.Local > 0 {
			r.queue("delete", k, "", cloud.Song{})
		}
	}
	live := map[[2]string]bool{}
	for _, pl := range lists {
		for _, t := range pl.Tracks {
			s := shareSong(t)
			live[[2]string{s.Source, s.Key}] = true
		}
	}
	kept := r.Blocked[:0]
	for _, b := range r.Blocked {
		if b.Sticky || live[[2]string{b.Source, b.Key}] {
			kept = append(kept, b)
		}
	}
	r.Blocked = kept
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
	r := &replica{Library: library, Lists: map[string]*sharedList{"likes": {Local: likedCollection, Name: "我喜欢的音乐"}}}
	var raw []byte
	err = tx.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw)
	if err == nil {
		if json.Unmarshal(raw, &r) != nil || r == nil || r.Library != library || r.Lists["likes"] == nil {
			return nil, nil, errors.New("本地曲库与云端不匹配")
		}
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

// syncLibrary runs only on the serialized library worker. Network operations
// hold no SQLite transaction. The final merge and cursor advance are atomic.
func syncLibrary(db *sql.DB, d cloud.Device) ([]model.Playlist, error) {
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
	local := map[[2]string]model.Track{}
	for _, pl := range lists {
		for _, t := range pl.Tracks {
			s := shareSong(t)
			local[[2]string{s.Source, s.Key}] = t
		}
	}
	blockedKey := map[[2]string]bool{}
	for _, b := range r.Blocked {
		blockedKey[[2]string{b.Source, b.Key}] = true
	}
	for _, l := range r.Lists {
		if l.Deleted {
			if _, err = tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", l.Local); err != nil {
				return nil, err
			}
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
		} else {
			if _, err = tx.Exec("UPDATE playlists SET name=? WHERE id=?", l.Name, l.Local); err != nil {
				return nil, err
			}
		}
		if _, err = tx.Exec("DELETE FROM entries WHERE playlist=?", l.Local); err != nil {
			return nil, err
		}
		for _, s := range l.Songs {
			t, ok := local[[2]string{s.Source, s.Key}]
			if !ok {
				t = model.Track{ID: customsource.GlobalID(s.Source, s.Key), SourceID: s.Source, SourceKey: s.Key, Name: s.Title, Duration: s.Duration, Album: model.Album{Name: s.Album}, Artists: []model.Artist{{Name: s.Artist}}, Candidates: []customsource.Candidate{{SourceID: s.Source, Key: s.Key}}, PinnedSource: s.Source}
			}
			raw, err := json.Marshal(persistentTrack(t))
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", l.Local, historyKey(&t), raw); err != nil {
				return nil, err
			}
		}
		// A blocked local record is not part of the shared replica: put it
		// back with its local metadata so the library does not lose it.
		for _, pl := range lists {
			if pl.ID != l.Local {
				continue
			}
			for _, t := range pl.Tracks {
				s := shareSong(t)
				if !blockedKey[[2]string{s.Source, s.Key}] || songIndex(l.Songs, s) >= 0 {
					continue
				}
				raw, err := json.Marshal(persistentTrack(t))
				if err != nil {
					return nil, err
				}
				if _, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", l.Local, historyKey(&t), raw); err != nil {
					return nil, err
				}
			}
		}
	}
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
