package customsource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Mapping permits data selection only. No code, expressions, file access,
// dynamic URLs, arbitrary headers, or names of environment variables.
type Mapping struct {
	Search  MappedRequest `json:"search"`
	Resolve MappedRequest `json:"resolve"`
	Bearer  bool          `json:"bearer,omitempty"`
}

type MappedRequest struct {
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	Path    string            `json:"path,omitempty"`
	Fields  map[string]string `json:"fields"`
}

type mappedSource struct {
	*httpSource
	mapping Mapping
}

// Credentials are deliberately outside Config. Match exact API locations,
// even on a shared host. An import cannot choose a different secret store.
type sourceCredential struct {
	Type, Endpoint, SearchEndpoint, Token string
}

func (s *httpSource) credential() (sourceCredential, error) {
	var list []sourceCredential
	if json.Unmarshal([]byte(os.Getenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS")), &list) == nil {
		for _, c := range list {
			if c.Type == "mapped" && c.Endpoint == s.endpoint.String() && c.SearchEndpoint == s.search.String() {
				return c, nil
			}
		}
	}
	return sourceCredential{}, errors.New("missing matching CLOUDY_MUSIC_SOURCE_CREDENTIALS entry")
}

func newMapped(spec SourceConfig) (Source, error) {
	if spec.Mapping == nil {
		return nil, errors.New("expected mapping")
	}
	spec.Type = "http"
	base, err := newHTTPSource(spec)
	if err != nil {
		return nil, err
	}
	for _, u := range []*url.URL{base.endpoint, base.search, base.health} {
		if u != nil && u.RawQuery != "" {
			return nil, errors.New("mapped endpoints cannot contain query parameters")
		}
	}
	m := *spec.Mapping
	base.id = "mapped-" + base.id
	for _, r := range []*MappedRequest{&m.Search, &m.Resolve} {
		search := r == &m.Search
		if len(r.Params) > 32 {
			return nil, errors.New("too many mapped parameters")
		}
		if r.Method != "GET" && r.Method != "POST" {
			return nil, errors.New("expected GET or POST")
		}
		r.Headers = maps.Clone(r.Headers)
		r.Params = maps.Clone(r.Params)
		r.Fields = maps.Clone(r.Fields)
		for name, v := range r.Headers {
			if (name != "Accept" && name != "Accept-Language" && name != "User-Agent") || strings.ContainsAny(v, "\r\n\x00") {
				return nil, errors.New("invalid mapped header")
			}
		}
		for name, v := range r.Params {
			if name == "" {
				return nil, errors.New("empty parameter")
			}
			if strings.ContainsAny(v, "{}") {
				if search && (v == "{query}" || v == "{limit}") || !search && (v == "{id}" || v == "{numericId}" || v == "{quality}") {
					continue
				}
				return nil, errors.New("invalid mapped parameter placeholder")
			}
		}
		if search && (r.Fields["id"] == "" || r.Fields["title"] == "") || !search && r.Fields["url"] == "" {
			return nil, errors.New("expected mapped id, title and playback url")
		}
		allowed := " id title artists album durationMs coverUrl lyrics downloadable codec bitrate attribution preview original "
		if !search {
			allowed = " url format size durationMs downloadable preview "
		}
		fields := strings.Fields(allowed)
		for k, v := range r.Fields {
			if !slices.Contains(fields, k) || v == "" {
				return nil, errors.New("invalid mapped field")
			}
		}
	}
	return &mappedSource{base, m}, nil
}

// mappedValue follows object keys or array indices from the current item.
func mappedValue(v any, path string) any {
	if path == "" {
		return v
	}
	for part := range strings.SplitSeq(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(x) {
				return nil
			}
			v = x[i]
		default:
			return nil
		}
	}
	return v
}

func mappedString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return string(x)
	}
	return ""
}

func mappedInt(v any) int64 {
	if v == nil {
		return 0
	}
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return -1
		}
		return n
	case json.Number:
		s := strings.TrimSpace(string(x))
		if s == "" {
			return 0
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f >= float64(math.MaxInt64) {
			return -1
		}
		return int64(math.Round(f))
	default:
		return -1
	}
}

