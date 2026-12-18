package app

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func cover2bPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// 分号、损坏的百分号转义、重复参数和敏感字段都必须按临时封面处理；
// 普通的公开尺寸参数和本地封面路径保持原样。
func TestCoverQueryConservativeParseRound2B(t *testing.T) {
	temporary := []string{
		"https://example.invalid/file?signature=FAKE_QUERY_SIG;v=1",
		"https://example.invalid/file?w=%zz&signature=FAKE_QUERY_SIG",
		"https://example.invalid/file?w=300&%zz=1",
		"https://example.invalid/file?a=%E4%ZZ",
		"https://example.invalid/file?w=300&w=FAKE_QUERY_SIG",
		"https://example.invalid/file?signature=FAKE&signature=SECOND",
		"https://example.invalid/file?token=FAKE_TOKEN",
		"https://example.invalid/file?expires=123&e=AA",
		"https://example.invalid/file?x-oss-signature=FAKE",
		"https://example.invalid/file?x-oss-expires=123",
		"https://example.invalid/file?x-oss-credential=FAKE",
		"https://example.invalid/file?access_key=FAKE",
		"https://example.invalid/file?w=" + strings.Repeat("9", 65),
		"https://user:pass@example.invalid/x.jpg",
		"//cdn.example/cover.jpg?signature=FAKE",
		"http://[::1",
		"https://example.invalid/a\nb?signature=FAKE",
	}
	for _, raw := range temporary {
		if !temporaryCoverURL(raw) {
			t.Errorf("temporaryCoverURL(%q) = false, want true", raw)
		}
	}
	public := []string{
		"https://cdn.example/cover.jpg",
		"https://cdn.example/cover.jpg?w=300&h=300",
		"https://cdn.example/cover.jpg?width=600&height=600&quality=90&q=80",
		"https://cdn.example/cover.jpg?format=jpg&fm=webp&param=300y300",
		"https://cdn.example/cover.jpg?x-oss-process=image/resize,w_200",
		"https://cdn.example/cover.jpg?w=300&w=300",
		"C:/Users/me/cover.png",
		"D:/Music/cover.jpg",
		model.EncodeCoverRef(model.CoverRef{SourceID: "demo", SourceKey: "k"}),
	}
	for _, raw := range public {
		if temporaryCoverURL(raw) {
			t.Errorf("temporaryCoverURL(%q) = true, want false", raw)
		}
	}
	tr := model.Track{Name: "t", SourceID: "demo", SourceKey: "k",
		Album: model.Album{PicURL: "https://example.invalid/file?signature=FAKE_QUERY_SIG;v=1"}}
	p := persistentTrack(tr)
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("FAKE_QUERY_SIG")) {
		t.Fatal("broken query signature persisted")
	}
	if ref, ok := model.DecodeCoverRef(p.Album.PicURL); !ok || ref.SourceID != "demo" || ref.SourceKey != "k" {
		t.Fatalf("broken query cover did not become a reference: %q", p.Album.PicURL)
	}
	noSource := tr
	noSource.SourceID, noSource.SourceKey = "", ""
	if got := persistentTrack(noSource).Album.PicURL; got != "" {
		t.Fatalf("no-source temporary cover was not cleared: %q", got)
	}
}

// 旧格式的 cloudy-cover: 引用（只有 sourceId/key）仍能解码并原样保留。
func TestLegacyCoverRefStillReadsRound2B(t *testing.T) {
	raw := model.CoverRefPrefix + base64.RawURLEncoding.EncodeToString([]byte(`{"sourceId":"demo","key":"k"}`))
	ref, ok := model.DecodeCoverRef(raw)
	if !ok || ref.SourceID != "demo" || ref.SourceKey != "k" {
		t.Fatalf("old cover ref stopped decoding: %+v %v", ref, ok)
	}
	if temporaryCoverURL(raw) {
		t.Fatal("a cover reference was classified as a temporary URL")
	}
	tr := model.Track{SourceID: "demo", SourceKey: "k", Album: model.Album{PicURL: raw}}
	if got := persistentTrack(tr).Album.PicURL; got != raw {
		t.Fatalf("old cover ref was changed: %q", got)
	}
}

