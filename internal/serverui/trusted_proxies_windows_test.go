package serverui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTrustedProxiesArgumentsValidation(t *testing.T) {
	dir := t.TempDir()

	args, err := (settings{Port: "19763", TrustedProxies: "  127.0.0.1, ::1/128  "}).arguments(dir, "")
	if err != nil {
		t.Fatalf("valid trusted proxies rejected: %v", err)
	}
	idx := slices.Index(args, "-trusted-proxies")
	if idx < 0 || idx+1 >= len(args) || args[idx+1] != "127.0.0.1, ::1/128" {
		t.Fatalf("unexpected -trusted-proxies args: %v", args)
	}

	argsEmpty, err := (settings{Port: "19763", TrustedProxies: "   "}).arguments(dir, "")
	if err != nil {
		t.Fatalf("blank trusted proxies rejected: %v", err)
	}
	if slices.Contains(argsEmpty, "-trusted-proxies") {
		t.Fatalf("blank trusted proxies should omit flag: %v", argsEmpty)
	}

	for _, bad := range []string{"0.0.0.0/0", "::/0", "example.com", "10.0.0.0/33", "fe80::1%eth0"} {
		if _, err := (settings{Port: "19763", TrustedProxies: bad}).arguments(dir, ""); err == nil {
			t.Fatalf("invalid trusted proxy %q was accepted", bad)
		}
	}
}

func TestDeploymentTrustedProxiesSaveClearAndEscape(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manager.json")
	initial := []byte(`{"Port":"19763","Base":"https://music.example.org","Daily":true,"UnknownExtra":42}`)
	if err := os.WriteFile(path, initial, 0600); err != nil {
		t.Fatal(err)
	}
	disk, err := readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	w := &window{
		dir:            dir,
		settings:       disk.cfg,
		saved:          disk.version,
		state:          state{disk: disk},
		page:           pageHelp,
		editingProxies: true,
		proxiesDraft:   "0.0.0.0/0",
	}
	// Unrelated local port draft must not be overwritten by applying TrustedProxies alone.
	w.Port = "29763"

	tt := ui.NewTester(w.view, 880, 620)
	tt.Frame()
	if !tt.HasText("可信代理不能包含所有地址") {
		t.Fatalf("expected validation error text, got: %v", tt.Texts())
	}

	// Escape cancels editingProxies without losing saved settings.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.editingProxies || w.proxiesDraft != "" {
		t.Fatalf("escape should cancel editingProxies: editing=%v draft=%q", w.editingProxies, w.proxiesDraft)
	}

	// Open editor with valid value and apply via saveSettingsTask (same path as clicking 应用).
	cfg := w.disk.cfg
	cfg.TrustedProxies = "127.0.0.1/32, ::1/128"
	apply, err := w.saveSettingsTask(cfg, "可信代理已保存，下次启动服务时生效")()
	if err != nil {
		t.Fatalf("save TrustedProxies failed: %v", err)
	}
	apply()
	w.TrustedProxies = cfg.TrustedProxies
	w.disk, err = readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["TrustedProxies"] != "127.0.0.1/32, ::1/128" {
		t.Fatalf("TrustedProxies not persisted: %v", fields)
	}
	if fields["Port"] != "19763" || fields["UnknownExtra"] != float64(42) {
		t.Fatalf("unexpected overwrite of Port or UnknownExtra: %v", fields)
	}
	if !w.unsavedSettings() {
		t.Fatalf("unrelated port draft should still be reported as unsaved")
	}

	// Clearing TrustedProxies should remove the key from manager.json.
	cleared := w.disk.cfg
	cleared.TrustedProxies = "   "
	applyClear, err := w.saveSettingsTask(cleared, "已清除可信代理")()
	if err != nil {
		t.Fatalf("clear TrustedProxies failed: %v", err)
	}
	applyClear()
	rawCleared, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawCleared), "TrustedProxies") {
		t.Fatalf("cleared TrustedProxies should be omitted from manager.json: %s", rawCleared)
	}
}

func TestUnsavedSettingsTracksTrustedProxies(t *testing.T) {
	cfg := settings{Port: "19763"}
	v := cfg.version()
	w := &window{
		settings: cfg,
		saved:    v,
		state:    state{disk: settingsFile{cfg: cfg, version: v}},
	}
	if w.unsavedSettings() {
		t.Fatal("clean settings should not be unsaved")
	}
	w.TrustedProxies = "127.0.0.1"
	if !w.unsavedSettings() {
		t.Fatal("editing TrustedProxies should mark settings as unsaved")
	}
}
