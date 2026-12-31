//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// BackupInfo summarizes a verified SQLite snapshot before restore or retention pruning.
type BackupInfo struct {
	SchemaVersion int
	Users         int
	CurrentUsers  int  // members in the database a restore would replace
	StaleDevices  bool // set by a restore when some devices may be ahead of it
	// MissingRecord names lost restore records. Without them every device that
	// has synced before stops after the restore.
	MissingRecord string
	Path          string
	Library       string
	Revision      int64
	Devices       int
	Changes       int
	Integrity     string
	SizeBytes     int64
	ModifiedAt    time.Time
}

// sqliteReadOnlyDSN builds a SQLite file: URI with mode=ro, percent-escaping
// URI delimiters so paths containing '#', '?' or '%' open reliably on all OSes.
func sqliteReadOnlyDSN(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	slashed := filepath.ToSlash(path)
	escaped := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(slashed)
	switch {
	case strings.HasPrefix(escaped, "//"):
		return "file:" + escaped + "?mode=ro"
	case strings.HasPrefix(escaped, "/"):
		return "file://" + escaped + "?mode=ro"
	case len(escaped) >= 2 && escaped[1] == ':':
		return "file:///" + escaped + "?mode=ro"
	default:
		return "file:" + escaped + "?mode=ro"
	}
}

// snapshotDSN additionally marks a file without a log file as immutable. SQLite
// would otherwise create -wal and -shm files next to a snapshot in WAL mode,
// which fails in a read-only location and leaves litter in a writable one. A
// database in use always has a -wal file, so it is still read with locking.
func snapshotDSN(path string) string {
	dsn := sqliteReadOnlyDSN(path)
	for _, suffix := range []string{"-wal", "-journal"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			return dsn
		}
	}
	return dsn + "&immutable=1"
}

// createPrivateFile makes sure path exists and only its owner can access it.
// VACUUM INTO accepts an empty destination and keeps its mode. Some mounts and
// files of another owner refuse the change; that is no reason to stop, and
// StartWithOptions points it out.
func createPrivateFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil && info.Mode().Perm()&0077 != 0 {
		_ = chmodPrivate(f, 0600)
	}
	return errors.Join(err, f.Close())
}

var chmodPrivate = (*os.File).Chmod

// readableByOthers reports whether other accounts can access path.
func readableByOthers(path string) bool {
	info, err := os.Stat(path)
	return runtime.GOOS != "windows" && err == nil && info.Mode().Perm()&0077 != 0
}

func vacuumInto(db *sql.DB, path string) error {
	if err := createPrivateFile(path); err != nil {
		return err
	}
	_, err := db.Exec("VACUUM INTO ?", path)
	return err
}

// useRollbackJournal makes a snapshot a single self-contained file.
func useRollbackJournal(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	var mode string
	err = db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode)
	if err == nil && mode != "delete" {
		err = errors.New("无法切换备份的日志模式")
	}
	return errors.Join(err, db.Close())
}

// removeStaleTemps deletes files that a killed process left half written.
// The caller holds the directory lock.
func removeStaleTemps(dir string) {
	for _, pattern := range []string{".backup-*.sqlite.tmp", ".pre-users-*.sqlite.tmp", "space-*.sqlite.tmp", "pre-restore-*.sqlite.partial", ".restore-*.sqlite", ".admin-*", controlFileName + ".*.tmp", "packages/.upload-*"} {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			names, _ := fs.Glob(os.DirFS(dir), pattern+suffix)
			for _, name := range names {
				name = filepath.Join(dir, name)
				if info, err := os.Lstat(name); err == nil && info.Mode().IsRegular() {
					_ = os.Remove(name)
				}
			}
		}
	}
}

func isDiskFull(err error) bool {
	var dbErr *sqlite.Error
	if errors.As(err, &dbErr) {
		return dbErr.Code()&0xff == sqlite3.SQLITE_FULL
	}
	var code syscall.Errno
	if !errors.As(err, &code) {
		return false
	}
	// ERROR_HANDLE_DISK_FULL and ERROR_DISK_FULL are not mapped to ENOSPC.
	return code == syscall.ENOSPC || runtime.GOOS == "windows" && (code == 39 || code == 112)
}

// ErrorText is err as shown to the administrator.
func ErrorText(err error) string {
	if isDiskFull(err) {
		return "服务器磁盘空间不足，请清理后重试"
	}
	return err.Error()
}

