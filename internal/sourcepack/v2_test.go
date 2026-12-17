package sourcepack

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func v2Preview(t *testing.T, key ed25519.PrivateKey, data string) Preview {
	t.Helper()
	b, err := Sign([]byte(data), key)
	check(t, err)
	p, err := Parse(b)
	check(t, err)
	return p
}

// Renaming, reordering and moving origins require the correct trust decision and preserve locks.
func TestPackV2Lifecycle(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	_, other, err := ed25519.GenerateKey(nil)
	check(t, err)
	s := Store{t.TempDir()}
	p := v2Preview(t, key, twoSources)
	p.Subscription = "https://distribution.invalid/pack"
	check(t, s.Install(p, p.Fingerprint))
	load := func() Entry {
		rows, err := (Store{s.Dir}).List()
		check(t, err)
		if len(rows) != 1 {
			t.Fatal("missing package")
		}
		return rows[0]
	}
	if e := load(); e.Auto || e.Enabled || e.LastSuccess == 0 {
		t.Fatal("unsafe initial state")
	}
	check(t, s.SetChild(p.ID, "main", true))
	check(t, s.SetAuto(p.ID, true))
	check(t, s.Move(p.ID, "extra", -1))
	first := load()
	id := customsource.Describe(first.Sources[1].Source).ID
	if id != "pack-demo.main" || first.Sources[0].Source.Enabled || !first.Sources[1].Source.Enabled {
		t.Fatal("incorrect child identity or switch")
	}
	up := strings.NewReplacer("2.0.0", "2.1.0", "Main", "New", "example.invalid", "new.invalid", `"check"`, `"check","lyrics"`).Replace(twoSources)
	next := v2Preview(t, key, up)
	if len(next.Changes(first.Preview)) != 2 || s.Install(next, next.Fingerprint) == nil || s.Update(t.Context(), first, next, false) == nil {
		t.Fatal("silent permission growth")
	}
	for _, bad := range []Preview{v2Preview(t, other, up), v2Preview(t, key, strings.Replace(twoSources, "Main", "Changed", 1)), v2Preview(t, key, strings.Replace(twoSources, "2.0.0", "1.9.0", 1))} {
		if s.Update(t.Context(), first, bad, true) == nil {
			t.Fatal("unsafe replacement")
		}
	}
	if load().Version != "2.0.0" {
		t.Fatal("failed upgrade modified disk")
	}
	check(t, s.Update(t.Context(), first, next, true))
	e := load()
	if !e.Auto || !e.CanRollback || e.Sources[0].ID != "extra" || !e.Sources[1].Source.Enabled || customsource.Describe(e.Sources[1].Source).ID != id {
		t.Fatal("upgrade lost settings")
	}
	conflict := v2Preview(t, key, strings.Replace(twoSources, "demo", "another", 1))
	if s.Install(conflict, conflict.Fingerprint) == nil {
		t.Fatal("did not reserve rollback source")
	}
	check(t, s.Rollback(p.ID))
	rolled := load()
	if !rolled.RolledBack || rolled.Version != p.Version || s.Install(p, p.Fingerprint) == nil {
		t.Fatal("rollback lost highest version")
	}
	check(t, s.Update(t.Context(), rolled, next, true))
	check(t, s.Uninstall(p.ID))
	if s.Update(t.Context(), e, next, true) == nil {
		t.Fatal("late install resurrected uninstalled package")
	}
}

// A single unsafe child invalidates the entire signed manifest.
func TestPackV2Reject(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	for _, pair := range [][2]string{{"extra", "main"}, {"Extra", "MAIN"}, {"other.invalid/b", "new.invalid/b"}, {"1.0.0", "1.0.1"}, {"check", "script"}, {"check", "network"}, {"mapped", "webdav"}, {"enabled\":false", "enabled\":true"}, {"FLAC", "other"}} {
		b := []byte(strings.Replace(twoSources, pair[0], pair[1], 1))
		if _, err := Sign(b, key); err == nil {
			t.Fatalf("signed %q", pair[1])
		}
		var m ManifestV2
		check(t, json.Unmarshal(b, &m))
		b, err = json.Marshal(m)
		check(t, err)
		raw, err := json.Marshal(envelope{b, pub, ed25519.Sign(key, append([]byte(domainV2), b...))})
		check(t, err)
		if _, err = Parse(raw); err == nil {
			t.Fatalf("accepted %q", pair[1])
		}
	}
}

