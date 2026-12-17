package customsource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Private adapters require explicit manual endpoints and keep account data outside the config.
func TestPrivateManualConfig(t *testing.T) {
	for _, kind := range []string{"webdav", "openlist", "jellyfin", "navidrome"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", "[]")
			spec := SourceConfig{Type: kind, Name: "test", Endpoint: "https://example.invalid/music"}
			if err := ValidateSource(spec); err != nil {
				t.Fatal(err)
			}
			d := Describe(spec)
			caps := CapSearch | CapResolve | CapCheck
			if kind == "jellyfin" {
				caps |= CapDownload
			}
			if !d.NeedsKey || d.Capabilities != caps || d.ID == "" {
				t.Fatal("incorrect capabilities")
			}
			spec.Name = "renamed"
			if Describe(spec).ID != d.ID {
				t.Fatal("changed identity")
			}
			cfg := DefaultConfig()
			cfg.Sources = []SourceConfig{spec}
			if m, err := New(cfg, nil); m != nil || err != nil {
				t.Fatal("import activated source")
			}
			if err := CheckSource(t.Context(), spec, 1000); err == nil || !strings.Contains(err.Error(), "credential") {
				t.Fatal("missing credential must fail before contact")
			}
			for _, addr := range []string{"https://example.invalid/music?", "https://example.invalid/#", "https://user@example.invalid", "https://example.invalid/a/%2e%2E/b", "https://example.invalid/a/%252f", "https://example.invalid/a%2fb", "http://example.invalid"} {
				spec.Endpoint = addr
				if ValidateSource(spec) == nil {
					t.Error("unsafe endpoint accepted")
				}
			}
		})
	}
}

// Cancellation reaches an outstanding catalogue request for every protocol.
func TestPrivateSearchCancel(t *testing.T) {
	for _, kind := range []string{"webdav", "navidrome", "jellyfin", "openlist"} {
		t.Run(kind, func(t *testing.T) {
			started := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/Users/Me" {
					fmt.Fprint(w, `{"Id":"me"}`)
					return
				}
				// Read the POST/PROPFIND body before waiting for client disconnection.
				if r.Body != nil {
					r.Body.Close()
				}
				close(started)
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
					t.Error("catalogue not cancelled")
				}
			}))
			defer srv.Close()
			t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":%q,"endpoint":%q,"username":"user","password":"pass","token":"token"}]`, kind, srv.URL))
			s, err := registeredSource(SourceConfig{Type: kind, Name: "test", Endpoint: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := s.Search(ctx, "song"); done <- err }()
			select {
			case <-started:
				cancel()
			case <-ctx.Done():
				t.Fatal("search not started")
			}
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal("lost cancellation", err)
			}
		})
	}
}
