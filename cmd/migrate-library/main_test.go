package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "曲库 #1.sqlite")
	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(schema + `
 INSERT INTO playlists VALUES(-1,'likes'),(-2,'recent'),(5,'playlist');
 CREATE TABLE cloud_state(id INTEGER PRIMARY KEY,data BLOB);
 INSERT INTO cloud_state VALUES(1,'secret');
 INSERT INTO entries VALUES(1,-1,'secret','{"localPath":"D:/music/song.mp3","id":45,"sourceKey":"secret","al":{"picUrl":"https://secret.invalid","name":"record"},"ar":[{"name":"artist"}],"name":"first"}');
 INSERT INTO entries VALUES(2,-2,'secret','{"localPath":"D:/music/song.mp3","id":45}');
 INSERT INTO entries VALUES(3,5,'file','{"localPath":"D:/music/other.mp3","name":"other"}');
 INSERT INTO entries VALUES(4,5,'remote','{"sourceId":"secret","name":"remote"}');
 INSERT INTO entries VALUES(5,5,'unc','{"localPath":"//secret/share/music.mp3"}');`)
	if err != nil {
		t.Fatal(err)
	}
	return src, filepath.Join(root, "空目录")
}

// Preview creates nothing, and install rebuilds only local collection entries and their keys.
func TestMigration(t *testing.T) {
	src, dir := fixture(t)
	before, err := digest(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(src, dir, false, false); err != nil {
		t.Fatal(err)
	}
	if err := absent(dir); err != nil {
		t.Fatal(err)
	}
	if err := run(src, dir, true, false); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "library.sqlite")
	backup := filepath.Join(dir, "library-"+before+".backup.sqlite")
	b, err := os.ReadFile(target)
	if err != nil || bytes.Contains(b, []byte("secret")) || bytes.Contains(b, []byte("cloud_state")) {
		t.Fatal("unsafe output", err)
	}
	db, err := sql.Open("sqlite", target)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM entries WHERE (playlist IN (-1,-2) AND track_key='45/0') OR (playlist=5 AND track_key='file:D:/music/other.mp3')").Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM entries").Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := run(src, dir, true, false); err == nil {
		t.Fatal("overwrite allowed")
	}
	if err := run(src, dir, false, true); err != nil {
		t.Fatal(err)
	}
	if err := absent(target); err != nil {
		t.Fatal(err)
	}
	if saved, err := os.ReadFile(backup); err != nil || !bytes.Equal(saved, b) {
		t.Fatal("backup not preserved", err)
	}
	if after, err := digest(src); err != nil || after != before {
		t.Fatal("input changed", err)
	}
}

// An active journal or any new data blocks rollback without changing the library.
func TestMigrationGuards(t *testing.T) {
	src, dir := fixture(t)
	if err := run(src, dir, true, false); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "library.sqlite")
	if err := os.WriteFile(target+"-wal", []byte("active"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(src, dir, false, true); err == nil {
		t.Fatal("active journal ignored")
	}
	if err := os.Remove(target + "-wal"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", target)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO playlists(name) VALUES('new')")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	before, err := digest(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(src, dir, false, true); err == nil {
		t.Fatal("removed newer data")
	}
	if after, err := digest(target); err != nil || after != before {
		t.Fatal("modified newer data", err)
	}
}

func TestValidTextUTF8AndControlChars(t *testing.T) {
	for _, good := range []string{"我喜欢的音乐", "Album (2026)", "Artist & Friends"} {
		if !validText(good) {
			t.Fatalf("validText rejected %q", good)
		}
	}
	for _, bad := range []string{
		"bad\nline",
		"bad\rtab",
		"bad\ttab",
		"bad\x00nul",
		"bad\u202ebidi",
		string([]byte{0xff, 0xfe}),
		"https://example.invalid",
		`\\server\share`,
		"bearer abc",
	} {
		if validText(bad) {
			t.Fatalf("validText accepted %q", bad)
		}
	}
}
