//go:build !android

package privatecloud

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func fakeBridgeBinary(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*17 + 3)
	}
	return b
}

func signedBridgeManifest(t *testing.T, key ed25519.PrivateKey, version string, bin []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(bin)
	m := bridgecomponent.Manifest{
		Schema: 1, Component: bridgecomponent.Component, Version: version, OS: "windows", Arch: "amd64",
		Protocol: bridgecomponent.Protocol, Size: int64(len(bin)), SHA256: hex.EncodeToString(sum[:]),
		MinClient: "1.0.0", Notes: "test",
	}
	b, _ := json.Marshal(m)
	raw, err := bridgecomponent.Sign(b, key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func stageBridgeFile(t *testing.T, srv *Server, raw, bin []byte) {
	t.Helper()
	p, err := bridgecomponent.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srv.BridgeDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.BridgeDir(), p.SHA256+".exe"), bin, 0600); err != nil {
		t.Fatal(err)
	}
	name := p.Component + "-" + p.Version + "-" + p.OS + "-" + p.Arch + ".cloudybridge"
	if err := os.WriteFile(filepath.Join(srv.BridgeDir(), name), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestBridgeDistributionEndpoints(t *testing.T) {
	dir := t.TempDir()
	srv, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	invite, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), invite)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	bin := fakeBridgeBinary(bridgecomponent.MinBinary)
	raw := signedBridgeManifest(t, priv, "1.3.0", bin)
	stageBridgeFile(t, srv, raw, bin)

	items, err := dev.BridgeManifests(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 manifest, got %d", len(items))
	}
	p, err := bridgecomponent.VerifyTrusted(items[0], pub)
	if err != nil {
		t.Fatalf("trusted verification failed: %v", err)
	}
	if p.Version != "1.3.0" || p.SHA256 == "" {
		t.Fatalf("unexpected manifest: %+v", p.Manifest)
	}
	got, err := dev.BridgeBinary(t.Context(), p.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(bin) {
		t.Fatal("downloaded binary differs from staged binary")
	}
	// Unknown digest is refused.
	if _, err := dev.BridgeBinary(t.Context(), "0000000000000000000000000000000000000000000000000000000000000000"); err == nil {
		t.Fatal("unknown digest served")
	}
	// Malformed digest is refused without touching the filesystem.
	if _, err := dev.BridgeBinary(t.Context(), "../etc"); err == nil {
		t.Fatal("malformed digest accepted")
	}

	// A tampered executable no longer matches the manifest: neither listed nor served.
	tampered := append([]byte(nil), bin...)
	tampered[len(tampered)-1] ^= 0xff
	path := filepath.Join(srv.BridgeDir(), p.SHA256+".exe")
	orig, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, orig.ModTime(), orig.ModTime()); err != nil {
		t.Fatal(err)
	}
	// Administrators can replace files outside this process. Do not help the
	// server by invalidating its cache before exercising the public endpoint.
	if items, err := dev.BridgeManifests(t.Context()); err != nil || len(items) != 0 {
		t.Fatalf("tampered binary still listed: %v %d", err, len(items))
	}
	if _, err := dev.BridgeBinary(t.Context(), p.SHA256); err == nil {
		t.Fatal("tampered binary still served")
	}
	if err := os.WriteFile(path, bin, 0600); err != nil {
		t.Fatal(err)
	}
	if restored, err := dev.BridgeManifests(t.Context()); err != nil || len(restored) != 1 {
		t.Fatalf("repaired binary remained hidden: %v %d", err, len(restored))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := dev.BridgeBinary(t.Context(), p.SHA256); err == nil {
		t.Fatal("deleted binary still available")
	}

	// A manifest signed by an unknown key is served as bytes but the client's
	// trusted verification rejects it (the server never vouches for signers).
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	bin2 := fakeBridgeBinary(bridgecomponent.MinBinary + 10)
	raw2 := signedBridgeManifest(t, other, "1.4.0", bin2)
	stageBridgeFile(t, srv, raw2, bin2)
	items, err = dev.BridgeManifests(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatalf("expected only the valid manifest, got %d (%v)", len(items), err)
	}
	if _, err := bridgecomponent.VerifyTrusted(items[0], pub); err == nil {
		t.Fatal("manifest from untrusted key verified")
	}

	// Unauthorized and revoked devices get nothing.
	if err := srv.Revoke(digest(dev.Token)); err != nil {
		t.Fatal(err)
	}
	if _, err := dev.BridgeManifests(t.Context()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked device listed manifests: %v", err)
	}
	if _, err := dev.BridgeBinary(t.Context(), p.SHA256); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked device downloaded binary: %v", err)
	}
}

