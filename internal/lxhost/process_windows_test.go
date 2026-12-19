package lxhost

import (
	"context"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

func processStartProbe(t *testing.T, ctx context.Context, cmd string) (*workerProcess, processProbe) {
	t.Helper()
	p, e := startWorker(ctx)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := p.Close(); e != nil {
			t.Error(e)
		}
	})
	if _, e = io.WriteString(p.In, cmd+"\n"); e != nil {
		t.Fatal(e)
	}
	var got processProbe
	if e = json.NewDecoder(p.Out).Decode(&got); e != nil {
		t.Fatal("worker did not respond", e)
	}
	if got.PID == os.Getpid() || got.PID == 0 || !got.CorrectArgs || got.Inherited || !strings.EqualFold(got.Dir, p.dir) {
		t.Fatal("unexpected worker identity or environment")
	}
	return p, got
}

func TestWorkerProcessIsolation(t *testing.T) {
	t.Setenv("CLOUDY_IPC_TEST", "must-not-be-inherited")
	// An unrelated, explicitly inheritable parent handle must still be absent.
	read, write, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	defer read.Close()
	defer write.Close()
	if e = windows.SetHandleInformation(windows.Handle(write.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); e != nil {
		t.Fatal(e)
	}
	p, probe := processStartProbe(t, t.Context(), "!wait")
	write.Close()
	eof := make(chan error, 1)
	go func() { _, err := read.Read(make([]byte, 1)); eof <- err }()
	select {
	case err := <-eof:
		if !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("unrelated handle inherited by worker")
	}
	var lim windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if e := windows.QueryInformationJobObject(p.job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), uint32(unsafe.Sizeof(lim)), nil); e != nil {
		t.Fatal(e)
	}
	info := lim.BasicLimitInformation
	const flags = windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_PROCESS_TIME | windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if info.ActiveProcessLimit != 1 || info.LimitFlags&flags != flags || info.PerProcessUserTimeLimit <= 0 || info.PerProcessUserTimeLimit > 80_000_000 || lim.JobMemoryLimit != 96<<20 || lim.ProcessMemoryLimit != 96<<20 {
		t.Fatal("missing worker job limits")
	}
	var ids struct {
		Assigned, Count uint32
		PID             [2]uintptr
	}
	if e := windows.QueryInformationJobObject(p.job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&ids)), uint32(unsafe.Sizeof(ids)), nil); e != nil {
		t.Fatal(e)
	}
	if ids.Count != 1 || int(ids.PID[0]) != probe.PID {
		t.Fatalf("worker %d outside single-process job: %+v", probe.PID, ids)
	}
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			if e := p.Close(); e != nil {
				t.Error(e)
			}
		})
	}
	group.Wait()
	if _, e := os.Stat(probe.Dir); !os.IsNotExist(e) {
		t.Fatal("worker directory retained")
	}
}

func TestWorkerProcessDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	_, probe := processStartProbe(t, ctx, "!wait")
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(probe.PID))
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(h)
	if event, e := windows.WaitForSingleObject(h, 4000); e != nil || event != windows.WAIT_OBJECT_0 || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatal("parent deadline not applied", e)
	}
}

func TestWorkerProcessCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	p, probe := processStartProbe(t, ctx, "!wait")
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(probe.PID))
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(h)
	blocked := make(chan error, 1)
	go func() { _, e := p.In.Write(make([]byte, 2<<20)); blocked <- e }()
	cancel()
	if event, e := windows.WaitForSingleObject(h, 3000); e != nil || event != windows.WAIT_OBJECT_0 {
		t.Fatal("worker survived cancellation")
	}
	select {
	case e := <-blocked:
		if e == nil {
			t.Fatal("unexpected successful write to cancelled process")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("writer remained blocked")
	}
	if q, e := startWorker(ctx); q != nil || !errors.Is(e, context.Canceled) {
		t.Fatal("started a cancelled worker")
	}
}

func TestWorkerProcessExit(t *testing.T) {
	p, _ := processStartProbe(t, t.Context(), "!info")
	if e := p.In.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e := io.Copy(io.Discard, p.Out); e != nil {
		t.Fatal(e)
	}
	if e := p.Close(); e != nil {
		t.Fatal(e)
	}
}
