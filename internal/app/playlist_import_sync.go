package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

const (
	playlistImportExtraKind          = syncclient.PlaylistImportExtraKind
	playlistImportSyncPayloadLimit   = syncclient.PlaylistImportPayloadLimit
	playlistImportSyncStateNoticeKey = syncclient.PlaylistImportNoticeKey

	playlistImportSyncNoticeUnsupported  = syncclient.PlaylistImportNoticeUnsupported
	playlistImportSyncNoticeOversize     = syncclient.PlaylistImportNoticeOversize
	playlistImportSyncNoticeEncodeFailed = syncclient.PlaylistImportNoticeEncodeFailed
)

func playlistImportExchangeNotice(supported bool, err error) string {
	return syncclient.PlaylistImportExchangeNotice(supported, err)
}

func playlistImportSyncTextOK(v string, max int) bool {
	return syncclient.PlaylistImportSyncTextOK(v, max)
}

func playlistImportSyncKeyOK(source, key string) bool {
	if !playlistImportValidKey(source, key) {
		return false
	}
	return playlistImportSyncTextOK(source, 128) && playlistImportSyncTextOK(key, 512)
}

func playlistImportListHash(li cloud.PlaylistImportList) string {
	return syncclient.PlaylistImportListHash(li)
}

// playlistImportWireEntries 把本地导入行转换成可上线的清单条目：来源键
// 不合法的按 wire 规则置空（与哈希、对端一致）。
func playlistImportWireEntries(prs []playlistImportRow) []cloud.PlaylistImportEntry {
	entries := make([]cloud.PlaylistImportEntry, 0, len(prs))
	for _, pr := range prs {
		e := cloud.PlaylistImportEntry{Pos: pr.Pos, Title: pr.Title, Artists: pr.Artists,
			Album: pr.Album, DurationMS: pr.DurationMS}
		if playlistImportSyncKeyOK(pr.SourceID, pr.SourceKey) {
			e.SourceID, e.SourceKey = pr.SourceID, pr.SourceKey
		}
		entries = append(entries, e)
	}
	return entries
}

// playlistImportListOfTx 从 playlist_import / playlist_import_entries 读出一张
// 导入歌单当前的“线上形态”清单（不含 Rev/Hash 字段）。
func playlistImportListOfTx(tx *sql.Tx, playlist int64) (cloud.PlaylistImportList, error) {
	var li cloud.PlaylistImportList
	err := tx.QueryRow("SELECT kind,platform,origin_id FROM playlist_import WHERE playlist=?", playlist).
		Scan(&li.Kind, &li.Platform, &li.OriginID)
	if errors.Is(err, sql.ErrNoRows) {
		return li, nil
	}
	if err != nil {
		return li, err
	}
	prs, err := readPlaylistImportRows(tx, playlist)
	if err != nil {
		return li, err
	}
	li.Entries = playlistImportWireEntries(prs)
	return li, nil
}

// playlistImportQueryer 让 playlistImportManifestOf 同时接受 *sql.DB 与 *sql.Tx。
type playlistImportQueryer interface {
	QueryRow(query string, args ...any) *sql.Row
}

