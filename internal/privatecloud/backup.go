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

	// Pause concurrent DB writes briefly, checkpoint WAL into the main DB file,
	// and stream-copy with a 32 KiB buffer to avoid VACUUM INTO's multi-MiB B-tree rebuild.
	copyErr := func() error {
		s.dbRW.Lock()
		defer s.dbRW.Unlock()
		if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			return err
		}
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
		return cErr
	}()
	if copyErr != nil {
		return "", copyErr
	}
	if err := s.verifyAttachedBackup(tmp); err != nil {
		return "", err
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

// verifyAttachedBackup validates tmp via ATTACH on the existing SQLite connection
// to avoid opening a second SQLite driver instance during live server backups.
func (s *Server) verifyAttachedBackup(path string) error {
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
	var libID string
	if err := s.db.QueryRow("SELECT id FROM bak_verify.library LIMIT 1").Scan(&libID); err != nil {
		return fmt.Errorf("备份缺少曲库标识: %w", err)
	}
	var rev int64
	var changes, devices int
	if err := s.db.QueryRow("SELECT COALESCE(MAX(seq),0), COUNT(*) FROM bak_verify.changes").Scan(&rev, &changes); err != nil {
		return fmt.Errorf("备份变更记录不可读: %w", err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM bak_verify.devices").Scan(&devices); err != nil {
		return fmt.Errorf("备份设备列表不可读: %w", err)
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
