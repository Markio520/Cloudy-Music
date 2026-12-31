//go:build !android

package privatecloud

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const familyAuthSchema = `
CREATE TABLE IF NOT EXISTS server_defaults(
  id INTEGER PRIMARY KEY CHECK(id=1),
  public_registration INTEGER NOT NULL DEFAULT 0 CHECK(public_registration=0),
  default_device_limit INTEGER NOT NULL DEFAULT 2 CHECK(default_device_limit>=0),
  default_approval_mode TEXT NOT NULL DEFAULT 'device' CHECK(default_approval_mode IN ('admin','device','self')),
  default_allow_self_remove INTEGER NOT NULL DEFAULT 1,
  default_allow_password INTEGER NOT NULL DEFAULT 1
);
INSERT OR IGNORE INTO server_defaults(id) VALUES(1);

CREATE TABLE IF NOT EXISTS user_policies(
  owner TEXT PRIMARY KEY,
  nickname TEXT NOT NULL DEFAULT '',
  username TEXT UNIQUE COLLATE NOCASE,
  joined_at INTEGER NOT NULL DEFAULT 0,
  device_limit INTEGER NOT NULL DEFAULT 2 CHECK(device_limit>=0),
  approval_mode TEXT NOT NULL DEFAULT 'device' CHECK(approval_mode IN ('admin','device','self')),
  allow_self_remove INTEGER NOT NULL DEFAULT 1,
  allow_password INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS device_meta(
  hash TEXT PRIMARY KEY,
  platform TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0,
  last_seen_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS approval_requests(
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK(kind IN ('device_auth','quota_increase')),
  owner TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('pending','approved','rejected','expired','claimed')),
  approver_scope TEXT NOT NULL CHECK(approver_scope IN ('admin','device')),
  device_name TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL DEFAULT '',
  requested_limit INTEGER NOT NULL DEFAULT 0,
  reason TEXT NOT NULL DEFAULT '',
  poll_token_hash TEXT NOT NULL DEFAULT '',
  issued_device_hash TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  resolved_at INTEGER NOT NULL DEFAULT 0,
  resolved_by TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_approval_owner_status ON approval_requests(owner, status);
CREATE INDEX IF NOT EXISTS idx_approval_poll ON approval_requests(poll_token_hash);

CREATE TRIGGER IF NOT EXISTS init_user_policy AFTER INSERT ON users BEGIN
  INSERT OR IGNORE INTO user_policies(owner,nickname,joined_at,device_limit,approval_mode,allow_self_remove,allow_password)
  SELECT new.id, new.name, CAST(strftime('%s','now') AS INTEGER),
    CASE WHEN new.id='admin' THEN 0 ELSE COALESCE((SELECT default_device_limit FROM server_defaults WHERE id=1), 2) END,
    CASE WHEN new.id='admin' THEN 'self' ELSE COALESCE((SELECT default_approval_mode FROM server_defaults WHERE id=1), 'device') END,
    CASE WHEN new.id='admin' THEN 1 ELSE COALESCE((SELECT default_allow_self_remove FROM server_defaults WHERE id=1), 1) END,
    CASE WHEN new.id='admin' THEN 1 ELSE COALESCE((SELECT default_allow_password FROM server_defaults WHERE id=1), 1) END;
END;

CREATE TRIGGER IF NOT EXISTS forget_device_meta AFTER DELETE ON devices BEGIN
  DELETE FROM device_meta WHERE hash=old.token_hash;
END;
`

const (
	deviceOnlineWindowSec       = 300
	approvalTTLSeconds          = 600
	resetTTLSeconds             = 900
	approvedTokenTTLSec         = 600
	approvalHistoryRetentionSec = 30 * 24 * 3600
	maxPendingDeviceApprovals   = 5
	maxSeenCacheEntries         = 1024
)

type pendingMemberInvite struct {
	TokenHash     string
	CodeHash      string
	Expires       int64
	PresetName    string
	DeviceLimit   *int
	AllowPassword *bool
	ApprovalMode  string
	AllowPairSkip bool
}

type pendingPasswordReset struct {
	Owner     string
	CodeHash  string
	TokenHash string
	Expires   int64
}

type approvedDeviceGrant struct {
	Token   string
	Device  string // hash of Token
	Library string
	Expires int64
}

