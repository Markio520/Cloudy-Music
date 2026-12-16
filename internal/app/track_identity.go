package app

import "github.com/Markio520/Cloudy-Music/internal/model"

// identitySeen reports whether any stable identity of t is in seen and, if
// not, adds all of them. It is the set-based counterpart of SameRecording
// for callers that dedupe a list across source candidates.
func identitySeen(seen map[string]bool, t *model.Track) bool {
	for _, k := range t.IdentityKeys() {
		if seen[k] {
			return true
		}
	}
	for _, k := range t.IdentityKeys() {
		seen[k] = true
	}
	return false
}

func markIdentity(seen map[string]bool, t *model.Track) {
	for _, k := range t.IdentityKeys() {
		seen[k] = true
	}
}
