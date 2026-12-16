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
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if u.User != nil {
		return true
	}
	q := u.Query()
	for name, values := range q {
		lower := strings.ToLower(name)
		for _, word := range []string{"sign", "sig", "token", "auth", "expire", "credential", "secret", "access", "key", "policy"} {
			if strings.Contains(lower, word) {
				return true
			}
		}
		if !publicCoverParams[lower] {
			return true
		}
		for _, v := range values {
			if len(v) >= 16 && !publicCoverParams[lower] {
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
	if t.SourceID == "" || t.SourceKey == "" {
		t.Album.PicURL = ""
		return t
	}
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	t.Album.PicURL = model.EncodeCoverRef(model.CoverRef{
		SourceID: t.SourceID, SourceKey: t.SourceKey, Title: t.Name, Artist: artist,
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