// VerifyBackup opens a snapshot read-only, runs SQLite integrity_check, and
// reads library identity and revision metadata without mutating the file.
func VerifyBackup(path string) (BackupInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return BackupInfo{}, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return BackupInfo{}, errors.New("备份不是有效的普通文件或文件为空")
	}
	db, err := sql.Open("sqlite", snapshotDSN(path))
	if err != nil {
		return BackupInfo{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.Exec("PRAGMA cache_size=-256; PRAGMA mmap_size=0; PRAGMA temp_store=FILE;")

	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		var dbErr *sqlite.Error
		if errors.As(err, &dbErr) {
			switch dbErr.Code() & 0xff {
			case sqlite3.SQLITE_READONLY, sqlite3.SQLITE_CANTOPEN, sqlite3.SQLITE_PERM:
				return BackupInfo{}, fmt.Errorf("无法打开备份，请检查文件和所在目录的权限: %w", err)
			}
		}
		return BackupInfo{}, fmt.Errorf("备份完整性校验失败: %w", err)
	}
	if !strings.EqualFold(integrity, "ok") {
		return BackupInfo{}, fmt.Errorf("备份损坏: %s", integrity)
	}
	var libID string
	if err := db.QueryRow("SELECT id FROM library WHERE (SELECT count(*) FROM library)=1").Scan(&libID); err != nil {
		return BackupInfo{}, fmt.Errorf("备份缺少曲库标识: %w", err)
	}
	if !validID(libID) {
		return BackupInfo{}, errors.New("备份曲库标识格式错误")
	}
	var first, rev int64
	var changes, devices int
	if err := db.QueryRow("SELECT COALESCE(MIN(seq),1), COALESCE(MAX(seq),0), COUNT(*) FROM changes").Scan(&first, &rev, &changes); err != nil {
		return BackupInfo{}, fmt.Errorf("备份变更记录不可读: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM devices").Scan(&devices); err != nil {
		return BackupInfo{}, fmt.Errorf("备份设备列表不可读: %w", err)
	}
	var version int
	users := 1
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return BackupInfo{}, err
	}
	switch version {
	case 0:
		// Earlier single-user databases may lack extension tables, but any
		// that do exist must be readable before migration is attempted.
		if err := verifyTables(db, "main", false, true, []backupTable{
			{"devices", "hash", false},
			{"changes", "seq,id,data", false},
			{"invite", "hash,expires", true},
			{"playlist_orders", "list,version,updated_at,data", true},
			{"order_ops", "id,version", true},
			{"extras", "kind,version,updated_at,device_hash,data", true},
			{"profiles", "owner,data", true},
		}); err != nil {
			return BackupInfo{}, err
		}
		if first != 1 || rev != int64(changes) {
			return BackupInfo{}, errors.New("旧版曲库修订记录不完整")
		}
	case 2:
		if err := verifySpaceSchema(db, "main"); err != nil {
			return BackupInfo{}, err
		}
		if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&users); err != nil {
			return BackupInfo{}, err
		}
		if _, err := readStateFingerprint(db, "main"); err != nil {
			return BackupInfo{}, err
		}
	default:
		return BackupInfo{}, errors.New("不支持此服务器数据库版本")
	}
	return BackupInfo{
		SchemaVersion: version, Users: users,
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

// integrity_check only validates SQLite's structure. A structurally valid
// file may still be missing a table or a revision required by the protocol.
// Optional tables introduced after user_version 2 are initialized on start.
func verifySpaceSchema(db *sql.DB, schema string) error {
	return verifySpaceSchemaWithPayloads(db, schema, true)
}

func verifySpaceSchemaWithPayloads(db *sql.DB, schema string, checkPayloads bool) error {
	if err := verifyTables(db, schema, true, checkPayloads, []backupTable{
		{"invite", "hash,expires,owner,code", false},
		{"changes", "owner,id,seq,data", false},
		{"playlist_orders", "owner,list,version,updated_at,data", false},
		{"extras", "owner,kind,version,updated_at,device_hash,data", false},
		{"order_ops", "owner,id,version", false},
		{"users", "id,name,library,disabled", false},
		{"profiles", "owner,data", true},
		{"accounts", "owner,salt,verifier", true},
		{"login_limits", "bucket,expires,failures", true},
		{"user_storage", "owner,used,quota", true},
		{"device_names", "hash,name", true},
		{"self_invites", "hash,issuer", true},
		{"server_defaults", "id,public_registration,default_device_limit,default_approval_mode,default_allow_self_remove,default_allow_password", true},
		{"user_policies", "owner,nickname,username,joined_at,device_limit,approval_mode,allow_self_remove,allow_password", true},
		{"device_meta", "hash,platform,created_at,last_seen_at", true},
		{"approval_requests", "id,kind,owner,status,approver_scope,device_name,platform,requested_limit,reason,poll_token_hash,issued_device_hash,created_at,expires_at,resolved_at,resolved_by", true},
	}); err != nil {
		return err
	}
	var valid bool
	e := db.QueryRow("SELECT (SELECT count(*) FROM " + schema + ".library)=1 AND " +
		"EXISTS(SELECT 1 FROM " + schema + ".users u JOIN " + schema + ".library l ON l.id=u.library WHERE u.id='admin' AND u.disabled=0 AND length(l.id)=48) AND " +
		"(SELECT count(*)=1 AND count(CASE WHEN length(id)=48 THEN 1 END)=1 FROM " + schema + ".server_identity) AND " +
		"(SELECT count(*)=1 AND count(CASE WHEN until_at IS NOT NULL AND failures>=0 THEN 1 END)=1 FROM " + schema + ".attempts) AND " +
		"NOT EXISTS(SELECT 1 FROM " + schema + ".changes GROUP BY owner HAVING min(seq)<>1 OR count(*)<>max(seq)) AND " +
		"NOT EXISTS(SELECT 1 FROM " + schema + ".devices d LEFT JOIN " + schema + ".users u ON u.id=d.owner WHERE u.id IS NULL)").Scan(&valid)
	if e != nil {
		return fmt.Errorf("无法核对服务器备份: %w", e)
	}
	if !valid {
		return errors.New("服务器备份中的身份、授权或修订记录不完整")
	}
	return nil
}

type backupTable struct {
	name, columns string
	optional      bool
}

func verifyTables(db *sql.DB, schema string, multiUser, checkPayloads bool, tables []backupTable) error {
	for _, table := range tables {
		if table.optional {
			var present bool
			if e := db.QueryRow("SELECT EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE name=?)", table.name).Scan(&present); e != nil {
				return e
			}
			if !present {
				continue
			}
		}
		rows, e := db.Query("SELECT " + table.columns + " FROM " + schema + "." + table.name + " LIMIT 0")
		if e != nil {
			return fmt.Errorf("服务器备份缺少必要字段: %w", e)
		}
		if e = rows.Close(); e != nil {
			return e
		}
		if checkPayloads {
			if e = verifyBackupPayloads(db, schema, table.name, multiUser); e != nil {
				return e
			}
		}
	}
	return nil
}

// SQLite VACUUM INTO may have completed without a durable filesystem flush.
// Sync before publishing the file or letting retention prune older snapshots.
func publishSnapshot(tmp, dest string) error {
	f, e := os.OpenFile(tmp, os.O_RDWR, 0)
	if e != nil {
		return e
	}
	if e = errors.Join(f.Sync(), f.Close()); e != nil {
		return e
	}
	return os.Rename(tmp, dest)
}

// backupStateFingerprint captures committed live DB state across all core tables
// so snapshot verification can detect stale or partial backups, not just changes.seq.
type backupStateFingerprint struct {
	UsersDigest       string
	Library           string
	ChangeMaxSeq      int64
	ChangeCount       int64
	DevicesCount      int64
	DevicesDigest     string
	DeviceNamesCount  int64
	DeviceNamesDigest string
	OrdersCount       int64
	OrdersDigest      string
	OrderOpsCount     int64
	OrderOpsMax       int64
	ExtrasCount       int64
	ExtrasDigest      string
	ProfilesCount     int64
	ProfilesDigest    string
	AccountsCount     int64
	AccountsDigest    string
	PoliciesDigest    string
	DefaultsDigest    string
}

func hashQueryRows(db *sql.DB, query string, cols int) (int64, string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	vals := make([]sql.NullString, cols)
	ptrs := make([]any, cols)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	h := sha256.New()
	var count int64
	var lenBuf [16]byte
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return 0, "", err
		}
		count++
		for _, v := range vals {
			if !v.Valid {
				h.Write([]byte("N;"))
				continue
			}
			b := strconv.AppendInt(lenBuf[:0], int64(len(v.String)), 10)
			h.Write(b)
			h.Write([]byte{':'})
			_, _ = io.WriteString(h, v.String)
			h.Write([]byte{';'})
		}
		h.Write([]byte{'\n'})
	}
	if err := rows.Err(); err != nil {
		return 0, "", err
	}
	if count == 0 {
		return 0, "", nil
	}
	return count, hex.EncodeToString(h.Sum(nil)), nil
}

