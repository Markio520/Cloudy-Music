//go:build windows

package lxworker_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/lxhost"
	"github.com/Markio520/Cloudy-Music/internal/lxwire"
	"github.com/Markio520/Cloudy-Music/internal/lxworker"
)

// Use the test binary as the worker to exercise the real Windows Job and IPC
// with the original browser-free samples and no external catalogue traffic.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--cloudy-lx-worker" {
		if lxworker.Run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestLXWorkerProcessFixtures(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected request credentials or method")
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/search":
			json.NewEncoder(w).Encode(map[string]any{"tracks": []map[string]string{{"id": "17", "title": r.URL.Query().Get("q")}}})
		case "/musicUrl":
			json.NewEncoder(w).Encode(map[string]string{"url": "http://" + r.Host + "/media/" + r.URL.Query().Get("quality")})
		case "/lyric":
			json.NewEncoder(w).Encode(map[string]string{"text": "[00:00]星"})
		case "/pic":
			json.NewEncoder(w).Encode(map[string]string{"url": "http://" + r.Host + "/cover"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	data, err := os.ReadFile("../../scripts/lxprobe/fixtures.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range []string{"desktop", "mobile"} {
		script := strings.ReplaceAll(string(data), "export function", "function") + "\n" + env + "(globalThis.lx);"
		job := lxwire.Job{Script: script, Action: "init", Env: env, Origin: srv.URL, Source: "demo", ID: "17", Keyword: "星"}
		raw, err := lxhost.Run(t.Context(), job)
		var sources map[string]json.RawMessage
		if err != nil || json.Unmarshal(raw, &sources) != nil || sources["demo"] == nil {
			t.Fatal("init", err)
		}
		invoke := func(action, quality, want string) {
			t.Helper()
			job.Action = action
			job.Quality = quality
			raw, err := lxhost.Run(t.Context(), job)
			if err != nil || string(raw) != want {
				t.Fatalf("%s %s: %s %v count %d", env, action, raw, err, requests.Load())
			}
		}
		if env == "desktop" {
			invoke("search", "", `[{"id":"17","title":"星"}]`)
			invoke("lyric", "", `{"lyric":"[00:00]星"}`)
			invoke("pic", "", `"`+srv.URL+`/cover"`)
			invoke("musicUrl", "flac", `"`+srv.URL+`/media/flac"`)
		} else {
			invoke("musicUrl", "320k", `"`+srv.URL+`/media/320k"`)
		}
	}
	if requests.Load() != 5 {
		t.Fatal("unexpected HTTP request count", requests.Load())
	}
}
