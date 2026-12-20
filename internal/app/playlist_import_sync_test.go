package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type playlistImportSyncFixture struct {
	a, b       *sql.DB
	pa, pb     string
	devA, devB cloud.Device
	entries    []playlistimport.Entry
	playlistID int64
}

func newPlaylistImportSyncFixture(t *testing.T, op string) playlistImportSyncFixture {
	t.Helper()
	a, pa := round2DB(t)
	b, pb := round2DB(t)
	if _, err := migrateLibrary(a, pa); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateLibrary(b, pb); err != nil {
		t.Fatal(err)
	}
	srv, da := round2Cloud(t)
	devB := round2bPair(t, srv)
	str := "title,artist,album,duration\nMoon,Lee,Album,180000\nSun,Lee,Album,210000\n"
	if op == "repeat" {
		str += "Moon,Lee,Album,180000\n"
	}
	p, err := playlistimport.Parse(str)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := a.Begin()
	if err != nil {
		t.Fatal(err)
	}
	cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv", Entries: p.Entries}
	if _, err := transactPlaylistImport(tx, cmd); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return playlistImportSyncFixture{a: a, b: b, pa: pa, pb: pb, devA: da, devB: devB,
		entries: p.Entries, playlistID: cmd.Playlist}
}

func playlistImportSyncCount(t *testing.T, db *sql.DB, playlist int64) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM playlist_import_entries WHERE playlist=?", playlist).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func playlistImportSyncTrackNames(tracks []model.Track) []string {
	out := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		out = append(out, tr.Name)
	}
	return out
}

func playlistImportSyncWantNames(entries []playlistimport.Entry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Title)
	}
	return out
}

func playlistImportSyncByName(lists []model.Playlist, name string) *model.Playlist {
	for i := range lists {
		if lists[i].Name == name {
			return &lists[i]
		}
	}
	return nil
}

// 复刻审计场景：single / repeat 同步后对端 tracks 数与 playlist_import_entries
// 行数都等于条目数（含重复），顺序一致，未装源时是 unmatched 占位。
func TestPlaylistImportSyncPeerMatchesAllEntries(t *testing.T) {
	for _, op := range []string{"single", "repeat"} {
		t.Run(op, func(t *testing.T) {
			f := newPlaylistImportSyncFixture(t, op)
			repairSync(t, f.a, f.devA)
			peer := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
			if peer == nil {
				t.Fatal("missing playlist")
			}
			rows := playlistImportSyncCount(t, f.b, peer.ID)
			t.Logf("local=%d peer=%d peerImportRows=%d", len(f.entries), len(peer.Tracks), rows)
			if len(peer.Tracks) != len(f.entries) || rows != len(f.entries) {
				t.Fatalf("peer cannot rematch all imported entries: local=%d peer=%d rows=%d",
					len(f.entries), len(peer.Tracks), rows)
			}
			if got, want := playlistImportSyncTrackNames(peer.Tracks), playlistImportSyncWantNames(f.entries); strings.Join(got, "\x00") != strings.Join(want, "\x00") {
				t.Fatalf("peer order = %v, want %v", got, want)
			}
			for _, tr := range peer.Tracks {
				if tr.SourceID != playlistImportSourceID {
					t.Fatalf("unmatched placeholder source = %q, want %q", tr.SourceID, playlistImportSourceID)
				}
				if tr.Playable() {
					t.Fatal("placeholder must not be a playable source")
				}
			}
			var status string
			if err := f.b.QueryRow("SELECT status FROM playlist_import_entries WHERE playlist=? AND pos=1", peer.ID).Scan(&status); err != nil {
				t.Fatal(err)
			}
			if status != playlistImportUnmatched {
				t.Fatalf("peer status = %q, want unmatched", status)
			}
			var missing int
			if err := f.b.QueryRow("SELECT count(*) FROM playlist_import_entries e LEFT JOIN entries s "+
				"ON s.seq=e.entry_seq AND s.playlist=e.playlist WHERE e.playlist=? AND s.seq IS NULL", peer.ID).Scan(&missing); err != nil {
				t.Fatal(err)
			}
			if missing != 0 {
				t.Fatalf("%d playlist_import_entries rows do not point at an entry", missing)
			}
			if op == "repeat" {
				if peer.Tracks[0].Name != "Moon" || peer.Tracks[1].Name != "Sun" || peer.Tracks[2].Name != "Moon" {
					t.Fatalf("repeat order lost: %v", playlistImportSyncTrackNames(peer.Tracks))
				}
			}
		})
	}
}

