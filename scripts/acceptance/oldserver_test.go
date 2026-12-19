//go:build windows

package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPackagedNewClientOldServer drives the new packaged client against the
// previously accepted cloudyd build (before 专项 C): pairing, first bind and
// auto sync still work, the package list falls back to bare IDs, package
// download/install still works, and the trusted bridge component group
// reports that the old server does not serve it.
func TestPackagedNewClientOldServer(t *testing.T) {
	exe := os.Getenv("CLOUDY_MUSIC_TEST_EXE")
	oldServer := os.Getenv("CLOUDY_OLD_CLOUDYD_EXE")
	packFile := os.Getenv("CLOUDY_TEST_PACK")
	if exe == "" || oldServer == "" || packFile == "" {
		t.Skip("set CLOUDY_MUSIC_TEST_EXE, CLOUDY_OLD_CLOUDYD_EXE and CLOUDY_TEST_PACK")
	}
	dir := t.TempDir()
	cmd, invite := startCloudyd(t, oldServer, dir, freePort(t))
	defer stopCloudyd(cmd)
	packBytes, err := os.ReadFile(packFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "packages", "cloudy-sample-studio.cloudysource"), packBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	profile := filepath.Join(t.TempDir(), "profile-oldserver")
	app := bootPackagedApp(t, exe, profile)
	app.call("cloud_pair", map[string]any{"args": map[string]any{"invite": invite}})
	app.call("cloud_sync", nil)
	bound := app.cloudState("first bind against old server", 20*time.Second, func(ex map[string]any) bool {
		return !stateTrue(ex, "pending_bind") && !stateTrue(ex, "busy") && ex["last_success"] != ""
	})
	if !stateTrue(bound, "auto_sync") {
		t.Fatal("auto sync not on by default against old server")
	}
	list := app.call("packages_list", nil)
	if !stateTrue(list.Extra, "legacy") {
		t.Fatalf("new client did not fall back to the old package list: %v", list.Extra)
	}
	ids := extraStrings(list.Extra, "ids")
	if len(ids) != 1 || ids[0] != "cloudy-sample-studio" {
		t.Fatalf("old server package ids: %v", ids)
	}
	app.call("package_install", map[string]any{"args": map[string]any{"id": "cloudy-sample-studio"}})
	app.cloudState("pack installed from old server", 15*time.Second, func(ex map[string]any) bool {
		for _, p := range ex["packs"].([]any) {
			if p.(map[string]any)["id"] == "cloudy-sample-studio" {
				return true
			}
		}
		return false
	})
	bl := app.callRaw("bridge_list", nil)
	if bl.Error == "" || !strings.Contains(bl.Error, "服务器版本过旧") {
		t.Fatalf("bridge_list against old server: error=%q", bl.Error)
	}
	off := app.call("cloud_set_auto_sync", map[string]any{"enabled": false})
	if stateTrue(off.Extra, "auto_sync") || off.Extra["auto_sync_choice"] != "off" {
		t.Fatalf("manual off not recorded: %v", off.Extra)
	}
	app.quit()
	t.Log("new packaged client + old cloudyd: pair, bind, auto sync on, legacy package list fallback, install, bridge unsupported, manual off")
}
