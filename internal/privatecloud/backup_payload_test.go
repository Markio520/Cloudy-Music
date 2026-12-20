//go:build !android

package privatecloud

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupPayloadRejectLiveAlias(t *testing.T) {
	f := newFaultFixture(t)
	live := filepath.Join(f.dir, "server.sqlite")
	alias := filepath.Join(f.dir, "backup-alias.sqlite")
	if e := os.Link(live, alias); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{live, alias} {
		for _, confirm := range []bool{false, true} {
			if _, e := RestoreServerBackup(f.dir, path, confirm); e == nil {
				t.Error("accepted current database as restore source")
			}
		}
	}
	f.check(t, 2)
}

func alterSnapshot(t *testing.T, path, statement string, args ...any) {
	t.Helper()
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	result, e := db.Exec(statement, args...)
	if e != nil {
		t.Fatal(e)
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		t.Fatal("fixture did not modify one record", n, e)
	}
	var check string
	if e = db.QueryRow("PRAGMA integrity_check").Scan(&check); e != nil || check != "ok" {
		t.Fatal("expected structurally sound SQLite", check, e)
	}
}

func TestBackupPayloadCorruption(t *testing.T) {
	for _, tc := range []struct{ name, sql string }{
		{"malformed-change", `UPDATE changes SET data=x'7B'`},
		{"mismatched-operation-id", `UPDATE changes SET id=lower(hex(randomblob(24)))`},
		{"unknown-owner", `UPDATE changes SET owner='orphan'`},
		{"invalid-order", `INSERT INTO playlist_orders VALUES('admin','likes',1,1,'[{"source":"demo","key":""}]')`},
		{"invalid-extra", `INSERT INTO extras VALUES('admin','queue',1,1,'','{"songs":[],"index":100}')`},
		{"invalid-profile", `INSERT INTO profiles VALUES('admin','{"Version":1,"Preferences":{"Appearance":"invalid"}}')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFaultFixture(t)
			alterSnapshot(t, f.snapshot, tc.sql)
			if _, e := VerifyBackup(f.snapshot); e == nil {
				t.Error("integrity_check=ok but invalid payload passed verification")
			}
			if _, e := RestoreServerBackup(f.dir, f.snapshot, false); e == nil {
				t.Error("invalid payload passed preview")
			}
			if _, e := RestoreServerBackup(f.dir, f.snapshot, true); e == nil {
				t.Error("invalid snapshot replaced the current database")
			}
			f.check(t, 2)
		})
	}
}

func TestBackupPayloadHotRetention(t *testing.T) {
	f := newFaultFixture(t)
	alterSnapshot(t, filepath.Join(f.dir, "server.sqlite"), "UPDATE changes SET data=? WHERE seq=2", []byte("{"))
	s := faultServer(t, f.dir)
	if _, e := s.BackupWithRetention(1); e == nil {
		t.Error("bad hot snapshot published")
	}
	if _, e := os.Stat(f.snapshot); e != nil {
		t.Fatal("last good snapshot lost", e)
	}
}

func TestBackupPayloadLegacy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.sqlite")
	db, e := openServerDB(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec(legacySchema, ID()); e != nil {
		t.Fatal(e)
	}
	op := Change{ID: ID(), Kind: "add", List: "likes", Song: Song{Source: "studio", Key: "1", Title: "old\r\nrecording"}}
	raw, e := json.Marshal(op)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO changes VALUES(1,?,?)", op.ID, raw); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if _, e = VerifyBackup(path); e != nil {
		t.Fatal("legacy replayable metadata rejected", e)
	}
	alterSnapshot(t, path, "UPDATE changes SET data=?", []byte(strings.Repeat("{", 16)))
	if _, e = VerifyBackup(path); e == nil {
		t.Fatal("malformed old operation accepted")
	}
}
