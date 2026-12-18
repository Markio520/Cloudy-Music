package customsource

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (s *privateSource) davRequest(ctx context.Context, c libraryCredential, file, method string) (*http.Request, error) {
	u := *s.base
	u.Path = strings.TrimSuffix(u.Path, "/") + file
	var body io.Reader
	if method == "PROPFIND" {
		body = strings.NewReader(`<?xml version="1.0" encoding="utf-8"?><propfind xmlns="DAV:"><prop><resourcetype/></prop></propfind>`)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, errLibrary
	}
	if body != nil {
		req.Header.Set("Depth", "1")
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	req.SetBasicAuth(c.Username, c.Password)
	return req, nil
}

// PROPFIND has no standard offset parameter. One Depth: 1 multistatus is
// one directory. Only follow direct children underneath this collection.
func (s *privateSource) davList(ctx context.Context, c libraryCredential, dir string, _ int) ([]fileEntry, bool, error) {
	req, err := s.davRequest(ctx, c, strings.TrimSuffix(dir, "/")+"/", "PROPFIND")
	if err != nil {
		return nil, false, err
	}
	res, err := AudioClient().Do(req)
	if ctx.Err() != nil {
		if res != nil {
			res.Body.Close()
		}
		return nil, false, ctx.Err()
	}
	if err != nil {
		return nil, false, errLibrary
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusMultiStatus {
		if err := statusFromResponse(res); err != nil {
			return nil, false, err
		}
		return nil, false, errLibrary
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, searchBytes+1))
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	var ms struct {
		XMLName   xml.Name `xml:"DAV: multistatus"`
		Responses []struct {
			Href  string `xml:"href"`
			Props []struct {
				Status     string    `xml:"status"`
				Collection *struct{} `xml:"prop>resourcetype>collection"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	if err != nil || len(data) > searchBytes || xml.Unmarshal(data, &ms) != nil {
		return nil, false, errLibrary
	}
	var entries []fileEntry
	for _, v := range ms.Responses {
		u, err := url.Parse(v.Href)
		if err != nil || u.User != nil || u.RawPath != "" || strings.ContainsAny(v.Href, "?#") || !safeLibraryPath(u.Path) ||
			(u.IsAbs() || u.Host != "") && (u.Scheme != s.base.Scheme || u.Host != s.base.Host) {
			continue
		}
		if strings.TrimSuffix(u.Path, "/") == strings.TrimSuffix(req.URL.Path, "/") {
			valid := false
			for _, prop := range v.Props {
				status := strings.Fields(prop.Status)
				if len(status) > 1 && status[1] == "200" && prop.Collection != nil {
					valid = true
				}
			}
			if !valid {
				return nil, false, errLibrary
			}
			continue
		}
		name, ok := strings.CutPrefix(u.Path, req.URL.Path)
		if !ok {
			continue
		}
		name = strings.TrimSuffix(name, "/")
		if name == "" || strings.Contains(name, "/") {
			continue
		}
		for _, prop := range v.Props {
			status := strings.Fields(prop.Status)
			if len(status) < 2 || status[1] != "200" {
				continue
			}
			entries = append(entries, fileEntry{name, prop.Collection != nil})
			break
		}
	}
	return entries, false, nil
}
