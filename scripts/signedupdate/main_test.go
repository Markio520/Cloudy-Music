package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

//go:embed probe.go.txt
var probe []byte

// Update feeds must keep credentials and queries out of the packaged binary.
func TestFeed(t *testing.T) {
	for _, s := range []string{"", "http://host", "https://:443", "https://user@host", "https://host/?token", "https://host/#fragment"} {
		if validFeed(s) {
			t.Fatal(s)
		}
	}
	if !validFeed("https://host/releases") {
		t.Fatal("rejected HTTPS")
	}
}

// GitHub releases must use versioned asset URLs and cannot share a custom channel.
func TestReleaseChannels(t *testing.T) {
	for _, ch := range []channel{{}, {url: "https://example.org", github: true}, {github: true, deltas: -1}} {
		if _, err := ch.updates("pub"); err == nil {
			t.Fatalf("accepted ambiguous or invalid channel: %+v", ch)
		}
	}
	u, err := (channel{github: true, deltas: 3}).updates("pub")
	if err != nil || u["github"] != githubRepo || u["url"] != nil || u["deltas"] != 3 {
		t.Fatalf("bad release channel: %v %v", u, err)
	}
}

// Exercise the packaged updater against a signed delta, a corrupt fallback
// and a valid fallback. No public release, network key or user profile is used.
func TestUpgrade(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("CLOUDY_UPGRADE_TEST") != "1" {
		t.Skip("opt-in Windows signing test")
	}
	t.Chdir("../..")
	root := t.TempDir()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	read := func(p string) []byte { t.Helper(); b, e := os.ReadFile(p); must(e); return b }
	old, next := filepath.Join(root, "old"), filepath.Join(root, "next")
	var corruptDelta, corruptArchive atomic.Bool
	var deltaBytes, archiveBytes atomic.Int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if filepath.Base(r.URL.Path) != strings.TrimPrefix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile(filepath.Join(next, "windows-amd64", filepath.Base(r.URL.Path)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, ".delta"):
			deltaBytes.Add(int64(len(b)))
			if corruptDelta.Load() {
				b[len(b)/2] ^= 1
			}
		case strings.HasSuffix(r.URL.Path, ".tar.gz"):
			archiveBytes.Add(int64(len(b)))
			if corruptArchive.Load() {
				b[len(b)/2] ^= 1
			}
		}
		w.Write(b)
	}))
	defer server.Close()
	pub, key, err := ed25519.GenerateKey(nil)
	must(err)
	pk, sk := base64.StdEncoding.EncodeToString(pub), base64.StdEncoding.EncodeToString(key)
	// Start from a player-only legacy installation to prove that the
	// updater actually delivers the server files, not just preserves copies.
	must(buildRelease(channel{url: server.URL}, pk, sk, old, "1.0.0", probe, false))
	// Only the builder reads the previous release via loopback. Both clients
	// use the TLS channel above and the test certificate in the probe.
	const manifest = "update-windows-amd64.json"
	base := filepath.Join(old, "windows-amd64")
	var previous map[string]any
	must(json.Unmarshal(read(filepath.Join(base, manifest)), &previous))
	history := httptest.NewServer(http.FileServer(http.Dir(base)))
	defer history.Close()
	previous["url"] = history.URL + "/" + filepath.Base(previous["url"].(string))
	raw, err := json.Marshal(previous)
	must(err)
	must(os.WriteFile(filepath.Join(base, manifest), raw, 0600))
	t.Setenv("MYGO_UPDATER_DELTA_FEEDS", history.URL+"/"+manifest)
	must(build(channel{url: server.URL, deltas: 3}, pk, sk, next, "1.0.1", probe))
	retryDir := filepath.Join(root, "fallback")
	must(os.CopyFS(retryDir, os.DirFS(base)))
	ca := filepath.Join(root, "server.der")
	must(os.WriteFile(ca, server.Certificate().Raw, 0600))
	result := filepath.Join(root, "result")
	profile := filepath.Join(root, "profile")
	must(os.MkdirAll(filepath.Join(profile, "app"), 0700))
	settings := filepath.Join(profile, "app", "settings.json")
	data := "{\"volume\":0.37}"
	must(os.WriteFile(settings, []byte(data), 0600))
	exe := filepath.Join(old, "windows-amd64", "Cloudy Music.exe")
	run := func(want string) {
		t.Helper()
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), "GODEBUG=x509usefallbackroots=1", "PROBE_CA="+ca, "PROBE_RESULT="+result, "CLOUDY_MCP_PROFILE="+profile, "CLOUDY_MCP_SESSION=123")
		must(cmd.Run())
		got := string(read(result))
		t.Log(got)
		must(os.Remove(result))
		if !strings.Contains(got, want) || string(read(settings)) != data {
			t.Fatalf("want %q with intact settings", want)
		}
	}
	checkServer := func(dir string) {
		t.Helper()
		for _, name := range []string{"Cloudy Server.exe", "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "LICENSE", "SHA256SUMS.txt"} {
			src := read(filepath.Join(next, "windows-amd64", "Server", name))
			dst := read(filepath.Join(dir, "Server", name))
			if len(src) == 0 || sha256.Sum256(src) != sha256.Sum256(dst) {
				t.Fatalf("server mismatch: %s", name)
			}
		}
		t.Log("verified all six signed Server payload files")
	}
	noServer := func(dir string) {
		t.Helper()
		if _, e := os.Stat(filepath.Join(dir, "Server")); !os.IsNotExist(e) {
			t.Fatal("unexpected server before authenticated replacement")
		}
	}
	noServer(base)
	noServer(retryDir)
	before := sha256.Sum256(read(exe))
	corruptDelta.Store(true)
	corruptArchive.Store(true)
	run("not signed")
	if sha256.Sum256(read(exe)) != before {
		t.Fatal("bad archive replaced executable")
	}
	noServer(base)
	patch, full := deltaBytes.Swap(0), archiveBytes.Swap(0)
	if patch == 0 || patch >= full {
		t.Fatalf("expected a smaller patch and fallback, got %d and %d bytes", patch, full)
	}
	// The full archive is still corrupt. A successful upgrade must use only the delta.
	corruptDelta.Store(false)
	run("1.0.0 installed 1.0.1")
	if deltaBytes.Swap(0) != patch || archiveBytes.Swap(0) != 0 {
		t.Fatal("healthy upgrade did not fetch exactly one delta and no archive")
	}
	after := sha256.Sum256(read(exe))
	if before == after || after != sha256.Sum256(read(filepath.Join(next, "windows-amd64", filepath.Base(exe)))) {
		t.Fatal("replacement mismatch")
	}
	checkServer(base)
	run("1.0.1 current")
	t.Logf("Delta %d bytes vs full %d bytes, %.2f%% saved", patch, full, 100*(1-float64(patch)/float64(full)))
	exe = filepath.Join(retryDir, filepath.Base(exe))
	corruptDelta.Store(true)
	corruptArchive.Store(false)
	run("1.0.0 installed 1.0.1")
	if deltaBytes.Load() != patch || archiveBytes.Load() != full || sha256.Sum256(read(exe)) != after {
		t.Fatal("corrupt patch did not fall back to the signed full archive")
	}
	checkServer(retryDir)
	t.Logf("SHA256 %x -> %x; settings unchanged", before, after)
}
