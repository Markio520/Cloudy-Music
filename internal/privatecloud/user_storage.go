//go:build !android

package privatecloud

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Each space accounts for serialized payload bytes and fixed-length operation
// IDs. SQLite page, journal and index sizes are installation-wide overhead.
// Installing the triggers in the same transaction as the initial counters
// avoids double-counting existing libraries on restart.
func initializeStorage(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var found bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='user_storage')").Scan(&found); err != nil {
		return err
	}
	if found {
		return tx.Commit()
	}
	_, err = tx.Exec(`
CREATE TABLE user_storage(owner TEXT PRIMARY KEY, used INTEGER NOT NULL DEFAULT 0, quota INTEGER NOT NULL DEFAULT 0);
INSERT INTO user_storage(owner,used)
SELECT id, COALESCE((SELECT SUM(length(data)+length(id)) FROM changes WHERE owner=users.id),0)
+ COALESCE((SELECT SUM(length(data)) FROM playlist_orders WHERE owner=users.id),0)
+ COALESCE((SELECT SUM(length(id)) FROM order_ops WHERE owner=users.id),0)
+ COALESCE((SELECT SUM(length(data)) FROM extras WHERE owner=users.id),0) FROM users;
CREATE TRIGGER storage_user AFTER INSERT ON users BEGIN
 INSERT INTO user_storage(owner) VALUES(new.id);
END;
CREATE TRIGGER storage_changes AFTER INSERT ON changes BEGIN
 UPDATE user_storage SET used=used+length(new.data)+length(new.id) WHERE owner=new.owner;
END;
CREATE TRIGGER storage_operation AFTER INSERT ON order_ops BEGIN
 UPDATE user_storage SET used=used+length(new.id) WHERE owner=new.owner;
END;
CREATE TRIGGER storage_order AFTER INSERT ON playlist_orders BEGIN
 UPDATE user_storage SET used=used+length(new.data) WHERE owner=new.owner;
END;
CREATE TRIGGER storage_order_update AFTER UPDATE ON playlist_orders BEGIN
 UPDATE user_storage SET used=used+length(new.data)-length(old.data) WHERE owner=new.owner;
END;
CREATE TRIGGER storage_extra AFTER INSERT ON extras BEGIN
 UPDATE user_storage SET used=used+length(new.data) WHERE owner=new.owner;
END;
CREATE TRIGGER storage_extra_update AFTER UPDATE ON extras BEGIN
 UPDATE user_storage SET used=used+length(new.data)-length(old.data) WHERE owner=new.owner;
END;
CREATE TRIGGER storage_quota BEFORE UPDATE OF used ON user_storage
 WHEN new.quota>0 AND new.used>new.quota AND new.used>old.used BEGIN
 SELECT RAISE(ABORT,'cloudy_user_quota');
END;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Server) UserStorage(id string) (used, quota int64, err error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	err = s.db.QueryRow("SELECT used,quota FROM user_storage WHERE owner=?", id).Scan(&used, &quota)
	return
}

// SetUserQuota sets a limit in bytes. Zero preserves legacy unlimited writes.
// Lowering a limit never deletes existing data or blocks read-only sync.
func (s *Server) SetUserQuota(id string, quota int64) error {
	if quota < 0 {
		return errors.New("容量不能为负数")
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	res, err := s.db.Exec("UPDATE user_storage SET quota=? WHERE owner=?", quota, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("找不到用户")
	}
	return nil
}

// BackupUser writes only one user's records to an empty, single-library
// snapshot. Never copy and prune a shared database: freed pages could leak
// unrelated records. Restore into an empty server directory, then pair again.
func (s *Server) BackupUser(id string) (string, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	select {
	case <-s.stopCh:
		return "", errors.New("服务器已停止")
	default:
	}
	name := "space-" + time.Now().Format("20060102-150405") + "-" + ID()[:12] + ".sqlite"
	path := filepath.Join(s.dir, name)
	tmp := path + ".tmp"
	var lib string
	err := func() error {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		if err := s.db.QueryRow("SELECT library FROM users WHERE id=?", id).Scan(&lib); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errors.New("用户不存在")
			}
			return err
		}
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if err = f.Close(); err != nil {
			return err
		}
		return writeSpace(tmp, filepath.Join(s.dir, "server.sqlite"), lib, id)
	}()
	defer cleanupSnapshot(tmp)
	if err != nil {
		return "", err
	}
	info, err := VerifyBackup(tmp)
	if err != nil {
		return "", err
	}
	if info.Devices != 0 || info.Library != lib {
		return "", errors.New("个人备份校验失败")
	}
	if err = publishSnapshot(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

func writeSpace(tmp, live, lib, id string) error {
	db, err := sql.Open("sqlite", tmp)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=5000; PRAGMA cache_size=-64; PRAGMA mmap_size=0; PRAGMA temp_store=FILE;"); err != nil {
		return err
	}
	if _, err = db.Exec("ATTACH DATABASE ? AS live", live); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(legacySchema, lib); err != nil {
		return err
	}
	if _, err = tx.Exec(profileSchema); err != nil {
		return err
	}
	for _, statement := range []string{
		"INSERT INTO main.profiles SELECT 'admin',data FROM live.profiles WHERE owner=?",
		"INSERT INTO main.changes SELECT seq,id,data FROM live.changes WHERE owner=?",
		"INSERT INTO main.playlist_orders SELECT list,version,updated_at,data FROM live.playlist_orders WHERE owner=?",
		"INSERT INTO main.order_ops SELECT id,version FROM live.order_ops WHERE owner=?",
		"INSERT INTO main.extras SELECT kind,version,updated_at,'',data FROM live.extras WHERE owner=?",
	} {
		if _, err := tx.Exec(statement, id); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return db.Close()
}
