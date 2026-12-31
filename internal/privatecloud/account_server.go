//go:build !android

package privatecloud

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const accountSchema = `
CREATE TABLE IF NOT EXISTS accounts(owner TEXT PRIMARY KEY,salt TEXT NOT NULL,verifier BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS login_limits(bucket TEXT PRIMARY KEY,expires INTEGER NOT NULL,failures INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS self_invites(hash TEXT PRIMARY KEY,issuer TEXT NOT NULL);
CREATE TRIGGER IF NOT EXISTS clear_self_invite AFTER DELETE ON invite BEGIN
 DELETE FROM self_invites WHERE hash=old.hash;
END;
CREATE TRIGGER IF NOT EXISTS revoke_self_invite AFTER DELETE ON devices BEGIN
 DELETE FROM invite WHERE hash IN (SELECT hash FROM self_invites WHERE issuer=old.token_hash);
END;`

type accountState struct {
	// Lock order: dbRW, then the only database connection (a query or an open
	// transaction), then invitations. Never use the database while holding it:
	// a transaction may be waiting for it.
	invitations    sync.Mutex
	pending        map[string]int64
	pendingMeta    map[string]pendingMemberInvite
	pendingCode    map[string]string
	resets         map[string]pendingPasswordReset
	approvedTokens map[string]approvedDeviceGrant
	seenMu         sync.Mutex
	lastSeen       map[string]int64
	// Everybody can reach the first two; strangers trying passwords must not
	// stand in the way of a reset or of a signed-in member.
	loginSem    *accountSlot
	registerSem *accountSlot
	resetSem    *accountSlot
	changeSem   *accountSlot
	gate        loginGate
	familiar    familiarAddrs
}

func newAccountState() accountState {
	return accountState{
		loginSem:    newAccountSlot(),
		registerSem: newAccountSlot(),
		resetSem:    newAccountSlot(),
		changeSem:   newAccountSlot(),
	}
}

// One password derivation takes most of a second on a slow CPU, so the wait
// covers several of them. The queue is short because anyone can join it.
const (
	accountSlotWait  = 5 * time.Second
	accountSlotQueue = 8
	// Once strangers have failed too often, a wrong password is answered late
	// and unknown names no longer reach the slot, see verifyAccountPassword.
	accountFloodDelay = 2 * time.Second
	// Rows login_limits may hold, apart from one or two for each member.
	accountFloodNames = 1000
)

// accountSlot admits one password derivation at a time.
type accountSlot struct {
	slot    chan struct{}
	waiting atomic.Int32
}

func newAccountSlot() *accountSlot { return &accountSlot{slot: make(chan struct{}, 1)} }

func (a *accountSlot) release() { <-a.slot }

func (a *accountSlot) acquire(r *http.Request) bool {
	select {
	case a.slot <- struct{}{}:
		return true
	default:
	}
	defer a.waiting.Add(-1)
	if a.waiting.Add(1) > accountSlotQueue {
		return false
	}
	timer := time.NewTimer(accountSlotWait)
	defer timer.Stop()
	select {
	case a.slot <- struct{}{}:
		return true
	case <-timer.C:
		return false
	case <-r.Context().Done():
		return false
	}
}

// Registration grants are intentionally lost on restart and never copied to
// a backup. The token has no relation to an existing library or a user id.
func (s *Server) InviteRegistration() (Pairing, error) {
	return s.inviteMemberInternal(MemberInviteOptions{}, false)
}
func LocalInviteRegistration(dir string) (out Pairing, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/register-invite", userRequest{}, &out)
	return
}

