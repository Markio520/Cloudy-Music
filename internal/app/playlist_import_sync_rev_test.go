package app

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func playlistImportRevRun(t *testing.T, db *sql.DB, cmd *playlistImportCommand) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transactPlaylistImport(tx, cmd); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func playlistImportRevSave(t *testing.T, db *sql.DB, cmd *playlistImportCommand, csv string) {
	t.Helper()
	p, err := playlistimport.Parse("title,artist,album,duration\n" + csv)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Entries = p.Entries
	playlistImportRevRun(t, db, cmd)
}

const playlistImportRevMoonSun = "Moon,Lee,Album,180000\nSun,Lee,Album,210000\n"
const playlistImportRevStars = "Moon,Lee,Album,180000\nSun,Lee,Album,210000\nStar,Lee,Album,170000\nStar,Lee,Album,170000\n"

// 审计场景复刻：A 导入 Moon/Sun -> 双向同步 -> A 重导 Moon/Sun/Star/Star ->
// 交替同步 3 轮后 local=4 peer=4 peerImportRows=4。
func TestPlaylistImportSyncReimportConverges(t *testing.T) {
	a, pa := round2DB(t)
	b, pb := round2DB(t)
	if _, err := migrateLibrary(a, pa); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateLibrary(b, pb); err != nil {
		t.Fatal(err)
	}
	srv, da := round2Cloud(t)
	db := round2bPair(t, srv)
	cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv"}
	playlistImportRevSave(t, a, cmd, playlistImportRevMoonSun)
	repairSync(t, a, da)
	peer := round2bFindList(repairSync(t, b, db), "Imported")
	if peer == nil || len(peer.Tracks) != 2 {
		t.Fatal("initial")
	}
	cmd.Op = "reimport"
	playlistImportRevSave(t, a, cmd, playlistImportRevStars)
	for i := 0; i < 3; i++ {
		x := round2bFindList(repairSync(t, a, da), "Imported")
		y := round2bFindList(repairSync(t, b, db), "Imported")
		if x == nil || y == nil {
			t.Fatal("missing")
		}
		var rows int
		if e := b.QueryRow("SELECT count(*) FROM playlist_import_entries WHERE playlist=?", peer.ID).Scan(&rows); e != nil {
			t.Fatal(e)
		}
		t.Logf("round=%d local=%d peer=%d peerImportRows=%d", i+1, len(x.Tracks), len(y.Tracks), rows)
		if i == 2 && (len(x.Tracks) != 4 || len(y.Tracks) != 4 || rows != 4) {
			t.Error("no convergence")
		}
	}
	// 两端修订号与内容哈希一致，且都是 rev=2。
	x := round2bFindList(repairSync(t, a, da), "Imported")
	y := round2bFindList(repairSync(t, b, db), "Imported")
	ar, ah, err := playlistImportManifestOf(a, x.ID)
	if err != nil {
		t.Fatal(err)
	}
	br, bh, err := playlistImportManifestOf(b, y.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ar != 2 || br != 2 || ah == "" || ah != bh {
		t.Fatalf("rev/hash mismatch: a=(%d,%s) b=(%d,%s)", ar, ah, br, bh)
	}
}

// playlistImportReimportConverged 返回完成审计场景（重导 4 条并收敛）后的 a、b。
func playlistImportReimportConverged(t *testing.T) (a, b *sql.DB, srv *cloud.Server, da, db cloud.Device) {
	t.Helper()
	a, pa := round2DB(t)
	b, pb := round2DB(t)
	if _, err := migrateLibrary(a, pa); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateLibrary(b, pb); err != nil {
		t.Fatal(err)
	}
	srv, da = round2Cloud(t)
	db = round2bPair(t, srv)
	cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv"}
	playlistImportRevSave(t, a, cmd, playlistImportRevMoonSun)
	repairSync(t, a, da)
	round2bFindList(repairSync(t, b, db), "Imported")
	cmd.Op = "reimport"
	playlistImportRevSave(t, a, cmd, playlistImportRevStars)
	for i := 0; i < 3; i++ {
		repairSync(t, a, da)
		repairSync(t, b, db)
	}
	return a, b, srv, da, db
}

// 旧设备重发旧 rev 清单（rev 低）不会回退本地已经更新的内容。
func TestPlaylistImportSyncOldManifestDoesNotRollBack(t *testing.T) {
	a, pa := round2DB(t)
	b, pb := round2DB(t)
	if _, err := migrateLibrary(a, pa); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateLibrary(b, pb); err != nil {
		t.Fatal(err)
	}
	srv, da := round2Cloud(t)
	db := round2bPair(t, srv)
	cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv"}
	playlistImportRevSave(t, a, cmd, playlistImportRevMoonSun)
	repairSync(t, a, da)
	round2bFindList(repairSync(t, b, db), "Imported")

	// 在重导前保存 rev1 的清单 payload，稍后用它模拟旧设备重发。
	out, ok, err := da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil || !ok {
		t.Fatalf("pull extras: %v %v", ok, err)
	}
	var oldPayload []byte
	for _, it := range out.Items {
		if it.Kind == playlistImportExtraKind {
			oldPayload = append([]byte(nil), it.Payload...)
		}
	}
	if len(oldPayload) == 0 {
		t.Fatal("no rev1 manifest on server")
	}
	oldExtra, err := cloud.DecodePlaylistImportExtra(oldPayload)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range oldExtra.Lists {
		if l.Rev != 1 || len(l.Entries) != 2 {
			t.Fatalf("expected rev1 2-entry manifest, got rev=%d entries=%d", l.Rev, len(l.Entries))
		}
	}

	// 重导到 4 条 -> rev2，双向收敛。
	cmd.Op = "reimport"
	playlistImportRevSave(t, a, cmd, playlistImportRevStars)
	repairSync(t, a, da)
	repairSync(t, b, db)

	// 模拟旧设备把 rev1 旧清单重新推上服务器。
	cur, _, err := da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: cur.After, Items: []cloud.ExtraItem{{
		Kind: playlistImportExtraKind, UpdatedAt: cur.After + 1, Payload: oldPayload,
	}}}); err != nil || !ok {
		t.Fatalf("stale push: %v %v", ok, err)
	}
	pulled, _, _ := da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	got := playlistImportExtraFromItems(pulled.Items)
	if got == nil {
		t.Fatal("missing manifest after stale push")
	}
	for _, l := range got.Lists {
		if l.Rev != 1 {
			t.Fatalf("stale manifest rev = %d, want 1", l.Rev)
		}
	}

	// 同步 A：本地 rev2 高于远端 rev1 -> 本地赢，并把它推回服务器。
	lists := repairSync(t, a, da)
	x := round2bFindList(lists, "Imported")
	if x == nil || len(x.Tracks) != 4 {
		t.Fatalf("local rolled back to %v", playlistImportSyncTrackNames(x.Tracks))
	}
	pulled, _, _ = da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	got = playlistImportExtraFromItems(pulled.Items)
	for _, l := range got.Lists {
		if l.Rev != 2 || len(l.Entries) != 4 {
			t.Fatalf("server manifest after sync: rev=%d entries=%d", l.Rev, len(l.Entries))
		}
	}
	if y := round2bFindList(repairSync(t, b, db), "Imported"); y == nil || len(y.Tracks) != 4 {
		t.Fatal("peer lost the 4 entries")
	}
}

