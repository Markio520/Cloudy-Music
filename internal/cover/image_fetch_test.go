package cover

import (
	"errors"

	"os"
	"path/filepath"

	"testing"
)

// The byte limit also applies after stripping a requested size from a local path.
func TestFetchLimitedLocal(t *testing.T) {
	const data = "123456789"
	path := filepath.Join(t.TempDir(), "cover.webp")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	url := Sized(path, 114)
	if got, err := FetchLimited(url, 4); got != nil || !errors.Is(err, errFetchTooLarge) {
		t.Fatalf("oversized local file was not rejected: %v", err)
	}
	if got, err := FetchLimited(url, int64(len(data))); string(got) != data || err != nil {
		t.Fatalf("exact-length local file was not read: %v", err)
	}
	if got, err := Fetch(url); string(got) != data || err != nil {
		t.Fatalf("ordinary local fetch changed: %v", err)
	}
}
