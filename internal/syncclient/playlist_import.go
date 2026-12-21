package syncclient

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

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const (
	// PlaylistImportExtraKind is the private-cloud extras kind carrying
	// imported playlist manifests.
	PlaylistImportExtraKind = "playlist_import"
	// PlaylistImportPayloadLimit matches privatecloud.ValidateExtra's 256KiB cap.
	PlaylistImportPayloadLimit = 256 << 10
	// PlaylistImportNoticeKey is the key stored in playlist_import_sync_state.
	PlaylistImportNoticeKey = "notice"

	PlaylistImportNoticeUnsupported  = "旧版服务端不支持导入歌单清单同步（需要更新服务端）；普通歌单同步不受影响"
	PlaylistImportNoticeOversize     = "导入清单超过同步上限 256KiB，本次仅同步歌单曲目，未同步导入条目；可减少歌单项后重试，或等待后续版本支持"
	PlaylistImportNoticeEncodeFailed = "导入清单无法编码，本次仅同步歌单曲目，未同步导入条目；可重试或重新导入该歌单"
)

// PlaylistImportExchangeNotice maps an extras exchange failure into a
// user-facing notice without leaking raw transport errors.
func PlaylistImportExchangeNotice(supported bool, err error) string {
	if (!supported && err == nil) || errors.Is(err, cloud.ErrInvalidChange) {
		return PlaylistImportNoticeUnsupported
	}
	return "歌单已同步，导入清单同步失败。请检查网络和私人云状态后重试同步"
}

