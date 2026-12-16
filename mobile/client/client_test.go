//go:build !android

package client

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// 收藏增删应按顺序应用，失效的配对和撤销授权不应覆盖上次成功的结果。
func TestPair(t *testing.T) {
	s, err := privatecloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	code, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	var l Library
	if _, err = l.Refresh(ctx, code); err != nil {
		t.Fatal(err)
	}
	if _, err = l.Refresh(ctx, code); err == nil {
		t.Fatal("邀请码重复生效")
	}
	devices, err := s.Devices()
	if err != nil || len(devices) != 1 {
		t.Fatal(err)
	}
	code, err = s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	writer, err := privatecloud.Pair(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	for i, kind := range []string{"add", "remove"} {
		op := privatecloud.Change{ID: privatecloud.ID(), Kind: kind, List: "likes", Song: privatecloud.Song{Key: "k", Source: "test"}}
		if _, err = writer.Exchange(ctx, privatecloud.Batch{Changes: []privatecloud.Change{op}}); err != nil {
			t.Fatal(err)
		}
		if _, err = l.Refresh(ctx, ""); err != nil || len(l.likes) != 1-i || l.cursor != int64(i+1) {
			t.Fatal(err, l.cursor, len(l.likes))
		}
	}
	for page := 0; page < 2; page++ {
		batch := privatecloud.Batch{}
		for i := 0; i < 60; i++ {
			batch.Changes = append(batch.Changes, privatecloud.Change{ID: privatecloud.ID(), Kind: "add", List: "likes", Song: privatecloud.Song{Key: privatecloud.ID(), Source: "test"}})
		}
		if _, err = writer.Exchange(ctx, batch); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = l.Refresh(ctx, ""); err != nil || len(l.likes) != 120 || l.cursor != 122 {
		t.Fatal(err, l.cursor, len(l.likes))
	}
	if err = s.Revoke(devices[0]); err != nil {
		t.Fatal(err)
	}
	if _, err = l.Refresh(ctx, ""); err == nil || l.cursor != 122 {
		t.Fatal("撤销后仍可刷新")
	}
}

// 音源预览必须通过真实验签，并拒绝被改写的包。
func TestPreview(t *testing.T) {
	var raw []byte
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.Write(raw[:len(raw)-1])
			return
		}
		w.Write(raw)
	}))
	defer s.Close()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := sourcepack.Manifest{Format: 1, ID: "local-test", Version: "1.0.0", MinClient: "1.0.0", Origin: s.URL, Permissions: []string{"network"}, Source: customsource.SourceConfig{Type: "http", Endpoint: s.URL + "/resolve", Name: "测试"}}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = sourcepack.Sign(data, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Preview(t.Context(), s.URL+"/ok")
	if err != nil || !strings.Contains(got, m.ID) || !strings.Contains(got, m.Origin) {
		t.Fatal(err, got)
	}
	if _, err = Preview(t.Context(), s.URL+"/bad"); err == nil {
		t.Fatal("接受损坏包")
	}
}

// 首句之前应留空，时间恰好落在下一句开头时切换。
func TestLine(t *testing.T) {
	const lrc = "[00:01.00]甲\n[00:02.00]乙"
	if CurrentLine(lrc, 0) != "" || CurrentLine(lrc, 2*time.Second) != "乙" {
		t.Fatal("歌词位置不正确")
	}
}
