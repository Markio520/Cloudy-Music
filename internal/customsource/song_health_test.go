package customsource

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Files deleted from a library are answers about those songs: the rest of
// the library keeps playing.
func TestMissingLibraryFilesDoNotCoolSource(t *testing.T) {
	s := searchFuncSource{recordingSource{"s", func(_ context.Context, tr Track) (Result, error) {
		if tr.Key == "good" {
			return Result{}, nil
		}
		return Result{}, errors.New("library file not found")
	}}, nil}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	open := func(context.Context, Result) error { return nil }
	for i, key := range []string{"1", "2", "3", "4"} {
		if err := m.Try(t.Context(), Track{ID: int64(i + 1), SourceID: "s", Key: key}, open); err == nil {
			t.Fatal("missing file unexpectedly played")
		}
	}
	if !m.available("s") {
		t.Fatal("missing files cooled the whole library")
	}
	if err := m.Try(t.Context(), Track{ID: 9, SourceID: "s", Key: "good"}, open); err != nil {
		t.Fatalf("remaining song: %v", err)
	}
}
