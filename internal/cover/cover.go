// Package cover reads artwork from local files and explicitly configured providers.
package cover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var largeSlots = make(chan struct{}, 2)
var hugeSlot = make(chan struct{}, 1)

// ReserveLarge shares the full-size decode budget between desktop views
// and media controls. A 4096-square image needs 64 MiB of RGBA before
// scaling. Admit only one such image, leaving room for ordinary covers.
func ReserveLarge(ctx context.Context, pixels int) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if pixels <= 2<<20 {
		return func() {}, nil
	}
	// Acquire the narrower gate first. Waiting for a huge image must
	// never occupy the remaining slot for smaller images.
	huge := pixels >= 16<<20
	if huge {
		select {
		case hugeSlot <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	select {
	case largeSlots <- struct{}{}:
		return func() {
			<-largeSlots
			if huge {
				<-hugeSlot
			}
		}, nil
	case <-ctx.Done():
		if huge {
			<-hugeSlot
		}
		return nil, ctx.Err()
	}
}

// Sized marks local artwork for downsampling without rewriting signed URLs.
func Sized(pic string, n int) string {
	base, _ := LocalSize(pic)
	if _, ok := localPath(base); ok && n > 0 {
		return fmt.Sprintf("%s%s%d", base, localSizeMark, n)
	}
	return pic
}

// localSizeMark parts a local cover's path from the size Sized asked for,
// which no path holds.
const localSizeMark = "\x00px="

// LocalSize returns the local cover raw names and the size Sized asked
// for it at, or 0 when raw is no local cover of a size.
func LocalSize(raw string) (string, int) {
	path, size, ok := strings.Cut(raw, localSizeMark)
	if !ok {
		return raw, 0
	}
	n, _ := strconv.Atoi(size)
	return path, n
}

// Fetch reads the original artwork.
func Fetch(raw string) ([]byte, error) { return FetchLimited(raw, 0) }

var errFetchTooLarge = errors.New("image exceeds byte limit")

// Remote is installed once at startup. Only the provider can authorize a URL.
var Remote func(string, int64) ([]byte, error)

// FetchLimited uses the same cover source as Fetch with an optional byte
// limit. A non-positive limit leaves the read unbounded.
func FetchLimited(raw string, limit int64) ([]byte, error) {
	raw, _ = LocalSize(raw)
	if path, ok := localPath(raw); ok {
		if limit <= 0 {
			return os.ReadFile(path)
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		if info, err := file.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > limit {
			return nil, errFetchTooLarge
		}
		return readImageBytes(file, limit)
	}
	if Remote == nil {
		return nil, errors.New("no cover provider")
	}
	return Remote(raw, limit)
}

func readImageBytes(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		return io.ReadAll(r)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) == limit {
		var extra [1]byte
		if _, err := io.ReadFull(r, extra[:]); err == nil {
			return nil, errFetchTooLarge
		} else if err != io.EOF {
			return nil, err
		}
	}
	return data, nil
}

// localPath returns the file raw names, if it names one rather than a
// picture on the image CDN.
func localPath(raw string) (string, bool) {
	if len(raw) >= 7 && strings.EqualFold(raw[:7], "file://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", false
		}
		path := u.Path
		if runtime.GOOS == "windows" {
			if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
				if isDriveHost(u.Host) {
					return filepath.FromSlash(u.Host + path), true
				}
				return filepath.FromSlash("//" + u.Host + path), true
			}
			if len(path) >= 3 && path[0] == '/' && isASCIIAlpha(path[1]) && path[2] == ':' {
				path = path[1:]
			}
		} else if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			return "", false
		}
		if path == "" {
			return "", false
		}
		return filepath.FromSlash(path), true
	}
	if strings.Contains(raw, "://") {
		return "", false
	}
	return raw, filepath.IsAbs(raw)
}

func isASCIIAlpha(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

func isDriveHost(host string) bool {
	return len(host) == 2 && isASCIIAlpha(host[0]) && host[1] == ':'
}
