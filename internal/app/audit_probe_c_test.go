package app

// 专项 C 独立审计（build\codex-audit-c-8ba2c98）的两个探针用例，原样移植为
// 原生测试：downloadCloudPackage 现在走 a.cloudPost，测试的 postOverride
// 直接生效，不再需要审计里的 overlay 替换 ui_private_cloud.go。
// 见 build\codex-audit-c-8ba2c98\probe.txt 与 REVIEW.md 的 P1-1 / P1-2。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestAuditBusyPoll(t *testing.T) {
	_, dev := round2Cloud(t)
	real := dev
	proxy := newSwitchProxy(t, dev.Base)
	release := make(chan struct{})
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/packages") {
			<-release
			w.WriteHeader(503)
			return
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL
	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	old, deb := autoSyncPollInterval, autoSyncDebounce
	autoSyncPollInterval, autoSyncDebounce = 80*time.Millisecond, 30*time.Millisecond
	defer func() { autoSyncPollInterval, autoSyncDebounce = old, deb }()
	h.read(func(a *app) bool {
		a.scheduleAutoSyncPoll()
		a.downloadCloudPackage("sample")

		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("busy")}})
		return true
	})
	time.Sleep(300 * time.Millisecond)
	close(release)
	h.wait("download completed", func(a *app) bool { return !a.privateCloud.busy })
	time.Sleep(800 * time.Millisecond)
	h.read(func(a *app) bool {
		t.Logf("queued=%v busy=%v auto=%v lastSuccess=%v", a.privateCloud.autoSyncQueued, a.privateCloud.busy, a.settings.CloudAutoSync, a.privateCloud.lastSuccess)
		return true
	})
	if !serverHasLiked(t, real, "busy") {
		t.Error("favorite missing after download and 10 poll intervals")
	}
}

func TestAuditRevokedEdit(t *testing.T) {
	srv, dev := round2Cloud(t)
	ds, _ := srv.Devices()
	for _, d := range ds {
		if err := srv.Revoke(d); err != nil {
			t.Fatal(err)
		}
	}
	proxy := newSwitchProxy(t, dev.Base)
	var count atomic.Int32
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Log(r.URL.Path)
		count.Add(1)
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL
	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	h.read(func(a *app) bool { a.startLibrarySync(h.dir, false); return true })
	h.wait("unauthorized", func(a *app) bool { return strings.Contains(a.privateCloud.lastError, "授权") && !a.privateCloud.busy })
	before := count.Load()
	h.read(func(a *app) bool {
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("revoked")}})
		return true
	})
	time.Sleep(2300 * time.Millisecond)
	if count.Load() != before {
		t.Errorf("requests after revocation and local like: %d", count.Load()-before)
	}
}
