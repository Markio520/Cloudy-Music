package customsource

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

type openListEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"is_dir"`
}

type openListData struct {
	openListEntry
	Total   int
	Content []openListEntry
	RawURL  string `json:"raw_url"`
}

func (s *privateSource) openCall(ctx context.Context, c libraryCredential, method string, params map[string]any) (openListData, error) {
	body, err := json.Marshal(params)
	if err != nil {
		return openListData{}, errLibrary
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base.JoinPath("api/fs", method).String(), bytes.NewReader(body))
	if err != nil {
		return openListData{}, errLibrary
	}
	req.Header.Set("Authorization", c.Token)
	req.Header.Set("Content-Type", "application/json")
	var result struct {
		Code int
		Data *openListData
	}
	if err := libraryJSON(req, &result); err != nil {
		return openListData{}, err
	}
	if result.Code >= 400 && result.Code < 600 {
		return openListData{}, &statusError{Code: result.Code}
	}
	if result.Code != 200 || result.Data == nil {
		return openListData{}, errLibrary
	}
	return *result.Data, nil
}

func (s *privateSource) openList(ctx context.Context, c libraryCredential, dir string, page int) ([]fileEntry, bool, error) {
	data, err := s.openCall(ctx, c, "list", map[string]any{"path": dir, "page": page, "per_page": privatePage})
	if err != nil {
		return nil, false, err
	}
	if len(data.Content) > privatePage || data.Total < 0 || len(data.Content) == 0 && data.Total > (page-1)*privatePage {
		return nil, false, errLibrary
	}
	var entries []fileEntry
	for _, item := range data.Content {
		entries = append(entries, fileEntry{item.Name, item.Dir})
	}
	return entries, page*privatePage < data.Total, nil
}

func (s *privateSource) openFile(ctx context.Context, c libraryCredential, file string) (*http.Request, error) {
	data, err := s.openCall(ctx, c, "get", map[string]any{"path": file})
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(data.RawURL)
	if err != nil || data.Dir || !strings.HasSuffix(file, "/"+data.Name) || data.Name == "" || strings.Contains(data.Name, "/") ||
		u.Scheme != s.base.Scheme || u.Host != s.base.Host || u.User != nil || strings.Contains(data.RawURL, "#") || !safeLibraryURLPath(u) {
		return nil, errLibrary
	}
	// A signed raw URL never receives the OpenList API token.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errLibrary
	}
	return req, nil
}
