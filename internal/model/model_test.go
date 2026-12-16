package model_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// legacyTracks reads the frozen old-format JSON written by hand, not
// produced by marshalling model.Track: it pins the field names the older
// library databases still hold.
func legacyTracks(t *testing.T) []model.Track {
	t.Helper()
	data, err := os.ReadFile("testdata/legacy_tracks.json")
	if err != nil {
		t.Fatal(err)
	}
	var tracks []model.Track
	if err := json.Unmarshal(data, &tracks); err != nil {
		t.Fatal(err)
	}
	return tracks
}

func TestLegacyTrackJSONCompatibility(t *testing.T) {
	tracks := legacyTracks(t)
	if len(tracks) != 7 {
		t.Fatalf("got %d tracks, want 7", len(tracks))
	}

	first := tracks[0]
	if first.Name != "起风了" || len(first.Artists) != 2 || first.Artists[1].Name != "周深" {
		t.Fatalf("multi-artist Chinese track lost: %+v", first)
	}
	if first.Album.Name != "起风了" || first.Album.PicURL == "" {
		t.Fatalf("album lost: %+v", first.Album)
	}
	if first.Duration != 325000 || first.SourceID != "local-a" || first.SourceKey != "local-a:1330348068" {
		t.Fatalf("identity or duration lost: %+v", first)
	}
	if !first.Downloadable || first.CustomLyrics != "[00:00.00]起风了" {
		t.Fatalf("download or lyrics lost: %+v", first)
	}
	if got := len(first.Candidates); got != 2 {
		t.Fatalf("candidates: got %d, want 2", got)
	}
	if first.Candidates[1].SourceID != "local-b" || first.Candidates[1].Bitrate != 320 {
		t.Fatalf("candidate fields lost: %+v", first.Candidates[1])
	}

	second := tracks[1]
	if second.Album.Name != "" || second.Album.ID != 0 {
		t.Fatalf("empty album became %+v", second.Album)
	}
	if second.Downloadable || len(second.Candidates) != 0 {
		t.Fatalf("downloadable track must stay without permission: %+v", second)
	}

	if tracks[2].ID != 9007199254740993 {
		t.Fatalf("large id lost precision: %d", tracks[2].ID)
	}

	noSource := tracks[3]
	if noSource.SourceID != "" || noSource.SourceKey != "" {
		t.Fatalf("missing source should stay missing: %+v", noSource)
	}
	if _, ok := noSource.Key(); ok {
		t.Fatal("a track without a source must have no source key")
	}
	if noSource.LocalPath != "D:/Music/本地录音.wav" {
		t.Fatalf("local path lost: %q", noSource.LocalPath)
	}

	retired := tracks[4]
	if retired.SourceID != "retired-source" || len(retired.Candidates) != 0 {
		t.Fatalf("retired source record lost: %+v", retired)
	}
	if key, ok := retired.Key(); !ok || key.SourceID != "retired-source" {
		t.Fatalf("retired source key lost: %+v, %v", key, ok)
	}

	if tracks[5].Downloadable {
		t.Fatal("track without download permission became downloadable")
	}

	program := tracks[6]
	if program.ProgramID != 12345 || program.PodcastID != 999 || program.Description != "节目说明" {
		t.Fatalf("program fields lost: %+v", program)
	}
	if program.No != 1 || program.Cd != 1 {
		t.Fatalf("Num fields from string/ratio lost: %+v %+v", program.No, program.Cd)
	}
	if program.SourceKey == "" || len(program.Candidates) != 0 {
		t.Fatalf("program source fields lost: %+v", program)
	}
}

func TestLegacyTrackJSONRoundTrip(t *testing.T) {
	tracks := legacyTracks(t)
	for i, before := range tracks {
		data, err := json.Marshal(before)
		if err != nil {
			t.Fatal(err)
		}
		var after model.Track
		if err := json.Unmarshal(data, &after); err != nil {
			t.Fatal(err)
		}
		again, err := json.Marshal(after)
		if err != nil {
			t.Fatal(err)
		}
		if string(again) != string(data) {
			t.Fatalf("track %d changed on round trip:\nbefore %s\nafter  %s", i, data, again)
		}
	}
}

func TestFromSourceTrack(t *testing.T) {
	got := model.FromSourceTrack(customsource.Track{
		ID: 7, Title: "本地测试", Artists: []string{"甲", "乙"}, Album: "专辑",
		DurationMS: 1000, SourceID: "src", Key: "k1",
	})
	if got.Name != "本地测试" || got.Duration != 1000 || got.SourceID != "src" || got.SourceKey != "k1" {
		t.Fatalf("conversion lost fields: %+v", got)
	}
	if len(got.Artists) != 2 || got.Artists[0].Name != "甲" || got.Album.Name != "专辑" {
		t.Fatalf("conversion lost artist/album: %+v", got)
	}
}

func TestFromSourceTrackPinnedSource(t *testing.T) {
	in := customsource.Track{
		ID: 22, SourceID: "a", Key: "2", PinnedSource: "b",
		Candidates: []customsource.Candidate{{SourceID: "a", Key: "2"}, {SourceID: "b", Key: "3"}},
	}
	if got := model.FromSourceTrack(in); got.PinnedSource != "b" {
		t.Fatalf("pinned source lost: %q", got.PinnedSource)
	}
	in.PinnedSource = "not-a-candidate"
	if got := model.FromSourceTrack(in); got.PinnedSource != "" {
		t.Fatalf("unknown pinned source trusted: %q", got.PinnedSource)
	}
	in.PinnedSource = ""
	if got := model.FromSourceTrack(in); got.PinnedSource != "" {
		t.Fatalf("empty pin became %q", got.PinnedSource)
	}
	if got := model.FromSourceTrack(customsource.Track{SourceID: "a", Key: "2", PinnedSource: "a"}); got.PinnedSource != "a" {
		t.Fatalf("own source pin lost without candidate list: %q", got.PinnedSource)
	}
}

func TestFromSourceTrackOwnsCandidates(t *testing.T) {
	in := customsource.Track{
		ID: 3, SourceID: "a", Key: "3",
		Candidates: []customsource.Candidate{{SourceID: "a", Key: "3"}},
	}
	got := model.FromSourceTrack(in)
	in.Candidates[0].SourceID = "changed"
	in.Candidates[0].Key = "changed"
	if got.Candidates[0].SourceID != "a" || got.Candidates[0].Key != "3" {
		t.Fatalf("conversion shares the input candidate slice: %+v", got.Candidates[0])
	}
}
