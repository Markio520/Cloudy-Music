package app

import (
	"encoding/json"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortablePreferences(t *testing.T) {
	dir := t.TempDir()
	s := defaultSettings()
	s.path = filepath.Join(dir, "settings.json")
	s.LocalFolders = []string{"private-folder"}
	s.CloudPublicBase = "https://private.invalid"
	s.setAutoSyncChoice(false)
	prefs := portablePreferences(s)
	raw, _ := json.Marshal(prefs)
	if strings.Contains(string(raw), "private") {
		t.Fatal("leak")
	}
	prefs.Motion = "off"
	prefs.Appearance = "dark"
	if err := restorePreferences(&s, dir, prefs); err != nil {
		t.Fatal(err)
	}
	got := loadSettingsFrom(s.path)
	if got.Motion != "off" || got.Appearance != "dark" || got.CloudAutoSyncChoice != "off" || got.LocalFolders[0] != "private-folder" {
		t.Fatal("unexpected restore")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "backups", "before-appearance-*"))
	if len(matches) != 1 {
		t.Fatal("missing backup")
	}
	prefs.Motion = "invalid"
	if restorePreferences(&s, dir, prefs) == nil || s.Motion != "off" {
		t.Fatal("invalid restore")
	}
}

// What a phone chose comes back to it as it was, after a computer took it over
// and saved its own settings, for every look and every kind of lyrics.
func TestPhonePreferencesSurviveAComputer(t *testing.T) {
	srv, phone := round2Cloud(t)
	computer := round2bPair(t, srv)
	dir := t.TempDir()
	s := defaultSettings()
	s.path = filepath.Join(dir, "settings.json")
	for _, mode := range []string{"original", "translation", "bilingual", "roman"} {
		for _, glass := range [][2]bool{{false, false}, {false, true}, {true, true}} {
			for _, blur := range []bool{false, true} {
				p, err := phone.LoadProfile(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				p.Preferences = &cloud.Preferences{Appearance: "dark", LiquidGlass: glass[0], GlassPanels: glass[1],
					LyricTrans: mode == "translation" || mode == "bilingual", LyricDisplayMode: mode, LyricBlur: blur, SidebarGlass: true}
				want := *p.Preferences
				if _, err := phone.SaveProfile(t.Context(), p); err != nil {
					t.Fatal(err)
				}
				p, err = computer.LoadProfile(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if err := restorePreferences(&s, dir, p.Preferences); err != nil {
					t.Fatal(err)
				}
				p.Preferences = preferencesFor(s, p.Preferences)
				if _, err := computer.SaveProfile(t.Context(), p); err != nil {
					t.Fatal(err)
				}
				p, err = phone.LoadProfile(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if *p.Preferences != want {
					t.Fatalf("got %+v, want %+v", *p.Preferences, want)
				}
			}
		}
	}
}

func TestProfileFrame(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.privateCloud.profile = &cloud.Profile{Version: 2, Preferences: portablePreferences(a.settings), Sources: []cloud.ProfileSource{{ID: "missing"}}}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		c.Root().Background(a.pal.bg)
		a.profileSettings(&settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}, dir)
	}, 680, 720)
	settle(tt)
	f, err := os.Create(filepath.Join(dir, "restore.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
