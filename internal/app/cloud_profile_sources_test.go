package app

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/egoist/mygo/ui"
)

func TestProfileMissingSourceReview(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	server, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	check(err)
	defer server.Close()
	link, err := server.Invite()
	check(err)
	dev, err := cloud.Pair(t.Context(), link)
	check(err)
	fixture := func() ([]byte, sourcepack.Preview) {
		_, key, err := ed25519.GenerateKey(nil)
		check(err)
		raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"studio","version":"1.0.0","minClient":"1.0.0","origin":"https://studio.example","permissions":["network"],"source":{"type":"http","name":"示例录音室","endpoint":"https://studio.example/resolve"}}`), key)
		check(err)
		p, err := sourcepack.Parse(raw)
		check(err)
		return raw, p
	}
	raw, p := fixture()
	other, _ := fixture()
	path := filepath.Join(server.PackageDir(), "studio.cloudysource")
	check(os.WriteFile(path, other, 0600))
	saved, err := dev.SaveProfile(t.Context(), cloud.Profile{Sources: []cloud.ProfileSource{{ID: p.ID, Fingerprint: p.Fingerprint, Enabled: true, Children: []cloud.ProfileChild{{ID: "legacy", Enabled: true}}}}})
	check(err)
	a := customSourceApp(t, "")
	a.settings = defaultSettings()
	a.settingsView.open = true
	a.settingsView.tab = settingsHome
	a.privateCloud.device = dev
	a.privateCloud.profile = &saved
	posts := make(chan func(), 16)
	a.sources.post = func(fn func()) { posts <- fn }
	a.privateCloud.postOverride = a.sources.post
	t.Cleanup(a.sources.packs.stop)
	dir := t.TempDir()
	render := func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		c.Root().Background(a.pal.bg)
		a.profileSettings(&settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}, dir)
		a.sourceDialog(c)
	}
	tt := ui.NewTester(render, 740, 680)
	settle(tt)
	click := func(label string) { t.Helper(); check(tt.Click(label)); settle(tt) }
	finish := func() { t.Helper(); wait(t, posts, "profile operation")(); settle(tt) }
	saveFixFrame(t, tt, "restore-missing.png")
	click("核对并补齐…")
	click("取消")
	finish()
	if a.sources.open || a.sources.saving {
		t.Fatal("cancelled fetch reopened")
	}
	// A profile changed by another device needs a fresh preview.
	updated := saved
	updated.Preferences = &cloud.Preferences{Motion: "lite"}
	next, err := dev.SaveProfile(t.Context(), updated)
	check(err)
	click("核对并补齐…")
	finish()
	if a.sources.open || a.privateCloud.profileNotice == "" || a.privateCloud.profile.Version != next.Version {
		t.Fatal("stale preview did not refresh", saved.Version, next.Version)
	}
	click("核对并补齐…")
	finish()
	if !a.sources.failed || !strings.Contains(a.sources.message, "发布者") {
		t.Fatal("publisher mismatch not rejected", a.sources.message)
	}
	check(os.WriteFile(path, raw, 0600))
	click("重试")
	finish()
	if a.sources.packs.dialog.mode != "profile-install" {
		t.Fatal("missing permissions", a.sources.message)
	}
	saveFixFrame(t, tt, "restore-permissions.png")
	narrow := ui.NewTester(func(c *ui.Context) { c.SetTheme(ui.DarkTheme()); render(c) }, 430, 520)
	settle(narrow)
	saveFixFrame(t, narrow, "restore-permissions-dark.png")
	settle(tt)
	click("取消")
	if rows, err := a.sources.packStore().List(); err != nil || len(rows) != 0 {
		t.Fatal("cancel installed package")
	}
	click("核对并补齐…")
	finish()
	// An intervening edit after download invalidates the final confirmation.
	changed := next
	changed.Preferences = &cloud.Preferences{Appearance: "dark"}
	latest, err := dev.SaveProfile(t.Context(), changed)
	check(err)
	click("备份并安装")
	finish()
	if a.sources.open || a.sources.saving || a.privateCloud.profile.Version != latest.Version || a.privateCloud.profileNotice == "" {
		t.Fatal("stale final confirmation")
	}
	if rows, err := a.sources.packStore().List(); err != nil || len(rows) != 0 {
		t.Fatal("installed a stale profile package")
	}
	click("核对并补齐…")
	finish()
	check(os.Remove(path))
	click("备份并安装")
	finish() // authorize current profile
	finish() // commit reviewed package
	rows, err := a.sources.packStore().List()
	check(err)
	if len(rows) != 1 || rows[0].Enabled || rows[0].Fingerprint != p.Fingerprint || a.pl.CustomSources.Load() != nil {
		t.Fatal("not a disabled copy of the reviewed bytes")
	}
	saveFixFrame(t, tt, "restore-recovered.png")
}
