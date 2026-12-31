//go:build !android

package privatecloud

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Both sides of this transition have user_version=2. Before accounts were
// added, devices could already be bound to distinct private spaces.
func TestAccountBackupBeforeAccountTables(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := backupAccountServer(t, dir)
	password := ID()
	d, owner := backupAccount(t, s, "迁移测试", password)
	withAccounts, e := s.Backup()
	if e != nil {
		t.Fatal(e)
	}
	withoutAccounts := filepath.Join(t.TempDir(), "pre-account.sqlite")
	if _, e = s.db.Exec("VACUUM INTO ?", withoutAccounts); e != nil {
		t.Fatal(e)
	}
	old, e := sql.Open("sqlite", withoutAccounts)
	if e != nil {
		t.Fatal(e)
	}
	defer old.Close()
	if _, e = old.Exec("DROP TRIGGER clear_self_invite; DROP TRIGGER revoke_self_invite; DROP TABLE self_invites; DROP TABLE accounts; DROP TABLE login_limits"); e != nil {
		t.Fatal(e)
	}
	if e = old.Close(); e != nil {
		t.Fatal(e)
	}
	if info, e := VerifyBackup(withoutAccounts); e != nil || info.SchemaVersion != 2 {
		t.Fatal("pre-account fixture invalid", e)
	}
	// A local rollback to a pre-account snapshot preserves the current
	// password, newer login policy state and device revocations.
	if e = d.Logout(t.Context()); e != nil {
		t.Fatal(e)
	}
	bucket := digest("合成限流记录")
	if _, e = s.db.Exec("INSERT INTO login_limits VALUES(?,?,?)", bucket, time.Now().Unix()+300, 4); e != nil {
		t.Fatal(e)
	}
	s.Close()
	if _, e = RestoreServerBackup(dir, withoutAccounts, true); e != nil {
		t.Fatal(e)
	}
	r := backupAccountServer(t, dir)
	checkBackupAccess(t, r, d, false)
	now, e := Login(t.Context(), r.Base, "迁移测试", password, "新设备")
	if e != nil || now.Library != d.Library {
		t.Fatal("lost current login on pre-account restore", e)
	}
	var counter int
	if e = r.db.QueryRow("SELECT failures FROM login_limits WHERE bucket=?", bucket).Scan(&counter); e != nil || counter != 4 {
		t.Fatal("login counter dropped", e)
	}
	if ids, e := r.UserDevices(owner); e != nil || len(ids) != 1 {
		t.Fatal("expected only the new device")
	}
	r.Close()
	if _, e = RestoreServerBackup(dir, withAccounts, true); e != nil {
		t.Fatal(e)
	}
	restarted := backupAccountServer(t, dir)
	checkBackupAccess(t, restarted, d, false)
	if _, e = Login(t.Context(), restarted.Base, "迁移测试", password, ""); e != nil {
		t.Fatal("unable to login after second restore", e)
	}
	// Conversely, a system currently lacking accounts must not acquire
	// passwords from an older backup just because the same space exists.
	pre := t.TempDir()
	if _, e = RestoreServerBackup(pre, withoutAccounts, true); e != nil {
		t.Fatal(e)
	}
	if _, e = RestoreServerBackup(pre, withAccounts, true); e != nil {
		t.Fatal(e)
	}
	without := backupAccountServer(t, pre)
	if _, e = Login(t.Context(), without.Base, "迁移测试", password, ""); !errors.Is(e, ErrAccountDenied) {
		t.Fatal("restored password without local credentials", e)
	}
}

