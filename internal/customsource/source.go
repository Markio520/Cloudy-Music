// Package customsource aggregates listener-configured music catalogues.
package customsource

import (
	"context"
	"net/http"
)

type Candidate struct {
	SourceID     string `json:"sourceId"`
	Key          string `json:"key"`
	Codec        string `json:"codec,omitempty"`
	Bitrate      int    `json:"bitrate,omitempty"`
	Downloadable bool   `json:"downloadable,omitempty"`
	Attribution  string `json:"attribution,omitempty"`
}

// Track.Key is stable within its source. The manager assigns a queue ID.
type Track struct {
	Preview      bool        `json:"preview,omitempty"`
	Original     bool        `json:"original,omitempty"`
	Key          string      `json:"key,omitempty"`
	Codec        string      `json:"codec,omitempty"`
	Bitrate      int         `json:"bitrate,omitempty"`
	Attribution  string      `json:"attribution,omitempty"`
	Candidates   []Candidate `json:"-"`
	PinnedSource string      `json:"-"`
	ID           int64       `json:"id"`
	Title        string      `json:"title"`
	Artists      []string    `json:"artists"`
	Album        string      `json:"album"`
	DurationMS   int64       `json:"durationMs"`
	Quality      string      `json:"quality,omitempty"`
	SourceID     string      `json:"sourceId,omitempty"`
	CoverURL     string      `json:"coverUrl,omitempty"`
	// CoverSourceID 与 CoverKey 记录聚合时实际提供封面的来源与其曲目键。
	// 只由宿主在 merge 时填写，远端 JSON 不能设置。
	CoverSourceID string `json:"-"`
	CoverKey      string `json:"-"`
	Lyrics        string `json:"lyrics,omitempty"`
	Downloadable  bool   `json:"downloadable,omitempty"`
}

// Result describes a candidate. The player checks the audio itself before
// accepting it. URLs can carry signatures and must never go in logs.
type Result struct {
	Preview       bool         `json:"preview,omitempty"`
	Client        *http.Client `json:"-"`
	MinAACKbps    int          `json:"-"`
	RejectUnknown bool         `json:"-"`
	MinKbps       int          `json:"-"`
	MinDurationMS int64        `json:"-"`
	SourceName    string       `json:"-"`
	URL           string       `json:"url"`
	Format        string       `json:"format"`
	Size          int64        `json:"size"`
	DurationMS    int64        `json:"durationMs"`
	Downloadable  bool         `json:"downloadable,omitempty"`
}

type Source interface {
	Name() string
	ID() string
	Search(context.Context, string) ([]Track, error)
	Resolve(context.Context, Track) (Result, error)
	Check(context.Context) error
}
