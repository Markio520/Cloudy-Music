//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Admin security state lives beside the database, not inside it, so restoring a
// snapshot never rolls back second-factor or trusted-device state and snapshots
// never carry the TOTP secret.
const (
	adminAuthFile   = "admin-auth.json"
	adminLoginsFile = "admin-logins.json"
	adminHashFile   = "admin-password.bcrypt"

	maxLoginRecords   = 200
	maxTrustedDevices = 20
	trustedLifetime   = 30 * 24 * time.Hour
	maxAuthFileSize   = 256 << 10
)

type trustedDevice struct {
	ID      string `json:"id"`
	Token   string `json:"token_sha256"`
	Label   string `json:"label"`
	IP      string `json:"ip"`
	Created int64  `json:"created"`
	Used    int64  `json:"used"`
	Expires int64  `json:"expires"`
}

type adminAuthState struct {
	TOTPSecret  string          `json:"totp_secret,omitempty"` // empty: 2FA off
	TOTPLast    int64           `json:"totp_last_step,omitempty"`
	BackupSalt  string          `json:"backup_salt,omitempty"`
	BackupCodes []string        `json:"backup_code_hashes,omitempty"`
	Trusted     []trustedDevice `json:"trusted_devices,omitempty"`
	PasswordRef string          `json:"trusted_password_ref,omitempty"` // password the trust was granted under
	WarnDismiss bool            `json:"public_warning_dismissed,omitempty"`
}

// LoginRecord is one checked sign-in attempt. Requests refused by the lock are
// not recorded, so a flood cannot push out history or wear the disk.
type LoginRecord struct {
	Time int64  `json:"time"`
	IP   string `json:"ip"`
	OK   bool   `json:"ok"`
	Via  string `json:"via"`
}

// adminStore serialises all access to the two files. Nothing is cached, so an
// offline reset takes effect immediately.
type adminStore struct {
	mu  sync.Mutex
	dir string
}

func readJSONFile(path string, out any) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxAuthFileSize+1))
	if err != nil {
		return err
	}
	if len(raw) > maxAuthFileSize {
		return errors.New("文件过大")
	}
	return json.Unmarshal(raw, out)
}

func writeFileAtomic(path string, raw []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".admin-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// load fails closed: an unreadable state must not silently turn 2FA off.
func (s *adminStore) load() (adminAuthState, error) {
	var st adminAuthState
	if err := readJSONFile(filepath.Join(s.dir, adminAuthFile), &st); err != nil {
		return adminAuthState{}, errors.New("管理验证配置损坏或无法读取")
	}
	return st, nil
}

func (s *adminStore) save(st adminAuthState) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, adminAuthFile), raw)
}

func (s *adminStore) state() (adminAuthState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// update applies fn and persists the result unless fn returns an error.
func (s *adminStore) update(fn func(*adminAuthState) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	if err := fn(&st); err != nil {
		return err
	}
	return s.save(st)
}

func (s *adminStore) record(r LoginRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, adminLoginsFile)
	var list []LoginRecord
	if readJSONFile(path, &list) != nil {
		list = nil // a damaged history must not stop new records
	}
	list = append(list, r)
	if n := len(list) - maxLoginRecords; n > 0 {
		list = list[n:]
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw)
}

// logins returns the history newest first.
func (s *adminStore) logins() ([]LoginRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []LoginRecord
	if err := readJSONFile(filepath.Join(s.dir, adminLoginsFile), &list); err != nil {
		return nil, err
	}
	slices.Reverse(list)
	return list, nil
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (st *adminAuthState) pruneTrusted(now time.Time) {
	st.Trusted = slices.DeleteFunc(st.Trusted, func(d trustedDevice) bool { return now.Unix() >= d.Expires })
}

func (st *adminAuthState) findTrusted(token string, now time.Time) int {
	if token == "" {
		return -1
	}
	h := tokenHash(token)
	return slices.IndexFunc(st.Trusted, func(d trustedDevice) bool { return d.Token == h && now.Unix() < d.Expires })
}

func (st *adminAuthState) disableSecondFactor() {
	st.TOTPSecret, st.TOTPLast, st.BackupSalt, st.BackupCodes = "", 0, "", nil
	st.Trusted, st.PasswordRef, st.WarnDismiss = nil, "", false
}

// reset turns 2FA off even when the state file is damaged.
func (s *adminStore) reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		st = adminAuthState{}
	}
	st.disableSecondFactor()
	return s.save(st)
}