func initializeFamilyAuth(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(familyAuthSchema); err != nil {
		return err
	}
	now := time.Now().Unix()
	if _, err := tx.Exec(`
INSERT OR IGNORE INTO user_policies(owner,nickname,username,joined_at,device_limit,approval_mode,allow_self_remove,allow_password)
SELECT u.id, u.name,
  CASE WHEN EXISTS(SELECT 1 FROM accounts a WHERE a.owner=u.id) THEN u.name ELSE NULL END,
  ?,
  CASE WHEN u.id='admin' THEN 0 ELSE COALESCE((SELECT default_device_limit FROM server_defaults WHERE id=1), 2) END,
  CASE WHEN u.id='admin' THEN 'self' ELSE COALESCE((SELECT default_approval_mode FROM server_defaults WHERE id=1), 'device') END,
  CASE WHEN u.id='admin' THEN 1 ELSE COALESCE((SELECT default_allow_self_remove FROM server_defaults WHERE id=1), 1) END,
  CASE WHEN u.id='admin' THEN 1 ELSE COALESCE((SELECT default_allow_password FROM server_defaults WHERE id=1), 1) END
FROM users u`, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO device_meta(hash,platform,created_at,last_seen_at) SELECT token_hash,'',?,0 FROM devices`, now); err != nil {
		return err
	}
	return tx.Commit()
}

func validApprovalMode(mode string) bool {
	return mode == ApprovalAdmin || mode == ApprovalDevice || mode == ApprovalSelf
}

func validNickname(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 48 &&
		strings.IndexFunc(s, func(c rune) bool { return unicode.IsControl(c) || unicode.In(c, unicode.Bidi_Control) }) < 0
}

func validReason(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= 200 &&
		strings.IndexFunc(s, func(c rune) bool { return unicode.IsControl(c) || unicode.In(c, unicode.Bidi_Control) }) < 0
}

func (s *Server) ServerDefaults() (ServerDefaults, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	var d ServerDefaults
	var pub, selfRem, allowPwd int
	err := s.db.QueryRow(`SELECT public_registration,default_device_limit,default_approval_mode,default_allow_self_remove,default_allow_password FROM server_defaults WHERE id=1`).
		Scan(&pub, &d.DefaultDeviceLimit, &d.DefaultApprovalMode, &selfRem, &allowPwd)
	if err != nil {
		return ServerDefaults{}, err
	}
	d.PublicRegistration = false
	d.DefaultAllowSelfRemove = selfRem != 0
	d.DefaultAllowPassword = allowPwd != 0
	return d, nil
}

func (d ServerDefaults) valid() error {
	if d.PublicRegistration {
		return errors.New("家庭私人云禁止开启公开注册")
	}
	if d.DefaultDeviceLimit < 0 || d.DefaultDeviceLimit > 1000 {
		return errors.New("默认设备上限须在 0（不限）到 1000 之间")
	}
	if !validApprovalMode(d.DefaultApprovalMode) {
		return errors.New("无效的默认审批方式")
	}
	return nil
}

func (s *Server) SetServerDefaults(d ServerDefaults) error {
	if err := d.valid(); err != nil {
		return err
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	_, err := s.db.Exec(`UPDATE server_defaults SET public_registration=0, default_device_limit=?, default_approval_mode=?, default_allow_self_remove=?, default_allow_password=? WHERE id=1`,
		d.DefaultDeviceLimit, d.DefaultApprovalMode, boolToInt(d.DefaultAllowSelfRemove), boolToInt(d.DefaultAllowPassword))
	return err
}

func (s *Server) UserPolicyOf(id string) (UserPolicy, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	var p UserPolicy
	var selfRem, allowPwd int
	err := s.db.QueryRow(`SELECT device_limit,approval_mode,allow_self_remove,allow_password FROM user_policies WHERE owner=?`, id).
		Scan(&p.DeviceLimit, &p.ApprovalMode, &selfRem, &allowPwd)
	if err != nil {
		return UserPolicy{}, err
	}
	p.AllowSelfRemove = selfRem != 0
	p.AllowPassword = allowPwd != 0
	return p, nil
}

// SetUserPolicy updates a member's device quota and approval policy.
// Lowering DeviceLimit never auto-revokes existing devices; it blocks new authorizations until count < limit.
func (s *Server) SetUserPolicy(id string, p UserPolicy) error {
	if p.DeviceLimit < 0 || p.DeviceLimit > 1000 {
		return errors.New("设备上限须在 0（不限）到 1000 之间")
	}
	if !validApprovalMode(p.ApprovalMode) {
		return errors.New("无效的新设备审批方式")
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	res, err := s.db.Exec(`UPDATE user_policies SET device_limit=?, approval_mode=?, allow_self_remove=?, allow_password=? WHERE owner=?`,
		p.DeviceLimit, p.ApprovalMode, boolToInt(p.AllowSelfRemove), boolToInt(p.AllowPassword), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("找不到指定成员")
	}
	if id != "admin" && !p.AllowPassword {
		a := &s.accounts
		a.invitations.Lock()
		delete(a.resets, id)
		a.invitations.Unlock()
	}
	return nil
}

// ErrPolicyChanged reports that a setting is no longer what the caller saw.
var ErrPolicyChanged = errors.New("这项设置刚在别处改过，本次未保存，请核对后重试")

// policyChange builds an update that writes only the fields differing between
// was and now, and only while each of them still holds was (or already holds
// now). With all set, the untouched fields must still hold was too. The two
// policy tables share their column names, apart from prefix.
func policyChange(table, key, id, prefix string, was, now UserPolicy, all bool) (string, []any) {
	set, where := []string{prefix + "device_limit=" + prefix + "device_limit"}, key+"=?"
	var values []any
	args := []any{id}
	for _, f := range []struct {
		name     string
		was, now any
	}{
		{"device_limit", was.DeviceLimit, now.DeviceLimit},
		{"approval_mode", was.ApprovalMode, now.ApprovalMode},
		{"allow_self_remove", boolToInt(was.AllowSelfRemove), boolToInt(now.AllowSelfRemove)},
		{"allow_password", boolToInt(was.AllowPassword), boolToInt(now.AllowPassword)},
	} {
		if f.was == f.now {
			if all {
				where += " AND " + prefix + f.name + "=?"
				args = append(args, f.was)
			}
			continue
		}
		set = append(set, prefix+f.name+"=?")
		values = append(values, f.now)
		where += " AND " + prefix + f.name + " IN (?,?)"
		args = append(args, f.was, f.now)
	}
	return "UPDATE " + table + " SET " + strings.Join(set, ",") + " WHERE " + where, append(values, args...)
}

// ChangeUserPolicy is SetUserPolicy for an editor that saw was: fields it did
// not touch keep whatever another editor has stored since.
func (s *Server) ChangeUserPolicy(id string, was, now UserPolicy, all bool) error {
	if now.DeviceLimit < 0 || now.DeviceLimit > 1000 {
		return errors.New("设备上限须在 0（不限）到 1000 之间")
	}
	if !validApprovalMode(now.ApprovalMode) {
		return errors.New("无效的新设备审批方式")
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	query, args := policyChange("user_policies", "owner", id, "", was, now, all)
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		var known bool
		if err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM user_policies WHERE owner=?)", id).Scan(&known); err != nil {
			return err
		}
		if !known {
			return errors.New("找不到指定成员")
		}
		return ErrPolicyChanged
	}
	if id != "admin" && was.AllowPassword && !now.AllowPassword {
		a := &s.accounts
		a.invitations.Lock()
		delete(a.resets, id)
		a.invitations.Unlock()
	}
	return nil
}

func (d ServerDefaults) policy() UserPolicy {
	return UserPolicy{DeviceLimit: d.DefaultDeviceLimit, ApprovalMode: d.DefaultApprovalMode, AllowSelfRemove: d.DefaultAllowSelfRemove, AllowPassword: d.DefaultAllowPassword}
}

// ChangeServerDefaults is ChangeUserPolicy for the new member defaults.
func (s *Server) ChangeServerDefaults(was, now ServerDefaults, all bool) error {
	if err := now.valid(); err != nil {
		return err
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	query, args := policyChange("server_defaults", "id", "1", "default_", was.policy(), now.policy(), all)
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrPolicyChanged
	}
	return nil
}

func (s *Server) UserDeviceDetails(id string) ([]AccountDevice, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if err := s.cleanupExpiredApprovalsLocked(id); err != nil {
		return nil, err
	}
	return queryUserDeviceDetails(s.db, id, "")
}

type rowQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func queryUserDeviceDetails(q rowQuerier, owner, currentHash string) ([]AccountDevice, error) {
	rows, err := q.Query(`SELECT d.token_hash, COALESCE(n.name,''), COALESCE(m.platform,''), COALESCE(m.created_at,0), COALESCE(m.last_seen_at,0)
FROM devices d
LEFT JOIN device_names n ON n.hash=d.token_hash
LEFT JOIN device_meta m ON m.hash=d.token_hash
WHERE d.owner=?
ORDER BY d.rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().Unix()
	var out []AccountDevice
	for rows.Next() {
		var dev AccountDevice
		if err := rows.Scan(&dev.Hash, &dev.Name, &dev.Platform, &dev.CreatedAt, &dev.LastSeenAt); err != nil {
			return nil, err
		}
		dev.Current = currentHash != "" && dev.Hash == currentHash
		dev.Online = dev.LastSeenAt > 0 && now-dev.LastSeenAt <= deviceOnlineWindowSec
		out = append(out, dev)
	}
	return out, rows.Err()
}

func (s *Server) InviteMember(opts MemberInviteOptions) (Pairing, error) {
	return s.inviteMemberInternal(opts, true)
}

func (s *Server) inviteMemberInternal(opts MemberInviteOptions, withShortCode bool) (Pairing, error) {
	opts.Nickname = strings.TrimSpace(opts.Nickname)
	if opts.Nickname != "" && !validNickname(opts.Nickname) {
		return Pairing{}, errors.New("成员名称最多 48 个字符，不能包含控制字符")
	}
	if opts.DeviceLimit != nil && (*opts.DeviceLimit < 0 || *opts.DeviceLimit > 1000) {
		return Pairing{}, errors.New("设备上限须在 0（不限）到 1000 之间")
	}
	if opts.ApprovalMode != "" && !validApprovalMode(opts.ApprovalMode) {
		return Pairing{}, errors.New("无效的审批方式")
	}
	var limitCopy *int
	if opts.DeviceLimit != nil {
		v := *opts.DeviceLimit
		limitCopy = &v
	}
	var allowPwdCopy *bool
	if opts.AllowPassword != nil {
		v := *opts.AllowPassword
		allowPwdCopy = &v
	}
	base, err := s.linkBase()
	if err != nil {
		return Pairing{}, err
	}
	a := &s.accounts
	var code, codeHash string
	if withShortCode {
		var err error
		if code, codeHash, err = s.reserveMemberCode(); err != nil {
			return Pairing{}, err
		}
	}
	a.invitations.Lock()
	defer a.invitations.Unlock()
	now := time.Now()
	if a.pending == nil {
		a.pending = make(map[string]int64)
	}
	if a.pendingMeta == nil {
		a.pendingMeta = make(map[string]pendingMemberInvite)
	}
	if a.pendingCode == nil {
		a.pendingCode = make(map[string]string)
	}
	for k, expiry := range a.pending {
		if expiry <= now.Unix() {
			if m, ok := a.pendingMeta[k]; ok && m.CodeHash != "" {
				delete(a.pendingCode, m.CodeHash)
			}
			delete(a.pending, k)
			delete(a.pendingMeta, k)
		}
	}
	if len(a.pending) >= 64 {
		delete(a.pendingCode, codeHash)
		return Pairing{}, ErrAccountBusy
	}
	token := ID()
	tokenHash := digest(token)
	expires := now.Add(5 * time.Minute).Unix()
	meta := pendingMemberInvite{
		TokenHash:     tokenHash,
		Expires:       expires,
		PresetName:    opts.Nickname,
		DeviceLimit:   limitCopy,
		AllowPassword: allowPwdCopy,
		ApprovalMode:  opts.ApprovalMode,
		AllowPairSkip: withShortCode,
		CodeHash:      codeHash,
	}
	p := Pairing{Link: base + "#register-" + token, Code: code, Expires: expires}
	if codeHash != "" {
		a.pendingCode[codeHash] = tokenHash
	}
	a.pending[tokenHash] = expires
	a.pendingMeta[tokenHash] = meta
	return p, nil
}

// reserveMemberCode finds a short code that no other invitation uses. The code
// is reserved in memory first and the database is read without the lock, see
// accountState.invitations.
func (s *Server) reserveMemberCode() (code, codeHash string, err error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	a := &s.accounts
	for range 16 {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return "", "", err
		}
		code = fmt.Sprintf("%06d", n.Int64())
		codeHash = digest(code)
		a.invitations.Lock()
		if a.pendingCode == nil {
			a.pendingCode = make(map[string]string)
		}
		_, dup := a.pendingCode[codeHash]
		if !dup {
			a.pendingCode[codeHash] = ""
		}
		a.invitations.Unlock()
		if dup {
			continue
		}
		var used int
		if s.db != nil {
			err = s.db.QueryRow(`SELECT COUNT(*) FROM invite WHERE code=? AND expires>?`, codeHash, time.Now().Unix()).Scan(&used)
		}
		if err == nil && used == 0 {
			return code, codeHash, nil
		}
		a.invitations.Lock()
		delete(a.pendingCode, codeHash)
		a.invitations.Unlock()
		if err != nil {
			return "", "", err
		}
	}
	return "", "", ErrAccountBusy
}

