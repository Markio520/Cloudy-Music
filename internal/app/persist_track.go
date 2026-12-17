package app

import (
	"net/url"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// publicCoverParams are query parameter names that describe a public image
// (size, format and the like) rather than granting access to it.
var publicCoverParams = map[string]bool{
	"w": true, "h": true, "width": true, "height": true, "size": true,
	"quality": true, "q": true, "format": true, "fm": true, "param": true,
	"x-oss-process": true,
}

// coverSecretWords 是查询参数名里表示短时授权的词根，命中即按临时封面处理。
var coverSecretWords = []string{"sign", "sig", "token", "auth", "expire", "credential", "secret", "access", "key", "policy"}

// looksLikeHTTPURL 只在 url.Parse 失败时用来判断这段文本是否像 HTTP 地址：
// 像地址的坏字符串也要按临时封面处理，本地路径则保持原样。
func looksLikeHTTPURL(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// publicCoverValue 判断公开尺寸参数的值是否仍然像一个普通尺寸值：数字类
// 参数要全是数字，其他参数只允许尺寸值里的常见字符；过长或带控制字符的
// 值不能当成公开参数放行。错误文本中不出现原始地址。
func publicCoverValue(name, v string) bool {
	if v == "" {
		return true
	}
	if len(v) > 64 {
		return false
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-.,/:*", r) {
			return false
		}
	}
	switch name {
	case "w", "h", "width", "height", "quality", "q":
		for _, r := range v {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// temporaryCoverURL reports whether raw is a cover URL whose query grants
// short-lived access instead of naming a public image. A URL with user info
// is always private. Unknown query parameters count as grants unless they
// are a known public sizing parameter: failing safe leaves the reusable
// cover reference, not a URL that may expire.
func temporaryCoverURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		// 解析不了的内容不再默认当成公开封面：像 URL 就按临时封面处理。
		return looksLikeHTTPURL(raw)
	}
	if (u.Scheme != "http" && u.Scheme != "https") && !(u.Scheme == "" && u.Host != "") {
		return false
	}
	if u.User != nil {
		return true
	}
	// URL.Query 会静默丢掉 ParseQuery 的错误（分号分隔、损坏的百分号转义
	// 等），被丢掉的参数可能正是签名。解析出错一律保守当成临时封面。
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return true
	}
	for name, values := range q {
		lower := strings.ToLower(name)
		for _, word := range coverSecretWords {
			if strings.Contains(lower, word) {
				return true
			}
		}
		if !publicCoverParams[lower] {
			return true
		}
		for _, v := range values {
			if !publicCoverValue(lower, v) {
				return true
			}
		}
	}
	return false
}

// persistentTrack returns a copy of t safe to write to disk: a short-lived
// cover URL becomes a stable cover reference naming the source and local
// track key, from which the enabled source can resolve a fresh URL again.
// The in-memory track (and the URL playback is using right now) is untouched.
// Local file paths and a locally chosen cover are not URLs of this shape and
// keep their value.
func persistentTrack(t model.Track) model.Track {
	if !temporaryCoverURL(t.Album.PicURL) {
		return t
	}
	// 聚合时封面可能来自另一个来源（音频主源没有图）；优先用实际供图
	// 来源及其曲目键生成引用，旧数据没有这两个字段时退回音频主源。
	sourceID, sourceKey := t.SourceID, t.SourceKey
	if t.Album.CoverSourceID != "" && t.Album.CoverKey != "" {
		sourceID, sourceKey = t.Album.CoverSourceID, t.Album.CoverKey
	}
	if sourceID == "" || sourceKey == "" {
		t.Album.PicURL = ""
		return t
	}
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	t.Album.PicURL = model.EncodeCoverRef(model.CoverRef{
		SourceID: sourceID, SourceKey: sourceKey, Title: t.Name, Artist: artist,
	})
	return t
}

func persistentTracks(tracks []model.Track) []model.Track {
	out := make([]model.Track, len(tracks))
	for i := range tracks {
		out[i] = persistentTrack(tracks[i])
	}
	return out
}

func persistentPlayed(played []playedSong) []playedSong {
	out := make([]playedSong, len(played))
	for i := range played {
		out[i] = played[i]
		out[i].Track = persistentTrack(played[i].Track)
	}
	return out
}

func persistentDownloadItems(items []download.Item) []download.Item {
	out := make([]download.Item, len(items))
	for i := range items {
		out[i] = items[i]
		out[i].Track = persistentTrack(items[i].Track)
	}
	return out
}
