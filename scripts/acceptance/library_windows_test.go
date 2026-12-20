package acceptance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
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
		readMemory := func() (counters, bool) {
			var c counters
			c.size = uint32(unsafe.Sizeof(c))
			ok, _, _ := getMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.size))
			return c, ok != 0 && c.ws != 0 && c.private != 0
		}
		var peakWS, peakPrivate uintptr
		var samples int
		var gap time.Duration
		prev := time.Now()
		reader := libraryIndexReader{path: index, deadline: start.Add(90 * time.Second)}
		snapshot, err := reader.wait(last, 10*time.Millisecond, func(now time.Time) {
			gap = max(gap, now.Sub(prev))
			prev = now
			c, ok := readMemory()
			if !ok {
				t.Fatal("memory sample unavailable")
			}
			peakWS = max(peakWS, c.peakWS)
			peakPrivate = max(peakPrivate, c.private)
			samples++
		})
		if err != nil {
			t.Fatalf("%s library scan sharing_retries=%d: %v", phase, reader.sharingRetries, err)
		}
		last = snapshot.modified
		t.Logf("%s hello=%v index_ready=%v index_bytes=%d samples=%d max_gap=%v lifetime_peak_ws=%d sampled_peak_private=%d sharing_retries=%d", phase, ready, prev.Sub(start), len(snapshot.data), samples, gap, peakWS, peakPrivate, reader.sharingRetries)
		rows, err := snapshot.rows()
		check(err)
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
			watchOne := func(name string) {
				t.Helper()
				paths := len(expected) + 1
				changed := time.Now()
				watcher := libraryIndexReader{path: index}
				finish := startLibraryWatcherMeter(readMemory)
				delay := time.Duration(-1)
				defer func() {
					m := finish()
					// Keep the existing success line parseable. Failed refreshes
					// still emit diagnostics but never claim a completed scan.
					label := "automatic refresh after reconnect"
					if delay < 0 {
						delay = time.Since(changed)
						label = "incomplete refresh after reconnect"
					}
					t.Logf("%s paths=%d delay=%v samples=%d max_gap=%v lifetime_peak_ws=%d sampled_peak_private=%d missing=%d interval=%v sharing_retries=%d", label, paths, delay, m.samples, m.gap, m.lifetime, m.private, m.missing, libraryWatcherPeriod, watcher.sharingRetries)
					if m.samples == 0 || m.missing != 0 {
						t.Errorf("watcher memory samples unavailable: paths=%d missing=%d", paths, m.missing)
					}
				}()
				path := filepath.Join(dir, name)
				check(os.WriteFile(path, data, 0600))
				expected[path] = true
				changed = time.Now()
				watcher.deadline = changed.Add(30 * time.Second)
				for {
					next, e := watcher.wait(last, 50*time.Millisecond, nil)
					if e != nil {
						t.Fatalf("live watcher did not index file %d: %v", len(expected), e)
					}
					rows, e := next.rows()
					check(e)
					seen = map[string]bool{}
					for _, row := range rows {
						if !expected[row.Path] || seen[row.Path] {
							t.Fatal("unexpected live index entry")
						}
						seen[row.Path] = true
					}
					last = next.modified
					if time.Now().After(watcher.deadline) {
						t.Fatalf("live watcher did not index file %d", len(expected))
					}
					if len(seen) == len(expected) {
						break
					}
				}
				delay = time.Since(changed)
			}
			for _, name := range []string{"新增甲.flac", "新增乙.flac"} {
				watchOne(name)
			}
		}
		a.quit()
	}
}

const libraryWatcherPeriod = 10 * time.Millisecond

type libraryWatcherMemory struct {
	samples, missing  int
	gap               time.Duration
	lifetime, private uintptr
}

// Sample separately from the 50 ms file polls and potentially slow index
// decoding. Bracket each mutation with a sample and join before app shutdown.
func startLibraryWatcherMeter(read func() (counters, bool)) func() libraryWatcherMemory {
	var m libraryWatcherMemory
	var previous time.Time
	sample := func() {
		now := time.Now()
		if !previous.IsZero() {
			m.gap = max(m.gap, now.Sub(previous))
		}
		previous = now
		c, ok := read()
		if !ok {
			m.missing++
			return
		}
		m.samples++
		m.lifetime = max(m.lifetime, c.peakWS)
		m.private = max(m.private, c.private)
	}
	sample()
	stop, done := make(chan struct{}), make(chan struct{})
	tick := time.NewTicker(libraryWatcherPeriod)
	go func() {
		defer close(done)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				sample()
			}
		}
	}()
	return func() libraryWatcherMemory {
		close(stop)
		<-done
		sample()
		return m
	}
}

func TestLibraryWatcherMeter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := 0
		finish := startLibraryWatcherMeter(func() (counters, bool) {
			n++
			switch n {
			case 2:
				return counters{peakWS: 50, private: 100}, true
			case 3:
				return counters{}, false
			default:
				return counters{peakWS: uintptr(20 * n), private: 40}, true
			}
		})
		time.Sleep(25 * time.Millisecond)
		got := finish()
		want := libraryWatcherMemory{samples: 3, missing: 1, gap: libraryWatcherPeriod, lifetime: 80, private: 100}
		if got != want {
			t.Fatalf("watcher samples: got %+v want %+v", got, want)
		}
		time.Sleep(time.Second)
		if n != 4 {
			t.Fatal("sampler still active after return")
		}
	})
}