func readStateFingerprint(db *sql.DB, schema string) (backupStateFingerprint, error) {
	var fp backupStateFingerprint
	var err error
	if _, fp.UsersDigest, err = hashQueryRows(db, "SELECT id, library, disabled FROM "+schema+".users ORDER BY id", 3); err != nil {
		return fp, err
	}
	if err = db.QueryRow("SELECT id FROM " + schema + ".library LIMIT 1").Scan(&fp.Library); err != nil {
		return fp, fmt.Errorf("缺少曲库标识: %w", err)
	}
	if err = db.QueryRow("SELECT COALESCE(MAX(seq),0), COUNT(*) FROM "+schema+".changes").Scan(&fp.ChangeMaxSeq, &fp.ChangeCount); err != nil {
		return fp, fmt.Errorf("变更记录不可读: %w", err)
	}
	if fp.DevicesCount, fp.DevicesDigest, err = hashQueryRows(db, "SELECT owner, token_hash FROM "+schema+".devices ORDER BY token_hash", 2); err != nil {
		return fp, fmt.Errorf("设备列表不可读: %w", err)
	}
	if fp.OrdersCount, fp.OrdersDigest, err = hashQueryRows(db, "SELECT owner, list, version, updated_at, LENGTH(data) FROM "+schema+".playlist_orders ORDER BY owner, list", 5); err != nil {
		return fp, fmt.Errorf("排序表不可读: %w", err)
	}
	if err = db.QueryRow("SELECT COUNT(*), COALESCE(MAX(version),0) FROM "+schema+".order_ops").Scan(&fp.OrderOpsCount, &fp.OrderOpsMax); err != nil {
		return fp, fmt.Errorf("排序操作表不可读: %w", err)
	}
	if fp.ExtrasCount, fp.ExtrasDigest, err = hashQueryRows(db, "SELECT owner, kind, version, updated_at, device_hash, LENGTH(data) FROM "+schema+".extras ORDER BY owner, kind", 6); err != nil {
		return fp, fmt.Errorf("附加状态表不可读: %w", err)
	}
	var hasDeviceNames, hasProfiles, hasAccounts bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE type='table' AND name='device_names'), EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE type='table' AND name='profiles'), EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE type='table' AND name='accounts')").Scan(&hasDeviceNames, &hasProfiles, &hasAccounts); err != nil {
		return fp, fmt.Errorf("表结构不可读: %w", err)
	}
	if hasDeviceNames {
		if fp.DeviceNamesCount, fp.DeviceNamesDigest, err = hashQueryRows(db, "SELECT hash, name FROM "+schema+".device_names ORDER BY hash", 2); err != nil {
			return fp, fmt.Errorf("设备名称表不可读: %w", err)
		}
	}
	if hasProfiles {
		if fp.ProfilesCount, fp.ProfilesDigest, err = hashQueryRows(db, "SELECT owner, LENGTH(data) FROM "+schema+".profiles ORDER BY owner", 2); err != nil {
			return fp, fmt.Errorf("个人配置表不可读: %w", err)
		}
	}
	if hasAccounts {
		if fp.AccountsCount, fp.AccountsDigest, err = hashQueryRows(db, "SELECT owner, LENGTH(salt), LENGTH(verifier) FROM "+schema+".accounts ORDER BY owner", 3); err != nil {
			return fp, fmt.Errorf("账号表不可读: %w", err)
		}
	}
	var hasPolicies, hasDefaults bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE type='table' AND name='user_policies'), EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE type='table' AND name='server_defaults')").Scan(&hasPolicies, &hasDefaults); err != nil {
		return fp, fmt.Errorf("策略表结构不可读: %w", err)
	}
	if hasPolicies {
		if _, fp.PoliciesDigest, err = hashQueryRows(db, "SELECT owner, device_limit, approval_mode, allow_self_remove, allow_password FROM "+schema+".user_policies ORDER BY owner", 5); err != nil {
			return fp, fmt.Errorf("成员策略表不可读: %w", err)
		}
	}
	if hasDefaults {
		if _, fp.DefaultsDigest, err = hashQueryRows(db, "SELECT public_registration, default_device_limit, default_approval_mode, default_allow_self_remove, default_allow_password FROM "+schema+".server_defaults WHERE id=1", 5); err != nil {
			return fp, fmt.Errorf("默认策略表不可读: %w", err)
		}
	}
	return fp, nil
}

