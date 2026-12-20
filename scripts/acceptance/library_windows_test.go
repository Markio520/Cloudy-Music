package acceptance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Run the packaged UI route against only synthetic folders in an isolated profile.
func TestPackagedLargeLibrary(t *testing.T) {
	exe := os.Getenv("CLOUDY_TEST_LIBRARY_PLAYER")
	if exe == "" {
		t.Skip("requires packaged Windows player")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root, profile := t.TempDir(), t.TempDir()
	dir, parked := filepath.Join(root, "Music"), filepath.Join(root, "offline")
	check(os.Mkdir(dir, 0700))
	data, err := os.ReadFile(filepath.Join("..", "..", "internal", "player", "testdata", "seek.flac"))
	check(err)
	// Both sizes exercise the same cold, warm, disconnected and live paths.
	// Each album stays below the NTFS hard-link limit.
	albums := 20
	switch os.Getenv("CLOUDY_TEST_LIBRARY_PATHS") {
	case "", "5000":
	case "100000":
		albums = 400
	default:
		t.Fatal("CLOUDY_TEST_LIBRARY_PATHS must be 5000 or 100000")
	}
	t.Logf("synthetic library: %d paths, %d albums, 250 names per copy", albums*250, albums)
	expected := make(map[string]bool, albums*250)
	for album := range albums {
		folder := filepath.Join(dir, fmt.Sprintf("Test 专辑 %02d", album))
		check(os.Mkdir(folder, 0700))
		first := filepath.Join(folder, "000.flac")
		check(os.WriteFile(first, data, 0600))
		expected[first] = true
		for n := 1; n < 250; n++ {
			path := filepath.Join(folder, fmt.Sprintf("%03d.flac", n))
			check(os.Link(first, path))
			expected[path] = true
		}
	}
	appDir := filepath.Join(profile, "app")
	check(os.Mkdir(appDir, 0700))
	cfg, err := json.Marshal(map[string]any{"motion": "off", "volume": 0, "localFolders": []string{dir}})
	check(err)
	check(os.WriteFile(filepath.Join(appDir, "settings.json"), cfg, 0600))
	index := filepath.Join(appDir, "local-music.json")
	var last time.Time
	for _, phase := range []string{"fresh", "restart", "offline", "reconnected"} {
		switch phase {
		case "offline":
			check(os.Rename(dir, parked))
		case "reconnected":
			check(os.Rename(parked, dir))
			old := filepath.Join(dir, "替换曲目.flac")
			next := filepath.Join(dir, "重连曲目.flac")
			check(os.Rename(old, next))
			delete(expected, old)
			expected[next] = true
		}
		if phase == "restart" {
			old := filepath.Join(dir, "Test 专辑 01", "005.flac")
			next := filepath.Join(dir, "替换曲目.flac")
			check(os.Rename(old, next))
			delete(expected, old)
			expected[next] = true
		}
		start := time.Now()
		a := bootPackagedApp(t, exe, profile)
		hello := a.call("hello", nil)
		if hello.App == nil || hello.App.PID != a.cmd.Process.Pid || !hello.App.Isolated || hello.State == nil || hello.State.Volume != 0 {
			t.Fatal("expected isolated muted player")
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(hello.App.PID))
		check(err)
		defer windows.CloseHandle(h)
		ready := time.Since(start)
		a.call("navigate", map[string]any{"page": "local"})
		var peakWS, peakPrivate uintptr
		var samples int
		var gap time.Duration
		prev := time.Now()
		for {
			now := time.Now()
			gap = max(gap, now.Sub(prev))
			prev = now
			var c counters
			c.size = uint32(unsafe.Sizeof(c))
			if ok, _, _ := getMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.size)); ok == 0 || c.ws == 0 || c.private == 0 {
				t.Fatal("memory sample unavailable")
			}
			peakWS = max(peakWS, c.peakWS)
			peakPrivate = max(peakPrivate, c.private)
			samples++
			if f, e := os.Stat(index); e == nil && f.ModTime().After(last) {
				last = f.ModTime()
				t.Logf("%s hello=%v index_ready=%v index_bytes=%d samples=%d max_gap=%v lifetime_peak_ws=%d sampled_peak_private=%d", phase, ready, now.Sub(start), f.Size(), samples, gap, peakWS, peakPrivate)
				break
			}
			if now.Sub(start) > 90*time.Second {
				t.Fatal("library scan timeout")
			}
			time.Sleep(10 * time.Millisecond)
		}
		b, err := os.ReadFile(index)
		check(err)
		var rows []struct{ Path string }
		check(json.Unmarshal(b, &rows))
		seen := map[string]bool{}
		for _, row := range rows {
			if !expected[row.Path] || seen[row.Path] {
				t.Fatal("unexpected or repeated index path")
			}
			seen[row.Path] = true
		}
		if len(seen) != len(expected) {
			t.Fatalf("indexed %d, want %d", len(seen), len(expected))
		}
		if s := a.call("state", nil).State; s == nil || s.Volume != 0 || s.Playing {
			t.Fatal("unexpected playback")
		}
		t.Logf("%s verified %d unique index paths, muted", phase, len(seen))
		if phase == "reconnected" {
			// Do not trigger a manual refresh. Exercise the real notification
			// path twice, so a watcher lost during its own rescan is detected.
			for _, name := range []string{"新增甲.flac", "新增乙.flac"} {
				path := filepath.Join(dir, name)
				check(os.WriteFile(path, data, 0600))
				expected[path] = true
				changed := time.Now()
				for {
					if f, e := os.Stat(index); e == nil && f.ModTime().After(last) {
						b, e := os.ReadFile(index)
						check(e)
						rows = nil
						check(json.Unmarshal(b, &rows))
						seen = map[string]bool{}
						for _, row := range rows {
							if !expected[row.Path] || seen[row.Path] {
								t.Fatal("unexpected live index entry")
							}
							seen[row.Path] = true
						}
						last = f.ModTime()
						if len(seen) == len(expected) {
							break
						}
					}
					if time.Since(changed) > 30*time.Second {
						t.Fatalf("live watcher did not index file %d", len(expected))
					}
					time.Sleep(50 * time.Millisecond)
				}
				t.Logf("automatic refresh after reconnect paths=%d delay=%v", len(expected), time.Since(changed))
			}
		}
		a.quit()
	}
}