func cover2bSignedTrack(t *testing.T, sourceID, sourceKey string) []byte {
	t.Helper()
	tr := model.Track{ID: 123, Name: "旧封面歌", SourceID: sourceID, SourceKey: sourceKey,
		Artists: []model.Artist{{Name: "歌手"}}, Duration: 123456, CustomLyrics: "[00:01]line"}
	tr.Album = model.Album{ID: 7, Name: "专辑", PicURL: "https://example.invalid/pic?signature=FAKE_LEGACY_SIG"}
	raw, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	top["futureField"] = json.RawMessage(`{"keep":"yes","n":7}`)
	top["playbackState"] = json.RawMessage(`{"position":123,"played":true}`)
	var al map[string]json.RawMessage
	if err := json.Unmarshal(top["al"], &al); err != nil {
		t.Fatal(err)
	}
	al["albumFuture"] = json.RawMessage(`"keep"`)
	alb, err := json.Marshal(al)
	if err != nil {
		t.Fatal(err)
	}
	top["al"] = alb
	out, err := json.Marshal(top)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func cover2bSetVersion(t *testing.T, db *sql.DB, version int) {
	t.Helper()
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		t.Fatal(err)
	}
}

func cover2bVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// 旧库从 user_version 0 升到 3：同一事务里既要改 track_key，也要清掉旧
// entries.track 的临时封面签名，并保留未知 JSON 字段、顺序和身份。
func TestLegacyCoverMigrationFromV0Round2B(t *testing.T) {
	db, path := round2DB(t)
	raw := cover2bSignedTrack(t, "demo", "1")
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(5,?,'123/0',?)", likedCollection, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO cloud_state VALUES(1,?)", []byte("cloud-state-keep")); err != nil {
		t.Fatal(err)
	}
	backup, err := migrateLibrary(db, path)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("migration created no rollback backup")
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("rollback backup missing: %v", err)
	}
	if v := cover2bVersion(t, db); v != librarySchemaVersion {
		t.Fatalf("user_version=%d want %d", v, librarySchemaVersion)
	}
	var key string
	var got []byte
	if err := db.QueryRow("SELECT track_key, track FROM entries WHERE seq=5").Scan(&key, &got); err != nil {
		t.Fatal(err)
	}
	if key == "123/0" || !strings.HasPrefix(key, "src:") {
		t.Fatalf("track_key not migrated: %q", key)
	}
	if bytes.Contains(got, []byte("FAKE_LEGACY_SIG")) {
		t.Fatal("active row still stores the legacy cover signature")
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(got, &top); err != nil {
		t.Fatal(err)
	}
	if string(top["futureField"]) != `{"keep":"yes","n":7}` || string(top["playbackState"]) != `{"position":123,"played":true}` {
		t.Fatalf("unknown fields lost: %s %s", top["futureField"], top["playbackState"])
	}
	var al map[string]json.RawMessage
	if err := json.Unmarshal(top["al"], &al); err != nil {
		t.Fatal(err)
	}
	if string(al["albumFuture"]) != `"keep"` {
		t.Fatalf("album unknown field lost: %s", al["albumFuture"])
	}
	var stored model.Track
	if err := json.Unmarshal(got, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.CustomLyrics != "[00:01]line" {
		t.Fatalf("lyrics lost: %q", stored.CustomLyrics)
	}
	if ref, ok := model.DecodeCoverRef(stored.Album.PicURL); !ok || ref.SourceID != "demo" || ref.SourceKey != "1" || ref.Title != "旧封面歌" || ref.Artist != "歌手" {
		t.Fatalf("legacy cover not turned into a reference: %+v %v %q", ref, ok, stored.Album.PicURL)
	}
	var cloudData []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&cloudData); err != nil || string(cloudData) != "cloud-state-keep" {
		t.Fatalf("cloud_state lost: %q %v", cloudData, err)
	}
	migrated := string(got)
	if again, err := migrateLibrary(db, path); err != nil || again != "" {
		t.Fatalf("migration not idempotent: %q %v", again, err)
	}
	if err := db.QueryRow("SELECT track FROM entries WHERE seq=5").Scan(&got); err != nil || string(got) != migrated {
		t.Fatal("second startup changed the row again")
	}
	// 没有来源身份的旧行只清空 PicURL。
	db2, path2 := round2DB(t)
	raw2 := cover2bSignedTrack(t, "", "")
	if _, err := db2.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'1/0',?)", likedCollection, raw2); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateLibrary(db2, path2); err != nil {
		t.Fatal(err)
	}
	var after []byte
	if err := db2.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(after, []byte("FAKE_LEGACY_SIG")) {
		t.Fatal("no-source legacy cover signature survived")
	}
	var stored2 model.Track
	if err := json.Unmarshal(after, &stored2); err != nil {
		t.Fatal(err)
	}
	if stored2.Album.PicURL != "" {
		t.Fatalf("no-source cover not cleared: %q", stored2.Album.PicURL)
	}
}