// playlistImportManifestOf 返回一张导入歌单的已存修订号与内容哈希
// （没有 playlist_import 行时是 0, ""）。
func playlistImportManifestOf(q playlistImportQueryer, playlist int64) (int64, string, error) {
	var rev int64
	var hash string
	err := q.QueryRow("SELECT sync_rev,sync_hash FROM playlist_import WHERE playlist=?", playlist).Scan(&rev, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	return rev, hash, nil
}

func playlistImportSetSyncManifestTx(tx *sql.Tx, playlist int64, rev int64, hash string) error {
	_, err := tx.Exec("UPDATE playlist_import SET sync_rev=?, sync_hash=? WHERE playlist=?", rev, hash, playlist)
	return err
}

// playlistImportBumpSyncRevTx 记一次本地内容修改：修订号 +1，并写当前内容
// 哈希（新建时 sync_rev 从 0 起，得到 1）。
func playlistImportBumpSyncRevTx(tx *sql.Tx, playlist int64) error {
	rev, _, err := playlistImportManifestOf(tx, playlist)
	if err != nil {
		return err
	}
	li, err := playlistImportListOfTx(tx, playlist)
	if err != nil {
		return err
	}
	return playlistImportSetSyncManifestTx(tx, playlist, rev+1, playlistImportListHash(li))
}

// playlistImportExtraFromTx 收集本地已导入歌单的原始条目清单，并把本地
// playlist id 映射到云端 list id（来自 commit 后的 plan.r.Lists）。
func playlistImportExtraFromTx(tx *sql.Tx, r *replica) (cloud.PlaylistImportExtra, error) {
	out := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}
	if r == nil {
		return out, nil
	}
	localToCloud := map[int64]string{}
	for id, l := range r.Lists {
		if l == nil || l.Deleted || l.Local <= 0 || id == "likes" {
			continue
		}
		if _, ok := localToCloud[l.Local]; !ok {
			localToCloud[l.Local] = id
		}
	}
	rows, err := tx.Query("SELECT playlist,kind,platform,origin_id,sync_rev,sync_hash FROM playlist_import ORDER BY playlist")
	if err != nil {
		return out, err
	}
	type meta struct {
		playlist int64
		kind     string
		platform string
		originID string
		rev      int64
		hash     string
	}
	var metas []meta
	for rows.Next() {
		var m meta
		if err := rows.Scan(&m.playlist, &m.kind, &m.platform, &m.originID, &m.rev, &m.hash); err != nil {
			rows.Close()
			return out, err
		}
		metas = append(metas, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	for _, m := range metas {
		cloudID := localToCloud[m.playlist]
		if cloudID == "" {
			continue
		}
		prs, err := readPlaylistImportRows(tx, m.playlist)
		if err != nil {
			return out, err
		}
		li := cloud.PlaylistImportList{Kind: m.kind, Platform: m.platform, OriginID: m.originID,
			Rev: m.rev, Hash: m.hash, Entries: playlistImportWireEntries(prs)}
		if li.Hash == "" {
			li.Hash = playlistImportListHash(li)
		}
		out.Lists[cloudID] = li
	}
	out.UpdatedAt = time.Now().Unix()
	return out, nil
}

func playlistImportExtraLocal(db *sql.DB, r *replica) (cloud.PlaylistImportExtra, error) {
	tx, err := db.Begin()
	if err != nil {
		return cloud.PlaylistImportExtra{}, err
	}
	defer tx.Rollback()
	return playlistImportExtraFromTx(tx, r)
}

func playlistImportExtraFromItems(items []cloud.ExtraItem) *cloud.PlaylistImportExtra {
	return syncclient.PlaylistImportExtraFromItems(items)
}

func playlistImportExtraForReplica(v cloud.PlaylistImportExtra, r *replica) cloud.PlaylistImportExtra {
	return syncclient.PlaylistImportExtraForReplica(v, (*syncclient.Replica)(r))
}

type playlistImportSyncConflict = syncclient.PlaylistImportConflict

func playlistImportListEffectiveHash(li cloud.PlaylistImportList) string {
	return syncclient.PlaylistImportListEffectiveHash(li)
}

func playlistImportExtraMerge(local, remote cloud.PlaylistImportExtra) (cloud.PlaylistImportExtra, []playlistImportSyncConflict) {
	return syncclient.PlaylistImportExtraMerge(local, remote)
}

func playlistImportExtraSame(a, b cloud.PlaylistImportExtra) bool {
	return syncclient.PlaylistImportExtraSame(a, b)
}

func playlistImportSyncConflictNotice(cs []playlistImportSyncConflict) string {
	return syncclient.PlaylistImportConflictNotice(cs)
}

func playlistImportSyncSetNotice(db *sql.DB, msg string) {
	syncclient.SetPlaylistImportSyncNotice(db, msg)
}

func playlistImportSyncNotice(db *sql.DB) string {
	return syncclient.PlaylistImportSyncNotice(db)
}

func playlistImportSyncClearNotice(db *sql.DB) {
	syncclient.ClearPlaylistImportSyncNotice(db)
}

const (
	playlistImportCursorInitKey  = "pi_cursor_init"
	playlistImportCursorLibKey   = "pi_cursor_lib"
	playlistImportCursorAfterKey = "pi_cursor_after"
	playlistImportCursorHashKey  = "pi_cursor_hash"
	playlistImportCursorEarlyKey = "pi_cursor_early"
)

type playlistImportCursorState struct {
	init      bool
	library   string
	after     int64
	localHash string
	early     []string // manifests read before their playlists arrived
}

type playlistImportSnapshot struct {
	local     cloud.PlaylistImportExtra
	localHash string
	cursor    playlistImportCursorState
}

func playlistImportExtraHash(v cloud.PlaylistImportExtra) string {
	v.UpdatedAt = 0
	if v.Lists == nil {
		v.Lists = map[string]cloud.PlaylistImportList{}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func readPlaylistImportCursor(db *sql.DB) playlistImportCursorState {
	var cur playlistImportCursorState
	read := func(k string) string {
		var v string
		if err := db.QueryRow(`SELECT v FROM playlist_import_sync_state WHERE k=?`, k).Scan(&v); err != nil {
			return ""
		}
		return v
	}
	cur.init = read(playlistImportCursorInitKey) == "1"
	cur.library = read(playlistImportCursorLibKey)
	cur.localHash = read(playlistImportCursorHashKey)
	cur.early = strings.Fields(read(playlistImportCursorEarlyKey))
	if n, err := strconv.ParseInt(read(playlistImportCursorAfterKey), 10, 64); err == nil && n >= 0 {
		cur.after = n
	}
	return cur
}

func savePlaylistImportCursor(db *sql.DB, library string, after int64, localHash string, early []string) {
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportCursorInitKey, "1")
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportCursorLibKey, library)
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportCursorAfterKey, strconv.FormatInt(after, 10))
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportCursorHashKey, localHash)
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportCursorEarlyKey, strings.Join(early, " "))
}

