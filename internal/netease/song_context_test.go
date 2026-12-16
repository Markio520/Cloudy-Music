package netease

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
)

type songContextTransport func(*http.Request) (*http.Response, error)

func (f songContextTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Cancelling a superseded song must cancel the playback URL request itself.
func TestSongURLContextCancellation(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = songContextTransport(func(r *http.Request) (*http.Response, error) {
		return nil, r.Context().Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SongURLContext(ctx, 1, "exhigh"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled request returned %v", err)
	}
}

// Legacy IDs and queries alone must never generate traffic.
func TestNoBuiltInCatalog(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = songContextTransport(func(r *http.Request) (*http.Response, error) {
		t.Fatal("unexpected connection")
		return nil, errors.ErrUnsupported
	})
	if _, err := SongURLContext(t.Context(), 42, "lossless"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := Search("test", 10); !errors.Is(err, errNoCatalog) {
		t.Fatal(err)
	}
	if _, err := SearchSuggest("test"); !errors.Is(err, errNoCatalog) {
		t.Fatal(err)
	}
}

// Legacy transport tests need absolute request URLs and a cookie scope.
// Only test binaries assign these origins.
func init() {
	apiBase = "https://catalog.test"
	siteURL, _ = url.Parse(apiBase)
	eapiDomain = "https://desktop.catalog.test"
}
