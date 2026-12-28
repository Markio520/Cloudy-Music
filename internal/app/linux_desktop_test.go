package app

import (
	"os"
	"slices"
	"testing"
)

func TestLinuxDesktopLaunch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "profile")
	t.Setenv("XDG_CACHE_HOME", "../cache")
	t.Setenv("XDG_DATA_HOME", "/home/测试/.local/share")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	want := []string{"cloudy-music", "--hidden", "file:///tmp/歌%20%23%25%3F.flac", "file://LOCALHOST/tmp/a.wav",
		"/tmp/中文 ? # %.wav", "dir/song%20.flac", "https://example.invalid/path"}
	os.Args = append(slices.Clone(want[:2]), "file://remote/tmp/a.wav", "file://user@localhost/tmp/a.wav",
		"FILE:relative.wav", "file:///tmp/bad%xx.wav", "file:///tmp/bad%00.wav", "file:///tmp/x.wav?y", "file:///tmp/x.wav#frag")
	os.Args = append(os.Args, want[2:]...)
	prepareLinuxDesktop()
	if !slices.Equal(os.Args, want) {
		t.Fatalf("unexpected launch arguments %q", os.Args)
	}
	if os.Getenv("XDG_CONFIG_HOME") != "" || os.Getenv("XDG_CACHE_HOME") != "" ||
		os.Getenv("XDG_DATA_HOME") != "/home/测试/.local/share" || os.Getenv("XDG_RUNTIME_DIR") != "/run/user/1000" {
		t.Fatal("invalid XDG fallback")
	}
}
