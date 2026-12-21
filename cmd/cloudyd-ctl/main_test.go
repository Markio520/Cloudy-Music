package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractAndUnescapeJSON(t *testing.T) {
	if got := unescapeJSON(`D:\\云#%\u0026备份\\a.sqlite`); got != `D:\云#%&备份\a.sqlite` {
		t.Fatalf("escaped backup path: %q", got)
	}
	raw := `{"path":"C:\\Users\\test\\backup-20261218.sqlite","ok":true}`
	got := unescapeJSON(extractJSONString(raw, `"path":"`))
	want := `C:\Users\test\backup-20261218.sqlite`
	if got != want {
		t.Fatalf("want %q, got %q", want, got)
	}
	ctrl := `{"addr":"127.0.0.1:54321","token":"abcdef123456","pid":1234}`
	if a := extractJSONString(ctrl, `"addr":"`); a != "127.0.0.1:54321" {
		t.Fatalf("bad addr: %q", a)
	}
	if tok := extractJSONString(ctrl, `"token":"`); tok != "abcdef123456" {
		t.Fatalf("bad token: %q", tok)
	}
}

func TestPostControlLargeResponseNoChunking(t *testing.T) {
	const token = "test-control-token"
	// > 4 KiB payload exceeds net/http's 2 KiB auto-flush threshold where HTTP/1.1 switches to chunked encoding.
	want := `{"devices":["` + strings.Repeat("a", 6000) + `"]}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 || r.ProtoMinor != 0 {
			w.WriteHeader(http.StatusHTTPVersionNotSupported)
			return
		}
		if r.Header.Get("X-Cloudy-Control-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(want))
	}))
	defer ts.Close()

	addr := strings.TrimPrefix(ts.URL, "http://")
	got, err := postControl(addr, token, "/control/devices", "")
	if err != nil {
		t.Fatalf("postControl failed: %v", err)
	}
	if got != want {
		t.Fatalf("response mismatch (len=%d want=%d): prefix=%q", len(got), len(want), got[:min(40, len(got))])
	}
}
