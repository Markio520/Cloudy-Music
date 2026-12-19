package acceptance

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getMemory = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

// PROCESS_MEMORY_COUNTERS_EX: PrivateUsage is private committed memory, in bytes.
type counters struct {
	size, faults                                                                          uint32
	peakWS, ws, peakPaged, paged, peakNonPaged, nonPaged, pagefile, peakPagefile, private uintptr
}

type serviceProcess struct {
	cmd     *exec.Cmd
	h       windows.Handle
	role    string
	samples int
}

type meter struct {
	sync.Mutex
	t                     *testing.T
	csv                   *bufio.Writer
	active                []*serviceProcess
	phase                 string
	peakWS, peakPrivate   uintptr
	bad, samples, triples int
}

func newMeter(t *testing.T, path string) *meter {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("cannot create sampling output")
	}
	m := &meter{t: t, csv: bufio.NewWriter(f), phase: "start"}
	fmt.Fprintln(m.csv, "utc,phase,ws_bytes,private_bytes,missing,processes_role:pid:ws:private")
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				m.Lock()
				m.sample()
				m.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		for _, p := range m.active {
			p.cmd.Process.Kill()
			p.cmd.Wait()
			windows.CloseHandle(p.h)
		}
		if m.csv.Flush() != nil || f.Close() != nil {
			t.Error("cannot write samples")
		}
		t.Logf("samples=%d three_process_samples=%d missing=%d peak_ws=%d peak_private=%d limit=100000000", m.samples, m.triples, m.bad, m.peakWS, m.peakPrivate)
		if m.bad != 0 || m.triples == 0 || max(m.peakWS, m.peakPrivate) > 100000000 {
			t.Error("memory evidence failed")
		}
	})
	return m
}

func (m *meter) stage(name string) {
	m.Lock()
	defer m.Unlock()
	m.phase = name
}

func (m *meter) start(role string, cmd *exec.Cmd) *serviceProcess {
	m.Lock()
	defer m.Unlock()
	if cmd.Start() != nil {
		m.t.Fatal("cannot start", role)
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ|windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		m.t.Fatal("cannot monitor", role)
	}
	p := &serviceProcess{cmd: cmd, h: h, role: role}
	m.active = append(m.active, p)
	m.sample()
	return p
}

func (m *meter) wait(p *serviceProcess) error {
	err := p.cmd.Wait()
	m.Lock()
	defer m.Unlock()
	for i, v := range m.active {
		if v == p {
			m.active = append(m.active[:i], m.active[i+1:]...)
			break
		}
	}
	windows.CloseHandle(p.h)
	if p.samples == 0 {
		m.t.Error("no samples for", p.role)
	}
	return err
}

func (m *meter) sample() {
	var ws, priv uintptr
	var missing, live int
	var rows string
	now := time.Now().UTC()
	for _, p := range m.active {
		if state, _ := windows.WaitForSingleObject(p.h, 0); state == windows.WAIT_OBJECT_0 {
			continue
		}
		var c counters
		c.size = uint32(unsafe.Sizeof(c))
		ok, _, _ := getMemory.Call(uintptr(p.h), uintptr(unsafe.Pointer(&c)), uintptr(c.size))
		if ok == 0 || c.ws == 0 || c.private == 0 {
			if state, _ := windows.WaitForSingleObject(p.h, 0); state == windows.WAIT_OBJECT_0 {
				continue
			}
			missing++
			rows += fmt.Sprintf("%s:%d:NA:NA|", p.role, p.cmd.Process.Pid)
			continue
		}
		p.samples++
		live++
		ws += c.ws
		priv += c.private
		rows += fmt.Sprintf("%s:%d:%d:%d|", p.role, p.cmd.Process.Pid, c.ws, c.private)
	}
	if rows == "" {
		return
	}
	fmt.Fprintf(m.csv, "%s,%s,%d,%d,%d,%s\n", now.Format(time.RFC3339Nano), m.phase, ws, priv, missing, rows[:len(rows)-1])
	m.bad += missing
	if missing != 0 {
		return
	}
	m.samples++
	if live == 3 && m.phase == "load" {
		m.triples++
	}
	m.peakWS = max(m.peakWS, ws)
	m.peakPrivate = max(m.peakPrivate, priv)
}
