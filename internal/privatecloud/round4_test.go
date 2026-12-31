//go:build !android

package privatecloud

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// R4-SRV-01: a service manager starts a failing upgrade again and again; the
// copies made before it must not pile up.
func TestFailedUpgradesKeepOneCopy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(legacySchema, ID()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE users(x)"); err != nil {
		t.Fatal(err)
	}
	copies := func() []string {
		list, err := filepath.Glob(filepath.Join(dir, "*pre-users-*"))
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	for range 3 {
		if s, err := Start(dir, "127.0.0.1:0", ""); err == nil {
			s.Close()
			t.Fatal("upgrade did not fail")
		}
	}
	if left := copies(); len(left) != 1 {
		t.Error("left behind", left)
	}
	// Written halfway when the process was killed.
	if err = os.WriteFile(filepath.Join(dir, ".pre-users-0011aabb.sqlite.tmp"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DROP TABLE users"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	left := copies()
	if len(left) != 2 {
		t.Fatal(left)
	}
	for _, path := range left {
		if info, err := VerifyBackup(path); err != nil || info.SchemaVersion != 0 {
			t.Fatal(info, err)
		}
	}
}

// R4-SRV-02: a member who is missing from an old backup is still ahead of the
// newer backup that is restored next.
func TestRestoreRemembersMembersMissingFromBackup(t *testing.T) {
	t.Parallel()
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	older := l.backup()
	member, info := addMember(t, l.s, "member", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	play := func(d Device, after int64) int64 {
		out, _, err := d.ExchangeExtras(t.Context(), ExtrasBatch{After: after, Items: []ExtraItem{{Kind: "queue", Payload: []byte(`{"songs":[],"index":0}`)}}})
		if err != nil {
			t.Fatal(err)
		}
		return out.After
	}
	push(t, member, 0, create("一"), create("二"))
	seen := play(member, 0)
	newer := l.backup()
	seen = play(member, seen)
	push(t, member, 2, create("三"), create("四"))
	if l.restore(older).StaleDevices {
		t.Error("warned about a member who was removed")
	}
	l.restore(older) // still missing
	l.restore(newer)
	if err := l.s.SetUserDisabled(info.UserID, false); err != nil {
		t.Fatal(err)
	}
	inv, err := l.s.InviteUser(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Pair(t.Context(), inv.Link)
	if err != nil {
		t.Fatal(err)
	}
	if w := l.s.guard.Windows[info.UserID]; w != (restoreWindow{2, 4}) && w != (restoreWindow{0, 4}) {
		t.Error("window", w)
	}
	if out, _, err := again.ExchangeExtras(t.Context(), ExtrasBatch{After: seen}); err != nil || len(out.Items) != 1 {
		t.Error("restored playback state not sent again", out, err)
	}
	other, err := l.s.InviteUser(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := Pair(t.Context(), other.Link)
	if err != nil {
		t.Fatal(err)
	}
	at := push(t, fresh, 0)
	push(t, fresh, at, create("新三"), create("新四"), create("新五"))
	l.refused(again, 4)
}

// R4-SRV-03: with the queue full, the answer must not tell which names exist.
func TestFullLoginQueueHidesNames(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	addMember(t, s, "victim", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	flood(t, s)
	slot := s.accounts.loginSem
	slot.slot <- struct{}{}
	defer slot.release()
	slot.waiting.Add(accountSlotQueue)
	defer slot.waiting.Add(-accountSlotQueue)
	for _, name := range []string{"victim", "nobody"} {
		if _, err := Login(t.Context(), s.Base, name, "wrong-pass", ""); !errors.Is(err, ErrServerBusy) {
			t.Error(name, err)
		}
	}
}

// R4-SRV-04: limits and activity recorded while the clock was ahead end once it
// is corrected.
func TestClockSetBack(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	d, info := addMember(t, s, "victim", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	ahead := time.Now().Unix() + 30*86400
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, bucket := range []string{"all", digest("victim"), digest("nobody"), digest("reset-global"), digest("change:" + info.UserID)} {
		mustExec("INSERT INTO login_limits VALUES(?,?,40)", bucket, ahead)
	}
	if _, err := Login(t.Context(), s.Base, "nobody", "wrong-pass", ""); !errors.Is(err, ErrAccountDenied) {
		t.Error("unknown name", err)
	}
	mustExec("INSERT OR REPLACE INTO login_limits VALUES(?,?,40)", digest("change:"+info.UserID), ahead)
	if err := d.ChangePassword(t.Context(), "wrong-pass", "right-pass"); !errors.Is(err, ErrAccountDenied) {
		t.Error("change", err)
	}
	mustExec("INSERT OR REPLACE INTO login_limits VALUES(?,?,40)", digest("reset-global"), ahead)
	if err := ResetPasswordWithCode(t.Context(), s.Base, "", "RST-abcdef", "another-pass"); !errors.Is(err, ErrResetInvalid) {
		t.Error("reset", err)
	}
	mustExec("INSERT OR REPLACE INTO login_limits VALUES(?,?,40)", digest("victim"), ahead)
	if _, err := Login(t.Context(), s.Base, "victim", "right-pass", ""); err != nil {
		t.Error("member", err)
	}
	mustExec("UPDATE attempts SET until_at=?,failures=5", ahead)
	var locked *PairLockedError
	if _, err := s.redeem("000000", "", ""); errors.As(err, &locked) {
		t.Error("pairing code", err)
	}

	pairAdmin(t, s) // never comes back
	mustExec("UPDATE device_meta SET last_seen_at=?", ahead)
	s.accounts.seenMu.Lock()
	s.accounts.lastSeen = map[string]int64{digest(d.Token): ahead}
	s.accounts.seenMu.Unlock()
	push(t, d, 0)
	var seen int64
	if err := s.db.QueryRow("SELECT MAX(last_seen_at) FROM device_meta").Scan(&seen); err != nil || seen > time.Now().Unix() {
		t.Error("last visits not corrected", seen, err)
	}
}

// R4-SRV-05: a full disk is named in the web console and in the log.
func TestFullDiskIsNamed(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{EnableLogs: true})
	a := &adminServer{srv: s}
	if got := a.publicError(&os.PathError{Op: "write", Path: "/x", Err: syscall.ENOSPC}); !strings.Contains(got, "磁盘空间不足") {
		t.Error(got)
	}
	_, info := addMember(t, s, "victim", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	if err := s.SetUserPolicy(info.UserID, UserPolicy{ApprovalMode: ApprovalSelf, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("PRAGMA max_page_count=1"); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateUser("新成员" + strings.Repeat("a", 40))
	for i := 0; err == nil && i < 500; i++ {
		_, err = s.CreateUser(ID()[:40])
	}
	if got := a.publicError(err); !strings.Contains(got, "磁盘空间不足") {
		t.Error(got)
	}
	if _, err = s.db.Exec("DROP TABLE device_names"); err != nil {
		t.Fatal(err)
	}
	if _, err = Login(t.Context(), s.Base, "victim", "right-pass", "电脑"); err == nil {
		t.Fatal("signed in")
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, "logs", "cloudyd.log"))
	if err != nil || !strings.Contains(string(raw), "request failed path=/v1/login") {
		t.Error("nothing logged", err)
	}
}

// R4-SRV-06: the log continues once its file can be opened again.
func TestLogContinuesAfterFailedRotation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l, err := newRotatingLogger(dir, 64, 1, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.Printf("%s", strings.Repeat("a", 60))
	// Point rotation target into a not-yet-created subdirectory so rotateLocked
	// closes the active file and fails to reopen across both Unix and Windows
	// (Windows refuses to rename a directory while a file inside it is open).
	nextDir := filepath.Join(dir, "logs-next")
	target := filepath.Join(nextDir, "cloudyd.log")
	l.mu.Lock()
	l.path = target
	l.mu.Unlock()
	l.Printf("lost")
	if err = os.MkdirAll(nextDir, 0700); err != nil {
		t.Fatal(err)
	}
	l.Printf("back again")
	raw, err := os.ReadFile(target)
	if err != nil || !strings.Contains(string(raw), "back again") {
		t.Fatal(string(raw), err)
	}
	l.Close()
	l.Printf("after close")
	if raw, _ = os.ReadFile(target); strings.Contains(string(raw), "after close") {
		t.Fatal("written after close")
	}
}

// R4-SRV-07: timers stand still while a machine sleeps.
func TestElapsedCountsSleep(t *testing.T) {
	t.Parallel()
	start := time.Now()
	awake := start.Add(time.Hour)
	if got := elapsed(start, awake); got != time.Hour {
		t.Error("awake", got)
	}
	if got := elapsed(start, start.Round(0).Add(8*time.Hour)); got != 8*time.Hour {
		t.Error("asleep", got)
	}
}

// R4-SRV-08.
func TestStaleTempsAreRemoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "packages"), 0700); err != nil {
		t.Fatal(err)
	}
	stale := []string{".admin-123", "control.json.77.tmp", "packages/.upload-123"}
	keep := []string{"admin-auth.json", "admin-logins.json", "packages/a.cloudysource"}
	for _, name := range append(append([]string{}, stale...), keep...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	startPlain(t, Options{Dir: dir})
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Error("left behind", name)
		}
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error("removed", name)
		}
	}
}
