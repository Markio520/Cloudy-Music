package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func restoreRecheckView(t *testing.T, a *app, dir string, dark bool) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		if dark {
			c.SetTheme(ui.DarkTheme())
		}
		a.pal = paletteFor(c.Theme())
		c.Root().Background(a.pal.bg)
		k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true}
		k.group("首次绑定", func() {
			k.stateRow("云端内容", a.privateCloud.summary, func() {})
			a.firstRestoreRows(k, dir)
		})
	}, 490, 690)
	settle(tt)
	return tt
}

func TestFirstRestoreRecheckChangedItems(t *testing.T) {
	dev, preview := firstRestoreFixture(t)
	dir := t.TempDir()
	settings := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	settings.setAutoSyncChoice(false)
	h := newAutoSyncHarness(t, dir, settings, dev, true)
	remote := *preview.profile
	remote.Preferences = &cloud.Preferences{Motion: "lite", Appearance: "dark"}
	if _, err := dev.SaveProfile(t.Context(), remote); err != nil {
		t.Fatal(err)
	}
	song := preview.extra.History.Songs[0]
	key := song.Source + "\x00" + song.Key
	payload, err := json.Marshal(cloud.LyricOffsetExtra{Offsets: map[string]int{key: 720}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = exchangeCloudExtras(t.Context(), dev, preview.extra.After, []cloud.ExtraItem{{Kind: "lyric_offset", Payload: payload}}); err != nil {
		t.Fatal(err)
	}
	preview.history, preview.offset, preview.preferences, preview.packs = true, true, true, true
	preview.dir = dir
	h.read(func(a *app) bool {
		a.privateCloud.restore = preview
		a.privateCloud.summary = "1 首收藏 · 1 张歌单"
		a.startLibrarySync(dir, false)
		return true
	})
	h.wait("superseded preview", func(a *app) bool { return !a.privateCloud.busy })
	h.read(func(a *app) bool {
		s := &a.privateCloud
		r := s.restore
		if !s.pendingBind || r == nil || r.preferences || r.offset || !r.history || !r.packs || r.dir != "" || !strings.Contains(r.notice, "歌词偏移") || !strings.Contains(r.notice, "外观和歌词") || len(a.library.likes.Tracks) != 0 || a.settings.CloudSyncHistory || len(a.settings.CloudBoundLibraries) != 0 {
			t.Error("stale data applied or unrelated choices lost")
			return false
		}
		saveFixFrame(t, restoreRecheckView(t, a, dir, false), "restore-rc6-changed.png")
		r.preferences, r.offset, r.packs = true, true, false
		r.dir = dir
		a.startLibrarySync(dir, false)
		return true
	})
	if t.Failed() {
		return
	}
	h.wait("reconfirmed current preview", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && len(a.library.recent.Tracks) == 1
	})
	h.read(func(a *app) bool {
		if a.settings.CloudLyricOffsets[key] != 720 || a.settings.Appearance != "dark" || a.settings.Motion != "lite" || a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "off" || len(a.library.likes.Tracks) != 1 {
			t.Error("did not apply current reviewed values exactly once")
		}
		return true
	})
}

func TestFirstRestoreRecheckCancelAndRetry(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	dir := t.TempDir()
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer unavailable.Close()
	a := newTestApp()
	a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
	a.library.commands = make(chan libraryCommand, 1)
	s := &a.privateCloud
	s.device = dev
	s.device.Base = unavailable.URL
	s.summary = "1 首收藏 · 1 张歌单"
	s.restore, s.pendingBind = r, true
	r.queue = true
	posts := make(chan func(), 4)
	s.postOverride = func(fn func()) { posts <- fn }
	tt := restoreRecheckView(t, a, dir, true)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("先备份并确认绑定")
	wait(t, posts, "failed check")()
	settle(tt)
	if !strings.Contains(r.notice, "选择已保留") || !r.queue || s.busy || !s.pendingBind {
		t.Fatal("failed check lost previous choices")
	}
	saveFixFrame(t, tt, "restore-rc6-retry.png")
	s.device = dev
	click("先备份并确认绑定")
	// Even a completed HTTP response must not commit once the user cancels
	// while the main thread is waiting to process its completion callback.
	done := wait(t, posts, "successful read")
	if !s.busy || !r.checking {
		t.Fatal("missing cancellable check")
	}
	saveFixFrame(t, tt, "restore-rc6-checking.png")
	click("取消核对")
	done()
	settle(tt)
	if !r.queue || r.checking || s.busy || !s.pendingBind || !strings.Contains(r.notice, "取消") || a.settings.CloudSyncQueue || len(a.library.commands) != 0 {
		t.Fatal("cancel ignored")
	}
	saveFixFrame(t, tt, "restore-rc6-cancelled.png")
}

func TestFirstRestoreRecheckIgnoresUnselected(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	remote := *r.profile
	remote.Preferences = &cloud.Preferences{Motion: "lite"}
	if _, err := dev.SaveProfile(t.Context(), remote); err != nil {
		t.Fatal(err)
	}
	r.packs = true
	updated, err := r.recheck(t.Context(), dev)
	if err != nil || updated.notice != "" || !updated.packs || updated.preferences {
		t.Fatal("unselected item interrupted restore")
	}
}

func TestFirstRestoreRecheckDropsOldPairing(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	other, _ := firstRestoreFixture(t)
	a := newTestApp()
	a.library.commands = make(chan libraryCommand, 1)
	posts := make(chan func(), 4)
	s := &a.privateCloud
	s.device = dev
	s.pendingBind = true
	s.restore = r
	s.postOverride = func(fn func()) { posts <- fn }
	r.dir = t.TempDir()
	r.progress = true
	a.startLibrarySync(r.dir, false)
	done := wait(t, posts, "old device recheck")
	s.cancelPending()
	s.device = other
	s.restore = nil
	s.busy = true // A new operation now owns the UI.
	done()
	if !s.busy || s.restore != nil || s.revoked || !s.pendingBind || len(a.library.commands) != 0 {
		t.Fatal("late response changed another pairing")
	}
}
