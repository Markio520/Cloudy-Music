package app

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

func TestRepairGroup4FMTwoSongsDislikeAndReset(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.SetVolume(0)
	dir := t.TempDir()
	for i := 1; i <= 2; i++ {
		a.lib.tracks = append(a.lib.tracks, model.Track{
			ID:        int64(i),
			Name:      fmt.Sprintf("fm-%d", i),
			Artists:   []model.Artist{{Name: fmt.Sprintf("Artist-%d", i)}},
			LocalPath: filepath.Join(dir, fmt.Sprintf("%d.wav", i)),
		})
	}
	first := a.fmCurrent()
	if first == nil || len(a.fm.queue) != 2 {
		t.Fatalf("unexpected initial FM state: cur=%v len=%d", first, len(a.fm.queue))
	}

	// Dislike first: second must still be playable!
	a.fmDislikeCurrent()
	second := a.fmCurrent()
	if second == nil || second.ID == first.ID || a.fm.exhausted {
		t.Fatalf("one dislike emptied 2-song FM: second=%v exhausted=%t", second, a.fm.exhausted)
	}

	// Dislike second: now FM should cleanly exhaust.
	a.fmDislikeCurrent()
	if cur := a.fmCurrent(); cur != nil || !a.fm.exhausted {
		t.Fatalf("expected FM exhausted after disliking both songs: cur=%v exhausted=%t", cur, a.fm.exhausted)
	}

	// Reset session clears seen (disliked tracks stay disliked, so clear dislikes to test reset).
	a.settings.DislikedTracks = nil
	a.fmResetSession()
	if cur := a.fmCurrent(); cur == nil || len(a.fm.queue) != 2 {
		t.Fatalf("expected 2 songs after reset: cur=%v len=%d", cur, len(a.fm.queue))
	}
}

func TestRepairGroup4FMLessArtistAndPlayerSync(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.SetVolume(0)
	dir := t.TempDir()
	a.lib.tracks = []model.Track{
		{ID: 1, Name: "s1", Artists: []model.Artist{{Name: "Alpha"}}, LocalPath: filepath.Join(dir, "1.wav")},
		{ID: 2, Name: "s2", Artists: []model.Artist{{Name: "Beta"}}, LocalPath: filepath.Join(dir, "2.wav")},
		{ID: 3, Name: "s3", Artists: []model.Artist{{Name: "Gamma"}}, LocalPath: filepath.Join(dir, "3.wav")},
	}
	first := a.fmCurrent()
	if first == nil {
		t.Fatal("missing first FM track")
	}

	// Less-artist must consume only current track and leave remaining playable.
	a.fmLessArtistCurrent()
	second := a.fmCurrent()
	if second == nil || second.ID == first.ID || a.fm.exhausted {
		t.Fatalf("fmLessArtistCurrent double-skipped or exhausted: second=%v exhausted=%t", second, a.fm.exhausted)
	}

	// Simulate natural track advance in player to next item in queue.
	if len(a.fm.queue) >= 2 {
		target := a.fm.queue[1]
		if !a.pl.Restore(player.Session{Queue: []model.Track{a.fm.queue[0], target}, Order: []int{0, 1}, At: 1}) {
			t.Fatal("failed to restore player session")
		}
		synced := a.fmCurrent()
		if synced == nil || synced.ID != target.ID {
			t.Fatalf("FM page did not follow player advance: want %d got %v", target.ID, synced)
		}
	}
}

func TestRepairGroup4BridgeHashMismatchRejected(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "cloudy-sources-bridge.exe")
	if err := os.WriteFile(fakeBin, []byte("original-bridge-bytes"), 0700); err != nil {
		t.Fatal(err)
	}
	a.settings.BridgePath = fakeBin

	// Request confirmation: records full 64-char SHA-256 and path.
	posts := make(chan func(), 4)
	a.bridge.post = func(f func()) { posts <- f }
	// A port of the test's own: whatever listens on the default one of this
	// machine is not part of it. The wait outlasts the health probe.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a.sources.config.Sources = []customsource.SourceConfig{{Name: "bridge", Type: "http", Endpoint: "http://" + l.Addr().String() + "/resolve"}}
	l.Close()
	until := func(what string, done func() bool) {
		t.Helper()
		limit := time.After(30 * time.Second)
		for !done() {
			select {
			case fn := <-posts:
				fn()
			case <-limit:
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
	a.requestBridgeStart()
	until("the bridge preview", func() bool { return a.bridge.confirm })
	if !a.bridge.confirm || len(a.bridge.pendingSHA) != 64 || a.bridge.pendingPath != fakeBin {
		t.Fatalf("unexpected confirm state: confirm=%t shaLen=%d path=%q", a.bridge.confirm, len(a.bridge.pendingSHA), a.bridge.pendingPath)
	}

	// Tamper with binary after confirmation dialog opened.
	if err := os.WriteFile(fakeBin, []byte("tampered-bridge-bytes"), 0700); err != nil {
		t.Fatal(err)
	}
	a.startManagedBridgeConfirmed()
	until("the confirmed bridge", func() bool { return !a.bridge.starting })
	if a.bridge.starting || a.bridge.status != bridgeError || a.settings.BridgeSHA256 != "" {
		t.Fatalf("tampered bridge was not rejected: starting=%t status=%d savedSHA=%q", a.bridge.starting, a.bridge.status, a.settings.BridgeSHA256)
	}

	// Auto-start must also refuse when saved hash does not match current file.
	a.settings.BridgeSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	a.settings.BridgeAutoStart = true
	a.maybeAutoStartBridge()
	until("the automatic bridge", func() bool { return !a.bridge.starting })
	if a.bridge.starting || a.bridge.status != bridgeError || a.settings.BridgeAutoStart {
		t.Fatalf("auto-start did not reject mismatched hash: starting=%t status=%d autoStart=%t", a.bridge.starting, a.bridge.status, a.settings.BridgeAutoStart)
	}
}

func TestRepairGroup4CloudPublicBaseValidation(t *testing.T) {
	if got, err := validateCloudPublicBase(""); err != nil || got != "" {
		t.Fatalf("empty base failed: %q %v", got, err)
	}
	if got, err := validateCloudPublicBase("https://music.example.com/"); err != nil || got != "https://music.example.com" {
		t.Fatalf("valid https base failed: %q %v", got, err)
	}
	if got, err := validateCloudPublicBase("http://127.0.0.1:19763"); err != nil || got != "http://127.0.0.1:19763" {
		t.Fatalf("loopback http base failed: %q %v", got, err)
	}
	if _, err := validateCloudPublicBase("http://music.example.com"); err == nil {
		t.Fatal("insecure remote http base was accepted")
	}
}
