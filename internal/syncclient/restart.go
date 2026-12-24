package syncclient

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// RestartReplica makes the next sync start over instead of continuing from a
// position the server no longer knows, usually after it restored an older
// backup. Only the links between local and cloud playlists and the removals not
// uploaded yet are kept. The next sync reads the whole history and merges both
// sides, without removing anything on either.
func RestartReplica(db *sql.DB, library string, hooks StoreHooks) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	if err := tx.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw); err != nil {
		return err
	}
	var old Replica
	if json.Unmarshal(raw, &old) != nil {
		return errors.New("本地曲库与云端不匹配")
	}
	if err := old.ValidateListMap(); err != nil {
		return err
	}
	if old.Library != library || old.Lists["likes"] == nil {
		return errors.New("本地曲库与云端不匹配")
	}
	lists, err := hooks.ReadPlaylists(tx)
	if err != nil {
		return err
	}
	if !old.NeedsAudit() {
		old.Capture(lists)
	}
	here := make(map[int64]bool, len(lists))
	for _, pl := range lists {
		here[pl.ID] = true
	}

	r := &Replica{Library: library, State: ReplicaStateVersion, NeedsAuditFlag: true, Rejoin: true, Reconfirm: old.Reconfirm, Lists: map[string]*SharedList{}}
	if old.Scope != nil {
		r.State, r.Scope = ScopedReplicaVersion, &ScopeState{Choice: old.Scope.Choice}
	}
	for id, l := range old.Lists {
		if id == "likes" || !l.Deleted && l.Local > 0 && here[l.Local] {
			r.Lists[id] = &SharedList{Local: l.Local, Name: l.Name, Confirmed: id == "likes", LegacyKeys: l.LegacyKeys}
		}
	}
	for _, op := range old.Pending {
		if op.Kind == "remove" || op.Kind == "delete" {
			r.Pending = append(r.Pending, op)
		}
	}
	if err := r.Save(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// replayRejoin reads the whole server history as the confirmed state. A paused
// category keeps an empty state at position zero, so turning it on later merges
// it the same way.
func (r *Replica) replayRejoin(ctx context.Context, d cloud.Device) error {
	history := NewHistory()
	for {
		out, err := d.Exchange(ctx, cloud.Batch{After: history.Revision})
		if err != nil {
			return err
		}
		if len(out.Changes) == 0 {
			break
		}
		if out.After <= history.Revision {
			return errors.New("同步没有进展，请稍后重试")
		}
		for _, op := range out.Changes {
			history.Apply(op)
		}
		history.Revision = out.After
	}
	scope := r.ScopeChoice()
	for id, h := range history.Lists {
		l := r.Lists[id]
		switch {
		case h.Deleted:
			// Still here: it goes up again as a new playlist.
			delete(r.Lists, id)
		case !scope.Allows(id == "likes"):
		case l != nil:
			l.Confirmed, l.Songs = true, h.Songs
			if id != "likes" {
				l.Name = h.Name
			}
		default:
			r.Lists[id] = h
		}
	}
	r.NeedsAuditFlag = false
	at := CategoryCursor{Changes: history.Revision}
	if r.Scope == nil {
		r.Revision = at.Changes
		return nil
	}
	if scope.Allows(true) {
		r.Scope.Likes = at
	}
	if scope.Allows(false) {
		r.Scope.Playlists = at
	}
	r.Revision = max(r.Scope.Likes.Changes, r.Scope.Playlists.Changes)
	return nil
}

// keepBothSides takes back the removals Capture has just queued because a song
// is only in the cloud: when starting over that song comes here instead. Those
// queued before (by ID) are the listener's own.
func (r *Replica) keepBothSides(queued map[string]bool) {
	key := func(op cloud.Change) string { return op.List + "\x00" + SongKeyString(op.Song) }
	fresh := map[string]bool{}
	for _, op := range r.Pending {
		if op.Kind == "remove" && !queued[op.ID] {
			fresh[key(op)] = true
		}
	}
	kept := r.Pending[:0]
	for _, op := range r.Pending {
		// An earlier attempt may have queued a song that was removed here since.
		if (op.Kind == "add" || op.Kind == "remove" && !queued[op.ID]) && fresh[key(op)] {
			continue
		}
		kept = append(kept, op)
	}
	r.Pending = kept
}
