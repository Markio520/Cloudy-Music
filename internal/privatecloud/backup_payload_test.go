//go:build !android

package privatecloud

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestBackupPayloadLegacyGap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := openServerDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(legacySchema, ID()); err != nil {
		t.Fatal(err)
	}
	// count(*) and max(seq) are both two, but a client starting at zero
	// cannot replay the first operation and revision one is missing.
	for _, seq := range []int{0, 2} {
		op := Change{ID: ID(), Kind: "create", List: ID(), Name: "Imported"}
		if err := op.Validate(); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO changes VALUES(?,?,?)", seq, op.ID, raw); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	if _, err := VerifyBackup(path); err == nil {
		t.Fatal("accepted non-replayable sequence")
	}
}

func TestBackupPayloadLargeHistory(t *testing.T) {
	if testing.Short() {
		t.Skip("large synthetic history")
	}
	f := newFaultFixture(t)
	s := faultServer(t, f.dir)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO changes(owner,seq,id,data) VALUES('admin',?,?,?)")
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	const n = 20000
	for i := 3; i <= n; i++ {
		op := Change{ID: ID(), Kind: "add", List: "likes", Song: Song{Source: "demo", Key: ID(), Title: "合成曲目"}}
		raw, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = stmt.Exec(i, op.ID, raw); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	path, err := s.BackupWithRetention(2)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := time.Now()
	info, err := VerifyBackup(path)
	if err != nil || info.Changes != n {
		t.Fatalf("changes=%d err=%v", info.Changes, err)
	}
	t.Logf("rows=%d bytes=%d backup=%v standalone_verify=%v", n, info.SizeBytes, checkpoint.Sub(start), time.Since(checkpoint))
}
