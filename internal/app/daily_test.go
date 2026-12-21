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

func TestDailyRotationWithLikesAndRecent(t *testing.T) {
	var tracks []model.Track
	artists := []string{"Artist A", "Artist B", "Artist C", "Artist D"}
	for i := range 24 {
		tracks = append(tracks, model.Track{
			ID:        int64(i + 1),
			Name:      fmt.Sprintf("Song %d", i+1),
			Artists:   []model.Artist{{Name: artists[i%len(artists)]}},
			Album:     model.Album{Name: fmt.Sprintf("Album %d", i%6)},
			LocalPath: fmt.Sprintf("track-%d.flac", i),
		})
	}
	likes := []model.Track{{
		ID:        999,
		Name:      "Seed Like",
		Artists:   []model.Artist{{Name: "Artist A"}},
		Album:     model.Album{Name: "Album 0"},
		LocalPath: "seed.flac",
	}}
	recent := tracks[:6]
	ids := func(day int) []int64 {
		var out []int64
		for _, tr := range rankLocalSongs(day, likes, recent, [][]model.Track{tracks}) {
			out = append(out, tr.ID)
		}
		return out
	}
	day1 := ids(2026350)
	day1Again := ids(2026350)
	if !slices.Equal(day1, day1Again) {
		t.Fatal("same-day picks with likes should remain deterministic")
	}
	rotated := false
	for d := 2026351; d <= 2026355; d++ {
		if !slices.Equal(day1, ids(d)) {
			rotated = true
			break
		}
	}
	if !rotated {
		t.Fatal("daily picks with likes/recent did not rotate across days")
	}
}
