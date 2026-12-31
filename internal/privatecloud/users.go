//go:build !android

package privatecloud

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const legacySchema = `CREATE TABLE IF NOT EXISTS devices(hash TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS invite(hash TEXT PRIMARY KEY,expires INTEGER);
 CREATE TABLE IF NOT EXISTS library(id TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY,id TEXT UNIQUE,data BLOB);
 CREATE TABLE IF NOT EXISTS playlist_orders(list TEXT PRIMARY KEY,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,data BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS order_ops(id TEXT PRIMARY KEY,version INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS extras(kind TEXT PRIMARY KEY,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,device_hash TEXT NOT NULL,data BLOB NOT NULL);
 INSERT INTO library SELECT ? WHERE NOT EXISTS(SELECT 1 FROM library)`

const deviceOwnerSQL = "SELECT owner FROM devices JOIN users ON users.id=devices.owner WHERE token_hash=? AND disabled=0"

type User struct {
	ID, Name, Library string
	Admin, Disabled   bool
	DeviceCount       int    `json:"deviceCount,omitempty"`
	OnlineCount       int    `json:"onlineCount,omitempty"`
	LastSeenAt        int64  `json:"lastSeenAt,omitempty"` // of any of the devices
	Nickname          string `json:"nickname,omitempty"`
	Username          string `json:"username,omitempty"`
	HasPassword       bool   `json:"hasPassword,omitempty"`
	JoinedAt          int64  `json:"joinedAt,omitempty"`
	DeviceLimit       int    `json:"deviceLimit"`
	ApprovalMode      string `json:"approvalMode,omitempty"`
	AllowSelfRemove   bool   `json:"allowSelfRemove"`
	AllowPassword     bool   `json:"allowPassword"`
}