// BackupWithRetention creates an integrity-checked SQLite snapshot and prunes
// oldest backups beyond keep when keep > 0.
func (s *Server) BackupWithRetention(keep int) (string, error) {
	return s.backupWithRetentionMode(keep, io.CopyBuffer, true)
}

// scheduledBackupWithRetention runs the periodic online hot backup using
// lightweight quick_check + schema + streaming fingerprint verification without
// re-decoding every stored payload into heap maps.
func (s *Server) scheduledBackupWithRetention(keep int) (string, error) {
	return s.backupWithRetentionMode(keep, io.CopyBuffer, false)
}

func (s *Server) backupWithRetention(keep int, copyData func(io.Writer, io.Reader, []byte) (int64, error)) (string, error) {
	return s.backupWithRetentionMode(keep, copyData, true)
}

func (s *Server) backupWithRetentionMode(keep int, copyData func(io.Writer, io.Reader, []byte) (int64, error), checkPayloads bool) (string, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	select {
	case <-s.stopCh:
		return "", errors.New("服务器已停止")
	default:
	}

	stamp := time.Now().Format("20060102-150405")
	name := fmt.Sprintf("backup-%s-%s.sqlite", stamp, ID()[:8])
	tmp := filepath.Join(s.dir, "."+name+".tmp")
	final := filepath.Join(s.dir, name)
	defer cleanupSnapshot(tmp)

	// Pause concurrent DB writes briefly, record the committed state fingerprint,
	// checkpoint WAL into the main DB file, and stream-copy with a 32 KiB buffer
	// when WAL is completely flushed. If WAL checkpoint reports busy or uncheckpointed
	// frames (e.g. an external read transaction pins old WAL frames), fall back to
	// SQLite VACUUM INTO which snapshots the latest committed WAL state consistently.
	expected, snapErr := func() (backupStateFingerprint, error) {
		s.dbRW.Lock()
		s.backupActive.Store(true)
		defer func() {
			s.backupActive.Store(false)
			s.dbRW.Unlock()
		}()

		expected, err := readStateFingerprint(s.db, "main")
		if err != nil {
			return backupStateFingerprint{}, fmt.Errorf("读取当前库状态失败: %w", err)
		}

		var busy, logFrames, checkpointed int
		chkErr := s.db.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed)
		walFullyFlushed := chkErr == nil && busy == 0 && (logFrames <= 0 || checkpointed == logFrames)

		if walFullyFlushed {
			src, err := os.Open(filepath.Join(s.dir, "server.sqlite"))
			if err != nil {
				return backupStateFingerprint{}, err
			}
			defer src.Close()
			dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			if err != nil {
				return backupStateFingerprint{}, err
			}
			var buf [32 << 10]byte
			_, cErr := copyData(dst, src, buf[:])
			if closeErr := dst.Close(); cErr == nil {
				cErr = closeErr
			}
			if cErr != nil {
				return backupStateFingerprint{}, cErr
			}
		} else {
			if vacErr := vacuumInto(s.db, tmp); vacErr != nil {
				return backupStateFingerprint{}, fmt.Errorf("热备份忙且一致快照失败 (busy=%d log=%d checkpointed=%d): %w", busy, logFrames, checkpointed, vacErr)
			}
		}

		return expected, nil
	}()
	if snapErr != nil {
		return "", snapErr
	}
	if err := useRollbackJournal(tmp); err != nil {
		s.releaseMemNow()
		return "", fmt.Errorf("备份完整性校验失败: %w", err)
	}
	if err := verifyBackupSnapshotMode(tmp, expected, checkPayloads); err != nil {
		s.releaseMemNow()
		return "", err
	}
	if err := publishSnapshot(tmp, final); err != nil {
		s.releaseMemNow()
		return "", err
	}
	if keep > 0 {
		_ = pruneBackups(s.dir, keep, final)
	}
	s.logf("backup created file=%s keep=%d", filepath.Base(final), keep)
	s.releaseMemNow()
	return final, nil
}

