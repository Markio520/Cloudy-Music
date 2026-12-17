package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// librarySchemaVersion 是持久化音乐库身份方案的版本，存放在 SQLite 的
// PRAGMA user_version 中。版本 2 把 track_key 从 "id/program" 数字改为稳定
// 来源身份（sourceId + key）；版本 3 清理旧 entries.track 里遗留的临时
// 封面签名（Album.PicURL）。
const librarySchemaVersion = 3

// libraryMigrationHook 是包内测试用的失败注入钩子：封面清理事务每改完一行
// 就调用一次，返回错误即回滚整个事务。正常运行时为 nil。
var libraryMigrationHook func() error

// libraryMigrationBackup 正常实现是 VACUUM INTO。测试可替换它来验证备份
// 失败时不会开始事务。
var libraryMigrationBackup = func(db *sql.DB, target string) error {
	_, err := db.Exec("VACUUM INTO ?", target)
	return err
}

// migrateLibrary 把旧版本的本地音乐库迁到当前版本：
//   - 版本 0：把 track_key 改成稳定身份（sourceId + key）；
//   - 版本 2：清理旧 entries.track 里遗留的临时封面签名；
//   - 版本 3：当前版本，直接返回。
//
// 迁移前先用 VACUUM INTO 生成可恢复的私有回滚副本（文件名 pre-v3-backup），
// 再在单个事务里完成所有改动和 user_version 更新，失败时整体回滚。
// 返回回滚副本的路径（没有需要迁移的内容时为 ""）。
func migrateLibrary(db *sql.DB, path string) (string, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return "", err
	}
	if version == librarySchemaVersion {
		return "", nil
	}
	if version != 0 && version != 2 {
		return "", fmt.Errorf("不支持的本地音乐库版本 %d", version)
	}
	var entries int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries").Scan(&entries); err != nil {
		return "", err
	}
	if entries == 0 {
		_, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion))
		return "", err
	}
	backup := path + ".pre-v3-backup-" + time.Now().Format("20060102-150405.000000000") + ".sqlite"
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
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion)); err != nil {
		return backup, err
	}
	if err := tx.Commit(); err != nil {
		return backup, err
	}
	return backup, nil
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

// clearLegacyCoverSignature 只改 al.picUrl 这一个字段。整份 JSON 用
// map[string]json.RawMessage 读写，未知字段、seq、track_key、歌词、
// 播放状态和 cloud_state 都保持原样，不经过会丢字段的 struct 往返。
func clearLegacyCoverSignature(data []byte) ([]byte, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return nil, false
	}
	rawAlbum, ok := top["al"]
	if !ok {
		return nil, false
	}
	var album map[string]json.RawMessage
	if json.Unmarshal(rawAlbum, &album) != nil {
		return nil, false
	}
	rawPic, ok := album["picUrl"]
	if !ok {
		return nil, false
	}
	var pic string
	if json.Unmarshal(rawPic, &pic) != nil || pic == "" || !temporaryCoverURL(pic) {
		return nil, false
	}
	var who struct {
		SourceID  string         `json:"sourceId"`
		SourceKey string         `json:"sourceKey"`
		Name      string         `json:"name"`
		Artists   []model.Artist `json:"ar"`
	}
	_ = json.Unmarshal(data, &who)
	next := ""
	if who.SourceID != "" && who.SourceKey != "" {
		artist := ""
		if len(who.Artists) > 0 {
			artist = who.Artists[0].Name
		}
		next = model.EncodeCoverRef(model.CoverRef{
			SourceID: who.SourceID, SourceKey: who.SourceKey, Title: who.Name, Artist: artist,
		})
	}
	picJSON, err := json.Marshal(next)
	if err != nil {
		return nil, false
	}
	album["picUrl"] = picJSON
	albumRaw, err := marshalCoverJSON(album)
	if err != nil {
		return nil, false
	}
	top["al"] = albumRaw
	out, err := marshalCoverJSON(top)
	if err != nil {
		return nil, false
	}
	return out, true
}

// clearLegacyCoverSignatures 在迁移事务内逐行清理旧 entries.track 的临时
// 封面签名：有来源身份的写成 CoverRef，没有来源身份的清空 PicURL。
func clearLegacyCoverSignatures(tx *sql.Tx) error {
	type row struct {
		seq  int64
		data []byte
	}
	rows, err := tx.Query("SELECT seq, track FROM entries ORDER BY seq")
	if err != nil {
		return err
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.seq, &r.data); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, r := range todo {
		updated, changed := clearLegacyCoverSignature(r.data)
		if !changed {
			continue
		}
		if _, err := tx.Exec("UPDATE entries SET track=? WHERE seq=?", updated, r.seq); err != nil {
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