func (s *mappedSource) request(ctx context.Context, endpoint *url.URL, r MappedRequest, values map[string]any, limit int64) (any, error) {
	args := make(map[string]any, len(r.Params))
	for k, v := range r.Params {
		if strings.HasPrefix(v, "{") {
			if values[v] == nil {
				return nil, errors.New("invalid mapped parameter value")
			}
			args[k] = values[v]
		} else {
			args[k] = v
		}
	}
	target := *endpoint
	var body []byte
	if r.Method == "GET" {
		q := url.Values{}
		for k, v := range args {
			q.Set(k, mappedString(v))
		}
		target.RawQuery = q.Encode()
	} else {
		var err error
		body, err = json.Marshal(args)
		if err != nil {
			return nil, errors.New("invalid mapped parameters")
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid request")
	}
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	if r.Method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.mapping.Bearer {
		c, err := s.credential()
		if err != nil || c.Token == "" {
			return nil, errors.New("missing mapped bearer credential")
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	var payload any
	if err := readServiceJSON(AudioClient(), req, limit, &payload); err != nil {
		return nil, err
	}
	return mappedValue(payload, r.Path), nil
}

func readServiceJSON(client *http.Client, req *http.Request, limit int64, out any) error {
	res, err := client.Do(req)
	if err != nil {
		return errors.New("service request failed")
	}
	defer res.Body.Close()
	if err := statusFromResponse(res); err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err != nil || int64(len(data)) > limit || dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("invalid service response")
	}
	return nil
}

func (r MappedRequest) fields(item any) func(string) any {
	return func(name string) any {
		if path := r.Fields[name]; path != "" {
			return mappedValue(item, path)
		}
		return nil
	}
}

func mappedPreview(v any) bool {
	return v != nil && v != false && v != "false" && v != json.Number("0") && v != "0"
}

func (s *mappedSource) Search(ctx context.Context, query string) ([]Track, error) {
	r := s.mapping.Search
	data, err := s.request(ctx, s.search, r, map[string]any{"{query}": query, "{limit}": json.Number(strconv.Itoa(searchLimit))}, searchBytes)
	if err != nil {
		return nil, err
	}
	items, ok := data.([]any)
	if !ok {
		return nil, errors.New("expected mapped tracks array")
	}
	var tracks []Track
	for _, item := range items {
		if len(tracks) == searchLimit {
			break
		}
		field := r.fields(item)
		t := Track{
			Original: field("original") == true, SourceID: s.ID(), Key: mappedString(field("id")), Title: mappedString(field("title")),
			Album: mappedString(field("album")), DurationMS: mappedInt(field("durationMs")),
			Codec: strings.ToLower(mappedString(field("codec"))), Bitrate: int(mappedInt(field("bitrate"))),
			Lyrics: mappedString(field("lyrics")), Attribution: mappedString(field("attribution")),
			Downloadable: field("downloadable") == true,
		}
		if t.Key == "" || len(t.Key) > 4096 || t.Title == "" || t.DurationMS < 0 || t.DurationMS > 86400000 || t.Bitrate < 0 || mappedPreview(field("preview")) {
			continue
		}
		if cover := mappedString(field("coverUrl")); s.sameOrigin(cover) != nil {
			t.CoverURL = cover
		}
		if names, ok := field("artists").([]any); ok {
			for _, v := range names {
				if name := mappedString(v); name != "" {
					t.Artists = append(t.Artists, name)
				}
			}
		} else if name := mappedString(field("artists")); name != "" {
			t.Artists = []string{name}
		}
		tracks = append(tracks, t)
	}
	return tracks, nil
}

func (s *mappedSource) Resolve(ctx context.Context, t Track) (Result, error) {
	if t.Key == "" {
		return Result{}, errors.New("missing mapped track key")
	}
	r := s.mapping.Resolve
	args := map[string]any{"{id}": t.Key, "{quality}": t.Quality}
	if n, err := strconv.ParseInt(t.Key, 10, 64); err == nil && strconv.FormatInt(n, 10) == t.Key {
		args["{numericId}"] = json.Number(t.Key)
	}
	item, err := s.request(ctx, s.endpoint, r, args, 64<<10)
	if err != nil {
		return Result{}, err
	}
	field := r.fields(item)
	result := Result{
		URL: mappedString(field("url")), Format: strings.ToLower(mappedString(field("format"))),
		Size: mappedInt(field("size")), DurationMS: mappedInt(field("durationMs")),
		Downloadable: field("downloadable") == true,
	}
	if s.sameOrigin(result.URL) == nil || result.Size < 0 || result.DurationMS < 0 || mappedPreview(field("preview")) {
		return Result{}, errors.New("invalid mapped audio or preview")
	}
	if diff := result.DurationMS - t.DurationMS; t.DurationMS > 0 && result.DurationMS > 0 && (diff < -2000 || diff > 2000) {
		return Result{}, errors.New("duration mismatch")
	}
	return result, nil
}
