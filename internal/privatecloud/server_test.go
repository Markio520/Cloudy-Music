//go:build !android

package privatecloud

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// An authorized device can install a signed package and retain it after revocation.
func TestDevicePackages(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	srv, err := Start(dir, "127.0.0.1:0", "")
	check(err)
	defer srv.Close()
	invite, err := srv.Invite()
	check(err)
	d, err := Pair(t.Context(), invite)
	check(err)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"library","version":"1.0.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Library","endpoint":"https://library.example/resolve"}}`), key)
	check(err)
	check(os.WriteFile(filepath.Join(srv.PackageDir(), "library.cloudysource"), raw, 0600))
	check(os.WriteFile(filepath.Join(srv.PackageDir(), "wrong.cloudysource"), raw, 0600))
	ids, err := d.Packages(t.Context())
	check(err)
	if len(ids) != 1 || ids[0] != "library" {
		t.Fatal(ids)
	}
	p, err := d.Package(t.Context(), ids[0])
	check(err)
	store := sourcepack.Store{Dir: t.TempDir()}
	check(store.Install(p, p.Fingerprint))
	multi, err := sourcepack.Sign([]byte(`{"format":2,"id":"group","version":"2.0.0","minClient":"1.0.0","sources":[{"id":"one","origin":"https://example.invalid","permissions":["network","resolve"],"codecs":["WAV"],"source":{"name":"One","type":"http","endpoint":"https://example.invalid/one"}},{"id":"two","origin":"https://example.invalid","permissions":["network","search","resolve"],"codecs":["FLAC"],"source":{"name":"Two","type":"http","endpoint":"https://example.invalid/two"}}]}`), key)
	check(err)
	check(os.WriteFile(filepath.Join(srv.PackageDir(), "group.cloudysource"), multi, 0600))
	group, err := d.Package(t.Context(), "group")
	check(err)
	if len(group.Sources) != 2 || group.Subscription != "" || group.Fingerprint != p.Fingerprint {
		t.Fatal("v2 package changed in transit")
	}
	check(srv.Revoke(digest(d.Token)))
	if _, err = d.Package(t.Context(), ids[0]); err == nil {
		t.Fatal("revocation ignored")
	}
	entries, err := store.List()
	check(err)
	if len(entries) != 1 || entries[0].Enabled || entries[0].Subscription != "" {
		t.Fatal("installation coupled to server")
	}
}

// An interrupted response can be retried without generating another revision.
func TestSyncRetry(t *testing.T) {
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	invite, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Pair(t.Context(), invite)
	if err != nil {
		t.Fatal(err)
	}
	batch := Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "同步"}}}
	for i := 0; i < 2; i++ {
		out, err := d.Exchange(t.Context(), batch)
		if err != nil || out.After != 1 || len(out.Changes) != 1 {
			t.Fatalf("retry %d: %+v %v", i, out, err)
		}
	}
}
