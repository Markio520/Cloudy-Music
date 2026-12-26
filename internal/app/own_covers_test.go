package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func testPNG(t *testing.T) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

// A cover chosen for a song stays in Cloudy: the file is not written to,
// the song shows it through a rescan, and the one before comes back.
func TestOwnCoverForSong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	a.settings.path = filepath.Join(dir, "settings.json")
	song := filepath.Join(dir, "music", "a.mp3")
	os.MkdirAll(filepath.Dir(song), 0o700)
	os.WriteFile(song, []byte("audio"), 0o644)
	a.dl.items = []download.Item{{Path: song, Track: model.Track{ID: -1, Name: "A", Album: model.Album{PicURL: "C:/embedded.jpg"}}}}
	key := ownSongKey(song)
	if err := a.setOwnCover(key, song, testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	own := a.dl.items[0].Track.Album.PicURL
	if own == "C:/embedded.jpg" || filepath.Dir(own) != a.ownCoversDir() {
		t.Fatalf("song shows %q", own)
	}
	if b, _ := os.ReadFile(song); string(b) != "audio" {
		t.Fatal("the song's file was written to")
	}
	// Read again from the folder, it shows the listener's still.
	a.dl.items = []download.Item{{Path: song, Track: model.Track{ID: -1, Album: model.Album{PicURL: "C:/embedded.jpg"}}}}
	a.ownCovers = ownCovers{}
	a.noteDownloads()
	if a.dl.items[0].Track.Album.PicURL != own {
		t.Fatalf("after a rescan the song shows %q", a.dl.items[0].Track.Album.PicURL)
	}
	if len(a.ownCoverActions(key, song)) != 2 {
		t.Fatal("no row to have the old cover back")
	}
	a.resetOwnCover(key, song)
	if got := a.dl.items[0].Track.Album.PicURL; got != "C:/embedded.jpg" {
		t.Fatalf("reset to %q", got)
	}
	if _, err := os.Stat(own); err == nil {
		t.Error("the copy stayed")
	}
}

func TestOwnCoverIndexSurvivesInterruptedReset(t *testing.T) {
	a := newTestApp()
	dir := t.TempDir()
	a.settings.path = filepath.Join(dir, "settings.json")
	a.lib.index = filepath.Join(dir, "local-music.json")
	a.lib.indexLoaded = true
	path := filepath.Join(dir, "example.wav")
	key := ownSongKey(path)
	orig := filepath.Join(dir, "original.png")
	a.setLibrary([]download.Item{{Path: path, Track: model.Track{ID: -1, Name: "A", Album: model.Album{PicURL: orig}}}})
	if err := a.setOwnCover(key, path, testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	chosen := a.lib.items[0].Track.Album.PicURL
	if chosen == orig || !a.ownsCoverCopy(key, chosen) {
		t.Fatal("lost the custom artwork")
	}
	// Simulate a crash after resetting the cover but before either music
	// index can be written again. Keep the previous snapshot on disk.
	a.lib.indexLoaded = false
	a.resetOwnCover(key, path)
	recovered, err := a.libraryStore().Load()
	if err != nil || len(recovered) != 1 || recovered[0].Track.Album.PicURL != orig {
		t.Fatalf("the previous music index no longer points to the original cover: %+v %v", recovered, err)
	}
}

// A playlist's chosen cover is the one it shows everywhere.
func TestOwnCoverForPlaylist(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.useOwnCovers()
	defer func() { model.PlaylistCover = nil }()
	pl := &model.Playlist{ID: 42, CoverURL: "https://art.example/x.jpg"}
	if err := a.setOwnCover(ownPlaylistKey(42), "", testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	if got := pl.Cover(); filepath.Dir(got) != a.ownCoversDir() {
		t.Fatalf("playlist shows %q", got)
	}
	a.resetOwnCover(ownPlaylistKey(42), "")
	if pl.Cover() != pl.CoverURL {
		t.Fatal("not back to NetEase's")
	}
}
