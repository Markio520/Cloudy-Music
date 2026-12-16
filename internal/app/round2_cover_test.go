package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestTemporaryCoverURLClassification(t *testing.T) {
	cases := map[string]bool{
		"https://cdn.example/cover.jpg?signature=AA":                        true,
		"https://cdn.example/cover.jpg?token=AA":                            true,
		"https://cdn.example/cover.jpg?expires=123&e=AA":                    true,
		"https://user:pass@cdn.example/cover.jpg":                           true,
		"https://cdn.example/cover.jpg":                                     false,
		"https://cdn.example/cover.jpg?w=300&h=300":                         false,
		"https://cdn.example/cover.jpg?param=300y300":                       false,
		"C:/Users/me/cover.png":                                             false,
		"D:/Music/cover.jpg":                                                false,
		model.EncodeCoverRef(model.CoverRef{SourceID: "a", SourceKey: "k"}): false,
	}
	for raw, want := range cases {
		if got := temporaryCoverURL(raw); got != want {
			t.Errorf("temporaryCoverURL(%q)=%v want %v", raw, got, want)
		}
	}
}

func TestPersistentTrackCoverReference(t *testing.T) {
	item := catalogSongs([]customsource.Track{{
		ID: 2, Title: "test", SourceID: "demo", Key: "k",
		CoverURL: "https://example.invalid/cover?signature=REVIEW_FAKE_TOKEN",
	}})[0]
	if !strings.Contains(item.Album.PicURL, "REVIEW_FAKE_TOKEN") {
		t.Fatal("fixture did not keep its in-memory cover URL")
	}
	p := persistentTrack(item)
	if strings.Contains(p.Album.PicURL, "REVIEW_FAKE_TOKEN") || strings.Contains(p.Album.PicURL, "signature=") {
		t.Fatalf("persistent cover leaked: %q", p.Album.PicURL)
	}
	ref, ok := model.DecodeCoverRef(p.Album.PicURL)
	if !ok || ref.SourceID != "demo" || ref.SourceKey != "k" || ref.Title != "test" {
		t.Fatalf("cover ref lost: %+v %v %q", ref, ok, p.Album.PicURL)
	}
	if item.Album.PicURL != "https://example.invalid/cover?signature=REVIEW_FAKE_TOKEN" {
		t.Fatal("in-memory URL was changed")
	}

	public := item
	public.Album.PicURL = "https://cdn.example/cover.jpg"
	if got := persistentTrack(public).Album.PicURL; got != public.Album.PicURL {
		t.Fatalf("public cover was changed: %q", got)
	}
	local := item
	local.Album.PicURL = "C:/Users/me/own-cover.png"
	if got := persistentTrack(local).Album.PicURL; got != local.Album.PicURL {
		t.Fatalf("local cover was changed: %q", got)
	}
}

func TestCoverReferenceReresolvesAfterRestart(t *testing.T) {
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var searches int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			searches++
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"tracks":[{"id":5,"title":"cover test","artists":["singer"],"durationMs":1000,"coverUrl":"http://` + r.Host + `/art?signature=FRESH_TOKEN"}]}`))
		case "/art":
			w.Write(imageBytes.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Name: "cover test", Type: "http", Endpoint: srv.URL + "/resolve", Enabled: true}}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.pl.CustomSources.Store(m)

	found, err := m.Search(context.Background(), "cover test")
	if err != nil || len(found) != 1 {
		t.Fatalf("search: %v %v", found, err)
	}
	persisted := persistentTrack(catalogSongs(found)[0])
	if !strings.HasPrefix(persisted.Album.PicURL, model.CoverRefPrefix) {
		t.Fatalf("not a cover ref: %q", persisted.Album.PicURL)
	}
	// A restart loses the old URL; the ref asks the source again.
	got, err := a.fetchIndependentCover(persisted.Album.PicURL, 2000)
	if err != nil || !bytes.Equal(got, imageBytes.Bytes()) {
		t.Fatalf("cover ref did not re-resolve: %v", err)
	}
	if searches == 0 {
		t.Fatal("source was not asked again")
	}
}

func TestCoverSignatureNotPersistedOrBackedUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	item := catalogSongs([]customsource.Track{{
		ID: 2, Title: "test", SourceID: "demo", Key: "k",
		CoverURL: "https://example.invalid/cover?signature=REVIEW_FAKE_TOKEN",
	}})[0]
	round2Like(t, db, item)
	var raw []byte
	if err := db.QueryRow("SELECT track FROM entries WHERE playlist=-1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("REVIEW_FAKE_TOKEN")) {
		t.Fatal("signature persisted in entries.track")
	}
	var stored model.Track
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if _, ok := model.DecodeCoverRef(stored.Album.PicURL); !ok {
		t.Fatalf("persisted cover is not a ref: %q", stored.Album.PicURL)
	}
	db.Close()
	backup, err := backupLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("REVIEW_FAKE_TOKEN")) {
		t.Fatal("signature persisted in backup")
	}
}

func TestCoverSignatureNotPersistedInHistorySession(t *testing.T) {
	item := catalogSongs([]customsource.Track{{
		ID: 2, Title: "test", SourceID: "demo", Key: "k",
		CoverURL: "https://example.invalid/cover?token=REVIEW_FAKE_TOKEN",
	}})[0]
	played := []playedSong{{Track: item, At: 1}}
	b, _ := json.Marshal(persistentPlayed(played))
	if bytes.Contains(b, []byte("REVIEW_FAKE_TOKEN")) {
		t.Fatal("token persisted in history")
	}
	q := persistentTracks([]model.Track{item})
	b, _ = json.Marshal(q)
	if bytes.Contains(b, []byte("REVIEW_FAKE_TOKEN")) {
		t.Fatal("token persisted in session queue")
	}
	// The in-memory track still has the live URL.
	if !strings.Contains(item.Album.PicURL, "REVIEW_FAKE_TOKEN") {
		t.Fatal("in-memory URL was changed")
	}
}

func TestListenLedgerKeepsNoCoverSignature(t *testing.T) {
	item := catalogSongs([]customsource.Track{{
		ID: 2, Title: "test", SourceID: "demo", Key: "k",
		CoverURL: "https://example.invalid/cover?signature=REVIEW_FAKE_TOKEN",
	}})[0]
	kept := keptTrack(item)
	b, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("REVIEW_FAKE_TOKEN")) {
		t.Fatal("cover signature persisted in listening ledger")
	}
	if !strings.HasPrefix(kept.Album.PicURL, model.CoverRefPrefix) {
		t.Fatalf("ledger cover not a ref: %q", kept.Album.PicURL)
	}
}
