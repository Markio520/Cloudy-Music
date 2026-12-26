package serverui

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

func TestSettingsSaveDuringBriefRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manager.json")
	cfg := settings{Port: "19763"}
	if err := os.WriteFile(path, cfg.encoded(), 0600); err != nil {
		t.Fatal(err)
	}
	// A status refresh can still be reading manager.json at publication time.
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	time.AfterFunc(30*time.Millisecond, func() { done <- f.Close() })
	next := settings{Port: "29763"}
	err = cfg.version().save(dir, next)
	if closeErr := <-done; closeErr != nil || err != nil {
		t.Fatal(closeErr, err)
	}
	if got, err := load(dir); err != nil || got != next {
		t.Fatalf("saved settings = %+v, %v", got, err)
	}
}

func TestSetupConflictAfterRefresh(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(t.TempDir(), "Cloudy Server.exe")
	read := func() state {
		t.Helper()
		s, err := snapshot(dir, exe)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	w := &window{dir: dir, exe: exe, state: read(), settings: settings{Port: "31979"}, password: "private-fixture", confirm: setupReview}
	// Another manager commits its first configuration while this wizard is open.
	path := filepath.Join(dir, "manager.json")
	saved := settings{Port: "32979", Daily: true}
	if err := os.WriteFile(path, saved.encoded(), 0600); err != nil {
		t.Fatal(err)
	}
	apply, err := w.startTask(nil)()
	if err != nil || apply == nil {
		t.Fatal("first-run conflict was not actionable", err)
	}
	w.state = read()
	apply()
	if !w.settingsConflict() || w.firstRun || w.password != "" || w.Port == saved.Port {
		t.Fatal("refresh silently rebased stale draft")
	}
	// An old callback may still hold the ordinary-start action. Repeated
	// attempts must fail before process creation, even without a daemon here.
	for range 2 {
		if _, err := w.startTask(nil)(); !errors.Is(err, errSettingsChanged) {
			t.Fatal("stale launch not rejected", err)
		}
		w.state = read()
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != string(saved.encoded()) {
		t.Fatal("newer settings overwritten")
	}
	tt := ui.NewTester(w.view, 510, 450)
	tt.SetDark(true)
	tt.SetScale(2)
	tt.Frame()
	if _, hasStart := tt.Find("启动服务"); hasStart || !tt.HasText("重新载入设置") || tt.HasText("private-fixture") {
		t.Fatal(tt.Texts())
	}
	if root := os.Getenv("CLOUDY_SETUP_SHOTS"); root != "" {
		f, err := os.Create(filepath.Join(root, "510x450-darktrue-conflict.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	if err := tt.Click("重新载入设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, hasStart := tt.Find("启动服务"); w.settingsConflict() || w.settings != saved || !hasStart {
		t.Fatal(tt.Texts())
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	w.state = read()
	tt.Frame()
	if _, hasStart := tt.Find("启动服务"); !tt.HasText("无法读取启动设置") || hasStart {
		t.Fatal(tt.Texts())
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.state = read()
	tt.Frame()
	if !w.settingsConflict() || tt.HasText("下一步") {
		t.Fatal("deleted settings revived stale draft")
	}
	if err := tt.Click("重新载入设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("下一步") || w.setupStep() != 1 || w.Port != "19763" || w.Daily {
		t.Fatal("explicit reload did not reset wizard", tt.Texts())
	}
}

func TestSetupConcurrentPublication(t *testing.T) {
	dir := t.TempDir()
	guard, err := lockManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if guard != 0 {
			windows.CloseHandle(guard)
		}
	}()
	if duplicate, err := lockManager(dir); err == nil {
		windows.CloseHandle(duplicate)
		t.Fatal("second manager entered launch")
	}
	initial := settings{Port: "21000"}
	var missing settingsVersion
	if err := missing.save(dir, initial); err != nil {
		t.Fatal(err)
	}
	draft := settings{Port: "21001"}
	if err := missing.save(dir, draft); !errors.Is(err, errSettingsChanged) {
		t.Fatal("first setup overwrote a saved configuration", err)
	}
	// Simulate another editor changing an unknown field during startup.
	path := filepath.Join(dir, "manager.json")
	other := []byte(`{"Port":"21000","Base":"","Daily":false,"NewSetting":true}`)
	if err := os.WriteFile(path, other, 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := initial.version().save(dir, draft); !errors.Is(err, errSettingsChanged) {
			t.Fatal("stale publication", err)
		}
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != string(other) {
		t.Fatal("new fields lost")
	}
	if err := windows.CloseHandle(guard); err != nil {
		t.Fatal(err)
	}
	guard = 0
	next, err := lockManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(next)
	f, err := readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.version.save(dir, draft); err != nil {
		t.Fatal(err)
	}
	if got, err := load(dir); err != nil || got != draft {
		t.Fatal("fresh publication failed", err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, ".manager-*")); err != nil || len(files) > 0 {
		t.Fatal("orphaned temporary files")
	}
}