func initializeUsers(db *sql.DB, dir string) (err error) {
	var ver, existing int
	if err := db.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return err
	}
	if ver == 2 {
		return nil
	}
	if ver != 0 {
		return errors.New("无法识别此服务器数据库版本")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		name := "pre-users-" + ID()[:12] + ".sqlite"
		pre, tmp := filepath.Join(dir, name), filepath.Join(dir, "."+name+".tmp")
		defer os.Remove(tmp)
		earlier, _ := fs.Glob(os.DirFS(dir), "pre-users-*.sqlite")
		if err := vacuumInto(db, tmp); err != nil {
			return err
		}
		if err := useRollbackJournal(tmp); err != nil {
			return err
		}
		if _, err := VerifyBackup(tmp); err != nil {
			return err
		}
		if err := publishSnapshot(tmp, pre); err != nil {
			return err
		}
		// Service managers retry a failed start for ever. While the database is
		// still the old one, one copy is enough; more would only fill the disk.
		defer func() {
			if err == nil || len(earlier) == 0 {
				return
			}
			_, _ = db.Exec("ROLLBACK")
			if db.QueryRow("PRAGMA user_version").Scan(&ver) == nil && ver == 0 {
				_ = os.Remove(pre)
			}
		}()
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(legacySchema, ID()); err != nil {
		return err
	}
	// Renaming hash also prevents a legacy binary from authenticating devices
	// against a database where it would read unscoped rows.
	_, err = tx.Exec(`
CREATE TABLE users(id TEXT PRIMARY KEY,name TEXT NOT NULL UNIQUE COLLATE NOCASE,library TEXT NOT NULL UNIQUE,disabled INTEGER NOT NULL DEFAULT 0);
INSERT INTO users SELECT 'admin','管理员',id,0 FROM library;
CREATE TABLE server_identity(id TEXT PRIMARY KEY);
INSERT INTO server_identity VALUES(?);
ALTER TABLE devices RENAME COLUMN hash TO token_hash;
ALTER TABLE devices ADD COLUMN owner TEXT NOT NULL DEFAULT 'admin';
ALTER TABLE invite ADD COLUMN owner TEXT NOT NULL DEFAULT 'admin';
ALTER TABLE invite ADD COLUMN code TEXT;
CREATE UNIQUE INDEX invite_code ON invite(code);
CREATE TABLE attempts(until_at INTEGER, failures INTEGER);
INSERT INTO attempts VALUES(0,0);
ALTER TABLE changes RENAME TO old_changes;
CREATE TABLE changes(owner TEXT NOT NULL,seq INTEGER NOT NULL,id TEXT NOT NULL,data BLOB, PRIMARY KEY(owner,seq), UNIQUE(owner,id));
INSERT INTO changes SELECT 'admin',seq,id,data FROM old_changes;
DROP TABLE old_changes;
ALTER TABLE playlist_orders RENAME TO old_orders;
CREATE TABLE playlist_orders(owner TEXT NOT NULL,list TEXT NOT NULL,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,data BLOB NOT NULL, PRIMARY KEY(owner,list));
INSERT INTO playlist_orders SELECT 'admin',list,version,updated_at,data FROM old_orders;
DROP TABLE old_orders;
ALTER TABLE order_ops RENAME TO old_ops;
CREATE TABLE order_ops(owner TEXT NOT NULL,id TEXT NOT NULL,version INTEGER NOT NULL, PRIMARY KEY(owner,id));
INSERT INTO order_ops SELECT 'admin',id,version FROM old_ops;
DROP TABLE old_ops;
ALTER TABLE extras RENAME TO old_extras;
CREATE TABLE extras(owner TEXT NOT NULL,kind TEXT NOT NULL,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,device_hash TEXT NOT NULL,data BLOB NOT NULL, PRIMARY KEY(owner,kind));
INSERT INTO extras SELECT 'admin',kind,version,updated_at,device_hash,data FROM old_extras;
DROP TABLE old_extras;
PRAGMA user_version=2;`, ID())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Server) Users() ([]User, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if err := s.cleanupExpiredApprovalsLocked(""); err != nil {
		return nil, err
	}
	cutoff := time.Now().Unix() - deviceOnlineWindowSec
	rows, err := s.db.Query(`SELECT u.id, u.name, u.library, u.disabled,
  COALESCE(d.n, 0),
  COALESCE(o.n, 0),
  COALESCE(o.seen, 0),
  COALESCE(NULLIF(up.nickname,''), u.name),
  COALESCE(up.username, ''),
  EXISTS(SELECT 1 FROM accounts a WHERE a.owner=u.id),
  COALESCE(up.joined_at, 0),
  COALESCE(up.device_limit, CASE WHEN u.id='admin' THEN 0 ELSE 2 END),
  COALESCE(up.approval_mode, CASE WHEN u.id='admin' THEN 'self' ELSE 'device' END),
  COALESCE(up.allow_self_remove, 1),
  COALESCE(up.allow_password, 1)
FROM users u
LEFT JOIN user_policies up ON up.owner=u.id
LEFT JOIN (SELECT owner, count(*) n FROM devices GROUP BY owner) d ON d.owner=u.id
LEFT JOIN (SELECT d.owner, sum(m.last_seen_at>=?) n, max(m.last_seen_at) seen FROM devices d JOIN device_meta m ON m.hash=d.token_hash GROUP BY d.owner) o ON o.owner=u.id
ORDER BY u.rowid`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var hasPwd, allowSelfRem, allowPwd int
		if err := rows.Scan(&u.ID, &u.Name, &u.Library, &u.Disabled, &u.DeviceCount, &u.OnlineCount, &u.LastSeenAt,
			&u.Nickname, &u.Username, &hasPwd, &u.JoinedAt, &u.DeviceLimit, &u.ApprovalMode,
			&allowSelfRem, &allowPwd); err != nil {
			return nil, err
		}
		u.Admin = u.ID == "admin"
		u.HasPassword = hasPwd != 0
		u.AllowSelfRemove = allowSelfRem != 0
		u.AllowPassword = allowPwd != 0
		out = append(out, u)
	}
	return out, rows.Err()
}
func (s *Server) CreateUser(name string) (User, error) {
	name = strings.TrimSpace(name)
	if !validNickname(name) {
		return User{}, errors.New("请输入 1 到 48 字的用户名")
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var conflict int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.name=? OR up.username=?`, name, name).Scan(&conflict); err != nil {
		return User{}, err
	}
	if conflict > 0 {
		return User{}, errors.New("创建用户失败，请检查用户名是否重复")
	}
	u := User{ID: ID(), Name: name, Library: ID()}
	if _, err := tx.Exec("INSERT INTO users(id,name,library) VALUES(?,?,?)", u.ID, name, u.Library); err != nil {
		return User{}, err
	}
	var allowSelfRem, allowPwd int
	if err := tx.QueryRow(`SELECT COALESCE(NULLIF(nickname,''), ?), COALESCE(joined_at,0), COALESCE(device_limit,2), COALESCE(approval_mode,'device'), COALESCE(allow_self_remove,1), COALESCE(allow_password,1) FROM user_policies WHERE owner=?`, name, u.ID).
		Scan(&u.Nickname, &u.JoinedAt, &u.DeviceLimit, &u.ApprovalMode, &allowSelfRem, &allowPwd); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	u.AllowSelfRemove = allowSelfRem != 0
	u.AllowPassword = allowPwd != 0
	return u, nil
}
func (s *Server) SetUserDisabled(id string, disabled bool) error {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE users SET disabled=? WHERE id=? AND id!='admin'", disabled, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("无法更改该用户")
	}
	if disabled {
		if _, err = tx.Exec("DELETE FROM invite WHERE owner=?", id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if disabled {
		a := &s.accounts
		a.invitations.Lock()
		delete(a.resets, id)
		a.invitations.Unlock()
	}
	return nil
}

var errNicknameMismatch = errors.New("昵称不匹配，请核对后再删除")

// DeleteUser removes one ordinary member from the live database. Existing
// backups are immutable. Compare the displayed name again inside the transaction.
func (s *Server) DeleteUser(id, confirmation string) error {
	confirmation = strings.TrimSpace(confirmation)
	if id == "" || id == "admin" || confirmation == "" {
		return errors.New("请选择普通成员并输入成员昵称")
	}
	s.dbRW.Lock()
	defer s.dbRW.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name, library string
	err = tx.QueryRow(`SELECT COALESCE(NULLIF(p.nickname,''),u.name),u.library
        FROM users u LEFT JOIN user_policies p ON p.owner=u.id WHERE u.id=? AND u.id!='admin'`, id).Scan(&name, &library)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("成员已不存在，请刷新")
	}
	if err != nil {
		return err
	}
	if confirmation != strings.TrimSpace(name) {
		return errNicknameMismatch
	}
	// Device and invitation triggers also clear device names, metadata and self invites.
	for _, table := range []string{"invite", "devices", "approval_requests", "accounts", "profiles", "changes", "playlist_orders", "order_ops", "extras", "user_policies", "user_storage"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE owner=?", id); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DELETE FROM users WHERE id=? AND id!='admin'", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a := &s.accounts
	a.invitations.Lock()
	defer a.invitations.Unlock()
	delete(a.resets, id)
	for key, grant := range a.approvedTokens {
		if grant.Library == library {
			delete(a.approvedTokens, key)
		}
	}
	return nil
}

func (s *Server) UserRevision(id string) (int64, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	var v int64
	err := s.db.QueryRow("SELECT COALESCE(MAX(seq),0) FROM changes WHERE owner=?", id).Scan(&v)
	return v, err
}
func (s *Server) UserDevices(id string) ([]string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if err := s.cleanupExpiredApprovalsLocked(id); err != nil {
		return nil, err
	}
	rows, err := s.db.Query("SELECT token_hash FROM devices WHERE owner=? ORDER BY rowid", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
func (s *Server) InviteUser(id string) (Pairing, error) { return s.inviteUser(id, true) }
func (s *Server) inviteUser(id string, short bool) (Pairing, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return Pairing{}, err
	}
	defer tx.Rollback()
	return s.issueInvite(tx, id, short, "")
}
func (s *Server) issueInvite(tx *sql.Tx, id string, short bool, issuer string) (Pairing, error) {
	var err error
	now := time.Now()
	if _, err = tx.Exec("DELETE FROM invite WHERE owner=? OR expires<=?", id, now.Unix()); err != nil {
		return Pairing{}, err
	}
	secret := ID()
	base, err := s.linkBase()
	if err != nil {
		return Pairing{}, err
	}
	p := Pairing{Link: base + "#" + secret, Expires: now.Add(5 * time.Minute).Unix()}
	var code any
	if short {
		for range 16 {
			n, err := rand.Int(rand.Reader, big.NewInt(1000000))
			if err != nil {
				return Pairing{}, err
			}
			cand := fmt.Sprintf("%06d", n.Int64())
			candHash := digest(cand)
			a := &s.accounts
			a.invitations.Lock()
			_, memDup := a.pendingCode[candHash]
			a.invitations.Unlock()
			if memDup {
				continue
			}
			var dbDup int
			if err := tx.QueryRow("SELECT COUNT(*) FROM invite WHERE code=?", candHash).Scan(&dbDup); err != nil {
				return Pairing{}, err
			}
			if dbDup > 0 {
				continue
			}
			p.Code = cand
			code = candHash
			break
		}
		if p.Code == "" {
			return Pairing{}, ErrAccountBusy
		}
	}
	res, err := tx.Exec("INSERT INTO invite(hash,expires,owner,code) SELECT ?,?,id,? FROM users WHERE id=? AND disabled=0", digest(secret), p.Expires, code, id)
	if err != nil {
		return Pairing{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Pairing{}, errors.New("用户不存在或已禁用")
	}
	if issuer != "" {
		if _, err = tx.Exec("INSERT INTO self_invites(hash,issuer) VALUES(?,?)", digest(secret), issuer); err != nil {
			return Pairing{}, err
		}
	}
	return p, tx.Commit()
}
func (s *Server) redeem(token, name, platform string) (PairResult, error) {
	isShort := shortCode(token)
	if !isShort {
		// Path 1 (high-entropy member invite link #register-<token>): unaffected by short-code lockout.
		if strings.HasPrefix(token, "register-") {
			if tokenHash, meta, ok := s.lookupMemberInvite(token); ok {
				return s.redeemMemberInvite(tokenHash, meta, name, platform)
			}
			return PairResult{}, ErrUnauthorized
		}
	}

	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return PairResult{}, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	field := "hash"
	if isShort {
		field = "code"
		// Enforce the shared 5-failure lockout BEFORE checking either member-invite
		// short codes or existing-member device pairing codes. High-entropy links
		// stay available during lockout.
		var until int64
		var failures int
		if err := tx.QueryRow("SELECT until_at,failures FROM attempts").Scan(&until, &failures); err != nil {
			return PairResult{}, err
		}
		if until > now+300 {
			until = 0 // recorded while the clock was ahead
		}
		if until > now && failures >= 5 {
			return PairResult{}, &PairLockedError{Seconds: int(until - now)}
		}
		if until <= now {
			if _, err = tx.Exec("UPDATE attempts SET until_at=?,failures=0", now+300); err != nil {
				return PairResult{}, err
			}
		}
		// Path 1 (6-digit member invite code): checked only when short-code attempts are not locked.
		if tokenHash, meta, ok := s.lookupMemberInvite(token); ok {
			return s.redeemMemberInviteTx(tx, tokenHash, meta, name, platform)
		}
	}
	var inviteHash, owner, lib, displayName, approvalMode string
	var username sql.NullString
	var deviceLimit, hasPwd int
	err = tx.QueryRow(`SELECT i.hash, i.owner, u.library,
  COALESCE(NULLIF(up.nickname,''), u.name), up.username,
  COALESCE(up.device_limit, CASE WHEN u.id='admin' THEN 0 ELSE 2 END),
  COALESCE(up.approval_mode, CASE WHEN u.id='admin' THEN 'self' ELSE 'device' END),
  EXISTS(SELECT 1 FROM accounts a WHERE a.owner=u.id)
FROM invite i
JOIN users u ON u.id=i.owner
LEFT JOIN user_policies up ON up.owner=u.id
WHERE i.`+field+`=? AND i.expires>? AND u.disabled=0`, digest(token), now).Scan(
		&inviteHash, &owner, &lib, &displayName, &username, &deviceLimit, &approvalMode, &hasPwd)
	if errors.Is(err, sql.ErrNoRows) {
		if field == "code" {
			if _, err = tx.Exec("UPDATE attempts SET failures=failures+1"); err != nil {
				return PairResult{}, err
			}
			if err = tx.Commit(); err != nil {
				return PairResult{}, err
			}
		}
		return PairResult{}, ErrUnauthorized
	}
	if err != nil {
		return PairResult{}, err
	}
	// Reclaim expired unclaimed approved devices before checking member quota.
	if err := s.cleanupExpiredApprovalsTx(tx, owner, now); err != nil {
		return PairResult{}, err
	}
	// Single-transaction device quota enforcement: pairing link/code can NEVER bypass device limit.
	var currentCount int
	if err := tx.QueryRow("SELECT COUNT(*) FROM devices WHERE owner=?", owner).Scan(&currentCount); err != nil {
		return PairResult{}, err
	}
	if deviceLimit > 0 && currentCount >= deviceLimit {
		_ = tx.Commit()
		return PairResult{}, &DeviceLimitError{Current: currentCount, Limit: deviceLimit, User: displayName}
	}
	// Check whether this invite was issued by a member's own device vs the administrator.
	var issuer string
	_ = tx.QueryRow("SELECT COALESCE((SELECT issuer FROM self_invites WHERE hash=?),'')", inviteHash).Scan(&issuer)
	if _, err = tx.Exec("DELETE FROM invite WHERE owner=?", owner); err != nil {
		return PairResult{}, err
	}
	if issuer != "" && owner != "admin" && approvalMode == ApprovalAdmin {
		pendingErr, err := s.createPendingDeviceApprovalTx(tx, owner, ApprovalAdmin, name, platform, currentCount, deviceLimit)
		if err != nil {
			return PairResult{}, err
		}
		return PairResult{}, pendingErr
	}
	key := ID()
	keyHash := digest(key)
	if _, err = tx.Exec("INSERT INTO devices(token_hash,owner) VALUES(?,?)", keyHash, owner); err != nil {
		return PairResult{}, err
	}
	if name != "" {
		if _, err = tx.Exec("INSERT INTO device_names(hash,name) VALUES(?,?)", keyHash, name); err != nil {
			return PairResult{}, err
		}
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO device_meta(hash,platform,created_at,last_seen_at) VALUES(?,?,?,?)", keyHash, platform, now, now); err != nil {
		return PairResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return PairResult{}, err
	}
	return PairResult{
		Device:         Device{Base: s.Base, Token: key, Library: lib},
		FirstJoin:      false,
		CanSetPassword: false,
		HasPassword:    hasPwd != 0,
		Nickname:       displayName,
		Username:       username.String,
	}, nil
}

func (s *Server) DeviceName(hash string) (string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	var name string
	err := s.db.QueryRow("SELECT COALESCE((SELECT name FROM device_names WHERE hash=?),'')", hash).Scan(&name)
	return name, err
}

func (s *Server) RenameDevice(hash, name string) error {
	return s.RenameDeviceBy("", hash, name, "admin")
}

// RenameDeviceBy updates a device's display name. When owner is non-empty, it
// verifies that the device belongs to that member before updating.
func (s *Server) RenameDeviceBy(owner, hash, name, source string) error {
	owner = strings.TrimSpace(owner)
	hash = strings.TrimSpace(hash)
	if !validLowerHex64(hash) {
		return errors.New("设备标识无效")
	}
	if owner != "" && !validMemberID(owner) {
		return errors.New("成员标识无效")
	}
	name = strings.TrimSpace(name)
	if name == "" || !validDeviceName(name) {
		return errors.New("设备名称需为 1 到 48 个字符")
	}
	if source == "" {
		source = "admin"
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var actualOwner string
	if owner != "" {
		err = tx.QueryRow("SELECT owner FROM devices WHERE token_hash=? AND owner=?", hash, owner).Scan(&actualOwner)
	} else {
		err = tx.QueryRow("SELECT owner FROM devices WHERE token_hash=?", hash).Scan(&actualOwner)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("该设备不存在或已移除")
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO device_names(hash,name) VALUES(?,?) ON CONFLICT(hash) DO UPDATE SET name=excluded.name", hash, name); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.logf("device renamed source=%s owner=%s prefix=%s", source, actualOwner, hash[:min(12, len(hash))])
	return nil
}

func (s *Server) deviceNames() (map[string]string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	rows, err := s.db.Query("SELECT hash,name FROM device_names")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var hash, name string
		if err := rows.Scan(&hash, &name); err != nil {
			return nil, err
		}
		out[hash] = name
	}
	return out, rows.Err()
}
