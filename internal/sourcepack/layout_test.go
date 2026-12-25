package sourcepack

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	layout := []Layout{{p.ID, "different", []Switch{{b, true}, {a, false}}, false}}
	if s.RestoreLayout(layout) == nil {
		t.Fatal("publisher mismatch")
	}
	layout[0].Fingerprint = p.Fingerprint
	// A phone turns off a whole package without naming its sources.
	other := Store{t.TempDir()}
	check(t, other.Install(p, p.Fingerprint))
	check(t, other.SetChild(p.ID, a, true))
	check(t, other.RestoreLayout([]Layout{{ID: p.ID, Fingerprint: p.Fingerprint, Off: true}}))
	if off, err := other.List(); err != nil || len(off) != 1 || off[0].Enabled {
		t.Fatalf("still on: %+v %v", off, err)
	}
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

func TestRestoreMissingAtomic(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	p := v2Preview(t, key, twoSources)
	other := v2Preview(t, key, strings.NewReplacer("demo", "kept", "Main", "Different", "Extra", "Else", "example.invalid", "a.example.invalid", "other.invalid", "b.example.invalid").Replace(twoSources))
	store := Store{t.TempDir()}
	check(t, store.Install(other, other.Fingerprint))
	check(t, store.SetChild(other.ID, "extra", true))
	before, err := os.ReadFile(store.path())
	check(t, err)
	layout := []Layout{{p.ID, "wrong", []Switch{{"extra", true}, {"main", true}}, false}, {other.ID, other.Fingerprint, []Switch{{"main", true}, {"extra", false}}, false}}
	if store.RestoreMissing(layout, p) == nil {
		t.Fatal("wrong publisher accepted")
	}
	layout[0].Fingerprint = p.Fingerprint
	corrupt := p
	corrupt.raw = bytes.Clone(p.raw)
	corrupt.raw[0] ^= 1
	if store.RestoreMissing(layout, corrupt) == nil {
		t.Fatal("invalid signed bytes accepted")
	}
	check(t, store.RestoreMissing(layout, p))
	if store.RestoreMissing(layout, p) == nil {
		t.Fatal("replayed installation silently updated the existing package")
	}
	entries, err := store.List()
	check(t, err)
	if len(entries) != 2 || entries[0].ID != p.ID || entries[0].Enabled || entries[0].Sources[0].ID != "extra" || entries[1].ID != other.ID || !entries[1].Enabled || entries[1].Sources[0].Source.Enabled || !entries[1].Sources[1].Source.Enabled {
		t.Fatal("unexpected ordering or switches")
	}
	backups, err := filepath.Glob(filepath.Join(store.Dir, ".before-restore-*"))
	check(t, err)
	if len(backups) != 1 {
		t.Fatal("wrong number of backups", len(backups))
	}
	saved, err := os.ReadFile(backups[0])
	check(t, err)
	if !bytes.Equal(before, saved) {
		t.Fatal("pre-restore snapshot changed")
	}
}

func TestRestoreBackupRotationAndSaveFailureCleanup(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	p := v2Preview(t, key, twoSources)
	s := Store{t.TempDir()}
	check(t, s.Install(p, p.Fingerprint))
	layout := []Layout{{p.ID, p.Fingerprint, []Switch{{p.Sources[1].ID, false}, {p.Sources[0].ID, false}}, false}}

	// Plant a legacy old backup that should be pruned first once cap is exceeded.
	legacyBackup := filepath.Join(s.Dir, ".before-restore-legacy.json")
	check(t, os.WriteFile(legacyBackup, []byte("legacy"), 0600))
	oldTime := time.Now().Add(-time.Hour)
	check(t, os.Chtimes(legacyBackup, oldTime, oldTime))

	for i := 0; i < 8; i++ {
		check(t, s.RestoreLayout(layout))
		backups, err := filepath.Glob(filepath.Join(s.Dir, ".before-restore-*.json"))
		check(t, err)
		if len(backups) > maxRestoreBackups {
			t.Fatalf("iteration %d: got %d backups, want <= %d", i, len(backups), maxRestoreBackups)
		}
	}
	backups, err := filepath.Glob(filepath.Join(s.Dir, ".before-restore-*.json"))
	check(t, err)
	if len(backups) != maxRestoreBackups {
		t.Fatalf("got %d rotated backups, want %d", len(backups), maxRestoreBackups)
	}
	if _, err := os.Stat(legacyBackup); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest legacy backup was not pruned: %v", err)
	}

	// Simulate save failure: the temporary pre-restore snapshot created for the
	// failed restore must be removed while existing backups remain intact.
	beforeSet := map[string]bool{}
	for _, b := range backups {
		beforeSet[b] = true
	}
	origSave := saveStore
	t.Cleanup(func() { saveStore = origSave })
	saveErr := fmt.Errorf("simulated disk full")
	saveStore = func(Store, []record) error { return saveErr }
	if err := s.RestoreLayout(layout); !errors.Is(err, saveErr) {
		t.Fatalf("expected save error, got %v", err)
	}
	afterBackups, err := filepath.Glob(filepath.Join(s.Dir, ".before-restore-*.json"))
	check(t, err)
	if len(afterBackups) != len(beforeSet) {
		t.Fatalf("failed save leaked backup: before=%d after=%d", len(beforeSet), len(afterBackups))
	}
	for _, b := range afterBackups {
		if !beforeSet[b] {
			t.Fatalf("unexpected new backup left behind after failed save: %s", b)
		}
	}
}
