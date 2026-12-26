package download

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestCanceledIndexDoesNotLookLikeAnEmptyLibrary(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := Store{Path: filepath.Join(t.TempDir(), "index.json")}
	if items, err := store.LoadContext(ctx); !errors.Is(err, context.Canceled) || items != nil {
		t.Fatalf("canceled load returned %d items, %v", len(items), err)
	}
}
