package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestGuardServerDuringUpdate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Server")
	interrupted := errors.New("interrupted")
	err := protectServerUpdate(dir, func() error {
		if st, e := os.Stat(dir); e != nil || !st.IsDir() {
			t.Fatal("missing rollback directory")
		}
		return interrupted
	})
	if !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	if _, e := os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("left placeholder")
	}
	db := filepath.Join(dir, "private.sqlite")
	err = protectServerUpdate(dir, func() error {
		if e := os.WriteFile(db, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
		return interrupted
	})
	if !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	if !errors.Is(protectServerUpdate(dir, func() error { t.Fatal("unexpected install"); return nil }), errServerUpdate) {
		t.Fatal("unmanaged files permitted")
	}
	if b, e := os.ReadFile(db); e != nil || string(b) != "fixture" {
		t.Fatal("removed private data")
	}
}
