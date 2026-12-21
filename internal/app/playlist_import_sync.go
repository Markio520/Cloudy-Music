package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// playlistImportExtraKind 是私人云 extras 通道里携带“导入清单”的 kind。
const playlistImportExtraKind = "playlist_import"

// playlistImportSyncPayloadLimit 是发送前编码后 payload 的硬上限，与
// privatecloud.ValidateExtra 的 256KiB 原始 payload 检查一致。超过就不发
// 本次导入清单（歌单本身的同步不受影响），并把一条持久提示写进
// playlist_import_sync_state 的 notice 里，方便恢复。
const playlistImportSyncPayloadLimit = 256 << 10

// playlistImportSyncStateNoticeKey 是 playlist_import_sync_state 里可读
// 提示的键。
const playlistImportSyncStateNoticeKey = "notice"

const (
	// 旧服务端不支持 extras 端点（404）或拒绝 playlist_import kind（400/error）。
	playlistImportSyncNoticeUnsupported = "旧版服务端不支持导入歌单清单同步（需要更新服务端）；普通歌单同步不受影响"
	// 编码后的清单超过 256KiB 上限：本次只同步歌单曲目，清单没有发出。
	playlistImportSyncNoticeOversize = "导入清单超过同步上限 256KiB，本次仅同步歌单曲目，未同步导入条目；可减少歌单项后重试，或等待后续版本支持"
	// 清单本身无法编码/未通过本地校验：同样是“只同步了歌单曲目”。
	playlistImportSyncNoticeEncodeFailed = "导入清单无法编码，本次仅同步歌单曲目，未同步导入条目；可重试或重新导入该歌单"
)

// Only an absent extension or a rejected kind suggests an older server.
// Transport failures can also return supported=false. Do not expose raw errors.
func playlistImportExchangeNotice(supported bool, err error) string {
	if (!supported && err == nil) || errors.Is(err, cloud.ErrInvalidChange) {
		return playlistImportSyncNoticeUnsupported
	}
	return "歌单已同步，导入清单同步失败。请检查网络和私人云状态后重试同步"
}

func playlistImportSyncTextOK(v string, max int) bool {
	if len(v) > max || !utf8.ValidString(v) || strings.Contains(v, "\\") {
		return false
	}
	t := strings.TrimSpace(v)
	if strings.HasPrefix(t, "/") || strings.HasPrefix(strings.ToLower(t), "file:/") {
		return false
	}
	if len(t) >= 2 && t[1] == ':' {
		c := t[0]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			return false
		}
	}
	return strings.IndexFunc(v, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)
	}) < 0
}

// playlistImportSyncKeyOK 只把能通过云端附加同步校验的原始来源键发出去：
// 其余（含路径/URL 记号）换成空，让对端按标题/歌手/专辑/时长的稳定哈希
// 重算占位身份（与本地 playlistImportPlaceholder 的结果一致）。
func playlistImportSyncKeyOK(source, key string) bool {
	if !playlistImportValidKey(source, key) {
		return false
	}
	return playlistImportSyncTextOK(source, 128) && playlistImportSyncTextOK(key, 512)
}

// playlistImportHashEntry / playlistImportHashList 是内容哈希的规范 JSON 形态：
// 固定字段与顺序，不含 Rev（修订号是元数据，不是内容）。
type playlistImportHashEntry struct {
	Pos        int      `json:"pos"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists"`
	Album      string   `json:"album"`
	DurationMS int64    `json:"durationMs"`
	SourceID   string   `json:"sourceId"`
	SourceKey  string   `json:"sourceKey"`
}

type playlistImportHashList struct {
	Kind     string                    `json:"kind"`
	Platform string                    `json:"platform"`
	OriginID string                    `json:"originId"`
	Entries  []playlistImportHashEntry `json:"entries"`
}

// playlistImportListHash 是导入清单内容哈希：sha256(规范 JSON) 的小写 hex。
// 输入必须是“线上形态”的清单（SourceID/SourceKey 已按 wire 规则过滤）。
func playlistImportListHash(li cloud.PlaylistImportList) string {
	entries := make([]playlistImportHashEntry, 0, len(li.Entries))
	for i, e := range li.Entries {
		pos := e.Pos
		if pos == 0 {
			pos = i + 1
		}
		arts := e.Artists
		if arts == nil {
			arts = []string{}
		}
		entries = append(entries, playlistImportHashEntry{Pos: pos, Title: e.Title, Artists: arts,
			Album: e.Album, DurationMS: e.DurationMS, SourceID: e.SourceID, SourceKey: e.SourceKey})
	}
	raw, _ := json.Marshal(playlistImportHashList{Kind: li.Kind, Platform: li.Platform,
		OriginID: li.OriginID, Entries: entries})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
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
	var out *cloud.PlaylistImportExtra
	for i := range items {
		if items[i].Kind != playlistImportExtraKind {
			continue
		}
		v, err := cloud.DecodePlaylistImportExtra(items[i].Payload)
		if err != nil {
			continue
		}
		cp := v
		out = &cp
	}
	return out
}

