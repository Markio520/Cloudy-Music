//go:build darwin && !ios

package app

import (
	"context"
	"os"
	"slices"
	"sync"

	"github.com/egoist/mygo"
)

// The library already owns the index and debounces scans. MyGo's recursive
// FSEvents hints watch the whole tree without stat'ing every track again.
// syncLibraryWatchers calls this on its registration worker.
func watchFolder(dir string, changed, lost func()) func() {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{Recursive: true, HintsOnly: true})
	if err != nil {
		cancel()
		return nil
	}
	go func() {
		defer cancel()
		defer w.Close()
		consumeMacFileHints(ctx, w.Next, changed, lost)
	}()
	return sync.OnceFunc(cancel)
}

// Root loss and terminal errors each invalidate the whole subscription.
// A cancelled registration must not notify its replacement.
func consumeMacFileHints(ctx context.Context, next func(context.Context) ([]mygo.FileEvent, error), changed, lost func()) {
	for ctx.Err() == nil {
		events, err := next(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil || slices.ContainsFunc(events, func(event mygo.FileEvent) bool {
			return event.Op == mygo.FileRemove && event.Path == "."
		}) {
			lost()
			changed()
			return
		}
		if len(events) > 0 {
			changed()
		}
	}
}
