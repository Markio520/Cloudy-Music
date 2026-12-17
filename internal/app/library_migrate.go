package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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

// Check before initializing any tables, including on the worker startup path.
func libraryVersion(db *sql.DB) (int, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version != 0 && version != 2 && version != librarySchemaVersion {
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

// Rewrite exactly the fields accepted by the case-insensitive JSON decoder.
// Preserve unknown fields as raw JSON, including integers larger than 2^53.
func clearLegacyCoverSignature(data []byte) ([]byte, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, err
	}
	changed := false
	for key, raw := range top {
		if !strings.EqualFold(key, "al") {
			continue
		}
		var album map[string]json.RawMessage
		if err := json.Unmarshal(raw, &album); err != nil {
			return nil, err
		}
		updated := false
		for field, value := range album {
			if !strings.EqualFold(field, "picUrl") {
				continue
			}
			var pic string
			if err := json.Unmarshal(value, &pic); err != nil {
				return nil, err
			}
			if !temporaryCoverURL(pic) {
				continue
			}
			var t model.Track
			if err := json.Unmarshal(data, &t); err != nil {
				return nil, err
			}
			t.Album.PicURL = pic
			next, err := json.Marshal(persistentTrack(t).Album.PicURL)
			if err != nil {
				return nil, err
			}
			album[field] = next
			updated = true
		}
		if updated {
			b, err := marshalCoverJSON(album)
			if err != nil {
				return nil, err
			}
			top[key] = b
			changed = true
		}
	}
	if !changed {
		return nil, nil
	}
	return marshalCoverJSON(top)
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
			return nil, errors.New("无法检查曲库封面数据")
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
