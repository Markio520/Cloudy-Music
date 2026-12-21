package serverui

import (
	"fmt"
	"strings"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func (w *window) pendingApprovals() []cloud.ApprovalRequest {
	var out []cloud.ApprovalRequest
	for _, req := range w.approvals {
		if req.Status == "" || req.Status == cloud.ApprovalStatusPending {
			out = append(out, req)
		}
	}
	return out
}

func (w *window) pendingApprovalCount() int {
	return len(w.pendingApprovals())
}

func approvalTitle(req cloud.ApprovalRequest) string {
	who := strings.TrimSpace(req.Nickname)
	if who == "" {
		who = strings.TrimSpace(req.UserName)
	}
	if who == "" {
		who = "家庭成员"
	}
	if req.Kind == cloud.ApprovalKindQuotaIncrease {
		cur := "不限"
		if req.DeviceLimit > 0 {
			cur = fmt.Sprintf("%d 台", req.DeviceLimit)
		}
		next := "不限"
		if req.RequestedLimit > 0 {
			next = fmt.Sprintf("%d 台", req.RequestedLimit)
		}
		return fmt.Sprintf("%s · 申请提高设备上限 · %s → %s", who, cur, next)
	}
	dev := strings.TrimSpace(req.DeviceName)
	if dev == "" {
		dev = "未命名设备"
	}
	if plat := strings.TrimSpace(req.Platform); plat != "" {
		return fmt.Sprintf("%s · 申请添加设备 · %s (%s)", who, dev, plat)
	}
	return fmt.Sprintf("%s · 申请添加设备 · %s", who, dev)
}

func approvalSubtitle(req cloud.ApprovalRequest) string {
	limitText := "不限"
	if req.DeviceLimit > 0 {
		limitText = fmt.Sprintf("%d 台", req.DeviceLimit)
	}
	parts := []string{fmt.Sprintf("当前已授权 %d / %s", req.CurrentDevices, limitText)}
	if reason := strings.TrimSpace(req.Reason); reason != "" {
		parts = append(parts, reason)
	}
	if req.CreatedAt > 0 {
		parts = append(parts, formatApprovalTime(req.CreatedAt))
	}
	return strings.Join(parts, " · ")
}

func formatApprovalTime(unixSec int64) string {
	ts := time.Unix(unixSec, 0).Local()
	now := time.Now().Local()
	if ts.Year() == now.Year() && ts.YearDay() == now.YearDay() {
		return "今天 " + ts.Format("15:04")
	}
	return ts.Format("01-02 15:04")
}

func approvalSubject(req cloud.ApprovalRequest) string {
	who := strings.TrimSpace(req.Nickname)
	if who == "" {
		who = strings.TrimSpace(req.UserName)
	}
	if who == "" {
		who = "家庭成员"
	}
	if req.Kind == cloud.ApprovalKindQuotaIncrease {
		return who + " 的设备上限申请"
	}
	dev := strings.TrimSpace(req.DeviceName)
	if dev == "" {
		return who + " 的新设备申请"
	}
	return fmt.Sprintf("%s 的设备「%s」", who, dev)
}

func (w *window) resolveApprovalTask(id string, approve bool) task {
	subject := ""
	for _, req := range w.approvals {
		if req.ID == id {
			subject = approvalSubject(req)
			break
		}
	}
	return func() (func(), error) {
		if err := managed(cloud.LocalResolveApproval(w.dir, id, approve)); err != nil {
			return nil, err
		}
		verb := "已拒绝"
		if approve {
			verb = "已允许"
		}
		msg := verb + "该审批请求"
		if subject != "" {
			msg = verb + " " + subject
		}
		return func() { w.setNotice(msg) }, nil
	}
}

func (w *window) approvalsView(k *kit) {
	if !w.online {
		k.group("", func() {
			k.detailRow("服务未运行", "启动服务后，可在这里处理成员的新设备授权与设备上限申请。", nil)
		})
		return
	}
	pending := w.pendingApprovals()
	k.group(fmt.Sprintf("待处理 · %d 项", len(pending)), func() {
		if len(pending) == 0 {
			k.detailRow("暂无待处理审批请求", "成员申请添加新设备或提高设备上限时，将自动显示在这里。", nil)
			return
		}
		for _, req := range pending {
			req := req
			k.detailRow(approvalTitle(req), approvalSubtitle(req), func() {
				ui.Row(k.ctx()).Gap(10).AlignItems(ui.Center).Children(func() {
					if k.action("reject-"+req.ID, "拒绝", nil, w.busy, true).Clicked() {
						w.perform(w.resolveApprovalTask(req.ID, false))
					}
					if k.positiveAction("approve-"+req.ID, "允许", nil, w.busy).Clicked() {
						w.perform(w.resolveApprovalTask(req.ID, true))
					}
				})
			})
		}
	})
	k.foot("审批通过后，新设备或新上限立即生效；过期或被拒绝的请求不会占用设备名额。")
}
