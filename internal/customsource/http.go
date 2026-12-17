package customsource

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

type httpSource struct {
	name, id                 string
	endpoint, health, search *url.URL
}

// The main process restricts the default HTTP transport after startup.
// Source requests use their own connection pool and URL policies.
var sourceTransport = http.DefaultTransport.(*http.Transport).Clone()

// AllowsURL limits catalogue artwork to configured origins.
func (m *Manager) AllowsURL(raw string) bool {
	if m != nil {
		for _, src := range m.sources {
			if s, ok := src.(interface{ sameOrigin(string) *url.URL }); ok && supports(src, CapCover) && s.sameOrigin(raw) != nil {
				return true
			}
		}
	}
	return false
}

// AudioClient sends no cookies and never follows a redirect, including on
// range requests. A service may only serve audio from its own origin.
func AudioClient() *http.Client {
	return &http.Client{Transport: sourceTransport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func newHTTPSource(spec SourceConfig) (*httpSource, error) {
	if spec.Type != "http" {
		return nil, errors.New("expected type http")
	}
	if strings.TrimSpace(spec.Name) == "" || strings.IndexFunc(spec.Name, unicode.IsControl) >= 0 {
		return nil, errors.New("invalid name")
	}
	u, err := url.Parse(spec.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("invalid endpoint")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil, errors.New("invalid endpoint port")
		}
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	local := ip.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost")
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, errors.New("expected HTTPS or loopback HTTP")
	}
	s := &httpSource{name: spec.Name, endpoint: u, search: &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/search"}}
	// Keep the source stable across reorderings and display-name changes.
	fingerprint := sha256.Sum256([]byte(spec.Endpoint))
	s.id = fmt.Sprintf("%x", fingerprint[:16])
	if spec.SearchEndpoint != "" {
		s.search = s.sameOrigin(spec.SearchEndpoint)
		if s.search == nil {
			return nil, errors.New("expected same-origin searchEndpoint")
		}
	}
	if spec.HealthEndpoint != "" {
		s.health = s.sameOrigin(spec.HealthEndpoint)
		if s.health == nil {
			return nil, errors.New("expected same-origin healthEndpoint")
		}
	}
	return s, nil
}

func (s *httpSource) Name() string { return s.name }
func (s *httpSource) ID() string   { return s.id }

func (s *httpSource) sameOrigin(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || u.Scheme != s.endpoint.Scheme || u.Host != s.endpoint.Host {
		return nil
	}
	return u
}

func (s *httpSource) Check(ctx context.Context) error {
	method, endpoint := http.MethodGet, s.health
	if endpoint == nil {
		method, endpoint = http.MethodHead, s.endpoint
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), nil)
	if err != nil {
		return errors.New("invalid health request")
	}
	res, err := AudioClient().Do(req)
	if err != nil {
		return errors.New("health request failed")
	}
	defer res.Body.Close()
	// A POST-only resolver can still be reached if it declines HEAD.
	if method == http.MethodHead && res.StatusCode == http.StatusMethodNotAllowed {
		return nil
	}
	return checkStatus(res.StatusCode)
}

func checkStatus(status int) error {
	if status < 200 || status >= 300 {
		return fmt.Errorf("HTTP %d", status)
	}
	return nil
}

// post confines service errors to status codes and fixed messages. URLs,
// keys, queries and response bodies must not be echoed in diagnostics.
func post(ctx context.Context, endpoint *url.URL, input, output any, limit int64) error {
	data, err := json.Marshal(input)
	if err != nil {
		return errors.New("cannot encode request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := AudioClient().Do(req)
	if err != nil {
		return errors.New("service request failed")
	}
	defer res.Body.Close()
	if err := checkStatus(res.StatusCode); err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit || json.Unmarshal(b, output) != nil {
		return errors.New("invalid service response")
	}
	return nil
}

func (s *httpSource) Resolve(ctx context.Context, track Track) (Result, error) {
	track.Key, track.Codec, track.Attribution, track.Bitrate = "", "", "", 0
	if track.Artists == nil {
		track.Artists = []string{}
	}
	var r Result
	if err := post(ctx, s.endpoint, track, &r, 64<<10); err != nil {
		return Result{}, err
	}
	if r.Preview || s.sameOrigin(r.URL) == nil {
		return Result{}, errors.New("missing or invalid same-origin audio URL")
	}
	r.Format = strings.ToLower(r.Format)
	if r.Format != "" && r.Format != "flac" && r.Format != "wav" && !((r.Format == "mp3" || r.Format == "aac" || r.Format == "m4a") && track.Quality == "high") {
		return Result{}, errors.New("expected FLAC or WAV")
	}
	if r.Size < 0 || r.DurationMS < 0 {
		return Result{}, errors.New("invalid size or duration")
	}
	if d := r.DurationMS - track.DurationMS; track.DurationMS > 0 && r.DurationMS > 0 && (d < -2000 || d > 2000) {
		return Result{}, errors.New("duration mismatch")
	}
	return r, nil
}