// 已经是 user_version 2 的库也要走到并清掉签名。
func TestLegacyCoverMigrationFromV2Round2B(t *testing.T) {
	db, path := round2DB(t)
	cover2bSetVersion(t, db, 2)
	raw := cover2bSignedTrack(t, "demo", "1")
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(3,?,'src:4:demo:1',?)", likedCollection, raw); err != nil {
		t.Fatal(err)
	}
	backup, err := migrateLibrary(db, path)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("v2 migration created no rollback backup")
	}
	if v := cover2bVersion(t, db); v != librarySchemaVersion {
		t.Fatalf("user_version=%d", v)
	}
	var got []byte
	if err := db.QueryRow("SELECT track FROM entries WHERE seq=3").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte("FAKE_LEGACY_SIG")) {
		t.Fatal("v2 active row still stores the signature")
	}
	var stored model.Track
	if err := json.Unmarshal(got, &stored); err != nil {
		t.Fatal(err)
	}
	if _, ok := model.DecodeCoverRef(stored.Album.PicURL); !ok {
		t.Fatalf("v2 cover not a reference: %q", stored.Album.PicURL)
	}
	// 迁移前的回滚副本仍保留原值，属于可恢复的私有副本。
	b, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("FAKE_LEGACY_SIG")) {
		t.Fatal("rollback backup should preserve pre-migration data")
	}
}

// 空库直接置版本、不产生备份；未知版本（1 或未来版）报错且不改库。
func TestLegacyCoverMigrationEmptyAndUnknownRound2B(t *testing.T) {
	db, path := round2DB(t)
	backup, err := migrateLibrary(db, path)
	if err != nil || backup != "" {
		t.Fatalf("empty migration: backup=%q err=%v", backup, err)
	}
	if v := cover2bVersion(t, db); v != librarySchemaVersion {
		t.Fatalf("empty user_version=%d", v)
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.Contains(f.Name(), "pre-v3-backup") {
			t.Fatalf("empty library produced a backup: %s", f.Name())
		}
	}
	for _, version := range []int{1, 5} { // 4 是当前版本，不再是未知版本
		db2, path2 := round2DB(t)
		cover2bSetVersion(t, db2, version)
		raw := cover2bSignedTrack(t, "demo", "1")
		if _, err := db2.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'x',?)", likedCollection, raw); err != nil {
			t.Fatal(err)
		}
		if _, err := migrateLibrary(db2, path2); err == nil || !strings.Contains(err.Error(), "不支持的本地音乐库版本") {
			t.Fatalf("version %d: %v", version, err)
		}
		if got := cover2bVersion(t, db2); got != version {
			t.Fatalf("version %d changed to %d", version, got)
		}
		var after []byte
		if err := db2.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(after, raw) {
			t.Fatalf("version %d changed track bytes", version)
		}
	}
}

// 迁移事务中途注入失败要整体回滚；回滚副本复制到独立临时目录后要能重新迁移成功。
func TestLegacyCoverMigrationFailureRollbackRound2B(t *testing.T) {
	db, path := round2DB(t)
	cover2bSetVersion(t, db, 2)
	first := cover2bSignedTrack(t, "demo", "1")
	second := cover2bSignedTrack(t, "demo", "2")
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:1',?)", likedCollection, first); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(2,?,'src:4:demo:2',?)", likedCollection, second); err != nil {
		t.Fatal(err)
	}
	calls := 0
	libraryMigrationHook = func() error {
		calls++
		return errors.New("injected cover migration failure")
	}
	defer func() { libraryMigrationHook = nil }()
	backup, err := migrateLibrary(db, path)
	if err == nil {
		t.Fatal("injected failure did not fail the migration")
	}
	if calls != 1 {
		t.Fatalf("injection hook calls=%d want 1", calls)
	}
	if v := cover2bVersion(t, db); v != 2 {
		t.Fatalf("user_version after rollback=%d", v)
	}
	var after1, after2 []byte
	if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&after1); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT track FROM entries WHERE seq=2").Scan(&after2); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after1, first) || !bytes.Equal(after2, second) {
		t.Fatal("entries.track changed after rolled-back transaction")
	}
	if backup == "" {
		t.Fatal("failed migration returned no pre-migration backup")
	}
	libraryMigrationHook = nil
	// 把回滚副本复制到独立临时目录，从副本重新迁移应当成功。
	data, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	restoreDir := t.TempDir()
	restorePath := filepath.Join(restoreDir, "library.sqlite")
	if err := os.WriteFile(restorePath, data, 0600); err != nil {
		t.Fatal(err)
	}
	restored, err := sql.Open("sqlite", restorePath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	restored.SetMaxOpenConns(1)
	if v := cover2bVersion(t, restored); v != 2 {
		t.Fatalf("restored backup version=%d", v)
	}
	if _, err := migrateLibrary(restored, restorePath); err != nil {
		t.Fatalf("re-migrate from backup: %v", err)
	}
	if v := cover2bVersion(t, restored); v != librarySchemaVersion {
		t.Fatalf("restored migration user_version=%d", v)
	}
	if err := restored.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&after1); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(after1, []byte("FAKE_LEGACY_SIG")) {
		t.Fatal("restored migration did not clear the signature")
	}
}

