package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

const droppedJSON = `{"name":"Sample","type":"http","endpoint":"https://demo.example/resolve?key=secret","enabled":true}`

func TestDroppedSourcesReviewed(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 880, 580)
	path := filepath.Join(t.TempDir(), "音乐 配置.JSON")
	if err := os.WriteFile(path, []byte(droppedJSON), 0600); err != nil {
		t.Fatal(err)
	}
	a.dropSource(path)
	wait(t, posts, "json preview")()
	settle(tt)
	if !a.sources.open || a.sources.packs.dialog.mode != "json-review" || len(a.sources.config.Sources) != 0 {
		t.Fatal("expected review before import")
	}
	saveFixFrame(t, tt, "json-review.png")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	wait(t, posts, "json save")()
	settle(tt)
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Enabled || a.pl.CustomSources.Load() != nil {
		t.Fatal("did not save disabled snapshot")
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"drop","version":"1.0.0","minClient":"1.0.0","origin":"https://cloud.example","permissions":["network"],"source":{"type":"http","name":"Cloud","endpoint":"https://cloud.example/resolve"}}`), priv)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "声音.cloudysource")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	a.dropSource(path)
	wait(t, posts, "pack preview")()
	settle(tt)
	if !a.sources.open || a.sources.packs.dialog.mode != "install" || len(a.sources.packs.entries) != 0 {
		t.Fatal("missing pack preview")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.sources.open || len(a.sources.packs.entries) != 0 {
		t.Fatal("cancel installed pack")
	}
}

func TestManualLinkPreview(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 960, 680)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/", 302)
		case "/big":
			w.Write([]byte(strings.Repeat(" ", sourceImportLimit+1)))
		default:
			w.Write([]byte(droppedJSON))
		}
	}))
	defer srv.Close()
	for _, address := range []string{"http://unsafe.example", srv.URL + "?token=x", srv.URL + "/redirect", srv.URL + "/big"} {
		if _, err := sourcepack.FetchImport(t.Context(), address); err == nil {
			t.Fatal("accepted invalid import")
		}
	}
	if hits.Load() != 2 {
		t.Fatal("unexpected fetch")
	}
	a.sources.openPack("json-url", sourcepack.Preview{})
	settle(tt)
	if err := tt.Click("音源链接"); err != nil {
		t.Fatal(err)
	}
	tt.Type(srv.URL)
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	wait(t, posts, "link preview")()
	settle(tt)
	if !a.sources.open || a.sources.packs.dialog.mode != "json-review" || hits.Load() != 3 {
		t.Fatal("missing link review")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.sources.open || len(a.sources.config.Sources) != 0 {
		t.Fatal("cancel saved config")
	}
}
