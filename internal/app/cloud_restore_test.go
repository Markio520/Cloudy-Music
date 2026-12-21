package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func firstRestoreFixture(t *testing.T) (cloud.Device, *firstRestore) {
	t.Helper()
	srv, peer := round2Cloud(t)
	device := round2bPair(t, srv)
	song, ok := buildSafeExtraSong(round2bTrack("recording"))
	if !ok {
		t.Fatal("fixture song rejected")
	}
	_, err := peer.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{
		{ID: cloud.ID(), Kind: "add", List: "likes", Song: song},
		{ID: cloud.ID(), Kind: "create", List: cloud.ID(), Name: "Home"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	item := func(kind string, value any) cloud.ExtraItem {
		payload, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return cloud.ExtraItem{Kind: kind, Payload: payload}
	}
	out, err := exchangeCloudExtras(t.Context(), peer, 0, []cloud.ExtraItem{
		item("history", cloud.HistoryExtra{Songs: []cloud.Song{song}}),
		item("queue", cloud.QueueExtra{Songs: []cloud.Song{song}, Index: 0}),
		item("progress", cloud.ProgressExtra{Song: song, PositionMS: 23000}),
		item("lyric_offset", cloud.LyricOffsetExtra{Offsets: map[string]int{song.Source + "\x00" + song.Key: 300}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = peer.SaveProfile(t.Context(), cloud.Profile{Preferences: &cloud.Preferences{Motion: "off"}, Sources: []cloud.ProfileSource{{ID: "studio", Fingerprint: strings.Repeat("a", 64)}}})
	if err != nil {
		t.Fatal(err)
	}
	summary, err := previewCloudCtx(t.Context(), device)
	if err != nil || summary != "1 首收藏 · 1 张歌单" {
		t.Fatal(summary, err)
	}
	r, err := firstRestorePreview(t.Context(), device)
	if err != nil || r == nil || r.profile == nil || len(r.profile.Sources) != 1 || r.profile.Preferences == nil || r.extra.History == nil || r.extra.Queue == nil || r.extra.Progress == nil || r.extra.LyricOffset == nil || r.extra.After != out.After {
		t.Fatal("incomplete read-only preview", err)
	}
	return device, r
}

func TestFirstRestoreSelectAndBind(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	dir := t.TempDir()
	settings := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	settings.setAutoSyncChoice(false)
	settings.CloudSyncQueue = true // prior authorization must not silently carry over
	h := newAutoSyncHarness(t, dir, settings, dev, true)
	h.read(func(a *app) bool {
		a.privateCloud.restore = r
		r.history, r.offset, r.progress = true, true, true
		r.dir = dir
		a.startLibrarySync(dir, false)
		return true
	})
	h.wait("restore bind and history", func(a *app) bool {
		return !a.privateCloud.busy && !a.privateCloud.pendingBind && len(a.library.recent.Tracks) == 1
	})
	h.read(func(a *app) bool {
		if a.settings.autoSyncChoice() != "off" || a.settings.CloudAutoSync || a.settings.CloudSyncQueue || len(a.pl.Queue()) != 0 || !a.settings.CloudSyncProgress || len(a.settings.CloudLyricOffsets) != 1 || a.privateCloud.pendingResume == nil || a.privateCloud.restore != nil {
			t.Error("incorrect restore choice")
		}
		return true
	})
	files, err := filepath.Glob(filepath.Join(dir, "backups", "before-device-*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing backup")
	}
	extra, err := exchangeCloudExtras(t.Context(), dev, 0, nil)
	if err != nil || extra.After != r.extra.After {
		t.Fatal("restore pushed local state")
	}
}

func TestFirstRestoreCancelAndRetry(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	a := newTestApp()
	dir := t.TempDir()
	a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
	a.privateCloud.device = dev
	a.privateCloud.pendingBind = true
	a.privateCloud.restore = r
	a.privateCloud.summary = "1 首收藏 · 1 张歌单"
	posts := make(chan func(), 8)
	a.privateCloud.postOverride = func(fn func()) { posts <- fn }
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		c.Root().Background(a.pal.bg)
		k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}
		k.group("首次绑定", func() {
			k.stateRow("云端内容", a.privateCloud.summary, func() {})
			a.firstRestoreRows(k, dir)
		})
	}, 680, 860)
	settle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("恢复播放记录和个人设置（可选）")
	click("恢复并同步历史开关")
	click("恢复并同步歌词偏移开关")
	click("恢复签名包配置开关")
	saveFixFrame(t, tt, "first-restore.png")
	narrow := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		a.pal = paletteFor(c.Theme())
		c.Root().Background(a.pal.bg)
		k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true}
		k.group("首次绑定", func() { k.stateRow("云端内容", a.privateCloud.summary, func() {}); a.firstRestoreRows(k, dir) })
	}, 410, 720)
	settle(narrow)
	saveFixFrame(t, narrow, "first-restore-dark.png")
	// Reopened local-only snapshots have a paused replica but no cloud ID.
	// Even the first click must ask for confirmation without sending anything.
	a.library.scopePending, a.library.scope = true, scopeNeither
	settle(narrow)
	if err := narrow.Click("备份并切换库"); err != nil {
		t.Fatal(err)
	}
	settle(narrow)
	if a.settingsView.confirming != "restore-switch" || a.privateCloud.busy || r.dir != "" {
		t.Fatal("switch started before explicit confirmation")
	}
	saveFixFrame(t, narrow, "first-restore-switch-dark.png")
	settle(tt)
	if !r.history || !r.offset || !r.packs || a.settings.CloudSyncHistory || a.privateCloud.canUpload() {
		t.Fatal("premature settings change")
	}
	click("取消恢复")
	if a.privateCloud.restore != r || r.history || r.progress || r.queue || r.offset || r.preferences || r.packs || r.moreOpen || !a.privateCloud.pendingBind || a.settings.CloudSyncHistory {
		t.Fatal("cancel did not clear optional choices while preserving preview")
	}
	click("恢复播放记录和个人设置（可选）")
	click("重新预览")
	wait(t, posts, "preview retry")()
	settle(tt)
	if a.privateCloud.restore == nil || a.privateCloud.restore.history || a.privateCloud.restore.packs {
		t.Fatal("retry retained choices")
	}
	if _, err := os.Stat(a.settings.path); !os.IsNotExist(err) {
		t.Fatal("preview saved settings")
	}
}

