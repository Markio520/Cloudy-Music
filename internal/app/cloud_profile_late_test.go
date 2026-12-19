package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestBoundProfileLateResponse(t *testing.T) {
	for _, mode := range []string{"close", "tab", "edit"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			a := customSourceApp(t, "")
			a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
			a.settings.Appearance = "system"
			a.settingsView.open = true
			a.settingsView.tab = settingsHome
			s := &a.privateCloud
			profile := cloud.Profile{Version: 5, Preferences: &cloud.Preferences{Appearance: "dark"}}
			started := make(chan struct{})
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/profile" {
					http.NotFound(w, r)
					return
				}
				close(started)
				select {
				case <-release:
					json.NewEncoder(w).Encode(profile)
				case <-r.Context().Done():
				}
			}))
			defer server.Close()
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			s.device = cloud.Device{Base: server.URL, Token: cloud.ID(), Library: cloud.ID()}
			s.profile = &profile
			posts := make(chan func(), 4)
			s.postOverride = func(fn func()) { posts <- fn }
			tt := ui.NewTester(func(c *ui.Context) {
				a.pal = paletteFor(c.Theme())
				a.motion = motionOff
				a.profileSettings(&settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}, dir)
			}, 680, 640)
			settle(tt)
			for _, name := range []string{"备份并恢复", "确认备份并恢复"} {
				if err := tt.Click(name); err != nil {
					t.Fatal(err)
				}
				settle(tt)
			}
			select {
			case <-started:
			case <-time.After(4 * time.Second):
				t.Fatal("request did not start")
			}
			if mode == "close" {
				a.settingsView.open = false
			}
			if mode == "tab" {
				a.settingsView.tab = settingsAppearance
			}
			if mode != "edit" {
				panel := ui.NewTester(func(c *ui.Context) {
					a.pal = paletteFor(c.Theme())
					a.settingsPanel(c)
				}, 880, 630)
				settle(panel)
				a.settingsView.open = true
				a.settingsView.tab = settingsHome
			}
			if mode == "edit" {
				a.settings.Appearance = "light"
			}
			close(release)
			wait(t, posts, "late profile check")()
			if s.profileCheck != nil || s.busy || a.settings.Appearance == "dark" {
				t.Fatal("stale response applied")
			}
			if mode == "edit" && (a.settings.Appearance != "light" || !strings.Contains(s.profileNotice, "本机偏好")) {
				t.Fatal("local change not protected")
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 0 {
				t.Fatal("late callback wrote preferences or backups", err)
			}
		})
	}
}

func TestBoundProfileReadConflictKeepsPreview(t *testing.T) {
	var requests atomic.Int32
	profile := cloud.Profile{Version: 7, Sources: []cloud.ProfileSource{{ID: "studio", Fingerprint: strings.Repeat("a", 64)}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/profile" {
			t.Error("unexpected package request")
			http.NotFound(w, r)
			return
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		json.NewEncoder(w).Encode(cloud.Profile{Version: 8})
	}))
	defer server.Close()
	a, tt, posts := sourceTester(t, "", 880, 610)
	s := &a.privateCloud
	s.device = cloud.Device{Base: server.URL, Token: cloud.ID(), Library: cloud.ID()}
	s.profile = &profile
	a.previewProfilePack(&profilePackReview{profile: &profile, item: profile.Sources[0], gen: s.gen})
	wait(t, posts, "profile read conflict")()
	settle(tt)
	if s.profile != &profile || s.profile.Version != 7 || !a.sources.open || !a.sources.failed || !strings.Contains(a.sources.message, "重试") {
		t.Fatal("read failure replaced a valid preview")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	wait(t, posts, "profile retry")()
	if s.profile.Version != 8 || a.sources.open || requests.Load() != 2 {
		t.Fatal("retry did not refresh the preview")
	}
}
