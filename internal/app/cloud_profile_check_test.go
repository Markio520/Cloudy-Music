package app

import (
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestBoundProfileRecheck(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	srv, dev := round2Cloud(t)
	peer := round2bPair(t, srv)
	_, key, err := ed25519.GenerateKey(nil)
	check(err)
	raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"fixture","version":"1.0.0","minClient":"1.0.0","origin":"https://studio.example","permissions":["network"],"source":{"type":"http","name":"示例曲库","endpoint":"https://studio.example/resolve"}}`), key)
	check(err)
	pack, err := sourcepack.Parse(raw)
	check(err)
	a := customSourceApp(t, "")
	store := a.sources.packStore()
	check(store.Install(pack, pack.Fingerprint))
	a.sources.packs.entries, err = store.List()
	check(err)
	dir := filepath.Dir(a.sources.path)
	a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
	a.settings.setAutoSyncChoice(false)
	a.settings.Appearance = "system"
	a.settingsView.open = true
	a.settingsView.tab = settingsHome
	s := &a.privateCloud
	s.device = dev
	posts := make(chan func(), 8)
	s.postOverride = func(fn func()) { posts <- fn }
	a.sources.post = s.postOverride
	t.Cleanup(a.sources.packs.stop)
	first, err := peer.SaveProfile(t.Context(), cloud.Profile{Preferences: &cloud.Preferences{Appearance: "dark"}, Sources: []cloud.ProfileSource{{ID: pack.ID, Fingerprint: pack.Fingerprint, Enabled: true, Children: []cloud.ProfileChild{{ID: "legacy", Enabled: true}}}}})
	check(err)
	s.profile = &first
	render := func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		c.Root().Background(a.pal.bg)
		a.profileSettings(&settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}, dir)
	}
	tt := ui.NewTester(render, 600, 700)
	settle(tt)
	click := func(label string) { t.Helper(); check(tt.Click(label)); settle(tt) }
	finish := func() { t.Helper(); wait(t, posts, "bound profile operation")(); settle(tt) }
	confirm := func(action string) { t.Helper(); click(action); click("确认" + action) }
	noWrites := func() {
		t.Helper()
		for _, pattern := range []string{"before-appearance-*", filepath.Join("backups", "before-appearance-*"), ".before-restore-*", "settings.json"} {
			files, e := filepath.Glob(filepath.Join(dir, pattern))
			check(e)
			if len(files) != 0 {
				t.Fatal("unexpected local write", pattern)
			}
		}
	}
	click("备份并恢复")
	if s.busy || s.profileCheck != nil {
		t.Fatal("single click applied an unconfirmed preview")
	}
	updated := first
	updated.Preferences = &cloud.Preferences{Appearance: "light", Motion: "off"}
	second, err := peer.SaveProfile(t.Context(), updated)
	check(err)
	click("确认备份并恢复")
	saveFixFrame(t, tt, "profile-rc8-checking.png")
	finish()
	if s.profile.Version != second.Version || !strings.Contains(s.profileNotice, "已变化") || a.settings.Appearance != "system" {
		t.Fatal("stale preferences overwritten")
	}
	noWrites()
	saveFixFrame(t, tt, "profile-rc8-conflict.png")
	confirm("备份并恢复")
	done := wait(t, posts, "late reply")
	click("取消核对")
	done()
	settle(tt)
	if !strings.Contains(s.profileNotice, "取消") || s.busy {
		t.Fatal("cancelled response applied")
	}
	noWrites()
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer unavailable.Close()
	s.device.Base = unavailable.URL
	confirm("备份并恢复")
	finish()
	if !strings.Contains(s.profileNotice, "保留预览") || s.profile.Version != second.Version {
		t.Fatal("failed check lost the preview")
	}
	noWrites()
	tt.SetDark(true)
	settle(tt)
	saveFixFrame(t, tt, "profile-rc8-retry.png")
	s.device = dev
	confirm("备份并恢复")
	finish()
	if a.settings.Appearance != "light" || a.settings.Motion != "off" || a.settings.autoSyncChoice() != "off" || s.profileNotice != "" {
		t.Fatal("retry did not apply fresh preferences")
	}
	prior, err := os.ReadFile(filepath.Join(dir, "sourcepacks.json"))
	check(err)
	next := second
	next.Preferences = &cloud.Preferences{Appearance: "dark"}
	third, err := peer.SaveProfile(t.Context(), next)
	check(err)
	confirm("备份并合并")
	finish()
	if s.profile.Version != third.Version || a.sources.saving {
		t.Fatal("stale layout applied")
	}
	backups, err := filepath.Glob(filepath.Join(dir, ".before-restore-*"))
	check(err)
	if len(backups) != 0 {
		t.Fatal("unconfirmed layout was written")
	}
	now, err := os.ReadFile(filepath.Join(dir, "sourcepacks.json"))
	check(err)
	if string(prior) != string(now) {
		t.Fatal("stale layout changed the store")
	}
	confirm("备份并合并")
	finish()
	finish()
	entries, err := store.List()
	check(err)
	if len(entries) != 1 || entries[0].Enabled || entries[0].Sources[0].Source.Enabled || a.pl.CustomSources.Load() != nil {
		t.Fatal("merge re-enabled manually disabled source")
	}
	check(dev.Logout(t.Context()))
	confirm("备份并恢复")
	finish()
	if !s.revoked || a.settings.Appearance != "light" {
		t.Fatal("revoked profile applied")
	}
}