func updatePlaylistImportCursorAfter(db *sql.DB, after int64) {
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportCursorAfterKey, strconv.FormatInt(after, 10))
}

// playlistImportSyncOutcome 是“只跑网络”的导入清单交换结果。DB 不在这一层
// 碰：写入协程只做快照与提交，网络在它之外完成，慢网不会挡住本地写库。
type playlistImportSyncOutcome struct {
	authErr      error
	remote       cloud.PlaylistImportExtra
	notice       string
	attempted    bool
	noChange     bool
	nextAfter    int64
	updateCursor bool
	localHash    string   // the local manifests this exchange compared
	early        []string // manifests of playlists not known here yet
}

// playlistImportSyncSnapshot 在写入协程里取一次本地清单快照（只读事务）。
func playlistImportSyncSnapshot(db *sql.DB, plan *syncPlan) (cloud.PlaylistImportExtra, bool) {
	if plan == nil || plan.r == nil || !plan.r.scope().allows(false) || plan.device.Token == "" {
		return cloud.PlaylistImportExtra{}, false
	}
	local, err := playlistImportExtraLocal(db, plan.r)
	if err != nil {
		return cloud.PlaylistImportExtra{}, false
	}
	return local, true
}

func playlistImportSyncSnapshotWithCursor(db *sql.DB, plan *syncPlan) (playlistImportSnapshot, bool) {
	local, ok := playlistImportSyncSnapshot(db, plan)
	if !ok {
		return playlistImportSnapshot{}, false
	}
	return playlistImportSnapshot{
		local:     local,
		localHash: playlistImportExtraHash(local),
		cursor:    readPlaylistImportCursor(db),
	}, true
}

