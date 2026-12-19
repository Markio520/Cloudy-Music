package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// librarySchemaVersion 是持久化音乐库身份方案的版本，存放在 SQLite 的
// PRAGMA user_version 中。版本 2 把 track_key 从 "id/program" 数字改为稳定
// 来源身份（sourceId + key）；版本 3 清理旧 entries.track 里遗留的临时
// 封面签名（Album.PicURL）。版本 4 把 entries 的 UNIQUE(playlist, track_key)
// 换成 imported 列 + 部分唯一索引（普通歌单仍去重，导入歌单的重复条目不再
// 被静默丢弃），并新增 playlist_import* 三张表。版本 5 给 playlist_import
// 加上 sync_rev / sync_hash（按歌单修订号 + 内容哈希）与
// playlist_import_sync_state 状态表。
const librarySchemaVersion = 5

// libraryMigrationHook 是包内测试用的失败注入钩子：封面清理事务每改完一行
// 就调用一次，返回错误即回滚整个事务。正常运行时为 nil。
var libraryMigrationHook func() error

// libraryImportMigrationHook 是版本 4 的 entries 表重建钩子的测试注入点。
var libraryImportMigrationHook func() error

// libraryMigrationBackup 正常实现是 VACUUM INTO。测试可替换它来验证备份
// 失败时不会开始事务。
var libraryMigrationBackup = func(db *sql.DB, target string) error {
	_, err := db.Exec("VACUUM INTO ?", target)
	return err
}

// Check before initializing any tables, including on the worker startup path.
func libraryVersion(db *sql.DB) (int, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version != 0 && version != 2 && version != 3 && version != 4 && version != librarySchemaVersion {
		return 0, fmt.Errorf("不支持的本地音乐库版本 %d", version)
	}
	return version, nil
}

// V3 databases written by older builds may still contain signed covers in
// fields such as picURL. No schema change is needed to finish the cleanup.
func migrateLibrary(db *sql.DB, path string) (string, error) {
	version, err := libraryVersion(db)
	if err != nil {
		return "", err
	}
	if version == librarySchemaVersion {
		dirty, err := hasTemporaryCovers(db)
		if err != nil || !dirty {
			return "", err
		}
	}
	var entries int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries").Scan(&entries); err != nil {
		return "", err
	}
	if entries == 0 {
		if version < librarySchemaVersion {
			tx, err := db.Begin()
			if err != nil {
				return "", err
			}
			defer tx.Rollback()
			if err := migratePlaylistImportSchema(tx); err != nil {
				return "", err
			}
			if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion)); err != nil {
				return "", err
			}
			if err := tx.Commit(); err != nil {
				return "", err
			}
			return "", nil
		}
		_, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion))
		return "", err
	}
	backup := path + ".pre-v4-backup-" + time.Now().Format("20060102-150405.000000000") + ".sqlite"
	if err := libraryMigrationBackup(db, backup); err != nil {
		return "", fmt.Errorf("备份本地音乐库失败: %w", err)
	}
	tx, err := db.Begin()
	if err != nil {
		return backup, err
	}
	defer tx.Rollback()
	if version == 0 {
		if err := migrateIdentityKeys(tx); err != nil {
			return backup, err
		}
	}
	if err := clearLegacyCoverSignatures(tx); err != nil {
		return backup, err
	}
	if err := migratePlaylistImportSchema(tx); err != nil {
		return backup, err
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion)); err != nil {
		return backup, err
	}
	if err := tx.Commit(); err != nil {
		return backup, err
	}
	return backup, nil
}

