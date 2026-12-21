//go:build !android

package privatecloud

import (
	"bytes"
	"os"
	"testing"
)

func TestPerUserStorage(t *testing.T) {
	dir := t.TempDir()
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("备份")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.InviteUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Pair(t.Context(), p.Link)
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := s.Invite()
	other, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	payload := func(name string) Batch {
		return Batch{Changes: []Change{{ID: ID(), List: ID(), Kind: "create", Name: name}}}
	}
	if err = s.SetUserQuota(u.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Exchange(t.Context(), payload("first")); err == nil {
		t.Fatal("quota ignored")
	}
	if _, err = other.Exchange(t.Context(), payload("must-not-appear")); err != nil {
		t.Fatal(err)
	}
	if used, _, err := s.UserStorage(u.ID); err != nil || used != 0 {
		t.Fatal("quota rollback", err)
	}
	if err = s.SetUserQuota(u.ID, 4096); err != nil {
		t.Fatal(err)
	}
	b := payload("hello")
	if _, err = d.Exchange(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	used, quota, err := s.UserStorage(u.ID)
	if err != nil || used <= 0 || quota != 4096 {
		t.Fatal(err)
	}
	if _, err = d.Exchange(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	if n, _, err := s.UserStorage(u.ID); err != nil || n != used {
		t.Fatal("duplicate billed", err)
	}
	snap, err := s.BackupUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(snap)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"must-not-appear", s.Library, digest(d.Token), digest(other.Token)} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("cross-space backup leak")
		}
	}
	dst := t.TempDir()
	if _, err = RestoreServerBackup(dst, snap, true); err != nil {
		t.Fatal(err)
	}
	r, err := Start(dst, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.Library != u.Library {
		t.Fatal("wrong library")
	}
	inv, err = r.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	out, err := dev.Exchange(t.Context(), Batch{})
	if err != nil || len(out.Changes) != 1 || out.Changes[0].Name != "hello" {
		t.Fatal("restored records", err)
	}
	if n, _, err := r.UserStorage("admin"); err != nil || n != used {
		t.Fatal("usage after restore", err)
	}
}

func TestBackupUserMissingChineseError(t *testing.T) {
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.BackupUser("missing-user-id"); err == nil || err.Error() != "用户不存在" {
		t.Fatalf("expected Chinese error 用户不存在, got %v", err)
	}
}
