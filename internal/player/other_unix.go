//go:build (linux && !android) || (darwin && !ios)

package player

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Only use an installed pair from a known system package prefix. Never
// search PATH or accept executable names or options from a media source.
func systemAudioTools() (probe, decoder string) {
	prefixes := []string{"/usr"}
	if runtime.GOOS == "darwin" {
		prefixes = []string{"/opt/homebrew", "/usr/local"}
	}
	for _, prefix := range prefixes {
		find := func(name string) string {
			path, err := filepath.EvalSymlinks(filepath.Join(prefix, "bin", name))
			if err != nil {
				return ""
			}
			rel, err := filepath.Rel(prefix, path)
			if err != nil || !filepath.IsLocal(rel) {
				return ""
			}
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 || info.Mode()&0002 != 0 {
				return ""
			}
			return path
		}
		if p, d := find("ffprobe"), find("ffmpeg"); p != "" && d != "" {
			return p, d
		}
	}
	return "", ""
}

func openOther(dl *download, _ int64, format string) (stream, error) {
	probe, decoder := systemAudioTools()
	if probe == "" {
		return nil, fmt.Errorf("%w，请安装系统版 FFmpeg 和 FFprobe 后重试", &UnsupportedError{Format: format})
	}
	return openFFmpeg(dl, format, probe, decoder)
}
