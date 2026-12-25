package sourcepack

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/netproxy/proxytest"
)

func manifest(origin string) Manifest {
	return Manifest{1, "test-catalog", "1.0.0", "1.0.0", origin, []string{"network"}, customsource.SourceConfig{Name: "测试", Type: "http", Endpoint: origin + "/resolve"}}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func signed(t *testing.T, m Manifest, k ed25519.PrivateKey) []byte {
	t.Helper()
	data, err := json.Marshal(m)
	check(t, err)
	raw, err := Sign(data, k)
	check(t, err)
	return raw
}

// Keep the last working package through failed refreshes and reject roll-forward to a replayed version.
func TestLifecycle(t *testing.T) {
	_, k, err := ed25519.GenerateKey(rand.Reader)
	check(t, err)
	_, other, err := ed25519.GenerateKey(rand.Reader)
	check(t, err)
	s := Store{t.TempDir()}
	m := manifest("https://example.invalid")
	var body atomic.Value
	body.Store(signed(t, m, k))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body.Load().([]byte)) }))
	defer srv.Close()
	p, err := Fetch(t.Context(), srv.URL)
	check(t, err)
	if s.Install(p, "") == nil {
		t.Fatal("unconfirmed key")
	}
	check(t, s.Install(p, p.Fingerprint))
	assert := func(version string, on, rollback bool) {
		t.Helper()
		entries, err := (Store{s.Dir}).List()
		check(t, err)
		if len(entries) != 1 || entries[0].Version != version || entries[0].Enabled != on || entries[0].CanRollback != rollback {
			t.Fatal("unexpected persistent state")
		}
	}
	assert("1.0.0", false, false)
	check(t, s.SetEnabled(m.ID, true))
	m.Version = "1.10.0"
	raw := signed(t, m, k)
	body.Store(raw)
	check(t, s.Refresh(t.Context(), m.ID))
	assert(m.Version, true, true)
	m.Version = "2.0.0"
	var e envelope
	check(t, json.Unmarshal(raw, &e))
	e.Signature[0] ^= 1
	broken, err := json.Marshal(e)
	check(t, err)
	changed := manifest("https://other.invalid")
	changed.Version = m.Version
	wrongID := m
	wrongID.ID = "other"
	for _, bad := range [][]byte{broken, signed(t, m, other), signed(t, changed, k), signed(t, wrongID, k), p.raw, bytes.Repeat([]byte(" "), MaxSize+1)} {
		body.Store(bad)
		if s.Refresh(t.Context(), m.ID) == nil {
			t.Fatal("rejected update accepted")
		}
		assert("1.10.0", true, true)
	}
	check(t, s.Rollback(m.ID))
	assert("1.0.0", true, false)
	m.Version = "1.9.0"
	body.Store(signed(t, m, k))
	if s.Refresh(t.Context(), m.ID) == nil {
		t.Fatal("replay after rollback")
	}
	body.Store(raw)
	check(t, s.Refresh(t.Context(), m.ID))
	check(t, s.SetEnabled(m.ID, false))
	assert("1.10.0", false, true)
	check(t, s.Uninstall(m.ID))
	rows, err := s.List()
	check(t, err)
	if len(rows) != 0 {
		t.Fatal("uninstall")
	}
}

// After shutting down distribution, a new manager uses only the listener's catalogue.
func TestDirectAfterRestart(t *testing.T) {
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			fmt.Fprintf(w, `{"tracks":[{"id":1,"title":"test","lyrics":"[00:01]word","coverUrl":"http://%s/art"}]}`, r.Host)
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/audio","format":"wav"}`, r.Host)
		case "/art", "/audio":
			io.WriteString(w, r.URL.Path)
		default:
			http.NotFound(w, r)
		}
	}))
	defer catalog.Close()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	check(t, err)
	raw := signed(t, manifest(catalog.URL), k)
	dist := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(raw) }))
	p, err := Fetch(t.Context(), dist.URL)
	dist.Close()
	check(t, err)
	s := Store{t.TempDir()}
	check(t, s.Install(p, p.Fingerprint))
	check(t, s.SetEnabled(p.ID, true))
	if s.Refresh(t.Context(), p.ID) == nil {
		t.Fatal("distribution is down")
	}
	rows, err := (Store{s.Dir}).List()
	check(t, err)
	cfg := customsource.DefaultConfig()
	src := rows[0].Source
	src.Enabled = rows[0].Enabled
	cfg.Sources = []customsource.SourceConfig{src}
	manager, err := customsource.New(cfg, nil)
	check(t, err)
	tracks, err := manager.Search(t.Context(), "test")
	check(t, err)
	if len(tracks) != 1 || tracks[0].Lyrics != "[00:01]word" {
		t.Fatal("track/lyrics missing")
	}
	get := func(target, path string) {
		res, err := customsource.AudioClient().Get(target)
		check(t, err)
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		check(t, err)
		if string(b) != path {
			t.Fatal("wrong resource")
		}
	}
	get(tracks[0].CoverURL, "/art")
	var audio string
	check(t, manager.Try(t.Context(), tracks[0], func(_ context.Context, r customsource.Result) error { audio = r.URL; return nil }))
	get(audio, "/audio")
}

