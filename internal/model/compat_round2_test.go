package model_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// legacyTrackJSONFields is frozen from the baseline netease.Track declaration
// (before the type moved to model): every field name and JSON tag in order.
var legacyTrackJSONFields = []string{
	"SourceKey|sourceKey,omitempty", "Candidates|candidates,omitempty",
	"PinnedSource|pinnedSource,omitempty", "CustomLyrics|customLyrics,omitempty",
	"SourceID|sourceId,omitempty", "Downloadable|downloadable,omitempty",
	"ID|id", "Name|name", "Artists|ar", "Album|al", "Duration|dt", "Fee|fee",
	"Mark|mark,omitempty", "No|no,omitempty", "Cd|cd,omitempty", "Alias|alia",
	"Reason|reason", "Privilege|privilege", "ProgramID|programId,omitempty",
	"PodcastID|podcastId,omitempty", "Description|description,omitempty",
	"LocalPath|localPath,omitempty", "Origin|originSongSimpleData,omitempty",
}

func TestLegacyTrackJSONFieldsMatchFrozenList(t *testing.T) {
	ty := reflect.TypeOf(model.Track{})
	var got []string
	for i := 0; i < ty.NumField(); i++ {
		f := ty.Field(i)
		got = append(got, f.Name+"|"+f.Tag.Get("json"))
	}
	if !reflect.DeepEqual(got, legacyTrackJSONFields) {
		t.Fatalf("model.Track JSON fields changed:\n got %v\nwant %v", got, legacyTrackJSONFields)
	}
}

func TestNumParsesNumbersAndStrings(t *testing.T) {
	for _, raw := range []string{`{"no":"01","cd":"1/2"}`, `{"no":1,"cd":1}`} {
		var tr model.Track
		if err := json.Unmarshal([]byte(raw), &tr); err != nil {
			t.Fatal(err)
		}
		if tr.No != 1 || tr.Cd != 1 {
			t.Fatalf("%s: No=%v Cd=%v", raw, tr.No, tr.Cd)
		}
	}
	var tr model.Track
	if err := json.Unmarshal([]byte(`{"no":"garbage","cd":-3}`), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.No != 0 || tr.Cd != 0 {
		t.Fatalf("bad Num not zero: %v %v", tr.No, tr.Cd)
	}
}

func TestLegacyTrackKeyFieldsSurvive(t *testing.T) {
	tracks := legacyTracks(t)
	if len(tracks) < 1 {
		t.Fatal("empty fixture")
	}
	first := tracks[0]
	if first.SourceKey != "local-a:1330348068" || first.PinnedSource != "" || len(first.Candidates) != 2 {
		t.Fatalf("key fields lost: %+v", first)
	}
	if first.Candidates[1].SourceID != "local-b" || first.Candidates[1].Key != "local-b:1330348068" {
		t.Fatalf("candidate key fields lost: %+v", first.Candidates[1])
	}
}