// 第三台新设备能拿到清单（4 条含重复）。
func TestPlaylistImportSyncThirdDeviceGetsManifest(t *testing.T) {
	_, _, srv, _, _ := playlistImportReimportConverged(t)
	c, pc := round2DB(t)
	if _, err := migrateLibrary(c, pc); err != nil {
		t.Fatal(err)
	}
	dc := round2bPair(t, srv)
	pl := round2bFindList(repairSync(t, c, dc), "Imported")
	if pl == nil || len(pl.Tracks) != 4 {
		t.Fatalf("third device tracks=%d", len(pl.Tracks))
	}
	var rows int
	if err := c.QueryRow("SELECT count(*) FROM playlist_import_entries WHERE playlist=?", pl.ID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 4 {
		t.Fatalf("third device import rows=%d", rows)
	}
	rev, hash, err := playlistImportManifestOf(c, pl.ID)
	if err != nil || rev != 2 || hash == "" {
		t.Fatalf("third device rev=%d hash=%q err=%v", rev, hash, err)
	}
}

// 双方无操作重复同步不变（条数、rev、hash 都不变，也不产生新提示）。
func TestPlaylistImportSyncRepeatNoopKeepsState(t *testing.T) {
	a, b, _, da, db := playlistImportReimportConverged(t)
	x := round2bFindList(repairSync(t, a, da), "Imported")
	y := round2bFindList(repairSync(t, b, db), "Imported")
	if x == nil || y == nil {
		t.Fatal("missing after convergence")
	}
	ar, ah, _ := playlistImportManifestOf(a, x.ID)
	br, bh, _ := playlistImportManifestOf(b, y.ID)
	for i := 0; i < 2; i++ {
		repairSync(t, a, da)
		repairSync(t, b, db)
	}
	x2 := round2bFindList(repairSync(t, a, da), "Imported")
	y2 := round2bFindList(repairSync(t, b, db), "Imported")
	if len(x2.Tracks) != 4 || len(y2.Tracks) != 4 {
		t.Fatalf("tracks changed: %d %d", len(x2.Tracks), len(y2.Tracks))
	}
	ar2, ah2, _ := playlistImportManifestOf(a, x2.ID)
	br2, bh2, _ := playlistImportManifestOf(b, y2.ID)
	if ar != ar2 || ah != ah2 || br != br2 || bh != bh2 {
		t.Fatalf("state changed on noop sync: a %d/%s -> %d/%s; b %d/%s -> %d/%s", ar, ah, ar2, ah2, br, bh, br2, bh2)
	}
	if n := playlistImportSyncNotice(a); n != "" {
		t.Fatalf("unexpected notice: %q", n)
	}
}

func TestPlaylistImportSyncPreservesUnmappedManifest(t *testing.T) {
	_, _, _, da, db := playlistImportReimportConverged(t)
	before, _, err := da.ExchangeExtras(t.Context(), cloud.ExtrasBatch{})
	if err != nil {
		t.Fatal(err)
	}
	extra := playlistImportExtraFromItems(before.Items)
	if extra == nil || len(extra.Lists) != 1 {
		t.Fatal("missing initial manifest")
	}
	plan := &syncPlan{device: db, r: &replica{Lists: map[string]*sharedList{}}}
	out := playlistImportSyncNetwork(t.Context(), plan, cloud.PlaylistImportExtra{})
	if !out.attempted || out.authErr != nil || out.notice != "" || len(out.remote.Lists) != 0 {
		t.Fatalf("unexpected sync result: %+v", out)
	}
	after, _, err := da.ExchangeExtras(t.Context(), cloud.ExtrasBatch{})
	got := playlistImportExtraFromItems(after.Items)
	if err != nil || after.After != before.After || got == nil || !playlistImportExtraSame(*got, *extra) {
		t.Fatalf("unmapped manifest changed: %v", err)
	}
}

// 删除歌单后清单清理：manifest 里不再包含该歌单。
func TestPlaylistImportSyncDeleteCleansManifest(t *testing.T) {
	a, b, _, da, db := playlistImportReimportConverged(t)
	al := round2bFindList(repairSync(t, a, da), "Imported")
	if al == nil {
		t.Fatal("missing")
	}
	if _, err := transactLibrary(a, libraryCommand{kind: "delete", id: al.ID}); err != nil {
		t.Fatal(err)
	}
	lists := repairSync(t, a, da)
	if round2bFindList(lists, "Imported") != nil {
		t.Fatal("playlist still present after delete")
	}
	out, _, err := da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got := playlistImportExtraFromItems(out.Items); got != nil && len(got.Lists) != 0 {
		t.Fatalf("manifest still has %d lists after delete", len(got.Lists))
	}
	var n int
	if err := a.QueryRow("SELECT count(*) FROM playlist_import WHERE playlist=?", al.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("playlist_import row survived delete: %d %v", n, err)
	}
	if round2bFindList(repairSync(t, b, db), "Imported") != nil {
		t.Fatal("peer playlist not deleted")
	}
}

// 本地锁定、人工改选与设备候选在远端更高 rev 的重导应用后保留。
func TestPlaylistImportSyncRemoteReimportKeepsLocalEdits(t *testing.T) {
	f := newPlaylistImportSyncFixture(t, "single")
	repairSync(t, f.a, f.devA)
	peer := playlistImportSyncByName(repairSync(t, f.b, f.devB), "Imported")
	if peer == nil {
		t.Fatal("missing playlist")
	}
	playlistImportRevRun(t, f.b, &playlistImportCommand{Op: "match", Playlist: peer.ID,
		Matches: []playlistImportMatchUpdate{{
			Pos: 1, Status: playlistImportMatched, Playable: true,
			Candidates: []playlistImportCandidate{{SourceID: "demo", SourceKey: "55", Title: "Moon",
				Artists: []string{"Lee"}, Album: "Album", DurationMS: 180000, Playable: true, Score: 900}},
			ChosenSourceID: "demo", ChosenSourceKey: "55",
		}}})
	playlistImportRevRun(t, f.b, &playlistImportCommand{Op: "choose", Playlist: peer.ID, Pos: 1, SourceID: "demo", SourceKey: "55"})
	playlistImportRevRun(t, f.b, &playlistImportCommand{Op: "lock", Playlist: peer.ID, Pos: 1, Locked: true})
	if rev, _, _ := playlistImportManifestOf(f.b, peer.ID); rev != 1 {
		t.Fatalf("match/choose/lock must not bump rev: %d", rev)
	}

	playlistImportRevSave(t, f.a, &playlistImportCommand{Op: "reimport", Playlist: f.playlistID, Kind: "csv"}, playlistImportRevStars)
	repairSync(t, f.a, f.devA)
	round2bFindList(repairSync(t, f.b, f.devB), "Imported")

	var locked, manual, playable int
	var status, chosen string
	if err := f.b.QueryRow(`SELECT locked,manual,playable,status,chosen_source_key
		FROM playlist_import_entries WHERE playlist=? AND pos=1`, peer.ID).Scan(&locked, &manual, &playable, &status, &chosen); err != nil {
		t.Fatal(err)
	}
	if locked != 1 || manual != 1 || status != playlistImportMatched || chosen != "55" {
		t.Fatalf("local edits lost: locked=%d manual=%d status=%q chosen=%q", locked, manual, status, chosen)
	}
	var cands, rows int
	if err := f.b.QueryRow("SELECT count(*) FROM playlist_import_candidates WHERE playlist=? AND pos=1", peer.ID).Scan(&cands); err != nil {
		t.Fatal(err)
	}
	if cands == 0 {
		t.Fatal("candidates lost")
	}
	if err := f.b.QueryRow("SELECT count(*) FROM playlist_import_entries WHERE playlist=?", peer.ID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 4 {
		t.Fatalf("rows=%d want 4", rows)
	}
	rev, _, _ := playlistImportManifestOf(f.b, peer.ID)
	if rev != 2 {
		t.Fatalf("peer rev=%d want 2", rev)
	}
	// 第 1 条的 entries.track 仍是人工选的候选（可播），不是占位。
	var name string
	if err := f.b.QueryRow("SELECT json_extract(track,'$.name') FROM entries WHERE seq=(SELECT entry_seq FROM playlist_import_entries WHERE playlist=? AND pos=1)", peer.ID).Scan(&name); err == nil && name != "Moon" {
		t.Fatalf("entry track name = %q", name)
	}
}

// 大清单：编码后 >256KiB 时同步不失败、notice 写入；变小后可重试成功。
func TestPlaylistImportSyncOversizeNoticeAndRecovery(t *testing.T) {
	db, path := round2DB(t)
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	srv, dev := round2Cloud(t)
	_ = srv
	rng := rand.New(rand.NewSource(7))
	const n = 7000
	entries := make([]playlistimport.Entry, n)
	for i := range entries {
		b := make([]byte, 24)
		rng.Read(b)
		entries[i] = playlistimport.Entry{Pos: i + 1, Title: fmt.Sprintf("t%05d-%x", i, b),
			Artists: []string{"A"}, Album: "Al", DurationMS: 1000}
	}
	cmd := &playlistImportCommand{Op: "create", Name: "Big", Kind: "csv", Entries: entries}
	playlistImportRevRun(t, db, cmd)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatalf("oversize manifest must not fail sync: %v", err)
	}
	notice := playlistImportSyncNotice(db)
	if !strings.Contains(notice, "256KiB") {
		t.Fatalf("notice=%q", notice)
	}
	out, _, err := dev.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got := playlistImportExtraFromItems(out.Items); got != nil && len(got.Lists) != 0 {
		t.Fatal("oversize manifest was sent after all")
	}
	// 变小（重导到 2 条）后可以正常同步，notice 被清掉。
	playlistImportRevSave(t, db, &playlistImportCommand{Op: "reimport", Playlist: cmd.Playlist, Kind: "csv"}, playlistImportRevMoonSun)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if n := playlistImportSyncNotice(db); n != "" {
		t.Fatalf("notice after recovery = %q", n)
	}
	out, _, err = dev.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil {
		t.Fatal(err)
	}
	got := playlistImportExtraFromItems(out.Items)
	if got == nil || len(got.Lists) != 1 {
		t.Fatalf("small manifest not synced")
	}
	for _, l := range got.Lists {
		if len(l.Entries) != 2 || l.Rev != 2 {
			t.Fatalf("small manifest rev=%d entries=%d", l.Rev, len(l.Entries))
		}
	}
}

// merge 的修订比较规则：高 rev 赢、低 rev 被拒、同 rev 同 hash 一致、
// 同 rev 不同 hash 冲突并保留本地。
func TestPlaylistImportExtraMergeRevRules(t *testing.T) {
	id := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	mk := func(rev int64, hash string, title string) cloud.PlaylistImportExtra {
		return cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{
			id: {Kind: "csv", Rev: rev, Hash: hash, Entries: []cloud.PlaylistImportEntry{{Pos: 1, Title: title}}},
		}}
	}
	local := mk(3, "aa", "local")
	higher := mk(4, "bb", "remote")
	merged, conflicts := playlistImportExtraMerge(local, higher)
	if len(conflicts) != 0 || merged.Lists[id].Entries[0].Title != "remote" {
		t.Fatalf("higher rev should win: %+v conflicts=%v", merged.Lists[id], conflicts)
	}
	lower := mk(2, "cc", "old")
	merged, conflicts = playlistImportExtraMerge(local, lower)
	if len(conflicts) != 0 || merged.Lists[id].Entries[0].Title != "local" {
		t.Fatalf("lower rev should lose: %+v", merged.Lists[id])
	}
	same := mk(3, "aa", "same")
	merged, conflicts = playlistImportExtraMerge(local, same)
	if len(conflicts) != 0 || merged.Lists[id].Entries[0].Title != "local" {
		t.Fatal("same rev+hash should agree")
	}
	clash := mk(3, "dd", "other")
	merged, conflicts = playlistImportExtraMerge(local, clash)
	if len(conflicts) != 1 || conflicts[0].ListID != id || conflicts[0].Rev != 3 {
		t.Fatalf("conflict not reported: %+v", conflicts)
	}
	// 冲突时“上传结果”保留服务器已有项（remote），避免反复覆盖服务器；
	// 本地副本保留在本地（apply 因 rev 相等而跳过，见端到端测试）。
	if merged.Lists[id].Entries[0].Title != "other" {
		t.Fatalf("conflict upload must keep the server copy, got %q", merged.Lists[id].Entries[0].Title)
	}
	// 远端独有的 list 保留。
	only := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb": {Rev: 1, Entries: []cloud.PlaylistImportEntry{{Pos: 1, Title: "x"}}}}}
	merged, _ = playlistImportExtraMerge(local, only)
	if _, ok := merged.Lists["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]; !ok {
		t.Fatal("remote-only list lost")
	}
}