// playlistImportSyncNetwork 只做网络交换：拉取远端清单、按修订合并、需要时
// 上传本地清单，并给出该写的提示。它不读也不写数据库，可以安全地在写入
// 协程之外运行。
func playlistImportSyncNetwork(parent context.Context, plan *syncPlan, local cloud.PlaylistImportExtra) playlistImportSyncOutcome {
	return playlistImportSyncNetworkWithCursor(parent, plan, playlistImportSnapshot{
		local:     local,
		localHash: playlistImportExtraHash(local),
	})
}

func playlistImportSyncNetworkWithCursor(parent context.Context, plan *syncPlan, snap playlistImportSnapshot) playlistImportSyncOutcome {
	out := playlistImportSyncOutcome{remote: cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}}
	if plan == nil || plan.r == nil || !plan.r.scope().allows(false) || plan.device.Token == "" {
		return out
	}
	d := plan.device
	r := (*syncclient.Replica)(plan.r)
	local := snap.local

	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	out.attempted, out.localHash = true, snap.localHash

	// Reuse incremental cursor when initialized for the same library and local manifest is unchanged.
	// A manifest that came before its playlist is read again once the playlist is here.
	arrived := func(id string) bool { return r.Lists[id] != nil }
	incremental := snap.cursor.init && snap.cursor.library == d.Library && snap.localHash == snap.cursor.localHash &&
		!slices.ContainsFunc(snap.cursor.early, arrived)
	after := int64(0)
	if incremental {
		after = snap.cursor.after
	}
	batch, supported, err := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: after})
	if errors.Is(err, cloud.ErrUnauthorized) {
		out.authErr = err
		return out
	}
	if err != nil || !supported {
		if len(local.Lists) > 0 {
			out.notice = playlistImportExchangeNotice(supported, err)
		}
		return out
	}
	dec := playlistImportExtraFromItems(batch.Items)
	if incremental && dec == nil {
		out.noChange = true
		out.nextAfter = batch.After
		out.updateCursor = true
		return out
	}
	remoteRaw := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}
	if dec != nil {
		remoteRaw = *dec
	}
	remote := playlistImportExtraForReplica(remoteRaw, plan.r)
	merged, conflicts := playlistImportExtraMerge(local, remoteRaw)
	for id := range remoteRaw.Lists {
		if l := r.Lists[id]; l != nil && l.Deleted {
			delete(merged.Lists, id)
		}
	}
	if len(conflicts) > 0 {
		out.notice = playlistImportSyncConflictNotice(conflicts)
	}
	finalAfter, cloudHas := batch.After, remoteRaw
	if !playlistImportExtraSame(merged, remoteRaw) {
		merged.UpdatedAt = time.Now().Unix()
		payload, perr := cloud.EncodePlaylistImportExtra(merged)
		if perr == nil && len(payload) <= playlistImportSyncPayloadLimit &&
			cloud.ValidateExtra(cloud.ExtraItem{Kind: playlistImportExtraKind, Payload: payload}) == nil {
			batch2, ok2, err2 := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: batch.After, Items: []cloud.ExtraItem{{
				Kind: playlistImportExtraKind, UpdatedAt: merged.UpdatedAt, Payload: payload,
				Clear: len(remoteRaw.Lists) > 0 && len(merged.Lists) == 0,
			}}})
			if errors.Is(err2, cloud.ErrUnauthorized) {
				out.authErr = err2
				return out
			}
			if err2 == nil && ok2 {
				finalAfter = batch2.After
				// Another device may have been first: then this is its content, not ours.
				cloudHas = merged
				if dec2 := playlistImportExtraFromItems(batch2.Items); dec2 != nil {
					cloudHas = *dec2
				}
				remote = playlistImportExtraForReplica(cloudHas, plan.r)
			} else {
				out.notice = playlistImportExchangeNotice(ok2, err2)
				out.remote = remote
				return out
			}
		} else if perr == nil && len(payload) > playlistImportSyncPayloadLimit {
			out.notice = playlistImportSyncNoticeOversize
			out.remote = remote
			return out
		} else {
			out.notice = playlistImportSyncNoticeEncodeFailed
			out.remote = remote
			return out
		}
	}
	for id := range cloudHas.Lists {
		if !arrived(id) {
			out.early = append(out.early, id)
		}
	}
	out.remote = remote
	out.nextAfter = finalAfter
	out.updateCursor = true
	return out
}