func decodeAccount(w http.ResponseWriter, r *http.Request, max int64, v any) bool {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	// These routes are for native clients, never cross-site form submissions.
	if r.Header.Get("Origin") != "" || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(403)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return false
	}
	return true
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request, registration string) {
	var req accountRequest
	if !decodeAccount(w, r, 4096, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.DeviceName = strings.TrimSpace(req.DeviceName)
	if !req.valid() {
		w.WriteHeader(400)
		return
	}
	if registration == "" && r.Header.Get("Authorization") != "" {
		w.WriteHeader(403)
		return
	}
	// Bound password work independently of sync and release the DB connection
	// before deriving a key. Separate login and register slots with a brief
	// bounded wait prevent spurious 429s when two users arrive simultaneously.
	var reply accountReply
	var err error
	if registration != "" {
		if !s.accounts.registerSem.acquire(r) {
			writeAccountBusy(w)
			return
		}
		defer s.accounts.registerSem.release()
		reply, err = s.registerAccount(req, registration)
	} else {
		reply, err = s.loginAccount(r, req)
	}
	var limitErr *DeviceLimitError
	var pendingErr *PendingApprovalError
	switch {
	case errors.As(err, &pendingErr):
		writePendingApproval(w, pendingErr)
	case errors.As(err, &limitErr):
		writeDeviceLimitError(w, limitErr)
	case errors.Is(err, ErrPasswordNotAllowed):
		writeAccountError(w, 403, err)
	case errors.Is(err, ErrAccountDenied):
		w.WriteHeader(403)
	case errors.Is(err, ErrServerBusy):
		writeAccountBusy(w)
	case errors.Is(err, ErrAccountBusy):
		w.WriteHeader(429)
	case errors.Is(err, ErrNameTaken):
		w.WriteHeader(409)
	case err != nil:
		s.fail(w, r, err)
	default:
		json.NewEncoder(w).Encode(reply)
	}
}

// accountPBKDF2Iterations is a variable only so that tests can run quickly.
var accountPBKDF2Iterations = 600000

func passwordVerifier(password, salt string) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, []byte(salt), accountPBKDF2Iterations, 32)
}

