package player

import (
	"bytes"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo"
)

func TestIsolatedPlayerKeepsLocalEvents(t *testing.T) {
	p := NewIsolated(func(fn func()) { fn() })
	if p.media != nil {
		t.Fatal("isolated profile acquired system media controls")
	}
	changed := 0
	p.Changed = func() { changed++ }
	p.sync()
	p.track = &model.Track{ID: 42, Name: "Local fixture"}
	art := []byte("cover")
	p.announce(p.track, art)
	p.sync()
	if !bytes.Equal(p.Cover(), art) || changed != 2 {
		t.Fatal("isolating media controls suppressed local artwork or state changes")
	}
	if New(func(func()) {}).media != mygo.NowPlaying {
		t.Fatal("desktop media controls detached")
	}
}
