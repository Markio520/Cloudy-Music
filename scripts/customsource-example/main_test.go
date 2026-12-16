package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testHost = "127.0.0.1:8080"

func request(h http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+testHost+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func testLibrary(t *testing.T, dir string) http.Handler {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return library(root, testHost)
}

// The configured ID resolves to FLAC before WAV, and a seek serves only the requested bytes.
func TestLibraryRange(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"7.flac", "7.wav", "8.wav"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("abcdef"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := testLibrary(t, dir)
	if got := request(h, "GET", "/health", "").Code; got != 204 {
		t.Fatalf("health %d", got)
	}
	for id, name := range map[string]string{"7": "7.flac", "8": "8.wav"} {
		res := request(h, "POST", "/resolve", `{"id":`+id+`,"title":"song"}`)
		var r struct {
			URL, Format string
			Size        int64
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &r) != nil || r.URL != "http://"+testHost+"/audio/"+name || r.Size != 6 || r.Format != name[2:] {
			t.Fatalf("resolve %d %s", res.Code, res.Body)
		}
		part := request(h, "GET", "/audio/"+name, "", "Range", "bytes=2-4")
		if part.Code != 206 || part.Body.String() != "cde" || part.Header().Get("Content-Type") != "audio/"+r.Format {
			t.Fatalf("range %d %s %s", part.Code, part.Body, part.Header())
		}
	}
}

// A local browser or a request for any other file must not read the library.
func TestLibraryScope(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"7.wav", "07.wav", "-1.wav", "0.wav", "7.mp3", "secret.flac"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := testLibrary(t, dir)
	for _, path := range []string{"/", "/audio/", "/audio/07.wav", "/audio/-1.wav", "/audio/0.wav", "/audio/7.mp3", "/audio/secret.flac", "/audio/sub%2F7.wav", "/audio/..%5C7.wav"} {
		if got := request(h, "GET", path, "").Code; got != 404 {
			t.Errorf("GET %s: %d", path, got)
		}
	}
	for body, want := range map[string]int{`{}`: 400, `{"id":-7}`: 400, `{"id":7}{}`: 400, `{"id":8}`: 404} {
		if got := request(h, "POST", "/resolve", body).Code; got != want {
			t.Errorf("POST %q: %d", body, got)
		}
	}
	for _, header := range []string{"Origin", "Sec-Fetch-Site"} {
		res := request(h, "GET", "/audio/7.wav", "", header, "null")
		if res.Code != 403 || res.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: %d", header, res.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://other.test:8080/audio/7.wav", nil))
	if w.Code != 403 {
		t.Errorf("wrong host: %d", w.Code)
	}
}

// A symlink named for a song cannot expose a file outside the chosen folder.
func TestLibrarySymlink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(dir, "7.flac")); err != nil {
		t.Skip(err)
	}
	h := testLibrary(t, dir)
	if request(h, "POST", "/resolve", `{"id":7}`).Code != 404 || request(h, "GET", "/audio/7.flac", "").Code != 404 {
		t.Fatal("symlink reachable")
	}
}