// playlistImportExtraForReplica 过滤掉 replica 里不存在的云端歌单（已删除
// 或没有本地映射的 list id）。本地构造清单时已经只用 replica 的映射，
// 远端清单也要在同一层过一遍。
func playlistImportExtraForReplica(v cloud.PlaylistImportExtra, r *replica) cloud.PlaylistImportExtra {
	out := cloud.PlaylistImportExtra{Lists: make(map[string]cloud.PlaylistImportList, len(v.Lists)), UpdatedAt: v.UpdatedAt}
	if r == nil {
		return out
	}
	for id, li := range v.Lists {
		if id == "likes" {
			continue
		}
		l := r.Lists[id]
		if l == nil || l.Deleted || l.Local <= 0 {
			continue
		}
		out.Lists[id] = li
	}
	return out
}

// playlistImportSyncConflict 是一条同修订号但内容哈希不同的冲突记录。
type playlistImportSyncConflict struct {
	ListID     string
	Rev        int64
	LocalHash  string
	RemoteHash string
}

func playlistImportListEffectiveHash(li cloud.PlaylistImportList) string {
	if li.Hash != "" {
		return li.Hash
	}
	return playlistImportListHash(li)
}

// playlistImportExtraMerge 按 cloud list id 逐条比修订号。返回值是“要上传给
// 服务器的清单”：
//   - remote.Rev > local.Rev -> 取 remote；
//   - remote.Rev < local.Rev -> 取 local（旧设备重发旧清单不会回退）；
//   - 相等且 hash 相同 -> 一致，取 local；
//   - 相等且 hash 不同 -> 冲突：上传结果保留服务器已有的那一项（remote），
//     本地副本不动（apply 因 rev 相等而跳过），因此不会两边来回覆盖服务器；
//     同时返回 conflict 记录供写提示。冲突解决靠用户明确重导形成更高 rev。
func playlistImportExtraMerge(local, remote cloud.PlaylistImportExtra) (cloud.PlaylistImportExtra, []playlistImportSyncConflict) {
	out := cloud.PlaylistImportExtra{Lists: make(map[string]cloud.PlaylistImportList, len(local.Lists)+len(remote.Lists)),
		UpdatedAt: local.UpdatedAt}
	var conflicts []playlistImportSyncConflict
	for id, l := range local.Lists {
		rl, ok := remote.Lists[id]
		if !ok {
			out.Lists[id] = l
			continue
		}
		lh, rh := playlistImportListEffectiveHash(l), playlistImportListEffectiveHash(rl)
		switch {
		case rl.Rev > l.Rev:
			out.Lists[id] = rl
		case rl.Rev < l.Rev:
			out.Lists[id] = l
		case lh == rh:
			out.Lists[id] = l
		default:
			// 未解决的冲突：保留服务器已有的项，不上传本地这一版（本地仍保留）。
			out.Lists[id] = rl
			conflicts = append(conflicts, playlistImportSyncConflict{ListID: id, Rev: l.Rev, LocalHash: lh, RemoteHash: rh})
		}
	}
	for id, rl := range remote.Lists {
		if _, ok := local.Lists[id]; !ok {
			out.Lists[id] = rl
		}
	}
	sort.Slice(conflicts, func(i, j int) bool { return conflicts[i].ListID < conflicts[j].ListID })
	return out, conflicts
}

func playlistImportExtraSame(a, b cloud.PlaylistImportExtra) bool {
	a.UpdatedAt, b.UpdatedAt = 0, 0
	ab, ea := json.Marshal(a)
	bb, eb := json.Marshal(b)
	return ea == nil && eb == nil && string(ab) == string(bb)
}

func playlistImportSyncConflictNotice(cs []playlistImportSyncConflict) string {
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ListID)
	}
	return "导入清单内容冲突（同一修订但内容不同），已保留本地清单，未覆盖远端：" + strings.Join(ids, ", ")
}

