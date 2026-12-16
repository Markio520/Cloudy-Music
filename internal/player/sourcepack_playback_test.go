package player

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// A saved package still resolves and decodes a whole recording after its distributor shuts down.
func TestSourcePackPlaybackWithoutDistributor(t *testing.T) {
	tone := wavFile(2, 16, false, false, 48000)
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tracks":[{"id":42,"title":"tone","durationMs":1000,"lyrics":"[00:00]tone"}]}`)
	})
	mux.HandleFunc("/resolve", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"url":"http://%s/tone.wav","format":"wav"}`, r.Host)
	})
	mux.HandleFunc("/tone.wav", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "tone.wav", time.Time{}, bytes.NewReader(tone))
	})
	catalog := httptest.NewServer(mux)
	defer catalog.Close()

	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	data, err := json.Marshal(sourcepack.Manifest{
		Format: 1, ID: "test-tone", Version: "1.0.0", MinClient: "1.0.0",
		Origin: catalog.URL, Permissions: []string{"network"},
		Source: customsource.SourceConfig{Name: "Tone", Type: "http", Endpoint: catalog.URL + "/resolve"},
	})
	check(err)
	raw, err := sourcepack.Sign(data, key)
	check(err)
	dist := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(raw) }))
	defer dist.Close()
	ctx := t.Context()
	pkg, err := sourcepack.Fetch(ctx, dist.URL)
	check(err)
	store := sourcepack.Store{Dir: t.TempDir()}
	check(store.Install(pkg, pkg.Fingerprint))
	check(store.SetEnabled(pkg.ID, true))
	dist.Close()
	if store.Refresh(ctx, pkg.ID) == nil {
		t.Fatal("refresh unexpectedly succeeded")
	}

	rows, err := (sourcepack.Store{Dir: store.Dir}).List()
	check(err)
	if len(rows) != 1 || !rows[0].Enabled {
		t.Fatal("lost enabled package")
	}
	src := rows[0].Source
	src.Enabled = rows[0].Enabled
	cfg := customsource.DefaultConfig()
	cfg.Sources = []customsource.SourceConfig{src}
	manager, err := customsource.New(cfg, nil)
	check(err)
	tracks, err := manager.Search(ctx, "tone")
	check(err)
	if len(tracks) != 1 || tracks[0].Lyrics != "[00:00]tone" {
		t.Fatal("missing track or lyrics")
	}
	result, err := CheckFullSource(ctx, manager, tracks[0])
	check(err)
	if !strings.HasSuffix(result, " · 1000 ms") {
		t.Fatalf("unexpected duration: %s", result)
	}
	t.Log(result)
}
