package recommend

import (
	"context"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestNormTextFullwidthSeparatorsAndLosslessExtensions(t *testing.T) {
	if got := NormText("Jay－Chou＿ＡＢ\u3000·X"); got != "jaychouabx" {
		t.Fatalf("NormText fullwidth separators = %q, want jaychouabx", got)
	}
	for _, path := range []string{"a.flac", "b.wav", "c.aif", "d.aiff", "e.aifc", "f.dsf", "g.dff", "H.AIFF", "I.DSF"} {
		if !LosslessPath(path) {
			t.Errorf("LosslessPath(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"a.mp3", "b.aac", "c.wma", "d.txt"} {
		if LosslessPath(path) {
			t.Errorf("LosslessPath(%q) = true, want false", path)
		}
	}
}

func TestIsPlayableCandidateBlocksDeviceFileAndLegacyIDEvenWhenEnabledNil(t *testing.T) {
	dev := &model.Track{ID: 1, Name: "Dev", SourceID: "device-file", SourceKey: "k1"}
	leg := &model.Track{ID: 2, Name: "Leg", SourceID: "legacy-id", SourceKey: "k2"}
	if IsPlayableCandidate(dev, nil, false) {
		t.Fatal("device-file without LocalPath must be rejected even when enabled==nil")
	}
	if IsPlayableCandidate(leg, nil, false) {
		t.Fatal("legacy-id without LocalPath must be rejected even when enabled==nil")
	}
	if IsPlayableCandidate(nil, nil, false) {
		t.Fatal("nil track must return false")
	}
}

func TestFMDislikeContentHashDetectsSameLengthReplacement(t *testing.T) {
	tracks := fmLocalTracks("a", "b", "c")
	var fm FMState
	disliked1 := []string{TrackRecKey(&tracks[0])}
	fm.Ensure(fmInput(tracks, 1, 1, disliked1, nil, nil, nil))
	if len(fm.Queue) != 2 {
		t.Fatalf("expected 2 tracks after disliking tracks[0], got %d", len(fm.Queue))
	}
	// Replace disliked track with a DIFFERENT track while keeping exact same length (1).
	disliked2 := []string{TrackRecKey(&tracks[1])}
	fm.Ensure(fmInput(tracks, 1, 1, disliked2, nil, nil, nil))
	for _, tr := range fm.Queue {
		if tr.SameRecording(&tracks[1]) {
			t.Fatalf("same-length dislike replacement was not detected; disliked track %q still in queue", tr.Name)
		}
	}
}

func TestFMEnsureDetachesActiveOnQueueDivergenceAndBeginSearchCancelsOld(t *testing.T) {
	tracks := fmLocalTracks("t1", "t2", "t3")
	var fm FMState
	fm.Ensure(fmInput(tracks, 1, 1, nil, nil, nil, nil))
	_, pq := fm.PlayCurrent(nil, nil)
	if !fm.Active {
		t.Fatal("expected Active=true after PlayCurrent")
	}
	// Adding a new track and bumping LibRev changes the rebuilt queue suffix -> Active must detach.
	more := fmLocalTracks("t1", "t2", "t3", "t4", "t5")
	fm.Ensure(fmInput(more, 2, 1, nil, nil, pq, &pq[0]))
	if fm.Active || fm.PlayerQueue != nil {
		t.Fatalf("expected FM to detach when rebuilt queue diverges from PlayerQueue: active=%v pq=%d", fm.Active, len(fm.PlayerQueue))
	}

	// BeginSearch called twice cancels the first context.
	t0 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	fm.BeginSearch(t0, cancel1)
	fm.BeginSearch(t0.Add(time.Second), cancel2)
	if ctx1.Err() == nil {
		t.Fatal("second BeginSearch did not cancel previous search context")
	}
	if ctx2.Err() != nil {
		t.Fatal("second BeginSearch canceled its own context")
	}
}
