//go:build !android

package privatecloud

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPolishCloudApprovalCleanupFailure(t *testing.T) {
	b := newWebBrowser(t)
	d, info := addMember(t, b.srv, "pending", MemberInviteOptions{ApprovalMode: ApprovalDevice})
	var request *PendingApprovalError
	if _, err := Login(t.Context(), b.srv.Base, "pending", "right-pass", "临时设备"); !errors.As(err, &request) {
		t.Fatal(err)
	}
	if _, err := b.srv.db.Exec("UPDATE approval_requests SET expires_at=? WHERE id=?", time.Now().Unix()-1, request.ApprovalID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.srv.db.Exec(`CREATE TRIGGER fail_expiry BEFORE UPDATE OF status ON approval_requests
 WHEN NEW.status='expired' BEGIN SELECT RAISE(ABORT,'write interrupted'); END`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.get("/admin/approvals"), "无法读取审批请求") {
		t.Error("management page did not report failed cleanup")
	}
	wantIn(t, b.get("/admin"), "无法读取审批请求", "在线设备</span><b>—")
	wantIn(t, b.get(adminMemberPrefix+info.UserID), "无法核对设备授权")
	if _, err := d.PendingDeviceApprovals(t.Context()); err == nil {
		t.Error("expired approval offered to member")
	}
	if _, err := d.AccountInfo(t.Context()); err == nil {
		t.Error("unverified account totals")
	}
	if _, err := b.srv.Users(); err == nil {
		t.Error("unverified member totals")
	}
	if _, err := b.srv.UserDevices(info.UserID); err == nil {
		t.Error("unverified device list")
	}
	if _, err := b.srv.UserDeviceDetails(info.UserID); err == nil {
		t.Error("unverified device details")
	}
	if _, err := b.srv.db.Exec("DROP TRIGGER fail_expiry"); err != nil {
		t.Fatal(err)
	}
	wantIn(t, b.get("/admin/approvals"), "没有待处理请求")
	if got, err := d.AccountInfo(t.Context()); err != nil || got.DeviceCount != 1 {
		t.Fatalf("cleanup retry should retain one device: count=%d err=%v", got.DeviceCount, err)
	}
}
