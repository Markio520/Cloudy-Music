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
	if w.pendingApprovalCount() == 0 {
		k.group("", func() {
			k.stateRow("暂无待处理审批请求", "", nil)
		})
		return
	}
	ui.Box(k.ctx()).Height(16)
	w.approvalRows(k)
}

// approvalRequestLine is the short wording under a requester's name.
func approvalRequestLine(req cloud.ApprovalRequest) string {
	if req.Kind == cloud.ApprovalKindQuotaIncrease {
		limit := func(n int) string {
			if n > 0 {
				return fmt.Sprint(n)
			}
			return "不限"
		}
		line := "设备上限 " + limit(req.DeviceLimit) + " → " + limit(req.RequestedLimit)
		if reason := strings.TrimSpace(req.Reason); reason != "" {
			line += " · " + reason
		}
		return line
	}
	name := strings.TrimSpace(req.DeviceName)
	if name == "" {
		name = "未命名设备"
	}
	line := "添加设备「" + name + "」"
	if reason := strings.TrimSpace(req.Reason); reason != "" {
		line += " · " + reason
	}
	return line
}

func (w *window) approvalRows(k *kit) {
	c, p := k.ctx(), k.p
	k.card(func() {
		for i, req := range w.pendingApprovals() {
			who := strings.TrimSpace(req.Nickname)
			if who == "" {
				who = strings.TrimSpace(req.UserName)
			}
			if who == "" {
				who = "家庭成员"
			}
			ui.Row(c.Key("approval-"+req.ID)).Padding(10, 14).Gap(12).AlignItems(ui.Center).Draw(func(pt *ui.Painter, r ui.Rect) {
				if i > 0 {
					pt.Fill(ui.Rect{X: r.X + 14, Y: r.Y, W: r.W - 28, H: 1}, p.hairline, 0)
				}
			}).Children(func() {
				avatar(c, who, 34, w.memberTone(req.Owner))
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Tooltip(approvalTitle(req) + "\n" + approvalSubtitle(req)).Children(func() {
					ui.Text(c, who).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine()
					ui.Text(c, approvalRequestLine(req)).FontSize(12).TextColor(p.muted).LineHeight(1.4)
				})
				if k.action("reject-"+req.ID, "拒绝", nil, w.busy, true).Clicked() {
					w.perform(w.resolveApprovalTask(req.ID, false))
				}
				if k.primaryAction("approve-"+req.ID, "允许", nil, w.busy).Clicked() {
					w.perform(w.resolveApprovalTask(req.ID, true))
				}
			})
		}
	})
}