// A valid publisher signature cannot bypass the loader's declarative restrictions.
func TestManifestRestrictions(t *testing.T) {
	pub, k, err := ed25519.GenerateKey(rand.Reader)
	check(t, err)
	for _, edit := range []func(*Manifest){
		func(m *Manifest) { m.ID = "../escape" },
		func(m *Manifest) { m.Version = "01.0.0" },
		func(m *Manifest) { m.MinClient = "1.0.1" },
		func(m *Manifest) { m.Format = 2 },
		func(m *Manifest) { m.Permissions = []string{"network", "exec"} },
		func(m *Manifest) { m.Source.Endpoint = m.Origin + "/%2e%2e/path" },
		func(m *Manifest) { m.Source.SearchEndpoint = "https://other.invalid" },
		func(m *Manifest) { m.Source.Type = "script" },
		func(m *Manifest) { m.Source.Mapping = &customsource.Mapping{Bearer: true}; m.Source.Type = "mapped" },
	} {
		m := manifest("https://example.invalid")
		edit(&m)
		payload, err := json.Marshal(m)
		check(t, err)
		raw, err := json.Marshal(envelope{payload, pub, ed25519.Sign(k, append([]byte(domain), payload...))})
		check(t, err)
		if _, err = verify(raw, ""); err == nil {
			t.Fatalf("accepted %+v", m)
		}
	}
}

// Reject redirects without contacting the destination or leaking subscription data.
func TestSubscriptionRestrictions(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			calls.Add(1)
		}
		http.Redirect(w, r, "/target", 302)
	}))
	defer srv.Close()
	for _, u := range []string{srv.URL, srv.URL + "/target?token=value", "file:///test", "http://example.invalid", "https://user:pass@example.invalid"} {
		if _, err := Fetch(t.Context(), u); err == nil {
			t.Fatal("invalid subscription")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("followed redirect")
	}
}

func TestFetchImportSSRFProtection(t *testing.T) {
	for _, nonPublic := range []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", "100.64.0.1", "100.100.100.200", "0.0.0.0",
		"::1", "fe80::1", "fc00::1", "fd00:ec2::254",
		"::ffff:169.254.169.254", "::ffff:10.0.0.1", "2001:db8::1",
	} {
		addr := netip.MustParseAddr(nonPublic)
		if isPublicImportAddr(addr) {
			t.Errorf("isPublicImportAddr accepted non-public IP %s", nonPublic)
		}
	}
	for _, pub := range []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"} {
		addr := netip.MustParseAddr(pub)
		if !isPublicImportAddr(addr) {
			t.Errorf("isPublicImportAddr rejected public IP %s", pub)
		}
	}

	// Literal private / link-local / metadata HTTPS URLs must be rejected at dial time.
	for _, target := range []string{
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/pack.json",
		"https://192.168.1.1/pack.json",
		"https://100.100.100.200/latest/meta-data",
		"https://[fe80::1]/pack.json",
		"https://[fc00::1]/pack.json",
		"https://[::ffff:169.254.169.254]/pack.json",
	} {
		if _, err := FetchImport(t.Context(), target); !errors.Is(err, errBlockedImportAddr) {
			t.Errorf("FetchImport(%q) err = %v, want errBlockedImportAddr", target, err)
		}
	}

	// DNS resolving to private / metadata / loopback IPs for a non-loopback HTTPS
	// subscription must be blocked before dialing.
	for _, resolved := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.100.100.200", "fe80::1", "fd00:ec2::254"} {
		ip := netip.MustParseAddr(resolved)
		client := newImportClient(func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{ip}, nil
		})
		if _, err := fetchImportWithClient(t.Context(), "https://rebind.example/pack.json", client); !errors.Is(err, errBlockedImportAddr) {
			t.Errorf("DNS rebind to %s: err = %v, want errBlockedImportAddr", resolved, err)
		}
	}

	// Loopback HTTP via 127.0.0.1 and localhost remains allowed for local tests/bridges.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	for _, raw := range []string{srv.URL + "/pack.json", strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) + "/pack.json"} {
		data, err := FetchImport(t.Context(), raw)
		if err != nil || string(data) != `{"ok":true}` {
			t.Fatalf("loopback FetchImport(%q) = %q, %v", raw, string(data), err)
		}
	}
}

func TestImportThroughTheProxyKeepsTheAddressCheck(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	p := proxytest.Start(t, srv.Listener.Addr().String())
	resolved := "8.8.8.8"
	client := newImportClient(func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr(resolved)}, nil
	})
	client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	data, err := fetchImportWithClient(t.Context(), "https://packs.example/pack.json", client)
	if err != nil || string(data) != `{"ok":true}` || !slices.Equal(p.Seen(), []string{"CONNECT 8.8.8.8:443"}) {
		t.Fatalf("%q, %v, proxy saw %v", data, err, p.Seen())
	}
	resolved = "10.0.0.1"
	if _, err = fetchImportWithClient(t.Context(), "https://packs.example/pack.json", client); !errors.Is(err, errBlockedImportAddr) || len(p.Seen()) != 1 {
		t.Fatalf("a private address went to the proxy: %v, %v", err, p.Seen())
	}
}
