// Package model is the shared, UI-independent data model of Cloudy Music.
//
// These are the long-term home of the song, artist, album, playlist and
// stream types. The old netease package keeps temporary type aliases to the
// types below so that its many callers can migrate in small steps; nothing
// in this package refers back to that package or to any specific service.
package model

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// Artist is one performer of a track.
type Artist struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Album is the release a track belongs to. An empty Name and a zero ID mean
// the source did not say.
type Album struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	PicURL string `json:"picUrl"`
	// Mark carries the source's explicit-content flags, markExplicit among
	// them. The lists of an artist's albums carry it, an album's own page
	// often 0.
	Mark int64 `json:"mark,omitempty"`
	// TagArtist is the album artist a file's tags name (TPE2, ALBUMARTIST),
	// for files only: it keeps an album of songs with guests one (#347).
	TagArtist string `json:"tagArtist,omitempty"`
}

// markExplicit is the flag of Mark that means explicit content: the clean
// version of the same album has it not (#87).
const markExplicit = 1 << 20

// Explicit reports whether the album is marked explicit.
func (al *Album) Explicit() bool { return al.Mark&markExplicit != 0 }

// Track is one song of a source. The first block is the cross-source data a
// listener keeps in a playlist; the rest is source metadata. A Track does
// not hold a signed URL, a cookie or a temporary access token: use the
// source's own lookup for a stream.
type Track struct {
	SourceKey    string                   `json:"sourceKey,omitempty"`
	Candidates   []customsource.Candidate `json:"candidates,omitempty"`
	PinnedSource string                   `json:"pinnedSource,omitempty"`
	CustomLyrics string                   `json:"customLyrics,omitempty"`
	SourceID     string                   `json:"sourceId,omitempty"`
	Downloadable bool                     `json:"downloadable,omitempty"`
	ID           int64                    `json:"id"`
	Name         string                   `json:"name"`
	Artists      []Artist                 `json:"ar"`
	Album        Album                    `json:"al"`
	Duration     int64                    `json:"dt"` // milliseconds
	Fee          int                      `json:"fee"`
	// Mark is the source's flags of the song, a 64-bit number; markExplicit
	// among them.
	Mark int64 `json:"mark,omitempty"`
	// No and Cd are where the track sits in its album: its number, and
	// the disc's; 0 where unknown.
	No    Num      `json:"no,omitempty"`
	Cd    Num      `json:"cd,omitempty"`
	Alias []string `json:"alia"`
	// Reason says why a recommendation was picked.
	Reason string `json:"reason"`
	// Privilege is what the listener may do with the track, if known.
	Privilege *Privilege `json:"privilege"`
	// A podcast's episode plays as a track of its audio, ID, with the
	// episode's ProgramID, the PodcastID it is in, and what it is about.
	ProgramID   int64  `json:"programId,omitempty"`
	PodcastID   int64  `json:"podcastId,omitempty"`
	Description string `json:"description,omitempty"`
	// LocalPath is where a downloaded or otherwise local song is, rather
	// than streamed: its cover is a file too, in PicURL.
	LocalPath string `json:"localPath,omitempty"`
	// Origin is the song this one covers, where the source knows it (#484).
	Origin *struct {
		ID int64 `json:"songId"`
	} `json:"originSongSimpleData,omitempty"`
}

// Privilege is what a source lets the listener, or nobody, do with a track.
type Privilege struct {
	ID int64 `json:"id"`
	St int   `json:"st"` // below 0: taken down
	Pl int   `json:"pl"` // the best bit rate the listener may play; 0 for none
	// Cs is whether the listener uploaded the track to their cloud drive,
	// which they play from whatever its rights.
	Cs bool `json:"cs"`
}

// Explicit reports whether the song is marked explicit (#87).
func (t *Track) Explicit() bool { return t.Mark&markExplicit != 0 }

// ArtistNames joins the track's artists as the credits read.
func (t *Track) ArtistNames() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// Playable reports whether the listener can play the whole track: as their
// privilege says, or else as its fee does for anyone, VIP songs (1) and
// paid albums (4) giving only a preview.
func (t *Track) Playable() bool {
	if t.ProgramID > 0 {
		// An episode's audio has no privilege: whether it streams, as a
		// paid one bought, is up to its stream.
		return true
	}
	if t.Privilege != nil {
		if t.Privilege.Cs {
			return true
		}
		return t.Privilege.St >= 0 && t.Privilege.Pl > 0
	}
	return t.Fee != 1 && t.Fee != 4
}

// Length is the track's duration as a time.Duration.
func (t *Track) Length() time.Duration { return time.Duration(t.Duration) * time.Millisecond }

// URL is the track's page, as a path relative to its source's site.
func (t *Track) URL() string {
	if t.ProgramID > 0 {
		return "/program?id=" + strconv.FormatInt(t.ProgramID, 10)
	}
	return "/song?id=" + strconv.FormatInt(t.ID, 10)
}

// Thread names the track's comments.
func (t *Track) Thread() string {
	if t.ProgramID > 0 {
		return "A_DJ_1_" + strconv.FormatInt(t.ProgramID, 10)
	}
	return "R_SO_4_" + strconv.FormatInt(t.ID, 10)
}