func backupAccountServer(t *testing.T, dir string) *Server {
	t.Helper()
	s, e := Start(dir, "127.0.0.1:0", "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s
}

func backupAccount(t *testing.T, s *Server, name, password string) (Device, string) {
	t.Helper()
	grant, e := s.InviteRegistration()
	if e != nil {
		t.Fatal(e)
	}
	d, e := Register(t.Context(), grant.Link, name, password, "合成设备")
	if e != nil {
		t.Fatal("register", e)
	}
	var owner string
	if e = s.db.QueryRow("SELECT id FROM users WHERE library=?", d.Library).Scan(&owner); e != nil {
		t.Fatal(e)
	}
	return d, owner
}
func checkBackupAccess(t *testing.T, s *Server, device Device, want bool) {
	t.Helper()
	device.Base = s.Base
	_, e := device.Exchange(t.Context(), Batch{})
	if want && e != nil || !want && !errors.Is(e, ErrUnauthorized) {
		t.Fatalf("expected authorized=%t, got %v", want, e)
	}
}
func checkSnapshotPrivacy(t *testing.T, path string, forbidden ...string) {
	t.Helper()
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	for i, x := range forbidden {
		if x == "" || bytes.Contains(data, []byte(x)) {
			t.Fatalf("snapshot contains private marker %d", i)
		}
	}
}

func TestAccountBackupGrantsAndPrivacy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := backupAccountServer(t, dir)
	if err := s.SetServerDefaults(ServerDefaults{DefaultDeviceLimit: 0, DefaultApprovalMode: ApprovalSelf, DefaultAllowSelfRemove: true, DefaultAllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	pw, pw2 := ID(), ID()
	d, owner := backupAccount(t, s, "测试甲", pw)
	other, owner2 := backupAccount(t, s, "测试乙", pw2)
	valid, e := Login(ctx, s.Base, "测试甲", pw, "第二台测试机")
	if e != nil {
		t.Fatal(e)
	}
	invite, e := d.InviteDevice(ctx)
	if e != nil {
		t.Fatal(e)
	}
	registration, e := s.InviteRegistration()
	if e != nil {
		t.Fatal(e)
	}
	_, regToken, _ := strings.Cut(registration.Link, "#register-")
	// Expire an independent grant without sleeping or changing system time.
	expired, e := s.InviteRegistration()
	if e != nil {
		t.Fatal(e)
	}
	_, expiredToken, _ := strings.Cut(expired.Link, "#register-")
	s.accounts.invitations.Lock()
	s.accounts.pending[digest(expiredToken)] = time.Now().Unix() - 1
	s.accounts.invitations.Unlock()
	if _, e = Register(ctx, expired.Link, "过期邀请", ID(), ""); !errors.Is(e, ErrAccountDenied) {
		t.Fatal("accepted expired registration")
	}
	_, pairToken, _ := strings.Cut(invite.Link, "#")
	snap, e := s.Backup()
	if e != nil {
		t.Fatal(e)
	}
	// The complete backup retains verifiers, never the plaintext password or grants.
	checkSnapshotPrivacy(t, snap, pw, pw2, d.Token, valid.Token, other.Token, pairToken, regToken, digest(regToken))
	standalone, e := s.BackupUser(owner)
	if e != nil {
		t.Fatal(e)
	}
	var salt string
	var verifier []byte
	if e = s.db.QueryRow("SELECT salt,verifier FROM accounts WHERE owner=?", owner).Scan(&salt, &verifier); e != nil {
		t.Fatal(e)
	}
	checkSnapshotPrivacy(t, standalone, pw, pw2, d.Token, digest(d.Token), pairToken, digest(pairToken), regToken, salt, string(verifier), other.Library, "测试乙")
	if e = d.Logout(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = Pair(ctx, invite.Link); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("issuer logout did not revoke outstanding invitation")
	}
	if e = s.SetUserDisabled(owner2, true); e != nil {
		t.Fatal(e)
	}
	s.Close()

	if _, e = RestoreServerBackup(dir, snap, true); e != nil {
		t.Fatal(e)
	}
	r := backupAccountServer(t, dir)
	checkBackupAccess(t, r, d, false)
	checkBackupAccess(t, r, valid, true)
	checkBackupAccess(t, r, other, false)
	if _, e = Login(ctx, r.Base, "测试乙", pw2, ""); !errors.Is(e, ErrAccountDenied) {
		t.Fatal("disabled account restored")
	}
	for _, token := range []string{pairToken, invite.Code} {
		if _, e = Pair(ctx, r.Base+"#"+token); !errors.Is(e, ErrUnauthorized) {
			t.Fatal("restored device invitation")
		}
	}
	for _, grant := range []string{regToken, expiredToken} {
		if _, e = Register(ctx, r.Base+"#register-"+grant, "测试丙", ID(), ""); !errors.Is(e, ErrAccountDenied) {
			t.Fatal("registration issued before rollback succeeded")
		}
	}
	if _, e = Login(ctx, r.Base, "测试甲", pw, ""); e != nil {
		t.Fatal("unmodified account login failed", e)
	}

	dst := t.TempDir()
	if _, e = RestoreServerBackup(dst, standalone, true); e != nil {
		t.Fatal(e)
	}
	fresh := backupAccountServer(t, dst)
	if fresh.Library != d.Library {
		t.Fatal("personal library identity lost")
	}
	checkBackupAccess(t, fresh, valid, false)
	if _, e = Login(ctx, fresh.Base, "测试甲", pw, ""); !errors.Is(e, ErrAccountDenied) {
		t.Fatal("personal data export transferred login authority")
	}
}

func TestAccountBackupLegacyRollback(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, e := openServerDB(filepath.Join(dir, "server.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	lib, token, expired, unspent := ID(), ID(), ID(), ID()
	if _, e = db.Exec(legacySchema, lib); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO devices VALUES(?)", digest(token)); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO invite VALUES(?,?),(?,?)", digest(expired), time.Now().Unix()-60, digest(unspent), time.Now().Unix()+300); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	s := backupAccountServer(t, dir)
	d := Device{Token: token, Library: lib}
	checkBackupAccess(t, s, d, true)
	if _, e = Pair(t.Context(), s.Base+"#"+expired); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("expired legacy invitation migrated as active")
	}
	if e = s.Revoke(digest(token)); e != nil {
		t.Fatal(e)
	}
	s.Close()
	files, e := filepath.Glob(filepath.Join(dir, "pre-users-*.sqlite"))
	if e != nil || len(files) != 1 {
		t.Fatal("missing migration backup")
	}
	if _, e = RestoreServerBackup(dir, files[0], true); e != nil {
		t.Fatal(e)
	}
	r := backupAccountServer(t, dir)
	if r.Library != lib {
		t.Fatal("legacy identity changed")
	}
	checkBackupAccess(t, r, d, false)
	for _, invite := range []string{expired, unspent} {
		if _, e = Pair(t.Context(), r.Base+"#"+invite); !errors.Is(e, ErrUnauthorized) {
			t.Fatal("legacy rollback restored invitation")
		}
	}
}

func TestAccountBackupNeverRestoresObsoletePasswords(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := backupAccountServer(t, dir)
	if err := s.SetServerDefaults(ServerDefaults{DefaultDeviceLimit: 0, DefaultApprovalMode: ApprovalSelf, DefaultAllowSelfRemove: true, DefaultAllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	old, removed, current := ID(), ID(), ID()
	_, a := backupAccount(t, s, "更新密码", old)
	_, b := backupAccount(t, s, "删除凭据", removed)
	snap, e := s.Backup()
	if e != nil {
		t.Fatal(e)
	}
	// Synthetic post-backup administrator changes, independent of reset UI.
	salt := ID()
	verifier, e := passwordVerifier(current, salt)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE accounts SET salt=?,verifier=? WHERE owner=?", salt, verifier, a); e != nil {
		t.Fatal(e)
	}
	res, e := s.db.Exec("DELETE FROM accounts WHERE owner=?", b)
	if e != nil {
		t.Fatal(e)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatal("fixture failed to remove credentials")
	}
	s.Close()
	if _, e = RestoreServerBackup(dir, snap, true); e != nil {
		t.Fatal(e)
	}
	restored := backupAccountServer(t, dir)
	for name, pw := range map[string]string{"更新密码": old, "删除凭据": removed} {
		if _, e = Login(t.Context(), restored.Base, name, pw, ""); !errors.Is(e, ErrAccountDenied) {
			t.Error("obsolete credentials revived for", name)
		}
	}
	if _, e = Login(t.Context(), restored.Base, "更新密码", current, ""); e != nil {
		t.Error("latest credential was lost", e)
	}
}