func (s *Server) lookupMemberInvite(token string) (tokenHash string, meta pendingMemberInvite, ok bool) {
	a := &s.accounts
	a.invitations.Lock()
	defer a.invitations.Unlock()
	now := time.Now().Unix()
	if shortCode(token) {
		ch := digest(token)
		th, exists := a.pendingCode[ch]
		if !exists {
			return "", pendingMemberInvite{}, false
		}
		exp := a.pending[th]
		if exp <= now {
			delete(a.pending, th)
			delete(a.pendingMeta, th)
			delete(a.pendingCode, ch)
			return "", pendingMemberInvite{}, false
		}
		m := a.pendingMeta[th]
		m.Expires = exp
		return th, m, true
	}
	clean := strings.TrimPrefix(token, "register-")
	if !validID(clean) {
		return "", pendingMemberInvite{}, false
	}
	th := digest(clean)
	exp, exists := a.pending[th]
	if !exists || exp <= now {
		if exists {
			if m, mok := a.pendingMeta[th]; mok && m.CodeHash != "" {
				delete(a.pendingCode, m.CodeHash)
			}
			delete(a.pending, th)
			delete(a.pendingMeta, th)
		}
		return "", pendingMemberInvite{}, false
	}
	m := a.pendingMeta[th]
	if !m.AllowPairSkip {
		return "", pendingMemberInvite{}, false
	}
	m.TokenHash = th
	m.Expires = exp
	return th, m, true
}

// claimMemberInvite takes a valid invitation out of circulation before the
// transaction commits, so a concurrent request can never use it again. The
// caller must run giveBack if the transaction does not commit.
func (s *Server) claimMemberInvite(tokenHash string) (giveBack func(), ok bool) {
	a := &s.accounts
	a.invitations.Lock()
	defer a.invitations.Unlock()
	expires := a.pending[tokenHash]
	if expires <= time.Now().Unix() {
		return nil, false
	}
	meta, hasMeta := a.pendingMeta[tokenHash]
	if meta.CodeHash != "" {
		delete(a.pendingCode, meta.CodeHash)
	}
	delete(a.pending, tokenHash)
	delete(a.pendingMeta, tokenHash)
	return func() {
		a.invitations.Lock()
		defer a.invitations.Unlock()
		a.pending[tokenHash] = expires
		if hasMeta {
			a.pendingMeta[tokenHash] = meta
		}
		if _, taken := a.pendingCode[meta.CodeHash]; meta.CodeHash != "" && !taken {
			a.pendingCode[meta.CodeHash] = tokenHash
		}
	}, true
}

func (s *Server) redeemMemberInvite(tokenHash string, meta pendingMemberInvite, deviceName, platform string) (PairResult, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return PairResult{}, err
	}
	return s.redeemMemberInviteTx(tx, tokenHash, meta, deviceName, platform)
}

