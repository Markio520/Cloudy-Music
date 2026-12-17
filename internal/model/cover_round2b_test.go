package model_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestFromSourceTrackKeepsBorrowedCoverSourceRound2B(t *testing.T) {
	v := customsource.Track{
		SourceID: "a", Key: "10", Title: "Moon", Artists: []string{"Lee"},
		CoverURL:      "http://b.example/x.jpg?signature=S",
		CoverSourceID: "b", CoverKey: "77",
		Candidates: []customsource.Candidate{{SourceID: "a", Key: "10"}, {SourceID: "b", Key: "77"}},
	}
	got := model.FromSourceTrack(v)
	if got.Album.CoverSourceID != "b" || got.Album.CoverKey != "77" {
		t.Fatalf("cover source lost: %+v", got.Album)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"coverSourceId":"b"`) || !strings.Contains(string(raw), `"coverKey":"77"`) {
		t.Fatalf("cover source not persisted in album json: %s", raw)
	}
	// 没有供图来源时，这两个字段保持为空。
	v.CoverSourceID, v.CoverKey = "", ""
	if got = model.FromSourceTrack(v); got.Album.CoverSourceID != "" || got.Album.CoverKey != "" {
		t.Fatalf("empty cover source became %+v", got.Album)
	}
}