func TestFirstRestoreOldServer(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	dev := cloud.Device{Base: srv.URL, Token: cloud.ID(), Library: cloud.ID()}
	r, err := firstRestorePreview(t.Context(), dev)
	if err != nil || r.extra.Supported || r.extraFailed || r.profile != nil || r.profileFailed {
		t.Fatal("old server fallback", err)
	}
}

func TestFirstRestoreQueueAndPreferences(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	dir := t.TempDir()
	old := sessionPath
	sessionPath = func() (string, error) { return filepath.Join(dir, "session.json"), nil }
	t.Cleanup(func() { sessionPath = old })
	settings := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	settings.setAutoSyncChoice(false)
	h := newAutoSyncHarness(t, dir, settings, dev, true)
	h.read(func(a *app) bool {
		r.queue, r.preferences, r.packs = true, true, true
		r.dir = dir
		a.privateCloud.restore = r
		a.startLibrarySync(dir, false)
		return true
	})
	h.wait("queue and preferences", func(a *app) bool { return !a.privateCloud.busy && !a.privateCloud.pendingBind })
	h.read(func(a *app) bool {
		if len(a.pl.Queue()) != 1 || a.pl.Playing() || a.privateCloud.pendingResume != nil || a.settings.CloudSyncHistory || a.settings.Motion != "off" || a.privateCloud.profile == nil || a.settings.CloudAutoSync {
			t.Error("incorrect selected scope")
		}
		return true
	})
	if _, err := os.Stat(filepath.Join(dir, "session.json")); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "backups", "before-appearance-*"))
	if err != nil || len(files) != 1 {
		t.Fatal("preferences backup missing")
	}
}

func TestFirstRestoreZeroUpload(t *testing.T) {
	dev, _ := firstRestoreFixture(t)
	// A synthetic relay checks the shape of every preview request before
	// forwarding it, including the basic library and all optional payloads.
	target := dev.Base
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		var values map[string]any
		if json.Unmarshal(body, &values) != nil {
			t.Error("invalid request")
			return
		}
		for key, v := range values {
			if v != nil && !strings.EqualFold(key, "after") {
				t.Error("unexpected upload field", key)
			}
		}
		req, err := http.NewRequestWithContext(r.Context(), "POST", target+r.URL.Path, bytes.NewReader(body))
		if err != nil {
			t.Error(err)
			return
		}
		req.Header = r.Header.Clone()
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer res.Body.Close()
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	}))
	defer relay.Close()
	dev.Base = relay.URL
	if _, err := previewCloudCtx(t.Context(), dev); err != nil {
		t.Fatal(err)
	}
	if r, err := firstRestorePreview(t.Context(), dev); err != nil || r.profile == nil || !r.extra.Supported {
		t.Fatal("read-only preview failed", err)
	}
}
