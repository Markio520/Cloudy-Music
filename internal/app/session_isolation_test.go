package app

import (
	"os"
	"testing"
)

func TestHiddenSessionIsolation(t *testing.T) {
	old, args := isolatedProfile, os.Args
	t.Cleanup(func() { isolatedProfile, os.Args = old, args })
	t.Setenv("CLOUDY_MCP_AUDIBLE", "0")
	os.Args = []string{"fixture", "--hidden"}
	a := newTestApp()
	s := &a.settings
	s.GlobalKeys, s.DeskLyrics, s.Exclusive, s.Volume = true, true, true, 0.7
	isolatedProfile = false
	a.applySessionIsolation()
	if !s.GlobalKeys || !s.DeskLyrics || !s.Exclusive || s.Volume != 0.7 {
		t.Fatal("ordinary hidden launch lost desktop preferences")
	}
	isolatedProfile = true
	a.applySessionIsolation()
	a.applyTray()
	if a.tray != nil || s.GlobalKeys || s.DeskLyrics || s.Exclusive || s.Volume != 0 {
		t.Fatal("isolated session acquired desktop integration or audio output settings")
	}
}
