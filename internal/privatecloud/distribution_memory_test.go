//go:build windows && !android

package privatecloud

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type memCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

var procGetProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

func processMemory(pid int) (workingSet, peakWorkingSet, privateBytes, peakPrivate uintptr) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, 0, 0, 0
	}
	defer windows.CloseHandle(h)
	var c memCounters
	c.cb = uint32(unsafe.Sizeof(c))
	r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb))
	if r == 0 {
		return 0, 0, 0, 0
	}
	return c.workingSetSize, c.peakWorkingSetSize, c.pagefileUsage, c.peakPagefileUsage
}

// TestDistributionAndSyncMemory is a short resource check against the real
// cloudyd executable: distribution (package metadata/download, bridge manifest
// list/download) runs concurrently with sync exchanges. It is skipped unless
// CLOUDYD_EXE points at a built cloudyd.exe.
func TestDistributionAndSyncMemory(t *testing.T) {
	exe := os.Getenv("CLOUDYD_EXE")
	if exe == "" {
		t.Skip("set CLOUDYD_EXE to a built cloudyd.exe to run the short memory check")
	}
	dir := t.TempDir()
	cmd := exec.Command(exe, "-dir", dir, "-invite", "-listen", "127.0.0.1:0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	if _, err := bufio.NewReader(stdout).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "invite.txt"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dev, err := Pair(ctx, strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}

	// Stage one signed source package.
	_, packKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := sourcepack.Sign([]byte(`{"format":1,"id":"memory-check","version":"1.0.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Memory","endpoint":"https://library.example/resolve"}}`), packKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "packages", "memory-check.cloudysource"), pkg, 0600); err != nil {
		t.Fatal(err)
	}

	// Stage one signed bridge manifest with an 8 MiB executable (fake bytes).
	_, bridgeKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	bin := make([]byte, 8<<20)
	for i := range bin {
		bin[i] = byte(i*13 + 5)
	}
	sum := sha256.Sum256(bin)
	sha := hex.EncodeToString(sum[:])
	manifestJSON, _ := json.Marshal(bridgecomponent.Manifest{
		Schema: 1, Component: bridgecomponent.Component, Version: "1.3.0", OS: "windows", Arch: "amd64",
		Protocol: bridgecomponent.Protocol, Size: int64(len(bin)), SHA256: sha, MinClient: "1.0.0",
	})
	signed, err := bridgecomponent.Sign(manifestJSON, bridgeKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "bridge"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bridge", sha+".exe"), bin, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bridge", "cloudy-sources-bridge-1.3.0-windows-amd64.cloudybridge"), signed, 0600); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var maxWS, maxPeakWS, maxPriv, maxPeakPriv uintptr
	var samples int
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				ws, pws, priv, ppriv := processMemory(cmd.Process.Pid)
				mu.Lock()
				maxWS, maxPeakWS = max(maxWS, ws), max(maxPeakWS, pws)
				maxPriv, maxPeakPriv = max(maxPriv, priv), max(maxPeakPriv, ppriv)
				if ws > 0 {
					samples++
				}
				mu.Unlock()
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()

	// Concurrent workers: sync exchanges + package/bridge distribution.
	var workers sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func(n int) {
			defer workers.Done()
			for j := 0; j < 6; j++ {
				if _, err := dev.Exchange(ctx, Batch{After: 0}); err != nil {
					errs <- fmt.Errorf("sync %d/%d: %w", n, j, err)
					return
				}
				if _, _, err := dev.ExchangeExtras(ctx, ExtrasBatch{}); err != nil {
					errs <- fmt.Errorf("extras %d/%d: %w", n, j, err)
					return
				}
			}
		}(i)
	}
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 6; j++ {
				infos, err := dev.PackageInfos(ctx)
				if err != nil || len(infos) != 1 {
					errs <- fmt.Errorf("package-info: %v %d", err, len(infos))
					return
				}
				if _, err := dev.Package(ctx, "memory-check"); err != nil {
					errs <- fmt.Errorf("package: %w", err)
					return
				}
			}
		}()
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		for j := 0; j < 3; j++ {
			items, err := dev.BridgeManifests(ctx)
			if err != nil || len(items) != 1 {
				errs <- fmt.Errorf("bridge list: %v %d", err, len(items))
				return
			}
			data, err := dev.BridgeBinary(ctx, sha)
			if err != nil || len(data) != len(bin) {
				errs <- fmt.Errorf("bridge download: %v %d", err, len(data))
				return
			}
		}
	}()
	workers.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	t.Logf("samples=%d maxWorkingSet=%d peakWorkingSet=%d maxPrivate=%d peakPrivate=%d limit=100000000 over=%v",
		samples, maxWS, maxPeakWS, maxPriv, maxPeakPriv, maxWS >= 100_000_000 || maxPeakWS >= 100_000_000 || maxPriv >= 100_000_000 || maxPeakPriv >= 100_000_000)
	if maxPeakWS >= 100_000_000 || maxPeakPriv >= 100_000_000 {
		t.Fatalf("cloudyd exceeded the 100000000 byte budget: working set peak %d, private peak %d", maxPeakWS, maxPeakPriv)
	}
}