// PlaylistImportSyncTextOK checks whether v is safe to transmit in a playlist
// import manifest (no control/bidi chars, no filesystem paths or file: URLs).
func PlaylistImportSyncTextOK(v string, max int) bool {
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

// PlaylistImportListHash computes the canonical content SHA-256 hex digest of
// a wire-form PlaylistImportList (excluding Rev/Hash metadata).
func PlaylistImportListHash(li cloud.PlaylistImportList) string {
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

// PlaylistImportListEffectiveHash returns li.Hash when present or computes it.
func PlaylistImportListEffectiveHash(li cloud.PlaylistImportList) string {
	if li.Hash != "" {
		return li.Hash
	}
	return PlaylistImportListHash(li)
}

// PlaylistImportExtraFromItems decodes the last valid playlist_import extra in items.
func PlaylistImportExtraFromItems(items []cloud.ExtraItem) *cloud.PlaylistImportExtra {
	var out *cloud.PlaylistImportExtra
	for i := range items {
		if items[i].Kind != PlaylistImportExtraKind {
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

// PlaylistImportExtraForReplica filters v to non-deleted lists mapped in r.
func PlaylistImportExtraForReplica(v cloud.PlaylistImportExtra, r *Replica) cloud.PlaylistImportExtra {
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

// PlaylistImportConflict records a same-revision, different-hash manifest conflict.
type PlaylistImportConflict struct {
	ListID     string
	Rev        int64
	LocalHash  string
	RemoteHash string
}

// PlaylistImportExtraMerge merges local and remote manifests by per-list Rev.
// Same-Rev hash conflicts preserve the remote entry in the upload payload so
// peers never ping-pong overwrites, and report the conflict for user notice.
func PlaylistImportExtraMerge(local, remote cloud.PlaylistImportExtra) (cloud.PlaylistImportExtra, []PlaylistImportConflict) {
	out := cloud.PlaylistImportExtra{
		Lists:     make(map[string]cloud.PlaylistImportList, len(local.Lists)+len(remote.Lists)),
		UpdatedAt: local.UpdatedAt,
	}
	var conflicts []PlaylistImportConflict
	for id, l := range local.Lists {
		rl, ok := remote.Lists[id]
		if !ok {
			out.Lists[id] = l
			continue
		}
		lh, rh := PlaylistImportListEffectiveHash(l), PlaylistImportListEffectiveHash(rl)
		switch {
		case rl.Rev > l.Rev:
			out.Lists[id] = rl
		case rl.Rev < l.Rev:
			out.Lists[id] = l
		case lh == rh:
			out.Lists[id] = l
		default:
			out.Lists[id] = rl
			conflicts = append(conflicts, PlaylistImportConflict{ListID: id, Rev: l.Rev, LocalHash: lh, RemoteHash: rh})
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

// PlaylistImportExtraSame compares two manifests ignoring UpdatedAt.
func PlaylistImportExtraSame(a, b cloud.PlaylistImportExtra) bool {
	a.UpdatedAt, b.UpdatedAt = 0, 0
	ab, ea := json.Marshal(a)
	bb, eb := json.Marshal(b)
	return ea == nil && eb == nil && string(ab) == string(bb)
}

// PlaylistImportConflictNotice formats a user-facing notice for manifest conflicts.
func PlaylistImportConflictNotice(cs []PlaylistImportConflict) string {
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ListID)
	}
	return "导入清单内容冲突（同一修订但内容不同），已保留本地清单，未覆盖远端：" + strings.Join(ids, ", ")
}

// SetPlaylistImportSyncNotice persists a readable notice in playlist_import_sync_state.
func SetPlaylistImportSyncNotice(db *sql.DB, msg string) {
	_, _ = db.Exec(`INSERT OR REPLACE INTO playlist_import_sync_state(k,v) VALUES(?,?)`, PlaylistImportNoticeKey, msg)
}

// PlaylistImportSyncNotice reads the persisted notice from playlist_import_sync_state.
func PlaylistImportSyncNotice(db *sql.DB) string {
	var v string
	if err := db.QueryRow(`SELECT v FROM playlist_import_sync_state WHERE k=?`, PlaylistImportNoticeKey).Scan(&v); err != nil {
		return ""
	}
	return v
}

// ClearPlaylistImportSyncNotice removes the persisted notice from playlist_import_sync_state.
func ClearPlaylistImportSyncNotice(db *sql.DB) {
	_, _ = db.Exec(`DELETE FROM playlist_import_sync_state WHERE k=?`, PlaylistImportNoticeKey)
}

// PlaylistImportSyncOutcome holds the network-only exchange result for
// imported playlist manifests.
type PlaylistImportSyncOutcome struct {
	AuthErr   error
	Remote    cloud.PlaylistImportExtra
	Notice    string
	Attempted bool
}

// PlaylistImportSyncNetwork performs the network-only manifest exchange
// (pull, revision merge, optional push) without touching SQLite.
func PlaylistImportSyncNetwork(parent context.Context, d cloud.Device, r *Replica, local cloud.PlaylistImportExtra) PlaylistImportSyncOutcome {
	out := PlaylistImportSyncOutcome{Remote: cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}}
	if r == nil || !r.ScopeChoice().Allows(false) || d.Token == "" {
		return out
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	out.Attempted = true
	batch, supported, err := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: 0})
	if errors.Is(err, cloud.ErrUnauthorized) {
		out.AuthErr = err
		return out
	}
	if err != nil || !supported {
		if len(local.Lists) > 0 {
			out.Notice = PlaylistImportExchangeNotice(supported, err)
		}
		return out
	}
	remoteRaw := cloud.PlaylistImportExtra{Lists: map[string]cloud.PlaylistImportList{}}
	if dec := PlaylistImportExtraFromItems(batch.Items); dec != nil {
		remoteRaw = *dec
	}
	remote := PlaylistImportExtraForReplica(remoteRaw, r)
	merged, conflicts := PlaylistImportExtraMerge(local, remoteRaw)
	for id := range remoteRaw.Lists {
		if l := r.Lists[id]; l != nil && l.Deleted {
			delete(merged.Lists, id)
		}
	}
	if len(conflicts) > 0 {
		out.Notice = PlaylistImportConflictNotice(conflicts)
	}
	if !PlaylistImportExtraSame(merged, remoteRaw) {
		merged.UpdatedAt = time.Now().Unix()
		payload, perr := cloud.EncodePlaylistImportExtra(merged)
		if perr == nil && len(payload) <= PlaylistImportPayloadLimit &&
			cloud.ValidateExtra(cloud.ExtraItem{Kind: PlaylistImportExtraKind, Payload: payload}) == nil {
			batch2, ok2, err2 := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: batch.After, Items: []cloud.ExtraItem{{
				Kind: PlaylistImportExtraKind, UpdatedAt: merged.UpdatedAt, Payload: payload,
				Clear: len(remoteRaw.Lists) > 0 && len(merged.Lists) == 0,
			}}})
			if errors.Is(err2, cloud.ErrUnauthorized) {
				out.AuthErr = err2
				return out
			}
			if err2 == nil && ok2 {
				if dec := PlaylistImportExtraFromItems(batch2.Items); dec != nil {
					remote = PlaylistImportExtraForReplica(*dec, r)
				} else {
					remote = PlaylistImportExtraForReplica(merged, r)
				}
			} else {
				out.Notice = PlaylistImportExchangeNotice(ok2, err2)
			}
		} else if perr == nil && len(payload) > PlaylistImportPayloadLimit {
			out.Notice = PlaylistImportNoticeOversize
		} else {
			out.Notice = PlaylistImportNoticeEncodeFailed
		}
	}
	out.Remote = remote
	return out
}
