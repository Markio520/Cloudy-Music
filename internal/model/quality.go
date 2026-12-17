package model

import "errors"

// ErrUnavailable is returned for tracks without a playable source.
var ErrUnavailable = errors.New("this song isn't available to stream")

const UserAgent = "Cloudy-Music"
const AtEnd int64 = 0

// Levels are the stream levels, from the lowest.
var Levels = []string{"standard", "higher", "exhigh", "lossless", "hires", "jymaster"}

// Lossless reports whether level streams FLAC.
func Lossless(level string) bool {
	return level == "lossless" || level == "hires" || level == "jymaster"
}

var StreamTypes = []string{"mp3", "flac", "wav", "m4a", "aac", "wma"}