// Allow other handles to read, write and rename the open file. Windows
// can still reject replacing an open destination, so keep this handle short.
func openLibraryIndex(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open index", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

type libraryIndexSnapshot struct {
	modified time.Time
	data     []byte
}

func (s libraryIndexSnapshot) rows() ([]struct{ Path string }, error) {
	var rows []struct{ Path string }
	if err := json.Unmarshal(s.data, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, errors.New("index must be an array")
	}
	return rows, nil
}

func libraryIndexAfter(path string, last time.Time) (snap libraryIndexSnapshot, err error) {
	// A stale timestamp is only a polling hint. Avoid opening every old
	// generation for data access while the player is about to replace it.
	if !last.IsZero() {
		hint, e := os.Stat(path)
		if e != nil || !hint.ModTime().After(last) {
			return snap, e
		}
	}
	f, err := openLibraryIndex(path)
	if err != nil {
		// The first cold scan has not published its file yet.
		if last.IsZero() && errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return snap, nil
		}
		return snap, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	info, err := f.Stat()
	if err != nil || !info.ModTime().After(last) {
		return snap, err
	}
	snap.modified = info.ModTime()
	snap.data = make([]byte, info.Size())
	_, err = io.ReadFull(f, snap.data)
	return snap, err
}

type libraryIndexReader struct {
	path           string
	deadline       time.Time
	sharingRetries int
}

// Reuse one absolute deadline across intermediate watcher snapshots.
func (r *libraryIndexReader) wait(last time.Time, interval time.Duration, before func(time.Time)) (libraryIndexSnapshot, error) {
	for time.Now().Before(r.deadline) {
		if before != nil {
			before(time.Now())
		}
		next, err := libraryIndexAfter(r.path, last)
		wait := interval
		switch {
		case errors.Is(err, windows.ERROR_SHARING_VIOLATION):
			r.sharingRetries++
			wait = min(wait, 10*time.Millisecond)
		case err != nil:
			return libraryIndexSnapshot{}, err
		case !next.modified.IsZero():
			if !time.Now().Before(r.deadline) {
				return libraryIndexSnapshot{}, os.ErrDeadlineExceeded
			}
			return next, nil
		}
		time.Sleep(min(wait, time.Until(r.deadline)))
	}
	return libraryIndexSnapshot{}, os.ErrDeadlineExceeded
}

func TestLibraryIndexSharedRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "曲库.json")
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const old = `[{"Path":"old"}]`
	const next = `[{"Path":"next"}]`
	write(path, old)
	stamp := time.Unix(1700000000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	f, err := openLibraryIndex(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatal("unexpected initial stamp", err)
	}
	write(path+".part", next)
	// The reader must permit a second writer and allow moving the open
	// generation aside. Moving a new file over an open target directly
	// can still be denied by Windows even with FILE_SHARE_DELETE.
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal("observer blocked writing", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".previous"); err != nil {
		t.Fatal("observer blocked moving the open generation", err)
	}
	if err := os.Rename(path+".part", path); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(f)
	if err != nil || string(raw) != old {
		t.Fatal("read changed generation", err)
	}
	snap, err := libraryIndexAfter(path, stamp)
	if err != nil || string(snap.data) != next {
		t.Fatal("missing replacement", err)
	}
}

func TestLibraryIndexSharingDeadline(t *testing.T) {
	for _, release := range []bool{true, false} {
		t.Run(fmt.Sprintf("release=%t", release), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "index.json")
			if err := os.WriteFile(path, []byte("[]"), 0600); err != nil {
				t.Fatal(err)
			}
			name, err := windows.UTF16PtrFromString(path)
			if err != nil {
				t.Fatal(err)
			}
			h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if h != windows.InvalidHandle {
					windows.CloseHandle(h)
				}
			}()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				reader := libraryIndexReader{path: path, deadline: start.Add(25 * time.Millisecond)}
				snap, err := reader.wait(time.Time{}, 50*time.Millisecond, func(time.Time) {
					if release && reader.sharingRetries == 1 {
						if err := windows.CloseHandle(h); err != nil {
							t.Fatal(err)
						}
						h = windows.InvalidHandle
					}
				})
				if release {
					if err != nil || reader.sharingRetries != 1 || string(snap.data) != "[]" || time.Since(start) != 10*time.Millisecond {
						t.Fatal("transient sharing failure", reader.sharingRetries, err)
					}
				} else if !errors.Is(err, os.ErrDeadlineExceeded) || reader.sharingRetries != 3 || !time.Now().Equal(reader.deadline) {
					t.Fatal("exclusive handle evaded deadline", reader.sharingRetries, err)
				}
			})
		})
	}
}

func TestLibraryIndexBadInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.json")
	if snap, err := libraryIndexAfter(path, time.Time{}); err != nil || !snap.modified.IsZero() {
		t.Fatal("cold scan should wait for first file", err)
	}
	badPath := libraryIndexReader{path: filepath.Dir(path), deadline: time.Now().Add(time.Second)}
	if _, err := badPath.wait(time.Time{}, time.Millisecond, nil); err == nil || errors.Is(err, os.ErrDeadlineExceeded) || badPath.sharingRetries != 0 {
		t.Fatal("non-sharing open error should fail immediately", err)
	}
	reader := libraryIndexReader{path: path, deadline: time.Now().Add(5 * time.Second)}
	if _, err := reader.wait(time.Unix(1, 0), time.Millisecond, nil); !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || reader.sharingRetries != 0 {
		t.Fatal("missing existing index retried", err)
	}
	for _, bad := range []string{"", "null", "[{"} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		snap, err := reader.wait(time.Time{}, time.Millisecond, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := snap.rows(); err == nil {
			t.Fatal("accepted invalid index")
		}
	}
}
