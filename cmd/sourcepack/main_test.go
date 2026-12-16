package main

import (
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"os"
	"path/filepath"
	"testing"
)

// A publisher can sign a mapped source offline without overwriting the private seed.
func TestPublish(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "private.seed")
	manifest := filepath.Join(dir, "manifest.json")
	out := filepath.Join(dir, "test.cloudysource")
	if err := os.WriteFile(manifest, []byte(`{
 "format":1,"id":"offline","version":"1.0.0","minClient":"1.0.0",
 "origin":"https://example.invalid","permissions":["network"],
 "source":{"name":"本机测试","type":"mapped","endpoint":"https://example.invalid/resolve",
 "mapping":{"search":{"method":"GET","fields":{"id":"id","title":"title"}},
 "resolve":{"method":"POST","fields":{"url":"url"}}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"keygen", key}, {"sign", key, manifest, out}, {"verify", out}} {
		if err := run(args); err != nil {
			t.Fatal(err)
		}
	}
	if run([]string{"keygen", key}) == nil || run([]string{"sign", key, manifest, out}) == nil {
		t.Fatal("overwritten")
	}
	p, err := sourcepack.ReadFile(out)
	if err != nil || p.Source.Mapping.Search.Fields["id"] != "id" {
		t.Fatal(err)
	}
}