// verifyBackupSnapshot opens tmp read-only outside s.dbRW with low-memory PRAGMAs
// and ensures the snapshot is structurally sound and matches the live DB fingerprint.
func verifyBackupSnapshot(path string, expected backupStateFingerprint) error {
	return verifyBackupSnapshotMode(path, expected, true)
}

func verifyBackupSnapshotMode(path string, expected backupStateFingerprint, checkPayloads bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return errors.New("备份文件为空")
	}
	vdb, err := sql.Open("sqlite", snapshotDSN(path))
	if err != nil {
		return fmt.Errorf("打开备份快照校验失败: %w", err)
	}
	defer vdb.Close()
	vdb.SetMaxOpenConns(1)
	if _, err := vdb.Exec("PRAGMA cache_size=-64; PRAGMA mmap_size=0; PRAGMA temp_store=FILE;"); err != nil {
		return fmt.Errorf("配置备份校验内存参数失败: %w", err)
	}
	var integrity string
	if err := vdb.QueryRow("PRAGMA quick_check").Scan(&integrity); err != nil {
		return fmt.Errorf("备份完整性校验失败: %w", err)
	}
	if !strings.EqualFold(integrity, "ok") {
		return fmt.Errorf("备份损坏: %s", integrity)
	}
	if err := verifySpaceSchemaWithPayloads(vdb, "main", checkPayloads); err != nil {
		return err
	}
	actual, err := readStateFingerprint(vdb, "main")
	if err != nil {
		return fmt.Errorf("备份状态校验失败: %w", err)
	}
	if actual != expected {
		return fmt.Errorf("备份快照内容过旧或不一致: rev %d/%d changes %d/%d devices %d/%d device_names %d/%d orders %d/%d extras %d/%d profiles %d/%d accounts %d/%d",
			actual.ChangeMaxSeq, expected.ChangeMaxSeq,
			actual.ChangeCount, expected.ChangeCount,
			actual.DevicesCount, expected.DevicesCount,
			actual.DeviceNamesCount, expected.DeviceNamesCount,
			actual.OrdersCount, expected.OrdersCount,
			actual.ExtrasCount, expected.ExtrasCount,
			actual.ProfilesCount, expected.ProfilesCount,
			actual.AccountsCount, expected.AccountsCount)
	}
	return nil
}

