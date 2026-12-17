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
	if err := os.WriteFile(manifest, []byte(`{"format":2,"id":"demo","version":"1.0.0","minClient":"1.0.0","sources":[{"id":"a","origin":"https://example.invalid","permissions":["network","resolve"],"codecs":["WAV"],"source":{"name":"A","type":"http","endpoint":"https://example.invalid/a"}},{"id":"b","origin":"https://example.invalid","permissions":["network","search","resolve"],"codecs":["FLAC"],"source":{"name":"B","type":"http","endpoint":"https://example.invalid/b"}}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(dir, "v2.cloudysource")
	if err := run([]string{"sign", key, manifest, second}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify", second}); err != nil {
		t.Fatal(err)
	}
	group, err := sourcepack.ReadFile(second)
	if err != nil || len(group.Sources) != 2 || group.Fingerprint != p.Fingerprint {
		t.Fatal("multi-source publication failed")
	}
}