func (s *Server) redeemMemberInviteTx(tx *sql.Tx, tokenHash string, meta pendingMemberInvite, deviceName, platform string) (PairResult, error) {
	defer tx.Rollback()

	giveBack, ok := s.claimMemberInvite(tokenHash)
	if !ok {
		return PairResult{}, ErrUnauthorized
	}
	joined := false
	defer func() {
		if !joined {
			giveBack()
		}
	}()

	var defLimit int
	var defMode string
	var defSelfRem, defAllowPwd int
	if err := tx.QueryRow(`SELECT default_device_limit,default_approval_mode,default_allow_self_remove,default_allow_password FROM server_defaults WHERE id=1`).
		Scan(&defLimit, &defMode, &defSelfRem, &defAllowPwd); err != nil {
		return PairResult{}, err
	}
	limit := defLimit
	if meta.DeviceLimit != nil {
		limit = *meta.DeviceLimit
	}
	allowPwd := defAllowPwd != 0
	if meta.AllowPassword != nil {
		allowPwd = *meta.AllowPassword
	}
	mode := defMode
	if validApprovalMode(meta.ApprovalMode) {
		mode = meta.ApprovalMode
	}

	owner, lib := ID(), ID()
	displayName := strings.TrimSpace(meta.PresetName)
	if displayName == "" {
		displayName = "家庭成员-" + owner[:6]
	}
	// Ensure unique users.name even if two invites share the same preset nickname.
	userName := displayName
	inserted := false
	for attempt := 0; attempt < 8; attempt++ {
		res, err := tx.Exec(`INSERT INTO users(id,name,library) VALUES(?,?,?) ON CONFLICT(name) DO NOTHING`, owner, userName, lib)
		if err != nil {
			return PairResult{}, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			inserted = true
			break
		}
		userName = fmt.Sprintf("%s-%s", displayName, ID()[:4])
	}
	if !inserted {
		return PairResult{}, errors.New("创建成员空间失败，请重试")
	}
	now := time.Now().Unix()
	if _, err := tx.Exec(`UPDATE user_policies SET nickname=?, username=NULL, joined_at=?, device_limit=?, approval_mode=?, allow_self_remove=?, allow_password=? WHERE owner=?`,
		displayName, now, limit, mode, defSelfRem, boolToInt(allowPwd), owner); err != nil {
		return PairResult{}, err
	}
	key := ID()
	keyHash := digest(key)
	if _, err := tx.Exec(`INSERT INTO devices(token_hash,owner) VALUES(?,?)`, keyHash, owner); err != nil {
		return PairResult{}, err
	}
	if deviceName != "" {
		if _, err := tx.Exec(`INSERT INTO device_names(hash,name) VALUES(?,?)`, keyHash, deviceName); err != nil {
			return PairResult{}, err
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO device_meta(hash,platform,created_at,last_seen_at) VALUES(?,?,?,?)`, keyHash, platform, now, now); err != nil {
		return PairResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return PairResult{}, err
	}
	joined = true
	return PairResult{
		Device:         Device{Base: s.Base, Token: key, Library: lib},
		FirstJoin:      true,
		CanSetPassword: allowPwd,
		HasPassword:    false,
		Nickname:       displayName,
	}, nil
}

func (s *Server) touchDeviceSeen(hash string) {
	if hash == "" {
		return
	}
	now := time.Now().Unix()
	a := &s.accounts
	// The device proved that it received its token, so its place is settled.
	a.invitations.Lock()
	for id, grant := range a.approvedTokens {
		if grant.Device == hash {
			delete(a.approvedTokens, id)
		}
	}
	a.invitations.Unlock()
	a.seenMu.Lock()
	if a.lastSeen == nil {
		a.lastSeen = make(map[string]int64)
	}
	if prev := a.lastSeen[hash]; now >= prev && now-prev < 60 {
		a.seenMu.Unlock()
		return
	}
	a.lastSeen[hash] = now
	if len(a.lastSeen) > 512 {
		for k, ts := range a.lastSeen {
			if now-ts > deviceOnlineWindowSec {
				delete(a.lastSeen, k)
			}
		}
		if len(a.lastSeen) > maxSeenCacheEntries {
			clear(a.lastSeen)
			a.lastSeen[hash] = now
		}
	}
	a.seenMu.Unlock()

	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if s.db != nil {
		_, err := s.db.Exec(`INSERT INTO device_meta(hash,platform,created_at,last_seen_at)
SELECT token_hash, '', ?, ? FROM devices WHERE token_hash=?
ON CONFLICT(hash) DO UPDATE SET last_seen_at=excluded.last_seen_at`, now, now, hash)
		if err != nil {
			// A failed first write must not suppress the next proof of use.
			a.seenMu.Lock()
			delete(a.lastSeen, hash)
			a.seenMu.Unlock()
			return
		}
		// Recorded while the clock was ahead; those devices would stay online.
		_, _ = s.db.Exec("UPDATE device_meta SET last_seen_at=?1 WHERE last_seen_at>?1+60", now)
	}
}

func (s *Server) IssuePasswordReset(userID string) (PasswordReset, error) {
	s.dbRW.RLock()
	var name string
	var allowPwd int
	err := s.db.QueryRow(`SELECT COALESCE(NULLIF(up.nickname,''), u.name), COALESCE(up.allow_password, 1) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.disabled=0`, userID).Scan(&name, &allowPwd)
	s.dbRW.RUnlock()
	if errors.Is(err, sql.ErrNoRows) {
		return PasswordReset{}, errors.New("找不到可用成员")
	}
	if err != nil {
		return PasswordReset{}, err
	}
	if userID != "admin" && allowPwd == 0 {
		return PasswordReset{}, ErrPasswordNotAllowed
	}
	token := ID()
	now := time.Now().Unix()
	expires := now + resetTTLSeconds
	a := &s.accounts
	a.invitations.Lock()
	defer a.invitations.Unlock()
	if a.resets == nil {
		a.resets = make(map[string]pendingPasswordReset)
	}
	for k, v := range a.resets {
		if v.Expires <= now || v.Owner == userID {
			delete(a.resets, k)
		}
	}
	var code, codeHash string
	for range 16 {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return PasswordReset{}, err
		}
		cand := fmt.Sprintf("RST-%06d", n.Int64())
		candHash := digest(normalizeResetCode(cand))
		dup := false
		for _, existing := range a.resets {
			if existing.CodeHash == candHash {
				dup = true
				break
			}
		}
		if !dup {
			code = cand
			codeHash = candHash
			break
		}
	}
	if code == "" {
		return PasswordReset{}, ErrAccountBusy
	}
	a.resets[userID] = pendingPasswordReset{
		Owner:     userID,
		CodeHash:  codeHash,
		TokenHash: digest(token),
		Expires:   expires,
	}
	// Without a LAN address the code still works on a device that knows the server.
	link := ""
	if base, err := s.linkBase(); err == nil {
		link = base + "#reset-" + token
	}
	return PasswordReset{
		UserID:   userID,
		UserName: name,
		Code:     code,
		Link:     link,
		Expires:  expires,
	}, nil
}

func normalizeResetCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.TrimPrefix(s, "RST-")
	return s
}

// cleanupExpiredApprovalsTx expires timed-out pending approval requests and
// reclaims approved-but-unclaimed ghost devices whose claim window lapsed or
// whose in-memory grant vanished across a server restart, as well as devices
// that were collected but never made a single request.
// Caller must hold s.dbRW.RLock() and an active SQLite transaction.
func (s *Server) cleanupExpiredApprovalsTx(tx *sql.Tx, owner string, now int64) error {
	if owner != "" {
		if _, err := tx.Exec(`UPDATE approval_requests SET status='expired' WHERE owner=? AND status='pending' AND expires_at<=?`, owner, now); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(`UPDATE approval_requests SET status='expired' WHERE status='pending' AND expires_at<=?`, now); err != nil {
			return err
		}
	}

	// A claimed token may never reach the client. The first authenticated
	// request sets last_seen_at. Keep the claim deadline in SQLite so a
	// rollback or restart cannot lose the only record of an unused device.
	query := `SELECT id, issued_device_hash, resolved_at, status, expires_at FROM approval_requests
WHERE kind='device_auth' AND (status='approved' OR (status='claimed' AND EXISTS
 (SELECT 1 FROM device_meta WHERE hash=issued_device_hash AND last_seen_at=0)))`
	var args []any
	if owner != "" {
		query += " AND owner=?"
		args = append(args, owner)
	}
	rows, err := tx.Query(query, args...)
	if err != nil {
		return err
	}
	type approvedRow struct {
		id         string
		issuedHash string
		resolvedAt int64
		status     string
		expiresAt  int64
	}
	var approved []approvedRow
	for rows.Next() {
		var r approvedRow
		if err := rows.Scan(&r.id, &r.issuedHash, &r.resolvedAt, &r.status, &r.expiresAt); err != nil {
			_ = rows.Close()
			return err
		}
		approved = append(approved, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	a := &s.accounts
	a.invitations.Lock()
	var stale []approvedRow
	for _, r := range approved {
		grant, exists := a.approvedTokens[r.id]
		expired := !exists || grant.Expires <= now || (r.resolvedAt > 0 && r.resolvedAt+approvedTokenTTLSec <= now)
		if r.status == "claimed" {
			expired = r.expiresAt <= now || (exists && grant.Expires <= now)
		}
		if expired {
			stale = append(stale, r)
			delete(a.approvedTokens, r.id)
		}
	}
	for k, v := range a.approvedTokens {
		if v.Expires <= now {
			delete(a.approvedTokens, k)
		}
	}
	a.invitations.Unlock()

	for _, r := range stale {
		if r.issuedHash != "" {
			if _, err := tx.Exec(`DELETE FROM devices WHERE token_hash=?`, r.issuedHash); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE approval_requests SET status='expired' WHERE id=? AND status IN ('approved','claimed')`, r.id); err != nil {
			return err
		}
	}
	return nil
}

