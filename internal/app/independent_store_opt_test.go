package app

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func TestIndependentStoreConflictCopiesCachedAcrossPlay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")

	// Seed a conflict copy before runLibrary starts.
	seedDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	seedDB.SetMaxOpenConns(1)
	if err := initializeLibrarySchema(seedDB); err != nil {
		seedDB.Close()
		t.Fatal(err)
	}
	if _, err := migrateLibrary(seedDB, path); err != nil {
		seedDB.Close()
		t.Fatal(err)
	}
	tx, err := seedDB.Begin()
	if err != nil {
		seedDB.Close()
		t.Fatal(err)
	}
	if err := syncclient.SaveConflictCopyTx(tx, "list-1", "Lost Mix", "conflict", []model.Track{{SourceID: "s", SourceKey: "1", Name: "Song 1"}}, nil); err != nil {
		tx.Rollback()
		seedDB.Close()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		seedDB.Close()
		t.Fatal(err)
	}
	seedDB.Close()

	commands := make(chan libraryCommand, 8)
	done := make(chan struct{})
	delivered := make(chan libraryCommand, 8)
	go runLibrary(path, commands, done, func(c libraryCommand, _ []model.Playlist, err error) {
		if err != nil {
			t.Errorf("command %q failed: %v", c.kind, err)
		}
		delivered <- c
	})
	t.Cleanup(func() {
		close(commands)
		<-done
	})

	next := func(kind string) libraryCommand {
		t.Helper()
		select {
		case c := <-delivered:
			if c.kind != kind {
				t.Fatalf("got command %q, want %q", c.kind, kind)
			}
			return c
		case <-time.After(5 * time.Second):
			t.Fatalf("timeout waiting for %q", kind)
			return libraryCommand{}
		}
	}

	// Startup load refreshes conflict copies.
	commands <- libraryCommand{kind: "load"}
	loaded := next("load")
	if len(loaded.conflictsOut) != 1 || loaded.conflictsOut[0].Name != "Lost Mix" {
		t.Fatalf("load conflictsOut = %+v, want 1 copy", loaded.conflictsOut)
	}
	copyID := loaded.conflictsOut[0].ID

	// Delete the row directly in SQLite out-of-band: "play" must NOT re-query conflict_copies,
	// so it delivers the cached slice unchanged.
	oobDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	oobDB.SetMaxOpenConns(1)
	if _, err := oobDB.Exec("DELETE FROM conflict_copies WHERE id=?", copyID); err != nil {
		oobDB.Close()
		t.Fatal(err)
	}
	oobDB.Close()

	commands <- libraryCommand{
		kind:   "play",
		id:     recentCollection,
		tracks: []model.Track{{SourceID: "s", SourceKey: "2", Name: "Played Track"}},
	}
	played := next("play")
	if len(played.conflictsOut) != 1 {
		t.Fatalf("play unexpectedly re-queried conflict_copies: got %d copies, want cached 1", len(played.conflictsOut))
	}

	// Explicit dismiss_conflict refreshes from SQLite and sees the empty table.
	commands <- libraryCommand{kind: "dismiss_conflict", conflictID: copyID}
	dismissed := next("dismiss_conflict")
	if len(dismissed.conflictsOut) != 0 {
		t.Fatalf("dismiss_conflict did not refresh conflictsOut: %+v", dismissed.conflictsOut)
	}
}

func TestIndependentStorePendingCountAfterSyncCommit(t *testing.T) {
	srv, err := privatecloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := privatecloud.Pair(context.Background(), inv)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "library.sqlite")
	commands := make(chan libraryCommand, 8)
	done := make(chan struct{})
	delivered := make(chan libraryCommand, 8)
	go runLibrary(path, commands, done, func(c libraryCommand, _ []model.Playlist, err error) {
		if err != nil {
			t.Errorf("command %q failed: %v", c.kind, err)
		}
		delivered <- c
	})
	t.Cleanup(func() {
		close(commands)
		<-done
	})

	next := func(kind string) libraryCommand {
		t.Helper()
		select {
		case c := <-delivered:
			if c.kind != kind {
				t.Fatalf("got command %q, want %q", c.kind, kind)
			}
			return c
		case <-time.After(10 * time.Second):
			t.Fatalf("timeout waiting for %q", kind)
			return libraryCommand{}
		}
	}

	commands <- libraryCommand{kind: "load"}
	next("load")

	commands <- libraryCommand{
		kind:   "create",
		name:   "SyncTest",
		tracks: []model.Track{{SourceID: "s", SourceKey: "1", Name: "One"}},
	}
	next("create")

	commands <- libraryCommand{kind: "sync", device: dev}
	synced := next("sync")
	if synced.pendingOut != 0 {
		t.Fatalf("pendingOut after sync commit = %d, want 0", synced.pendingOut)
	}

	// Add another like locally: pendingOut should immediately become 1.
	commands <- libraryCommand{
		kind:   "like",
		id:     likedCollection,
		tracks: []model.Track{{SourceID: "s", SourceKey: "2", Name: "Two"}},
	}
	liked := next("like")
	if liked.pendingOut != 1 {
		t.Fatalf("pendingOut after local like = %d, want 1", liked.pendingOut)
	}

	// Sync again: pendingOut returns to 0 via direct commit calculation.
	commands <- libraryCommand{kind: "sync", device: dev}
	synced2 := next("sync")
	if synced2.pendingOut != 0 {
		t.Fatalf("pendingOut after second sync commit = %d, want 0", synced2.pendingOut)
	}
}
