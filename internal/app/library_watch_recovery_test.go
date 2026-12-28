package app

import (
	"context"
	"testing"
	"time"
)

func TestLibraryWatchRecovery(t *testing.T) {
	a := newTestApp()
	defer a.stopLibraryWatch()
	dir := t.TempDir()
	key := downloadPathKey(dir)
	a.lib.watchers = make(map[string]func())
	register := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		a.lib.watchers[key] = cancel
		return ctx
	}
	post := func(f func()) { f() }
	a.armLibraryWatch(register(), dir, false, func(string, func(), func()) func() { return nil }, post)
	if a.lib.watchers[key] != nil || a.lib.watchRetry == nil {
		t.Fatal("failed registration retained or no retry scheduled")
	}
	for range 10 {
		a.cancelWatchRetry()
		a.retryLibraryWatch()
	}
	if a.lib.watchDelay != time.Minute {
		t.Fatal("unbounded retry delay", a.lib.watchDelay)
	}
	a.cancelWatchRetry()
	var staleChange, staleLoss func()
	stopped := make(chan struct{})
	a.armLibraryWatch(register(), dir, true, func(_ string, changed, lost func()) func() {
		staleChange, staleLoss = changed, lost
		return func() { close(stopped) }
	}, post)
	if a.lib.changed == nil {
		t.Fatal("no catch-up scan after reconnect")
	}
	a.lib.changed.Stop()
	a.lib.changed = nil
	a.dropLibraryWatch(key)
	replacement := register()
	staleLoss()
	staleChange()
	if replacement.Err() != nil || a.lib.watchers[key] == nil || a.lib.changed != nil || a.lib.watchRetry != nil {
		t.Fatal("late events affected replacement watcher")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("old watcher was not released")
	}
	a.retryLibraryWatch()
	a.stopLibraryWatch()
	if replacement.Err() == nil || a.lib.watchRetry != nil {
		t.Fatal("pending watcher or timer survived shutdown")
	}
}

func TestLibraryWatchQuitDuringRegistration(t *testing.T) {
	a := newTestApp()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan struct{})
	a.armLibraryWatch(ctx, t.TempDir(), false, func(string, func(), func()) func() {
		cancel()
		return func() { close(stopped) }
	}, func(func()) {}) // window no longer accepts callbacks
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("lost registration after quit")
	}
}
