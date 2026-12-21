package syncclient

import (
	"database/sql"
	"encoding/json"
	"errors"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// LibraryScope controls which categories (likes, playlists) participate in
// private-cloud sync. Zero is deliberately invalid on disk: damaged
// preferences must not opt in.
type LibraryScope uint8

const (
	ScopeBoth LibraryScope = iota + 1
	ScopeLikes
	ScopePlaylists
	ScopeNeither
	ScopedReplicaVersion = 3
)

// Allows reports whether the given category (likes=true or playlists=false) is
// enabled in scope s.
func (s LibraryScope) Allows(likes bool) bool {
	return s == ScopeBoth || likes && s == ScopeLikes || !likes && s == ScopePlaylists
}

// Label returns a user-facing Chinese label for the scope.
func (s LibraryScope) Label() string {
	switch s {
	case ScopeLikes:
		return "仅收藏"
	case ScopePlaylists:
		return "仅歌单"
	case ScopeNeither:
		return "收藏和歌单均不同步"
	default:
		return "收藏和歌单"
	}
}

// SelectedScope maps likes/playlists boolean toggles to a LibraryScope value.
func SelectedScope(likes, lists bool) LibraryScope {
	switch {
	case likes && lists:
		return ScopeBoth
	case likes:
		return ScopeLikes
	case lists:
		return ScopePlaylists
	default:
		return ScopeNeither
	}
}

// CategoryCursor tracks change and order revisions for one sync category.
type CategoryCursor struct{ Changes, Orders int64 }

// ScopeState persists per-category sync cursors when a partial scope is active.
type ScopeState struct {
	Choice           LibraryScope
	Likes, Playlists CategoryCursor
}

// NeedsAudit reports whether r requires a one-time server history audit.
func (r *Replica) NeedsAudit() bool { return r.State < ReplicaStateVersion || r.NeedsAuditFlag }

// ScopeChoice returns the active sync scope, defaulting to ScopeBoth for v2 replicas.
func (r *Replica) ScopeChoice() LibraryScope {
	if r.Scope == nil {
		return ScopeBoth
	}
	return r.Scope.Choice
}

// CheckScope validates the consistency of r.Scope against r.Revision and r.OrderRevision.
func (r *Replica) CheckScope() error {
	invalid := errors.New("本地同步范围记录损坏，已停止同步")
	if r.Scope == nil {
		if r.State >= ScopedReplicaVersion {
			return invalid
		}
		return nil
	}
	s := r.Scope
	if r.State != ScopedReplicaVersion || s.Choice < ScopeBoth || s.Choice > ScopeNeither ||
		min(s.Likes.Changes, s.Playlists.Changes, s.Likes.Orders, s.Playlists.Orders) < 0 ||
		max(s.Likes.Changes, s.Playlists.Changes) != r.Revision || max(s.Likes.Orders, s.Playlists.Orders) != r.OrderRevision {
		return invalid
	}
	return nil
}

// SelectScope updates r's active sync scope, initializing per-category cursors
// when transitioning from an unscoped v2 replica.
func (r *Replica) SelectScope(choice *LibraryScope) error {
	if err := r.CheckScope(); err != nil {
		return err
	}
	if choice == nil || *choice == r.ScopeChoice() {
		return nil
	}
	if r.Scope == nil {
		r.NeedsAuditFlag = r.NeedsAudit()
		c := CategoryCursor{r.Revision, r.OrderRevision}
		r.Scope = &ScopeState{Likes: c, Playlists: c}
		r.State = ScopedReplicaVersion
	}
	r.Scope.Choice = *choice
	return r.CheckScope()
}

// Cursor returns the change/order cursor for likes (true) or playlists (false).
func (r *Replica) Cursor(likes bool) CategoryCursor {
	if r.Scope == nil {
		return CategoryCursor{r.Revision, r.OrderRevision}
	}
	if likes {
		return r.Scope.Likes
	}
	return r.Scope.Playlists
}

// StartCursor returns the earliest cursor needed to fetch changes for the active scope.
func (r *Replica) StartCursor() CategoryCursor {
	a, b := r.Cursor(true), r.Cursor(false)
	switch r.ScopeChoice() {
	case ScopeLikes:
		return a
	case ScopePlaylists:
		return b
	default:
		return CategoryCursor{min(a.Changes, b.Changes), min(a.Orders, b.Orders)}
	}
}

// AdvanceScope advances only the categories enabled in the active scope.
func (r *Replica) AdvanceScope(c CategoryCursor, ordersSupported bool) {
	if !ordersSupported && r.Scope != nil {
		// A legacy server can acknowledge main changes but cannot confirm order.
		if r.ScopeChoice().Allows(true) {
			r.Scope.Likes.Changes = c.Changes
		}
		if r.ScopeChoice().Allows(false) {
			r.Scope.Playlists.Changes = c.Changes
		}
		r.Revision = max(r.Scope.Likes.Changes, r.Scope.Playlists.Changes)
		return
	}
	if r.Scope == nil || r.ScopeChoice() == ScopeBoth {
		// Once both categories have caught up the v2 representation is exact.
		r.State, r.Scope = ReplicaStateVersion, nil
		r.Revision, r.OrderRevision = c.Changes, c.Orders
		return
	}
	if r.ScopeChoice() == ScopeLikes {
		r.Scope.Likes = c
	}
	if r.ScopeChoice() == ScopePlaylists {
		r.Scope.Playlists = c
	}
	r.Revision = max(r.Scope.Likes.Changes, r.Scope.Playlists.Changes)
	r.OrderRevision = max(r.Scope.Likes.Orders, r.Scope.Playlists.Orders)
}

// SplitScope partitions values into active (allowed by s) and held (paused by s).
func SplitScope[T any](s LibraryScope, values []T, list func(T) string) (active, held []T) {
	for _, v := range values {
		if s.Allows(list(v) == "likes") {
			active = append(active, v)
		} else {
			held = append(held, v)
		}
	}
	return
}

// HoldPaused temporarily removes paused-category pending/blocked work from r
// and returns a restore closure that re-attaches them unchanged.
func (r *Replica) HoldPaused() func() {
	s := r.ScopeChoice()
	if s == ScopeBoth {
		return func() {}
	}
	var ops []cloud.Change
	var orders []cloud.OrderUpdate
	var blocked []BlockedChange
	r.Pending, ops = SplitScope(s, r.Pending, func(v cloud.Change) string { return v.List })
	r.PendingOrders, orders = SplitScope(s, r.PendingOrders, func(v cloud.OrderUpdate) string { return v.List })
	r.Blocked, blocked = SplitScope(s, r.Blocked, func(v BlockedChange) string { return v.List })
	return func() {
		r.Pending = append(r.Pending, ops...)
		r.PendingOrders = append(r.PendingOrders, orders...)
		r.Blocked = append(r.Blocked, blocked...)
	}
}

// ReadLibraryScope reads the bound library ID and active scope from cloud_state.
func ReadLibraryScope(db *sql.DB) (string, LibraryScope) {
	lib, scope, _ := ReadScopeState(db)
	return lib, scope
}

// ReadScopeState reads the bound library ID, active scope, and reconfirm flag
// from cloud_state.
func ReadScopeState(db *sql.DB) (string, LibraryScope, bool) {
	var raw []byte
	var r Replica
	if db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw) != nil || json.Unmarshal(raw, &r) != nil || r.CheckScope() != nil {
		return "", ScopeBoth, true
	}
	return r.Library, r.ScopeChoice(), r.Reconfirm
}

// ComputeRestoredScope intersects the current live replica scope with a backup
// snapshot's replica scope, enforcing library match and reconfirmation rules.
func ComputeRestoredScope(current, saved *Replica) (*Replica, error) {
	if current == nil && saved == nil {
		return nil, nil
	}
	choice := ScopeNeither
	if saved == nil {
		// Never automatically upload an unbound snapshot via the old device.
		saved = &Replica{
			State: ReplicaStateVersion,
			Lists: map[string]*SharedList{"likes": {Local: LikedCollectionID, Confirmed: true}},
		}
	} else if current != nil && current.Library != "" && saved.Library != "" {
		if current.Library != saved.Library {
			return nil, errors.New("备份属于另一云端库，已拒绝直接覆盖")
		}
		a, b := current.ScopeChoice(), saved.ScopeChoice()
		choice = SelectedScope(a.Allows(true) && b.Allows(true), a.Allows(false) && b.Allows(false))
	}
	saved.Reconfirm = saved.Reconfirm || current == nil || current.Reconfirm || saved.Library == "" || current.Library == ""
	if err := saved.SelectScope(&choice); err != nil {
		return nil, err
	}
	return saved, nil
}
