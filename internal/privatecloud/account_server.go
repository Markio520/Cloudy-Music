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
	invitations sync.Mutex
	pending     map[string]int64
	loginSem    chan struct{}
	registerSem chan struct{}
}

func newAccountState() accountState {
	return accountState{
		loginSem:    make(chan struct{}, 1),
		registerSem: make(chan struct{}, 1),
	}
}

func acquireAccountSlot(r *http.Request, sem chan struct{}, wait time.Duration) bool {
	if sem == nil {
		return true
	}
	select {
	case sem <- struct{}{}:
		return true
	default:
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case sem <- struct{}{}:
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
	a := &s.accounts
	a.invitations.Lock()
	defer a.invitations.Unlock()
	now := time.Now()
	if a.pending == nil {
		a.pending = make(map[string]int64)
	}
	for k, expiry := range a.pending {
		if expiry <= now.Unix() {
			delete(a.pending, k)
		}
	}
	if len(a.pending) >= 64 {
		return Pairing{}, ErrAccountBusy
	}
	token := ID()
	expires := now.Add(5 * time.Minute).Unix()
	a.pending[digest(token)] = expires
	return Pairing{Link: s.Base + "#register-" + token, Expires: expires}, nil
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
	sem := s.accounts.loginSem
	if registration != "" {
		sem = s.accounts.registerSem
	}
	if !acquireAccountSlot(r, sem, 500*time.Millisecond) {
		w.WriteHeader(429)
		return
	}
	defer func() {
		if sem != nil {
			<-sem
		}
	}()
	var reply accountReply
	var err error
	if registration != "" {
		reply, err = s.registerAccount(req, registration)
	} else {
		reply, err = s.loginAccount(req)
	}
	switch {
	case errors.Is(err, ErrAccountDenied):
		w.WriteHeader(403)
	case errors.Is(err, ErrAccountBusy):
		w.WriteHeader(429)
	case errors.Is(err, ErrNameTaken):
		w.WriteHeader(409)
	case err != nil:
		w.WriteHeader(500)
	default:
		json.NewEncoder(w).Encode(reply)
	}
}

func passwordVerifier(password, salt string) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
}

