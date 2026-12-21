package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestThresholdDedupAndCrashRecovery(t *testing.T) {
	if ShouldRemember(9*time.Second, false) {
		t.Fatal("9s without ended should not be remembered")
	}
	if !ShouldRemember(10*time.Second, false) {
		t.Fatal("10s threshold should be remembered")
	}
	if !ShouldRemember(3*time.Second, true) {
		t.Fatal("ended short track should be remembered")
	}

	t1 := model.Track{ID: 1, Name: "One", SourceID: "s1", SourceKey: "k1"}
	t2 := model.Track{ID: 2, Name: "Two", SourceID: "s1", SourceKey: "k2"}
	now := time.Now()
	played := AddPlayed(nil, t1, now)
	played = AddPlayed(played, t2, now.Add(time.Minute))
	played = AddPlayed(played, t1, now.Add(2*time.Minute))
	if len(played) != 2 || played[0].Track.ID != 1 || played[1].Track.ID != 2 {
		t.Fatalf("AddPlayed dedup failed: %+v", played)
	}

	// Crash recovery: NDJSON with truncated/corrupt trailing line still recovers intact rows.
	ndjson := filepath.Join(t.TempDir(), "plays.ndjson")
	if err := AppendNDJSON(ndjson, ListenEntry{Track: t1, At: now.UnixMilli(), Secs: 60}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(ndjson, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"t":{"id":2,"name":"crashed"`) // truncated mid-write
	_ = f.Close()

	recovered, err := ReadNDJSON(ndjson)
	if err != nil {
		t.Fatalf("ReadNDJSON: %v", err)
	}
	if len(recovered) != 1 || recovered[0].Track.ID != 1 {
		t.Fatalf("ReadNDJSON recovered %+v, want 1 intact entry", recovered)
	}

	// GroupDigits negative formatting.
	if got := GroupDigits(-100); got != "-100" {
		t.Fatalf("GroupDigits(-100) = %q, want -100", got)
	}
	if got := GroupDigits(-1234567); got != "-1,234,567" {
		t.Fatalf("GroupDigits(-1234567) = %q, want -1,234,567", got)
	}
}
