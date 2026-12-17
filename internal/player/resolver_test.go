package player

import (
	"context"
	"errors"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A restored numeric ID cannot trigger a stream or lyrics lookup on its own.
func TestUnscopedIDHasNoResolver(t *testing.T) {
	p := &Player{}
	tr := model.Track{ID: 42}
	if st, s, err := p.openContext(context.Background(), tr, "standard"); st != nil || s != nil || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unexpected stream result: %v", err)
	}
	if lines, err := FetchLyrics(tr, nil); len(lines) != 0 || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unexpected lyrics result: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.playbackURL(ctx, tr, "standard"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}