// 备份失败时不得进入迁移事务：user_version 和 entries.track 都不变，钩子不被调用。
func TestLegacyCoverMigrationBackupFailureRound2B(t *testing.T) {
	db, path := round2DB(t)
	cover2bSetVersion(t, db, 2)
	raw := cover2bSignedTrack(t, "demo", "1")
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:1',?)", likedCollection, raw); err != nil {
		t.Fatal(err)
	}
	oldBackup := libraryMigrationBackup
	libraryMigrationBackup = func(*sql.DB, string) error { return errors.New("disk full") }
	defer func() { libraryMigrationBackup = oldBackup }()
	hookCalls := 0
	libraryMigrationHook = func() error { hookCalls++; return nil }
	defer func() { libraryMigrationHook = nil }()
	if _, err := migrateLibrary(db, path); err == nil || !strings.Contains(err.Error(), "备份本地音乐库失败") {
		t.Fatalf("backup failure: %v", err)
	}
	if hookCalls != 0 {
		t.Fatalf("transaction entered after backup failure: hook calls=%d", hookCalls)
	}
	if v := cover2bVersion(t, db); v != 2 {
		t.Fatalf("user_version changed after backup failure: %d", v)
	}
	var after []byte
	if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, raw) {
		t.Fatal("track changed after backup failure")
	}
}

type cover2bServer struct {
	cfg    customsource.SourceConfig
	calls  *atomic.Int32
	key    int
	art    bool
	images []byte
}

func cover2bMakeSource(t *testing.T, name string, key int, art bool, images []byte) cover2bServer {
	t.Helper()
	calls := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/art" {
			calls.Add(1)
			w.Write(images)
			return
		}
		calls.Add(1)
		item := map[string]any{"id": key, "title": "shared song", "artists": []string{"singer"}, "durationMs": 50000}
		if art {
			item["coverUrl"] = "http://" + r.Host + "/art?signature=FAKE_BORROW_SIG"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"tracks": []any{item}})
	}))
	t.Cleanup(srv.Close)
	return cover2bServer{cfg: customsource.SourceConfig{Name: name, Type: "http", Endpoint: srv.URL + "/resolve", Enabled: true}, calls: calls, key: key, art: art, images: images}
}

func cover2bManager(t *testing.T, servers ...cover2bServer) *customsource.Manager {
	t.Helper()
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	for _, s := range servers {
		cfg.Sources = append(cfg.Sources, s.cfg)
	}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m == nil {
		t.Fatal("no manager")
	}
	return m
}