// playlistImportSyncCommit 在写入协程里落地：先写/清提示，再应用远端清单。
func playlistImportSyncCommit(db *sql.DB, plan *syncPlan, out playlistImportSyncOutcome, lists []model.Playlist) ([]model.Playlist, bool) {
	if plan == nil || plan.r == nil || !out.attempted || out.authErr != nil {
		return lists, false
	}
	if out.noChange {
		if out.updateCursor {
			if curAfter := readPlaylistImportCursor(db).after; out.nextAfter > curAfter {
				updatePlaylistImportCursorAfter(db, out.nextAfter)
			}
		}
		return lists, false
	}
	before := playlistImportSyncNotice(db)
	if out.notice != "" {
		playlistImportSyncSetNotice(db, out.notice)
	} else {
		playlistImportSyncClearNotice(db)
	}
	noticeChanged := playlistImportSyncNotice(db) != before
	was, wasErr := playlistImportExtraLocal(db, plan.r)
	newLists, applied, err := applyPlaylistImportExtra(db, plan.r, out.remote)
	if out.updateCursor && err == nil {
		if freshLocal, lErr := playlistImportExtraLocal(db, plan.r); lErr == nil {
			hash := playlistImportExtraHash(freshLocal)
			if wasErr != nil || playlistImportExtraHash(was) != out.localHash || playlistImportWaits(freshLocal, out.remote) {
				hash = "" // the cloud lacks something from here: compare again next time
			}
			savePlaylistImportCursor(db, plan.device.Library, out.nextAfter, hash, out.early)
		}
	}
	if err != nil || !applied {
		return lists, noticeChanged
	}
	return newLists, true
}

// playlistImportWaits reports whether local has a manifest that the cloud has
// not, or has only in an older revision. Conflicts at one revision stay as they are.
func playlistImportWaits(local, remote cloud.PlaylistImportExtra) bool {
	for id, li := range local.Lists {
		if there, ok := remote.Lists[id]; !ok || li.Rev > there.Rev {
			return true
		}
	}
	return false
}

// syncPlaylistImportExtras 是同步组合：快照 → 网络 → 提交。给同步调用方
// （syncLibraryCtx / switchLibraryCtx 及测试）用；写入协程走异步三段式，
// 网络不在写入协程里。
func syncPlaylistImportExtras(parent context.Context, db *sql.DB, plan *syncPlan, lists []model.Playlist) ([]model.Playlist, error) {
	snap, ok := playlistImportSyncSnapshotWithCursor(db, plan)
	if !ok {
		return lists, nil
	}
	out := playlistImportSyncNetworkWithCursor(parent, plan, snap)
	nl, _ := playlistImportSyncCommit(db, plan, out, lists)
	return nl, out.authErr
}

func playlistImportEntriesFromCloud(li cloud.PlaylistImportList) []playlistimport.Entry {
	out := make([]playlistimport.Entry, 0, len(li.Entries))
	for i, e := range li.Entries {
		out = append(out, playlistimport.Entry{Pos: i + 1, Title: e.Title, Artists: e.Artists, Album: e.Album,
			DurationMS: e.DurationMS, SourceID: e.SourceID, SourceKey: e.SourceKey})
	}
	return out
}

