package main

import (
	"flag"
	"github.com/Markio520/Cloudy-Music/internal/serverui"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func main() {
	dir := flag.String("dir", "", "私人云数据目录")
	background := flag.Bool("background", false, "启动已配置的服务，不显示管理窗口")
	flag.Parse()
	if *dir == "" {
		root, err := os.UserCacheDir()
		if err != nil {
			fail(err)
		}
		*dir = filepath.Join(root, "Cloudy Server", "data")
	}
	path, err := filepath.Abs(*dir)
	if err != nil {
		fail(err)
	}
	if err = serverui.Run(path, *background); err != nil {
		fail(err)
	}
}
func fail(err error) {
	message, _ := windows.UTF16PtrFromString(err.Error())
	title, _ := windows.UTF16PtrFromString("Cloudy Server")
	windows.MessageBox(0, message, title, windows.MB_ICONERROR)
	os.Exit(1)
}
