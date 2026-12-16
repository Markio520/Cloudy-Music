package customsource

import (
	"context"
	"errors"
	"testing"
	"time"
)

type searchFixture struct {
	recordingSource
	tracks []Track
}

func (s searchFixture) Search(context.Context, string) ([]Track, error) { return s.tracks, nil }

// A dead original source still identifies the artist, but only the working
// mirror can be selected and the failed source cannot grant downloads.
func TestPlayableOriginalAndMirrors(t *testing.T) {
	cover := Track{Title: "我不难过", Key: "12", Artists: []string{"李荣浩"}}
	original := Track{Title: cover.Title, Key: "42", Artists: []string{"孙燕姿"}, Original: true, Downloadable: true, Lyrics: "[00:01]line"}
	mirror := Track{Title: cover.Title, Key: "12", Artists: original.Artists}
	dead := Track{Title: cover.Title, Key: "2", Artists: []string{"丙"}}
	fuzzy := Track{Title: "我不难过 (Live)", Key: "3", Artists: original.Artists, Original: true}
	source := func(id string, tracks ...Track) Source {
		return searchFixture{recordingSource{id, func(_ context.Context, q Track) (Result, error) {
			if q.SourceID != "" || q.Lyrics != "" || q.Downloadable || q.Quality != "lossless" {
				t.Error("wrong resolve request")
			}
			return Result{SourceName: id + "/" + q.Key}, nil
		}}, tracks}
	}
	m := Manager{sources: []Source{source("a", cover, dead, original), source("b", fuzzy, mirror)}, total: time.Second, timeout: time.Second}
	open := func(ctx context.Context, r Result) (int64, error) {
		if r.SourceName == "a/42" || r.SourceName == "a/2" {
			return 0, errors.New("invalid audio")
		}
		return 320000, nil
	}
	var parts [][]Track
	got, err := m.SearchPlayable(t.Context(), cover.Title, open, func(v []Track) { parts = append(parts, v) })
	if err != nil || len(got) != 3 || got[0].Artists[0] != "孙燕姿" || got[1].Artists[0] != "李荣浩" || got[2].Title != fuzzy.Title {
		t.Fatalf("order: %+v, %v", got, err)
	}
	if got[0].SourceID != "b" || got[0].Downloadable || len(got[0].Candidates) != 1 || got[0].DurationMS != 320000 || got[0].Lyrics != original.Lyrics {
		t.Fatalf("wrong mirror: %+v", got[0])
	}
	for _, part := range parts {
		for _, tr := range part {
			for _, c := range tr.Candidates {
				if c.SourceID == "a" && c.Key != "12" {
					t.Fatal("unverified result published")
				}
			}
		}
	}
	if v, ok := m.Recent(got[0].ID); !ok || v.SourceID != "b" {
		t.Fatal("lost verified recording")
	}
	if !m.available("a") || m.cooling(got[0].ID) {
		t.Fatal("probes blocked the song")
	}
}

// A superseded search cancels the decoder and publishes no late result.
func TestPlayableCancel(t *testing.T) {
	s := searchFixture{recordingSource{"s", func(context.Context, Track) (Result, error) { return Result{}, nil }}, []Track{{Title: "A", Key: "3"}}}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: time.Second}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan struct{})
	_, err := m.SearchPlayable(ctx, "A", func(attempt context.Context, _ Result) (int64, error) {
		cancel()
		<-attempt.Done()
		close(stopped)
		return 30000, nil
	}, func(v []Track) {
		if len(v) > 0 {
			t.Error("canceled song appeared")
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	<-stopped
}