// ListBackups returns backup-*.sqlite files ordered newest first.
func ListBackups(dir string) ([]BackupInfo, error) { return listSnapshots(dir, "backup-") }

func listSnapshots(dir, prefix string) ([]BackupInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []BackupInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) || !strings.HasSuffix(e.Name(), ".sqlite") {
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

// ListRestorePoints returns the newest copies that restores made of the data
// they replaced, newest first. Restoring one undoes that restore.
func ListRestorePoints(dir string) ([]BackupInfo, error) {
	list, err := listSnapshots(dir, "pre-restore-")
	return list[:min(len(list), 3)], err
}

func pruneBackups(dir string, keep int, newest string) error {
	list, err := ListBackups(dir)
	if err != nil || len(list) <= keep {
		return err
	}
	// A tied timestamp or clock rollback must not prune the file just returned.
	remaining := keep - 1
	for _, item := range list {
		if item.Path == newest {
			continue
		}
		if remaining > 0 {
			remaining--
			continue
		}
		cleanupSnapshot(item.Path)
	}
	return nil
}

// RestoreServerBackup verifies a backup snapshot against the current server
// directory. When confirm is false, it returns the verified preview without
// touching server.sqlite. When confirm is true, it creates a pre-restore
// backup of server.sqlite first (if present) and replaces it safely.
// Call this only when no Server instance holds dir open.
func RestoreServerBackup(dir, backupPath string, confirm bool) (BackupInfo, error) {
	return restoreServerBackup(dir, backupPath, confirm, publishSnapshot)
}

func restoreServerBackup(dir, backupPath string, confirm bool, publish func(string, string) error) (BackupInfo, error) {
	info, err := VerifyBackup(backupPath)
	if err != nil {
		return BackupInfo{}, err
	}
	if confirm {
		lock, err := lockDirectory(dir)
		if err != nil {
			return info, err
		}
		defer lock.Close()
	}
	livePath := filepath.Join(dir, "server.sqlite")
	live, statErr := os.Lstat(livePath)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return info, statErr
	}
	if live != nil {
		if !live.Mode().IsRegular() {
			return info, errors.New("当前库不是普通文件，无法安全恢复")
		}
		source, e := os.Lstat(backupPath)
		if e != nil {
			return info, e
		}
		if !source.Mode().IsRegular() || os.SameFile(source, live) {
			return info, errors.New("请使用独立的备份文件，不能从当前数据库或其链接恢复")
		}
		cur, curErr := VerifyBackup(livePath)
		if curErr != nil {
			return info, fmt.Errorf("当前库无法校验，已保留原库，请在独立空目录恢复: %w", curErr)
		}
		info.CurrentUsers = cur.Users
		if cur.Library != info.Library {
			return info, fmt.Errorf("曲库标识不匹配：当前 %s，备份 %s", cur.Library[:min(12, len(cur.Library))], info.Library[:min(12, len(info.Library))])
		}
	}
	// The administrator's personal export has the same library id as the whole
	// server, but contains nobody else.
	if info.SchemaVersion == 0 && info.CurrentUsers > 1 {
		return info, fmt.Errorf("当前服务器有 %d 位成员，而该备份只含一位用户的数据，请恢复到新的空目录", info.CurrentUsers)
	}
	var missing []string
	for _, database := range []string{livePath, backupPath} {
		if live == nil && database == livePath {
			continue
		}
		name, err := missingRestoreGuard(dir, database)
		if err != nil {
			return info, err
		}
		if name != "" && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
	}
	info.MissingRecord = strings.Join(missing, "、")
	if !confirm {
		return info, nil
	}
	var pre string
	if live != nil {
		pre = filepath.Join(dir, fmt.Sprintf("pre-restore-%s-%s.sqlite", time.Now().Format("20060102-150405"), ID()[:6]))
		tmp := pre + ".partial"
		defer cleanupSnapshot(tmp)
		db, err := openServerDB(livePath)
		if err != nil {
			return info, fmt.Errorf("无法打开当前库以生成恢复前备份: %w", err)
		}
		vacErr := vacuumInto(db, tmp)
		if vacErr == nil {
			// A pinned reader or full volume can leave committed changes
			// (including revocations) only in the WAL. Never unlink it.
			var busy, frames, done int
			if _, vacErr = db.Exec("PRAGMA busy_timeout=0"); vacErr == nil {
				vacErr = db.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &done)
				if vacErr == nil && (busy != 0 || frames != done) {
					vacErr = errors.New("数据库日志仍被占用")
				}
			}
		}
		if e := errors.Join(vacErr, db.Close()); e != nil {
			return info, fmt.Errorf("恢复前备份失败，已中止恢复: %w", e)
		}
		if err := useRollbackJournal(tmp); err != nil {
			return info, fmt.Errorf("恢复前备份失败，已中止恢复: %w", err)
		}
		if _, err := VerifyBackup(tmp); err != nil {
			return info, fmt.Errorf("恢复前备份校验失败，已中止恢复: %w", err)
		}
		if e := publish(tmp, pre); e != nil {
			return info, fmt.Errorf("保存恢复前备份失败: %w", e)
		}
	}
	stage := filepath.Join(dir, ".restore-"+ID()[:8]+".sqlite")
	defer cleanupSnapshot(stage)
	// A restore must preserve the original snapshot byte-for-byte. Never
	// switch its journal mode or run the live database startup pragmas here.
	srcDB, err := sql.Open("sqlite", snapshotDSN(backupPath))
	if err != nil {
		return info, err
	}
	srcDB.SetMaxOpenConns(1)
	if _, err := srcDB.Exec("PRAGMA cache_size=-64; PRAGMA mmap_size=0; PRAGMA temp_store=FILE;"); err != nil {
		_ = srcDB.Close()
		return info, err
	}
	vacErr := vacuumInto(srcDB, stage)
	if e := errors.Join(vacErr, srcDB.Close()); e != nil {
		return info, e
	}
	if err := filterRestoredAccess(stage, pre, info.SchemaVersion); err != nil {
		return info, err
	}
	guard, err := guardRestoredSync(dir, stage, pre, info.SchemaVersion)
	if err != nil {
		return info, fmt.Errorf("无法核对设备的同步进度，已中止恢复: %w", err)
	}
	restored := false
	defer func() {
		if !restored {
			_ = os.Remove(guard.path)
		}
	}()
	info.StaleDevices = guard.stale
	staged, err := VerifyBackup(stage)
	if err != nil {
		return info, err
	}
	if staged.Library != info.Library || staged.SchemaVersion != info.SchemaVersion || staged.Revision != info.Revision || staged.Changes != info.Changes || staged.Users != info.Users {
		return info, errors.New("恢复期间备份发生变化，请重新预览")
	}
	// A successful checkpoint and final SQLite close remove the live
	// sidecars. Refuse to replace the main file if that did not happen.
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, e := os.Lstat(livePath + suffix); !errors.Is(e, os.ErrNotExist) {
			return info, errors.New("检测到未关闭的数据库日志，已保留原库，请关闭其他访问后重试")
		}
	}
	if err := publish(stage, livePath); err != nil {
		return info, err
	}
	restored = true
	debug.FreeOSMemory()
	return info, nil
}