func (s *Server) registerAccount(req accountRequest, grant string) (accountReply, error) {
	a := &s.accounts
	a.invitations.Lock()
	expiry := a.pending[grant]
	meta := a.pendingMeta[grant]
	a.invitations.Unlock()
	if expiry <= time.Now().Unix() {
		return accountReply{}, ErrAccountDenied
	}
	if meta.AllowPassword != nil && !*meta.AllowPassword {
		return accountReply{}, ErrPasswordNotAllowed
	}
	salt := ID()
	verifier, err := passwordVerifier(req.Password, salt)
	if err != nil {
		return accountReply{}, err
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return accountReply{}, err
	}
	defer tx.Rollback()
	giveBack, ok := s.claimMemberInvite(grant)
	if !ok {
		return accountReply{}, ErrAccountDenied
	}
	joined := false
	defer func() {
		if !joined {
			giveBack()
		}
	}()
	var defAllowPwd int
	var defLimit int
	var defMode string
	var defSelfRem int
	if err := tx.QueryRow(`SELECT default_device_limit,default_approval_mode,default_allow_self_remove,default_allow_password FROM server_defaults WHERE id=1`).
		Scan(&defLimit, &defMode, &defSelfRem, &defAllowPwd); err != nil {
		return accountReply{}, err
	}
	allowPwd := defAllowPwd != 0
	if meta.AllowPassword != nil {
		allowPwd = *meta.AllowPassword
	}
	if !allowPwd {
		return accountReply{}, ErrPasswordNotAllowed
	}
	limit := defLimit
	if meta.DeviceLimit != nil {
		limit = *meta.DeviceLimit
	}
	mode := defMode
	if validApprovalMode(meta.ApprovalMode) {
		mode = meta.ApprovalMode
	}
	var conflict int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.name=? OR up.username=?`, req.Name, req.Name).Scan(&conflict); err != nil {
		return accountReply{}, err
	}
	if conflict > 0 {
		return accountReply{}, ErrNameTaken
	}
	owner, lib := ID(), ID()
	res, err := tx.Exec("INSERT INTO users(id,name,library) VALUES(?,?,?) ON CONFLICT(name) DO NOTHING", owner, req.Name, lib)
	if err != nil {
		return accountReply{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return accountReply{}, ErrNameTaken
	}
	nick := strings.TrimSpace(req.Nickname)
	if nick == "" {
		nick = strings.TrimSpace(meta.PresetName)
	}
	if nick == "" {
		nick = req.Name
	}
	now := time.Now().Unix()
	if _, err := tx.Exec(`UPDATE user_policies SET nickname=?, username=?, joined_at=?, device_limit=?, approval_mode=?, allow_self_remove=?, allow_password=1 WHERE owner=?`,
		nick, req.Name, now, limit, mode, defSelfRem, owner); err != nil {
		return accountReply{}, err
	}
	if _, err = tx.Exec("INSERT INTO accounts VALUES(?,?,?)", owner, salt, verifier); err != nil {
		return accountReply{}, err
	}
	reply, err := grantLogin(tx, owner, lib, req.DeviceName, req.Platform)
	joined = err == nil
	return reply, err
}

func grantLogin(tx *sql.Tx, owner, lib, deviceName, platform string) (accountReply, error) {
	key := ID()
	keyHash := digest(key)
	now := time.Now().Unix()
	if _, err := tx.Exec("INSERT INTO devices(token_hash,owner) VALUES(?,?)", keyHash, owner); err != nil {
		return accountReply{}, err
	}
	if deviceName != "" {
		if _, err := tx.Exec("INSERT INTO device_names(hash,name) VALUES(?,?)", keyHash, deviceName); err != nil {
			return accountReply{}, err
		}
	}
	if _, err := tx.Exec("INSERT OR REPLACE INTO device_meta(hash,platform,created_at,last_seen_at) VALUES(?,?,?,?)", keyHash, platform, now, now); err != nil {
		return accountReply{}, err
	}
	return accountReply{key, lib}, tx.Commit()
}

// loginAttempt names the rows of login_limits that an attempt counts towards:
// "<name>@<address>" locks one address out of one name ("<name>#<address>" when
// the address may be shared), "addr:" locks an address out of every name, and
// "name:" (or "none:" for a name without a password) slows a name down for all
// addresses that are new to it.
type loginAttempt struct {
	name, key, folded string
	vouched           bool // the address is one client's own, see clientAddr
}

func (a loginAttempt) pair() string {
	if a.vouched {
		return a.folded + "@" + digest(a.key)[:32]
	}
	return a.folded + "#" + digest(a.key)[:32]
}
func (a loginAttempt) addr() string { return "addr:" + digest(a.key) }

// verifyAccountPassword checks rate limits and PBKDF2 verifier for a username+password pair.
//
// Failures lock the address they come from. A name attacked from many addresses
// is never locked, only slowed down, and not for the addresses its member uses.
//
// While strangers are flooding the login, unknown names are turned away without
// deriving a password: nothing can match them, and members keep the slot. That
// leaves the limits per name to bound the guesses at real accounts. Every wrong
// answer takes the same time, so it does not tell whether a name exists.
func (s *Server) verifyAccountPassword(r *http.Request, loginName, password string) (owner, lib, bucket string, err error) {
	reply := time.Now().Add(accountFloodDelay)
	a := loginAttempt{name: loginName}
	a.key, a.vouched = s.clientAddr(r)
	slow, err := s.loginAllowed(&a)
	if err != nil {
		return "", "", "", err
	}
	if slow {
		if err = s.accounts.gate.enter(r.Context(), a.folded, a.key); err != nil {
			return "", "", "", err
		}
	}
	flooded, err := s.refuseUnknownName(a)
	if err == nil {
		owner, lib, err = s.checkAccountPassword(r, a, password, slow)
	}
	if flooded && errors.Is(err, ErrAccountDenied) {
		select {
		case <-time.After(time.Until(reply)):
		case <-r.Context().Done():
		}
	}
	return owner, lib, a.pair(), err
}

const accountByNameSQL = ` FROM accounts a
JOIN users u ON u.id=a.owner
LEFT JOIN user_policies up ON up.owner=u.id
WHERE u.disabled=0 AND (up.username=?1 OR (up.username IS NULL AND u.name=?1))`

// No limit lasts longer than 300 seconds. One that seems to was recorded while
// the clock was ahead.
const forgetLimitsSQL = "DELETE FROM login_limits WHERE expires<=?1 OR expires>?1+300"

// loginAllowed refuses a locked address. slow reports that the name has had too
// many failures from everywhere and that this address is new to it.
func (s *Server) loginAllowed(a *loginAttempt) (slow bool, err error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if a.folded == "" {
		var folded string
		if err = s.db.QueryRow("SELECT lower(?)", a.name).Scan(&folded); err != nil {
			return false, err
		}
		a.folded = digest(folded)
	}
	var pair, addr, name int
	if err = s.db.QueryRow(`SELECT COALESCE(max(CASE WHEN bucket=?1 THEN failures END),0), COALESCE(max(CASE WHEN bucket=?2 THEN failures END),0),
 COALESCE(max(CASE WHEN bucket IN ('name:'||?3,'none:'||?3) THEN failures END),0)
FROM login_limits WHERE bucket IN (?1,?2,'name:'||?3,'none:'||?3) AND expires>?4 AND expires<=?4+300`,
		a.pair(), a.addr(), a.folded, time.Now().Unix()).Scan(&pair, &addr, &name); err != nil {
		return false, err
	}
	if pair >= loginPairFailures || a.vouched && addr >= loginAddrFailures {
		return false, ErrAccountBusy
	}
	if name < loginNameFailures {
		return false, nil
	}
	if a.vouched {
		var owner string
		err = s.db.QueryRow("SELECT a.owner"+accountByNameSQL, a.name).Scan(&owner)
		if err == nil && s.accounts.familiar.has(owner, a.key) {
			return false, nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}
	return true, nil
}

// refuseUnknownName reports whether the login is flooded and, only then, counts
// and refuses an attempt at a name without a password.
func (s *Server) refuseUnknownName(a loginAttempt) (flooded bool, err error) {
	now := time.Now().Unix()
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	// One transaction, so that parallel attempts cannot get past the count.
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM login_limits WHERE bucket='all' AND failures>=30 AND expires>?1 AND expires<=?1+300)", now).Scan(&flooded); err != nil || !flooded {
		return false, err
	}
	var known bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1"+accountByNameSQL+")", a.name).Scan(&known); err != nil || known {
		return true, err
	}
	// Known names are turned away uncounted while the queue is full.
	if s.accounts.loginSem.waiting.Load() >= accountSlotQueue {
		return true, ErrServerBusy
	}
	var blocked bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM login_limits WHERE (bucket=?1 AND failures>=?2 OR ?3 AND bucket=?4 AND failures>=?5)
 AND expires>?6 AND expires<=?6+300)`, a.pair(), loginPairFailures, a.vouched, a.addr(), loginAddrFailures, now).Scan(&blocked); err != nil {
		return true, err
	}
	if blocked {
		return true, ErrAccountBusy
	}
	if err = errors.Join(countLoginFailure(tx, a, false), tx.Commit()); err != nil {
		return true, err
	}
	return true, ErrAccountDenied
}

