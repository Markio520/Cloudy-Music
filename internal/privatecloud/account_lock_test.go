//go:build !android

package privatecloud

import (
	"testing"
	"time"
)

// R3-SRV-01: creating an invitation waits for the database connection. It must
// not hold the account lock meanwhile, because the transaction that owns the
// connection needs that lock to finish.
func TestInviteDoesNotBlockTransactions(t *testing.T) {
	s := startPlain(t, Options{})
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	waiting := s.db.Stats().WaitCount
	type result struct {
		p   Pairing
		err error
	}
	invited := make(chan result, 1)
	go func() {
		p, err := s.InviteMember(MemberInviteOptions{Nickname: "小雨"})
		invited <- result{p, err}
	}()
	for end := time.Now().Add(10 * time.Second); s.db.Stats().WaitCount == waiting; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			_ = tx.Rollback()
			t.Fatal("the invitation never asked for the database")
		}
	}
	cleaned := make(chan error, 1)
	go func() { cleaned <- s.cleanupExpiredApprovalsTx(tx, "", time.Now().Unix()) }()
	select {
	case err = <-cleaned:
	case <-time.After(5 * time.Second):
		_ = tx.Rollback()
		t.Fatal("deadlock: the transaction waits for the invitation and the other way round")
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	r := <-invited
	if r.err != nil || len(r.p.Code) != 6 {
		t.Fatal(r.p, r.err)
	}
	if _, err := Pair(t.Context(), s.Base+"#"+r.p.Code); err != nil {
		t.Fatal("short code", err)
	}
}

// A refused invitation must not keep its short code reserved.
func TestRefusedInviteReleasesItsCode(t *testing.T) {
	s := startPlain(t, Options{})
	for range 64 {
		if _, err := s.InviteMember(MemberInviteOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.InviteMember(MemberInviteOptions{}); err == nil {
		t.Fatal("more invitations than allowed")
	}
	if n := len(s.accounts.pendingCode); n != 64 {
		t.Fatal("codes in use", n)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InviteMember(MemberInviteOptions{}); err == nil || len(s.accounts.pendingCode) != 64 {
		t.Fatal("code kept after a database error", err, len(s.accounts.pendingCode))
	}
}
