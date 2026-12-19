package app

import (
	"context"
	"database/sql"
	"encoding/json"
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
// 本次导入清单（歌单本身的同步不受影响）。
const playlistImportSyncPayloadLimit = 256 << 10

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
	rows, err := tx.Query("SELECT playlist,kind,platform,origin_id FROM playlist_import ORDER BY playlist")
	if err != nil {
		return out, err
	}
	type meta struct {
		playlist int64
		kind     string
		platform string
		originID string
	}
	var metas []meta
	for rows.Next() {
		var m meta
		if err := rows.Scan(&m.playlist, &m.kind, &m.platform, &m.originID); err != nil {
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
		entries := make([]cloud.PlaylistImportEntry, 0, len(prs))
		for _, pr := range prs {
			e := cloud.PlaylistImportEntry{Pos: pr.Pos, Title: pr.Title, Artists: pr.Artists,
				Album: pr.Album, DurationMS: pr.DurationMS}
			if playlistImportSyncKeyOK(pr.SourceID, pr.SourceKey) {
				e.SourceID, e.SourceKey = pr.SourceID, pr.SourceKey
			}
			entries = append(entries, e)
		}
		out.Lists[cloudID] = cloud.PlaylistImportList{Kind: m.kind, Platform: m.platform,
			OriginID: m.originID, Entries: entries}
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

// playlistImportExtraMerge 本地优先，远端独有的歌单清单保留。
func playlistImportExtraMerge(local, remote cloud.PlaylistImportExtra) cloud.PlaylistImportExtra {
	out := cloud.PlaylistImportExtra{Lists: make(map[string]cloud.PlaylistImportList, len(local.Lists)+len(remote.Lists)),
		UpdatedAt: local.UpdatedAt}
	for id, l := range local.Lists {
		out.Lists[id] = l
	}
	for id, l := range remote.Lists {
		if _, ok := out.Lists[id]; !ok {
			out.Lists[id] = l
		}
	}
	return out
}

func playlistImportExtraSame(a, b cloud.PlaylistImportExtra) bool {
	a.UpdatedAt, b.UpdatedAt = 0, 0
	ab, ea := json.Marshal(a)
	bb, eb := json.Marshal(b)
	return ea == nil && eb == nil && string(ab) == string(bb)
}

// syncPlaylistImportExtras 在 commitSyncPlan 之后做一次导入清单交换。
// 网络在事务外；老服务端（不支持 extras，或 400 未知 kind）出错就忽略，
// 不阻塞歌单本身已经完成的同步。返回更新后的 lists（应用了远端清单时）。
func syncPlaylistImportExtras(parent context.Context, db *sql.DB, plan *syncPlan, lists []model.Playlist) []model.Playlist {
	if plan == nil || plan.r == nil || plan.device.Token == "" {
		return lists
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	local, err := playlistImportExtraLocal(db, plan.r)
	if err != nil {
		return lists
	}
	out, supported, err := plan.device.ExchangeExtras(ctx, cloud.ExtrasBatch{After: 0})
	if err != nil || !supported {
		return lists
	}
	remote := playlistImportExtraFromItems(out.Items)
	merged := local
	if remote != nil {
		merged = playlistImportExtraMerge(local, *remote)
	}
	if len(merged.Lists) > 0 && (remote == nil || !playlistImportExtraSame(merged, *remote)) {
		merged.UpdatedAt = time.Now().Unix()
		payload, perr := cloud.EncodePlaylistImportExtra(merged)
		if perr == nil && len(payload) <= playlistImportSyncPayloadLimit &&
			cloud.ValidateExtra(cloud.ExtraItem{Kind: playlistImportExtraKind, Payload: payload}) == nil {
			out2, ok2, err2 := plan.device.ExchangeExtras(ctx, cloud.ExtrasBatch{After: out.After, Items: []cloud.ExtraItem{{
				Kind: playlistImportExtraKind, UpdatedAt: merged.UpdatedAt, Payload: payload,
			}}})
			if err2 == nil && ok2 {
				if r := playlistImportExtraFromItems(out2.Items); r != nil {
					remote = r
				} else {
					remote = &merged
				}
			}
		}
	}
	if remote == nil {
		return lists
	}
	newLists, applied, err := applyPlaylistImportExtra(db, plan.r, *remote)
	if err != nil || !applied {
		return lists
	}
	return newLists
}

// applyPlaylistImportExtra 把远端导入清单落到本地 DB：只对本地还没有
// playlist_import 行的歌单做（已有导入数据的状态、锁定与人工改选不动）。
// 清单顺序整份重写该歌单的 entries（含重复），并建立同序的
// playlist_import_entries 行（status=unmatched, locked=0, playable=0）。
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
		yes, err := playlistImportIsImported(tx, local)
		if err != nil {
			return nil, false, err
		}
		if yes {
			continue
		}
		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM playlists WHERE id=?", local).Scan(&exists); err != nil {
			return nil, false, err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at) VALUES(?,?,?,?,?)`,
			local, li.Kind, li.Platform, li.OriginID, time.Now().Unix()); err != nil {
			return nil, false, err
		}
		if _, err := tx.Exec("DELETE FROM entries WHERE playlist=?", local); err != nil {
			return nil, false, err
		}
		if _, err := tx.Exec("DELETE FROM playlist_import_candidates WHERE playlist=?", local); err != nil {
			return nil, false, err
		}
		for i, e := range li.Entries {
			ent := playlistimport.Entry{Pos: i + 1, Title: e.Title, Artists: e.Artists, Album: e.Album,
				DurationMS: e.DurationMS, SourceID: e.SourceID, SourceKey: e.SourceKey}
			tr := playlistImportPlaceholder(ent)
			raw, err := json.Marshal(persistentTrack(tr))
			if err != nil {
				return nil, false, err
			}
			res, err := tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,1)",
				local, historyKey(&tr), raw)
			if err != nil {
				return nil, false, err
			}
			seq, err := res.LastInsertId()
			if err != nil {
				return nil, false, err
			}
			artists, _ := json.Marshal(e.Artists)
			if _, err := tx.Exec(`INSERT INTO playlist_import_entries
				(playlist,pos,entry_seq,title,artists,album,duration_ms,source_id,source_key,status,locked,playable)
				VALUES(?,?,?,?,?,?,?,?,?,?,0,0)`,
				local, i+1, seq, e.Title, string(artists), e.Album, e.DurationMS, e.SourceID, e.SourceKey,
				playlistImportUnmatched); err != nil {
				return nil, false, err
			}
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