// cleanupExpiredApprovalsLocked runs cleanupExpiredApprovalsTx in a short transaction.
// Caller must hold s.dbRW.RLock().
func (s *Server) cleanupExpiredApprovalsLocked(owner string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.cleanupExpiredApprovalsTx(tx, owner, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func pruneApprovalHistory(tx *sql.Tx, now int64) error {
	_, err := tx.Exec(`DELETE FROM approval_requests WHERE status IN ('expired','rejected','claimed') AND created_at<=?`, now-approvalHistoryRetentionSec)
	return err
}

// expireLoginRequests drops sign-ins that were started with a replaced password.
func expireLoginRequests(tx *sql.Tx, owner string) error {
	_, err := tx.Exec(`UPDATE approval_requests SET status='expired', resolved_at=?, resolved_by='system:password' WHERE owner=? AND kind='device_auth' AND status='pending'`, time.Now().Unix(), owner)
	return err
}

func (s *Server) createPendingDeviceApprovalTx(tx *sql.Tx, owner, scope, deviceName, platform string, current, limit int) (*PendingApprovalError, error) {
	defer tx.Rollback()
	now := time.Now().Unix()
	if err := s.cleanupExpiredApprovalsTx(tx, owner, now); err != nil {
		return nil, err
	}
	if err := pruneApprovalHistory(tx, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE approval_requests SET status='expired', resolved_at=?, resolved_by='system:cap'
WHERE id IN (
  SELECT id FROM approval_requests
  WHERE owner=? AND kind='device_auth' AND status='pending'
  ORDER BY created_at DESC, rowid DESC
  LIMIT -1 OFFSET ?
)`, now, owner, maxPendingDeviceApprovals-1); err != nil {
		return nil, err
	}
	id := ID()
	pollToken := ID()
	expires := now + approvalTTLSeconds
	if _, err := tx.Exec(`INSERT INTO approval_requests(id,kind,owner,status,approver_scope,device_name,platform,poll_token_hash,created_at,expires_at)
VALUES(?,?,?,?,?,?,?,?,?,?)`,
		id, ApprovalKindDeviceAuth, owner, ApprovalStatusPending, scope, deviceName, platform, digest(pollToken), now, expires); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &PendingApprovalError{
		ApprovalID:   id,
		ApprovalMode: scope,
		PollToken:    pollToken,
		Expires:      expires,
		Current:      current,
		Limit:        limit,
	}, nil
}

func (s *Server) ListApprovals(status string) ([]ApprovalRequest, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if err := s.cleanupExpiredApprovalsLocked(""); err != nil {
		return nil, err
	}
	return queryApprovals(s.db, "", "", status)
}

func queryApprovals(q rowQuerier, owner, scope, status string) ([]ApprovalRequest, error) {
	query := `SELECT ar.id, ar.kind, ar.owner, u.name, COALESCE(NULLIF(up.nickname,''), u.name), ar.status, ar.approver_scope,
  ar.device_name, ar.platform,
  (SELECT COUNT(*) FROM devices d WHERE d.owner=ar.owner),
  COALESCE(up.device_limit, 2),
  ar.requested_limit, ar.reason, ar.created_at, ar.expires_at, ar.resolved_at, ar.resolved_by
FROM approval_requests ar
JOIN users u ON u.id=ar.owner
LEFT JOIN user_policies up ON up.owner=ar.owner
WHERE 1=1`
	var args []any
	if owner != "" {
		query += ` AND ar.owner=?`
		args = append(args, owner)
	}
	if scope != "" {
		query += ` AND ar.approver_scope=?`
		args = append(args, scope)
	}
	if status != "" {
		query += ` AND ar.status=?`
		args = append(args, status)
	}
	query += ` ORDER BY ar.created_at DESC LIMIT 100`
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ApprovalRequest
	for rows.Next() {
		var r ApprovalRequest
		if err := rows.Scan(&r.ID, &r.Kind, &r.Owner, &r.UserName, &r.Nickname, &r.Status, &r.ApproverScope,
			&r.DeviceName, &r.Platform, &r.CurrentDevices, &r.DeviceLimit, &r.RequestedLimit, &r.Reason,
			&r.CreatedAt, &r.ExpiresAt, &r.ResolvedAt, &r.ResolvedBy); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Server) ResolveApproval(approvalID string, approve bool, resolvedBy string) error {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return s.resolveApprovalTx(tx, approvalID, "", "", approve, resolvedBy)
}

func (s *Server) resolveApprovalTx(tx *sql.Tx, approvalID, expectedOwner, expectedScope string, approve bool, resolvedBy string) error {
	defer tx.Rollback()
	now := time.Now().Unix()
	var kind, owner, status, scope, deviceName, platform, lib, displayName string
	var requestedLimit int
	var expiresAt int64
	var disabled int
	err := tx.QueryRow(`SELECT ar.kind, ar.owner, ar.status, ar.approver_scope, ar.device_name, ar.platform, ar.requested_limit, ar.expires_at,
  u.library, u.disabled, COALESCE(NULLIF(up.nickname,''), u.name)
FROM approval_requests ar
JOIN users u ON u.id=ar.owner
LEFT JOIN user_policies up ON up.owner=ar.owner
WHERE ar.id=?`, approvalID).Scan(&kind, &owner, &status, &scope, &deviceName, &platform, &requestedLimit, &expiresAt, &lib, &disabled, &displayName)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("找不到该审批请求")
	}
	if err != nil {
		return err
	}
	if expectedOwner != "" && owner != expectedOwner {
		return ErrUnauthorized
	}
	if expectedScope != "" && scope != expectedScope {
		return ErrUnauthorized
	}
	if status != ApprovalStatusPending {
		return errors.New("该审批请求已处理")
	}
	if expiresAt <= now {
		if _, err := tx.Exec(`UPDATE approval_requests SET status='expired', resolved_at=?, resolved_by=? WHERE id=?`, now, resolvedBy, approvalID); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return errors.New("该审批请求已过期")
	}
	if !approve {
		if _, err := tx.Exec(`UPDATE approval_requests SET status='rejected', resolved_at=?, resolved_by=? WHERE id=?`, now, resolvedBy, approvalID); err != nil {
			return err
		}
		return tx.Commit()
	}
	if disabled != 0 {
		return errors.New("该成员已被停用")
	}
	switch kind {
	case ApprovalKindDeviceAuth:
		if err := s.cleanupExpiredApprovalsTx(tx, owner, now); err != nil {
			return err
		}
		var count, limit int
		if err := tx.QueryRow(`SELECT (SELECT COUNT(*) FROM devices WHERE owner=?), COALESCE((SELECT device_limit FROM user_policies WHERE owner=?), 2)`, owner, owner).Scan(&count, &limit); err != nil {
			return err
		}
		if limit > 0 && count >= limit {
			_ = tx.Commit() // persist any reclaimed expired ghost devices
			return &DeviceLimitError{Current: count, Limit: limit, User: displayName}
		}
		key := ID()
		keyHash := digest(key)
		if _, err := tx.Exec(`INSERT INTO devices(token_hash,owner) VALUES(?,?)`, keyHash, owner); err != nil {
			return err
		}
		if deviceName != "" {
			if _, err := tx.Exec(`INSERT INTO device_names(hash,name) VALUES(?,?)`, keyHash, deviceName); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO device_meta(hash,platform,created_at,last_seen_at) VALUES(?,?,?,0)`, keyHash, platform, now); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE approval_requests SET status='approved', issued_device_hash=?, resolved_at=?, resolved_by=? WHERE id=?`, keyHash, now, resolvedBy, approvalID); err != nil {
			return err
		}
		a := &s.accounts
		a.invitations.Lock()
		if a.approvedTokens == nil {
			a.approvedTokens = make(map[string]approvedDeviceGrant)
		}
		for k, v := range a.approvedTokens {
			if v.Expires <= now {
				delete(a.approvedTokens, k)
			}
		}
		a.approvedTokens[approvalID] = approvedDeviceGrant{
			Token:   key,
			Device:  keyHash,
			Library: lib,
			Expires: now + approvedTokenTTLSec,
		}
		a.invitations.Unlock()
		if err := tx.Commit(); err != nil {
			a.invitations.Lock()
			delete(a.approvedTokens, approvalID)
			a.invitations.Unlock()
			return err
		}
		return nil

	case ApprovalKindQuotaIncrease:
		if requestedLimit < 0 || requestedLimit > 1000 {
			return errors.New("无效的目标设备上限")
		}
		// The limit may have been raised or lifted since the request was made.
		if _, err := tx.Exec(`UPDATE user_policies SET device_limit=?1 WHERE owner=?2 AND device_limit>0 AND device_limit<?1`, requestedLimit, owner); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE approval_requests SET status='approved', resolved_at=?, resolved_by=? WHERE id=?`, now, resolvedBy, approvalID); err != nil {
			return err
		}
		return tx.Commit()
	default:
		return errors.New("未知的审批类型")
	}
}

func (s *Server) createQuotaRequestTx(tx *sql.Tx, owner string, requestedLimit int, reason string) (ApprovalRequest, error) {
	defer tx.Rollback()
	now := time.Now().Unix()
	if err := s.cleanupExpiredApprovalsTx(tx, owner, now); err != nil {
		return ApprovalRequest{}, err
	}
	var count, limit int
	var uname, nick string
	if err := tx.QueryRow(`SELECT u.name, COALESCE(NULLIF(up.nickname,''), u.name), COALESCE(up.device_limit, 2), (SELECT COUNT(*) FROM devices WHERE owner=u.id)
FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.disabled=0`, owner).Scan(&uname, &nick, &limit, &count); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ApprovalRequest{}, ErrUnauthorized
		}
		return ApprovalRequest{}, err
	}
	if requestedLimit < 0 || requestedLimit > 1000 {
		return ApprovalRequest{}, errors.New("目标设备上限无效")
	}
	if limit == 0 {
		return ApprovalRequest{}, errors.New("设备数量没有上限，无需申请")
	}
	if requestedLimit <= limit {
		requestedLimit = limit + 1
	}
	if err := pruneApprovalHistory(tx, now); err != nil {
		return ApprovalRequest{}, err
	}
	// Replace the member's own waiting request instead of adding a row. The new
	// id makes sure that nobody approves a number they have not seen.
	if _, err := tx.Exec(`DELETE FROM approval_requests WHERE owner=? AND kind='quota_increase' AND status='pending'`, owner); err != nil {
		return ApprovalRequest{}, err
	}
	id := ID()
	expires := now + 7*24*3600
	if _, err := tx.Exec(`INSERT INTO approval_requests(id,kind,owner,status,approver_scope,requested_limit,reason,created_at,expires_at)
VALUES(?,?,?,?,?,?,?,?,?)`,
		id, ApprovalKindQuotaIncrease, owner, ApprovalStatusPending, ApprovalAdmin, requestedLimit, strings.TrimSpace(reason), now, expires); err != nil {
		return ApprovalRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return ApprovalRequest{}, err
	}
	return ApprovalRequest{
		ID:             id,
		Kind:           ApprovalKindQuotaIncrease,
		Owner:          owner,
		UserName:       uname,
		Nickname:       nick,
		Status:         ApprovalStatusPending,
		ApproverScope:  ApprovalAdmin,
		CurrentDevices: count,
		DeviceLimit:    limit,
		RequestedLimit: requestedLimit,
		Reason:         strings.TrimSpace(reason),
		CreatedAt:      now,
		ExpiresAt:      expires,
	}, nil
}

