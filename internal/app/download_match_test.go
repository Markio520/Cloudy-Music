package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A scan must leave listener files untouched and never assign another catalog's ID.
func TestFixDownloadLeavesListenersFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artist - song.wav")
	data := offlineWAV(44100)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	items, err := scanDownloadFolder(dir, nil, t.TempDir(), nil)
	if err != nil || len(items) != 1 || items[0].Matched || items[0].Track.ID != downloadFileID(path) {
		t.Fatalf("items %v, %v", items, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("scan changed file: %v", err)
	}
}

// Tagging preserves track and disc, embeds supplied lyrics and leaves an existing sidecar alone.
func TestDownloadTagsAndSidecar(t *testing.T) {
	b, err := os.ReadFile("../player/testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "track.flac")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	item := download.Item{Path: path, Track: model.Track{ID: 123, No: 4, Cd: 2, Name: "song", CustomLyrics: "[00:01]first"}}
	if !writeDownloadTags(item) {
		t.Fatal("tagging failed")
	}
	item.Track.CustomLyrics = "[00:02]second"
	if !writeDownloadTags(item) {
		t.Fatal("retagging failed")
	}
	s, err := local.Read(path)
	if err != nil || s.Track != 4 || s.Disc != 2 || s.Title != "song" || s.NeteaseID != 0 || local.LyricsOf(path) != item.Track.CustomLyrics {
		t.Fatalf("tags %v, %v", s, err)
	}
	got, err := os.ReadFile(download.LyricsPath(path))
	if err != nil || string(got) != "[00:01]first" {
		t.Fatalf("sidecar %q, %v", got, err)
	}
}
