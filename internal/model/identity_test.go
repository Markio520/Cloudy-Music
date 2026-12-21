package model_test

import (
	"reflect"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestEmptyTrackDoesNotCollide(t *testing.T) {
	var a, b model.Track
	if got := a.IdentityKey(); got != "" {
		t.Fatalf("empty track IdentityKey = %q, want empty", got)
	}
	if keys := a.IdentityKeys(); len(keys) != 0 {
		t.Fatalf("empty track IdentityKeys = %v, want empty", keys)
	}
	if a.SameRecording(&b) {
		t.Fatal("two empty tracks must not match as SameRecording")
	}
	var nilTrack *model.Track
	if nilTrack.IdentityKey() != "" || len(nilTrack.IdentityKeys()) != 0 {
		t.Fatal("nil track must return empty identity")
	}
	if nilTrack.SameRecording(&a) || a.SameRecording(nilTrack) || nilTrack.SameRecording(nilTrack) {
		t.Fatal("nil receiver/argument must return false")
	}
}

func TestLocalFileIdentityCompatWithNegativeID(t *testing.T) {
	zeroID := model.Track{LocalPath: "D:/Music/demo.flac"}
	negID := model.Track{ID: -42, LocalPath: "D:/Music/demo.flac"}
	otherNeg := model.Track{ID: -99, LocalPath: "D:/Music/demo.flac"}
	legacyOnly := model.Track{ID: -42}

	if zeroID.IdentityKey() != "file:D:/Music/demo.flac" {
		t.Fatalf("zeroID key = %q", zeroID.IdentityKey())
	}
	if negID.IdentityKey() != "file:D:/Music/demo.flac" {
		t.Fatalf("negID key = %q", negID.IdentityKey())
	}
	wantNegKeys := []string{"file:D:/Music/demo.flac", "-42/0"}
	if got := negID.IdentityKeys(); !reflect.DeepEqual(got, wantNegKeys) {
		t.Fatalf("negID IdentityKeys = %v, want %v", got, wantNegKeys)
	}
	if !zeroID.SameRecording(&negID) || !negID.SameRecording(&zeroID) {
		t.Fatal("local file with 0 and negative ID must match")
	}
	if !negID.SameRecording(&otherNeg) {
		t.Fatal("same local path with different negative IDs must match")
	}
	if !negID.SameRecording(&legacyOnly) || !legacyOnly.SameRecording(&negID) {
		t.Fatal("local file with negative ID must match legacy negative ID")
	}
	// Positive legacy IDs sharing a path placeholder must remain distinct.
	pos1 := model.Track{ID: 1, LocalPath: "missing.wav"}
	pos2 := model.Track{ID: 2, LocalPath: "missing.wav"}
	if pos1.SameRecording(&pos2) {
		t.Fatal("distinct positive legacy IDs must not collide via LocalPath")
	}
}

func TestIdentityKeysFastPathAndCandidates(t *testing.T) {
	single := model.Track{SourceID: "src-a", SourceKey: "k1"}
	same := model.Track{SourceID: "src-a", SourceKey: "k1"}
	diff := model.Track{SourceID: "src-a", SourceKey: "k2"}
	if !single.SameRecording(&same) || single.SameRecording(&diff) {
		t.Fatal("single-key fast path failed")
	}
	withCand := model.Track{
		SourceID: "src-b", SourceKey: "k9",
		Candidates: []customsource.Candidate{
			{SourceID: "src-b", Key: "k9"},
			{SourceID: "src-a", Key: "k1"},
		},
	}
	if !single.SameRecording(&withCand) || !withCand.SameRecording(&single) {
		t.Fatal("candidate match failed")
	}
	emptyCands := model.Track{Candidates: []customsource.Candidate{{SourceID: "", Key: "x"}}}
	if len(emptyCands.IdentityKeys()) != 0 {
		t.Fatalf("track with only invalid candidates should have no keys, got %v", emptyCands.IdentityKeys())
	}
}
