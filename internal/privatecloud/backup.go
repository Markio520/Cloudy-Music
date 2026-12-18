//go:build !android

package privatecloud

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

// BackupInfo summarizes a verified SQLite snapshot before restore or retention pruning.
type BackupInfo struct {
	Path       string
	Library    string
	Revision   int64
	Devices    int
	Changes    int
	Integrity  string
	SizeBytes  int64
	ModifiedAt time.Time
}

// VerifyBackup opens a snapshot read-only, runs SQLite integrity_check, and
// reads library identity and revision metadata without mutating the file.
func VerifyBackup(path string) (BackupInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return BackupInfo{}, err
	}
	if info.Size() == 0 {
		return BackupInfo{}, errors.New("备份文件为空")
	}
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return BackupInfo{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.Exec("PRAGMA cache_size=-256; PRAGMA mmap_size=0; PRAGMA temp_store=FILE;")

	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		return BackupInfo{}, fmt.Errorf("备份完整性校验失败: %w", err)
	}
	if !strings.EqualFold(integrity, "ok") {
		return BackupInfo{}, fmt.Errorf("备份损坏: %s", integrity)
	}
	var libID string
	if err := db.QueryRow("SELECT id FROM library LIMIT 1").Scan(&libID); err != nil {
		return BackupInfo{}, fmt.Errorf("备份缺少曲库标识: %w", err)
	}
	var rev int64
	var changes, devices int
	if err := db.QueryRow("SELECT COALESCE(MAX(seq),0), COUNT(*) FROM changes").Scan(&rev, &changes); err != nil {
		return BackupInfo{}, fmt.Errorf("备份变更记录不可读: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM devices").Scan(&devices); err != nil {
		return BackupInfo{}, fmt.Errorf("备份设备列表不可读: %w", err)
	}
	return BackupInfo{
		Path:       path,
		Library:    libID,
		Revision:   rev,
		Devices:    devices,
		Changes:    changes,
		Integrity:  integrity,
		SizeBytes:  info.Size(),
		ModifiedAt: info.ModTime(),
	}, nil
}

// backupStateFingerprint captures committed live DB state across all core tables
// so snapshot verification can detect stale or partial backups, not just changes.seq.
type backupStateFingerprint struct {
	Library       string
	ChangeMaxSeq  int64
	ChangeCount   int64
	DevicesCount  int64
	DevicesDigest string
	OrdersCount   int64
	OrdersDigest  string
	OrderOpsCount int64
	OrderOpsMax   int64
	ExtrasCount   int64
	ExtrasDigest  string
}