// playlistImportInstallRemoteListTx 把远端清单装到一张原本没有 playlist_import
// 行的本地歌单上：建 import 行，再按 playlistImportApplyRemoteListTx 关联条目。
func playlistImportInstallRemoteListTx(tx *sql.Tx, local int64, li cloud.PlaylistImportList) error {
	if _, err := tx.Exec(`INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at,sync_rev,sync_hash) VALUES(?,?,?,?,?,?,?)`,
		local, li.Kind, li.Platform, li.OriginID, time.Now().Unix(), li.Rev, li.Hash); err != nil {
		return err
	}
	return playlistImportApplyRemoteListTx(tx, local, li)
}

// playlistImportApplyRemoteListTx 应用一份修订号更高的远端清单。歌单里有哪些
// 歌、按什么顺序，以已经合并好的歌单为准；清单只提供每个条目的原始身份与
// 重复次数。清单里有而歌单里没有的条目是被用户移除过的，记为不在歌单里；
// 歌单里有而清单里没有的是手动加的，原样保留。对齐上的旧行保留 status/
// locked/chosen/manual 与旧候选；被锁定/人工选过、仍在歌单里但不在远端新
// 列表里的旧行保留在末尾。重建后写 sync_rev/hash。
func playlistImportApplyRemoteListTx(tx *sql.Tx, local int64, li cloud.PlaylistImportList) error {
	old, err := readPlaylistImportRows(tx, local)
	if err != nil {
		return err
	}
	oldCands, err := readPlaylistImportCandidates(tx, local)
	if err != nil {
		return err
	}
	stored, err := readPlaylistImportStoredTx(tx, local)
	if err != nil {
		return err
	}
	pool := newPlaylistImportPool(stored)
	at := pool.linkRows(old)
	entries := playlistImportEntriesFromCloud(li)
	align := playlistImportAlignLive(old, func(i int) bool { return at[i] >= 0 }, entries)
	rows := make([]playlistImportRow, 0, len(entries))
	cands := make([][]playlistImportCandidate, 0, len(entries))
	held := make([]int, 0, len(entries)) // 每个条目在 stored 里的下标
	used := make([]bool, len(old))
	for i, e := range entries {
		var from *playlistImportRow
		var cs []playlistImportCandidate
		j := -1
		if k := align[i]; k >= 0 {
			from, cs, j = &old[k], oldCands[old[k].Pos], at[k]
			used[k] = true
		}
		r := playlistImportRowFor(e, from)
		if j >= 0 && r.trackKey() != stored[j].key {
			pool.used[j] = false // 占位曲的原始身份变了，重新找
			j = -1
		}
		rows, cands, held = append(rows, r), append(cands, cs), append(held, j)
	}
	for i, r := range old {
		if used[i] || at[i] < 0 {
			continue
		}
		if r.Locked || r.Manual {
			rows, cands, held = append(rows, r), append(cands, oldCands[r.Pos]), append(held, at[i])
		} else {
			pool.used[at[i]] = false
		}
	}
	for i := range entries {
		if held[i] < 0 {
			if held[i] = pool.takeKey(playlistImportPlaceholderKey(entries[i])); held[i] >= 0 && rows[i].ChosenSourceKey != "" {
				rows[i].Status, rows[i].ChosenSourceID, rows[i].ChosenSourceKey, rows[i].Playable = playlistImportUnmatched, "", "", false
			}
		}
	}
	for i := range entries {
		if held[i] < 0 {
			if held[i] = pool.takeSong(entries[i]); held[i] >= 0 {
				rows[i].adopt(stored[held[i]].track())
			}
		}
	}
	// 云端歌单不能重复同一首，重复的条目只在清单里：照已在歌单里的那份补上，
	// 放在清单中前一个条目之后。
	same := map[string]int{}
	for i := range entries {
		if k := playlistImportPlaceholderKey(entries[i]); held[i] >= 0 {
			if _, ok := same[k]; !ok {
				same[k] = i
			}
		}
	}
	rowOf := make([]int, len(stored))
	for j := range rowOf {
		rowOf[j] = -1
	}
	behind := map[int][]playlistImportItem{}
	anchor := -1
	for i := range rows {
		if j := held[i]; j >= 0 {
			rowOf[j], anchor = i, j
			continue
		}
		if i >= len(entries) || align[i] >= 0 {
			continue
		}
		if first, ok := same[playlistImportPlaceholderKey(entries[i])]; ok {
			src := stored[held[first]]
			rows[i].Status, rows[i].Playable = rows[first].Status, rows[first].Playable
			rows[i].ChosenSourceID, rows[i].ChosenSourceKey = rows[first].ChosenSourceID, rows[first].ChosenSourceKey
			cands[i] = cands[first]
			behind[anchor] = append(behind[anchor], playlistImportItem{key: src.key, raw: src.raw, row: i})
		}
	}
	items := append(make([]playlistImportItem, 0, len(stored)), behind[-1]...)
	// 云端歌单没有重复的歌，多出来的那份只能来自旧清单：新清单不再重复，就去掉。
	extra := make([]bool, len(stored))
	for i, r := range old {
		if j := at[i]; j >= 0 && !used[i] && !r.Locked && !r.Manual && rowOf[j] < 0 {
			extra[j] = slices.ContainsFunc(held, func(h int) bool { return h >= 0 && stored[h].key == stored[j].key })
		}
	}
	for j := range stored {
		if extra[j] {
			continue
		}
		items = append(append(items, playlistImportItem{key: stored[j].key, raw: stored[j].raw, row: rowOf[j]}), behind[j]...)
	}
	for n, it := range items {
		// 从云端来的占位曲看着像可播的歌，换成本机的占位写法。
		if it.row >= 0 && rows[it.row].ChosenSourceKey == "" {
			if items[n], err = playlistImportTrackItem(playlistImportPlaceholder(rows[it.row].entry()), it.row); err != nil {
				return err
			}
		}
	}
	if err := playlistImportWriteTx(tx, local, items, rows, cands); err != nil {
		return err
	}
	after, err := playlistImportListOfTx(tx, local)
	if err != nil {
		return err
	}
	h := playlistImportListHash(after)
	rev := li.Rev
	if h != playlistImportListEffectiveHash(li) {
		// 保留了远端清单没有的本地锁定/人工条目，本地内容是一次新修订。
		rev = li.Rev + 1
	}
	return playlistImportSetSyncManifestTx(tx, local, rev, h)
}

