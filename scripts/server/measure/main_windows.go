// Command measure launches an isolated service, controller and native manager.
// The private desktop is never switched to. A kill-on-close job contains all
// tested processes, including descendants. Run only with locally built binaries.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

var (
	user    = windows.NewLazySystemDLL("user32.dll")
	mem     = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	job     windows.Handle
	desktop uintptr
	name    = "CloudyTest" + cloud.ID()
	phase   atomic.Int32
	stages  = []string{"startup", "idle", "sync-ctl-backup", "manager", "after-close", "shutdown"}
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func ptr(s string) *uint16 { p, e := windows.UTF16PtrFromString(s); must(e); return p }
func launch(path string, args ...string) windows.ProcessInformation {
	si := windows.StartupInfo{Desktop: ptr(name)}
	si.Cb = uint32(unsafe.Sizeof(si))
	var p windows.ProcessInformation
	must(windows.CreateProcess(ptr(path), ptr(windows.ComposeCommandLine(append([]string{path}, args...))), nil, nil, false, windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED, nil, nil, &si, &p))
	defer windows.CloseHandle(p.Thread)
	if e := windows.AssignProcessToJobObject(job, p.Process); e != nil {
		windows.TerminateProcess(p.Process, 1)
		panic(e)
	}
	_, e := windows.ResumeThread(p.Thread)
	must(e)
	return p
}
func wait(p windows.ProcessInformation) {
	event, e := windows.WaitForSingleObject(p.Process, 15000)
	must(e)
	if event != windows.WAIT_OBJECT_0 {
		panic("process did not exit")
	}
	var exit uint32
	must(windows.GetExitCodeProcess(p.Process, &exit))
	if exit != 0 {
		panic(fmt.Sprintf("exit status %d", exit))
	}
}
func closeWindow(pid uint32) {
	found := false
	cb := windows.NewCallback(func(hwnd, arg uintptr) uintptr {
		var id uint32
		windows.GetWindowThreadProcessId(windows.HWND(hwnd), &id)
		visible, _, _ := user.NewProc("IsWindowVisible").Call(hwnd)
		if id == pid && visible != 0 {
			ok, _, e := user.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
			if ok == 0 {
				panic(e)
			}
			found = true
		}
		return 1
	})
	user.NewProc("EnumDesktopWindows").Call(desktop, cb, 0)
	if !found {
		panic("native manager window not visible on private desktop")
	}
}

type counters struct {
	Size, Faults                                                                          uint32
	PeakWS, WS, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, Private uintptr
}
type sample struct {
	AtUS        int64
	Stage       string
	Processes   []usage
	WS, Private uintptr
	Missing     int
}
type usage struct {
	PID         uint32
	WS, Private uintptr
}

// Reading the Go timer twice around delayed ticks can produce duplicate
// timestamps on Windows. Measure actual sample starts independently of the
// ticker. Never interpolate a missing point or advance a timestamp by hand.
type sampleClock struct {
	counter           *windows.LazyProc
	frequency, origin int64
}

func readCounter(proc *windows.LazyProc) int64 {
	var v int64
	ok, _, e := proc.Call(uintptr(unsafe.Pointer(&v)))
	if ok == 0 {
		panic(e)
	}
	return v
}

func newSampleClock() sampleClock {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	counter := kernel.NewProc("QueryPerformanceCounter")
	frequency := readCounter(kernel.NewProc("QueryPerformanceFrequency"))
	if frequency <= 0 {
		panic("invalid performance counter frequency")
	}
	return sampleClock{counter, frequency, readCounter(counter)}
}

func (c sampleClock) elapsedUS() int64 {
	ticks := readCounter(c.counter) - c.origin
	return ticks/c.frequency*1_000_000 + ticks%c.frequency*1_000_000/c.frequency
}

func measure(clock sampleClock) sample {
	s := sample{AtUS: clock.elapsedUS(), Stage: stages[phase.Load()]}
	var list struct {
		Assigned, Count uint32
		PID             [128]uintptr
	}
	must(windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil))
	for _, pid := range list.PID[:list.Count] {
		h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
		if e != nil {
			s.Missing++
			continue
		}
		var m counters
		m.Size = uint32(unsafe.Sizeof(m))
		ok, _, _ := mem.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Size))
		windows.CloseHandle(h)
		if ok == 0 {
			s.Missing++
			continue
		}
		s.Processes = append(s.Processes, usage{uint32(pid), m.WS, m.Private})
		s.WS += m.WS
		s.Private += m.Private
	}
	return s
}