// countLoginFailure also keeps a flood marked as such while it goes on.
func countLoginFailure(tx *sql.Tx, a loginAttempt, known bool) error {
	now := time.Now().Unix()
	if _, err := tx.Exec(forgetLimitsSQL, now); err != nil {
		return err
	}
	name, addName, addPair := "none:"+a.folded, countBounded, countBounded
	if known {
		// Never dropped to make room, or a flood of other names could clear it.
		// Neither is the lock of a shared address, the only one there is then.
		name, addName = "name:"+a.folded, countAlways
		if !a.vouched {
			addPair = countAlways
		}
	}
	if err := errors.Join(addName(tx, name, now), addPair(tx, a.pair(), now)); err != nil {
		return err
	}
	if a.vouched {
		if err := countBounded(tx, a.addr(), now); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`INSERT INTO login_limits VALUES('all',?,1) ON CONFLICT(bucket) DO UPDATE SET
 failures=failures+1, expires=CASE WHEN failures>=30 THEN max(expires,excluded.expires) ELSE expires END`, now+60)
	return err
}

func countAlways(tx *sql.Tx, bucket string, now int64) error {
	_, err := tx.Exec("INSERT INTO login_limits VALUES(?,?,1) ON CONFLICT(bucket) DO UPDATE SET failures=failures+1", bucket, now+300)
	return err
}

// countBounded counts a failure in a row that strangers can create at will. A
// full table drops the row with the fewest failures, so that a flood of new
// addresses does not release locked ones.
func countBounded(tx *sql.Tx, bucket string, now int64) error {
	res, err := tx.Exec("UPDATE login_limits SET failures=failures+1 WHERE bucket=?", bucket)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 0 {
		return err
	}
	var rows int
	if err = tx.QueryRow("SELECT count(*) FROM login_limits WHERE substr(bucket,1,5)<>'name:'").Scan(&rows); err != nil {
		return err
	}
	if rows >= accountFloodNames {
		res, err = tx.Exec(`DELETE FROM login_limits WHERE bucket=(SELECT bucket FROM login_limits
 WHERE substr(bucket,1,5) IN ('addr:','none:') OR substr(bucket,65,1)='@' ORDER BY failures, expires LIMIT 1)`)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
	}
	_, err = tx.Exec("INSERT INTO login_limits VALUES(?,?,1)", bucket, now+300)
	return err
}

