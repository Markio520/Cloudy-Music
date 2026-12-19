//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func previewFiles(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	all, e := os.ReadDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	files := map[string][32]byte{}
	for _, f := range all {
		raw, e := os.ReadFile(filepath.Join(dir, f.Name()))
		if e != nil {
			t.Fatal(e)
		}
		files[f.Name()] = sha256.Sum256(raw)
	}
	return files
}
func TestPreviewMigration(t *testing.T) {
	dir := t.TempDir()
	if p, e := PreviewMigration(dir); p != nil || e != nil || len(previewFiles(t, dir)) != 0 {
		t.Fatal(p, e)
	}
	db, e := openServerDB(filepath.Join(dir, "server.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	id := ID()
	if _, e = db.Exec(legacySchema, id); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO devices VALUES(?)", digest(ID())); e != nil {
		t.Fatal(e)
	}
	var previous *MigrationPreview
	for i := range 2 {
		// First inspect a live WAL snapshot, then the checkpointed main file.
		if i == 1 {
			if e = db.Close(); e != nil {
				t.Fatal(e)
			}
		}
		before := previewFiles(t, dir)
		p, e := PreviewMigration(dir)
		if e != nil || p == nil || p.Library != id || p.Devices != 1 || p.SchemaVersion != 0 {
			t.Fatal("bad preview", e)
		}
		if previous != nil && previous.Fingerprint == p.Fingerprint {
			t.Fatal("missed WAL change")
		}
		previous = p
		if !reflect.DeepEqual(before, previewFiles(t, dir)) {
			t.Fatal("source directory modified")
		}
	}
	s, e := Start(dir, "127.0.0.1:0", "")
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
	if p, e := PreviewMigration(dir); p != nil || e != nil {
		t.Fatal("upgraded database redetected", e)
	}
}
func TestPreviewRejectsUnknownContent(t *testing.T) {
	d := t.TempDir()
	if e := os.WriteFile(filepath.Join(d, "server.sqlite"), []byte("damaged"), 0600); e != nil {
		t.Fatal(e)
	}
	if p, e := PreviewMigration(d); e == nil || p != nil {
		t.Fatal("corrupt database accepted")
	}
}
