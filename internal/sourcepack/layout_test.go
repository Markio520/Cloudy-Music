package sourcepack

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreLayoutPreservesDisable(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	p := v2Preview(t, key, twoSources)
	s := Store{t.TempDir()}
	check(t, s.Install(p, p.Fingerprint))
	a, b := p.Sources[0].ID, p.Sources[1].ID
	check(t, s.SetChild(p.ID, a, true))
	before, err := os.ReadFile(s.path())
	check(t, err)
	layout := []Layout{{p.ID, "different", []Switch{{b, true}, {a, false}}}}
	if s.RestoreLayout(layout) == nil {
		t.Fatal("publisher mismatch")
	}
	layout[0].Fingerprint = p.Fingerprint
	check(t, s.RestoreLayout(layout))
	backups, _ := filepath.Glob(filepath.Join(s.Dir, ".before-restore-*"))
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	saved, err := os.ReadFile(backups[0])
	check(t, err)
	if !bytes.Equal(before, saved) {
		t.Fatal("bad backup")
	}
	check(t, s.RestoreLayout(layout))
	entries, err := s.List()
	check(t, err)
	if len(entries) != 1 || entries[0].Enabled || entries[0].Sources[0].ID != b {
		t.Fatal("unsafe restore")
	}
}