// applyPlaylistImportExtra 把远端导入清单落到本地 DB。本地没有 playlist_import
// 行的歌单照旧建行（写 rev/hash）；本地已有行且 remote.Rev > 本地 rev 时，
// 按 playlistImportAlign 对齐旧行（保留锁定、人工选择、候选）后重建。远端
// rev 相等或更低就跳过——旧清单不会把新内容回退。
func applyPlaylistImportExtra(db *sql.DB, r *replica, extra cloud.PlaylistImportExtra) ([]model.Playlist, bool, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	applied := false
	for listID, li := range extra.Lists {
		l := r.Lists[listID]
		if l == nil || l.Deleted || l.Local <= 0 {
			continue
		}
		local := l.Local
		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM playlists WHERE id=?", local).Scan(&exists); err != nil {
			return nil, false, err
		}
		if exists == 0 {
			continue
		}
		rev, _, err := playlistImportManifestOf(tx, local)
		if err != nil {
			return nil, false, err
		}
		yes, err := playlistImportIsImported(tx, local)
		if err != nil {
			return nil, false, err
		}
		if yes {
			if li.Rev <= rev {
				continue
			}
			if err := playlistImportApplyRemoteListTx(tx, local, li); err != nil {
				return nil, false, err
			}
			applied = true
			continue
		}
		if err := playlistImportInstallRemoteListTx(tx, local, li); err != nil {
			return nil, false, err
		}
		applied = true
	}
	if !applied {
		return nil, false, nil
	}
	newLists, err := libraryRows(tx, 0)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return newLists, true, nil
}
