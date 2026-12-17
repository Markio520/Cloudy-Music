package app

import (
	"path/filepath"
	"strings"
)

// Detect competing instances without probing other music clients.
func holderOf(names []string) string {
	for _, n := range names {
		n = strings.ToLower(strings.TrimSuffix(filepath.Base(n), filepath.Ext(n)))
		switch {
		case n == "cloudy" || strings.HasPrefix(n, "cloudy "):
			return "另一个 Cloudy"
		}
	}

	return ""
}
