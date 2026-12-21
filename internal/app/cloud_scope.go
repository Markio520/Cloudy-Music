package app

import (
	"database/sql"

	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// The wire history is shared. Each category advances only after its own
// accepted records and the corresponding local rows commit together.
// Zero is deliberately invalid on disk: damaged preferences must not opt in.
type libraryScope syncclient.LibraryScope

const (
	scopeBoth            = libraryScope(syncclient.ScopeBoth)
	scopeLikes           = libraryScope(syncclient.ScopeLikes)
	scopePlaylists       = libraryScope(syncclient.ScopePlaylists)
	scopeNeither         = libraryScope(syncclient.ScopeNeither)
	scopedReplicaVersion = syncclient.ScopedReplicaVersion
)

func (s libraryScope) allows(likes bool) bool {
	return syncclient.LibraryScope(s).Allows(likes)
}

func (s libraryScope) label() string {
	return syncclient.LibraryScope(s).Label()
}

func selectedScope(likes, lists bool) libraryScope {
	return libraryScope(syncclient.SelectedScope(likes, lists))
}

type categoryCursor = syncclient.CategoryCursor
type scopeState = syncclient.ScopeState

func (r *replica) needsAudit() bool    { return (*syncclient.Replica)(r).NeedsAudit() }
func (r *replica) scope() libraryScope { return libraryScope((*syncclient.Replica)(r).ScopeChoice()) }
func (r *replica) checkScope() error   { return (*syncclient.Replica)(r).CheckScope() }

func (r *replica) selectScope(choice *libraryScope) error {
	var sc *syncclient.LibraryScope
	if choice != nil {
		v := syncclient.LibraryScope(*choice)
		sc = &v
	}
	return (*syncclient.Replica)(r).SelectScope(sc)
}

func (r *replica) cursor(likes bool) categoryCursor { return (*syncclient.Replica)(r).Cursor(likes) }
func (r *replica) startCursor() categoryCursor      { return (*syncclient.Replica)(r).StartCursor() }
func (r *replica) advanceScope(c categoryCursor, ordersSupported bool) {
	(*syncclient.Replica)(r).AdvanceScope(c, ordersSupported)
}

func splitScope[T any](s libraryScope, values []T, list func(T) string) (active, held []T) {
	return syncclient.SplitScope(syncclient.LibraryScope(s), values, list)
}

func (r *replica) holdPaused() func() { return (*syncclient.Replica)(r).HoldPaused() }

func readLibraryScope(db *sql.DB) (string, libraryScope) {
	lib, scope := syncclient.ReadLibraryScope(db)
	return lib, libraryScope(scope)
}

func readScopeState(db *sql.DB) (string, libraryScope, bool) {
	lib, scope, reconfirm := syncclient.ReadScopeState(db)
	return lib, libraryScope(scope), reconfirm
}
