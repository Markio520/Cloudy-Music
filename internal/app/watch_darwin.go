//go:build darwin && !ios

package app

import (
	"context"
	"os"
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
		for {
			events, err := w.Next(ctx)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				lost()
				changed()
				return
			}
			for _, event := range events {
				if event.Op == mygo.FileRemove && event.Path == "." {
					lost()
					changed()
					return
				}
			}
			if len(events) > 0 {
				changed()
			}
		}
	}()
	return sync.OnceFunc(cancel)
}
