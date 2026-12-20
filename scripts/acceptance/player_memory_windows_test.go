package acceptance

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// This measures the desktop executable alone. Server budgets do not apply.
// PeakWorkingSetSize also covers process startup before the hello response.
func TestPlayerMemory(t *testing.T) {
	exe := os.Getenv("CLOUDY_TEST_MEMORY_PLAYER")
	if exe == "" {
		t.Skip("requires an isolated packaged player")
	}
	profile := t.TempDir()
	wav := silentWAV()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve" {
			fmt.Fprintf(w, `{"url":"http://%s/song.wav","format":"wav","size":%d,"durationMs":10000}`, r.Host, len(wav))
			return
		}
		if r.URL.Path == "/song.wav" {
			http.ServeContent(w, r, "song.wav", time.Time{}, bytes.NewReader(wav))
			return
		}
		id := requests.Add(1)
		fmt.Fprintf(w, `{"tracks":[{"id":%d,"title":"Fixture %d","artists":["Studio"],"durationMs":10000}]}`, id, id)
	}))
	defer server.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(os.MkdirAll(filepath.Join(profile, "app"), 0700))
	source := fmt.Sprintf(`{"version":1,"enabled":true,"sources":[{"name":"Fixture","type":"http","enabled":true,"endpoint":"%s/resolve","searchEndpoint":"%s/search"}]}`, server.URL, server.URL)
	check(os.WriteFile(filepath.Join(profile, "app", "custom-sources.json"), []byte(source), 0600))
	paths := make([]string, 32)
	for i := range paths {
		paths[i] = filepath.Join(profile, fmt.Sprintf("Sample %02d.wav", i))
		check(os.WriteFile(paths[i], wav, 0600))
	}
	for _, run := range []string{"fresh", "restart"} {
		start := time.Now()
		a := bootPackagedApp(t, exe, profile)
		hello := a.call("hello", nil)
		if hello.App == nil || !hello.App.Isolated || hello.App.PID != a.cmd.Process.Pid || hello.State.Volume != 0 {
			t.Fatal("player is not isolated and muted")
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(hello.App.PID))
		check(err)
		defer windows.CloseHandle(h)
		t.Logf("%s pid=%d hello=%v queue=%d", run, hello.App.PID, time.Since(start), hello.State.QueueCount)
		stage := func(phase string, fn func()) {
			t.Helper()
			var missing, n int
			var ws, private, peak uintptr
			var sum uint64
			var gap time.Duration
			cpu := func() time.Duration {
				var created, exited, kernel, user windows.Filetime
				check(windows.GetProcessTimes(h, &created, &exited, &kernel, &user))
				ticks := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
				return time.Duration(ticks(kernel)+ticks(user)) * 100
			}
			began, before := time.Now(), cpu()
			stop, done := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				tick := time.NewTicker(10 * time.Millisecond)
				defer tick.Stop()
				prev := began
				for {
					now := time.Now()
					gap = max(gap, now.Sub(prev))
					prev = now
					var c counters
					c.size = uint32(unsafe.Sizeof(c))
					ok, _, _ := getMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.size))
					if ok == 0 || c.ws == 0 || c.private == 0 {
						missing++
					} else {
						n++
						sum += uint64(c.ws)
						ws = max(ws, c.ws)
						private = max(private, c.private)
						peak = max(peak, c.peakWS)
					}
					select {
					case <-stop:
						return
					case <-tick.C:
					}
				}
			}()
			defer func() {
				close(stop)
				<-done
				t.Logf("%s %s elapsed=%v cpu=%v interval=10ms n=%d max_gap=%v missing=%d avg_ws=%d peak_ws=%d peak_private=%d os_lifetime_peak_ws=%d", run, phase, time.Since(began), cpu()-before, n, gap, missing, sum/uint64(max(1, n)), ws, private, peak)
				if n == 0 || missing != 0 {
					t.Error("missing memory samples")
				}
			}()
			fn()
		}
		stage("idle", func() { time.Sleep(3 * time.Second) })
		if run == "fresh" {
			stage("play", func() {
				a.call("play_files", map[string]any{"paths": paths})
				time.Sleep(3 * time.Second)
				s := a.call("state", nil).State
				if !s.Playing || s.PositionMS <= 0 || s.Volume != 0 || s.QueueCount != 32 {
					t.Fatal("muted playback failed")
				}
			})
			stage("skip_30", func() {
				for range 30 {
					a.call("next", nil)
					time.Sleep(70 * time.Millisecond)
				}
			})
			stage("queue_views_30", func() {
				for range 30 {
					a.call("open_queue", nil)
					time.Sleep(25 * time.Millisecond)
					a.call("close_now_playing", nil)
					time.Sleep(25 * time.Millisecond)
				}
			})
			stage("search_100", func() {
				for i := 1; i <= 100; i++ {
					s := a.call("search", map[string]any{"query": fmt.Sprintf("Fixture %d", i)}).State
					if len(s.SearchResults) == 0 {
						t.Fatalf("empty result #%d, http hits=%d", i, requests.Load())
					}
				}
			})
			a.call("pause", nil)
			stage("settle", func() { time.Sleep(5 * time.Second) })
		} else if hello.State.QueueCount != 32 {
			t.Error("queue not restored")
		}
		a.quit()
	}
}

