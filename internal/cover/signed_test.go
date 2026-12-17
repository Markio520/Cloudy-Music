package cover

import "testing"

// Cover sizing must not rewrite a signed URL, even before a provider is installed.
func TestCoverSignedURLBeforeStartup(t *testing.T) {
	const raw = "http://127.0.0.1:1/art?sig=synthetic"
	if Sized(raw, 96) != raw {
		t.Fatal("signed URL changed")
	}
}