// Num is a number sent as a number or as a string, as "01" or "1/2" for a
// disc, read as 0 when it is neither.
type Num int

// Playlist is a list of tracks, as the shared model sees it.
type Playlist struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	CoverURL    string  `json:"coverImgUrl"`
	PicURL      string  `json:"picUrl"`
	Description string  `json:"description"`
	PlayCount   float64 `json:"playCount"`
	TrackCount  int     `json:"trackCount"`
	UpdateFreq  string  `json:"updateFrequency"`
	SpecialType int     `json:"specialType"` // 5: the listener's liked songs
	Privacy     int     `json:"privacy"`     // 10: only its creator sees it
	Subscribed  bool    `json:"subscribed"`  // the listener saved it
	// How many saved it, commented on it and shared it, on its page.
	SubscribedCount int `json:"subscribedCount"`
	CommentCount    int `json:"commentCount"`
	ShareCount      int `json:"shareCount"`
	Creator         struct {
		UserID   int64  `json:"userId"`
		Nickname string `json:"nickname"`
	} `json:"creator"`
	Tracks   []Track `json:"tracks"`
	TrackIDs []struct {
		ID int64 `json:"id"`
	} `json:"trackIds"`
	// Preview holds a chart's top songs, as its card shows them.
	Preview []ChartLine `json:"-"`
}

// ChartLine is a song at the top of a chart: its name and its artist.
type ChartLine struct {
	First  string `json:"first"`
	Second string `json:"second"`
}

// PlaylistCover, if set, gives the cover the listener chose for the
// playlist with id, or "" for its own.
var PlaylistCover func(id int64) string

// Cover is the cover the playlist shows.
func (p *Playlist) Cover() string {
	if PlaylistCover != nil {
		if own := PlaylistCover(p.ID); own != "" {
			return own
		}
	}
	if p.CoverURL != "" {
		return p.CoverURL
	}
	return p.PicURL
}

// URL is the playlist's page, as a path relative to its source's site.
func (p *Playlist) URL() string { return "/playlist?id=" + strconv.FormatInt(p.ID, 10) }

// URL is the album's page, as a path relative to its source's site.
func (al *Album) URL() string { return "/album?id=" + strconv.FormatInt(al.ID, 10) }

// Stream is where a track streams from, and what it is.
type Stream struct {
	SourceName    string `json:"-"`
	SourceQuality string `json:"-"`
	URL           string `json:"-"`
	// Path is the file the song plays from, a downloaded or the listener's
	// own, or "" for a stream.
	Path string `json:"-"`
	Size int64  `json:"size"` // in bytes
	// Type is the format: mp3, or flac for the lossless levels.
	Type string `json:"type"`
	// Level is the level served, which may be below the one asked for.
	Level string `json:"level"`
	// Gain is how many dB to change the track by to sound as loud as
	// others, and Peak its loudest sample, 1 at full scale, or 0 if
	// unknown.
	Gain float64 `json:"gain"`
	Peak float64 `json:"peak"`
}

// SourceKey is the stable identity of a track inside a source. It does not
// depend on a list position, an expiring URL or a device path.
type SourceKey struct {
	SourceID string
	Key      string
}

// Key returns the track's stable source key. ok is false for a track that
// has no source identity yet (a local file, for example).
func (t *Track) Key() (SourceKey, bool) {
	if t.SourceID == "" || t.SourceKey == "" {
		return SourceKey{}, false
	}
	return SourceKey{SourceID: t.SourceID, Key: t.SourceKey}, true
}

// ValidPinnedSource reports whether source is a source this track can play
// from: a listed candidate, or its own source when no candidate list was
// supplied. A pin naming any other source is not a constraint the track can
// honour.
func (t *Track) ValidPinnedSource(source string) bool {
	if source == "" {
		return false
	}
	if len(t.Candidates) == 0 {
		return t.SourceID == source
	}
	for _, c := range t.Candidates {
		if c.SourceID == source {
			return true
		}
	}
	return false
}

// FromSourceTrack converts one search result of a custom source to the
// shared model. It is the one explicit bridge between the source layer and
// the song model.
//
// The returned track owns its Candidates slice: changing the input after the
// call cannot change it. PinnedSource is a host-set playback constraint, not
// data a remote catalogue may choose: it is kept only when it names a source
// this track can actually use (a candidate, or its own source without a
// candidate list); an unknown source is dropped rather than trusted.
func FromSourceTrack(v customsource.Track) Track {
	t := Track{
		ID:           v.ID,
		Name:         v.Title,
		Duration:     v.DurationMS,
		CustomLyrics: v.Lyrics,
		Downloadable: v.Downloadable,
		SourceID:     v.SourceID,
		SourceKey:    v.Key,
		Candidates:   slices.Clone(v.Candidates),
	}
	t.Album = Album{Name: v.Album, PicURL: v.CoverURL}
	for _, artist := range v.Artists {
		t.Artists = append(t.Artists, Artist{Name: artist})
	}
	if v.PinnedSource != "" && t.ValidPinnedSource(v.PinnedSource) {
		t.PinnedSource = v.PinnedSource
	}
	return t
}
