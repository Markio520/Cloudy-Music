package library

import (
	"fmt"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestPolishCoreManualOrderAndCatalog(t *testing.T) {
	songs := []model.Track{
		{ID: 5, Name: "晴天 Mix", LocalPath: "a.wav"},
		{ID: 3, Name: "晴天 Mix (Live)", LocalPath: "b.wav"},
		{ID: 1, Name: "晴天 Mix", LocalPath: "c.wav"},
	}
	pl := model.Playlist{Tracks: songs}
	if !ReorderTracks(&pl, []int64{1, 3}, 5) || !ListedIn(pl.Tracks, []int64{3, 1, 5}) || !ListedIn(songs, []int64{5, 3, 1}) {
		t.Fatal("manual order or previous snapshot changed")
	}
	var search customsource.CatalogSearch[model.Track]
	for query, want := range map[string]int{"晴天 mix": 3, " MIX (LIVE) ": 1, "晴天": 3} {
		got, n := search.Merge(query, [][]model.Track{pl.Tracks, songs}, nil, func(t model.Track) string { return t.LocalPath }, func(t model.Track) string { return t.Name })
		if n != want || got[0].ID != 3 {
			t.Fatalf("%s: n=%d", query, n)
		}
	}
}

func BenchmarkPolishCorePicker(b *testing.B) {
	for _, n := range []int{0, 1000, 10000, 50000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			pool := make([]model.Track, n)
			for i := range pool {
				pool[i] = model.Track{ID: int64(i + 1), Name: "晴天 Mix", SourceID: "test", SourceKey: fmt.Sprint(i)}
			}
			pl := model.Playlist{Tracks: pool[:n/10]}
			b.ReportAllocs()
			for b.Loop() {
				if got := PickerCandidates(&pl, pool, pool); len(got) != n-n/10 {
					b.Fatal(len(got))
				}
			}
		})
	}
}