// 连续同步幂等；本地锁定与人工改选不被后续同步清掉。
func TestPlaylistImportSyncIdempotentAndPreservesLocalEdits(t *testing.T) {
	f := newPlaylistImportSyncFixture(t, "repeat")
	repairSync(t, f.a, f.devA)
	peer := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
	if peer == nil {
		t.Fatal("missing playlist")
	}
	before := playlistImportSyncCount(t, f.b, peer.ID)
	repairSync(t, f.a, f.devA)
	again := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
	if again == nil || len(again.Tracks) != len(f.entries) || playlistImportSyncCount(t, f.b, again.ID) != before {
		t.Fatalf("second sync changed rows: tracks=%d rows=%d", len(again.Tracks), playlistImportSyncCount(t, f.b, again.ID))
	}

	// 在 b 上人工改选第 1 条并锁定，然后两端再同步。
	tx, err := f.b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = transactPlaylistImport(tx, &playlistImportCommand{Op: "match", Playlist: peer.ID, Matches: []playlistImportMatchUpdate{{
		Pos: 1, Status: playlistImportMatched, Playable: true,
		Candidates: []playlistImportCandidate{{SourceID: "demo", SourceKey: "55", Title: "Moon",
			Artists: []string{"Lee"}, Album: "Album", DurationMS: 180000, Playable: true, Score: 900}},
		ChosenSourceID: "demo", ChosenSourceKey: "55",
	}}})
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, err = f.b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transactPlaylistImport(tx, &playlistImportCommand{Op: "lock", Playlist: peer.ID, Pos: 1, Locked: true}); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	repairSync(t, f.b, f.devB)
	repairSync(t, f.a, f.devA)
	repairSync(t, f.b, f.devB)

	var locked int
	var status, chosen string
	if err := f.b.QueryRow("SELECT locked,status,chosen_source_key FROM playlist_import_entries WHERE playlist=? AND pos=1", peer.ID).
		Scan(&locked, &status, &chosen); err != nil {
		t.Fatal(err)
	}
	if locked != 1 || status != playlistImportMatched || chosen != "55" {
		t.Fatalf("local edits after sync: locked=%d status=%q chosen=%q", locked, status, chosen)
	}
	if playlistImportSyncCount(t, f.b, peer.ID) != before || playlistImportSyncCount(t, f.a, f.playlistID) != before {
		t.Fatal("row count changed after edit sync")
	}
}