// migratePlaylistImportSchema 是版本 4 的迁移：entries 重建为带 imported 列
// 的新表，去掉整表的 UNIQUE(playlist, track_key) 约束，换成只约束普通歌单
// （imported=0）的部分唯一索引。导入的重复条目 imported=1，可以按原序保留。
func migratePlaylistImportSchema(tx *sql.Tx) error {
	has, err := tableHasColumn(tx, "entries", "imported")
	if err != nil {
		return err
	}
	if !has {
		steps := []string{
			`CREATE TABLE entries_v4 (
				seq INTEGER PRIMARY KEY,
				playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
				track_key TEXT NOT NULL,
				track BLOB NOT NULL,
				imported INTEGER NOT NULL DEFAULT 0
			)`,
			`INSERT INTO entries_v4(seq,playlist,track_key,track) SELECT seq,playlist,track_key,track FROM entries`,
			`DROP TABLE entries`,
			`ALTER TABLE entries_v4 RENAME TO entries`,
			`CREATE INDEX IF NOT EXISTS playlist_order ON entries(playlist, seq)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS entries_unique ON entries(playlist, track_key) WHERE imported = 0`,
		}
		for _, s := range steps {
			if _, err := tx.Exec(s); err != nil {
				return err
			}
			if libraryImportMigrationHook != nil {
				if err := libraryImportMigrationHook(); err != nil {
					return err
				}
			}
		}
	}
	return migratePlaylistImportRevisionSchema(tx)
}

