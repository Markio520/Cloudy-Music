package model

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// CoverRefPrefix marks a persistent cover reference, not a URL. A cover whose
// URL carries a short-lived signature is stored as one of these instead of
// its URL; the reference names the source and source-local track key, which
// are stable, plus enough text to ask the source again.
const CoverRefPrefix = "cloudy-cover:"

// CoverRef is the stable description of a cover that has a short-lived URL.
// It does not itself grant access: the named source must still be enabled and
// re-resolve the cover for this track.
type CoverRef struct {
	SourceID  string `json:"sourceId"`
	SourceKey string `json:"key"`
	Title     string `json:"title,omitempty"`
	Artist    string `json:"artist,omitempty"`
}

// EncodeCoverRef returns the opaque persistent representation of a cover ref.
func EncodeCoverRef(ref CoverRef) string {
	b, _ := json.Marshal(ref)
	return CoverRefPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCoverRef reads a cover ref made by EncodeCoverRef.
func DecodeCoverRef(raw string) (CoverRef, bool) {
	body, ok := strings.CutPrefix(raw, CoverRefPrefix)
	if !ok {
		return CoverRef{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return CoverRef{}, false
	}
	var ref CoverRef
	if json.Unmarshal(b, &ref) != nil || ref.SourceID == "" || ref.SourceKey == "" {
		return CoverRef{}, false
	}
	return ref, true
}
