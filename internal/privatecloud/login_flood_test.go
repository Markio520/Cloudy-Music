//go:build !android

package privatecloud

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func flood(t *testing.T, s *Server) {
	t.Helper()
	if _, err := s.db.Exec("INSERT INTO login_limits VALUES('all',?,30) ON CONFLICT(bucket) DO UPDATE SET failures=30", time.Now().Unix()+60); err != nil {
		t.Fatal(err)
	}
}

// R3-SRV-05: strangers trying names all the time must not keep members out.
func TestMembersGetInDuringLoginFlood(t *testing.T) {
	s := startPlain(t, Options{})
	device, info := addMember(t, s, "victim", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	if err := s.SetUserPolicy(info.UserID, UserPolicy{DeviceLimit: 0, ApprovalMode: ApprovalSelf, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	flood(t, s)
	ctx, stop := context.WithCancel(t.Context())
	var strangers sync.WaitGroup
	defer strangers.Wait()
	defer stop()
	var tries atomic.Int32
	for range 12 {
		strangers.Go(func() {
			for ctx.Err() == nil {
				if _, err := Login(ctx, s.Base, "stranger-"+ID()[:12], "wrong-pass", ""); err == nil {
					t.Error("stranger let in")
				}
				tries.Add(1)
			}
		})
	}
	time.Sleep(500 * time.Millisecond)
	for i := range 3 {
		if _, err := Login(t.Context(), s.Base, "victim", "right-pass", ""); err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
		if err := device.ChangePassword(t.Context(), "right-pass", "right-pass"); err != nil {
			t.Fatalf("change %d: %v", i, err)
		}
		rst, err := s.IssuePasswordReset(info.UserID)
		if err != nil {
			t.Fatal(err)
		}
		if err := ResetPasswordWithCode(t.Context(), s.Base, "", rst.Link, "right-pass"); err != nil {
			t.Fatalf("reset %d: %v", i, err)
		}
		time.Sleep(time.Second)
	}
	if tries.Load() == 0 {
		t.Fatal("no flood")
	}
}

// The other half of R3-SRV-05: none of this makes guessing any easier.
func TestLoginFloodKeepsLimits(t *testing.T) {
	s := startPlain(t, Options{})
	_, info := addMember(t, s, "victim", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	flood(t, s)
	parallel := func(name string) (denied, busy int32, took time.Duration) {
		var d, b atomic.Int32
		var wg sync.WaitGroup
		start := time.Now()
		for range 8 {
			wg.Go(func() {
				switch _, err := Login(t.Context(), s.Base, name, "wrong-pass", ""); {
				case errors.Is(err, ErrAccountDenied):
					d.Add(1)
				case errors.Is(err, ErrAccountBusy):
					b.Add(1)
				default:
					t.Error(name, err)
				}
			})
		}
		wg.Wait()
		return d.Load(), b.Load(), time.Since(start)
	}
	// A name gets five guesses, whether it exists or not and however many
	// connections share the work, and each answer is late.
	for _, name := range []string{"victim", "nobody"} {
		denied, busy, took := parallel(name)
		if denied > 5 || denied+busy != 8 || took < accountFloodDelay {
			t.Fatal(name, denied, busy, took)
		}
		// On a slow machine some of them were only told to come back later.
		for ; denied < 5; denied++ {
			if _, err := Login(t.Context(), s.Base, name, "wrong-pass", ""); !errors.Is(err, ErrAccountDenied) {
				t.Fatal(name, denied, err)
			}
		}
	}
	for _, name := range []string{"victim", "VICTIM", "nobody"} {
		if _, err := Login(t.Context(), s.Base, name, "right-pass", ""); !errors.Is(err, ErrAccountBusy) || errors.Is(err, ErrServerBusy) {
			t.Fatal("not locked", name, err)
		}
	}
	var until int64
	if err := s.db.QueryRow("SELECT expires FROM login_limits WHERE bucket='all'").Scan(&until); err != nil || until < time.Now().Unix()+50 {
		t.Fatal("the flood ends while it goes on", until, err)
	}

	// Ten wrong reset codes in parallel still lock the code.
	rst, err := s.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	var checked atomic.Int32
	for range 3 {
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				if err := ResetPasswordWithCode(t.Context(), s.Base, "", "RST-abcdef", "another-pass"); errors.Is(err, ErrResetInvalid) {
					checked.Add(1)
				}
			})
		}
		wg.Wait()
	}
	if checked.Load() != 10 {
		t.Fatal("reset codes checked", checked.Load())
	}
	if err := ResetPasswordWithCode(t.Context(), s.Base, "", rst.Code, "another-pass"); err == nil {
		t.Fatal("code accepted while locked")
	}
}

// Unknown names wait without the slot, and cannot fill the database.
func TestUnknownNamesStayOutOfTheSlot(t *testing.T) {
	s := startPlain(t, Options{})
	flood(t, s)
	slot := s.accounts.loginSem
	slot.slot <- struct{}{}
	defer slot.release()
	start := time.Now()
	if _, err := Login(t.Context(), s.Base, "nobody", "wrong-pass", ""); !errors.Is(err, ErrAccountDenied) || time.Since(start) < accountFloodDelay || time.Since(start) > accountSlotWait {
		t.Fatal(err, time.Since(start))
	}
	if _, err := s.db.Exec("WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<1000) INSERT INTO login_limits SELECT 'x'||i,?,1 FROM n", time.Now().Unix()+300); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		if err := s.db.QueryRow("SELECT count(*) FROM login_limits").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	if _, err := Login(t.Context(), s.Base, strings.Repeat("n", 9), "wrong-pass", ""); !errors.Is(err, ErrAccountDenied) || count() != before {
		t.Fatal(err, before, count())
	}
}