// A v1 to v2 transition keeps the original key while v2 restricts data returned by HTTP.
func TestPackV2Offline(t *testing.T) {
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search" {
			fmt.Fprintf(w, `{"tracks":[{"id":5,"title":"Demo","lyrics":"secret","coverUrl":"http://%s/art","downloadable":true}]}`, r.Host)
			return
		}
		fmt.Fprintf(w, `{"url":"http://%s/audio","format":"wav","downloadable":true}`, r.Host)
	}))
	defer catalog.Close()
	_, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	m := manifest(catalog.URL)
	m.ID = "demo"
	m.Source.Endpoint = catalog.URL + "/a"
	p, err := Parse(signed(t, m, key))
	check(t, err)
	s := Store{t.TempDir()}
	check(t, s.Install(p, p.Fingerprint))
	check(t, s.SetEnabled("demo", true))
	next := v2Preview(t, key, strings.NewReplacer("https://example.invalid", catalog.URL, "main", "legacy").Replace(twoSources))
	dist := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(next.raw) }))
	next, err = Fetch(t.Context(), dist.URL)
	check(t, err)
	dist.Close()
	old, err := s.List()
	check(t, err)
	check(t, s.Update(t.Context(), old[0], next, true))
	if s.Refresh(t.Context(), "demo") == nil {
		t.Fatal("expected offline")
	}
	entries, err := s.List()
	check(t, err)
	cfg := customsource.DefaultConfig()
	cfg.Sources = []customsource.SourceConfig{entries[0].Sources[0].Source}
	mgr, err := customsource.New(cfg, nil)
	check(t, err)
	tracks, err := mgr.Search(t.Context(), "Demo")
	check(t, err)
	if len(tracks) != 1 || tracks[0].SourceID != customsource.Describe(m.Source).ID || tracks[0].Lyrics != "" || tracks[0].CoverURL != "" || tracks[0].Downloadable {
		t.Fatal("identity lost or permissions not enforced")
	}
	tr := tracks[0]
	tr.PinnedSource = customsource.Describe(m.Source).ID
	check(t, mgr.Try(t.Context(), tr, func(_ context.Context, r customsource.Result) error {
		if r.Downloadable {
			t.Fatal("unexpected download permission")
		}
		return nil
	}))
}

// After a rollback a stale auto reply or canceled approval must not replace the active signed bytes.
func TestPackV2CanceledAfterRollback(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	s := Store{t.TempDir()}
	first := v2Preview(t, key, twoSources)
	first.Subscription = "https://distribution.invalid/p"
	check(t, s.Install(first, first.Fingerprint))
	check(t, s.SetAuto(first.ID, true))
	check(t, s.SetChild(first.ID, "main", true))
	read := func() Entry { rows, err := (Store{s.Dir}).List(); check(t, err); return rows[0] }
	prev := read()
	next := v2Preview(t, key, strings.Replace(twoSources, "2.0.0", "2.1.0", 1))
	check(t, s.Update(t.Context(), prev, next, false))
	stale := read()
	check(t, s.Rollback(first.ID))
	newer := v2Preview(t, key, strings.Replace(twoSources, "2.0.0", "2.2.0", 1))
	if s.Update(t.Context(), stale, newer, false) == nil {
		t.Fatal("overrode rollback")
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if s.Update(ctx, read(), newer, true) == nil {
		t.Fatal("ignored cancel")
	}
	if e := read(); !e.RolledBack || !e.Auto || !e.Enabled || e.Version != "2.0.0" || e.highest.Version != "2.1.0" {
		t.Fatal("trust state lost")
	}
	check(t, s.SetAuto(first.ID, false))
	if s.Update(t.Context(), prev, newer, false) == nil {
		t.Fatal("revoked auto replaced local package")
	}
}