// 双端重启（重新打开同一 SQLite 路径的 app）后仍可管理，对端装包后 rematch 命中。
func TestPlaylistImportSyncRestartManageAndRematch(t *testing.T) {
	f := newPlaylistImportSyncFixture(t, "repeat")
	repairSync(t, f.a, f.devA)
	peer := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
	if peer == nil {
		t.Fatal("missing playlist")
	}
	bid := peer.ID

	a2, nextA := openTestLibrary(t, f.pa)
	nextA()
	b2, nextB := openTestLibrary(t, f.pb)
	nextB()
	_ = a2

	var gotB int64
	for _, pl := range b2.localPlaylists() {
		if pl.Name == "Imported" {
			gotB = pl.ID
		}
	}
	if gotB == 0 {
		t.Fatal("reopened app lost the imported playlist")
	}
	b2.openPlaylistImportManage(gotB)
	nextB()
	if len(b2.playlistImport.rows) != len(f.entries) {
		t.Fatalf("restart rows = %d, want %d", len(b2.playlistImport.rows), len(f.entries))
	}
	for _, r := range b2.playlistImport.rows {
		if r.Status != playlistImportUnmatched {
			t.Fatalf("restart row not unmatched: %+v", r)
		}
	}
	b2.playlistImport.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	b2.playlistImportRematch()
	nextB()
	if b2.playlistImport.rows[0].Status != playlistImportMatched || b2.playlistImport.rows[0].ChosenSourceKey != "55" {
		t.Fatalf("rematch after restart: %+v", b2.playlistImport.rows[0])
	}
	if pl := b2.localPlaylist(gotB); pl == nil || pl.Tracks[0].SourceID != "demo" || pl.Tracks[0].SourceKey != "55" {
		t.Fatalf("rematch did not update the actual track: %+v", pl)
	}

	// a 端也能在重启后管理同一导入歌单。
	var gotA int64
	for _, pl := range a2.localPlaylists() {
		if pl.Name == "Imported" {
			gotA = pl.ID
		}
	}
	if gotA == 0 {
		t.Fatal("reopened app lost the local imported playlist")
	}
	a2.openPlaylistImportManage(gotA)
	nextA()
	if len(a2.playlistImport.rows) != len(f.entries) {
		t.Fatalf("restart local rows = %d, want %d", len(a2.playlistImport.rows), len(f.entries))
	}
	_ = bid
}

// 老服务端 / 不支持 extras 的服务端：extras 返回 400 或 404 时 syncLibrary 仍成功，
// 歌单本身已经同步。
func TestPlaylistImportSyncExtrasRejectedDoesNotFailSync(t *testing.T) {
	for _, proxyCode := range []int{http.StatusBadRequest, http.StatusNotFound} {
		t.Run(http.StatusText(proxyCode), func(t *testing.T) {
			a, pa := round2DB(t)
			if _, err := migrateLibrary(a, pa); err != nil {
				t.Fatal(err)
			}
			srv, _ := round2Cloud(t)
			inv, err := srv.Invite()
			if err != nil {
				t.Fatal(err)
			}
			_, code, _ := strings.Cut(inv, "#")
			target, err := url.Parse(srv.Base)
			if err != nil {
				t.Fatal(err)
			}
			proxy := httputil.NewSingleHostReverseProxy(target)
			var extrasHits atomic.Int32
			front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/v1/extras") {
					extrasHits.Add(1)
					w.WriteHeader(proxyCode)
					return
				}
				proxy.ServeHTTP(w, r)
			}))
			t.Cleanup(front.Close)
			dev, err := cloud.Pair(context.Background(), front.URL+"#"+code)
			if err != nil {
				t.Fatal(err)
			}
			p, err := playlistimport.Parse("title,artist,album,duration\nMoon,Lee,Album,180000\nSun,Lee,Album,210000\n")
			if err != nil {
				t.Fatal(err)
			}
			tx, err := a.Begin()
			if err != nil {
				t.Fatal(err)
			}
			cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv", Entries: p.Entries}
			if _, err := transactPlaylistImport(tx, cmd); err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			lists, err := syncLibrary(a, dev)
			if err != nil {
				t.Fatalf("syncLibrary must succeed when extras are unsupported: %v", err)
			}
			pl := playlistImportSyncByName(lists, "Imported")
			if pl == nil || len(pl.Tracks) != len(p.Entries) {
				t.Fatalf("playlist did not sync: %+v", pl)
			}
			if extrasHits.Load() == 0 {
				t.Fatal("extras endpoint was never attempted")
			}
			if n := playlistImportSyncNotice(a); !strings.Contains(n, "旧版服务端") {
				t.Fatalf("old-server notice = %q", n)
			}
		})
	}
}

