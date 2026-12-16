// Package privatecloud exchanges only library operations. Media, credentials
// for audio providers and device file paths are deliberately absent.
package privatecloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type Song struct {
	Source, Key, Title, Artist, Album string
	Duration                          int64
}
type Change struct {
	ID, Kind, List, Name string
	Song                 Song
}
type Batch struct {
	After   int64
	Changes []Change
}
type Device struct {
	Base, Token, Library string
}

func ID() string             { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func digest(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func validID(v string) bool  { _, err := hex.DecodeString(v); return len(v) == 48 && err == nil }
func validBase(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#\\") {
		return false
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && ip.IsLoopback()
}
func (c Change) valid() bool {
	if !validID(c.ID) || c.List != "likes" && !validID(c.List) || len(c.Name) > 1024 {
		return false
	}
	switch c.Kind {
	case "create", "rename":
		return c.List != "likes" && c.Name != "" && c.Song == (Song{})
	case "delete":
		return c.List != "likes" && c.Song == (Song{})
	case "add", "remove":
		s := c.Song
		return s.Source != "" && s.Key != "" && len(s.Key) <= 512 && len(s.Source) <= 128 && !strings.ContainsAny(s.Source+s.Key, ":?\\#") && len(s.Artist)+len(s.Title)+len(s.Album) <= 4096 && s.Duration >= 0
	}
	return false
}

var client = &http.Client{Transport: &http.Transport{TLSHandshakeTimeout: 8 * time.Second}, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (d Device) post(ctx context.Context, path string, body, out any) error {
	if !validBase(d.Base) || !validID(d.Token) {
		return errors.New("无效的配对信息")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.Base+"/v1/"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+d.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("无法连接私人云")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New("请检查授权、配对有效期和同步内容")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if err != nil || len(b) > 4<<20 {
		return errors.New("同步响应过大")
	}
	return json.Unmarshal(b, out)
}
func Pair(ctx context.Context, invite string) (Device, error) {
	base, code, _ := strings.Cut(strings.TrimSpace(invite), "#")
	d := Device{Base: base, Token: code}
	var reply struct{ Token, Library string }
	if err := d.post(ctx, "pair", nil, &reply); err != nil {
		return Device{}, err
	}
	if !validID(reply.Token) || !validID(reply.Library) {
		return Device{}, errors.New("配对响应有误")
	}
	return Device{base, reply.Token, reply.Library}, nil
}
func (d Device) Exchange(ctx context.Context, in Batch) (Batch, error) {
	var out Batch
	if err := d.post(ctx, "sync", in, &out); err != nil {
		return Batch{}, err
	}
	if out.After < in.After || int64(len(out.Changes)) != out.After-in.After {
		return Batch{}, errors.New("同步版本有误")
	}
	for _, op := range out.Changes {
		if !op.valid() {
			return Batch{}, errors.New("无效的同步变更")
		}
	}
	return out, nil
}
