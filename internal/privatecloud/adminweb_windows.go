package privatecloud

import (
	"fmt"
	"golang.org/x/sys/windows"
	"time"
)

func adminResources(dir string) string {
	cpu, space := "CPU 不可用", "磁盘空间不可用"
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user) == nil {
		ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
		used := time.Duration(ticks(kernel)+ticks(user)) * 100
		cpu = fmt.Sprintf("累计 CPU %.2f 秒", used.Seconds())
	}
	var available, total, free uint64
	if path, err := windows.UTF16PtrFromString(dir); err == nil && windows.GetDiskFreeSpaceEx(path, &available, &total, &free) == nil {
		space = fmt.Sprintf("可用磁盘 %.2f GB", float64(available)/1e9)
	}
	return cpu + " · " + space
}
