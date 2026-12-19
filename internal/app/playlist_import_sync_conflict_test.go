package app

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// playlistImportConflictServerLast 读取服务端清单里某张（唯一）歌单的最后
// 一条标题与当前 extras 游标。用于验证冲突期间服务器副本不被来回改写。
func playlistImportConflictServerLast(t *testing.T, dev cloud.Device) (last string, after int64, rev int64) {
	t.Helper()
	batch, ok, err := dev.ExchangeExtras(context.Background(), cloud.ExtrasBatch{})
	if err != nil || !ok {
		t.Fatalf("read extras: ok=%v err=%v", ok, err)
	}
	man := playlistImportExtraFromItems(batch.Items)
	if man == nil {
		t.Fatal("server has no playlist_import manifest")
	}
	for _, li := range man.Lists {
		if len(li.Entries) == 0 {
			continue
		}
		return li.Entries[len(li.Entries)-1].Title, batch.After, li.Rev
	}
	t.Fatal("manifest has no entries")
	return "", 0, 0
}

// playlistImportConflictNames 按 entries 顺序读某张歌单的实际曲目名。
func playlistImportConflictNames(t *testing.T, db *sql.DB, playlist int64) []string {
	t.Helper()
	rows, err := db.Query("SELECT json_extract(track,'$.name') FROM entries WHERE playlist=? ORDER BY seq", playlist)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func playlistImportConflictFindID(t *testing.T, db *sql.DB, name string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow("SELECT id FROM playlists WHERE name=? ORDER BY id DESC LIMIT 1", name).Scan(&id); err != nil {
		t.Fatalf("playlist %q: %v", name, err)
	}
	return id
}

// 复刻审计冲突场景：A 追加 Star/Star、B 追加 Rain，两端都是 rev2；A 先同步。
// 修复后 B 同步时不得把服务器上的 Star 改成 Rain；交替同步若干轮服务器副本
// 不变化、extras 游标不增长；两端本地各自保留；第三台设备读到稳定副本；
// 用户明确重导形成更高 rev 后收敛且提示清除。
func TestPlaylistImportSyncConcurrentConflictStable(t *testing.T) {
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
	if peer == nil {
		t.Fatal("missing peer list")
	}
	peerID := peer.ID

	// 离线各自重导：A 追加 Star/Star，B 追加 Rain，均为 rev2。
	cmd.Op = "reimport"
	playlistImportRevSave(t, a, cmd, playlistImportRevStars)
	cb := &playlistImportCommand{Op: "reimport", Playlist: peerID, Kind: "csv"}
	playlistImportRevSave(t, b, cb, playlistImportRevMoonSun+"Rain,Lee,Album,170000\n")

	repairSync(t, a, da)
	first, after0, rev0 := playlistImportConflictServerLast(t, da)
	if first != "Star" || rev0 != 2 {
		t.Fatalf("first publish: last=%q rev=%d", first, rev0)
	}
	var changes0 int
	for i := 0; i < 3; i++ {
		repairSync(t, b, db)
		last, after, rev := playlistImportConflictServerLast(t, da)
		if last != first {
			t.Fatalf("round %d: B overwrote the server copy: %q -> %q", i+1, first, last)
		}
		if after != after0 || rev != rev0 {
			t.Fatalf("round %d: extras changed during conflict: after %d->%d rev %d->%d", i+1, after0, after, rev0, rev)
		}
		if n := playlistImportSyncNotice(b); !strings.Contains(n, "冲突") {
			t.Fatalf("round %d: conflict notice missing on B: %q", i+1, n)
		}
		repairSync(t, a, da)
		last2, after2, _ := playlistImportConflictServerLast(t, da)
		if last2 != first || after2 != after0 {
			t.Fatalf("round %d: A sync changed the server copy: %q after=%d", i+1, last2, after2)
		}
		// 首轮 B 同步可能有一次把 cloud-only 曲目并入其云端列表的归一化（5->6），
		// 之后无其他变动时不再产生多余修订。
		if n := len(round2Changes(t, da)); i == 0 {
			changes0 = n
		} else if n != changes0 {
			t.Fatalf("round %d: unexpected extra cloud changes: %d -> %d", i+1, changes0, n)
		}
	}
	// 两端本地各自保留。
	an := playlistImportConflictNames(t, a, cmd.Playlist)
	bn := playlistImportConflictNames(t, b, peerID)
	// 本地编辑保留（云端曲目列表的既有合并策略会在末尾追加 cloud-only 曲目，
	// 不覆盖本地条目；这里要求本地前缀不丢）。
	if !strings.HasPrefix(strings.Join(an, ","), "Moon,Sun,Star,Star") {
		t.Fatalf("A local lost its edit: %v", an)
	}
	if !strings.HasPrefix(strings.Join(bn, ","), "Moon,Sun,Rain") {
		t.Fatalf("B local lost its edit: %v", bn)
	}
	if n := playlistImportSyncNotice(a); n != "" {
		t.Fatalf("A should not have a conflict notice (its copy is the server copy): %q", n)
	}

	// 第三台设备读到稳定副本（A 先发布的 Star 版本）。
	c, pc := round2DB(t)
	if _, err := migrateLibrary(c, pc); err != nil {
		t.Fatal(err)
	}
	dev3 := round2bPair(t, srv)
	third := round2bFindList(repairSync(t, c, dev3), "Imported")
	if third == nil || len(third.Tracks) < 4 {
		t.Fatalf("third device: %+v", third)
	}
	var thirdNames []string
	for _, tr := range third.Tracks {
		thirdNames = append(thirdNames, tr.Name)
	}
	if !strings.HasPrefix(strings.Join(thirdNames, ","), "Moon,Sun,Star,Star") {
		t.Fatalf("third device saw unstable copy: %v", thirdNames)
	}

	// 用户明确重导形成更高修订（B rev3）：正常收敛，提示清除。
	playlistImportRevSave(t, b, cb, playlistImportRevMoonSun+"Rain,Lee,Album,170000\nStar,Lee,Album,160000\n")
	repairSync(t, b, db)
	last, after1, rev1 := playlistImportConflictServerLast(t, da)
	if last != "Star" || rev1 != 3 || after1 <= after0 {
		t.Fatalf("resolved publish: last=%q rev=%d after=%d (was %d)", last, rev1, after1, after0)
	}
	if n := playlistImportSyncNotice(b); n != "" {
		t.Fatalf("notice not cleared after resolution on B: %q", n)
	}
	repairSync(t, a, da)
	if n := playlistImportSyncNotice(a); n != "" {
		t.Fatalf("notice not cleared after resolution on A: %q", n)
	}
	an = playlistImportConflictNames(t, a, cmd.Playlist)
	bn = playlistImportConflictNames(t, b, peerID)
	if strings.Join(an, ",") != strings.Join(bn, ",") || strings.Join(bn, ",") != "Moon,Sun,Rain,Star" {
		t.Fatalf("not converged after resolution: A=%v B=%v", an, bn)
	}
}

// 冲突期间两端本地的候选、人工选择与锁定不被静默覆盖；冲突仍在时锁定保持。
func TestPlaylistImportSyncConflictKeepsLocalEdits(t *testing.T) {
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
	if peer == nil {
		t.Fatal("missing peer list")
	}
	peerID := peer.ID

	// B 本地：第 1 条人工改选 + 锁定 + 候选。
	tx, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transactPlaylistImport(tx, &playlistImportCommand{Op: "match", Playlist: peerID,
		Matches: []playlistImportMatchUpdate{{Pos: 1, Status: playlistImportMatched, Playable: true,
			Candidates: []playlistImportCandidate{{SourceID: "demo", SourceKey: "55", Title: "Moon",
				Artists: []string{"Lee"}, Album: "Album", DurationMS: 180000, Playable: true, Score: 900}},
			ChosenSourceID: "demo", ChosenSourceKey: "55"}}}); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if _, err := transactPlaylistImport(tx, &playlistImportCommand{Op: "lock", Playlist: peerID, Pos: 1, Locked: true}); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// 两端离线重导成 rev2 冲突（B 的重导保留锁/改选/候选）。
	cmd.Op = "reimport"
	playlistImportRevSave(t, a, cmd, playlistImportRevStars)
	cb := &playlistImportCommand{Op: "reimport", Playlist: peerID, Kind: "csv"}
	playlistImportRevSave(t, b, cb, playlistImportRevMoonSun+"Rain,Lee,Album,170000\n")

	repairSync(t, a, da)
	for i := 0; i < 2; i++ {
		repairSync(t, b, db)
		repairSync(t, a, da)
	}
	var locked, manual int
	var status, chosen string
	if err := b.QueryRow(`SELECT locked,manual,status,chosen_source_key FROM playlist_import_entries WHERE playlist=? AND pos=1`, peerID).
		Scan(&locked, &manual, &status, &chosen); err != nil {
		t.Fatal(err)
	}
	if locked != 1 || status != playlistImportMatched || chosen != "55" {
		t.Fatalf("B local edits lost in conflict: locked=%d manual=%d status=%q chosen=%q", locked, manual, status, chosen)
	}
	var cands int
	if err := b.QueryRow("SELECT count(*) FROM playlist_import_candidates WHERE playlist=? AND pos=1", peerID).Scan(&cands); err != nil || cands == 0 {
		t.Fatalf("B candidates lost: %d err=%v", cands, err)
	}
	if bn := playlistImportConflictNames(t, b, peerID); !strings.HasPrefix(strings.Join(bn, ","), "Moon,Sun,Rain") {
		t.Fatalf("B local content lost: %v", bn)
	}
	if an := playlistImportConflictNames(t, a, cmd.Playlist); !strings.HasPrefix(strings.Join(an, ","), "Moon,Sun,Star,Star") {
		t.Fatalf("A local content lost: %v", an)
	}
	// 服务器仍是 A 先发布的副本。
	if last, _, rev := playlistImportConflictServerLast(t, da); last != "Star" || rev != 2 {
		t.Fatalf("server copy changed during conflict: last=%q rev=%d", last, rev)
	}
}

// 冲突期间其他歌单的正常更新仍会上传，不被整份清单的冲突拖住。
func TestPlaylistImportSyncConflictOtherListStillUploads(t *testing.T) {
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
	if peer == nil {
		t.Fatal("missing peer list")
	}
	peerID := peer.ID
	// 制造冲突：A Star/Star，B Rain（都 rev2）。
	cmd.Op = "reimport"
	playlistImportRevSave(t, a, cmd, playlistImportRevStars)
	cb := &playlistImportCommand{Op: "reimport", Playlist: peerID, Kind: "csv"}
	playlistImportRevSave(t, b, cb, playlistImportRevMoonSun+"Rain,Lee,Album,170000\n")
	repairSync(t, a, da)
	// 冲突仍在：B 再建一张新导入歌单（正常新歌单应上传）。
	second := &playlistImportCommand{Op: "create", Name: "Second", Kind: "csv"}
	playlistImportRevSave(t, b, second, "Comet,Lee,Album,150000\n")
	repairSync(t, b, db)
	batch, ok, err := da.ExchangeExtras(context.Background(), cloud.ExtrasBatch{})
	if err != nil || !ok {
		t.Fatalf("read extras: %v %v", ok, err)
	}
	man := playlistImportExtraFromItems(batch.Items)
	if man == nil || len(man.Lists) != 2 {
		t.Fatalf("expected 2 lists on server, got %+v", man)
	}
	foundSecond, foundImported := false, false
	for _, li := range man.Lists {
		if len(li.Entries) == 0 {
			continue
		}
		switch li.Entries[len(li.Entries)-1].Title {
		case "Comet":
			foundSecond = true
		case "Star":
			foundImported = true
		}
	}
	if !foundSecond || !foundImported {
		t.Fatalf("server manifest wrong: second=%v star=%v", foundSecond, foundImported)
	}
	// A 同步后也拿到 Second，且其 Imported 仍是自己的 Star 版本。
	repairSync(t, a, da)
	secondA := playlistImportConflictFindID(t, a, "Second")
	if names := playlistImportConflictNames(t, a, secondA); strings.Join(names, ",") != "Comet" {
		t.Fatalf("A did not receive the other list update: %v", names)
	}
	if an := playlistImportConflictNames(t, a, cmd.Playlist); !strings.HasPrefix(strings.Join(an, ","), "Moon,Sun,Star,Star") {
		t.Fatalf("A imported list changed unexpectedly: %v", an)
	}
	if n := playlistImportSyncNotice(b); !strings.Contains(n, "冲突") {
		t.Fatalf("conflict notice missing after uploading another list: %q", n)
	}
}