// 音频主源 A 无图、封面来自 B（曲目键也不同）：持久化要保留 B 的键，
// 重启后再用封面引用重新解析并真的取到图片。
func TestBorrowedCoverRound2B(t *testing.T) {
	images := cover2bPNG(t)
	a := cover2bMakeSource(t, "A", 10, false, images)
	b := cover2bMakeSource(t, "B", 77, true, images)
	m := cover2bManager(t, a, b)
	app := newTestApp()
	app.pl.CustomSources.Store(m)
	hits, err := m.Search(t.Context(), "shared song")
	if err != nil || len(hits) != 1 || len(hits[0].Candidates) != 2 || hits[0].CoverURL == "" {
		t.Fatalf("setup: %v %+v", err, hits)
	}
	if hits[0].CoverSourceID == "" || hits[0].CoverKey != "77" {
		t.Fatalf("merge did not record the cover source: %+v", hits[0])
	}
	live := catalogSongs(hits)[0]
	if live.Album.CoverSourceID == "" || live.Album.CoverKey != "77" {
		t.Fatalf("conversion lost the cover source: %+v", live.Album)
	}
	if _, err := app.fetchIndependentCover(live.Album.PicURL, 2000); err != nil {
		t.Fatalf("cover before persistence: %v", err)
	}
	saved := persistentTrack(live)
	ref, ok := model.DecodeCoverRef(saved.Album.PicURL)
	if !ok || ref.SourceKey != "77" || ref.SourceID != live.Album.CoverSourceID {
		t.Fatalf("persisted ref lost the cover source: %+v %v %q", ref, ok, saved.Album.PicURL)
	}
	// 模拟重启：新 Manager、新 app，仅凭保存的引用重新解析。
	beforeA, beforeB := a.calls.Load(), b.calls.Load()
	m2 := cover2bManager(t, a, b)
	app2 := newTestApp()
	app2.pl.CustomSources.Store(m2)
	got, err := app2.fetchIndependentCover(saved.Album.PicURL, 2000)
	if err != nil {
		t.Fatalf("cover after restart: %v", err)
	}
	if !bytes.Equal(got, images) {
		t.Fatal("wrong cover bytes after restart")
	}
	if a.calls.Load() != beforeA {
		t.Fatal("cover refresh searched the audio source")
	}
	if b.calls.Load() <= beforeB {
		t.Fatal("cover source was not searched again")
	}
}

// 源停用后只能报封面不可用，不能向其他启用来源广播搜索。
func TestBorrowedCoverDisabledSourceRound2B(t *testing.T) {
	images := cover2bPNG(t)
	a := cover2bMakeSource(t, "A", 10, false, images)
	b := cover2bMakeSource(t, "B", 77, true, images)
	m := cover2bManager(t, a, b)
	app := newTestApp()
	app.pl.CustomSources.Store(m)
	hits, err := m.Search(t.Context(), "shared song")
	if err != nil {
		t.Fatal(err)
	}
	saved := persistentTrack(catalogSongs(hits)[0])
	// 停用 B 后重建 Manager：新配置里只留 A。
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{a.cfg}
	m2, err := customsource.New(cfg, nil)
	if err != nil || m2 == nil {
		t.Fatal(err)
	}
	app2 := newTestApp()
	app2.pl.CustomSources.Store(m2)
	beforeA := a.calls.Load()
	if _, err := app2.fetchIndependentCover(saved.Album.PicURL, 2000); err == nil || !strings.Contains(err.Error(), "封面不可用") {
		t.Fatalf("disabled source error: %v", err)
	}
	if a.calls.Load() != beforeA {
		t.Fatal("other source was searched after the cover source was disabled")
	}
}

// 旧签名 URL 过期后，持久的封面引用能重新搜到新签名并成功取图。
func TestBorrowedCoverExpiredRefreshRound2B(t *testing.T) {
	images := cover2bPNG(t)
	var searches atomic.Int32
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/art" {
			if r.URL.Query().Get("signature") != fmt.Sprintf("TOKEN-%d", searches.Load()) {
				http.Error(w, "expired", http.StatusForbidden)
				return
			}
			w.Write(images)
			return
		}
		n := searches.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"tracks": []any{map[string]any{
			"id": 77, "title": "shared song", "artists": []string{"singer"}, "durationMs": 50000,
			"coverUrl": fmt.Sprintf("http://%s/art?signature=TOKEN-%d", r.Host, n),
		}}})
	}))
	defer srvB.Close()
	srcB := customsource.SourceConfig{Name: "B", Type: "http", Endpoint: srvB.URL + "/resolve", Enabled: true}
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{srcB}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	app := newTestApp()
	app.pl.CustomSources.Store(m)
	hits, err := m.Search(t.Context(), "shared song")
	if err != nil || len(hits) != 1 {
		t.Fatal(err, hits)
	}
	live := catalogSongs(hits)[0]
	if _, err := app.fetchIndependentCover(live.Album.PicURL, 2000); err != nil {
		t.Fatalf("fresh signed url: %v", err)
	}
	saved := persistentTrack(live)
	// 让旧 TOKEN-1 过期（把计数推到 100）；引用刷新会拿到新的 TOKEN-101。
	searches.Store(100)
	if _, err := app.fetchIndependentCover(live.Album.PicURL, 2000); err == nil {
		t.Fatal("expired signed url unexpectedly worked")
	}
	if _, err := app.fetchIndependentCover(saved.Album.PicURL, 2000); err != nil {
		t.Fatalf("expired cover reference refresh: %v", err)
	}
}