// Only for random temporary paths owned by this restore operation.
func cleanupSnapshot(path string) {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		_ = os.Remove(path + suffix)
	}
}

// A rollback must not re-enable a disabled account, revive a revoked device
// or make a spent invitation redeemable again. A clean deployment has no
// newer local authorization state to intersect with the backup.
func filterRestoredAccess(stage, pre string, version int) error {
	db, err := sql.Open("sqlite", stage)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// All authorization changes must be in the single file being renamed.
	var mode string
	if e := db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode); e != nil || mode != "delete" {
		return errors.New("无法切换恢复临时库的日志模式")
	}
	var hasInvite bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='invite')").Scan(&hasInvite); err != nil {
		return err
	}
	if hasInvite {
		if _, err = db.Exec("DELETE FROM invite"); err != nil {
			return err
		}
	}
	if pre == "" {
		return nil
	}
	if _, err = db.Exec("ATTACH DATABASE ? AS newer", pre); err != nil {
		return err
	}
	var current int
	if err := db.QueryRow("PRAGMA newer.user_version").Scan(&current); err != nil {
		return err
	}
	hash, other := "hash", "hash"
	if version == 2 {
		hash = "token_hash"
	}
	if current == 2 {
		other = "token_hash"
	}
	// A matching token must still belong to the same user and library.
	scope := ""
	switch {
	case version == 2 && current == 2:
		scope = " AND n.owner=devices.owner AND EXISTS(SELECT 1 FROM main.users u JOIN newer.users nu ON nu.id=u.id AND nu.library=u.library WHERE u.id=n.owner)"
	case current == 2:
		scope = " AND n.owner='admin'"
	case version == 2:
		scope = " AND devices.owner='admin'"
	}
	if _, err = db.Exec("DELETE FROM main.devices WHERE NOT EXISTS (SELECT 1 FROM newer.devices n WHERE n." + other + "=devices." + hash + scope + ")"); err != nil {
		return err
	}
	if version != 2 {
		return nil
	}
	// A rollback targets music data, not previously replaced passwords or
	// superseded login counters. Only retain current grants for matching spaces.
	if _, err = db.Exec(accountSchema); err != nil {
		return err
	}
	if _, err = db.Exec("DELETE FROM main.accounts; DELETE FROM main.login_limits"); err != nil {
		return err
	}
	if current != 2 {
		_, err = db.Exec("UPDATE main.users SET disabled=1 WHERE id!='admin'")
		return err
	}
	if _, err = db.Exec("UPDATE main.users SET disabled=1 WHERE NOT EXISTS(SELECT 1 FROM newer.users n WHERE n.id=users.id AND n.library=users.library AND n.disabled=0)"); err != nil {
		return err
	}
	var accounts, limits bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM newer.sqlite_master WHERE type='table' AND name='accounts'), EXISTS(SELECT 1 FROM newer.sqlite_master WHERE type='table' AND name='login_limits')").Scan(&accounts, &limits); err != nil {
		return err
	}
	if accounts {
		if _, err = db.Exec(`INSERT INTO main.accounts(owner,salt,verifier)
 SELECT a.owner,a.salt,a.verifier FROM newer.accounts a JOIN newer.users n ON n.id=a.owner
 JOIN main.users u ON u.id=n.id AND u.library=n.library AND u.name=n.name`); err != nil {
			return err
		}
	}
	if limits {
		if _, err = db.Exec("INSERT INTO main.login_limits SELECT bucket,expires,failures FROM newer.login_limits"); err != nil {
			return err
		}
	}
	if _, err = db.Exec(familyAuthSchema); err != nil {
		return err
	}
	if _, err = db.Exec("DELETE FROM main.approval_requests"); err != nil {
		return err
	}
	if _, err = db.Exec("DELETE FROM main.device_meta WHERE hash NOT IN (SELECT token_hash FROM main.devices)"); err != nil {
		return err
	}
	var hasNewerPolicies, hasNewerDefaults bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM newer.sqlite_master WHERE type='table' AND name='user_policies'), EXISTS(SELECT 1 FROM newer.sqlite_master WHERE type='table' AND name='server_defaults')").Scan(&hasNewerPolicies, &hasNewerDefaults); err != nil {
		return err
	}
	if hasNewerDefaults {
		if _, err = db.Exec(`INSERT INTO main.server_defaults(id,public_registration,default_device_limit,default_approval_mode,default_allow_self_remove,default_allow_password)
 SELECT 1,0,default_device_limit,default_approval_mode,default_allow_self_remove,default_allow_password
 FROM newer.server_defaults WHERE id=1
 ON CONFLICT(id) DO UPDATE SET
  public_registration=0,
  default_device_limit=excluded.default_device_limit,
  default_approval_mode=excluded.default_approval_mode,
  default_allow_self_remove=excluded.default_allow_self_remove,
  default_allow_password=excluded.default_allow_password`); err != nil {
			return err
		}
	}
	if hasNewerPolicies {
		// Clear usernames on rows about to be updated or colliding (case-insensitively)
		// so ON CONFLICT(owner) DO UPDATE never hits UNIQUE(username) or drops rows.
		if _, err = db.Exec(`UPDATE main.user_policies SET username=NULL
 WHERE owner IN (
  SELECT np.owner FROM newer.user_policies np
  JOIN newer.users nu ON nu.id=np.owner
  JOIN main.users u ON u.id=np.owner AND u.library=nu.library
 )
 OR (username IS NOT NULL AND EXISTS (
  SELECT 1 FROM newer.user_policies np
  JOIN newer.users nu ON nu.id=np.owner
  JOIN main.users u ON u.id=np.owner AND u.library=nu.library
  WHERE np.username IS NOT NULL AND main.user_policies.username = np.username COLLATE NOCASE
 ))`); err != nil {
			return err
		}
		if _, err = db.Exec(`INSERT INTO main.user_policies(owner,nickname,username,joined_at,device_limit,approval_mode,allow_self_remove,allow_password)
 SELECT np.owner,np.nickname,np.username,np.joined_at,np.device_limit,np.approval_mode,np.allow_self_remove,np.allow_password
 FROM newer.user_policies np
 JOIN newer.users nu ON nu.id=np.owner
 JOIN main.users u ON u.id=np.owner AND u.library=nu.library
 ON CONFLICT(owner) DO UPDATE SET
  nickname=excluded.nickname,
  username=excluded.username,
  joined_at=excluded.joined_at,
  device_limit=excluded.device_limit,
  approval_mode=excluded.approval_mode,
  allow_self_remove=excluded.allow_self_remove,
  allow_password=excluded.allow_password`); err != nil {
			return err
		}
	}
	return nil
}
