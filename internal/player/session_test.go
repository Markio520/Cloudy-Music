package player

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestRestoreOverflowPositionKeepsQueuePaused(t *testing.T) {
	p := NewIsolated(func(func()) {})
	p.Independent = true
	defer p.Clear()
	if !p.Restore(Session{Queue: []model.Track{{ID: 1}, {ID: 2}}, Order: []int{1, 0}, Position: math.MaxInt64}) {
		t.Fatal("lost a valid queue")
	}
	if p.Position() != 0 || p.Playing() || p.Current().ID != 2 {
		t.Fatal("invalid restored playback", p.Position(), p.Playing(), p.Current())
	}
}

func TestSessionWriterFreezesPlayOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	order := []int{2, 1, 0}
	// Hold the queued job until the user has edited the live queue.
	w := SessionWriter{running: true}
	w.Enqueue(SessionWriteJob{HasSession: true, SessionPath: path, Snapshot: PlaybackSession{
		Session: Session{Order: order, Queue: []model.Track{{ID: 1}, {ID: 2}, {ID: 3}}},
	}})
	_ = slices.Delete(order, 1, 2)
	w.drain()
	got, _, err := LoadPlaybackSession(path)
	if err != nil || !slices.Equal(got.Order, []int{2, 1, 0}) {
		t.Fatalf("saved order %v, err %v", got.Order, err)
	}
}

func TestSessionWriterClearDuringFirstSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	var w SessionWriter
	w.Enqueue(SessionWriteJob{HasSession: true, SessionPath: path, Snapshot: PlaybackSession{
		Session: Session{Queue: make([]model.Track, 1000)},
	}})
	defer w.Wait()
	for {
		w.mu.Lock()
		taken := w.pending == nil
		w.mu.Unlock()
		if taken {
			break
		}
		runtime.Gosched()
	}
	if !w.HasSavedSession("") {
		t.Fatal("queue clear would skip removal while the first save is in progress")
	}
	w.Enqueue(SessionWriteJob{RemoveSession: true, SessionPath: path})
	w.Wait()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cleared session left on disk: %v", err)
	}
}

func TestSessionSaveLoadRemoveAndCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.json")
	snap := PlaybackSession{
		Session: Session{
			Queue:    []model.Track{{ID: 1, Name: "A", Duration: 200000}},
			Order:    []int{0},
			At:       0,
			Shuffle:  true,
			Repeat:   RepeatAll,
			Position: 42000,
		},
		Playlist: &ResumeSource{ID: 9, Songs: map[int64]bool{1: true}},
	}
	saved, wrote, err := SavePlaybackSession(path, snap, "")
	if err != nil || !wrote || saved == "" {
		t.Fatalf("SavePlaybackSession: wrote=%v err=%v", wrote, err)
	}
	// Identical snapshot skips write.
	saved2, wrote2, err := SavePlaybackSession(path, snap, saved)
	if err != nil || wrote2 || saved2 != saved {
		t.Fatalf("expected skip on identical snapshot: wrote=%v err=%v", wrote2, err)
	}

	got, raw, err := LoadPlaybackSession(path)
	if err != nil || raw != saved {
		t.Fatalf("LoadPlaybackSession: err=%v", err)
	}
	if len(got.Queue) != 1 || got.Position != 42000 || !got.Shuffle || got.Repeat != RepeatAll || got.Playlist == nil || got.Playlist.ID != 9 {
		t.Fatalf("loaded session mismatch: %+v", got)
	}

	if err := RemovePlaybackSession(path); err != nil {
		t.Fatalf("RemovePlaybackSession: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session file still exists: %v", err)
	}
	// Removing an already missing file succeeds.
	if err := RemovePlaybackSession(path); err != nil {
		t.Fatalf("RemovePlaybackSession missing: %v", err)
	}

	// Corrupt JSON returns error cleanly.
	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadPlaybackSession(path); err == nil {
		t.Fatal("expected error for corrupt session.json")
	}
}

func TestResumeFileLegacyFromCompatibilityAndPruning(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "resume.json")
	now := time.Now()
	spot := ListSpot{Song: 101, At: 55000, When: now.Add(-time.Hour).Unix()}
	legacy, _ := json.Marshal(map[string]any{
		"from":  77,
		"spots": map[int64]ListSpot{2: spot},
	})
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	spots, raw, err := LoadResumeFile(path)
	if err != nil || raw == "" || spots[2] != spot {
		t.Fatalf("LoadResumeFile legacy: spots=%+v err=%v", spots, err)
	}

	// Corrupt resume.json returns empty map + error.
	badPath := filepath.Join(dir, "bad-resume.json")
	_ = os.WriteFile(badPath, []byte("not-json"), 0o600)
	if badSpots, _, err := LoadResumeFile(badPath); err == nil || badSpots == nil {
		t.Fatalf("expected error and non-nil map for corrupt resume.json: spots=%v err=%v", badSpots, err)
	}

	// Prune expired and > ResumeKeep entries.
	many := map[int64]ListSpot{
		1: {Song: 1, When: now.Add(-ResumeFor - time.Hour).Unix()},
	}
	for i := range ResumeKeep + 5 {
		many[int64(10+i)] = ListSpot{Song: int64(10 + i), When: now.Add(-time.Duration(i) * time.Minute).Unix()}
	}
	saved, wrote, err := SaveResumeFile(path, many, "", now)
	if err != nil || !wrote || saved == "" {
		t.Fatalf("SaveResumeFile: wrote=%v err=%v", wrote, err)
	}
	if _, ok := many[1]; ok {
		t.Fatal("expired spot was not pruned")
	}
	if len(many) != ResumeKeep {
		t.Fatalf("len(many)=%d, want %d", len(many), ResumeKeep)
	}
	if _, ok := many[10]; !ok {
		t.Fatal("newest spot was dropped")
	}
}

