//go:build !windows && (!linux || android) && (!darwin || ios)

package player

// openOther opens audio in format, which the player's own decoders do not
// read, on platforms without a supplemental decoder.
func openOther(dl *download, durationMs int64, format string) (stream, error) {
	return nil, &UnsupportedError{Format: format}
}
