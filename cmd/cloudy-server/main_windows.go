package main

import (
	"flag"
	"github.com/Markio520/Cloudy-Music/internal/serverui"
	"golang.org/x/sys/windows"
	"os"
)

func main() {
	dir := flag.String("dir", "", "私人云数据目录")
	background := flag.Bool("background", false, "启动已配置的服务，不显示管理窗口")
	firewall := flag.String("firewall", "", "添加(on)或删除(off)局域网防火墙规则，需要管理员权限")
	flag.Parse()
	if *firewall != "" {
		if err := serverui.ApplyFirewall(*firewall); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := serverui.Run(*dir, *background); err != nil {
		fail(err)
	}
}
func fail(err error) {
	message, _ := windows.UTF16PtrFromString(err.Error())
	title, _ := windows.UTF16PtrFromString("Cloudy Server")
	windows.MessageBox(0, message, title, windows.MB_ICONERROR)
	os.Exit(1)
}