func readStateFingerprint(db *sql.DB, schema string) (backupStateFingerprint, error) {
	var fp backupStateFingerprint
	if err := db.QueryRow("SELECT id FROM " + schema + ".library LIMIT 1").Scan(&fp.Library); err != nil {
		return fp, fmt.Errorf("缺少曲库标识: %w", err)
	}
	if err := db.QueryRow("SELECT COALESCE(MAX(seq),0), COUNT(*) FROM " + schema + ".changes").Scan(&fp.ChangeMaxSeq, &fp.ChangeCount); err != nil {
		return fp, fmt.Errorf("变更记录不可读: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(GROUP_CONCAT(hash, ','), '') FROM (SELECT hash FROM " + schema + ".devices ORDER BY hash)").Scan(&fp.DevicesCount, &fp.DevicesDigest); err != nil {
		return fp, fmt.Errorf("设备列表不可读: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(GROUP_CONCAT(list || ':' || version || ':' || updated_at || ':' || LENGTH(data), ','), '') FROM (SELECT list, version, updated_at, data FROM " + schema + ".playlist_orders ORDER BY list)").Scan(&fp.OrdersCount, &fp.OrdersDigest); err != nil {
		return fp, fmt.Errorf("排序表不可读: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(MAX(version),0) FROM " + schema + ".order_ops").Scan(&fp.OrderOpsCount, &fp.OrderOpsMax); err != nil {
		return fp, fmt.Errorf("排序操作表不可读: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(GROUP_CONCAT(kind || ':' || version || ':' || updated_at || ':' || device_hash || ':' || LENGTH(data), ','), '') FROM (SELECT kind, version, updated_at, device_hash, data FROM " + schema + ".extras ORDER BY kind)").Scan(&fp.ExtrasCount, &fp.ExtrasDigest); err != nil {
		return fp, fmt.Errorf("附加状态表不可读: %w", err)
	}
	return fp, nil
}

// BackupWithRetention creates an integrity-checked SQLite snapshot and prunes
// oldest backups beyond keep when keep > 0.
func (s *Server) BackupWithRetention(keep int) (string, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()

	stamp := time.Now().Format("20060102-150405")
	name := fmt.Sprintf("backup-%s-%s.sqlite", stamp, ID()[:8])
	tmp := filepath.Join(s.dir, "."+name+".tmp")
	final := filepath.Join(s.dir, name)
	_ = os.Remove(tmp)
	defer os.Remove(tmp)

	// Pause concurrent DB writes briefly, record the committed state fingerprint,
	// checkpoint WAL into the main DB file, and stream-copy with a 32 KiB buffer
	// when WAL is completely flushed. If WAL checkpoint reports busy or uncheckpointed
	// frames (e.g. an external read transaction pins old WAL frames), fall back to
	// SQLite VACUUM INTO which snapshots the latest committed WAL state consistently.
	snapErr := func() error {
		s.dbRW.Lock()
		defer s.dbRW.Unlock()

		expected, err := readStateFingerprint(s.db, "main")
		if err != nil {
			return fmt.Errorf("读取当前库状态失败: %w", err)
		}

		var busy, logFrames, checkpointed int
		chkErr := s.db.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed)
		walFullyFlushed := chkErr == nil && busy == 0 && (logFrames <= 0 || checkpointed == logFrames)

		if walFullyFlushed {
			src, err := os.Open(filepath.Join(s.dir, "server.sqlite"))
			if err != nil {
				return err
			}
			defer src.Close()
			dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
			if err != nil {
				return err
			}
			var buf [32 << 10]byte
			_, cErr := io.CopyBuffer(dst, src, buf[:])
			if syncErr := dst.Sync(); cErr == nil {
				cErr = syncErr
			}
			if closeErr := dst.Close(); cErr == nil {
				cErr = closeErr
			}
			if cErr != nil {
				return cErr
			}
		} else {
			_ = os.Remove(tmp)
			if _, vacErr := s.db.Exec("VACUUM INTO ?", tmp); vacErr != nil {
				return fmt.Errorf("热备份忙且一致快照失败 (busy=%d log=%d checkpointed=%d): %w", busy, logFrames, checkpointed, vacErr)
			}
		}

		return s.verifyAttachedBackupLocked(tmp, expected)
	}()
	if snapErr != nil {
		return "", snapErr
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	if keep > 0 {
		_ = pruneBackups(s.dir, keep)
	}
	s.logf("backup created file=%s keep=%d", filepath.Base(final), keep)
	s.releaseMemNow()
	return final, nil
}

// verifyAttachedBackupLocked validates tmp via ATTACH on the existing SQLite connection
// (caller must hold s.dbRW.Lock) and ensures the snapshot matches the live DB fingerprint.
func (s *Server) verifyAttachedBackupLocked(path string, expected backupStateFingerprint) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return errors.New("备份文件为空")
	}
	if _, err := s.db.Exec("ATTACH DATABASE ? AS bak_verify", path); err != nil {
		return fmt.Errorf("挂载备份快照校验失败: %w", err)
	}
	defer func() {
		_, _ = s.db.Exec("DETACH DATABASE bak_verify")
		_, _ = s.db.Exec("PRAGMA shrink_memory")
	}()
	var integrity string
	if err := s.db.QueryRow("PRAGMA bak_verify.quick_check").Scan(&integrity); err != nil {
		return fmt.Errorf("备份完整性校验失败: %w", err)
	}
	if !strings.EqualFold(integrity, "ok") {
		return fmt.Errorf("备份损坏: %s", integrity)
	}
	actual, err := readStateFingerprint(s.db, "bak_verify")
	if err != nil {
		return fmt.Errorf("备份状态校验失败: %w", err)
	}
	if actual != expected {
		return fmt.Errorf("备份快照内容过旧或不一致: rev %d/%d changes %d/%d devices %d/%d orders %d/%d extras %d/%d",
			actual.ChangeMaxSeq, expected.ChangeMaxSeq,
			actual.ChangeCount, expected.ChangeCount,
			actual.DevicesCount, expected.DevicesCount,
			actual.OrdersCount, expected.OrdersCount,
			actual.ExtrasCount, expected.ExtrasCount)
	}
	return nil
}

// ListBackups returns backup-*.sqlite files ordered newest first.
func ListBackups(dir string) ([]BackupInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []BackupInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "backup-") || !strings.HasSuffix(e.Name(), ".sqlite") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{
			Path:       filepath.Join(dir, e.Name()),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ModifiedAt.Equal(out[j].ModifiedAt) {
			return out[i].ModifiedAt.After(out[j].ModifiedAt)
		}
		return out[i].Path > out[j].Path
	})
	return out, nil
}

