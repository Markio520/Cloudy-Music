package serverui

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	lowDiskSpaceBytes  uint64 = 100 << 20 // 100 MiB warning threshold
	alertScanMaxBytes  int64  = 16 << 10  // 16 KiB bounded tail scan for overview badge
	processStillActive        = 259       // Win32 STILL_ACTIVE
)

var (
	errDirPreflight          = errors.New("dir preflight failed")
	psapiDLL                 = windows.NewLazySystemDLL("psapi.dll")
	procGetProcessMemoryInfo = psapiDLL.NewProc("GetProcessMemoryInfo")
)

type processMemoryCountersEx struct {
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
	privateUsage               uintptr
}

type controlPIDRecord struct {
	PID int `json:"pid"`
}

func existingAncestorDir(dir string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		return "", errors.New("empty path")
	}
	if !localPath(cleaned) {
		return "", errors.New("not a local path")
	}
	cur := cleaned
	for {
		info, err := os.Stat(cur)
		if err == nil {
			if !info.IsDir() {
				return "", errors.New("target is not a directory")
			}
			return cur, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		cur = parent
	}
}

func queryFreeDiskSpace(dir string) (uint64, bool) {
	target, err := existingAncestorDir(dir)
	if err != nil {
		return 0, false
	}
	ptr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return 0, false
	}
	var freeAvail, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeAvail, &total, &totalFree); err != nil {
		return 0, false
	}
	return freeAvail, true
}

type dirPreflightError struct {
	msg string
}

func (e dirPreflightError) Error() string { return e.msg }
func (e dirPreflightError) Unwrap() error { return errDirPreflight }

// checkDirectoryWritableAndSpace verifies that dir (or its nearest existing
// ancestor when dir has not been created yet) can be written to and queries
// caller-available free disk space without creating dir itself.
func checkDirectoryWritableAndSpace(dir string) (uint64, error) {
	unwritableErr := dirPreflightError{
		msg: "无法写入所选数据目录（路径不可用或缺少写入权限）。原目录及已有数据保持不变。请选择其他有写入权限的本机专用目录，或检查磁盘与文件夹权限后重试。",
	}
	probeDir, err := existingAncestorDir(dir)
	if err != nil {
		return 0, unwritableErr
	}
	f, err := os.CreateTemp(probeDir, ".cloudy-probe-*")
	if err != nil {
		return 0, unwritableErr
	}
	probePath := f.Name()
	_, writeErr := f.Write([]byte("ok"))
	closeErr := f.Close()
	_ = os.Remove(probePath)
	if writeErr != nil || closeErr != nil {
		return 0, unwritableErr
	}
	freeBytes, ok := queryFreeDiskSpace(probeDir)
	if !ok {
		return 0, unwritableErr
	}
	return freeBytes, nil
}

func readControlPID(dir string) (int, bool) {
	if dir == "" {
		return 0, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "control.json"))
	if err != nil {
		return 0, false
	}
	var rec controlPIDRecord
	if json.Unmarshal(raw, &rec) != nil || rec.PID <= 0 {
		return 0, false
	}
	return rec.PID, true
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return true
		}
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	return code == processStillActive
}

// isDaemon reports whether pid runs cloudyd. A process that cannot be asked
// counts as one, so nothing running is ever mistaken for a leftover.
func isDaemon(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return true
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return true
	}
	return strings.EqualFold(filepath.Base(windows.UTF16ToString(buf[:n])), "cloudyd.exe")
}

func queryDaemonMemory(dir string) (workingSet uint64, privateBytes uint64, ok bool) {
	pid, found := readControlPID(dir)
	if !found {
		return 0, 0, false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, 0, false
	}
	defer windows.CloseHandle(h)
	var pmc processMemoryCountersEx
	pmc.cb = uint32(unsafe.Sizeof(pmc))
	r1, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&pmc)),
		uintptr(pmc.cb),
	)
	if r1 == 0 {
		return 0, 0, false
	}
	return uint64(pmc.workingSetSize), uint64(pmc.privateUsage), true
}

// alertWindow is how long a logged problem stays on the overview.
const alertWindow = 7 * 24 * time.Hour

func countRecentLogAlerts(dir string) (errCount, warnCount int) {
	if dir == "" {
		return 0, 0
	}
	f, err := os.Open(filepath.Join(dir, "logs", "cloudyd.log"))
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return 0, 0
	}
	skippedPartial := false
	if info.Size() > alertScanMaxBytes {
		if _, err := f.Seek(info.Size()-alertScanMaxBytes, io.SeekStart); err != nil {
			return 0, 0
		}
		skippedPartial = true
	}
	oldest, recent := time.Now().Add(-alertWindow), true
	sc := bufio.NewScanner(io.LimitReader(f, alertScanMaxBytes))
	for sc.Scan() {
		if skippedPartial {
			skippedPartial = false
			continue
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// A line without a time belongs to the entry above it.
		stamp, _, _ := strings.Cut(line, " ")
		if at, err := time.Parse(time.RFC3339, stamp); err == nil {
			recent = at.After(oldest)
		}
		if !recent {
			continue
		}
		upper := strings.ToUpper(line)
		if strings.Contains(upper, "ERR") || strings.Contains(upper, "FAIL") || strings.Contains(upper, "PANIC") || strings.Contains(upper, "FATAL") {
			errCount++
		} else if strings.Contains(upper, "WARN") || strings.Contains(upper, "DENY") || strings.Contains(upper, "REJECT") || strings.Contains(upper, "LIMIT") {
			warnCount++
		}
	}
	return errCount, warnCount
}
