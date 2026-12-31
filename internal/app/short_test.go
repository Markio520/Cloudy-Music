package app

import "testing"

// skipSlowVisualInShort skips multi-second software-rendered frame-by-frame
// visual tests when running with -short for fast daily regression.
// Full CI and release verification omit -short so every visual test still runs.
func skipSlowVisualInShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skip slow frame-by-frame visual test in -short mode")
	}
}
