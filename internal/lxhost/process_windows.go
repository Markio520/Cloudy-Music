package lxhost

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	workerMemory   = 96 << 20
	workerCPU      = 4 * time.Second
	workerLifetime = 8 * time.Second
	// PROC_THREAD_ATTRIBUTE_JOB_LIST, ProcThreadAttributeValue(13,FALSE,TRUE,FALSE).
	// Windows 10+ assigns the job at process creation, before any Go initializers.
	jobListAttribute = 0x0002000d
)

type workerProcess struct {
	In           io.WriteCloser
	Out          io.ReadCloser
	dir          string
	job, process windows.Handle
	once         sync.Once
	err          error
	cancel       context.CancelFunc
}

func (p *workerProcess) Close() error {
	p.once.Do(func() {
		p.cancel()
		// Terminate before closing pipes: a blocked pipe write can otherwise keep
		// a Close waiting while the child is occupied or no longer reading.
		if p.job != 0 {
			_ = windows.TerminateJobObject(p.job, 1)
			p.err = windows.CloseHandle(p.job) // KILL_ON_JOB_CLOSE also covers failed termination.
		}
		if p.process != 0 {
			_, e := windows.WaitForSingleObject(p.process, windows.INFINITE)
			p.err = errors.Join(p.err, e, windows.CloseHandle(p.process))
		}
		for _, stream := range []io.Closer{p.In, p.Out} {
			if stream != nil {
				if e := stream.Close(); e != nil && !errors.Is(e, os.ErrClosed) {
					p.err = errors.Join(p.err, e)
				}
			}
		}
		if p.dir != "" {
			p.err = errors.Join(p.err, os.RemoveAll(p.dir))
		}
	})
	return p.err
}

func workerJob() (windows.Handle, error) {
	h, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return 0, e
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS |
				windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_JOB_MEMORY |
				windows.JOB_OBJECT_LIMIT_PROCESS_TIME | windows.JOB_OBJECT_LIMIT_JOB_TIME |
				windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION,
			ActiveProcessLimit:      1,
			PerProcessUserTimeLimit: int64(workerCPU / (100 * time.Nanosecond)),
			PerJobUserTimeLimit:     int64(workerCPU / (100 * time.Nanosecond)),
		},
		ProcessMemoryLimit: workerMemory, JobMemoryLimit: workerMemory,
	}
	if _, e = windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); e != nil {
		windows.CloseHandle(h)
		return 0, e
	}
	return h, nil
}

func startWorker(parent context.Context) (*workerProcess, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, workerLifetime)
	p := &workerProcess{cancel: cancel}
	if err := p.launch(ctx); err != nil {
		return nil, errors.Join(err, p.Close())
	}
	context.AfterFunc(ctx, func() { _ = p.Close() })
	return p, nil
}

func (p *workerProcess) launch(ctx context.Context) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	app, e := windows.UTF16PtrFromString(exe)
	if e != nil {
		return e
	}
	args, e := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{exe, "--cloudy-lx-worker"}))
	if e != nil {
		return e
	}
	if p.dir, e = os.MkdirTemp("", "cloudy-lx-"); e != nil {
		return e
	}
	cwd, e := windows.UTF16PtrFromString(p.dir)
	if e != nil {
		return e
	}
	if p.job, e = workerJob(); e != nil {
		return e
	}
	r, w, e := os.Pipe()
	if e != nil {
		return e
	}
	p.In = w
	defer r.Close()
	output, childOut, e := os.Pipe()
	if e != nil {
		return e
	}
	p.Out = output
	defer childOut.Close()
	null, e := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if e != nil {
		return e
	}
	defer null.Close()

	attrs, e := windows.NewProcThreadAttributeList(2)
	if e != nil {
		return e
	}
	defer attrs.Delete()
	jobs := [1]windows.Handle{p.job}
	if e = attrs.Update(jobListAttribute, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(jobs)); e != nil {
		return e
	}
	handles := [3]windows.Handle{windows.Handle(r.Fd()), windows.Handle(childOut.Fd()), windows.Handle(null.Fd())}
	for _, h := range handles {
		if e = windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); e != nil {
			return e
		}
	}
	if e = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); e != nil {
		return e
	}
	si := windows.StartupInfoEx{
		StartupInfo: windows.StartupInfo{
			Cb:    uint32(unsafe.Sizeof(windows.StartupInfoEx{})),
			Flags: windows.STARTF_USESTDHANDLES | windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_HIDE,
			StdInput: handles[0], StdOutput: handles[1], StdErr: handles[2],
		},
		ProcThreadAttributeList: attrs.List(),
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	var proc windows.ProcessInformation
	// An explicit empty UTF-16 environment avoids inherited secrets and runtime overrides.
	var env [2]uint16
	// DETACHED_PROCESS avoids allocating even an invisible console host in
	// console builds. The explicit pipe handles remain available in GUI builds.
	flags := uint32(windows.DETACHED_PROCESS | windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT)
	if e = windows.CreateProcess(app, args, nil, nil, true, flags, &env[0], cwd, &si.StartupInfo, &proc); e != nil {
		return e
	}
	runtime.KeepAlive(attrs)
	p.process = proc.Process
	windows.CloseHandle(proc.Thread)
	return ctx.Err()
}

// WorkerRestricted is checked before the application consumes any script
// bytes. Calling the helper switch alone must never run an unrestricted VM.
func WorkerRestricted() bool {
	var lim windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), uint32(unsafe.Sizeof(lim)), nil) != nil {
		return false
	}
	const required = windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_PROCESS_TIME | windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	b := lim.BasicLimitInformation
	return b.LimitFlags&required == required && b.ActiveProcessLimit == 1 && b.PerProcessUserTimeLimit > 0 && b.PerProcessUserTimeLimit <= int64(workerCPU/(100*time.Nanosecond)) && lim.JobMemoryLimit > 0 && lim.JobMemoryLimit <= workerMemory && lim.ProcessMemoryLimit > 0 && lim.ProcessMemoryLimit <= workerMemory
}
