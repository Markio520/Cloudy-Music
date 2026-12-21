package automix

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if IsHelper(os.Args) && len(os.Args) >= 5 {
		switch os.Args[2] {
		case "sleep-helper":
			r := bufio.NewReader(os.Stdin)
			_, _, _ = readMessage(r)
			time.Sleep(30 * time.Second)
			os.Exit(0)
		case "echo-helper":
			r := bufio.NewReader(os.Stdin)
			w := bufio.NewWriter(os.Stdout)
			for {
				if _, _, err := readMessage(r); err != nil {
					os.Exit(0)
				}
				res := response{Grid: &Grid{Beats: []float64{0.5, 1.0}}}
				if err := writeMessage(w, res, nil); err != nil {
					os.Exit(1)
				}
			}
		}
	}
	os.Exit(m.Run())
}

func TestAnalyzerCancelKillThenWait(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := NewAnalyzer(exe, "sleep-helper", t.TempDir())
	defer a.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, err = a.Beats(ctx, []float32{0.1, 0.2})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	// After cancellation, helper state is cleanly torn down.
	a.mu.Lock()
	cmd := a.cmd
	a.mu.Unlock()
	if cmd != nil {
		t.Fatal("expected analyzer cmd cleared after cancel")
	}

	// Switch to echo-helper and ensure a fresh helper works cleanly.
	a.lib = "echo-helper"
	g, err := a.Beats(context.Background(), []float32{0.1, 0.2})
	if err != nil || len(g.Beats) != 2 {
		t.Fatalf("after cancel restart: grid=%+v err=%v", g, err)
	}
}

func TestWindowsJobObjectKillsHelperOnClose(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-only job object test")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, HelperFlag, "sleep-helper", t.TempDir(), "1")
	hide(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		in.Close()
		t.Fatal(err)
	}
	defer in.Close()

	job := attachJob(cmd.Process)
	if job == nil {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal("attachJob returned nil on Windows")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	// Closing the job handle alone (without calling cmd.Process.Kill) must kill the child.
	job.close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		cmd.Process.Kill()
		t.Fatal("child process survived closing Windows Job Object")
	}
}

func TestResamplerInvalidRatesSafe(t *testing.T) {
	for _, tc := range [][3]int{{0, 2, 22050}, {-44100, 2, 22050}, {44100, 2, 0}, {44100, 0, -1}} {
		r := NewResampler(tc[0], tc[1], tc[2])
		out := r.Push(nil, []float32{0.5, -0.5, 0.25, -0.25})
		if len(out) != 0 {
			t.Fatalf("NewResampler%v.Push returned %d samples, want 0", tc, len(out))
		}
	}
}

func TestWriteStemsRemovesTmpOnRenameError(t *testing.T) {
	dir := t.TempDir()
	// Make target path an existing non-empty directory so os.Rename fails.
	target := filepath.Join(dir, "occupied.stems")
	if err := os.MkdirAll(filepath.Join(target, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	var s [6][]float32
	for k := range s {
		s[k] = []float32{0.1, 0.2}
	}
	if err := writeStems(target, s, 2); err == nil {
		t.Fatal("expected writeStems error when target is a directory")
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("stale .tmp file left behind: err=%v", err)
	}
}

func TestDownloadNilProgressDoesNotPanic(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Must return context.Canceled without panicking on nil progress callback.
	_ = Download(ctx, t.TempDir(), nil)
}
