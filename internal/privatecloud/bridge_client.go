package privatecloud

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/netproxy"
)

// bridgeDownloadClient has a longer timeout than the sync client: a component
// executable is several megabytes even on a slow uplink.
var bridgeDownloadClient = &http.Client{
	Transport: &http.Transport{Proxy: netproxy.Proxy, TLSHandshakeTimeout: 8 * time.Second},
	Timeout:   2 * time.Minute, // as long as the server goes on sending
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// BridgeManifests returns the raw signed bridge component manifests the
// server currently offers. They are unverified here; the caller must check
// each one with bridgecomponent.VerifyTrusted against its pinned key.
// An older server without /v1/bridge yields ErrUnsupported.
func (d Device) BridgeManifests(ctx context.Context) ([][]byte, error) {
	var reply struct{ Items []string }
	status, err := d.postStatus(ctx, "bridge", struct{}{}, &reply)
	if status == 404 {
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, err
	}
	if len(reply.Items) > 64 {
		return nil, errors.New("组件清单数量异常")
	}
	out := make([][]byte, 0, len(reply.Items))
	for _, item := range reply.Items {
		raw, decErr := base64.StdEncoding.DecodeString(item)
		if decErr != nil || len(raw) == 0 || len(raw) > bridgecomponent.MaxManifest {
			return nil, errors.New("组件清单无效")
		}
		out = append(out, raw)
	}
	return out, nil
}

// BridgeBinary downloads the executable identified by its SHA-256 digest.
// The server streams it as a JSON base64 string; this client reads at most
// bridgecomponent.MaxBinary bytes after decoding.
func (d Device) BridgeBinary(ctx context.Context, sha string) ([]byte, error) {
	if len(sha) != 64 || strings.Trim(sha, "0123456789abcdef") != "" {
		return nil, errors.New("组件摘要无效")
	}
	if !validBase(d.Base) || !validID(d.Token) {
		return nil, errors.New("无效的配对信息")
	}
	data, err := json.Marshal(map[string]string{"SHA256": sha})
	if err != nil {
		return nil, err
	}
	var out []byte
	err = retryBusy(ctx, func() (err error) {
		out, err = d.bridgeBinary(ctx, data)
		return err
	})
	return out, err
}

func (d Device) bridgeBinary(ctx context.Context, query []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", d.Base+"/v1/bridge", bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+d.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := bridgeDownloadClient.Do(req)
	if err != nil {
		return nil, errors.New("无法连接私人云")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		switch res.StatusCode {
		case 400:
			return nil, errors.New("组件请求无效")
		case 401, 403:
			return nil, fmt.Errorf("%w: 请重新配对或检查设备授权", ErrUnauthorized)
		case 404:
			return nil, errors.New("服务器没有提供该组件版本")
		default:
			if workersBusy(res) {
				return nil, ErrWorkersBusy
			}
			return nil, fmt.Errorf("私人云服务返回状态 %d", res.StatusCode)
		}
	}
	limit := int64(bridgecomponent.MaxBinary)*4/3 + 4096
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("组件文件过大或下载中断")
	}
	var out []byte
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, errors.New("组件响应无效")
	}
	if len(out) > bridgecomponent.MaxBinary {
		return nil, errors.New("组件文件过大")
	}
	return out, nil
}
