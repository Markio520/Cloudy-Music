package player

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func mirrorTrack() model.Track {
	return model.Track{ID: 7, SourceID: "a", SourceKey: "one", Candidates: []customsource.Candidate{{SourceID: "a", Key: "one"}, {SourceID: "b", Key: "two"}}}
}

// An explicit source switch reloads the current slot at its position without adding a duplicate.
func TestSourcePinCurrent(t *testing.T) {
	p := queued(0, 7, 8)
	p.Independent = true
	t.Cleanup(p.stop)
	song := mirrorTrack()
	p.queue[0] = song
	p.track = &p.queue[0]
	p.playing, p.pending = true, 13*time.Second
	old := p.gen
	song.PinnedSource = "b"
	p.PlayNow(song)
	if p.gen == old || p.Current().PinnedSource != "b" || p.queue[0].PinnedSource != "b" || p.at != 0 || len(p.queue) != 2 || p.Position() != 13*time.Second {
		t.Fatal("current selection did not switch in place")
	}
	old = p.gen
	p.PlayNow(song)
	p.PlayNow(mirrorTrack())
	if p.gen != old || p.Current().PinnedSource != "b" {
		t.Fatal("ordinary replay reset the source or reloaded the song")
	}
	song.PinnedSource = "a"
	p.PlayNowAt(song, 3*time.Second)
	if p.Current().PinnedSource != "a" || p.Position() != 3*time.Second {
		t.Fatal("explicit seek was lost on source switch")
	}
}

// A queued recording moves with the newly requested source, even if it was already next.
func TestSourcePinQueued(t *testing.T) {
	p := queued(0, 5, 7, 8)
	p.Independent = true
	t.Cleanup(p.stop)
	p.queue[1] = mirrorTrack()
	song := mirrorTrack()
	song.PinnedSource = "b"
	p.PlayNow(song)
	if p.Current().PinnedSource != "b" || p.queue[1].PinnedSource != "b" || p.at != 1 || len(p.queue) != 3 {
		t.Fatal("queue retained the old source")
	}
}

// Identical numeric IDs cannot merge independent recordings in any queue insertion path.
func TestSourceQueueCollision(t *testing.T) {
	one := model.Track{ID: 7, SourceID: "a", SourceKey: "one"}
	two := model.Track{ID: 7, SourceID: "b", SourceKey: "one"}
	three := model.Track{ID: 7, SourceID: "b", SourceKey: "other"}
	p := queued(0, 7)
	p.Independent = true
	t.Cleanup(p.stop)
	p.queue[0] = one
	p.track = &p.queue[0]
	if got := p.AddToQueue([]model.Track{one, two, two}); got != 1 {
		t.Errorf("append added %d songs, want 1", got)
	}
	if got := p.PlayNext([]model.Track{one, three, two, two}); got != 2 {
		t.Errorf("next placed %d songs, want 2", got)
	}
	p.PlayNow(two)
	if p.Current().SourceID != "b" || p.Current().SourceKey != "one" || len(p.queue) != 3 {
		t.Fatal("play selected another source")
	}
}

// An old preload for the same ID must not override a change of source, key or pin.
func TestSourcePreload(t *testing.T) {
	for _, change := range []string{"source", "key", "pin", "same"} {
		t.Run(change, func(t *testing.T) {
			p := queued(0, 5, 7)
			p.Independent = true
			song := mirrorTrack()
			discarded := false
			n := &preload{id: song.ID, track: song, at: 1, level: p.level(), audio: make(chan struct{}), cancel: func() { discarded = true }}
			close(n.audio)
			p.pre = n
			switch change {
			case "source":
				song.SourceID = "other"
			case "key":
				song.SourceKey = "other"
			case "pin":
				song.PinnedSource = "b"
			}
			p.queue[1] = song
			got := p.takePreload(1, p.level(), 0, 0)
			if (got == n) != (change == "same") || discarded != (change != "same") {
				t.Fatalf("reused=%t discarded=%t", got == n, discarded)
			}
		})
	}
}
