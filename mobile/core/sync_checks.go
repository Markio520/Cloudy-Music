package core

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

const maxNewIDs = 50000

func handleNewIDs(raw []byte) (any, error) {
	var req struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(raw, &req); err != nil || req.Count < 0 || req.Count > maxNewIDs {
		return nil, errors.New("生成编号的数量无效")
	}
	ids := make([]string, req.Count)
	for i := range ids {
		ids[i] = privatecloud.ID()
	}
	return map[string]any{"ids": ids}, nil
}

// checkedChange is a change ready to send, or why it never can be.
type checkedChange struct {
	Change privatecloud.Change `json:"change"`
	Reason string              `json:"reason,omitempty"`
}

func handleCheckChanges(raw []byte) (any, error) {
	var req struct {
		Changes []privatecloud.Change `json:"changes"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("变更数据格式错误")
	}
	out := make([]checkedChange, len(req.Changes))
	for i, c := range req.Changes {
		out[i].Change = privatecloud.CleanChange(c)
		if err := privatecloud.ValidateChange(out[i].Change); err != nil {
			out[i].Reason = err.Error()
		}
	}
	return map[string]any{"results": out}, nil
}

// handleCloudExchangeOrder sends what fits in one request of the given orders.
// The reply's used counts those it went through, sent or blocked; the caller
// comes back with the rest.
func handleCloudExchangeOrder(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device  deviceDTO                  `json:"device"`
		After   int64                      `json:"after"`
		Updates []privatecloud.OrderUpdate `json:"updates"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("排序同步参数解析失败")
	}
	updates, blocked, used := syncclient.NextOrderBatch(req.Updates)
	batch, supported, err := req.Device.toDevice().ExchangeOrder(ctx, privatecloud.OrderBatch{
		After:   req.After,
		Updates: updates,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"supported": supported,
		"after":     batch.After,
		"records":   batch.Records,
		"used":      used,
		"blocked":   blocked,
	}, nil
}
