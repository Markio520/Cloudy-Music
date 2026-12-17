package app

import (
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"io"
	"net/http"
	"testing"
	"time"
)

// A playback-only pin cannot inherit another candidate's download button.
func TestPinnedCandidateDownloadPermission(t *testing.T) {
	a := newTestApp()
	tr := model.Track{ID: 44, Name: "sample", SourceID: "a", SourceKey: "1", Downloadable: true, Candidates: []customsource.Candidate{{SourceID: "a", Key: "1", Downloadable: true}, {SourceID: "b", Key: "1"}}}
	for _, pin := range []string{"a", "b", "missing", ""} {
		tr.PinnedSource = pin
		has := false
		for _, group := range a.independentSongActions(tr) {
			for _, item := range group {
				if item.label == "下载到本机" {
					has = true
				}
			}
		}
		if has != (pin == "" || pin == "a") {
			t.Errorf("download with pin %q: %v", pin, has)
		}
	}
}

// Removing a source must cancel the in-flight request before it can publish a file.
func TestDownloadsStopOnSourceChange(t *testing.T) {
	a := testDownloadApp(t)
	started, stopped, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	a.pl.CustomSources.Store(offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
			close(stopped)
		case <-release:
		}
	}))
	defer close(release)
	a.downloadIndependent(model.Track{ID: 15, Name: "song", Downloadable: true})
	wait(t, started, "resolver")
	a.pl.CustomSources.Store(nil)
	a.sourcesChanged()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("download still running")
	}
}

// An unrelated lookup must not replace the credits of the visible results.
func TestOriginalCreditsBelongToSearch(t *testing.T) {
	a := newTestApp()
	found := []customsource.Track{{ID: 7, Key: "same", SourceID: "a", Original: true}, {ID: 7, Key: "same", SourceID: "b"}}
	tracks := catalogSongs(found)
	a.catalog.searching.originals = searchCredits(found)
	if !a.isSearchOriginal(&tracks[0]) || a.isSearchOriginal(&tracks[1]) {
		t.Fatal("mixed source credits")
	}
	a.catalog.searching.clear()
	if a.isSearchOriginal(&tracks[0]) {
		t.Fatal("credit survived a new query")
	}
}