func (s *Server) checkAccountPassword(r *http.Request, a loginAttempt, password string, waited bool) (owner, lib string, err error) {
	for {
		if !s.accounts.loginSem.acquire(r) {
			return "", "", ErrServerBusy
		}
		// Others may have failed since the first look; nobody can while the
		// slot is held.
		slow, err := s.loginAllowed(&a)
		if err == nil && (!slow || waited) {
			break
		}
		s.accounts.loginSem.release()
		if err == nil {
			err = s.accounts.gate.enter(r.Context(), a.folded, a.key)
		}
		if err != nil {
			return "", "", err
		}
		waited = true
	}
	defer s.accounts.loginSem.release()
	var salt string
	var verifier []byte
	err = func() error {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		err := s.db.QueryRow("SELECT a.owner, u.library, a.salt, a.verifier"+accountByNameSQL, a.name).Scan(&owner, &lib, &salt, &verifier)
		if errors.Is(err, sql.ErrNoRows) {
			salt = ID()
			verifier = make([]byte, 32)
			return nil
		}
		return err
	}()
	if err != nil {
		return "", "", err
	}
	test, err := passwordVerifier(password, salt)
	if err != nil {
		return "", "", err
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if subtle.ConstantTimeCompare(test, verifier) != 1 || owner == "" {
		tx, err := s.db.Begin()
		if err != nil {
			return "", "", err
		}
		defer tx.Rollback()
		if err = errors.Join(countLoginFailure(tx, a, owner != ""), tx.Commit()); err != nil {
			return "", "", err
		}
		return "", "", ErrAccountDenied
	}
	// Recheck after slow password derivation: disable or password rotation must win.
	var enabled int
	if err = s.db.QueryRow("SELECT count(*) FROM users JOIN accounts ON owner=users.id WHERE owner=? AND disabled=0 AND verifier=?", owner, verifier).Scan(&enabled); err != nil {
		return "", "", err
	}
	if enabled != 1 {
		return "", "", ErrAccountDenied
	}
	if a.vouched {
		s.accounts.familiar.add(owner, a.key)
	}
	return owner, lib, nil
}

// Both the lookup and limiter use the same SQLite NOCASE name semantics.
func (s *Server) loginAccount(r *http.Request, req accountRequest) (accountReply, error) {
	owner, lib, bucket, err := s.verifyAccountPassword(r, req.Name, req.Password)
	if err != nil {
		return accountReply{}, err
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return accountReply{}, err
	}
	defer tx.Rollback()
	var displayName, approvalMode string
	var deviceLimit, allowPwd, disabled int
	if err = tx.QueryRow(`SELECT u.disabled, COALESCE(NULLIF(up.nickname,''), u.name),
  COALESCE(up.device_limit, CASE WHEN u.id='admin' THEN 0 ELSE 2 END),
  COALESCE(up.approval_mode, CASE WHEN u.id='admin' THEN 'self' ELSE 'device' END),
  COALESCE(up.allow_password, 1)
FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=?`, owner).Scan(&disabled, &displayName, &deviceLimit, &approvalMode, &allowPwd); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return accountReply{}, ErrAccountDenied
		}
		return accountReply{}, err
	}
	if disabled != 0 {
		return accountReply{}, ErrAccountDenied
	}
	if owner != "admin" && allowPwd == 0 {
		_, _ = tx.Exec("DELETE FROM login_limits WHERE bucket=?", bucket)
		_ = tx.Commit()
		return accountReply{}, ErrPasswordNotAllowed
	}
	if _, err = tx.Exec("DELETE FROM login_limits WHERE bucket=?", bucket); err != nil {
		return accountReply{}, err
	}
	if err = s.cleanupExpiredApprovalsTx(tx, owner, time.Now().Unix()); err != nil {
		return accountReply{}, err
	}
	var currentCount int
	if err = tx.QueryRow("SELECT COUNT(*) FROM devices WHERE owner=?", owner).Scan(&currentCount); err != nil {
		return accountReply{}, err
	}
	// Single-transaction quota enforcement: password login can NEVER bypass device limit.
	if deviceLimit > 0 && currentCount >= deviceLimit {
		_ = tx.Commit() // persist login_limits reset on valid password
		return accountReply{}, &DeviceLimitError{Current: currentCount, Limit: deviceLimit, User: displayName}
	}
	// Single-transaction approval policy enforcement.
	if owner != "admin" {
		switch approvalMode {
		case ApprovalAdmin:
			pendingErr, err := s.createPendingDeviceApprovalTx(tx, owner, ApprovalAdmin, req.DeviceName, req.Platform, currentCount, deviceLimit)
			if err != nil {
				return accountReply{}, err
			}
			return accountReply{}, pendingErr
		case ApprovalDevice:
			if currentCount >= 1 {
				pendingErr, err := s.createPendingDeviceApprovalTx(tx, owner, ApprovalDevice, req.DeviceName, req.Platform, currentCount, deviceLimit)
				if err != nil {
					return accountReply{}, err
				}
				return accountReply{}, pendingErr
			}
		}
	}
	return grantLogin(tx, owner, lib, req.DeviceName, req.Platform)
}