// All Windows package tests synthesize the same 10 s stereo PCM fixture
// as live.mjs, even in a clean checkout without a previous desktop run.
func silentWAV() []byte {
	wav := make([]byte, 44+44100*4*10)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	copy(wav[36:], "data")
	for offset, value := range map[int]int{4: len(wav) - 8, 16: 16, 20: 1 | 2<<16, 24: 44100, 28: 176400, 32: 4 | 16<<16, 40: len(wav) - 44} {
		binary.LittleEndian.PutUint32(wav[offset:], uint32(value))
	}
	return wav
}

// TestContinuousQueue follows the real end events, without issuing next
// or seek. A decoded buffer alone cannot prove the output drained.
func TestContinuousQueue(t *testing.T) {
	exe := os.Getenv("CLOUDY_TEST_CONTINUOUS_PLAYER")
	if exe == "" {
		t.Skip("requires muted packaged player")
	}
	profile := t.TempDir()
	wav := silentWAV()
	paths := make([]string, 32)
	for i := range paths {
		paths[i] = filepath.Join(profile, fmt.Sprintf("静音样本 %02d.wav", i))
		if err := os.WriteFile(paths[i], wav, 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := bootPackagedApp(t, exe, profile)
	hello := a.call("hello", nil)
	if hello.App == nil || !hello.App.Isolated || hello.App.PID != a.cmd.Process.Pid || hello.State == nil || hello.State.Volume != 0 || hello.State.LastEnded != nil {
		t.Fatal("not an isolated muted profile")
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(hello.App.PID))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	a.call("set_play_mode", map[string]any{"args": map[string]any{"mode": "order"}})
	observeContinuousQueue(t, a, h, paths)
	a.quit()
}

func observeContinuousQueue(t *testing.T, a *packagedApp, h windows.Handle, paths []string) {
	start := time.Now()
	poll := queueClock{epoch: start}
	meter := startQueueMeter(start, func() (counters, bool) {
		var c counters
		c.size = uint32(unsafe.Sizeof(c))
		ok, _, _ := getMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.size))
		return c, ok != 0
	})
	ended := map[string]bool{}
	defer func() {
		m := meter.finish()
		t.Logf("queue_summary completions=%d elapsed=%v period=%v poll={%v} memory={%v} missing=%d sampled_peak_ws=%d lifetime_peak_ws=%d sampled_peak_private=%d", len(ended), time.Since(start), queuePeriod, poll.total, m.clock.total, m.missing, m.ws, m.lifetime, m.private)
		if m.clock.total.count == 0 || m.missing != 0 {
			t.Error("missing process sample")
		}
	}()
	const timeout = 25 * time.Second
	last := start
	resp, err := a.callUntil("play_files", map[string]any{"paths": paths}, last.Add(timeout))
	t.Logf("play_files_response=%v", time.Since(start))
	if err != nil || resp.Error != "" {
		t.Fatalf("play_files failed: %v %s", err, resp.Error)
	}
	tick := time.NewTicker(queuePeriod)
	defer tick.Stop()
	active, prior := "", ""
	for due := range tick.C {
		request := time.Now()
		resp, err := a.callUntil("state", nil, last.Add(timeout))
		now := time.Now()
		span := poll.record(due, request, now)
		if span.call > queuePeriod || span.gap > queuePeriod*2 || span.skipped > 0 || err != nil {
			t.Logf("delayed_poll after=%d start=%v end=%v rpc=%v start_gap=%v response_gap=%v late=%v skipped_ticks=%d", len(ended), span.start, span.end, span.call, span.gap, span.responseGap, span.late, span.skipped)
		}
		if err != nil || resp.Error != "" {
			t.Fatalf("state after %d completions: %v %s", len(ended), err, resp.Error)
		}
		if now.Sub(last) > timeout {
			t.Fatalf("stalled after %d completions, active=%q", len(ended), active)
		}
		st := resp.State
		if st == nil || st.Volume != 0 || st.QueueCount != len(paths) || st.PlaybackError != "" {
			t.Fatal("unexpected playback state")
		}
		if end := st.LastEnded; end != nil && end.ID != prior {
			if active == "" || end.ID != active || ended[end.ID] || now.Sub(last) < 9*time.Second {
				t.Fatalf("unexpected completion %+v, active=%q", end, active)
			}
			ended[end.ID] = true
			prior = end.ID
			// Completion is observed at response receipt, not the RPC start.
			m := meter.section()
			t.Logf("natural=%d id=%s elapsed=%v interval=%v samples=%d max_gap=%v lifetime_peak_ws=%d sampled_peak_private=%d poll_start=%v poll_end=%v rpc=%v poll={%v} memory={%v} missing=%d", len(ended), end.ID, now.Sub(start), now.Sub(last), m.clock.total.count, m.clock.total.maxGap, m.lifetime, m.private, span.start, span.end, span.call, poll.section, m.clock.section, m.missing)
			poll.section = queueStats{}
			if m.missing != 0 {
				t.Fatal("missing process sample")
			}
			last = now
			if len(ended) == len(paths) {
				return
			}
			active = ""
		}
		if st.Track != nil && st.Ready && st.Playing && st.PositionMS > 0 && st.Track.ID != prior {
			if active != "" && active != st.Track.ID {
				t.Fatal("track changed without natural end")
			}
			active = st.Track.ID
		}
	}
}
