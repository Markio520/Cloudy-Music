//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// MigrationPreview is returned only for a recognized single-user database.
// Fingerprint binds the confirmation to the exact database and WAL inspected.
type MigrationPreview struct {
	BackupInfo
	Fingerprint [sha256.Size]byte
}

// PreviewMigration never opens the source database with SQLite. Even opening
// in read-only mode can create shared memory next to a WAL database.
func PreviewMigration(dir string) (*MigrationPreview, error) {
	path := filepath.Join(dir, "server.sqlite")
	f, e := os.Open(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	defer f.Close()
	var header [100]byte
	if _, e = io.ReadFull(f, header[:]); e != nil || string(header[:16]) != "SQLite format 3\x00" {
		return nil, errors.New("服务器数据库文件无效，请检查目录或还原备份")
	}
	wal, e := os.Stat(path + "-wal")
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	if wal == nil || wal.Size() == 0 {
		switch binary.BigEndian.Uint32(header[60:64]) {
		case 2:
			return nil, nil
		case 0:
		default:
			return nil, errors.New("此版本无法打开该服务器数据库，请更新程序")
		}
	}
	if journal, e := os.Stat(path + "-journal"); e == nil && journal.Size() != 0 {
		return nil, errors.New("检测到未完成的数据库事务，请先使用原版本完成恢复并正常关闭")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	stage, e := os.MkdirTemp("", "cloudy-preview-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(stage)
	snapshot := filepath.Join(stage, "server.sqlite")
	digest := sha256.New()
	copyFile := func(src *os.File, dst string) error {
		out, e := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		n, e := io.Copy(io.MultiWriter(out, digest), src)
		closeErr := out.Close()
		if e != nil {
			return e
		}
		if e = binary.Write(digest, binary.BigEndian, n); e != nil {
			return e
		}
		return closeErr
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return nil, e
	}
	if e = copyFile(f, snapshot); e != nil {
		return nil, e
	}
	if wal != nil && wal.Size() > 0 {
		w, e := os.Open(path + "-wal")
		if e != nil {
			return nil, e
		}
		defer w.Close()
		if e = copyFile(w, snapshot+"-wal"); e != nil {
			return nil, e
		}
	}
	info, e := VerifyBackup(snapshot)
	if e != nil {
		return nil, e
	}
	if info.SchemaVersion != 0 {
		return nil, nil
	}
	if !validID(info.Library) {
		return nil, errors.New("旧版曲库标识无效，请检查备份")
	}
	info.Path = path
	stat, e := f.Stat()
	if e != nil {
		return nil, e
	}
	info.ModifiedAt = stat.ModTime()
	result := &MigrationPreview{BackupInfo: info}
	copy(result.Fingerprint[:], digest.Sum(nil))
	return result, nil
}
