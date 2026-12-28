package app

import (
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
)

// Called on Linux before MyGo resolves the profile or forwards arguments
// to another instance. XDG requires relative paths to be ignored. Go's
// UserConfigDir and UserCacheDir would instead return an error.
func prepareLinuxDesktop() {
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR"} {
		if value := os.Getenv(key); value != "" && !path.IsAbs(value) {
			os.Unsetenv(key)
		}
	}
	if len(os.Args) > 1 {
		args := slices.DeleteFunc(os.Args[1:], invalidLinuxFileURI)
		os.Args = os.Args[:1+len(args)]
	}
}

// MyGo uses only URL.Path for file: arguments, so a remote authority or
// fragment could otherwise select a different local song. Leave decoding
// to MyGo so escaped percent signs in real names are decoded exactly once.
func invalidLinuxFileURI(arg string) bool {
	if len(arg) < 5 || !strings.EqualFold(arg[:5], "file:") {
		return false
	}
	u, err := url.Parse(arg)
	return err != nil || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, "localhost") ||
		!path.IsAbs(u.Path) || strings.ContainsRune(u.Path, 0) || strings.ContainsAny(arg, "?#")
}
