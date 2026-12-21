//go:build unix && !android

package privatecloud

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func adminResources(dir string) string {
	cpu, space := "CPU 不可用", "磁盘空间不可用"
	var ru unix.Rusage
	if unix.Getrusage(unix.RUSAGE_SELF, &ru) == nil {
		usedSec := float64(ru.Utime.Sec+ru.Stime.Sec) + float64(ru.Utime.Usec+ru.Stime.Usec)/1e6
		cpu = fmt.Sprintf("累计 CPU %.2f 秒", usedSec)
	}
	var st unix.Statfs_t
	if unix.Statfs(dir, &st) == nil && st.Bsize > 0 {
		avail := uint64(st.Bavail) * uint64(st.Bsize)
		total := uint64(st.Blocks) * uint64(st.Bsize)
		space = fmt.Sprintf("可用磁盘 %.2f / %.2f GB", float64(avail)/1e9, float64(total)/1e9)
	}
	return cpu + " · " + space
}
