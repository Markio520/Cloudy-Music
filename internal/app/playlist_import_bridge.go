package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// bridgeImportUnavailableMsg 是桥接组件不可用时的提示（按任务书原话）。
const bridgeImportUnavailableMsg = "未检测到本机音源桥接组件，可使用 CSV/M3U8 文件导入"

// playlistImportBridgeHTTP 走 bridgeHTTP 的 Transport（不代理、不跟重定向），
// 但给读取网络超时多留一点时间。
var playlistImportBridgeHTTP = &http.Client{
	Transport:     bridgeHTTP.Transport,
	Timeout:       20 * time.Second,
	CheckRedirect: bridgeHTTP.CheckRedirect,
}

type bridgePlaylistLink struct {
	Platform string `json:"platform"`
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	URL      string `json:"url"`
	Short    bool   `json:"short"`
}

type bridgePlaylistDetect struct {
	Links      []bridgePlaylistLink `json:"links"`
	Recognized bool                 `json:"recognized"`
	Platform   string               `json:"platform"`
	PlaylistID string               `json:"playlistId"`
	URL        string               `json:"url"`
}

type bridgePlaylistEntry struct {
	Pos        int      `json:"pos"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists"`
	Album      string   `json:"album"`
	DurationMS int64    `json:"durationMs"`
	SourceKey  string   `json:"sourceKey"`
	Key        string   `json:"key"`
}

type bridgePlaylistRead struct {
	Status     string                `json:"status"`
	Platform   string                `json:"platform"`
	Title      string                `json:"title"`
	Name       string                `json:"name"`
	Total      int                   `json:"total"`
	Fetched    int                   `json:"fetched"`
	HasMore    bool                  `json:"hasMore"`
	NextCursor string                `json:"nextCursor"`
	Limit      string                `json:"limit"`
	LimitCount int                   `json:"limitCount"`
	Note       string                `json:"note"`
	Entries    []bridgePlaylistEntry `json:"entries"`
}

func (a *app) playlistImportBridgeAddr() (string, error) {
	addr := a.bridgeTargetAddr()
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		return "", errors.New(bridgeImportUnavailableMsg)
	}
	return addr, nil
}

// playlistImportBridgePostAddr 用主线程先取好的桥接地址发请求；可在后台
// goroutine 里调用（不读 app 的可变配置）。
func playlistImportBridgePostAddr(ctx context.Context, addr, endpoint string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := playlistImportBridgeHTTP.Do(req)
	if err != nil {
		return errors.New(bridgeImportUnavailableMsg)
	}
	defer res.Body.Close()
	const maxBridgeImportBody = 1 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBridgeImportBody+1))
	if err != nil {
		return errors.New("读取桥接响应失败，请重试或改用 CSV/M3U8 文件导入")
	}
	if len(data) > maxBridgeImportBody {
		return errors.New("桥接响应内容过大，请改用 CSV/M3U8 文件导入")
	}
	if res.StatusCode != http.StatusOK {
		switch res.StatusCode {
		case http.StatusNotFound:
			return errors.New("当前桥接版本不支持歌单链接读取，请更新桥接组件或改用 CSV/M3U8 文件导入")
		case http.StatusTooManyRequests:
			return errors.New("来源请求过于频繁，请稍后重试或改用 CSV/M3U8 文件导入")
		case http.StatusBadRequest:
			return errors.New("无法识别该歌单链接，请核对链接或改用 CSV/M3U8 文件导入")
		default:
			return fmt.Errorf("桥接服务暂时无法读取歌单（状态 %d），请检查桥接组件后重试或改用 CSV/M3U8 文件导入", res.StatusCode)
		}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("桥接响应格式异常，请更新桥接组件或改用 CSV/M3U8 文件导入")
	}
	return nil
}

func (a *app) playlistImportBridgePost(ctx context.Context, endpoint string, in, out any) error {
	addr, err := a.playlistImportBridgeAddr()
	if err != nil {
		return err
	}
	return playlistImportBridgePostAddr(ctx, addr, endpoint, in, out)
}