func (s *Server) handleOwnDevices(w http.ResponseWriter, r *http.Request, hash string) {
	var req accountDevicesRequest
	if !decodeAccount(w, r, 1024, &req) {
		return
	}
	var out any = struct{}{}
	var status int
	var limitErr *DeviceLimitError
	var accountErr error
	var authed bool

	func() {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		tx, err := s.db.Begin()
		if err != nil {
			status = 500
			return
		}
		defer tx.Rollback()
		var owner string
		if err = tx.QueryRow(deviceOwnerSQL, hash).Scan(&owner); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				status = 401
			} else {
				status = 500
			}
			return
		}
		authed = true
		switch req.Action {
		case "invite":
			if err = s.cleanupExpiredApprovalsTx(tx, owner, time.Now().Unix()); err != nil {
				status = 500
				return
			}
			var count, limit int
			var displayName string
			if err = tx.QueryRow(`SELECT (SELECT COUNT(*) FROM devices WHERE owner=?1),
  COALESCE((SELECT device_limit FROM user_policies WHERE owner=?1), CASE WHEN ?1='admin' THEN 0 ELSE 2 END),
  COALESCE((SELECT NULLIF(nickname,'') FROM user_policies WHERE owner=?1), (SELECT name FROM users WHERE id=?1))`, owner).Scan(&count, &limit, &displayName); err != nil {
				status = 500
				return
			}
			if limit > 0 && count >= limit {
				_ = tx.Commit()
				limitErr = &DeviceLimitError{Current: count, Limit: limit, User: displayName}
				return
			}
			out, err = s.issueInvite(tx, owner, true, hash)
			if err != nil {
				status = 500
			}
		case "list":
			if err = s.cleanupExpiredApprovalsTx(tx, owner, time.Now().Unix()); err != nil {
				status = 500
				return
			}
			out, err = queryUserDeviceDetails(tx, owner, hash)
			if err != nil {
				status = 500
				return
			}
			if err = tx.Commit(); err != nil {
				status = 500
			}
		case "logout", "remove":
			if req.Action == "logout" {
				req.Hash = hash
			} else {
				if !validLowerHex64(req.Hash) || req.Hash == hash {
					status = 400
					return
				}
				var allowSelfRem int
				if err = tx.QueryRow(`SELECT COALESCE((SELECT allow_self_remove FROM user_policies WHERE owner=?), 1)`, owner).Scan(&allowSelfRem); err != nil {
					status = 500
					return
				}
				if owner != "admin" && allowSelfRem == 0 {
					status = 403
					accountErr = ErrSelfRemoveDisabled
					return
				}
			}
			res, err := tx.Exec("DELETE FROM devices WHERE owner=? AND token_hash=?", owner, req.Hash)
			if err != nil {
				status = 500
				return
			}
			if n, _ := res.RowsAffected(); n != 1 {
				status = 404
				return
			}
			if err = tx.Commit(); err != nil {
				status = 500
			}
		default:
			status = 400
		}
	}()
	if authed && req.Action != "logout" {
		s.touchDeviceSeen(hash)
	}
	switch {
	case limitErr != nil:
		writeDeviceLimitError(w, limitErr)
	case accountErr != nil:
		writeAccountError(w, status, accountErr)
	case status != 0:
		w.WriteHeader(status)
	default:
		_ = json.NewEncoder(w).Encode(out)
	}
}
