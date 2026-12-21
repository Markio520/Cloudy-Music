package acceptance

import (
	"errors"
	"os"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestPackagedAccounts(t *testing.T) {
	exe := os.Getenv("CLOUDYD_EXE")
	if exe == "" {
		t.Skip("requires a packaged daemon")
	}
	dir, addr := t.TempDir(), freePort(t)
	cmd := startCloudydWait(t, exe, dir, addr)
	defer func() {
		if cmd != nil {
			stopCloudyd(cmd)
		}
	}()
	ctx := t.Context()
	invitation, ok, err := cloud.LocalInviteRegistration(dir)
	if !ok || err != nil {
		t.Fatal("invitation failed", err)
	}
	pw := cloud.ID()
	first, err := cloud.Register(ctx, invitation.Link, "隔离成员", pw, "台式机")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = cloud.Register(ctx, invitation.Link, "重放", pw, ""); !errors.Is(err, cloud.ErrAccountDenied) {
		t.Fatal("invitation replay", err)
	}
	profile, err := first.SaveProfile(ctx, cloud.Profile{Preferences: &cloud.Preferences{Appearance: "dark", Motion: "lite"}})
	if err != nil {
		t.Fatal(err)
	}
	stopCloudyd(cmd)
	cmd = nil
	cmd = startCloudydWait(t, exe, dir, addr)
	// Under default "device" approval mode, a second device login awaits confirmation from the first authorized device.
	var pend *cloud.PendingApprovalError
	_, err = cloud.LoginDetailed(ctx, "http://"+addr, "隔离成员", pw, "笔记本", "windows")
	if !errors.As(err, &pend) || pend.ApprovalMode != cloud.ApprovalDevice {
		t.Fatal("expected device approval pending after restart", err)
	}
	if err = first.ResolveDeviceApproval(ctx, pend.ApprovalID, true); err != nil {
		t.Fatal("first device approve failed", err)
	}
	poll, err := cloud.PollDeviceApproval(ctx, "http://"+addr, pend.PollToken)
	if err != nil || poll.Status != cloud.ApprovalStatusApproved || poll.Library != first.Library {
		t.Fatal("poll approved login after restart", poll, err)
	}
	second := cloud.Device{Base: "http://" + addr, Token: poll.Token, Library: poll.Library}
	p, err := second.LoadProfile(ctx)
	if err != nil || p.Version != profile.Version || p.Preferences == nil || *p.Preferences != *profile.Preferences {
		t.Fatal("profile", err)
	}
	devices, err := second.MyDevices(ctx)
	if err != nil || len(devices) != 2 || devices[0].Current || devices[0].Name != "台式机" || !devices[1].Current {
		t.Fatal("devices", err)
	}
	// Default device limit is 2: inviting a 3rd device is blocked until quota is raised.
	if _, err = first.InviteDevice(ctx); !errors.Is(err, cloud.ErrDeviceLimitReached) {
		t.Fatal("expected device limit reached at 2/2", err)
	}
	qReq, err := first.RequestQuotaIncrease(ctx, 3, "打包测试扩容")
	if err != nil {
		t.Fatal("quota request", err)
	}
	if _, err = cloud.LocalResolveApproval(dir, qReq.ID, true); err != nil {
		t.Fatal("admin approve quota", err)
	}
	short, err := first.InviteDevice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = second.RemoveDevice(ctx, devices[0].Hash); err != nil {
		t.Fatal(err)
	}
	if _, err = cloud.Pair(ctx, short.Link); !errors.Is(err, cloud.ErrUnauthorized) {
		t.Fatal("invite outlived issuer", err)
	}
	if _, err = first.LoadProfile(ctx); !errors.Is(err, cloud.ErrUnauthorized) {
		t.Fatal("revoked profile", err)
	}
	if err = second.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = second.Exchange(ctx, cloud.Batch{}); !errors.Is(err, cloud.ErrUnauthorized) {
		t.Fatal("logged-out access", err)
	}
	users, ok, err := cloud.LocalUsers(dir)
	if !ok || err != nil || len(users) != 2 || users[1].Admin {
		t.Fatal("unexpected user privileges", err)
	}
	t.Log("invitation-only registration, restart, device-approved login, quota limit+increase, private profile, two named devices, revoked pending invitation, logout verified")
}