func (s *Server) registerAccount(req accountRequest, grant string) (accountReply, error) {
	a := &s.accounts
	a.invitations.Lock()
	expiry := a.pending[grant]
	a.invitations.Unlock()
	if expiry <= time.Now().Unix() {
		return accountReply{}, ErrAccountDenied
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
	if expiry <= time.Now().Unix() {
		return accountReply{}, ErrAccountDenied
	}
	owner, lib := ID(), ID()
	res, err := tx.Exec("INSERT INTO users(id,name,library) VALUES(?,?,?) ON CONFLICT(name) DO NOTHING", owner, req.Name, lib)
	if err != nil {
		return accountReply{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return accountReply{}, ErrNameTaken
	}
	if _, err = tx.Exec("INSERT INTO accounts VALUES(?,?,?)", owner, salt, verifier); err != nil {
		return accountReply{}, err
	}
	reply, err := grantLogin(tx, owner, lib, req.DeviceName)
	if err == nil {
		a.invitations.Lock()
		delete(a.pending, grant)
		a.invitations.Unlock()
	}
	return reply, err
}

func grantLogin(tx *sql.Tx, owner, lib, deviceName string) (accountReply, error) {
	key := ID()
	if _, err := tx.Exec("INSERT INTO devices(token_hash,owner) VALUES(?,?)", digest(key), owner); err != nil {
		return accountReply{}, err
	}
	if deviceName != "" {
		if _, err := tx.Exec("INSERT INTO device_names(hash,name) VALUES(?,?)", digest(key), deviceName); err != nil {
			return accountReply{}, err
		}
	}
	return accountReply{key, lib}, tx.Commit()
}

// An outer limit covers username rotation and bounds the number of buckets.
// Both the lookup and limiter use the same SQLite NOCASE name semantics.
func (s *Server) loginAccount(req accountRequest) (accountReply, error) {
	now := time.Now().Unix()
	var bucket, owner, lib, salt string
	var verifier []byte
	err := func() error {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		if _, err := s.db.Exec("DELETE FROM login_limits WHERE expires<=?", now); err != nil {
			return err
		}
		var folded string
		if err := s.db.QueryRow("SELECT lower(?)", req.Name).Scan(&folded); err != nil {
			return err
		}
		bucket = digest(folded)
		var blocked int
		if err := s.db.QueryRow("SELECT count(*) FROM login_limits WHERE (bucket=? AND failures>=5) OR (bucket='all' AND failures>=30)", bucket).Scan(&blocked); err != nil {
			return err
		}
		if blocked != 0 {
			return ErrAccountBusy
		}
		err := s.db.QueryRow("SELECT owner,library,salt,verifier FROM accounts JOIN users ON users.id=owner WHERE users.name=? AND disabled=0", req.Name).Scan(&owner, &lib, &salt, &verifier)
		if errors.Is(err, sql.ErrNoRows) {
			salt = ID()
			verifier = make([]byte, 32)
			return nil
		}
		return err
	}()
	if err != nil {
		return accountReply{}, err
	}
	test, err := passwordVerifier(req.Password, salt)
	if err != nil {
		return accountReply{}, err
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	if subtle.ConstantTimeCompare(test, verifier) != 1 || owner == "" {
		failNow := time.Now().Unix()
		_, err = s.db.Exec("INSERT INTO login_limits VALUES(?,?,1),('all',?,1) ON CONFLICT(bucket) DO UPDATE SET failures=failures+1", bucket, failNow+300, failNow+60)
		if err != nil {
			return accountReply{}, err
		}
		return accountReply{}, ErrAccountDenied
	}
	tx, err := s.db.Begin()
	if err != nil {
		return accountReply{}, err
	}
	defer tx.Rollback()
	// Recheck after the slow password computation; disable must win.
	var enabled int
	if err = tx.QueryRow("SELECT count(*) FROM users JOIN accounts ON owner=users.id WHERE owner=? AND disabled=0 AND verifier=?", owner, verifier).Scan(&enabled); err != nil {
		return accountReply{}, err
	}
	if enabled != 1 {
		return accountReply{}, ErrAccountDenied
	}
	if _, err = tx.Exec("DELETE FROM login_limits WHERE bucket=?", bucket); err != nil {
		return accountReply{}, err
	}
	return grantLogin(tx, owner, lib, req.DeviceName)
}

func (s *Server) handleOwnDevices(w http.ResponseWriter, r *http.Request, hash string) {
	var req accountDevicesRequest
	if !decodeAccount(w, r, 1024, &req) {
		return
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	defer tx.Rollback()
	var owner string
	if err = tx.QueryRow(deviceOwnerSQL, hash).Scan(&owner); err != nil {
		w.WriteHeader(401)
		return
	}
	var out any = struct{}{}
	switch req.Action {
	case "invite":
		out, err = s.issueInvite(tx, owner, true, hash)
	case "list":
		var rows *sql.Rows
		rows, err = tx.Query("SELECT token_hash,COALESCE(name,'') FROM devices LEFT JOIN device_names ON hash=token_hash WHERE owner=? ORDER BY devices.rowid", owner)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		var devices []AccountDevice
		for rows.Next() {
			var item AccountDevice
			if err = rows.Scan(&item.Hash, &item.Name); err != nil {
				break
			}
			item.Current = item.Hash == hash
			devices = append(devices, item)
		}
		rows.Close()
		if err == nil {
			err = rows.Err()
		}
		out = devices
	case "logout", "remove":
		if req.Action == "logout" {
			req.Hash = hash
		} else if !isDeviceHash(req.Hash) || req.Hash == hash {
			w.WriteHeader(400)
			return
		}
		var res sql.Result
		res, err = tx.Exec("DELETE FROM devices WHERE owner=? AND token_hash=?", owner, req.Hash)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				w.WriteHeader(404)
				return
			}
			err = tx.Commit()
		}
	default:
		w.WriteHeader(400)
		return
	}
	if err != nil {
		w.WriteHeader(500)
		return
	}
	json.NewEncoder(w).Encode(out)
}
