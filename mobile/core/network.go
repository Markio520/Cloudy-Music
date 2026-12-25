package core

import (
	"encoding/json"
	"errors"

	"github.com/Markio520/Cloudy-Music/internal/netproxy"
)

// handleSetProxy takes the HTTP proxy of the network the phone is on now.
func handleSetProxy(raw []byte) (any, error) {
	var req struct {
		Proxy  string   `json:"proxy"`
		Bypass []string `json:"bypass"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("代理参数解析失败")
	}
	return struct{}{}, netproxy.Set(req.Proxy, req.Bypass)
}