func pruneBackups(dir string, keep int) error {
	list, err := ListBackups(dir)
	if err != nil || len(list) <= keep {
		return err
	}
	for _, item := range list[keep:] {
		_ = os.Remove(item.Path)
	}
	return nil
}

// RestoreServerBackup verifies a backup snapshot against the current server
// directory. When confirm is false, it returns the verified preview without
// touching server.sqlite. When confirm is true, it creates a pre-restore
// backup of server.sqlite first (if present) and replaces it safely.
// Call this only when no Server instance holds dir open.
func RestoreServerBackup(dir, backupPath string, confirm bool) (BackupInfo, error) {
	info, err := VerifyBackup(backupPath)
	if err != nil {
		return BackupInfo{}, err
	}
	livePath := filepath.Join(dir, "server.sqlite")
	if cur, curErr := VerifyBackup(livePath); curErr == nil {
		if cur.Library != info.Library {
			return info, fmt.Errorf("曲库标识不匹配：当前 %s，备份 %s", cur.Library[:min(12, len(cur.Library))], info.Library[:min(12, len(info.Library))])
		}
	}
	if !confirm {
		return info, nil
	}
	if _, err := os.Stat(livePath); err == nil {
		pre := filepath.Join(dir, fmt.Sprintf("pre-restore-%s-%s.sqlite", time.Now().Format("20060102-150405"), ID()[:6]))
		db, err := openServerDB(livePath)
		if err != nil {
			return info, fmt.Errorf("无法打开当前库以生成恢复前备份: %w", err)
		}
		_, vacErr := db.Exec("VACUUM INTO ?", pre)
		_ = db.Close()
		if vacErr != nil {
			return info, fmt.Errorf("恢复前备份失败，已中止恢复: %w", vacErr)
		}
		if _, err := VerifyBackup(pre); err != nil {
			return info, fmt.Errorf("恢复前备份校验失败，已中止恢复: %w", err)
		}
	}
	stage := filepath.Join(dir, ".restore-"+ID()[:8]+".sqlite")
	_ = os.Remove(stage)
	defer os.Remove(stage)
	srcDB, err := openServerDB(backupPath)
	if err != nil {
		return info, err
	}
	_, vacErr := srcDB.Exec("VACUUM INTO ?", stage)
	_ = srcDB.Close()
	if vacErr != nil {
		return info, vacErr
	}
	if _, err := VerifyBackup(stage); err != nil {
		return info, err
	}
	_ = os.Remove(livePath + "-wal")
	_ = os.Remove(livePath + "-shm")
	if err := os.Rename(stage, livePath); err != nil {
		return info, err
	}
	debug.FreeOSMemory()
	return info, nil
}
