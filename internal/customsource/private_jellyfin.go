package customsource

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type jellyfinSource struct{ *privateSource }

func (s *jellyfinSource) request(ctx context.Context, route string, q url.Values) (*http.Request, error) {
	c, err := s.credential()
	if err != nil {
		return nil, err
	}
	u := s.base.JoinPath(route)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errLibrary
	}
	req.Header.Set("Authorization", `MediaBrowser Client="Cloudy Music", Device="Desktop", DeviceId="CloudyMusic", Version="1.0.0", Token="`+c.Token+`"`)
	return req, nil
}

func (s *jellyfinSource) get(ctx context.Context, route string, q url.Values, out any) error {
	req, err := s.request(ctx, route, q)
	if err != nil {
		return err
	}
	return libraryJSON(req, out)
}

func (s *jellyfinSource) user(ctx context.Context) (string, error) {
	var me struct{ ID string }
	if err := s.get(ctx, "Users/Me", nil, &me); err != nil {
		return "", err
	}
	if !privateID.MatchString(me.ID) {
		return "", errLibrary
	}
	return me.ID, nil
}

func (s *jellyfinSource) Check(ctx context.Context) error {
	_, err := s.user(ctx)
	return err
}

type jellyfinItem struct {
	ID, Name, Album, Type, Container, PlayAccess string
	Artists                                      []string
	RunTimeTicks                                 int64
	CanDownload                                  bool
}

func (item jellyfinItem) playable() bool {
	return privateID.MatchString(item.ID) && item.Type == "Audio" && (item.PlayAccess == "" || item.PlayAccess == "Full") && item.RunTimeTicks >= 0 && item.RunTimeTicks <= 86400*10000000
}

func (s *jellyfinSource) Search(ctx context.Context, term string) ([]Track, error) {
	user, err := s.user(ctx)
	if err != nil {
		return nil, err
	}
	var out []Track
	for offset, page := 0, 0; page < searchLimit/privatePage; page++ {
		var response struct {
			Items            []jellyfinItem
			TotalRecordCount int
		}
		q := url.Values{"UserId": {user}, "SearchTerm": {term}, "Recursive": {"true"}, "IncludeItemTypes": {"Audio"}, "StartIndex": {strconv.Itoa(offset)}, "Limit": {strconv.Itoa(privatePage)}}
		if err := s.get(ctx, "Items", q, &response); err != nil {
			return nil, err
		}
		if response.Items == nil || len(response.Items) > privatePage {
			return nil, errLibrary
		}
		for _, v := range response.Items {
			if !v.playable() || strings.TrimSpace(v.Name) == "" {
				continue
			}
			out = append(out, Track{SourceID: s.id, Key: v.ID, Title: v.Name, Album: v.Album, Artists: v.Artists, Codec: libraryCodec(v.Container), DurationMS: v.RunTimeTicks / 10000, Downloadable: v.CanDownload})
		}
		offset += len(response.Items)
		if len(response.Items) == 0 || offset >= response.TotalRecordCount {
			break
		}
	}
	return out, nil
}

func (s *jellyfinSource) Resolve(ctx context.Context, t Track) (Result, error) {
	if !privateID.MatchString(t.Key) {
		return Result{}, errLibrary
	}
	user, err := s.user(ctx)
	if err != nil {
		return Result{}, err
	}
	var item jellyfinItem
	if err := s.get(ctx, "Users/"+user+"/Items/"+t.Key, nil, &item); err != nil {
		return Result{}, err
	}
	if item.ID != t.Key || !item.playable() {
		return Result{}, errLibrary
	}
	if ms := item.RunTimeTicks / 10000; ms > 0 {
		if !matchingDuration(ms, t.DurationMS) {
			return Result{}, errLibrary
		}
		t.DurationMS = ms
	}
	req, err := s.request(ctx, "Audio/"+item.ID+"/stream", url.Values{"Static": {"true"}})
	if err != nil {
		return Result{}, err
	}
	r := libraryResult(req, t)
	r.Downloadable = item.CanDownload
	return r, nil
}