// 没有导入数据时不会发出 playlist_import 清单：既有其它 extras 测试行为不变。
func TestPlaylistImportSyncNoImportDoesNotSendManifest(t *testing.T) {
	db, path := round2DB(t)
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	srv, dev := round2Cloud(t)
	_ = srv
	round2Like(t, db, round2bTrack("plain"))
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	out, ok, err := dev.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil || !ok {
		t.Fatalf("extras check: %v %v", ok, err)
	}
	for _, it := range out.Items {
		if it.Kind == playlistImportExtraKind {
			t.Fatal("sent playlist_import manifest with no import data")
		}
	}
}

// 确认应用远端清单后 DB 里的 playlist_import 元数据与条目原始身份保持一致。
func TestPlaylistImportSyncPeerKeepsOriginalIdentity(t *testing.T) {
	f := newPlaylistImportSyncFixture(t, "single")
	repairSync(t, f.a, f.devA)
	peer := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
	if peer == nil {
		t.Fatal("missing playlist")
	}
	var kind, platform, origin, title, artists, album, sourceID, sourceKey string
	var dur int64
	row := f.b.QueryRow("SELECT i.kind,i.platform,i.origin_id,e.title,e.artists,e.album,e.duration_ms,e.source_id,e.source_key "+
		"FROM playlist_import i JOIN playlist_import_entries e ON e.playlist=i.playlist WHERE i.playlist=? AND e.pos=1", peer.ID)
	if err := row.Scan(&kind, &platform, &origin, &title, &artists, &album, &dur, &sourceID, &sourceKey); err != nil {
		t.Fatal(err)
	}
	if kind != "csv" || title != "Moon" || album != "Album" || dur != 180000 {
		t.Fatalf("row: kind=%q title=%q album=%q dur=%d", kind, title, album, dur)
	}
	var arts []string
	if err := json.Unmarshal([]byte(artists), &arts); err != nil || len(arts) != 1 || arts[0] != "Lee" {
		t.Fatalf("artists = %q err=%v", artists, err)
	}
	if sourceID != "" || sourceKey != "" {
		t.Fatalf("empty source pair expected: %q %q", sourceID, sourceKey)
	}
}

func TestPlaylistImportSyncRetryAfterRestart(t *testing.T) {
	for _, phase := range []string{"read", "upload"} {
		t.Run(phase, func(t *testing.T) {
			f := newPlaylistImportSyncFixture(t, "repeat")
			target, err := url.Parse(f.devA.Base)
			if err != nil {
				t.Fatal(err)
			}
			proxy := httputil.NewSingleHostReverseProxy(target)
			var hits atomic.Int32
			front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/extras" && (hits.Add(1) == 2 || phase == "read") {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				proxy.ServeHTTP(w, r)
			}))
			defer front.Close()
			dev := f.devA
			dev.Base = front.URL
			repairSync(t, f.a, dev)
			n := playlistImportSyncNotice(f.a)
			if !strings.Contains(n, "重试") || strings.Contains(n, "旧版") {
				t.Errorf("unexpected transient error: %q", n)
			}
			peer := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
			if peer == nil || playlistImportSyncCount(t, f.b, peer.ID) != 0 {
				t.Fatal("expected only the playlist header before retry")
			}
			if err := f.a.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", f.pa)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if _, err := migrateLibrary(db, f.pa); err != nil {
				t.Fatal(err)
			}
			if playlistImportSyncNotice(db) != n {
				t.Fatal("lost notice on restart")
			}
			repairSync(t, db, f.devA)
			if n := playlistImportSyncNotice(db); n != "" {
				t.Fatalf("stale notice after successful retry: %q", n)
			}
			for range 2 {
				got := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
				if got == nil || got.ID != peer.ID || playlistImportSyncCount(t, f.b, got.ID) != len(f.entries) ||
					strings.Join(playlistImportSyncTrackNames(got.Tracks), "|") != strings.Join(playlistImportSyncWantNames(f.entries), "|") {
					t.Fatal("retry failed to restore the original rows, order or duplicate")
				}
			}
		})
	}
}