// migratePlaylistImportRevisionSchema 是版本 5 的迁移：给 playlist_import
// 加 sync_rev / sync_hash 两列（幂等，按 tableHasColumn 判空加），建
// playlist_import_sync_state 状态表，并给 v4 已有的导入行补 rev=1 与内容
// 哈希。幂等：重复迁移不会改动已有 rev/hash。
func migratePlaylistImportRevisionSchema(tx *sql.Tx) error {
	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='playlist_import'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS playlist_import_sync_state (
		k TEXT PRIMARY KEY,
		v TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return err
	}
	has, err := tableHasColumn(tx, "playlist_import", "sync_rev")
	if err != nil {
		return err
	}
	if !has {
		if _, err := tx.Exec("ALTER TABLE playlist_import ADD COLUMN sync_rev INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	has, err = tableHasColumn(tx, "playlist_import", "sync_hash")
	if err != nil {
		return err
	}
	if !has {
		if _, err := tx.Exec("ALTER TABLE playlist_import ADD COLUMN sync_hash TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	rows, err := tx.Query("SELECT playlist FROM playlist_import WHERE sync_rev <= 0 OR sync_hash = '' ORDER BY playlist")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		li, err := playlistImportListOfTx(tx, id)
		if err != nil {
			return err
		}
		rev, hash, err := playlistImportManifestOf(tx, id)
		if err != nil {
			return err
		}
		if rev < 1 {
			rev = 1
		}
		if hash == "" {
			hash = playlistImportListHash(li)
		}
		if _, err := tx.Exec("UPDATE playlist_import SET sync_rev=?, sync_hash=? WHERE playlist=?", rev, hash, id); err != nil {
			return err
		}
	}
	return nil
}

func tableHasColumn(tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// migrateIdentityKeys 把版本 0 的旧 track_key（id/program 数字）改成
// IdentityKey。冲突时保留 seq 小的一行。
func migrateIdentityKeys(tx *sql.Tx) error {
	type entry struct {
		seq       int64
		playlist  int64
		key       string
		trackData []byte
	}
	rows, err := tx.Query("SELECT seq, playlist, track_key, track FROM entries ORDER BY seq")
	if err != nil {
		return err
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.seq, &e.playlist, &e.key, &e.trackData); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	// 更新后可能与 (playlist, track_key) 冲突：先看这一行的新键是否已被占用。
	for i := range entries {
		e := &entries[i]
		var t model.Track
		if json.Unmarshal(e.trackData, &t) != nil {
			continue // 损坏的旧元数据保持原样，不擦除
		}
		newKey := t.IdentityKey()
		if newKey == e.key {
			continue
		}
		var otherSeq int64
		err := tx.QueryRow("SELECT seq FROM entries WHERE playlist=? AND track_key=? AND seq<>? LIMIT 1", e.playlist, newKey, e.seq).Scan(&otherSeq)
		if err == nil {
			// 同一录音已经以稳定键存在：删掉较晚的一条，保留较早的顺序。
			if otherSeq < e.seq {
				if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", e.seq); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", otherSeq); err != nil {
					return err
				}
				if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", newKey, e.seq); err != nil {
					return err
				}
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", newKey, e.seq); err != nil {
			return err
		}
	}
	return nil
}

// marshalCoverJSON 避免 encoding/json 的 HTML 转义改动原有字段的文本。
func marshalCoverJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// coverJSONMember is one member of a JSON object in source order. Duplicate
// member names stay separate: a map decode keeps only the last of them and
// can completely miss a shadowed signed cover.
type coverJSONMember struct {
	name  string
	value json.RawMessage
}

func decodeCoverJSONObject(data []byte) ([]coverJSONMember, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("封面字段不是 JSON 对象")
	}
	var members []coverJSONMember
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, ok := tok.(string)
		if !ok {
			return nil, errors.New("封面字段名不是字符串")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, coverJSONMember{name: name, value: value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return nil, errors.New("封面字段后有多余 JSON")
		}
		return nil, err
	}
	return members, nil
}

func encodeCoverJSONObject(members []coverJSONMember) ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, m := range members {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := marshalCoverJSON(m.name)
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(m.value)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// Rewrite exactly the fields accepted by the case-insensitive JSON decoder.
// Preserve duplicate members, source order and unknown fields as raw JSON,
// including integers larger than 2^53. Every EqualFold("al") member and
// every EqualFold("picUrl") value is inspected; a malformed or ambiguous
// structure is refused instead of being silently left behind.
func clearLegacyCoverSignature(data []byte) ([]byte, error) {
	top, err := decodeCoverJSONObject(data)
	if err != nil {
		return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
	}
	changed := false
	for i := range top {
		if !strings.EqualFold(top[i].name, "al") {
			continue
		}
		if bytes.Equal(bytes.TrimSpace(top[i].value), []byte("null")) {
			continue
		}
		album, err := decodeCoverJSONObject(top[i].value)
		if err != nil {
			return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
		}
		updated := false
		for j := range album {
			if !strings.EqualFold(album[j].name, "picUrl") {
				continue
			}
			var pic string
			if err := json.Unmarshal(album[j].value, &pic); err != nil {
				return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
			}
			if !temporaryCoverURL(pic) {
				continue
			}
			var t model.Track
			if err := json.Unmarshal(data, &t); err != nil {
				return nil, fmt.Errorf("曲库封面字段存在歧义或无法无损清理: %w", err)
			}
			t.Album.PicURL = pic
			next, err := json.Marshal(persistentTrack(t).Album.PicURL)
			if err != nil {
				return nil, err
			}
			album[j].value = next
			updated = true
		}
		if updated {
			value, err := encodeCoverJSONObject(album)
			if err != nil {
				return nil, err
			}
			top[i].value = value
			changed = true
		}
	}
	if !changed {
		return nil, nil
	}
	return encodeCoverJSONObject(top)
}

type coverUpdate struct {
	seq  int64
	data []byte
}

// Check the actual snapshot to be exported, rather than trusting an earlier
// read of the live database or its version flag.
func hasTemporaryCovers(db *sql.DB) (bool, error) {
	changes, err := coverUpdates(db, true)
	return len(changes) > 0, err
}

func coverUpdates(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, firstOnly bool) ([]coverUpdate, error) {
	rows, err := q.Query("SELECT seq, track FROM entries ORDER BY seq")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var changes []coverUpdate
	for rows.Next() {
		var seq int64
		var raw []byte
		if err := rows.Scan(&seq, &raw); err != nil {
			return nil, err
		}
		next, err := clearLegacyCoverSignature(raw)
		if err != nil {
			return nil, fmt.Errorf("无法检查曲库封面数据: %w", err)
		}
		if next != nil {
			changes = append(changes, coverUpdate{seq, next})
			if firstOnly {
				break
			}
		}
	}
	return changes, rows.Err()
}

func clearLegacyCoverSignatures(tx *sql.Tx) error {
	changes, err := coverUpdates(tx, false)
	if err != nil {
		return err
	}
	for _, r := range changes {
		if _, err := tx.Exec("UPDATE entries SET track=? WHERE seq=?", r.data, r.seq); err != nil {
			return err
		}
		if libraryMigrationHook != nil {
			if err := libraryMigrationHook(); err != nil {
				return err
			}
		}
	}
	return nil
}