func TestSessionWriterCoalescingAndFlush(t *testing.T) {
	dir := t.TempDir()
	sPath := filepath.Join(dir, "session.json")
	rPath := filepath.Join(dir, "resume.json")
	now := time.Now().Unix()

	var w SessionWriter
	// Enqueue session + resume, then supersede session while keeping resume.
	w.Enqueue(SessionWriteJob{
		HasResume:   true,
		ResumePath:  rPath,
		ResumeSpots: map[int64]ListSpot{42: {Song: 1, At: 15000, When: now}},
		HasSession:  true,
		SessionPath: sPath,
		Snapshot: PlaybackSession{
			Session: Session{
				Queue:    []model.Track{{ID: 1, Name: "first", Duration: 180000}},
				Order:    []int{0},
				Position: 10000,
			},
		},
	})
	w.Enqueue(SessionWriteJob{
		HasSession:  true,
		SessionPath: sPath,
		Snapshot: PlaybackSession{
			Session: Session{
				Queue: []model.Track{
					{ID: 1, Name: "first", Duration: 180000},
					{ID: 2, Name: "second", Duration: 210000},
				},
				Order:    []int{0, 1},
				Position: 25000,
			},
		},
	})
	lastSession, lastResume := w.Wait()
	if lastSession == "" || lastResume == "" {
		t.Fatalf("expected non-empty saved strings: session=%q resume=%q", lastSession, lastResume)
	}
	got, _, err := LoadPlaybackSession(sPath)
	if err != nil || len(got.Queue) != 2 || got.Position != 25000 {
		t.Fatalf("coalesced session mismatch: got=%+v err=%v", got, err)
	}
	spots, _, err := LoadResumeFile(rPath)
	if err != nil || spots[42].At != 15000 {
		t.Fatalf("resume spots mismatch: spots=%+v err=%v", spots, err)
	}
	if !w.HasSavedSession("") {
		t.Fatal("HasSavedSession should be true after write")
	}

	// Async remove clears session.json and resets lastSession.
	w.Enqueue(SessionWriteJob{
		RemoveSession: true,
		SessionPath:   sPath,
	})
	lastSession, _ = w.Wait()
	if lastSession != "" {
		t.Fatalf("expected empty lastSession after remove, got %q", lastSession)
	}
	if _, err := os.Stat(sPath); !os.IsNotExist(err) {
		t.Fatalf("session.json still exists after remove: %v", err)
	}
	if w.HasSavedSession("") {
		t.Fatal("HasSavedSession should be false after remove")
	}
}

func TestSpotInAndQueueHolds(t *testing.T) {
	tracks := []model.Track{
		{ID: 100, Name: "A", Duration: 200000},
		{ID: 101, Name: "B", Duration: 200000},
		{ID: 102, Name: "C", Duration: 200000},
		{ID: 103, Name: "D", Duration: 200000},
	}
	if i, at, ok := SpotIn(tracks, ListSpot{Song: 102, At: 60000}); !ok || i != 2 || at != time.Minute {
		t.Fatalf("midway: i=%d at=%v ok=%v", i, at, ok)
	}
	if _, _, ok := SpotIn(tracks, ListSpot{Song: 100, At: 4000}); ok {
		t.Fatal("list start should not resume")
	}
	if i, at, ok := SpotIn(tracks, ListSpot{Song: 101, At: 196000}); !ok || i != 2 || at != 0 {
		t.Fatalf("nearly over: i=%d at=%v ok=%v", i, at, ok)
	}
	if _, _, ok := SpotIn(tracks, ListSpot{Song: 103, At: 199000}); ok {
		t.Fatal("last song over should not resume")
	}
	ids := SongIDs(tracks[:3])
	if !QueueHolds(append(tracks[:3:3], model.Track{ID: 999}), ids) {
		t.Fatal("QueueHolds should return true when all playlist songs remain in queue")
	}
	if QueueHolds(tracks[:2], ids) {
		t.Fatal("QueueHolds should return false when a playlist song is missing")
	}
}