type peak struct {
	Samples, Incomplete, MaxProcesses int
	WS, Private                       uintptr
}
type report struct {
	ServerPID, ManagerPID               uint32
	Unobserved                          []uint32
	WSBytes, PrivateBytes               uintptr
	WSWithinBudget, PrivateWithinBudget bool
	NoProcessSamples                    int
	Controllers                         []uint32
	Binaries                            map[string]string
	IntervalUS, MaxGapUS, ElapsedUS     int64
	SkippedTicks                        int64
	Peaks                               map[string]*peak
	Trace                               []sample
}

func record(done chan struct{}, r *report) {
	const interval = 10 * time.Millisecond
	r.IntervalUS = interval.Microseconds()
	r.Peaks = map[string]*peak{}
	clock := newSampleClock()
	start := time.Now()
	last := start
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			r.ElapsedUS = clock.elapsedUS()
			return
		case tick := <-ticker.C:
			r.SkippedTicks += max(0, int64((tick.Sub(last)+interval/2)/interval)-1)
			last = tick
			s := measure(clock)
			var prev int64
			if n := len(r.Trace); n > 0 {
				prev = r.Trace[n-1].AtUS
			}
			r.MaxGapUS = max(r.MaxGapUS, s.AtUS-prev)
			r.Trace = append(r.Trace, s)
			if r.Peaks[s.Stage] == nil {
				r.Peaks[s.Stage] = &peak{}
			}
			p := r.Peaks[s.Stage]
			p.Samples++
			if len(s.Processes) == 0 && s.Missing == 0 {
				r.NoProcessSamples++
			}
			if s.Missing != 0 {
				p.Incomplete++
			}
			p.MaxProcesses = max(p.MaxProcesses, len(s.Processes))
			p.WS = max(p.WS, s.WS)
			p.Private = max(p.Private, s.Private)
		}
	}
}

