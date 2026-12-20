package app

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Two disconnected libraries merge likes and playlists without sending paths,
// losing offline additions, duplicating retries, or reviving a deleted list.
func TestPrivateLibrarySync(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	check(err)
	defer srv.Close()
	type pc struct {
		db  *sql.DB
		d   cloud.Device
		dir string
	}
	pair := func() pc {
		invite, err := srv.Invite()
		check(err)
		d, err := cloud.Pair(t.Context(), invite)
		check(err)
		if _, err = cloud.Pair(t.Context(), invite); err == nil {
			t.Fatal("replayed pairing")
		}
		dir := t.TempDir()
		db, err := sql.Open("sqlite", filepath.Join(dir, "library.sqlite"))
		check(err)
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { db.Close() })
		_, err = db.Exec(librarySchema)
		check(err)
		return pc{db, d, dir}
	}
	a, b := pair(), pair()
	edit := func(p pc, kind string, id int64, name string, songs ...model.Track) {
		_, err := transactLibrary(p.db, libraryCommand{kind: kind, id: id, name: name, tracks: songs})
		check(err)
	}
	syncPC := func(p pc) map[int64]model.Playlist {
		lists, err := syncLibrary(p.db, p.d)
		check(err)
		out := map[int64]model.Playlist{}
		for _, l := range lists {
			out[l.ID] = l
		}
		return out
	}
	x := model.Track{LocalPath: "C:/private-for-test/demo.wav", Name: "test"}
	y := model.Track{SourceID: "source", SourceKey: "1", ID: 1, Name: "remote", Album: model.Album{PicURL: "https://private-for-test.example/cover"}}
	edit(a, "like", -1, "", x)
	edit(a, "create", 0, "list", x)
	syncPC(a)
	if got := syncPC(b); len(got[-1].Tracks) != 1 || got[1].Tracks[0].LocalPath != "" {
		t.Fatal("bad first merge")
	}
	edit(a, "add", 1, "", y)
	edit(b, "add", 1, "", model.Track{LocalPath: "b.wav", Name: "other"})
	edit(b, "rename", 1, "new")
	edit(b, "like", -1, "", syncPC(b)[-1].Tracks[0])
	syncPC(a)
	syncPC(b)
	for _, p := range []pc{a, b} {
		got := syncPC(p)
		if len(got[-1].Tracks) != 0 || got[1].Name != "new" || len(got[1].Tracks) != 3 {
			t.Fatalf("conflict result: %+v", got)
		}
	}
	edit(a, "delete", 1, "")
	edit(b, "rename", 1, "late")
	syncPC(a)
	if got := syncPC(b); got[1].ID != 0 {
		t.Fatal("resurrected deleted list")
	}
	backup, err := srv.Backup()
	check(err)
	raw, err := os.ReadFile(backup)
	check(err)
	if strings.Contains(string(raw), "private-for-test") {
		t.Fatal("uploaded private path or cover")
	}
	local, err := backupLibrary(a.dir)
	check(err)
	db, err := sql.Open("sqlite", local)
	check(err)
	defer db.Close()
	var n int
	check(db.QueryRow("SELECT count(*) FROM playlists").Scan(&n))
	if n != 2 {
		t.Fatal(n)
	}
	devices, err := srv.Devices()
	check(err)
	if len(devices) != 2 {
		t.Fatal(devices)
	}
	check(srv.Revoke(devices[0]))
	if _, err = syncLibrary(a.db, a.d); err == nil {
		t.Fatal("device not revoked")
	}
	syncPC(b)
}

// Choosing a connection method alone must not create a listener or contact another device.
func TestCloudModeSelection(t *testing.T) {
	a, tt, _ := sourceTester(t, "", 1050, 780)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("设置分类：私人云与同步")
	for _, choice := range []struct {
		label string
		mode  int
	}{{"账号登录", accountLogin}, {"配对码", devicePairing}} {
		click(choice.label)
		if s := a.privateCloud; s.account.mode != choice.mode || s.server != nil || s.busy || s.device.Token != "" {
			t.Fatalf("unexpected cloud account mode %d", s.account.mode)
		}
	}
	if tt.HasText("旧版内置服务") || tt.HasText("创建服务器") {
		t.Fatal("legacy built-in server entry must be removed")
	}
}
