package playlistimport

import (
	"net/url"
	"regexp"
	"strings"
)

var linkPattern = regexp.MustCompile(`(?i)https?://[^\s<>"'` + "`" + `]+`)

// platformHosts 是各平台的主机白名单（按域名后缀匹配）。只是识别，绝不请求。
var platformHosts = []struct {
	platform string
	suffixes []string
}{
	{"netease", []string{"music.163.com", "163cn.tv", "y.music.163.com"}},
	{"qq", []string{"y.qq.com", "qq.com"}},
	{"kugou", []string{"kugou.com"}},
	{"kuwo", []string{"kuwo.cn"}},
	{"migu", []string{"music.migu.cn", "migu.cn"}},
	{"spotify", []string{"open.spotify.com", "spotify.link", "spotify.com"}},
	{"apple", []string{"music.apple.com", "itunes.apple.com"}},
}

// ExtractLinks 从文本里找出 http(s) 链接并识别平台。只做识别。
func ExtractLinks(text string) []Link {
	var out []Link
	seen := map[string]bool{}
	for _, raw := range linkPattern.FindAllString(text, -1) {
		u := strings.TrimRight(raw, ".,;:!?)]}，。；：！？）】")
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, classifyLink(u))
	}
	return out
}

func classifyLink(raw string) Link {
	l := Link{URL: raw, Kind: "unknown"}
	u, err := url.Parse(raw)
	if err != nil {
		return l
	}
	host := strings.ToLower(u.Hostname())
	for _, p := range platformHosts {
		for _, suffix := range p.suffixes {
			if host == suffix || strings.HasSuffix(host, "."+suffix) {
				l.Platform = p.platform
				break
			}
		}
		if l.Platform != "" {
			break
		}
	}
	routePath, routeQuery := u.Path, u.RawQuery
	if frag := strings.TrimSpace(u.Fragment); frag != "" {
		if fp, fq, ok := strings.Cut(frag, "?"); ok {
			if routePath == "" || routePath == "/" || strings.HasPrefix(fp, "/") {
				routePath = fp
			} else {
				routePath = routePath + "/" + fp
			}
			if routeQuery == "" {
				routeQuery = fq
			} else {
				routeQuery = routeQuery + "&" + fq
			}
		} else if strings.Contains(frag, "/") {
			if routePath == "" || routePath == "/" || strings.HasPrefix(frag, "/") {
				routePath = frag
			} else {
				routePath = routePath + "/" + frag
			}
		}
	}
	lower := strings.ToLower(routePath + "?" + routeQuery)
	switch {
	case strings.Contains(lower, "playlist"):
		l.Kind = "playlist"
	case strings.Contains(lower, "album"):
		l.Kind = "album"
	case strings.Contains(lower, "artist"):
		l.Kind = "artist"
	case strings.Contains(lower, "song") || strings.Contains(lower, "track"):
		l.Kind = "track"
	}
	if id := queryParamFold(routeQuery, "id", "playlist_id"); id != "" {
		l.ID = id
	} else {
		parts := strings.Split(strings.Trim(routePath, "/"), "/")
		for i := 0; i+1 < len(parts); i++ {
			switch strings.ToLower(parts[i]) {
			case "playlist", "album", "track", "song", "artist":
				if parts[i+1] != "" {
					l.ID = parts[i+1]
				}
			}
			if l.ID != "" {
				break
			}
		}
	}
	return l
}

func queryParamFold(rawQuery string, keys ...string) string {
	if rawQuery == "" {
		return ""
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return ""
	}
	for _, want := range keys {
		for k, vals := range q {
			if strings.EqualFold(k, want) {
				for _, v := range vals {
					if v != "" {
						return v
					}
				}
			}
		}
	}
	return ""
}
