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

func TestGuardServerRetriesEmptyRollbackDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "旧版 安装", "Server")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	leftover, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	interrupted := errors.New("simulated download interruption")
	if err = protectServerUpdate(dir, func() error { return interrupted }); !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	if now, e := os.Lstat(dir); e != nil || !os.SameFile(leftover, now) {
		t.Fatal("removed pre-existing rollback directory")
	}
	// Mimic MyGo swapping an empty directory for a complete signed payload.
	payload := syntheticDeployment(t)
	if err = protectServerUpdate(dir, func() error {
		if e := os.Rename(dir, dir+".old"); e != nil {
			return e
		}
		return os.Rename(payload, dir)
	}); err != nil {
		t.Fatal(err)
	}
	if err = protectServerUpdate(dir, func() error { return interrupted }); !errors.Is(err, interrupted) {
		t.Fatal("complete replacement blocked", err)
	}
	for _, name := range []string{"private.sqlite", ".hidden"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, name)
			if e := os.WriteFile(path, []byte("preserve"), 0600); e != nil {
				t.Fatal(e)
			}
			if e := protectServerUpdate(root, func() error { t.Fatal("unmanaged directory replaced"); return nil }); !errors.Is(e, errServerUpdate) {
				t.Fatal(e)
			}
			if b, e := os.ReadFile(path); e != nil || string(b) != "preserve" {
				t.Fatal("unmanaged file changed")
			}
		})
	}
}