func main() {
	bin := flag.String("bin", "build/windows-candidate/Server", "server binary directory")
	out := flag.String("out", "build/windows-candidate/Performance/server.json", "trace")
	verify := flag.String("verify", "", "verify a saved trace against -bin without starting processes")
	flag.Parse()
	root, e := filepath.Abs(*bin)
	must(e)
	var r report
	r.Binaries = map[string]string{}
	for _, f := range []string{"cloudyd.exe", "cloudyd-ctl.exe", "Cloudy Server.exe"} {
		raw, e := os.ReadFile(filepath.Join(root, f))
		must(e)
		r.Binaries[f] = fmt.Sprintf("%x", sha256.Sum256(raw))
	}
	if *verify != "" {
		raw, e := os.ReadFile(*verify)
		must(e)
		var saved report
		must(json.Unmarshal(raw, &saved))
		for file, digest := range r.Binaries {
			if saved.Binaries[file] != digest {
				panic("trace does not describe this binary: " + file)
			}
		}
		must(checkTrace(&saved))
		fmt.Printf("verified %d samples and three executable hashes, WS=%d Private=%d gap=%dus skipped=%d empty=%d\n", len(saved.Trace), saved.WSBytes, saved.PrivateBytes, saved.MaxGapUS, saved.SkippedTicks, saved.NoProcessSamples)
		return
	}
	dir, e := os.MkdirTemp("", "Cloudy 隔离 ")
	must(e)
	defer os.RemoveAll(dir)
	desktop, _, e = user.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(ptr(name))), 0, 0, 0, 0x01ff, 0)
	if desktop == 0 {
		panic(e)
	}
	defer user.NewProc("CloseDesktop").Call(desktop)
	job, e = windows.CreateJobObject(nil, nil)
	must(e)
	defer windows.CloseHandle(job)
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	must(e)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	must(e)
	addr := l.Addr().String()
	l.Close()
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() { record(done, &r); close(finished) }()
	server := launch(filepath.Join(root, "cloudyd.exe"), "-dir", dir, "-listen", addr)
	r.ServerPID = server.ProcessId
	defer windows.CloseHandle(server.Process)
	for i := 0; ; i++ {
		if _, ok, e := cloud.CallLocalStatus(dir); ok && e == nil {
			break
		}
		if i > 150 {
			panic("service unavailable")
		}
		time.Sleep(50 * time.Millisecond)
	}
	phase.Store(1)
	time.Sleep(2 * time.Second)
	phase.Store(2)
	_, key, e := ed25519.GenerateKey(nil)
	must(e)
	pack, e := sourcepack.Sign([]byte(`{"format":1,"id":"memory-check","version":"1.0.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Memory","endpoint":"https://library.example/resolve"}}`), key)
	must(e)
	must(os.WriteFile(filepath.Join(dir, "packages", "memory-check.cloudysource"), pack, 0600))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	u, ok, e := cloud.LocalCreateUser(dir, "隔离用户")
	must(e)
	if !ok {
		panic("missing control")
	}
	var devices []cloud.Device
	for _, id := range []string{"admin", u.ID} {
		for range 2 {
			p, _, e := cloud.LocalInviteUser(dir, id)
			must(e)
			dev, e := cloud.Pair(ctx, p.Link)
			must(e)
			devices = append(devices, dev)
		}
	}
	var group sync.WaitGroup
	for _, d := range devices {
		group.Go(func() {
			var after int64
			for i := range 60 {
				if i%10 == 0 {
					_, e := d.Package(ctx, "memory-check")
					must(e)
				}
				b, e := d.Exchange(ctx, cloud.Batch{After: after, Changes: []cloud.Change{{ID: cloud.ID(), List: cloud.ID(), Name: "隔离歌单", Kind: "create"}}})
				must(e)
				after = b.After
				time.Sleep(25 * time.Millisecond)
			}
		})
	}
	for range 5 {
		time.Sleep(240 * time.Millisecond)
		ctl := launch(filepath.Join(root, "cloudyd-ctl.exe"), "-dir", dir, "-backup")
		r.Controllers = append(r.Controllers, ctl.ProcessId)
		wait(ctl)
		windows.CloseHandle(ctl.Process)
	}
	group.Wait()
	st, ok, e := cloud.CallLocalStatus(dir)
	must(e)
	if !ok || st.Changes != 240 || st.Devices != 4 || st.Backups != 5 {
		panic(fmt.Sprintf("unexpected status %d %d %d", st.Changes, st.Devices, st.Backups))
	}
	phase.Store(3)
	gui := launch(filepath.Join(root, "Cloudy Server.exe"), "-dir", dir)
	r.ManagerPID = gui.ProcessId
	defer windows.CloseHandle(gui.Process)
	time.Sleep(time.Second)
	for _, d := range devices {
		group.Go(func() {
			for range 10 {
				_, e := d.Exchange(ctx, cloud.Batch{})
				must(e)
				_, e = d.Package(ctx, "memory-check")
				must(e)
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
	for range 3 {
		time.Sleep(240 * time.Millisecond)
		_, ok, e := cloud.CallLocalBackup(dir, 0)
		must(e)
		if !ok {
			panic("manager backup failed")
		}
	}
	group.Wait()
	time.Sleep(time.Second)
	closeWindow(gui.ProcessId)
	wait(gui)
	phase.Store(4)
	time.Sleep(2 * time.Second)
	_, e = devices[0].Exchange(ctx, cloud.Batch{})
	must(e)
	phase.Store(5)
	ok, e = cloud.CallLocalShutdown(dir)
	must(e)
	if !ok {
		panic("missing service")
	}
	wait(server)
	close(done)
	<-finished
	seen := map[uint32]bool{}
	for _, s := range r.Trace {
		r.WSBytes = max(r.WSBytes, s.WS)
		r.PrivateBytes = max(r.PrivateBytes, s.Private)
		for _, p := range s.Processes {
			seen[p.PID] = true
		}
	}
	for _, id := range append([]uint32{r.ServerPID, r.ManagerPID}, r.Controllers...) {
		if !seen[id] {
			r.Unobserved = append(r.Unobserved, id)
		}
	}
	r.WSWithinBudget = r.WSBytes <= 100_000_000
	r.PrivateWithinBudget = r.PrivateBytes <= 100_000_000
	data, e := json.Marshal(r)
	must(e)
	must(os.MkdirAll(filepath.Dir(*out), 0700))
	must(os.WriteFile(*out, data, 0600))
	must(checkTrace(&r))
	r.Trace = nil
	summary, e := json.Marshal(r)
	must(e)
	fmt.Println(string(summary))
	if !r.WSWithinBudget || !r.PrivateWithinBudget || len(r.Unobserved) > 0 {
		panic("memory budget exceeded or test process not sampled; see trace")
	}
}