// playlistImportSyncSetNotice / playlistImportSyncNotice / playlistImportSyncClearNotice
// 读写 playlist_import_sync_state 里那一条可读的同步提示（key=notice）。
func playlistImportSyncSetNotice(db *sql.DB, msg string) {
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, playlistImportSyncStateNoticeKey, msg)
}

func playlistImportSyncNotice(db *sql.DB) string {
	var v string
	if err := db.QueryRow(`SELECT v FROM playlist_import_sync_state WHERE k=?`, playlistImportSyncStateNoticeKey).Scan(&v); err != nil {
		return ""
	}
	return v
}

func playlistImportSyncClearNotice(db *sql.DB) {
	_, _ = db.Exec(`DELETE FROM playlist_import_sync_state WHERE k=?`, playlistImportSyncStateNoticeKey)
}

// playlistImportSyncOutcome 是“只跑网络”的导入清单交换结果。DB 不在这一层
// 碰：写入协程只做快照与提交，网络在它之外完成，慢网不会挡住本地写库。
type playlistImportSyncOutcome struct {
	authErr error
	// remote 是按 replica 过滤后的远端清单（可直接应用）。
	remote cloud.PlaylistImportExtra
	// notice 是要写进 playlist_import_sync_state 的可读提示（空=清除）。
	notice string
	// attempted 说明这次真的发过请求（没有导入数据/未配对时为 false）。
	attempted bool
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

// playlistImportSyncNetwork 只做网络交换：拉取远端清单、按修订合并、需要时
// 上传本地清单，并给出该写的提示。它不读也不写数据库，可以安全地在写入
// 协程之外运行。
func playlistImportSyncNetwork(parent context.Context, plan *syncPlan, local cloud.PlaylistImportExtra) playlistImportSyncOutcome {
	out := playlistImportSyncOutcome{remote: cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}}
	if plan == nil || plan.r == nil || !plan.r.scope().allows(false) || plan.device.Token == "" {
		return out
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	out.attempted = true
	batch, supported, err := plan.device.ExchangeExtras(ctx, cloud.ExtrasBatch{After: 0})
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
	remoteRaw := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}
	if r := playlistImportExtraFromItems(batch.Items); r != nil {
		remoteRaw = *r
	}
	remote := playlistImportExtraForReplica(remoteRaw, plan.r)
	// Another device may publish a list after our playlist sync. Only a
	// confirmed deletion, never a missing local mapping, removes its manifest.
	merged, conflicts := playlistImportExtraMerge(local, remoteRaw)
	for id := range remoteRaw.Lists {
		if l := plan.r.Lists[id]; l != nil && l.Deleted {
			delete(merged.Lists, id)
		}
	}
	if len(conflicts) > 0 {
		out.notice = playlistImportSyncConflictNotice(conflicts)
	}
	if !playlistImportExtraSame(merged, remoteRaw) {
		merged.UpdatedAt = time.Now().Unix()
		payload, perr := cloud.EncodePlaylistImportExtra(merged)
		if perr == nil && len(payload) <= playlistImportSyncPayloadLimit &&
			cloud.ValidateExtra(cloud.ExtraItem{Kind: playlistImportExtraKind, Payload: payload}) == nil {
			batch2, ok2, err2 := plan.device.ExchangeExtras(ctx, cloud.ExtrasBatch{After: batch.After, Items: []cloud.ExtraItem{{
				Kind: playlistImportExtraKind, UpdatedAt: merged.UpdatedAt, Payload: payload,
				Clear: len(remoteRaw.Lists) > 0 && len(merged.Lists) == 0,
			}}})
			if errors.Is(err2, cloud.ErrUnauthorized) {
				out.authErr = err2
				return out
			}
			if err2 == nil && ok2 {
				if r := playlistImportExtraFromItems(batch2.Items); r != nil {
					remote = playlistImportExtraForReplica(*r, plan.r)
				} else {
					remote = playlistImportExtraForReplica(merged, plan.r)
				}
			} else {
				// 旧服务端会先让空的 /v1/extras 通过（200），只有带上 playlist_import
				// 这一项时才 400/404 拒绝。这条拒绝必须变成可读提示，不能吞掉。
				out.notice = playlistImportExchangeNotice(ok2, err2)
			}
		} else if perr == nil && len(payload) > playlistImportSyncPayloadLimit {
			out.notice = playlistImportSyncNoticeOversize
		} else {
			out.notice = playlistImportSyncNoticeEncodeFailed
		}
	}
	out.remote = remote
	return out
}