// playlistImportBridgeDetect 让本机桥接识别文本里的歌单链接（只识别）。
func playlistImportBridgeDetectAddr(ctx context.Context, addr, text string) (bridgePlaylistDetect, error) {
	var out bridgePlaylistDetect
	err := playlistImportBridgePostAddr(ctx, addr, "/playlist/detect", map[string]string{"text": text}, &out)
	return out, err
}

func (a *app) playlistImportBridgeDetect(ctx context.Context, text string) (bridgePlaylistDetect, error) {
	addr, err := a.playlistImportBridgeAddr()
	if err != nil {
		return bridgePlaylistDetect{}, err
	}
	return playlistImportBridgeDetectAddr(ctx, addr, text)
}

func bridgePlaylistStatusError(status, note string) error {
	msg := ""
	switch status {
	case "needs_auth":
		msg = "该链接需要平台授权后才能读取（needs_auth）。可用 CSV/M3U8 文件导入。"
	case "private":
		msg = "该歌单是私密的，无法读取。"
	case "expired":
		msg = "该链接已失效。"
	case "rate_limited":
		msg = "来源正在限流，请稍后再试。"
	case "not_found":
		msg = "找不到该歌单。"
	case "unsupported":
		msg = "该链接不支持直接读取，请用 CSV/M3U8 文件导入。"
	default:
		msg = "读取歌单失败（" + status + "）。"
	}
	if note != "" {
		msg += " " + note
	}
	return errors.New(msg)
}

// playlistImportBridgeRead 通过本机桥接读取一个链接：分页直到 hasMore 为 false，
// 把 entries 变成 playlistimport 的 Entry。绝不请求别的地址。
func playlistImportBridgeReadAddr(ctx context.Context, addr string, link playlistimport.Link) (playlistimport.Preview, error) {
	p := playlistimport.Preview{Format: playlistimport.FormatLinks, Platform: link.Platform}
	cursor := ""
	for page := 0; page < 20; page++ {
		var r bridgePlaylistRead
		req := map[string]any{"url": link.URL, "cursor": cursor, "platform": link.Platform, "playlistId": link.ID}
		if err := playlistImportBridgePostAddr(ctx, addr, "/playlist/read", req, &r); err != nil {
			return p, err
		}
		switch r.Status {
		case "ok", "partial":
		default:
			return p, bridgePlaylistStatusError(r.Status, r.Note)
		}
		if r.Name != "" {
			p.Name = r.Name
		} else if r.Title != "" {
			p.Name = r.Title
		}
		if r.Platform != "" {
			p.Platform = r.Platform
		}
		if r.Total > p.Total {
			p.Total = r.Total
		}
		for _, e := range r.Entries {
			key := e.SourceKey
			if key == "" {
				key = e.Key
			}
			p.Entries = append(p.Entries, playlistimport.Entry{
				Pos: len(p.Entries) + 1, Title: e.Title, Artists: e.Artists,
				Album: e.Album, DurationMS: e.DurationMS, SourceID: r.Platform, SourceKey: key,
			})
		}
		if r.Status == "partial" || r.HasMore && r.Total > 0 && r.Fetched < r.Total {
			p.Partial = true
			p.LimitNote = r.Limit
			if p.LimitNote == "" && r.LimitCount > 0 {
				p.LimitNote = fmt.Sprintf("本次仅取到 %d 首（上限 %d）", r.Fetched, r.LimitCount)
			}
			if p.LimitNote == "" && r.Note != "" {
				p.LimitNote = r.Note
			}
		}
		if !r.HasMore || r.NextCursor == "" || r.NextCursor == cursor {
			break
		}
		cursor = r.NextCursor
	}
	if p.Total == 0 {
		p.Total = len(p.Entries)
	}
	if p.Name == "" {
		p.Name = "导入的歌单"
	}
	return p, nil
}

func (a *app) playlistImportBridgeRead(ctx context.Context, link playlistimport.Link) (playlistimport.Preview, error) {
	addr, err := a.playlistImportBridgeAddr()
	if err != nil {
		return playlistimport.Preview{}, err
	}
	return playlistImportBridgeReadAddr(ctx, addr, link)
}
