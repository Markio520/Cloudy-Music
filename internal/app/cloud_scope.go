package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// The wire history is shared. Each category advances only after its own
// accepted records and the corresponding local rows commit together.
// Zero is deliberately invalid on disk: damaged preferences must not opt in.
type libraryScope uint8

const (
	scopeBoth libraryScope = iota + 1
	scopeLikes
	scopePlaylists
	scopeNeither
	scopedReplicaVersion = 3
)

func (s libraryScope) allows(likes bool) bool {
	return s == scopeBoth || likes && s == scopeLikes || !likes && s == scopePlaylists
}
func (s libraryScope) label() string {
	switch s {
	case scopeLikes:
		return "仅收藏"
	case scopePlaylists:
		return "仅歌单"
	case scopeNeither:
		return "收藏和歌单均不同步"
	default:
		return "收藏和歌单"
	}
}
func selectedScope(likes, lists bool) libraryScope {
	switch {
	case likes && lists:
		return scopeBoth
	case likes:
		return scopeLikes
	case lists:
		return scopePlaylists
	default:
		return scopeNeither
	}
}

type categoryCursor struct{ Changes, Orders int64 }
type scopeState struct {
	Choice           libraryScope
	Likes, Playlists categoryCursor
}

func (r *replica) needsAudit() bool { return r.State < replicaStateVersion || r.NeedsAudit }

func (r *replica) scope() libraryScope {
	if r.Scope == nil {
		return scopeBoth
	}
	return r.Scope.Choice
}
func (r *replica) checkScope() error {
	invalid := errors.New("本地同步范围记录损坏，已停止同步")
	if r.Scope == nil {
		if r.State >= scopedReplicaVersion {
			return invalid
		}
		return nil
	}
	s := r.Scope
	if r.State != scopedReplicaVersion || s.Choice < scopeBoth || s.Choice > scopeNeither ||
		min(s.Likes.Changes, s.Playlists.Changes, s.Likes.Orders, s.Playlists.Orders) < 0 ||
		max(s.Likes.Changes, s.Playlists.Changes) != r.Revision || max(s.Likes.Orders, s.Playlists.Orders) != r.OrderRevision {
		return invalid
	}
	return nil
}
func (r *replica) selectScope(choice *libraryScope) error {
	if err := r.checkScope(); err != nil {
		return err
	}
	if choice == nil || *choice == r.scope() {
		return nil
	}
	if r.Scope == nil {
		r.NeedsAudit = r.needsAudit()
		c := categoryCursor{r.Revision, r.OrderRevision}
		r.Scope = &scopeState{Likes: c, Playlists: c}
		r.State = scopedReplicaVersion
	}
	r.Scope.Choice = *choice
	return r.checkScope()
}
func (r *replica) cursor(likes bool) categoryCursor {
	if r.Scope == nil {
		return categoryCursor{r.Revision, r.OrderRevision}
	}
	if likes {
		return r.Scope.Likes
	}
	return r.Scope.Playlists
}
func (r *replica) startCursor() categoryCursor {
	a, b := r.cursor(true), r.cursor(false)
	switch r.scope() {
	case scopeLikes:
		return a
	case scopePlaylists:
		return b
	default:
		return categoryCursor{min(a.Changes, b.Changes), min(a.Orders, b.Orders)}
	}
}
func (r *replica) advanceScope(c categoryCursor, ordersSupported bool) {
	if !ordersSupported && r.Scope != nil {
		// A legacy server can acknowledge main changes but cannot confirm order.
		if r.scope().allows(true) {
			r.Scope.Likes.Changes = c.Changes
		}
		if r.scope().allows(false) {
			r.Scope.Playlists.Changes = c.Changes
		}
		r.Revision = max(r.Scope.Likes.Changes, r.Scope.Playlists.Changes)
		return
	}
	if r.Scope == nil || r.scope() == scopeBoth {
		// Once both categories have caught up the v2 representation is exact.
		r.State, r.Scope = replicaStateVersion, nil
		r.Revision, r.OrderRevision = c.Changes, c.Orders
		return
	}
	if r.scope() == scopeLikes {
		r.Scope.Likes = c
	}
	if r.scope() == scopePlaylists {
		r.Scope.Playlists = c
	}
	r.Revision = max(r.Scope.Likes.Changes, r.Scope.Playlists.Changes)
	r.OrderRevision = max(r.Scope.Likes.Orders, r.Scope.Playlists.Orders)
}

// Take paused work out of both capture and upload. Preserve its original
// identifiers even when the preceding attempt timed out after delivery.
func splitScope[T any](s libraryScope, values []T, list func(T) string) (active, held []T) {
	for _, v := range values {
		if s.allows(list(v) == "likes") {
			active = append(active, v)
		} else {
			held = append(held, v)
		}
	}
	return
}
func (r *replica) holdPaused() func() {
	s := r.scope()
	if s == scopeBoth {
		return func() {}
	}
	var ops []cloud.Change
	var orders []cloud.OrderUpdate
	var blocked []blockedChange
	r.Pending, ops = splitScope(s, r.Pending, func(v cloud.Change) string { return v.List })
	r.PendingOrders, orders = splitScope(s, r.PendingOrders, func(v cloud.OrderUpdate) string { return v.List })
	r.Blocked, blocked = splitScope(s, r.Blocked, func(v blockedChange) string { return v.List })
	return func() {
		r.Pending = append(r.Pending, ops...)
		r.PendingOrders = append(r.PendingOrders, orders...)
		r.Blocked = append(r.Blocked, blocked...)
	}
}
func readLibraryScope(db *sql.DB) (string, libraryScope) {
	lib, scope, _ := readScopeState(db)
	return lib, scope
}
func readScopeState(db *sql.DB) (string, libraryScope, bool) {
	var raw []byte
	var r replica
	if db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw) != nil || json.Unmarshal(raw, &r) != nil || r.checkScope() != nil {
		return "", scopeBoth, true
	}
	return r.Library, r.scope(), r.Reconfirm
}
