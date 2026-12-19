package serverui

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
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
