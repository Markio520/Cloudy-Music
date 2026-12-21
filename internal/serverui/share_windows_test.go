package serverui

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestConfirmedShare(t *testing.T) {
	_, key, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	pkg, e := sourcepack.Sign([]byte(`{"format":1,"id":"test-share","version":"1.0.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Memory","endpoint":"https://library.example/resolve"}}`), key)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "导入 文件.cloudysource")
	if e = os.WriteFile(path, pkg, 0600); e != nil {
		t.Fatal(e)
	}
	if ok, e := publish(dir, path, func(sourcepack.Preview) bool { return false }); ok || e != nil || len(sharedFiles(dir)) != 0 {
		t.Fatal("cancelled share", e)
	}
	confirm := func(p sourcepack.Preview) bool { return p.ID == "test-share" && p.Fingerprint != "" }
	if ok, e := publish(dir, path, confirm); !ok || e != nil {
		t.Fatal(e)
	}
	files := sharedFiles(dir)
	if len(files) != 1 || files[0] != "test-share.cloudysource" {
		t.Fatal(files)
	}
	if ok, e := publish(dir, path, confirm); ok || e == nil {
		t.Fatal("overwrote source")
	}
	if e = os.WriteFile(path, []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if ok, e := publish(dir, path, func(sourcepack.Preview) bool { t.Fatal("offered invalid source"); return true }); ok || e == nil {
		t.Fatal("invalid package accepted")
	}
}

func TestPackDraftRoundTrip(t *testing.T) {
	root, server := t.TempDir(), t.TempDir()
	d := packDraft{name: "家里的音乐", endpoint: "https://music.example.org/resolve", search: "https://music.example.org/search"}
	b, err := d.signed(root)
	if err != nil {
		t.Fatal(err)
	}
	p, err := sourcepack.Parse(b)
	if err != nil || p.Source.Name != d.name || p.Source.Enabled {
		t.Fatal("invalid HTTP pack", err)
	}
	if ok, err := publishBytes(server, b, func(sourcepack.Preview) bool { return true }); !ok || err != nil {
		t.Fatal(err)
	}
	d.kind = 1
	d.mapping = `{"search":{"method":"GET","fields":{"id":"id","title":"title"}},"resolve":{"method":"GET","fields":{"url":"url"}}}`
	b, err = d.signed(root)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := sourcepack.Parse(b)
	if err != nil || p2.Fingerprint != p.Fingerprint || p2.Source.Type != "mapped" {
		t.Fatal("publisher or mapping changed", err)
	}
	d.endpoint = "https://music.example.org/resolve?token=example"
	if _, err := d.signed(root); err == nil {
		t.Fatal("accepted a query string in a shared URL")
	}
	// Non-HTTPS non-loopback URL should surface the specific validation reason.
	d.endpoint = "http://music.example.org/resolve"
	if _, err := d.signed(root); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected specific HTTPS validation error, got %v", err)
	}
	// publishBytes should preserve specific sourcepack.Parse errors.
	if _, err := publishBytes(server, []byte("not-json"), func(sourcepack.Preview) bool { return true }); err == nil || !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("expected specific parse error in publishBytes, got %v", err)
	}
}
