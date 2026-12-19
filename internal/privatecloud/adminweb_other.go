//go:build !windows && !android

package privatecloud

func adminResources(dir string) string { return "CPU 和磁盘统计仅支持 Windows" }
