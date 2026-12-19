//go:build !android

package privatecloud

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func profileFixture() Profile {
	return Profile{Preferences: &Preferences{Appearance: "dark", Motion: "lite", GlassPanels: true, LyricBlur: true},
		Sources: []ProfileSource{
			{ID: "local-demo", Fingerprint: digest("demo"), Enabled: true, Children: []ProfileChild{{ID: "two", Enabled: false}, {ID: "one", Enabled: true}}},
			{ID: "another", Fingerprint: digest("other"), Enabled: false},
		}}
}

func TestProfileValidation(t *testing.T) {
	for _, mutate := range []func(*Profile){
		func(p *Profile) { p.Preferences.Appearance = "https://example.invalid" },
		func(p *Profile) { p.Preferences.Motion = "C:/Users/name" },
		func(p *Profile) { p.Sources[0].Fingerprint = "Bearer token" },
		func(p *Profile) { p.Sources[0].Children[0].ID = "../music" },
		func(p *Profile) { p.Sources[0].Children[0].ID = "one" },
		func(p *Profile) { p.Sources[0].ID = p.Sources[1].ID },
		func(p *Profile) { p.Sources[0].ID = "example.org" },
		func(p *Profile) { p.Version = -1 },
	} {
		p := profileFixture()
		mutate(&p)
		if p.Validate() == nil {
			t.Fatal("invalid profile accepted")
		}
	}
}

func TestProfilePrivacyAndVersion(t *testing.T) {
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	user, err := s.CreateUser("guest")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	device := func(s *Server, id string) Device {
		t.Helper()
		inv, err := s.InviteUser(id)
		if err != nil {
			t.Fatal(err)
		}
		d, err := Pair(ctx, inv.Link)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	first, second, admin := device(s, user.ID), device(s, user.ID), device(s, "admin")
	if p, err := first.LoadProfile(ctx); err != nil || !reflect.DeepEqual(p, Profile{}) {
		t.Fatal("initial profile", err)
	}
	for _, body := range []string{
		`{"owner":"admin","Save":{}}`,
		`{"Save":{"Preferences":{"Token":"secret"}}}`,
		`{"Save":{"Sources":[{"Endpoint":"https://example.invalid"}]}}`,
		`{"Save":{"Sources":[{"ID":"../secret"}]}}`,
		`{"Save":{}}{}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1/profile", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+first.Token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatalf("unexpected status %d", w.Code)
		}
	}
	p := profileFixture()
	saved, err := first.SaveProfile(ctx, p)
	if err != nil || saved.Version != 1 {
		t.Fatal("save", err)
	}
	if retry, err := first.SaveProfile(ctx, p); err != nil || !reflect.DeepEqual(retry, saved) {
		t.Fatal("replay", err)
	}
	if read, err := second.LoadProfile(ctx); err != nil || !reflect.DeepEqual(read, saved) {
		t.Fatal("read", err)
	}
	if other, err := admin.LoadProfile(ctx); err != nil || !reflect.DeepEqual(other, Profile{}) {
		t.Fatal("leakage", err)
	}
	if extras, _, err := second.ExchangeExtras(ctx, ExtrasBatch{}); err != nil || len(extras.Items) != 0 || extras.After != 0 {
		t.Fatal("legacy sync saw profile", err)
	}
	if used, _, err := s.UserStorage(user.ID); err != nil || used == 0 {
		t.Fatal("storage accounting", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i, d := range []Device{first, second} {
		wg.Go(func() {
			p := profileFixture()
			p.Version = 1
			p.Preferences.Appearance = []string{"system", "light"}[i]
			_, err := d.SaveProfile(ctx, p)
			results <- err
		})
	}
	wg.Wait()
	e1, e2 := <-results, <-results
	if !(e1 == nil && errors.Is(e2, ErrProfileConflict) || e2 == nil && errors.Is(e1, ErrProfileConflict)) {
		t.Fatalf("race %v %v", e1, e2)
	}
	latest, err := second.LoadProfile(ctx)
	if err != nil || latest.Version != 2 {
		t.Fatal(err)
	}
	if err = s.SetUserDisabled(user.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = first.LoadProfile(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("disabled user read")
	}
	if err = s.SetUserDisabled(user.ID, false); err != nil {
		t.Fatal(err)
	}
	if err = s.Revoke(digest(first.Token)); err != nil {
		t.Fatal(err)
	}
	if _, err = first.SaveProfile(ctx, latest); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked device wrote")
	}
	snap, err := s.BackupUser(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err = RestoreServerBackup(dir, snap, true); err != nil {
		t.Fatal(err)
	}
	r, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	restored, err := device(r, "admin").LoadProfile(ctx)
	if err != nil || !reflect.DeepEqual(restored, latest) {
		t.Fatal("missing profile after restore", err)
	}
	used, _, err := s.UserStorage(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := r.UserStorage("admin"); err != nil || n != used {
		t.Fatal("restored storage", err)
	}
}

func TestProfileTunnelAndLegacy(t *testing.T) {
	host := "music.example.org"
	handler := tunnelGateway(host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for size, want := range map[int64]int{1 << 20: 204, 1<<20 + 1: 413} {
		r := httptest.NewRequest("POST", "/v1/profile", nil)
		r.Host = host
		r.ContentLength = size
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal("wrong gateway response", w.Code)
		}
	}
	legacy := httptest.NewServer(http.NotFoundHandler())
	defer legacy.Close()
	d := Device{Base: legacy.URL, Token: ID(), Library: ID()}
	if _, err := d.LoadProfile(t.Context()); !errors.Is(err, ErrProfileUnsupported) {
		t.Fatal(err)
	}
}
