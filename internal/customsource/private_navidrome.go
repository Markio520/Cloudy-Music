package customsource

import (
	"context"
	"crypto/md5" // Required by Subsonic token authentication.
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type navidromeSource struct{ *privateSource }

func (s *navidromeSource) request(ctx context.Context, method string, q url.Values) (*http.Request, error) {
	c, err := s.credential()
	if err != nil {
		return nil, err
	}
	salt := rand.Text()
	token := md5.Sum([]byte(c.Password + salt))
	q.Set("u", c.Username)
	q.Set("s", salt)
	q.Set("t", hex.EncodeToString(token[:]))
	q.Set("c", "CloudyMusic")
	q.Set("v", "1.16.1")
	q.Set("f", "json")
	u := s.base.JoinPath("rest", method+".view")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errLibrary
	}
	return req, nil
}

type subsonicSong struct {
	ID, Title, Artist, Album, Suffix string
	Duration                         int64
	BitRate                          int
	IsDir                            bool
}

func (s *navidromeSource) call(ctx context.Context, method string, q url.Values) ([]subsonicSong, error) {
	req, err := s.request(ctx, method, q)
	if err != nil {
		return nil, err
	}
	var result struct {
		Response struct {
			Status string
			Search *struct{ Song []subsonicSong } `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if err := libraryJSON(req, &result); err != nil {
		return nil, err
	}
	if result.Response.Status != "ok" {
		return nil, errLibrary
	}
	if method == "ping" {
		return nil, nil
	}
	if result.Response.Search == nil {
		return nil, errLibrary
	}
	return result.Response.Search.Song, nil
}

func (s *navidromeSource) Check(ctx context.Context) error {
	_, err := s.call(ctx, "ping", url.Values{})
	return err
}

func (s *navidromeSource) Search(ctx context.Context, term string) ([]Track, error) {
	var out []Track
	for offset := 0; offset < searchLimit; offset += privatePage {
		songs, err := s.call(ctx, "search3", url.Values{"query": {term}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {strconv.Itoa(privatePage)}, "songOffset": {strconv.Itoa(offset)}})
		if err != nil {
			return nil, err
		}
		if len(songs) > privatePage {
			return nil, errLibrary
		}
		for _, v := range songs {
			if v.IsDir || !privateID.MatchString(v.ID) || strings.TrimSpace(v.Title) == "" || v.Duration < 0 || v.Duration > 86400 || v.BitRate < 0 {
				continue
			}
			track := Track{SourceID: s.id, Key: v.ID, Title: v.Title, Album: v.Album, Codec: libraryCodec(v.Suffix), DurationMS: v.Duration * 1000, Bitrate: v.BitRate}
			if v.Artist != "" {
				track.Artists = []string{v.Artist}
			}
			out = append(out, track)
		}
		if len(songs) < privatePage {
			break
		}
	}
	return out, nil
}

func (s *navidromeSource) Resolve(ctx context.Context, t Track) (Result, error) {
	if !privateID.MatchString(t.Key) {
		return Result{}, errLibrary
	}
	req, err := s.request(ctx, "stream", url.Values{"id": {t.Key}, "format": {"raw"}})
	if err != nil {
		return Result{}, err
	}
	return libraryResult(req, t), ctx.Err()
}
