package sourcepack

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"testing"
)

// No signed v1 file can activate a factory backed by local credentials.
func TestPrivateLibraryPackRejected(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	check(t, err)
	for _, kind := range []string{"webdav", "navidrome", "jellyfin", "openlist"} {
		m := manifest("https://example.invalid")
		m.Source.Type = kind
		data, err := json.Marshal(m)
		check(t, err)
		if _, err := Sign(data, key); err == nil {
			t.Errorf("%s accepted", kind)
		}
	}
}