// playlistImportSyncCommit 在写入协程里落地：先写/清提示，再应用远端清单。
func playlistImportSyncCommit(db *sql.DB, plan *syncPlan, out playlistImportSyncOutcome, lists []model.Playlist) ([]model.Playlist, bool) {
	if plan == nil || plan.r == nil || !out.attempted || out.authErr != nil {
		return lists, false
	}
	before := playlistImportSyncNotice(db)
	if out.notice != "" {
		playlistImportSyncSetNotice(db, out.notice)
	} else {
		playlistImportSyncClearNotice(db)
	}
	noticeChanged := playlistImportSyncNotice(db) != before
	newLists, applied, err := applyPlaylistImportExtra(db, plan.r, out.remote)
	if err != nil || !applied {
		return lists, noticeChanged
	}
	return newLists, true
}

// syncPlaylistImportExtras 是同步组合：快照 → 网络 → 提交。给同步调用方
// （syncLibraryCtx / switchLibraryCtx 及测试）用；写入协程走异步三段式，
// 网络不在写入协程里。
func syncPlaylistImportExtras(parent context.Context, db *sql.DB, plan *syncPlan, lists []model.Playlist) ([]model.Playlist, error) {
	local, ok := playlistImportSyncSnapshot(db, plan)
	if !ok {
		return lists, nil
	}
	out := playlistImportSyncNetwork(parent, plan, local)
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
// 行的本地歌单上：建 import 行（写 rev/hash）并按远端顺序重建 entries 与
// playlist_import_entries（全部 unmatched）。
func playlistImportInstallRemoteListTx(tx *sql.Tx, local int64, li cloud.PlaylistImportList) error {
	if _, err := tx.Exec(`INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at,sync_rev,sync_hash) VALUES(?,?,?,?,?,?,?)`,
		local, li.Kind, li.Platform, li.OriginID, time.Now().Unix(), li.Rev, li.Hash); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM entries WHERE playlist=?", local); err != nil {
		return err
	}
	targets := make([]playlistImportRebuildTarget, 0, len(li.Entries))
	for _, e := range playlistImportEntriesFromCloud(li) {
		targets = append(targets, playlistImportRebuildTarget{Entry: e})
	}
	if err := playlistImportRebuildTx(tx, local, targets, nil); err != nil {
		return err
	}
	after, err := playlistImportListOfTx(tx, local)
	if err != nil {
		return err
	}
	return playlistImportSetSyncManifestTx(tx, local, li.Rev, playlistImportListHash(after))
}

// playlistImportApplyRemoteListTx 应用一份修订号更高的远端清单：用
// playlistImportAlign 把远端 entries 与本地旧行对齐，对齐上的旧行保留
// status/locked/chosen/manual 与旧候选，未对齐的新行是 unmatched；被锁定/
// 人工选过但不在远端新列表里的旧行仍保留在末尾。重建后写 sync_rev/hash。
func playlistImportApplyRemoteListTx(tx *sql.Tx, local int64, li cloud.PlaylistImportList) error {
	oldRows, err := readPlaylistImportRows(tx, local)
	if err != nil {
		return err
	}
	oldCands, err := readPlaylistImportCandidates(tx, local)
	if err != nil {
		return err
	}
	entries := playlistImportEntriesFromCloud(li)
	align := playlistImportAlign(oldRows, entries)
	targets := make([]playlistImportRebuildTarget, 0, len(entries)+len(oldRows))
	used := make([]bool, len(oldRows))
	for i, e := range entries {
		t := playlistImportRebuildTarget{Entry: e}
		if idx := align[i]; idx >= 0 && idx < len(oldRows) {
			rr := oldRows[idx]
			t.Old = &rr
			used[idx] = true
		}
		targets = append(targets, t)
	}
	for i, r := range oldRows {
		if used[i] {
			continue
		}
		if r.Locked || r.Manual || r.ChosenSourceKey != "" {
			rr := r
			targets = append(targets, playlistImportRebuildTarget{Entry: playlistimport.Entry{
				Title: r.Title, Artists: r.Artists, Album: r.Album, DurationMS: r.DurationMS,
				SourceID: r.SourceID, SourceKey: r.SourceKey,
			}, Old: &rr})
		}
	}
	if err := playlistImportRebuildTx(tx, local, targets, oldCands); err != nil {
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