func (s *Server) handleAccountSelf(w http.ResponseWriter, r *http.Request, hash string) {
	var req accountSelfRequest
	if !decodeAccount(w, r, 4096, &req) {
		return
	}
	s.dbRW.RLock()
	var owner string
	err := s.db.QueryRow(deviceOwnerSQL, hash).Scan(&owner)
	s.dbRW.RUnlock()
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(401)
		} else {
			w.WriteHeader(500)
		}
		return
	}
	s.touchDeviceSeen(hash)

	switch req.Action {
	case "info":
		info, err := s.loadAccountInfo(owner, hash)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(info)

	case "update-profile":
		nick := strings.TrimSpace(req.Nickname)
		if !validNickname(nick) {
			w.WriteHeader(400)
			return
		}
		s.dbRW.RLock()
		_, err := s.db.Exec(`UPDATE user_policies SET nickname=? WHERE owner=?`, nick, owner)
		s.dbRW.RUnlock()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "nickname": nick})

	case "set-password":
		// Anti-takeover: ONLY allowed when user currently has NO password and allow_password is enabled.
		if !validPassword(req.Password) {
			w.WriteHeader(400)
			return
		}
		username := strings.TrimSpace(req.Username)
		if username != "" && !validNickname(username) {
			w.WriteHeader(400)
			return
		}
		nick := strings.TrimSpace(req.Nickname)
		if nick != "" && !validNickname(nick) {
			w.WriteHeader(400)
			return
		}
		if !s.accounts.registerSem.acquire(r) {
			writeAccountBusy(w)
			return
		}
		defer s.accounts.registerSem.release()
		salt := ID()
		verifier, err := passwordVerifier(req.Password, salt)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		status, err := func() (int, error) {
			defer tx.Rollback()
			var hasPwd int
			var allowPwd int
			var curUserName, curNick string
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM accounts WHERE owner=?), COALESCE(up.allow_password,1), u.name, COALESCE(NULLIF(up.nickname,''), u.name)
FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.disabled=0`, owner, owner).Scan(&hasPwd, &allowPwd, &curUserName, &curNick); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 401, ErrUnauthorized
				}
				return 500, err
			}
			if hasPwd != 0 {
				return 409, ErrPasswordAlreadySet
			}
			if owner != "admin" && allowPwd == 0 {
				return 403, ErrPasswordNotAllowed
			}
			targetUser := username
			if targetUser == "" {
				targetUser = curUserName
			}
			var conflict int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id!=? AND (u.name=? OR up.username=?)`, owner, targetUser, targetUser).Scan(&conflict); err != nil {
				return 500, err
			}
			if conflict > 0 {
				return 409, ErrNameTaken
			}
			if nick == "" {
				nick = curNick
			}
			if _, err := tx.Exec(`INSERT INTO accounts(owner,salt,verifier) VALUES(?,?,?)`, owner, salt, verifier); err != nil {
				return 409, ErrPasswordAlreadySet
			}
			if _, err := tx.Exec(`UPDATE user_policies SET username=?, nickname=? WHERE owner=?`, targetUser, nick, owner); err != nil {
				return 409, ErrNameTaken
			}
			if err := tx.Commit(); err != nil {
				return 500, err
			}
			return 200, nil
		}()
		s.dbRW.RUnlock()
		if status != 200 {
			writeAccountError(w, status, err)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "change-password":
		if !validPassword(req.NewPassword) || !utf8.ValidString(req.CurrentPassword) || req.CurrentPassword == "" || len(req.CurrentPassword) > 256 {
			w.WriteHeader(400)
			return
		}
		if !s.accounts.changeSem.acquire(r) {
			writeAccountBusy(w)
			return
		}
		defer s.accounts.changeSem.release()
		s.dbRW.RLock()
		var salt string
		var verifier []byte
		var allowPwd int
		err := s.db.QueryRow(`SELECT a.salt, a.verifier, COALESCE(up.allow_password, 1)
FROM accounts a
LEFT JOIN user_policies up ON up.owner=a.owner
WHERE a.owner=?`, owner).Scan(&salt, &verifier, &allowPwd)
		s.dbRW.RUnlock()
		if errors.Is(err, sql.ErrNoRows) {
			writeAccountError(w, 403, ErrAccountDenied)
			return
		}
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if owner != "admin" && allowPwd == 0 {
			writeAccountError(w, 403, ErrPasswordNotAllowed)
			return
		}
		// Same budget as signing in, but its own bucket: a stolen device must not
		// be able to lock the member out of password login. The slot is held,
		// so attempts cannot run in parallel.
		bucket := digest("change:" + owner)
		now := time.Now().Unix()
		var failures int
		s.dbRW.RLock()
		err = s.db.QueryRow("SELECT COALESCE((SELECT failures FROM login_limits WHERE bucket=?1 AND expires>?2 AND expires<=?2+300),0)", bucket, now).Scan(&failures)
		s.dbRW.RUnlock()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if failures >= 5 {
			writeAccountError(w, 429, ErrAccountBusy)
			return
		}
		test, err := passwordVerifier(req.CurrentPassword, salt)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if subtle.ConstantTimeCompare(test, verifier) != 1 {
			now = time.Now().Unix()
			s.dbRW.RLock()
			_, err = s.db.Exec(`INSERT INTO login_limits VALUES(?1,?2,1) ON CONFLICT(bucket) DO UPDATE SET
 failures=CASE WHEN expires<=?3 OR expires>?2 THEN 1 ELSE failures+1 END, expires=CASE WHEN expires<=?3 OR expires>?2 THEN ?2 ELSE expires END`, bucket, now+300, now)
			s.dbRW.RUnlock()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			writeAccountError(w, 403, ErrAccountDenied)
			return
		}
		newSalt := ID()
		newVerifier, err := passwordVerifier(req.NewPassword, newSalt)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		var commitErr error
		func() {
			defer tx.Rollback()
			var allowNow int
			if e := tx.QueryRow(`SELECT COALESCE((SELECT allow_password FROM user_policies WHERE owner=?), 1)`, owner).Scan(&allowNow); e != nil {
				commitErr = e
				return
			}
			if owner != "admin" && allowNow == 0 {
				commitErr = ErrPasswordNotAllowed
				return
			}
			res, e := tx.Exec(`UPDATE accounts SET salt=?, verifier=? WHERE owner=? AND verifier=?`, newSalt, newVerifier, owner, verifier)
			if e != nil {
				commitErr = e
				return
			}
			if n, _ := res.RowsAffected(); n != 1 {
				commitErr = ErrAccountDenied
				return
			}
			if _, commitErr = tx.Exec("DELETE FROM login_limits WHERE bucket=?", bucket); commitErr != nil {
				return
			}
			if commitErr = expireLoginRequests(tx, owner); commitErr != nil {
				return
			}
			commitErr = tx.Commit()
		}()
		s.dbRW.RUnlock()
		if commitErr != nil {
			if errors.Is(commitErr, ErrAccountDenied) || errors.Is(commitErr, ErrPasswordNotAllowed) {
				writeAccountError(w, 403, commitErr)
			} else {
				w.WriteHeader(500)
			}
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "rename-device":
		target := req.Hash
		if target == "" {
			target = hash
		}
		name := strings.TrimSpace(req.DeviceName)
		if !validLowerHex64(target) || !validDeviceName(name) || name == "" {
			w.WriteHeader(400)
			return
		}
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		status := 200
		func() {
			defer tx.Rollback()
			var exists int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM devices WHERE owner=? AND token_hash=?`, owner, target).Scan(&exists); err != nil {
				status = 500
				return
			}
			if exists != 1 {
				status = 404
				return
			}
			if _, err := tx.Exec(`INSERT INTO device_names(hash,name) VALUES(?,?) ON CONFLICT(hash) DO UPDATE SET name=excluded.name`, target, name); err != nil {
				status = 500
				return
			}
			if err := tx.Commit(); err != nil {
				status = 500
			}
		}()
		s.dbRW.RUnlock()
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		s.logf("device renamed source=account-self owner=%s prefix=%s", owner, target[:min(12, len(target))])
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "approvals":
		s.dbRW.RLock()
		if err := s.cleanupExpiredApprovalsLocked(owner); err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		list, err := queryApprovals(s.db, owner, ApprovalDevice, ApprovalStatusPending)
		s.dbRW.RUnlock()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(list)

	case "approve-device", "reject-device":
		if !validID(req.ApprovalID) {
			w.WriteHeader(400)
			return
		}
		approve := req.Action == "approve-device"
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		resErr := func() error {
			defer tx.Rollback()
			return s.resolveApprovalTx(tx, req.ApprovalID, owner, ApprovalDevice, approve, "device:"+hash[:12])
		}()
		s.dbRW.RUnlock()
		if resErr != nil {
			var limitErr *DeviceLimitError
			switch {
			case errors.As(resErr, &limitErr):
				writeDeviceLimitError(w, limitErr)
			case errors.Is(resErr, ErrUnauthorized):
				w.WriteHeader(403)
			default:
				writeAccountError(w, 400, resErr)
			}
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "request-quota":
		if !validReason(req.Reason) {
			w.WriteHeader(400)
			return
		}
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		ar, qErr := func() (ApprovalRequest, error) {
			defer tx.Rollback()
			return s.createQuotaRequestTx(tx, owner, req.RequestedLimit, req.Reason)
		}()
		s.dbRW.RUnlock()
		if qErr != nil {
			if errors.Is(qErr, ErrUnauthorized) {
				w.WriteHeader(401)
			} else {
				writeAccountError(w, 400, qErr)
			}
			return
		}
		_ = json.NewEncoder(w).Encode(ar)

	default:
		w.WriteHeader(400)
	}
}

func (s *Server) loadAccountInfo(owner, currentHash string) (AccountInfo, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	now := time.Now().Unix()
	if err := s.cleanupExpiredApprovalsLocked(owner); err != nil {
		return AccountInfo{}, err
	}
	var info AccountInfo
	var allowSelfRem, allowPwd, hasPwd int
	var uname sql.NullString
	err := s.db.QueryRow(`SELECT u.id, COALESCE(NULLIF(up.nickname,''), u.name), up.username,
  EXISTS(SELECT 1 FROM accounts a WHERE a.owner=u.id),
  COALESCE(up.joined_at,0), COALESCE(up.device_limit,2), COALESCE(up.approval_mode,'device'),
  COALESCE(up.allow_self_remove,1), COALESCE(up.allow_password,1),
  (SELECT COUNT(*) FROM devices d WHERE d.owner=u.id),
  (SELECT COUNT(*) FROM devices d LEFT JOIN device_meta m ON m.hash=d.token_hash WHERE d.owner=u.id AND COALESCE(m.last_seen_at,0)>=?),
  COALESCE((SELECT name FROM device_names WHERE hash=?),'')
FROM users u
LEFT JOIN user_policies up ON up.owner=u.id
WHERE u.id=?`, now-deviceOnlineWindowSec, currentHash, owner).Scan(
		&info.UserID, &info.Nickname, &uname, &hasPwd, &info.JoinedAt,
		&info.DeviceLimit, &info.ApprovalMode, &allowSelfRem, &allowPwd,
		&info.DeviceCount, &info.OnlineCount, &info.CurrentDeviceName)
	if err != nil {
		return AccountInfo{}, err
	}
	info.Username = uname.String
	info.HasPassword = hasPwd != 0
	info.Admin = info.UserID == "admin"
	info.AllowSelfRemove = allowSelfRem != 0
	info.AllowPassword = allowPwd != 0
	info.CurrentDeviceHash = currentHash
	pending, err := queryApprovals(s.db, owner, ApprovalDevice, ApprovalStatusPending)
	if err != nil {
		return AccountInfo{}, err
	}
	info.PendingApprovals = pending
	return info, nil
}

func (s *Server) handleAccountRecovery(w http.ResponseWriter, r *http.Request) {
	var req accountRecoveryRequest
	if !decodeAccount(w, r, 4096, &req) {
		return
	}
	if r.Header.Get("Authorization") != "" {
		w.WriteHeader(403)
		return
	}
	switch req.Action {
	case "poll":
		if !validID(req.PollToken) {
			w.WriteHeader(400)
			return
		}
		pollHash := digest(req.PollToken)
		now := time.Now().Unix()
		res, statusErr := func() (ApprovalPollResult, error) {
			s.dbRW.RLock()
			defer s.dbRW.RUnlock()
			tx, err := s.db.Begin()
			if err != nil {
				return ApprovalPollResult{}, err
			}
			defer tx.Rollback()
			var id, status, scope, issuedHash string
			var expiresAt, resolvedAt int64
			err = tx.QueryRow(`SELECT id, status, approver_scope, issued_device_hash, expires_at, resolved_at FROM approval_requests WHERE poll_token_hash=?`, pollHash).
				Scan(&id, &status, &scope, &issuedHash, &expiresAt, &resolvedAt)
			if errors.Is(err, sql.ErrNoRows) {
				return ApprovalPollResult{Status: ApprovalStatusExpired}, nil
			}
			if err != nil {
				return ApprovalPollResult{}, err
			}
			if status == ApprovalStatusPending {
				if expiresAt <= now {
					if _, err := tx.Exec(`UPDATE approval_requests SET status='expired' WHERE id=? AND status='pending'`, id); err != nil {
						return ApprovalPollResult{}, err
					}
					if err := tx.Commit(); err != nil {
						return ApprovalPollResult{}, err
					}
					return ApprovalPollResult{Status: ApprovalStatusExpired}, nil
				}
				return ApprovalPollResult{Status: ApprovalStatusPending, ApprovalMode: scope, Expires: expiresAt}, nil
			}
			if status == ApprovalStatusApproved {
				// Approval reserves a slot. An administrator may have withdrawn
				// it or disabled the member before this poll. Recheck in the
				// claim transaction so the client never saves a dead binding.
				var available bool
				if err := tx.QueryRow(`SELECT EXISTS(
 SELECT 1 FROM approval_requests ar
 JOIN devices d ON d.token_hash=ar.issued_device_hash AND d.owner=ar.owner
 JOIN users u ON u.id=ar.owner AND u.disabled=0
 WHERE ar.id=?)`, id).Scan(&available); err != nil {
					return ApprovalPollResult{}, err
				}
				a := &s.accounts
				a.invitations.Lock()
				grant, found := a.approvedTokens[id]
				expired := !available || !found || grant.Expires <= now || (resolvedAt > 0 && resolvedAt+approvedTokenTTLSec <= now)
				if expired && found {
					delete(a.approvedTokens, id)
				}
				a.invitations.Unlock()
				if expired {
					if issuedHash != "" {
						if _, err := tx.Exec(`DELETE FROM devices WHERE token_hash=?`, issuedHash); err != nil {
							return ApprovalPollResult{}, err
						}
					}
					if _, err := tx.Exec(`UPDATE approval_requests SET status='expired' WHERE id=? AND status='approved'`, id); err != nil {
						return ApprovalPollResult{}, err
					}
					if err := tx.Commit(); err != nil {
						return ApprovalPollResult{}, err
					}
					return ApprovalPollResult{Status: ApprovalStatusExpired}, nil
				}
				if _, err := tx.Exec(`UPDATE approval_requests SET status='claimed', expires_at=? WHERE id=? AND status='approved'`, now+approvedTokenTTLSec, id); err != nil {
					return ApprovalPollResult{}, err
				}
				if err := tx.Commit(); err != nil {
					return ApprovalPollResult{}, err
				}
				// If this answer is lost the device never appears; remember it
				// so that its place in the device limit is freed again.
				a.invitations.Lock()
				a.approvedTokens[id] = approvedDeviceGrant{Device: grant.Device, Expires: now + approvedTokenTTLSec}
				a.invitations.Unlock()
				return ApprovalPollResult{
					Status:  ApprovalStatusApproved,
					Token:   grant.Token,
					Library: grant.Library,
				}, nil
			}
			return ApprovalPollResult{Status: status}, nil
		}()
		if statusErr != nil {
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(res)

	case "reset-password":
		username := strings.TrimSpace(req.Username)
		if !validPassword(req.NewPassword) || strings.TrimSpace(req.ResetCode) == "" || len(req.ResetCode) > 128 || (username != "" && !validNickname(username)) {
			w.WriteHeader(400)
			return
		}
		if !s.accounts.resetSem.acquire(r) {
			writeAccountBusy(w)
			return
		}
		defer s.accounts.resetSem.release()

		rawCode := strings.TrimSpace(req.ResetCode)
		if _, frag, ok := strings.Cut(rawCode, "#reset-"); ok {
			rawCode = frag
		}
		rawCode = strings.TrimPrefix(rawCode, "reset-")

		now := time.Now().Unix()
		resetBucket := digest("reset-global")
		// The limit protects the six-digit code. Reset links cannot be guessed,
		// so they stay usable while strangers keep the code locked.
		byLink := validID(rawCode)
		if !byLink {
			s.dbRW.RLock()
			_, _ = s.db.Exec(forgetLimitsSQL, now)
			var blocked int
			err := s.db.QueryRow("SELECT count(*) FROM login_limits WHERE bucket=? AND failures>=10", resetBucket).Scan(&blocked)
			s.dbRW.RUnlock()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			if blocked != 0 {
				writeAccountError(w, 429, ErrAccountBusy)
				return
			}
		}
		countFailure := func() {
			if byLink {
				return
			}
			s.dbRW.RLock()
			defer s.dbRW.RUnlock()
			_, _ = s.db.Exec("INSERT INTO login_limits VALUES(?,?,1) ON CONFLICT(bucket) DO UPDATE SET failures=failures+1", resetBucket, time.Now().Unix()+300)
		}
		codeDigest := digest(normalizeResetCode(rawCode))
		tokenDigest := digest(rawCode)

		a := &s.accounts
		a.invitations.Lock()
		var matchedOwner, matchedTokenHash string
		for ownerID, rec := range a.resets {
			if rec.Expires <= now {
				delete(a.resets, ownerID)
				continue
			}
			if subtle.ConstantTimeCompare([]byte(rec.CodeHash), []byte(codeDigest)) == 1 ||
				(validID(rawCode) && subtle.ConstantTimeCompare([]byte(rec.TokenHash), []byte(tokenDigest)) == 1) {
				matchedOwner = ownerID
				matchedTokenHash = rec.TokenHash
				break
			}
		}
		a.invitations.Unlock()

		if matchedOwner == "" {
			countFailure()
			writeAccountError(w, 403, ErrResetInvalid)
			return
		}
		salt := ID()
		verifier, err := passwordVerifier(req.NewPassword, salt)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		status, txErr := func() (int, error) {
			defer tx.Rollback()
			a.invitations.Lock()
			curReset, stillValid := a.resets[matchedOwner]
			a.invitations.Unlock()
			if !stillValid || curReset.TokenHash != matchedTokenHash || curReset.Expires <= time.Now().Unix() {
				return 403, ErrResetInvalid
			}
			var dbName string
			var curUsername sql.NullString
			var allowPwd int
			if err := tx.QueryRow(`SELECT u.name, up.username, COALESCE(up.allow_password, 1) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.disabled=0`, matchedOwner).Scan(&dbName, &curUsername, &allowPwd); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 403, ErrResetInvalid
				}
				return 500, err
			}
			if matchedOwner != "admin" && allowPwd == 0 {
				return 403, ErrPasswordNotAllowed
			}
			// If caller specified username, ensure it doesn't collide or mismatches an existing username.
			targetUser := curUsername.String
			if targetUser != "" {
				if username != "" && !strings.EqualFold(username, targetUser) {
					return 403, ErrResetInvalid
				}
			} else {
				if username != "" {
					var conflict int
					if err := tx.QueryRow(`SELECT COUNT(*) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id!=? AND (u.name=? OR up.username=?)`, matchedOwner, username, username).Scan(&conflict); err != nil {
						return 500, err
					}
					if conflict > 0 {
						return 409, ErrNameTaken
					}
					targetUser = username
				} else {
					targetUser = dbName
				}
			}
			if _, err := tx.Exec(`INSERT INTO accounts(owner,salt,verifier) VALUES(?,?,?) ON CONFLICT(owner) DO UPDATE SET salt=excluded.salt, verifier=excluded.verifier`, matchedOwner, salt, verifier); err != nil {
				return 500, err
			}
			if _, err := tx.Exec(`UPDATE user_policies SET username=? WHERE owner=?`, targetUser, matchedOwner); err != nil {
				return 409, ErrNameTaken
			}
			if err := expireLoginRequests(tx, matchedOwner); err != nil {
				return 500, err
			}
			var folded1, folded2 string
			_ = tx.QueryRow("SELECT lower(?), lower(?)", targetUser, dbName).Scan(&folded1, &folded2)
			for _, folded := range []string{folded1, folded2} {
				_, _ = tx.Exec("DELETE FROM login_limits WHERE bucket='name:'||?1 OR substr(bucket,1,64)=?1", digest(folded))
			}
			if err := tx.Commit(); err != nil {
				return 500, err
			}
			a.invitations.Lock()
			if cur, ok := a.resets[matchedOwner]; ok && cur.TokenHash == matchedTokenHash {
				delete(a.resets, matchedOwner)
			}
			a.invitations.Unlock()
			return 200, nil
		}()
		s.dbRW.RUnlock()
		if status != 200 {
			if status == 403 && errors.Is(txErr, ErrResetInvalid) {
				countFailure()
			}
			if status == 500 {
				w.WriteHeader(500)
			} else {
				writeAccountError(w, status, txErr)
			}
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "request-quota":
		if strings.TrimSpace(req.Username) == "" || !validPassword(req.Password) || !validReason(req.Reason) {
			w.WriteHeader(400)
			return
		}
		owner, _, _, err := s.verifyAccountPassword(r, strings.TrimSpace(req.Username), req.Password)
		if err != nil {
			switch {
			case errors.Is(err, ErrServerBusy):
				writeAccountBusy(w)
			case errors.Is(err, ErrAccountBusy):
				w.WriteHeader(429)
			case errors.Is(err, ErrAccountDenied):
				writeAccountError(w, 403, err)
			default:
				w.WriteHeader(500)
			}
			return
		}
		s.dbRW.RLock()
		tx, err := s.db.Begin()
		if err != nil {
			s.dbRW.RUnlock()
			w.WriteHeader(500)
			return
		}
		ar, qErr := func() (ApprovalRequest, error) {
			defer tx.Rollback()
			if owner != "admin" {
				var allowPwd int
				if err := tx.QueryRow(`SELECT COALESCE((SELECT allow_password FROM user_policies WHERE owner=?), 1)`, owner).Scan(&allowPwd); err != nil {
					return ApprovalRequest{}, err
				}
				if allowPwd == 0 {
					return ApprovalRequest{}, ErrPasswordNotAllowed
				}
			}
			return s.createQuotaRequestTx(tx, owner, req.RequestedLimit, req.Reason)
		}()
		s.dbRW.RUnlock()
		if qErr != nil {
			switch {
			case errors.Is(qErr, ErrPasswordNotAllowed):
				writeAccountError(w, 403, qErr)
			case errors.Is(qErr, ErrUnauthorized):
				writeAccountError(w, 403, ErrAccountDenied)
			default:
				writeAccountError(w, 400, qErr)
			}
			return
		}
		_ = json.NewEncoder(w).Encode(ar)

	default:
		w.WriteHeader(400)
	}
}

func writeDeviceLimitError(w http.ResponseWriter, e *DeviceLimitError) {
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    "device_limit_reached",
		"error":   e.Error(),
		"current": e.Current,
		"limit":   e.Limit,
		"user":    e.User,
	})
}

func writePendingApproval(w http.ResponseWriter, e *PendingApprovalError) {
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":       "pending_approval",
		"approvalId":   e.ApprovalID,
		"approvalMode": e.ApprovalMode,
		"pollToken":    e.PollToken,
		"expires":      e.Expires,
		"current":      e.Current,
		"limit":        e.Limit,
	})
}

func writeAccountError(w http.ResponseWriter, status int, err error) {
	code := "error"
	switch {
	case errors.Is(err, ErrSelfRemoveDisabled):
		code = "self_remove_disabled"
	case errors.Is(err, ErrPasswordAlreadySet):
		code = "password_already_set"
	case errors.Is(err, ErrPasswordNotAllowed):
		code = "password_not_allowed"
	case errors.Is(err, ErrResetInvalid):
		code = "reset_invalid"
	case errors.Is(err, ErrNameTaken):
		code = "name_taken"
	case errors.Is(err, ErrAccountDenied):
		code = "denied"
	case errors.Is(err, ErrServerBusy):
		code = "server_busy"
	case errors.Is(err, ErrAccountBusy):
		code = "busy"
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "error": err.Error()})
}

func writeAccountBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	writeAccountError(w, http.StatusServiceUnavailable, ErrServerBusy)
}

// writePairLocked tells a holder of a valid code that waiting or the link
// helps, whereas asking for yet another code does not.
func writePairLocked(w http.ResponseWriter, e *PairLockedError) {
	w.Header().Set("Retry-After", strconv.Itoa(e.Seconds))
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": "pair_locked", "error": e.Error(), "seconds": e.Seconds})
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
