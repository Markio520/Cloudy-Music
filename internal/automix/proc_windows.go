package automix

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// lowerPriority runs the helper below normal priority, so that decoding
// and the interface always come first.
func lowerPriority() {
	const belowNormal = 0x4000 // BELOW_NORMAL_PRIORITY_CLASS
	k := syscall.NewLazyDLL("kernel32.dll")
	self, _, _ := k.NewProc("GetCurrentProcess").Call()
	k.NewProc("SetPriorityClass").Call(self, belowNormal)
}

// hide starts the helper with no console window.
func hide(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// helperJob holds a Windows Job Object configured with KILL_ON_JOB_CLOSE so
// the helper process cannot survive an abnormal exit of the parent process.
type helperJob struct {
	handle windows.Handle
}

func attachJob(p *os.Process) *helperJob {
	if p == nil {
		return nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		windows.CloseHandle(job)
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Pid))
	if err != nil {
		windows.CloseHandle(job)
		return nil
	}
	defer windows.CloseHandle(proc)
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		windows.CloseHandle(job)
		return nil
	}
	return &helperJob{handle: job}
}

func (j *helperJob) close() {
	if j == nil || j.handle == 0 {
		return
	}
	windows.CloseHandle(j.handle)
	j.handle = 0
}
