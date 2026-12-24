package customsource

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode"
)

const privatePage = 50

// LibraryProtocols lists the registered manual choices in display order.
func LibraryProtocols() []string {
	return []string{"WebDAV", "Navidrome", "Jellyfin", "OpenList"}
}
func LibraryName(kind string) string {
	for _, name := range LibraryProtocols() {
		if strings.ToLower(name) == kind {
			return name
		}
	}
	return ""
}

var privateID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,256}$`)
var errLibrary = errors.New("invalid private library response")

// Deliberately do not embed httpSource: its cover allowlist must not gain
// access to any endpoint of a credentialed library.
type privateSource struct {
	kind, name, id, endpoint string
	base                     *url.URL
}

func safeLibraryPath(p string) bool {
	return p == "" || p == "/" || strings.HasPrefix(p, "/") && path.Clean(p) == strings.TrimSuffix(p, "/") && !strings.ContainsAny(p, "\\%") && !strings.ContainsFunc(p, unicode.IsControl)
}

func safeLibraryURLPath(u *url.URL) bool {
	if u == nil {
		return false
	}
	raw := u.RawPath
	if raw == "" {
		raw = u.EscapedPath()
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%25") || strings.Contains(lower, "%00") {
		return false
	}
	for seg := range strings.SplitSeq(lower, "/") {
		if strings.Contains(seg, "%2e") {
			if un := strings.ReplaceAll(seg, "%2e", "."); un == "." || un == ".." {
				return false
			}
		}
	}
	return safeLibraryPath(u.Path)
}

func newPrivateSource(c SourceConfig) (Source, error) {
	kind := c.Type
	c.Type = "http"
	h, err := newHTTPSource(c)
	if err != nil {
		return nil, err
	}
	if c.Mapping != nil || c.SearchEndpoint != "" || c.HealthEndpoint != "" || c.Icon != "" ||
		strings.ContainsAny(c.Endpoint, "?#\\") || !safeLibraryURLPath(h.endpoint) {
		return nil, errors.New("expected a private library base URL only")
	}
	p := &privateSource{kind, c.Name, kind + "-" + h.id, c.Endpoint, h.endpoint}
	switch kind {
	case "navidrome":
		return &navidromeSource{p}, nil
	case "jellyfin":
		return &jellyfinSource{p}, nil
	case "webdav":
		return &fileLibrary{privateSource: p, list: p.davList}, nil
	case "openlist":
		return &fileLibrary{privateSource: p, list: p.openList}, nil
	}
	return nil, errors.New("unknown private library")
}

func (s *privateSource) ID() string   { return s.id }
func (s *privateSource) Name() string { return s.name }
func (s *privateSource) Descriptor() Descriptor {
	d := Descriptor{Version: "1", NeedsKey: true, NeedsAccount: true, Capabilities: CapSearch | CapResolve | CapCheck, Codecs: []string{"FLAC", "WAV", "MP3", "AAC"}}
	if s.kind == "jellyfin" {
		d.Capabilities |= CapDownload
	}
	return d
}

type libraryCredential struct {
	sourceCredential
	Username, Password, Root string
}

func (s *privateSource) credential() (libraryCredential, error) {
	var list []libraryCredential
	if json.Unmarshal([]byte(os.Getenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS")), &list) == nil {
		for _, c := range list {
			if c.Type != s.kind || c.Endpoint != s.endpoint || c.SearchEndpoint != "" {
				continue
			}
			switch s.kind {
			case "webdav", "navidrome":
				if c.Username != "" && !strings.Contains(c.Username, ":") && c.Password != "" {
					return c, nil
				}
			case "openlist", "jellyfin":
				if c.Token != "" && !strings.ContainsAny(c.Token, "\"\\") && !strings.ContainsFunc(c.Token, unicode.IsControl) && safeLibraryPath(c.Root) {
					return c, nil
				}
			}
		}
	}
	return libraryCredential{}, errors.New("missing or invalid private library credential")
}

// Expose an opaque handle instead of a private path or a signed stream URL.
// Only this handle's GET requests can use the bound transport. Rebuild every
// request, including seeks, without caller-supplied hosts, cookies or auth.
type libraryStream struct {
	handle string
	target *http.Request
}

func (s *libraryStream) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.String() != s.handle {
		return nil, errors.New("invalid library stream request")
	}
	req := s.target.Clone(r.Context())
	for _, name := range []string{"Range", "If-Range", "Accept-Encoding"} {
		if value := r.Header.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	resp, err := sourceTransport.RoundTrip(req)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		return nil, errors.New("library stream failed")
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			// The file is gone, which is not a connection failing.
			return &http.Response{Status: resp.Status, StatusCode: resp.StatusCode, Proto: resp.Proto,
				ProtoMajor: resp.ProtoMajor, ProtoMinor: resp.ProtoMinor, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
		}
		return nil, errors.New("library stream unavailable")
	}
	resp.Request = r
	return resp, nil
}

func libraryResult(req *http.Request, track Track) Result {
	handle := "https://private.invalid/" + rand.Text()
	client := AudioClient()
	client.Transport = &libraryStream{handle, req.Clone(context.Background())}
	return Result{Client: client, URL: handle, DurationMS: track.DurationMS, Format: track.Codec}
}

func libraryJSON(req *http.Request, out any) error {
	err := readServiceJSON(AudioClient(), req, searchBytes, out)
	if req.Context().Err() != nil {
		return req.Context().Err()
	}
	return err
}

func libraryCodec(ext string) string {
	switch strings.ToLower(ext) {
	case "wav", "flac", "mp3":
		return strings.ToLower(ext)
	case "aac", "m4a":
		return "aac"
	}
	return ""
}
