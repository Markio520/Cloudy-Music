package app

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"slices"
	"testing"
)

// Repeated daily picks are stable, with a different order when the day changes.
func TestDailyRotation(t *testing.T) {
	var tracks []model.Track
	for i := range 48 {
		tracks = append(tracks, model.Track{ID: int64(i + 1), LocalPath: fmt.Sprintf("track-%d.flac", i)})
	}
	ids := func(day int) []int64 {
		var out []int64
		for _, tr := range rankLocalSongs(day, nil, nil, [][]model.Track{tracks}) {
			out = append(out, tr.ID)
		}
		return out
	}
	first := ids(150)
	if len(first) != 30 || !slices.Equal(first, ids(150)) || slices.Equal(first, ids(151)) {
		t.Fatal("daily rotation is missing or unstable")
	}
}