func TestPackageInfoListsMetadata(t *testing.T) {
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	invite, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), invite)
	if err != nil {
		t.Fatal(err)
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"library","version":"1.2.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Library","endpoint":"https://library.example/resolve"}}`), key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.PackageDir(), "library.cloudysource"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.PackageDir(), "broken.cloudysource"), []byte("{not a package"), 0600); err != nil {
		t.Fatal(err)
	}
	infos, err := dev.PackageInfos(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 {
		t.Fatalf("want 1 info, got %d", len(infos))
	}
	info := infos[0]
	sum := sha256.Sum256(raw)
	if info.ID != "library" || info.Format != 1 || info.Version != "1.2.0" || info.Size != int64(len(raw)) ||
		info.SHA256 != hex.EncodeToString(sum[:]) || info.Fingerprint == "" {
		t.Fatalf("unexpected info: %+v", info)
	}
	if len(info.Sources) != 1 || info.Sources[0].Origin != "https://library.example" || len(info.Sources[0].Permissions) == 0 {
		t.Fatalf("source metadata missing: %+v", info.Sources)
	}
	// The old list endpoint still returns IDs only, for old clients.
	ids, err := dev.Packages(t.Context())
	if err != nil || len(ids) != 1 || ids[0] != "library" {
		t.Fatalf("legacy Packages changed: %v %v", ids, err)
	}
	// The bytes still verify on the client.
	p, err := dev.Package(t.Context(), "library")
	if err != nil || p.Fingerprint != info.Fingerprint {
		t.Fatalf("package download changed: %v", err)
	}
}

func TestNewClientFallsBackOnOldServer(t *testing.T) {
	// An old server answers 404 for the new endpoints.
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/packages" {
			_, _ = w.Write([]byte(`["legacy"]`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer old.Close()
	dev := Device{Base: old.URL, Token: ID(), Library: ID()}
	if _, err := dev.PackageInfos(t.Context()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("want ErrUnsupported for package-info, got %v", err)
	}
	if _, err := dev.BridgeManifests(t.Context()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("want ErrUnsupported for bridge, got %v", err)
	}
	// The legacy path keeps working.
	ids, err := dev.Packages(t.Context())
	if err != nil || len(ids) != 1 || ids[0] != "legacy" {
		t.Fatalf("legacy Packages broke: %v %v", ids, err)
	}
}

func TestBridgeManifestCacheAndEviction(t *testing.T) {
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	bin := fakeBridgeBinary(bridgecomponent.MinBinary)
	raw := signedBridgeManifest(t, priv, "1.5.0", bin)
	stageBridgeFile(t, srv, raw, bin)

	items, err := dev.BridgeManifests(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatalf("BridgeManifests: len=%d err=%v", len(items), err)
	}
	manifestName := bridgecomponent.Component + "-1.5.0-windows-amd64.cloudybridge"
	srv.bridgeMu.Lock()
	_, cached := srv.bridgeCache[manifestName]
	srv.bridgeMu.Unlock()
	if !cached {
		t.Fatal("manifest not stored in bridgeCache")
	}
	// Remove manifest and confirm cache entry is evicted on next listing.
	if err := os.Remove(filepath.Join(srv.BridgeDir(), manifestName)); err != nil {
		t.Fatal(err)
	}
	items, err = dev.BridgeManifests(t.Context())
	if err != nil || len(items) != 0 {
		t.Fatalf("expected 0 manifests after delete, got %d err=%v", len(items), err)
	}
	srv.bridgeMu.Lock()
	_, stillCached := srv.bridgeCache[manifestName]
	srv.bridgeMu.Unlock()
	if stillCached {
		t.Fatal("deleted manifest was not evicted from bridgeCache")
	}
}