// v4 -> v5 迁移：加列（幂等）、补 rev=1 与内容哈希、建同步状态表。
func TestPlaylistImportSyncMigrationV4ToV5(t *testing.T) {
	db, path := round2DB(t)
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv"}
	playlistImportRevSave(t, db, cmd, playlistImportRevMoonSun)
	rev0, hash0, err := playlistImportManifestOf(db, cmd.Playlist)
	if err != nil || rev0 != 1 || hash0 == "" {
		t.Fatalf("new create rev=%d hash=%q err=%v", rev0, hash0, err)
	}
	// 模拟 v4：拿掉两列与状态表，用户版本改回 4。
	for _, q := range []string{
		"ALTER TABLE playlist_import DROP COLUMN sync_rev",
		"ALTER TABLE playlist_import DROP COLUMN sync_hash",
		"DROP TABLE playlist_import_sync_state",
		"PRAGMA user_version = 4",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	rev, hash, err := playlistImportManifestOf(db, cmd.Playlist)
	if err != nil || rev != 1 || hash != hash0 {
		t.Fatalf("backfill rev=%d hash=%q want hash %q err=%v", rev, hash, hash0, err)
	}
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != librarySchemaVersion {
		t.Fatalf("user_version=%d", v)
	}
	// 幂等：再跑一次不变化。
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	rev, hash, _ = playlistImportManifestOf(db, cmd.Playlist)
	if rev != 1 || hash != hash0 {
		t.Fatal("second migration changed rev/hash")
	}
}
